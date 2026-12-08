package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

const shareCookiePath = "/api/classfee/s/"

func (app *App) shareRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/classfee/s/{token}", app.withShare(false, app.handlePublicShareInfo))
	mux.HandleFunc("POST /api/classfee/s/{token}/unlock", app.withShare(false, app.handlePublicShareUnlock))
	mux.HandleFunc("GET /api/classfee/s/{token}/attachments/{id}", app.withShare(true, app.handlePublicShareAttachment))
}

func (app *App) withShare(requireUnlocked bool, h func(http.ResponseWriter, *http.Request, *ShareLink)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Referrer-Policy", "no-referrer")
		token := r.PathValue("token")
		if len(token) < 32 {
			writeError(w, http.StatusNotFound, "公示链接无效或已失效")
			return
		}
		sh, err := app.store.ShareByToken(r.Context(), token)
		if errors.Is(err, errNotFound) || (err == nil && sh.IsExpired(time.Now())) {
			writeError(w, http.StatusNotFound, "公示链接已失效或已被撤销")
			return
		}
		if err != nil {
			slog.Error("读取公示链接失败", "err", err)
			writeError(w, http.StatusInternalServerError, "读取失败")
			return
		}
		if requireUnlocked && !app.isShareUnlocked(r, sh) {
			writeError(w, http.StatusUnauthorized, "请先输入提取码")
			return
		}
		h(w, r, sh)
	}
}

func (app *App) handlePublicShareInfo(w http.ResponseWriter, r *http.Request, sh *ShareLink) {
	cls, err := app.store.GetClass(r.Context(), sh.ClassID)
	if err != nil {
		if errors.Is(err, errNotFound) {
			writeError(w, http.StatusNotFound, "班级不存在")
			return
		}
		writeError(w, http.StatusInternalServerError, "读取失败")
		return
	}

	out := map[string]any{
		"className":       cls.Name,
		"studentCount":    cls.StudentCount,
		"note":            cls.Note,
		"ownerName":       cls.OwnerName,
		"expiresAt":       sh.ExpiresAt,
		"needCode":        sh.Code != "",
		"unlocked":        app.isShareUnlocked(r, sh),
		"showAttachments": sh.ShowAttachments,
	}

	if app.isShareUnlocked(r, sh) {
		terms, err := app.store.ListTermsWithSummary(r.Context(), sh.ClassID)
		if err != nil {
			slog.Error("读取学期列表失败", "err", err)
			writeError(w, http.StatusInternalServerError, "读取失败")
			return
		}
		out["terms"] = terms

		reqTermID := r.URL.Query().Get("termId")
		var pickedTerm *Term
		if reqTermID != "" {
			for i := range terms {
				if terms[i].ID == reqTermID {
					pickedTerm = &terms[i].Term
					break
				}
			}
		}
		if pickedTerm == nil && len(terms) > 0 {
			// 默认展示当前（最新）学期
			pickedTerm = &terms[0].Term
		}

		if pickedTerm != nil {
			detail, err := app.store.GetTermDetail(r.Context(), pickedTerm.ID, "", sh.ShowAttachments)
			if err != nil {
				slog.Error("读取公示明细失败", "err", err)
				writeError(w, http.StatusInternalServerError, "读取失败")
				return
			}
			out["activeTerm"] = detail.Term
			out["summary"] = detail.Summary
			out["entries"] = detail.Entries
			out["categories"] = detail.Categories
			out["auditLogs"] = detail.AuditLogs
			out["updatedAt"] = detail.Term.UpdatedAt
		}
		if reqTermID == "" {
			_ = app.store.IncrementShareView(r.Context(), sh.ID)
		}
	}

	writeJSON(w, http.StatusOK, out)
}

func (app *App) handlePublicShareUnlock(w http.ResponseWriter, r *http.Request, sh *ShareLink) {
	if sh.Code == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if wait := app.locks.blocked(sh.ID); wait > 0 {
		writeError(w, http.StatusTooManyRequests, "输错次数太多，请 "+strconv.Itoa(int(wait.Minutes())+1)+" 分钟后再试")
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in)
	if subtle.ConstantTimeCompare([]byte(in.Code), []byte(sh.Code)) != 1 {
		app.locks.fail(sh.ID)
		writeError(w, http.StatusForbidden, "提取码不正确")
		return
	}
	app.locks.reset(sh.ID)
	cookie := &http.Cookie{
		Name:     app.shareCookieName(sh),
		Value:    app.shareCookieValue(sh),
		Path:     shareCookiePath,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
	if sh.ExpiresAt != "" {
		if t, err := time.Parse(time.RFC3339, sh.ExpiresAt); err == nil {
			cookie.Expires = t
		}
	} else {
		cookie.Expires = time.Now().Add(30 * 24 * time.Hour)
	}
	http.SetCookie(w, cookie)
	w.WriteHeader(http.StatusNoContent)
}

func (app *App) handlePublicShareAttachment(w http.ResponseWriter, r *http.Request, sh *ShareLink) {
	if !sh.ShowAttachments {
		writeError(w, http.StatusForbidden, "此公示未开放凭证查看")
		return
	}
	att, err := app.store.GetAttachment(r.Context(), r.PathValue("id"))
	if errors.Is(err, errNotFound) {
		writeError(w, http.StatusNotFound, "凭证不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取失败")
		return
	}
	if att.ClassID != sh.ClassID {
		writeError(w, http.StatusNotFound, "凭证不存在")
		return
	}
	w.Header().Set("Content-Type", att.ContentType)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeFile(w, r, app.store.AttachmentPath(att.StorageName))
}

func (app *App) isShareUnlocked(r *http.Request, sh *ShareLink) bool {
	if sh.Code == "" {
		return true
	}
	c, err := r.Cookie(app.shareCookieName(sh))
	return err == nil && hmac.Equal([]byte(c.Value), []byte(app.shareCookieValue(sh)))
}

func (app *App) shareCookieName(sh *ShareLink) string {
	return "cf_" + sh.ID[:8]
}

func (app *App) shareCookieValue(sh *ShareLink) string {
	mac := hmac.New(sha256.New, app.cookieSecret)
	mac.Write([]byte(sh.ID + ":" + sh.Token + ":" + sh.Code))
	return hex.EncodeToString(mac.Sum(nil))
}

func loadOrCreateSecret(dataDir string) ([]byte, error) {
	p := filepath.Join(dataDir, ".cookie_secret")
	if b, err := os.ReadFile(p); err == nil && len(b) >= 32 {
		return b, nil
	}
	s, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		return nil, err
	}
	return []byte(s), nil
}

type failLimiter struct {
	mu    sync.Mutex
	items map[string]*failState
}

type failState struct {
	count int
	until time.Time
}

func newFailLimiter() *failLimiter {
	return &failLimiter{items: map[string]*failState{}}
}

func (l *failLimiter) blocked(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	st, ok := l.items[key]
	if !ok {
		return 0
	}
	if time.Now().Before(st.until) {
		return time.Until(st.until)
	}
	return 0
}

func (l *failLimiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	st, ok := l.items[key]
	if !ok {
		st = &failState{}
		l.items[key] = st
	}
	st.count++
	if st.count >= 5 {
		st.until = time.Now().Add(15 * time.Minute)
		st.count = 0
	}
}

func (l *failLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.items, key)
}

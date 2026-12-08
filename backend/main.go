package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/Beane-Big/vibebooth/packages/sdk-go/auth"
)

type App struct {
	store        *Store
	people       *peopleClient
	cookieSecret []byte
	locks        *failLimiter
}

func main() {
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "/data"
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8000"
	}
	peopleURL := os.Getenv("PEOPLE_URL")
	if peopleURL == "" {
		peopleURL = "http://core:8080"
	}
	standalone := os.Getenv("STANDALONE") == "1"

	store, err := NewStore(dataDir)
	if err != nil {
		slog.Error("初始化数据库失败", "err", err)
		os.Exit(1)
	}
	defer store.Close()

	secret, err := loadOrCreateSecret(dataDir)
	if err != nil {
		slog.Error("初始化密钥失败", "err", err)
		os.Exit(1)
	}

	app := &App{
		store:        store,
		people:       newPeopleClient(peopleURL, standalone),
		cookieSecret: secret,
		locks:        newFailLimiter(),
	}

	var authMW func(http.Handler) http.Handler
	if standalone {
		slog.Info("运行在独立模式（STANDALONE=1）")
		authMW = auth.Standalone("本地家长")
	} else {
		jwksURL := os.Getenv("JWKS_URL")
		if jwksURL == "" {
			jwksURL = "http://core:8080/api/platform/.well-known/jwks.json"
		}
		authMW = auth.NewVerifier(jwksURL, "classfee").Middleware
	}

	handler := app.routes(authMW)
	slog.Info("classfee backend listening", "addr", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		slog.Error("服务退出", "err", err)
		os.Exit(1)
	}
}

func (app *App) routes(authMW func(http.Handler) http.Handler) http.Handler {
	mux := http.NewServeMux()

	// 免鉴权健康检查
	mux.HandleFunc("GET /api/classfee/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	// 免鉴权公示分享接口（严格精确路由，由令牌+提取码控制访问）
	app.shareRoutes(mux)

	// 以下管理接口全部经过 Vibebooth 令牌校验
	priv := http.NewServeMux()
	priv.HandleFunc("GET /api/classfee/me", app.handleMe)
	priv.HandleFunc("GET /api/classfee/contacts", app.handleContacts)
	priv.HandleFunc("GET /api/classfee/ledgers", app.handleListLedgers)
	priv.HandleFunc("POST /api/classfee/ledgers", app.handleCreateLedger)
	priv.HandleFunc("PATCH /api/classfee/ledgers/{id}", app.handleUpdateLedger)
	priv.HandleFunc("PUT /api/classfee/ledgers/{id}/categories", app.handleUpdateCategories)
	priv.HandleFunc("DELETE /api/classfee/ledgers/{id}", app.handleDeleteLedger)
	priv.HandleFunc("GET /api/classfee/ledgers/{id}/detail", app.handleLedgerDetail)
	priv.HandleFunc("GET /api/classfee/ledgers/{id}/members", app.handleListMembers)
	priv.HandleFunc("POST /api/classfee/ledgers/{id}/members", app.handleAddMember)
	priv.HandleFunc("PATCH /api/classfee/ledgers/{id}/members/{userId}", app.handleSetMemberRole)
	priv.HandleFunc("DELETE /api/classfee/ledgers/{id}/members/{userId}", app.handleRemoveMember)
	priv.HandleFunc("POST /api/classfee/ledgers/{id}/leave", app.handleLeaveLedger)
	priv.HandleFunc("POST /api/classfee/ledgers/{id}/entries", app.handleCreateEntry)
	priv.HandleFunc("PUT /api/classfee/entries/{id}", app.handleUpdateEntry)
	priv.HandleFunc("DELETE /api/classfee/entries/{id}", app.handleDeleteEntry)
	priv.HandleFunc("POST /api/classfee/items/{id}/reimburse", app.handleSetItemReimbursed)
	priv.HandleFunc("POST /api/classfee/ledgers/{id}/reimburse-payer", app.handleReimbursePayer)
	priv.HandleFunc("POST /api/classfee/entries/{id}/attachments", app.handleUploadAttachment)
	priv.HandleFunc("GET /api/classfee/attachments/{id}", app.handleGetAttachment)
	priv.HandleFunc("DELETE /api/classfee/attachments/{id}", app.handleDeleteAttachment)
	priv.HandleFunc("GET /api/classfee/ledgers/{id}/shares", app.handleListShares)
	priv.HandleFunc("POST /api/classfee/ledgers/{id}/shares", app.handleCreateShare)
	priv.HandleFunc("DELETE /api/classfee/shares/{id}", app.handleRevokeShare)
	priv.HandleFunc("GET /api/classfee/ledgers/{id}/export.csv", app.handleExportCSV)

	mux.Handle("/api/classfee/", authMW(priv))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func handleStoreErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNotFound):
		writeError(w, http.StatusNotFound, "记录不存在")
	case errors.Is(err, errForbidden):
		writeError(w, http.StatusForbidden, "无权操作此班级账本")
	default:
		slog.Error("数据库操作失败", "err", err)
		writeError(w, http.StatusInternalServerError, "服务器内部错误")
	}
}

func (app *App) handleMe(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"id":   u.ID,
		"name": u.Name,
	})
}

func (app *App) handleContacts(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	contacts, degraded := app.people.MutualContacts(r.Context(), u.ID)
	out := make([]map[string]any, 0, len(contacts))
	for _, c := range contacts {
		out = append(out, map[string]any{
			"userId":      strconv.FormatInt(c.ID, 10),
			"displayName": c.label(),
			"photo":       c.Photo,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"contacts": out,
		"degraded": degraded,
	})
}

func (app *App) handleListLedgers(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	list, err := app.store.ListLedgers(r.Context(), u.ID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ledgers": list})
}

func (app *App) handleCreateLedger(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var in struct {
		Name                  string  `json:"name"`
		Grade                 string  `json:"grade"`
		Semester              string  `json:"semester"`
		Term                  string  `json:"term"`
		StudentCount          int     `json:"studentCount"`
		Note                  string  `json:"note"`
		InitialQuantity       float64 `json:"initialQuantity"`
		InitialUnitPriceCents int64   `json:"initialUnitPriceCents"`
		InitialBalanceCents   int64   `json:"initialBalanceCents"`
		InitialFormula        string  `json:"initialFormula"`
		InitialTitle          string  `json:"initialTitle"`
		CarryFromLedgerID     string  `json:"carryFromLedgerId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeError(w, http.StatusBadRequest, "请填写班级名称")
		return
	}
	if in.StudentCount < 0 {
		in.StudentCount = 0
	}
	if strings.TrimSpace(in.InitialFormula) != "" && in.CarryFromLedgerID == "" {
		cents, err := EvalFormulaCents(in.InitialFormula)
		if err != nil {
			writeError(w, http.StatusBadRequest, "期初算式错误："+err.Error())
			return
		}
		in.InitialBalanceCents = cents
	}
	l, err := app.store.CreateLedger(r.Context(), CreateLedgerInput{
		OwnerID:               u.ID,
		OwnerName:             u.Name,
		Name:                  in.Name,
		Grade:                 in.Grade,
		Semester:              in.Semester,
		Term:                  in.Term,
		StudentCount:          in.StudentCount,
		Note:                  in.Note,
		InitialQuantity:       in.InitialQuantity,
		InitialUnitPriceCents: in.InitialUnitPriceCents,
		InitialBalanceCents:   in.InitialBalanceCents,
		InitialFormula:        in.InitialFormula,
		InitialTitle:          in.InitialTitle,
		CarryFromLedgerID:     in.CarryFromLedgerID,
	})
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, l)
}

func (app *App) handleUpdateLedger(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var in struct {
		Name         string `json:"name"`
		Grade        string `json:"grade"`
		Semester     string `json:"semester"`
		StudentCount int    `json:"studentCount"`
		Note         string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeError(w, http.StatusBadRequest, "请填写班级名称")
		return
	}
	if in.StudentCount < 0 {
		in.StudentCount = 0
	}
	l, err := app.store.UpdateLedger(r.Context(), r.PathValue("id"), u.ID, in.Name, in.Grade, in.Semester, in.StudentCount, in.Note)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (app *App) handleUpdateCategories(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var in struct {
		ExpenseCategories []string `json:"expenseCategories"`
		IncomeCategories  []string `json:"incomeCategories"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	l, err := app.store.UpdateCategories(r.Context(), r.PathValue("id"), u.ID, in.ExpenseCategories, in.IncomeCategories)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (app *App) handleDeleteLedger(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if err := app.store.DeleteLedger(r.Context(), r.PathValue("id"), u.ID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (app *App) handleLedgerDetail(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	id := r.PathValue("id")
	role, err := app.store.MemberRole(r.Context(), id, u.ID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	detail, err := app.store.GetLedgerDetail(r.Context(), id, role, true)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (app *App) handleListMembers(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	id := r.PathValue("id")
	if _, err := app.store.MemberRole(r.Context(), id, u.ID); err != nil {
		handleStoreErr(w, err)
		return
	}
	members, err := app.store.ListMembers(r.Context(), id)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.UserID)
	}
	profiles, _ := app.people.UsersByIDs(r.Context(), ids, u.ID)
	for i := range members {
		if p, ok := profiles[members[i].UserID]; ok {
			members[i].DisplayName = p.label()
			members[i].Photo = p.Photo
		} else if members[i].DisplayName == "" {
			members[i].DisplayName = members[i].UserID
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}

func (app *App) handleAddMember(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var in struct {
		UserID      string `json:"userId"`
		DisplayName string `json:"displayName"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	if err := app.store.AddMember(r.Context(), r.PathValue("id"), u.ID, in.UserID, in.DisplayName); err != nil {
		if errors.Is(err, errNotFound) || errors.Is(err, errForbidden) {
			handleStoreErr(w, err)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (app *App) handleSetMemberRole(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var in struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	if err := app.store.SetMemberRole(r.Context(), r.PathValue("id"), u.ID, r.PathValue("userId"), in.Role); err != nil {
		if errors.Is(err, errNotFound) || errors.Is(err, errForbidden) {
			handleStoreErr(w, err)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (app *App) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if err := app.store.RemoveMember(r.Context(), r.PathValue("id"), u.ID, r.PathValue("userId")); err != nil {
		if errors.Is(err, errNotFound) || errors.Is(err, errForbidden) {
			handleStoreErr(w, err)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (app *App) handleLeaveLedger(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if err := app.store.LeaveLedger(r.Context(), r.PathValue("id"), u.ID); err != nil {
		if errors.Is(err, errNotFound) || errors.Is(err, errForbidden) {
			handleStoreErr(w, err)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (app *App) handleCreateEntry(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var in UpsertEntryInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	e, err := app.store.CreateEntry(r.Context(), r.PathValue("id"), u.ID, in)
	if err != nil {
		if errors.Is(err, errNotFound) || errors.Is(err, errForbidden) {
			handleStoreErr(w, err)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (app *App) handleUpdateEntry(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var in UpsertEntryInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	e, err := app.store.UpdateEntry(r.Context(), r.PathValue("id"), u.ID, in)
	if err != nil {
		if errors.Is(err, errNotFound) || errors.Is(err, errForbidden) {
			handleStoreErr(w, err)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (app *App) handleDeleteEntry(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if err := app.store.DeleteEntry(r.Context(), r.PathValue("id"), u.ID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (app *App) handleSetItemReimbursed(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var in struct {
		Reimbursed bool `json:"reimbursed"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	if err := app.store.SetItemReimbursed(r.Context(), r.PathValue("id"), u.ID, in.Reimbursed); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (app *App) handleReimbursePayer(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var in struct {
		Payer      string `json:"payer"`
		Reimbursed bool   `json:"reimbursed"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	if strings.TrimSpace(in.Payer) == "" {
		writeError(w, http.StatusBadRequest, "请指定垫付人")
		return
	}
	n, err := app.store.ReimbursePayer(r.Context(), r.PathValue("id"), u.ID, in.Payer, in.Reimbursed)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": n})
}

func (app *App) handleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	const maxSize = 15 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxSize+64<<10)
	if err := r.ParseMultipartForm(maxSize); err != nil {
		writeError(w, http.StatusBadRequest, "图片不能超过 15MB")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "请选择图片文件")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "读取文件失败")
		return
	}
	if len(data) == 0 || len(data) > maxSize {
		writeError(w, http.StatusBadRequest, "图片大小不合法")
		return
	}
	ct := http.DetectContentType(data)
	switch ct {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
	default:
		writeError(w, http.StatusBadRequest, "仅支持 JPG、PNG、WebP、GIF 图片")
		return
	}

	att, err := app.store.SaveAttachment(r.Context(), r.PathValue("id"), u.ID, header.Filename, ct, data)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, att)
}

func (app *App) handleGetAttachment(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	att, err := app.store.GetAttachment(r.Context(), r.PathValue("id"))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if _, err := app.store.MemberRole(r.Context(), att.LedgerID, u.ID); err != nil {
		handleStoreErr(w, err)
		return
	}
	w.Header().Set("Content-Type", att.ContentType)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeFile(w, r, app.store.AttachmentPath(att.StorageName))
}

func (app *App) handleDeleteAttachment(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if err := app.store.DeleteAttachment(r.Context(), r.PathValue("id"), u.ID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (app *App) handleListShares(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	list, err := app.store.ListShares(r.Context(), r.PathValue("id"), u.ID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shares": list})
}

func (app *App) handleCreateShare(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var in struct {
		Code            string `json:"code"`
		ExpireDays      int    `json:"expireDays"`
		ShowAttachments *bool  `json:"showAttachments"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	showAtt := true
	if in.ShowAttachments != nil {
		showAtt = *in.ShowAttachments
	}
	sh, err := app.store.CreateShare(r.Context(), r.PathValue("id"), u.ID, in.Code, in.ExpireDays, showAtt)
	if err != nil {
		if errors.Is(err, errNotFound) || errors.Is(err, errForbidden) {
			handleStoreErr(w, err)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, sh)
}

func (app *App) handleRevokeShare(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if err := app.store.RevokeShare(r.Context(), r.PathValue("id"), u.ID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func formatYuan(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

func formatQty(q float64) string {
	return strconv.FormatFloat(q, 'f', -1, 64)
}

func (app *App) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	id := r.PathValue("id")
	role, err := app.store.MemberRole(r.Context(), id, u.ID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	detail, err := app.store.GetLedgerDetail(r.Context(), id, role, false)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{"日期", "类型", "活动/事项", "分类", "明细名称", "数量", "单价(元)", "金额(元)", "垫付人", "报销状态", "活动后余额(元)", "备注"})

	for _, e := range detail.Entries {
		kindLabel := "支出"
		if e.Kind == "income" {
			kindLabel = "收入"
		}
		for idx, it := range e.Items {
			amt := formatYuan(it.AmountCents)
			if e.Kind == "expense" {
				amt = "-" + amt
			}
			reimLabel := ""
			if it.Payer != "" {
				if it.Reimbursed {
					reimLabel = "已报销"
				} else {
					reimLabel = "待报销"
				}
			}
			balCol := ""
			if idx == len(e.Items)-1 {
				balCol = formatYuan(e.RunningBalanceCents)
			}
			note := it.Note
			if note == "" && idx == 0 {
				note = e.Note
			}
			_ = cw.Write([]string{
				e.OccurredOn,
				kindLabel,
				e.Title,
				e.Category,
				it.Title,
				formatQty(it.Quantity),
				formatYuan(it.UnitPriceCents),
				amt,
				it.Payer,
				reimLabel,
				balCol,
				note,
			})
		}
	}
	cw.Flush()

	filename := strings.ReplaceAll(detail.Ledger.FullName(), "\"", "") + "-班费明细.csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	_, _ = w.Write(buf.Bytes())
}

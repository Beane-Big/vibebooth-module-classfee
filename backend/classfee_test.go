package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Beane-Big/vibebooth/packages/sdk-go/auth"
)

func TestEvalFormulaCents(t *testing.T) {
	cases := []struct {
		expr string
		want int64
	}{
		{"43*100", 430000},
		{"1500+189.1+25.8", 171490},
		{"19.05+10.45+200", 22950},
		{"43×18-200", 57400},
		{"36×2", 7200},
		{"120*2", 24000},
		{"28.01+11.99", 4000},
		{"(10+20)*1.5", 4500},
		{"3.54", 354},
	}
	for _, tc := range cases {
		got, err := EvalFormulaCents(tc.expr)
		if err != nil {
			t.Fatalf("EvalFormulaCents(%q) unexpected error: %v", tc.expr, err)
		}
		if got != tc.want {
			t.Errorf("EvalFormulaCents(%q) = %d, want %d", tc.expr, got, tc.want)
		}
	}

	if _, err := EvalFormulaCents("10/0"); err == nil {
		t.Error("expected division by zero error")
	}
	if _, err := EvalFormulaCents("10-50"); err == nil {
		t.Error("expected negative amount error")
	}
}

func TestLedgerWorkflowMatchesPhoto(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()
	l, err := store.CreateLedger(ctx, CreateLedgerInput{
		OwnerID:             "u1",
		OwnerName:           "家委妈妈",
		Name:                "一年级三班",
		Term:                "一年级",
		StudentCount:        43,
		InitialBalanceCents: 430000,
		InitialFormula:      "43*100",
		InitialTitle:        "期初班费收取",
	})
	if err != nil {
		t.Fatal(err)
	}

	// (一) 合唱比赛活动费用
	_, err = store.CreateEntry(ctx, l.ID, "u1", UpsertEntryInput{
		Kind:       "expense",
		Title:      "合唱比赛活动",
		Category:   "活动演出",
		OccurredOn: "2026-10-01",
		Items: []UpsertEntryItemInput{
			{Title: "音乐指导师费用及氢气气球", Formula: "1500+189.1+25.8", Payer: "音乐指导师"},
			{Title: "气球手环、气球、化妆定金", Formula: "19.05+10.45+200", Payer: "葛宸冰家长"},
			{Title: "化妆费用（尾款）", Formula: "43*18-200"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// (二) 跳蚤市场费用
	_, err = store.CreateEntry(ctx, l.ID, "u1", UpsertEntryInput{
		Kind:       "expense",
		Title:      "跳蚤市场",
		Category:   "活动演出",
		OccurredOn: "2026-10-20",
		Items: []UpsertEntryItemInput{
			{Title: "地垫", Formula: "36*2"},
			{Title: "展示架广告", Formula: "120*2"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// (三) 班级学生生字本
	_, err = store.CreateEntry(ctx, l.ID, "u1", UpsertEntryInput{
		Kind:       "expense",
		Title:      "班级学生生字本",
		Category:   "学习用品",
		OccurredOn: "2026-11-08",
		Items:      []UpsertEntryItemInput{{Title: "生字本", AmountCents: 4200}},
	})
	if err != nil {
		t.Fatal(err)
	}

	// + 3.54 语文学科余额
	_, err = store.CreateEntry(ctx, l.ID, "u1", UpsertEntryInput{
		Kind:       "income",
		Title:      "语文学科余额转入",
		Category:   "学科余额",
		OccurredOn: "2026-11-08",
		Items:      []UpsertEntryItemInput{{Title: "语文学科余额", AmountCents: 354}},
	})
	if err != nil {
		t.Fatal(err)
	}

	// (四) 一次性手套和喷壶
	_, err = store.CreateEntry(ctx, l.ID, "u1", UpsertEntryInput{
		Kind:       "expense",
		Title:      "一次性手套和喷壶",
		Category:   "班级物资",
		OccurredOn: "2026-12-07",
		Items: []UpsertEntryItemInput{
			{Title: "一次性手套", AmountCents: 2801},
			{Title: "喷壶", AmountCents: 1199},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	detail, err := store.GetLedgerDetail(ctx, l.ID, true)
	if err != nil {
		t.Fatal(err)
	}

	// Note: initial entry is created on "today" which might be after 2026-12-07 in test,
	// so verify exact totals regardless of date sort!
	if detail.Summary.TotalIncomeCents != 430354 {
		t.Fatalf("TotalIncomeCents = %d, want 430354", detail.Summary.TotalIncomeCents)
	}
	if detail.Summary.TotalExpenseCents != 291240 {
		t.Fatalf("TotalExpenseCents = %d, want 291240", detail.Summary.TotalExpenseCents)
	}
	if detail.Summary.BalanceCents != 139114 {
		t.Fatalf("BalanceCents = %d, want 139114 (1391.14 yuan)", detail.Summary.BalanceCents)
	}
	if detail.Summary.PendingReimburseCents != 171490+22950 {
		t.Fatalf("PendingReimburseCents = %d, want %d", detail.Summary.PendingReimburseCents, 171490+22950)
	}

	// User isolation check
	if _, err := store.GetLedgerOwned(ctx, l.ID, "u2"); err != errForbidden {
		t.Fatalf("expected errForbidden for other user, got %v", err)
	}

	// Reimburse payer
	if _, err := store.ReimbursePayer(ctx, l.ID, "u1", "葛宸冰家长", true); err != nil {
		t.Fatal(err)
	}
	detail2, _ := store.GetLedgerDetail(ctx, l.ID, false)
	if detail2.Summary.PendingReimburseCents != 171490 {
		t.Fatalf("after reimbursing 葛宸冰家长, PendingReimburseCents = %d, want 171490", detail2.Summary.PendingReimburseCents)
	}

	// Carry over to Grade 2
	l2, err := store.CreateLedger(ctx, CreateLedgerInput{
		OwnerID:           "u1",
		OwnerName:         "家委妈妈",
		Name:              "二年级三班",
		Term:              "二年级",
		StudentCount:      43,
		CarryFromLedgerID: l.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	d2, err := store.GetLedgerDetail(ctx, l2.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if d2.Summary.BalanceCents != 139114 {
		t.Fatalf("carried balance = %d, want 139114", d2.Summary.BalanceCents)
	}
}

func TestPublicShareFlow(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	secret, _ := loadOrCreateSecret(dir)
	app := &App{store: store, cookieSecret: secret, locks: newFailLimiter()}
	handler := app.routes(auth.Standalone("家委"))

	ctx := context.Background()
	l, err := store.CreateLedger(ctx, CreateLedgerInput{
		OwnerID:             "u1",
		OwnerName:           "家委",
		Name:                "一年级三班",
		InitialBalanceCents: 100000,
	})
	if err != nil {
		t.Fatal(err)
	}

	sh, err := store.CreateShare(ctx, l.ID, "u1", "8899", 7, true)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Fetch share without cookie -> locked, no entries exposed
	req := httptest.NewRequest("GET", "/api/classfee/s/"+sh.Token, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET share status = %d, want 200", rec.Code)
	}
	var lockedResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &lockedResp)
	if lockedResp["unlocked"] != false {
		t.Fatalf("expected unlocked=false")
	}
	if _, hasEntries := lockedResp["entries"]; hasEntries {
		t.Fatalf("locked response must not leak entries")
	}

	// 2. Wrong code -> 403
	req = httptest.NewRequest("POST", "/api/classfee/s/"+sh.Token+"/unlock", bytes.NewBufferString(`{"code":"0000"}`))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("wrong code status = %d, want 403", rec.Code)
	}

	// 3. Correct code -> 204 + cookie
	req = httptest.NewRequest("POST", "/api/classfee/s/"+sh.Token+"/unlock", bytes.NewBufferString(`{"code":"8899"}`))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("correct code status = %d, want 204", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected unlock cookie")
	}

	// 4. Fetch share with cookie -> unlocked with entries
	req = httptest.NewRequest("GET", "/api/classfee/s/"+sh.Token, nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET unlocked share status = %d, want 200", rec.Code)
	}
	var unlockedResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &unlockedResp)
	if unlockedResp["unlocked"] != true {
		t.Fatalf("expected unlocked=true")
	}
	if _, hasEntries := unlockedResp["entries"]; !hasEntries {
		t.Fatalf("unlocked response should include entries")
	}

	// 5. Revoke share -> 404
	if err := store.RevokeShare(ctx, sh.ID, "u1"); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest("GET", "/api/classfee/s/"+sh.Token, nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("revoked share status = %d, want 404", rec.Code)
	}
}

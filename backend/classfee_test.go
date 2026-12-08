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
}

func TestLedgerRolesCategoriesAndQuantityPrice(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()
	l, err := store.CreateLedger(ctx, CreateLedgerInput{
		OwnerID:               "u1",
		OwnerName:             "家委妈妈",
		Name:                  "三班",
		Grade:                 "一年级",
		Semester:              "上学期",
		StudentCount:          43,
		InitialQuantity:       43,
		InitialUnitPriceCents: 10000,
		InitialTitle:          "期初班费收取",
	})
	if err != nil {
		t.Fatal(err)
	}
	if l.FullName() != "一年级上学期三班" {
		t.Fatalf("FullName() = %q, want %q", l.FullName(), "一年级上学期三班")
	}

	// 数量 × 单价支出（地垫 2 × 36.00 = 72.00，展示架 2 × 120.00 = 240.00）
	_, err = store.CreateEntry(ctx, l.ID, "u1", UpsertEntryInput{
		Kind:       "expense",
		Title:      "跳蚤市场",
		Category:   "活动演出",
		OccurredOn: "2026-10-20",
		Items: []UpsertEntryItemInput{
			{Title: "地垫", Quantity: 2, UnitPriceCents: 3600, Payer: "葛宸冰家长"},
			{Title: "展示架广告", Quantity: 2, UnitPriceCents: 12000},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	detail, err := store.GetLedgerDetail(ctx, l.ID, RoleOwner, true)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Summary.TotalIncomeCents != 430000 {
		t.Fatalf("TotalIncomeCents = %d, want 430000", detail.Summary.TotalIncomeCents)
	}
	if detail.Summary.TotalExpenseCents != 31200 {
		t.Fatalf("TotalExpenseCents = %d, want 31200", detail.Summary.TotalExpenseCents)
	}
	if detail.Summary.BalanceCents != 398800 {
		t.Fatalf("BalanceCents = %d, want 398800", detail.Summary.BalanceCents)
	}
	if detail.Summary.PendingReimburseCents != 7200 {
		t.Fatalf("PendingReimburseCents = %d, want 7200", detail.Summary.PendingReimburseCents)
	}

	// 自定义分类标签
	updated, err := store.UpdateCategories(ctx, l.ID, "u1", []string{"活动演出", "春游研学"}, []string{"班费收取", "义卖收入"})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.ExpenseCategories) != 2 || updated.ExpenseCategories[1] != "春游研学" {
		t.Fatalf("unexpected ExpenseCategories: %v", updated.ExpenseCategories)
	}

	// 非成员 u2 无法访问
	if _, err := store.MemberRole(ctx, l.ID, "u2"); err != errForbidden {
		t.Fatalf("expected errForbidden for non-member, got %v", err)
	}

	// 创建者拉入 u2 为普通成员（同学家长）
	if err := store.AddMember(ctx, l.ID, "u1", "u2", "小明妈妈"); err != nil {
		t.Fatal(err)
	}
	role, err := store.MemberRole(ctx, l.ID, "u2")
	if err != nil || role != RoleMember {
		t.Fatalf("u2 role = %q, err = %v", role, err)
	}
	// 普通成员不能记账
	if _, err := store.CreateEntry(ctx, l.ID, "u2", UpsertEntryInput{
		Kind:       "expense",
		Title:      "生字本",
		OccurredOn: "2026-11-08",
		Items:      []UpsertEntryItemInput{{Title: "生字本", Quantity: 1, UnitPriceCents: 4200}},
	}); err != errForbidden {
		t.Fatalf("member should not create entry, got %v", err)
	}

	// 创建者将 u2 设为管理员
	if err := store.SetMemberRole(ctx, l.ID, "u1", "u2", RoleAdmin); err != nil {
		t.Fatal(err)
	}
	// 管理员可以记账
	if _, err := store.CreateEntry(ctx, l.ID, "u2", UpsertEntryInput{
		Kind:       "expense",
		Title:      "生字本",
		OccurredOn: "2026-11-08",
		Items:      []UpsertEntryItemInput{{Title: "生字本", Quantity: 1, UnitPriceCents: 4200}},
	}); err != nil {
		t.Fatalf("admin should be able to create entry, got %v", err)
	}
	// 管理员不能解散班级
	if err := store.DeleteLedger(ctx, l.ID, "u2"); err != errForbidden {
		t.Fatalf("admin should not delete ledger, got %v", err)
	}
	// 管理员可以自行退出班级
	if err := store.LeaveLedger(ctx, l.ID, "u2"); err != nil {
		t.Fatalf("admin should be able to leave ledger, got %v", err)
	}
	if _, err := store.MemberRole(ctx, l.ID, "u2"); err != errForbidden {
		t.Fatalf("after leaving, u2 should be forbidden, got %v", err)
	}

	// 结转到下学期
	l2, err := store.CreateLedger(ctx, CreateLedgerInput{
		OwnerID:           "u1",
		OwnerName:         "家委妈妈",
		Name:              "三班",
		Grade:             "一年级",
		Semester:          "下学期",
		StudentCount:      43,
		CarryFromLedgerID: l.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	d2, err := store.GetLedgerDetail(ctx, l2.ID, RoleOwner, false)
	if err != nil {
		t.Fatal(err)
	}
	if d2.Summary.BalanceCents != 398800-4200 {
		t.Fatalf("carried balance = %d, want %d", d2.Summary.BalanceCents, 398800-4200)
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
	app := &App{store: store, people: newPeopleClient("http://core:8080", true), cookieSecret: secret, locks: newFailLimiter()}
	handler := app.routes(auth.Standalone("家委"))

	ctx := context.Background()
	l, err := store.CreateLedger(ctx, CreateLedgerInput{
		OwnerID:             "u1",
		OwnerName:           "家委",
		Name:                "三班",
		Grade:               "一年级",
		Semester:            "上学期",
		InitialBalanceCents: 100000,
	})
	if err != nil {
		t.Fatal(err)
	}

	sh, err := store.CreateShare(ctx, l.ID, "u1", "8899", 7, true)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Locked without cookie
	req := httptest.NewRequest("GET", "/api/classfee/s/"+sh.Token, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET share status = %d, want 200", rec.Code)
	}
	var lockedResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &lockedResp)
	if lockedResp["unlocked"] != false || lockedResp["fullName"] != "一年级上学期三班" {
		t.Fatalf("unexpected locked response: %v", lockedResp)
	}

	// 2. Unlock
	req = httptest.NewRequest("POST", "/api/classfee/s/"+sh.Token+"/unlock", bytes.NewBufferString(`{"code":"8899"}`))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("correct code status = %d, want 204", rec.Code)
	}
	cookies := rec.Result().Cookies()

	// 3. Unlocked with cookie
	req = httptest.NewRequest("GET", "/api/classfee/s/"+sh.Token, nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET unlocked share status = %d, want 200", rec.Code)
	}

	// 4. Revoke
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

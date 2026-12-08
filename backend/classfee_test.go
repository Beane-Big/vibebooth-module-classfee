package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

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

func TestLedgerRolesAuditLogsAndValidations(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()
	l, err := store.CreateLedger(ctx, CreateLedgerInput{
		OwnerID:      "u1",
		OwnerName:    "家委妈妈",
		Name:         "三班",
		Grade:        "一年级",
		Semester:     "上学期",
		StudentCount: 43,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 期初班费收入（作为普通收入记账）
	_, err = store.CreateEntry(ctx, l.ID, "u1", "家委妈妈", UpsertEntryInput{
		Kind:       "income",
		Title:      "期初班费收取",
		Category:   "班费收取",
		OccurredOn: "2026-09-01",
		Items:      []UpsertEntryItemInput{{Title: "每人班费", Quantity: 43, UnitPriceCents: 10000}},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 明细名称必填校验
	if _, err := store.CreateEntry(ctx, l.ID, "u1", "家委妈妈", UpsertEntryInput{
		Kind:       "expense",
		Title:      "测试",
		OccurredOn: "2026-09-02",
		Items:      []UpsertEntryItemInput{{Title: "", Quantity: 1, UnitPriceCents: 100}},
	}); err == nil {
		t.Fatal("expected error when item title is empty")
	}

	// 不能选择未来日期
	futureDate := time.Now().UTC().Add(48 * time.Hour).Format("2006-01-02")
	if _, err := store.CreateEntry(ctx, l.ID, "u1", "家委妈妈", UpsertEntryInput{
		Kind:       "expense",
		Title:      "未来支出",
		OccurredOn: futureDate,
		Items:      []UpsertEntryItemInput{{Title: "测试", Quantity: 1, UnitPriceCents: 100}},
	}); err == nil {
		t.Fatal("expected error for future date")
	}

	// 新增、修改、删除均应生成不可删除的操作记录
	e, err := store.CreateEntry(ctx, l.ID, "u1", "家委妈妈", UpsertEntryInput{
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
	if _, err := store.UpdateEntry(ctx, e.ID, "u1", "家委妈妈", UpsertEntryInput{
		Kind:       "expense",
		Title:      "跳蚤市场",
		Category:   "活动演出",
		OccurredOn: "2026-10-20",
		Items: []UpsertEntryItemInput{
			{Title: "地垫", Quantity: 2, UnitPriceCents: 3600, Payer: "葛宸冰家长"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	e2, err := store.CreateEntry(ctx, l.ID, "u1", "家委妈妈", UpsertEntryInput{
		Kind:       "expense",
		Title:      "生字本",
		Category:   "学习用品",
		OccurredOn: "2026-11-08",
		Items:      []UpsertEntryItemInput{{Title: "生字本", Quantity: 1, UnitPriceCents: 4200}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteEntry(ctx, e2.ID, "u1", "家委妈妈"); err != nil {
		t.Fatal(err)
	}

	detail, err := store.GetLedgerDetail(ctx, l.ID, RoleOwner, true)
	if err != nil {
		t.Fatal(err)
	}
	// 5 audit logs: create income, create e, update e, create e2, delete e2
	if len(detail.AuditLogs) != 5 {
		t.Fatalf("expected 5 audit logs, got %d", len(detail.AuditLogs))
	}
	if detail.AuditLogs[0].Action != "delete_entry" {
		t.Fatalf("latest audit log action = %q, want delete_entry", detail.AuditLogs[0].Action)
	}

	// 批量添加成员
	if err := store.AddMembers(ctx, l.ID, "u1", []AddMemberInput{
		{UserID: "u2", DisplayName: "小明妈妈"},
		{UserID: "u3", DisplayName: "小红爸爸"},
	}); err != nil {
		t.Fatal(err)
	}
	members, _ := store.ListMembers(ctx, l.ID)
	if len(members) != 3 {
		t.Fatalf("expected 3 members, got %d", len(members))
	}

	// 结转新学期（默认带入余额与「上学期结余」）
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
	if d2.Summary.BalanceCents != 430000-7200 {
		t.Fatalf("carried balance = %d, want %d", d2.Summary.BalanceCents, 430000-7200)
	}
	if len(d2.Entries) != 1 || d2.Entries[0].Title != "上学期结余" {
		t.Fatalf("expected carry entry titled 上学期结余, got %+v", d2.Entries)
	}

	// 跨年级结转默认标题「上学年结余」
	l3, err := store.CreateLedger(ctx, CreateLedgerInput{
		OwnerID:           "u1",
		OwnerName:         "家委妈妈",
		Name:              "三班",
		Grade:             "二年级",
		Semester:          "上学期",
		StudentCount:      43,
		CarryFromLedgerID: l.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	d3, _ := store.GetLedgerDetail(ctx, l3.ID, RoleOwner, false)
	if len(d3.Entries) != 1 || d3.Entries[0].Title != "上学年结余" {
		t.Fatalf("expected carry entry titled 上学年结余, got %+v", d3.Entries)
	}
}

func TestPublicShareIncludesAuditLogs(t *testing.T) {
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
		OwnerID:   "u1",
		OwnerName: "家委",
		Name:      "三班",
		Grade:     "一年级",
		Semester:  "上学期",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = store.CreateEntry(ctx, l.ID, "u1", "家委", UpsertEntryInput{
		Kind:       "income",
		Title:      "收班费",
		OccurredOn: "2026-09-01",
		Items:      []UpsertEntryItemInput{{Title: "每人100", Quantity: 10, UnitPriceCents: 10000}},
	})
	sh, _ := store.CreateShare(ctx, l.ID, "u1", "8899", 7, true)

	// Unlock
	req := httptest.NewRequest("POST", "/api/classfee/s/"+sh.Token+"/unlock", bytes.NewBufferString(`{"code":"8899"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	cookies := rec.Result().Cookies()

	// Unlocked response includes auditLogs
	req = httptest.NewRequest("GET", "/api/classfee/s/"+sh.Token, nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	logs, ok := resp["auditLogs"].([]any)
	if !ok || len(logs) != 1 {
		t.Fatalf("expected 1 audit log in public share response, got %v", resp["auditLogs"])
	}
}

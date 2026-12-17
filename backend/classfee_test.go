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

func TestClassTermsAuditAndShareSwitching(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()
	cls, err := store.CreateClass(ctx, "u1", "家委妈妈", "三班", 43, "")
	if err != nil {
		t.Fatal(err)
	}

	// 编辑班级信息
	cls, err = store.UpdateClass(ctx, cls.ID, "u1", "实验三班", 44, "备注")
	if err != nil || cls.Name != "实验三班" || cls.StudentCount != 44 {
		t.Fatalf("UpdateClass failed: %+v, err=%v", cls, err)
	}

	// 创建第一个学期：一年级上学期
	t1, err := store.CreateTerm(ctx, CreateTermInput{
		ClassID:   cls.ID,
		ActorID:   "u1",
		ActorName: "家委妈妈",
		Grade:     "一年级",
		Semester:  "上学期",
	})
	if err != nil {
		t.Fatal(err)
	}

	// 记入期初班费与一笔支出
	_, err = store.CreateEntry(ctx, t1.ID, "u1", "家委妈妈", UpsertEntryInput{
		Kind:       "income",
		Title:      "期初班费",
		Category:   "班费收取",
		OccurredOn: "2026-09-01",
		Items:      []UpsertEntryItemInput{{Title: "每人100", Quantity: 43, UnitPriceCents: 10000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	e, err := store.CreateEntry(ctx, t1.ID, "u1", "家委妈妈", UpsertEntryInput{
		Kind:       "expense",
		Title:      "跳蚤市场",
		Category:   "活动演出",
		OccurredOn: "2026-10-20",
		Items:      []UpsertEntryItemInput{{Title: "地垫", Quantity: 2, UnitPriceCents: 3600, Payer: "葛宸冰家长"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteEntry(ctx, e.ID, "u1", "家委妈妈"); err != nil {
		t.Fatal(err)
	}

	// 校验数量为 0 被拦截
	if _, err := store.CreateEntry(ctx, t1.ID, "u1", "家委妈妈", UpsertEntryInput{
		Kind:       "expense",
		Title:      "数量为零",
		OccurredOn: "2026-10-21",
		Items:      []UpsertEntryItemInput{{Title: "测试", Quantity: 0, UnitPriceCents: 100}},
	}); err == nil {
		t.Fatal("expected error for quantity 0")
	}

	// 校验未来日期被拦截
	future := time.Now().UTC().Add(48 * time.Hour).Format("2006-01-02")
	if _, err := store.CreateEntry(ctx, t1.ID, "u1", "家委妈妈", UpsertEntryInput{
		Kind:       "expense",
		Title:      "未来",
		OccurredOn: future,
		Items:      []UpsertEntryItemInput{{Title: "a", Quantity: 1, UnitPriceCents: 100}},
	}); err == nil {
		t.Fatal("expected error for future date")
	}

	// 创建第二个学期：一年级下学期（自动带入 t1 余额和默认标题「上期结余」）
	t2, err := store.CreateTerm(ctx, CreateTermInput{
		ClassID:         cls.ID,
		ActorID:         "u1",
		ActorName:       "家委妈妈",
		Grade:           "一年级",
		Semester:        "下学期",
		CarryFromTermID: t1.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	d2, err := store.GetTermDetail(ctx, t2.ID, RoleOwner, false)
	if err != nil {
		t.Fatal(err)
	}
	if d2.Summary.BalanceCents != 430000 || len(d2.Entries) != 1 || d2.Entries[0].Title != "上期结余" {
		t.Fatalf("unexpected t2 detail: bal=%d, entries=%+v", d2.Summary.BalanceCents, d2.Entries)
	}

	// 跨年级：二年级上学期（默认标题「上期结余」）
	t3, err := store.CreateTerm(ctx, CreateTermInput{
		ClassID:         cls.ID,
		ActorID:         "u1",
		ActorName:       "家委妈妈",
		Grade:           "二年级",
		Semester:        "上学期",
		CarryFromTermID: t2.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	d3, _ := store.GetTermDetail(ctx, t3.ID, RoleOwner, false)
	if len(d3.Entries) != 1 || d3.Entries[0].Title != "上期结余" {
		t.Fatalf("expected 上期结余, got %+v", d3.Entries)
	}

	// 负余额结转测试：在 t3 中发生超支，使余额变为 -50.00 元，结转到 t4 后余额应为 -5000 分
	if _, err := store.CreateEntry(ctx, t3.ID, "u1", "家委妈妈", UpsertEntryInput{
		Kind:       "expense",
		Title:      "大型活动",
		Category:   "活动演出",
		OccurredOn: "2026-10-01",
		Items:      []UpsertEntryItemInput{{Title: "场地费", Quantity: 1, UnitPriceCents: 435000}},
	}); err != nil {
		t.Fatal(err)
	}
	t4, err := store.CreateTerm(ctx, CreateTermInput{
		ClassID:         cls.ID,
		ActorID:         "u1",
		ActorName:       "家委妈妈",
		Grade:           "二年级",
		Semester:        "下学期",
		CarryFromTermID: t3.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	d4, err := store.GetTermDetail(ctx, t4.ID, RoleOwner, false)
	if err != nil {
		t.Fatal(err)
	}
	if d4.Summary.BalanceCents != -5000 || len(d4.Entries) != 1 || d4.Entries[0].Kind != "expense" || d4.Entries[0].Title != "上期结余" {
		t.Fatalf("negative carry-over failed: bal=%d, entries=%+v", d4.Summary.BalanceCents, d4.Entries)
	}

	// 班级级免登录公示：默认展示最新学期 t3，并支持通过 ?termId=t1 切换
	secret, _ := loadOrCreateSecret(dir)
	app := &App{store: store, people: newPeopleClient("http://core:8080", true), cookieSecret: secret, locks: newFailLimiter()}
	handler := app.routes(auth.Standalone("家委"))

	sh, err := store.CreateShare(ctx, cls.ID, "u1", "1234", 7, true)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/classfee/s/"+sh.Token+"/unlock", bytes.NewBufferString(`{"code":"1234"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	cookies := rec.Result().Cookies()

	// 默认返回最新学期 t4
	req = httptest.NewRequest("GET", "/api/classfee/s/"+sh.Token, nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	activeTerm := resp["activeTerm"].(map[string]any)
	if activeTerm["id"] != t4.ID {
		t.Fatalf("default activeTerm = %v, want %s", activeTerm["id"], t4.ID)
	}
	terms := resp["terms"].([]any)
	if len(terms) != 4 {
		t.Fatalf("expected 4 terms in share response, got %d", len(terms))
	}

	// 切换到 t1
	req = httptest.NewRequest("GET", "/api/classfee/s/"+sh.Token+"?termId="+t1.ID, nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var resp1 map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp1)
	activeTerm1 := resp1["activeTerm"].(map[string]any)
	if activeTerm1["id"] != t1.ID {
		t.Fatalf("switched activeTerm = %v, want %s", activeTerm1["id"], t1.ID)
	}
	logs1 := resp1["auditLogs"].([]any)
	if len(logs1) != 3 {
		t.Fatalf("expected 3 audit logs for t1, got %d", len(logs1))
	}
}

func TestSoftDeletePreservesData(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()
	cls, err := store.CreateClass(ctx, "u1", "家委妈妈", "二班", 40, "")
	if err != nil {
		t.Fatal(err)
	}
	t1, err := store.CreateTerm(ctx, CreateTermInput{
		ClassID:   cls.ID,
		ActorID:   "u1",
		ActorName: "家委妈妈",
		Grade:     "一年级",
		Semester:  "上学期",
	})
	if err != nil {
		t.Fatal(err)
	}
	t2, err := store.CreateTerm(ctx, CreateTermInput{
		ClassID:   cls.ID,
		ActorID:   "u1",
		ActorName: "家委妈妈",
		Grade:     "一年级",
		Semester:  "下学期",
	})
	if err != nil {
		t.Fatal(err)
	}
	e1, err := store.CreateEntry(ctx, t1.ID, "u1", "家委妈妈", UpsertEntryInput{
		Kind:       "income",
		Title:      "收班费",
		Category:   "班费收取",
		OccurredOn: "2026-09-01",
		Items:      []UpsertEntryItemInput{{Title: "收班费", Quantity: 40, UnitPriceCents: 10000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	e2, err := store.CreateEntry(ctx, t1.ID, "u1", "家委妈妈", UpsertEntryInput{
		Kind:       "expense",
		Title:      "买纸",
		Category:   "班级物资",
		OccurredOn: "2026-09-02",
		Items:      []UpsertEntryItemInput{{Title: "打印纸", Quantity: 1, UnitPriceCents: 3500}},
	})
	if err != nil {
		t.Fatal(err)
	}
	att, err := store.SaveAttachment(ctx, e2.ID, "u1", "receipt.jpg", "image/jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0})
	if err != nil {
		t.Fatal(err)
	}
	sh, err := store.CreateShare(ctx, cls.ID, "u1", "", 7, true)
	if err != nil {
		t.Fatal(err)
	}

	// 1. 假删除附件：接口查不到，但库记录和磁盘文件保留
	if err := store.DeleteAttachment(ctx, att.ID, "u1"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetAttachment(ctx, att.ID); err != errNotFound {
		t.Fatalf("expected errNotFound for deleted attachment, got %v", err)
	}
	var attDeletedAt string
	if err := store.db.QueryRow(`SELECT deleted_at FROM term_attachments WHERE id = ?`, att.ID).Scan(&attDeletedAt); err != nil || attDeletedAt == "" {
		t.Fatalf("expected soft-deleted attachment row, err=%v deleted_at=%q", err, attDeletedAt)
	}

	// 2. 假删除流水：明细和汇总不再计入，但库记录和明细项保留
	if err := store.DeleteEntry(ctx, e2.ID, "u1", "家委妈妈"); err != nil {
		t.Fatal(err)
	}
	d1, err := store.GetTermDetail(ctx, t1.ID, RoleOwner, true)
	if err != nil {
		t.Fatal(err)
	}
	if d1.Summary.EntryCount != 1 || d1.Summary.BalanceCents != 400000 {
		t.Fatalf("unexpected summary after entry soft delete: %+v", d1.Summary)
	}
	var entryDeletedAt string
	if err := store.db.QueryRow(`SELECT deleted_at FROM term_entries WHERE id = ?`, e2.ID).Scan(&entryDeletedAt); err != nil || entryDeletedAt == "" {
		t.Fatalf("expected soft-deleted entry row, err=%v deleted_at=%q", err, entryDeletedAt)
	}
	var itemCount int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM term_entry_items WHERE entry_id = ?`, e2.ID).Scan(&itemCount); err != nil || itemCount != 1 {
		t.Fatalf("expected entry items preserved, count=%d err=%v", itemCount, err)
	}

	// 3. 假删除学期：学期列表隐藏，但库中仍保留学期与流水
	if err := store.DeleteTerm(ctx, t1.ID, "u1"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetTerm(ctx, t1.ID); err != errNotFound {
		t.Fatalf("expected errNotFound for deleted term, got %v", err)
	}
	terms, err := store.ListTermsWithSummary(ctx, cls.ID)
	if err != nil || len(terms) != 1 || terms[0].ID != t2.ID {
		t.Fatalf("expected only t2 remaining, got %+v err=%v", terms, err)
	}
	var e1Count int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM term_entries WHERE id = ?`, e1.ID).Scan(&e1Count); err != nil || e1Count != 1 {
		t.Fatalf("expected e1 preserved in DB after term soft delete, count=%d err=%v", e1Count, err)
	}

	// 4. 假删除（解散）班级：列表与公示链接失效，但班级、学期、账单均保留
	if err := store.DeleteClass(ctx, cls.ID, "u1"); err != nil {
		t.Fatal(err)
	}
	classes, err := store.ListClasses(ctx, "u1")
	if err != nil || len(classes) != 0 {
		t.Fatalf("expected 0 classes after dissolve, got %d err=%v", len(classes), err)
	}
	if _, err := store.ShareByToken(ctx, sh.Token); err != errNotFound {
		t.Fatalf("expected share invalid after class dissolve, got %v", err)
	}
	var clsDeletedAt string
	if err := store.db.QueryRow(`SELECT deleted_at FROM classes WHERE id = ?`, cls.ID).Scan(&clsDeletedAt); err != nil || clsDeletedAt == "" {
		t.Fatalf("expected soft-deleted class row, err=%v deleted_at=%q", err, clsDeletedAt)
	}
}

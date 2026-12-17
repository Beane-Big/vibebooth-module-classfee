package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

var (
	errNotFound  = errors.New("not found")
	errForbidden = errors.New("forbidden")
)

var (
	defaultExpenseCategories = []string{"活动演出", "学习用品", "班级物资", "节日礼品", "餐饮零食", "其他"}
	defaultIncomeCategories  = []string{"班费收取", "学科余额", "上期结转", "退款返现", "其他"}
)

const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"
)

func canEditRole(role string) bool {
	return role == RoleOwner || role == RoleAdmin
}

type ClassInfo struct {
	ID                string   `json:"id"`
	OwnerID           string   `json:"ownerId"`
	OwnerName         string   `json:"ownerName"`
	Name              string   `json:"name"`
	StudentCount      int      `json:"studentCount"`
	Note              string   `json:"note"`
	ExpenseCategories []string `json:"expenseCategories"`
	IncomeCategories  []string `json:"incomeCategories"`
	MyRole            string   `json:"myRole,omitempty"`
	CreatedAt         string   `json:"createdAt"`
	UpdatedAt         string   `json:"updatedAt"`
}

type Term struct {
	ID        string `json:"id"`
	ClassID   string `json:"classId"`
	Grade     string `json:"grade"`
	Semester  string `json:"semester"`
	SortOrder int    `json:"sortOrder"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

func (t Term) Label() string {
	return t.Grade + t.Semester
}

type LedgerSummary struct {
	TotalIncomeCents      int64 `json:"totalIncomeCents"`
	TotalExpenseCents     int64 `json:"totalExpenseCents"`
	BalanceCents          int64 `json:"balanceCents"`
	PendingReimburseCents int64 `json:"pendingReimburseCents"`
	EntryCount            int   `json:"entryCount"`
}

type TermWithSummary struct {
	Term
	Summary LedgerSummary `json:"summary"`
}

type ClassWithTerms struct {
	ClassInfo
	Terms []TermWithSummary `json:"terms"`
}

type ClassMember struct {
	ClassID     string `json:"classId"`
	UserID      string `json:"userId"`
	Role        string `json:"role"`
	DisplayName string `json:"displayName"`
	Photo       string `json:"photo,omitempty"`
	JoinedAt    string `json:"joinedAt"`
}

type EntryItem struct {
	ID             string  `json:"id"`
	EntryID        string  `json:"entryId"`
	Title          string  `json:"title"`
	Quantity       float64 `json:"quantity"`
	UnitPriceCents int64   `json:"unitPriceCents"`
	Formula        string  `json:"formula"`
	AmountCents    int64   `json:"amountCents"`
	Payer          string  `json:"payer"`
	Reimbursed     bool    `json:"reimbursed"`
	ReimbursedAt   string  `json:"reimbursedAt"`
	Note           string  `json:"note"`
	SortOrder      int     `json:"sortOrder"`
}

type Attachment struct {
	ID          string `json:"id"`
	EntryID     string `json:"entryId"`
	TermID      string `json:"termId"`
	ClassID     string `json:"classId"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
	StorageName string `json:"-"`
	CreatedAt   string `json:"createdAt"`
}

type Entry struct {
	ID                  string       `json:"id"`
	TermID              string       `json:"termId"`
	ClassID             string       `json:"classId"`
	Kind                string       `json:"kind"` // "income" | "expense"
	Title               string       `json:"title"`
	Category            string       `json:"category"`
	OccurredOn          string       `json:"occurredOn"` // YYYY-MM-DD
	SortOrder           int          `json:"sortOrder"`
	Note                string       `json:"note"`
	TotalCents          int64        `json:"totalCents"`
	RunningBalanceCents int64        `json:"runningBalanceCents"`
	Items               []EntryItem  `json:"items"`
	Attachments         []Attachment `json:"attachments"`
	CreatedAt           string       `json:"createdAt"`
	UpdatedAt           string       `json:"updatedAt"`
}

type AuditLog struct {
	ID         string `json:"id"`
	TermID     string `json:"termId"`
	ClassID    string `json:"classId"`
	ActorID    string `json:"actorId"`
	ActorName  string `json:"actorName"`
	Action     string `json:"action"` // create_entry | update_entry | delete_entry | reimburse
	EntryID    string `json:"entryId"`
	EntryTitle string `json:"entryTitle"`
	Summary    string `json:"summary"`
	CreatedAt  string `json:"createdAt"`
}

type ReimburseItem struct {
	ItemID       string `json:"itemId"`
	EntryID      string `json:"entryId"`
	EntryTitle   string `json:"entryTitle"`
	OccurredOn   string `json:"occurredOn"`
	Title        string `json:"title"`
	Formula      string `json:"formula"`
	AmountCents  int64  `json:"amountCents"`
	Reimbursed   bool   `json:"reimbursed"`
	ReimbursedAt string `json:"reimbursedAt"`
	Note         string `json:"note"`
}

type PayerReimbursement struct {
	Payer           string          `json:"payer"`
	PendingCents    int64           `json:"pendingCents"`
	ReimbursedCents int64           `json:"reimbursedCents"`
	TotalCents      int64           `json:"totalCents"`
	PendingCount    int             `json:"pendingCount"`
	Items           []ReimburseItem `json:"items"`
}

type CategoryStat struct {
	Category    string `json:"category"`
	AmountCents int64  `json:"amountCents"`
	Count       int    `json:"count"`
}

type TermDetail struct {
	Class          ClassInfo            `json:"class"`
	Term           Term                 `json:"term"`
	Summary        LedgerSummary        `json:"summary"`
	Entries        []Entry              `json:"entries"`
	Reimbursements []PayerReimbursement `json:"reimbursements"`
	Categories     []CategoryStat       `json:"categories"`
	AuditLogs      []AuditLog           `json:"auditLogs"`
}

type ShareLink struct {
	ID              string `json:"id"`
	ClassID         string `json:"classId"`
	Token           string `json:"token"`
	Code            string `json:"code"`
	ExpiresAt       string `json:"expiresAt"`
	Revoked         bool   `json:"revoked"`
	ShowAttachments bool   `json:"showAttachments"`
	ViewCount       int    `json:"viewCount"`
	CreatedAt       string `json:"createdAt"`
}

func (s *ShareLink) IsExpired(now time.Time) bool {
	if s.Revoked {
		return true
	}
	if s.ExpiresAt == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, s.ExpiresAt)
	if err != nil {
		return false
	}
	return now.After(t)
}

type Store struct {
	db         *sql.DB
	receiptDir string
}

func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	receiptDir := filepath.Join(dataDir, "receipts")
	if err := os.MkdirAll(receiptDir, 0o755); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dataDir, "classfee.db")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, receiptDir: receiptDir}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS classes (
	id TEXT PRIMARY KEY,
	owner_id TEXT NOT NULL,
	owner_name TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL,
	student_count INTEGER NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	expense_categories TEXT NOT NULL DEFAULT '',
	income_categories TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	deleted_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_classes_owner ON classes(owner_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS class_members (
	class_id TEXT NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	user_id TEXT NOT NULL,
	role TEXT NOT NULL CHECK(role IN ('owner', 'admin', 'member')),
	display_name TEXT NOT NULL DEFAULT '',
	joined_at TEXT NOT NULL,
	PRIMARY KEY (class_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_class_members_user ON class_members(user_id);

CREATE TABLE IF NOT EXISTS terms (
	id TEXT PRIMARY KEY,
	class_id TEXT NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	grade TEXT NOT NULL,
	semester TEXT NOT NULL,
	sort_order INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	deleted_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_terms_class ON terms(class_id, sort_order DESC, created_at DESC);

CREATE TABLE IF NOT EXISTS term_entries (
	id TEXT PRIMARY KEY,
	term_id TEXT NOT NULL REFERENCES terms(id) ON DELETE CASCADE,
	class_id TEXT NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	kind TEXT NOT NULL CHECK(kind IN ('income', 'expense')),
	title TEXT NOT NULL,
	category TEXT NOT NULL DEFAULT '',
	occurred_on TEXT NOT NULL,
	sort_order INTEGER NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	deleted_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_term_entries_term ON term_entries(term_id, occurred_on, sort_order, created_at);

CREATE TABLE IF NOT EXISTS term_entry_items (
	id TEXT PRIMARY KEY,
	entry_id TEXT NOT NULL REFERENCES term_entries(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	quantity REAL NOT NULL DEFAULT 1,
	unit_price_cents INTEGER NOT NULL DEFAULT 0,
	formula TEXT NOT NULL DEFAULT '',
	amount_cents INTEGER NOT NULL,
	payer TEXT NOT NULL DEFAULT '',
	reimbursed INTEGER NOT NULL DEFAULT 0,
	reimbursed_at TEXT NOT NULL DEFAULT '',
	note TEXT NOT NULL DEFAULT '',
	sort_order INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_term_entry_items_entry ON term_entry_items(entry_id, sort_order);

CREATE TABLE IF NOT EXISTS term_attachments (
	id TEXT PRIMARY KEY,
	entry_id TEXT NOT NULL REFERENCES term_entries(id) ON DELETE CASCADE,
	term_id TEXT NOT NULL REFERENCES terms(id) ON DELETE CASCADE,
	class_id TEXT NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	filename TEXT NOT NULL,
	content_type TEXT NOT NULL,
	size_bytes INTEGER NOT NULL,
	storage_name TEXT NOT NULL,
	created_at TEXT NOT NULL,
	deleted_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_term_attachments_entry ON term_attachments(entry_id, created_at);
CREATE INDEX IF NOT EXISTS idx_term_attachments_term ON term_attachments(term_id);
CREATE INDEX IF NOT EXISTS idx_term_attachments_class ON term_attachments(class_id);

CREATE TABLE IF NOT EXISTS class_shares (
	id TEXT PRIMARY KEY,
	class_id TEXT NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	token TEXT NOT NULL UNIQUE,
	code TEXT NOT NULL DEFAULT '',
	expires_at TEXT NOT NULL DEFAULT '',
	revoked INTEGER NOT NULL DEFAULT 0,
	show_attachments INTEGER NOT NULL DEFAULT 1,
	view_count INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_class_shares_class ON class_shares(class_id, created_at DESC);

CREATE TABLE IF NOT EXISTS term_audit_logs (
	id TEXT PRIMARY KEY,
	term_id TEXT NOT NULL REFERENCES terms(id) ON DELETE CASCADE,
	class_id TEXT NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
	actor_id TEXT NOT NULL,
	actor_name TEXT NOT NULL DEFAULT '',
	action TEXT NOT NULL,
	entry_id TEXT NOT NULL DEFAULT '',
	entry_title TEXT NOT NULL DEFAULT '',
	summary TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_term_audit_logs_term ON term_audit_logs(term_id, created_at DESC);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	for _, tbl := range []string{"classes", "terms", "term_entries", "term_attachments"} {
		if err := s.ensureColumn(tbl, "deleted_at", "TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	return s.migrateFromLegacyLedgers()
}

func (s *Store) ensureColumn(table, column, colDef string) error {
	rows, err := s.db.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = s.db.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, table, column, colDef))
	return err
}

// migrateFromLegacyLedgers 将 v0.1~v0.3 的 ledgers 表平滑迁移到新的 classes -> terms 结构。
func (s *Store) migrateFromLegacyLedgers() error {
	var hasLegacy int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='ledgers'`).Scan(&hasLegacy); err != nil || hasLegacy == 0 {
		return nil
	}
	var classCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM classes`).Scan(&classCount); err != nil || classCount > 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
		INSERT OR IGNORE INTO classes (id, owner_id, owner_name, name, student_count, note, expense_categories, income_categories, created_at, updated_at)
		SELECT id, owner_id, owner_name, name, student_count, note, expense_categories, income_categories, created_at, updated_at FROM ledgers
	`)
	if err != nil {
		return err
	}
	_, _ = tx.Exec(`
		INSERT OR IGNORE INTO class_members (class_id, user_id, role, display_name, joined_at)
		SELECT ledger_id, user_id, role, display_name, joined_at FROM ledger_members
	`)
	_, _ = tx.Exec(`
		INSERT OR IGNORE INTO class_members (class_id, user_id, role, display_name, joined_at)
		SELECT id, owner_id, 'owner', owner_name, created_at FROM classes
	`)
	_, err = tx.Exec(`
		INSERT OR IGNORE INTO terms (id, class_id, grade, semester, sort_order, created_at, updated_at)
		SELECT id, id, CASE WHEN grade != '' THEN grade ELSE '一年级' END, CASE WHEN semester != '' THEN semester ELSE '上学期' END, 0, created_at, updated_at FROM ledgers
	`)
	if err != nil {
		return err
	}
	_, _ = tx.Exec(`
		INSERT OR IGNORE INTO term_entries (id, term_id, class_id, kind, title, category, occurred_on, sort_order, note, created_at, updated_at)
		SELECT id, ledger_id, ledger_id, kind, title, category, occurred_on, sort_order, note, created_at, updated_at FROM entries
	`)
	_, _ = tx.Exec(`
		INSERT OR IGNORE INTO term_entry_items (id, entry_id, title, quantity, unit_price_cents, formula, amount_cents, payer, reimbursed, reimbursed_at, note, sort_order)
		SELECT id, entry_id, title, quantity, unit_price_cents, formula, amount_cents, payer, reimbursed, reimbursed_at, note, sort_order FROM entry_items
	`)
	_, _ = tx.Exec(`
		INSERT OR IGNORE INTO term_attachments (id, entry_id, term_id, class_id, filename, content_type, size_bytes, storage_name, created_at)
		SELECT id, entry_id, ledger_id, ledger_id, filename, content_type, size_bytes, storage_name, created_at FROM attachments
	`)
	_, _ = tx.Exec(`
		INSERT OR IGNORE INTO class_shares (id, class_id, token, code, expires_at, revoked, show_attachments, view_count, created_at)
		SELECT id, ledger_id, token, code, expires_at, revoked, show_attachments, view_count, created_at FROM shares
	`)
	_, _ = tx.Exec(`
		INSERT OR IGNORE INTO term_audit_logs (id, term_id, class_id, actor_id, actor_name, action, entry_id, entry_title, summary, created_at)
		SELECT id, ledger_id, ledger_id, actor_id, actor_name, action, entry_id, entry_title, summary, created_at FROM audit_logs
	`)
	return tx.Commit()
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func randomHex(bytesLen int) (string, error) {
	b := make([]byte, bytesLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func parseCategories(raw string, fallback []string) []string {
	if strings.TrimSpace(raw) == "" {
		out := make([]string, len(fallback))
		copy(out, fallback)
		return out
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err != nil || len(list) == 0 {
		out := make([]string, len(fallback))
		copy(out, fallback)
		return out
	}
	return list
}

func encodeCategories(list []string, fallback []string) string {
	cleaned := make([]string, 0, len(list))
	seen := map[string]bool{}
	for _, s := range list {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		cleaned = append(cleaned, s)
	}
	if len(cleaned) == 0 {
		cleaned = fallback
	}
	b, _ := json.Marshal(cleaned)
	return string(b)
}

type sqlExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func insertAuditLog(ctx context.Context, ex sqlExecer, termID, classID, actorID, actorName, action, entryID, entryTitle, summary, createdAt string) error {
	if strings.TrimSpace(actorName) == "" {
		actorName = actorID
	}
	_, err := ex.ExecContext(ctx, `
		INSERT INTO term_audit_logs (id, term_id, class_id, actor_id, actor_name, action, entry_id, entry_title, summary, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, uuid.NewString(), termID, classID, actorID, actorName, action, entryID, entryTitle, summary, createdAt)
	return err
}

func (s *Store) MemberRole(ctx context.Context, classID, userID string) (string, error) {
	var role string
	err := s.db.QueryRowContext(ctx, `
		SELECT m.role FROM class_members m
		JOIN classes c ON c.id = m.class_id
		WHERE m.class_id = ? AND m.user_id = ? AND c.deleted_at = ''
	`, classID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		var exists int
		if e2 := s.db.QueryRowContext(ctx, `SELECT 1 FROM classes WHERE id = ? AND deleted_at = ''`, classID).Scan(&exists); errors.Is(e2, sql.ErrNoRows) {
			return "", errNotFound
		}
		return "", errForbidden
	}
	return role, err
}

func (s *Store) GetClass(ctx context.Context, classID string) (*ClassInfo, error) {
	var c ClassInfo
	var expRaw, incRaw string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, owner_id, owner_name, name, student_count, note, expense_categories, income_categories, created_at, updated_at
		FROM classes WHERE id = ? AND deleted_at = ''
	`, classID).Scan(&c.ID, &c.OwnerID, &c.OwnerName, &c.Name, &c.StudentCount, &c.Note, &expRaw, &incRaw, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	c.ExpenseCategories = parseCategories(expRaw, defaultExpenseCategories)
	c.IncomeCategories = parseCategories(incRaw, defaultIncomeCategories)
	return &c, nil
}

func (s *Store) ListClasses(ctx context.Context, userID string) ([]ClassWithTerms, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.owner_id, c.owner_name, c.name, c.student_count, c.note,
		       c.expense_categories, c.income_categories, c.created_at, c.updated_at, m.role
		FROM classes c
		JOIN class_members m ON m.class_id = c.id
		WHERE m.user_id = ? AND c.deleted_at = ''
		ORDER BY c.updated_at DESC, c.created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ClassWithTerms{}
	for rows.Next() {
		var c ClassInfo
		var expRaw, incRaw, role string
		if err := rows.Scan(
			&c.ID, &c.OwnerID, &c.OwnerName, &c.Name, &c.StudentCount, &c.Note,
			&expRaw, &incRaw, &c.CreatedAt, &c.UpdatedAt, &role,
		); err != nil {
			return nil, err
		}
		c.ExpenseCategories = parseCategories(expRaw, defaultExpenseCategories)
		c.IncomeCategories = parseCategories(incRaw, defaultIncomeCategories)
		c.MyRole = role
		out = append(out, ClassWithTerms{ClassInfo: c, Terms: []TermWithSummary{}})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range out {
		terms, err := s.ListTermsWithSummary(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Terms = terms
	}
	return out, nil
}

func (s *Store) ListTermsWithSummary(ctx context.Context, classID string) ([]TermWithSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, class_id, grade, semester, sort_order, created_at, updated_at
		FROM terms WHERE class_id = ? AND deleted_at = ''
		ORDER BY sort_order DESC, created_at DESC
	`, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TermWithSummary{}
	for rows.Next() {
		var t Term
		if err := rows.Scan(&t.ID, &t.ClassID, &t.Grade, &t.Semester, &t.SortOrder, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, TermWithSummary{Term: t})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		sum, err := s.termSummary(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Summary = sum
	}
	return out, nil
}

func (s *Store) termSummary(ctx context.Context, termID string) (LedgerSummary, error) {
	var sum LedgerSummary
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM term_entries WHERE term_id = ? AND deleted_at = ''`, termID).Scan(&sum.EntryCount); err != nil {
		return sum, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.kind, i.amount_cents, i.payer, i.reimbursed
		FROM term_entry_items i
		JOIN term_entries e ON e.id = i.entry_id
		WHERE e.term_id = ? AND e.deleted_at = ''
	`, termID)
	if err != nil {
		return sum, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, payer string
		var cents int64
		var reimbursed int
		if err := rows.Scan(&kind, &cents, &payer, &reimbursed); err != nil {
			return sum, err
		}
		if kind == "income" {
			sum.TotalIncomeCents += cents
		} else {
			sum.TotalExpenseCents += cents
			if strings.TrimSpace(payer) != "" && reimbursed == 0 {
				sum.PendingReimburseCents += cents
			}
		}
	}
	sum.BalanceCents = sum.TotalIncomeCents - sum.TotalExpenseCents
	return sum, rows.Err()
}

func (s *Store) CreateClass(ctx context.Context, ownerID, ownerName, name string, studentCount int, note string) (*ClassInfo, error) {
	now := nowISO()
	c := &ClassInfo{
		ID:                uuid.NewString(),
		OwnerID:           ownerID,
		OwnerName:         ownerName,
		Name:              strings.TrimSpace(name),
		StudentCount:      studentCount,
		Note:              strings.TrimSpace(note),
		ExpenseCategories: defaultExpenseCategories,
		IncomeCategories:  defaultIncomeCategories,
		MyRole:            RoleOwner,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO classes (id, owner_id, owner_name, name, student_count, note, expense_categories, income_categories, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, c.ID, c.OwnerID, c.OwnerName, c.Name, c.StudentCount, c.Note,
		encodeCategories(defaultExpenseCategories, defaultExpenseCategories),
		encodeCategories(defaultIncomeCategories, defaultIncomeCategories),
		c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO class_members (class_id, user_id, role, display_name, joined_at)
		VALUES (?, ?, 'owner', ?, ?)
	`, c.ID, c.OwnerID, c.OwnerName, now)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Store) UpdateClass(ctx context.Context, classID, userID, name string, studentCount int, note string) (*ClassInfo, error) {
	role, err := s.MemberRole(ctx, classID, userID)
	if err != nil {
		return nil, err
	}
	if role != RoleOwner {
		return nil, errForbidden
	}
	c, err := s.GetClass(ctx, classID)
	if err != nil {
		return nil, err
	}
	c.Name = strings.TrimSpace(name)
	c.StudentCount = studentCount
	c.Note = strings.TrimSpace(note)
	c.MyRole = role
	c.UpdatedAt = nowISO()
	_, err = s.db.ExecContext(ctx, `
		UPDATE classes SET name = ?, student_count = ?, note = ?, updated_at = ? WHERE id = ?
	`, c.Name, c.StudentCount, c.Note, c.UpdatedAt, c.ID)
	return c, err
}

func (s *Store) UpdateCategories(ctx context.Context, classID, userID string, expenseCats, incomeCats []string) (*ClassInfo, error) {
	role, err := s.MemberRole(ctx, classID, userID)
	if err != nil {
		return nil, err
	}
	if !canEditRole(role) {
		return nil, errForbidden
	}
	c, err := s.GetClass(ctx, classID)
	if err != nil {
		return nil, err
	}
	expJSON := encodeCategories(expenseCats, defaultExpenseCategories)
	incJSON := encodeCategories(incomeCats, defaultIncomeCategories)
	c.ExpenseCategories = parseCategories(expJSON, defaultExpenseCategories)
	c.IncomeCategories = parseCategories(incJSON, defaultIncomeCategories)
	c.MyRole = role
	c.UpdatedAt = nowISO()
	_, err = s.db.ExecContext(ctx, `
		UPDATE classes SET expense_categories = ?, income_categories = ?, updated_at = ? WHERE id = ?
	`, expJSON, incJSON, c.UpdatedAt, c.ID)
	return c, err
}

func (s *Store) DeleteClass(ctx context.Context, classID, userID string) error {
	role, err := s.MemberRole(ctx, classID, userID)
	if err != nil {
		return err
	}
	if role != RoleOwner {
		return errForbidden
	}
	now := nowISO()
	_, err = s.db.ExecContext(ctx, `UPDATE classes SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at = ''`, now, now, classID)
	return err
}

// --- Terms ---

type CreateTermInput struct {
	ClassID           string
	ActorID           string
	ActorName         string
	Grade             string
	Semester          string
	CarryFromTermID   string
	CarryTitle        string
	CarryBalanceCents *int64
}

func (s *Store) GetTerm(ctx context.Context, termID string) (*Term, error) {
	var t Term
	err := s.db.QueryRowContext(ctx, `
		SELECT t.id, t.class_id, t.grade, t.semester, t.sort_order, t.created_at, t.updated_at
		FROM terms t
		JOIN classes c ON c.id = t.class_id
		WHERE t.id = ? AND t.deleted_at = '' AND c.deleted_at = ''
	`, termID).Scan(&t.ID, &t.ClassID, &t.Grade, &t.Semester, &t.SortOrder, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) CreateTerm(ctx context.Context, in CreateTermInput) (*Term, error) {
	role, err := s.MemberRole(ctx, in.ClassID, in.ActorID)
	if err != nil {
		return nil, err
	}
	if !canEditRole(role) {
		return nil, errForbidden
	}
	grade := strings.TrimSpace(in.Grade)
	semester := strings.TrimSpace(in.Semester)
	if grade == "" || semester == "" {
		return nil, errors.New("请选择或填写年级和学期")
	}

	var carryCents int64
	var carryTitle string
	if in.CarryFromTermID != "" {
		src, err := s.GetTerm(ctx, in.CarryFromTermID)
		if err != nil {
			return nil, err
		}
		if src.ClassID != in.ClassID {
			return nil, errForbidden
		}
		if in.CarryBalanceCents != nil {
			carryCents = *in.CarryBalanceCents
		} else {
			sum, err := s.termSummary(ctx, src.ID)
			if err != nil {
				return nil, err
			}
			carryCents = sum.BalanceCents
		}
		carryTitle = strings.TrimSpace(in.CarryTitle)
		if carryTitle == "" {
			carryTitle = "上期结余"
		}
	}

	now := nowISO()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var maxOrder int
	_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order), -1) + 1 FROM terms WHERE class_id = ? AND deleted_at = ''`, in.ClassID).Scan(&maxOrder)

	t := &Term{
		ID:        uuid.NewString(),
		ClassID:   in.ClassID,
		Grade:     grade,
		Semester:  semester,
		SortOrder: maxOrder,
		CreatedAt: now,
		UpdatedAt: now,
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO terms (id, class_id, grade, semester, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, t.ID, t.ClassID, t.Grade, t.Semester, t.SortOrder, t.CreatedAt, t.UpdatedAt)
	if err != nil {
		return nil, err
	}

	if carryCents != 0 {
		today := time.Now().Format("2006-01-02")
		eid := uuid.NewString()
		kind := "income"
		absCents := carryCents
		if carryCents < 0 {
			kind = "expense"
			absCents = -carryCents
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO term_entries (id, term_id, class_id, kind, title, category, occurred_on, sort_order, note, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, '上期结转', ?, 0, '', ?, ?)
		`, eid, t.ID, t.ClassID, kind, carryTitle, today, now, now)
		if err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO term_entry_items (id, entry_id, title, quantity, unit_price_cents, formula, amount_cents, payer, reimbursed, reimbursed_at, note, sort_order)
			VALUES (?, ?, ?, 1, ?, '', ?, '', 0, '', '', 0)
		`, uuid.NewString(), eid, carryTitle, absCents, absCents)
		if err != nil {
			return nil, err
		}
		_ = insertAuditLog(ctx, tx, t.ID, t.ClassID, in.ActorID, in.ActorName, "create_entry", eid, carryTitle,
			fmt.Sprintf("结转%s「%s」%s¥%s", kindCN(kind), carryTitle, kindSign(kind), formatYuan(absCents)), now)
	}

	_, _ = tx.ExecContext(ctx, `UPDATE classes SET updated_at = ? WHERE id = ?`, now, in.ClassID)
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *Store) UpdateTerm(ctx context.Context, termID, userID, grade, semester string) (*Term, error) {
	t, err := s.GetTerm(ctx, termID)
	if err != nil {
		return nil, err
	}
	role, err := s.MemberRole(ctx, t.ClassID, userID)
	if err != nil {
		return nil, err
	}
	if !canEditRole(role) {
		return nil, errForbidden
	}
	t.Grade = strings.TrimSpace(grade)
	t.Semester = strings.TrimSpace(semester)
	if t.Grade == "" || t.Semester == "" {
		return nil, errors.New("请填写年级和学期")
	}
	t.UpdatedAt = nowISO()
	_, err = s.db.ExecContext(ctx, `UPDATE terms SET grade = ?, semester = ?, updated_at = ? WHERE id = ? AND deleted_at = ''`, t.Grade, t.Semester, t.UpdatedAt, t.ID)
	return t, err
}

func (s *Store) DeleteTerm(ctx context.Context, termID, userID string) error {
	t, err := s.GetTerm(ctx, termID)
	if err != nil {
		return err
	}
	role, err := s.MemberRole(ctx, t.ClassID, userID)
	if err != nil {
		return err
	}
	if role != RoleOwner {
		return errForbidden
	}
	now := nowISO()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE terms SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at = ''`, now, now, termID); err != nil {
		return err
	}
	_, _ = tx.ExecContext(ctx, `UPDATE classes SET updated_at = ? WHERE id = ?`, now, t.ClassID)
	return tx.Commit()
}

// --- Class Members ---

func (s *Store) ListMembers(ctx context.Context, classID string) ([]ClassMember, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT class_id, user_id, role, display_name, joined_at
		FROM class_members WHERE class_id = ?
		ORDER BY CASE role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END, joined_at ASC
	`, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClassMember{}
	for rows.Next() {
		var m ClassMember
		if err := rows.Scan(&m.ClassID, &m.UserID, &m.Role, &m.DisplayName, &m.JoinedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

type AddMemberInput struct {
	UserID      string `json:"userId"`
	DisplayName string `json:"displayName"`
}

func (s *Store) AddMembers(ctx context.Context, classID, actorID string, list []AddMemberInput) error {
	role, err := s.MemberRole(ctx, classID, actorID)
	if err != nil {
		return err
	}
	if role != RoleOwner {
		return errForbidden
	}
	if len(list) == 0 {
		return errors.New("请选择成员")
	}
	now := nowISO()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, m := range list {
		uid := strings.TrimSpace(m.UserID)
		if uid == "" {
			continue
		}
		_, err = tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO class_members (class_id, user_id, role, display_name, joined_at)
			VALUES (?, ?, 'member', ?, ?)
		`, classID, uid, strings.TrimSpace(m.DisplayName), now)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) SetMemberRole(ctx context.Context, classID, actorID, targetUserID, newRole string) error {
	role, err := s.MemberRole(ctx, classID, actorID)
	if err != nil {
		return err
	}
	if role != RoleOwner {
		return errForbidden
	}
	if targetUserID == actorID {
		return errors.New("不能修改创建者自身角色")
	}
	if newRole != RoleAdmin && newRole != RoleMember {
		return errors.New("角色只能是 admin 或 member")
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE class_members SET role = ? WHERE class_id = ? AND user_id = ? AND role != 'owner'
	`, newRole, classID, targetUserID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	return nil
}

func (s *Store) RemoveMember(ctx context.Context, classID, actorID, targetUserID string) error {
	role, err := s.MemberRole(ctx, classID, actorID)
	if err != nil {
		return err
	}
	if role != RoleOwner {
		return errForbidden
	}
	if targetUserID == actorID {
		return errors.New("创建者不能移除自己")
	}
	_, err = s.db.ExecContext(ctx, `
		DELETE FROM class_members WHERE class_id = ? AND user_id = ? AND role != 'owner'
	`, classID, targetUserID)
	return err
}

func (s *Store) LeaveClass(ctx context.Context, classID, userID string) error {
	role, err := s.MemberRole(ctx, classID, userID)
	if err != nil {
		return err
	}
	if role == RoleOwner {
		return errors.New("创建者不能直接退出班级，可选择解散班级")
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM class_members WHERE class_id = ? AND user_id = ?`, classID, userID)
	return err
}

// --- Audit Logs ---

func (s *Store) ListAuditLogs(ctx context.Context, termID string) ([]AuditLog, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, term_id, class_id, actor_id, actor_name, action, entry_id, entry_title, summary, created_at
		FROM term_audit_logs WHERE term_id = ?
		ORDER BY created_at DESC, rowid DESC
		LIMIT 500
	`, termID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditLog{}
	for rows.Next() {
		var a AuditLog
		if err := rows.Scan(&a.ID, &a.TermID, &a.ClassID, &a.ActorID, &a.ActorName, &a.Action, &a.EntryID, &a.EntryTitle, &a.Summary, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// --- Term Detail ---

func (s *Store) GetTermDetail(ctx context.Context, termID, viewerRole string, includeAttachments bool) (*TermDetail, error) {
	t, err := s.GetTerm(ctx, termID)
	if err != nil {
		return nil, err
	}
	c, err := s.GetClass(ctx, t.ClassID)
	if err != nil {
		return nil, err
	}
	c.MyRole = viewerRole

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, term_id, class_id, kind, title, category, occurred_on, sort_order, note, created_at, updated_at
		FROM term_entries WHERE term_id = ? AND deleted_at = ''
		ORDER BY occurred_on ASC, sort_order ASC, created_at ASC
	`, termID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []Entry{}
	entryIdx := map[string]int{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.TermID, &e.ClassID, &e.Kind, &e.Title, &e.Category, &e.OccurredOn, &e.SortOrder, &e.Note, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		e.Items = []EntryItem{}
		e.Attachments = []Attachment{}
		entryIdx[e.ID] = len(entries)
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	itemRows, err := s.db.QueryContext(ctx, `
		SELECT i.id, i.entry_id, i.title, i.quantity, i.unit_price_cents, i.formula, i.amount_cents, i.payer, i.reimbursed, i.reimbursed_at, i.note, i.sort_order
		FROM term_entry_items i
		JOIN term_entries e ON e.id = i.entry_id
		WHERE e.term_id = ? AND e.deleted_at = ''
		ORDER BY i.sort_order ASC, i.rowid ASC
	`, termID)
	if err != nil {
		return nil, err
	}
	defer itemRows.Close()

	for itemRows.Next() {
		var it EntryItem
		var reim int
		if err := itemRows.Scan(&it.ID, &it.EntryID, &it.Title, &it.Quantity, &it.UnitPriceCents, &it.Formula, &it.AmountCents, &it.Payer, &reim, &it.ReimbursedAt, &it.Note, &it.SortOrder); err != nil {
			return nil, err
		}
		if it.Quantity <= 0 {
			it.Quantity = 1
		}
		if it.UnitPriceCents == 0 && it.AmountCents > 0 && it.Quantity == 1 {
			it.UnitPriceCents = it.AmountCents
		}
		it.Reimbursed = reim != 0
		if idx, ok := entryIdx[it.EntryID]; ok {
			entries[idx].Items = append(entries[idx].Items, it)
			entries[idx].TotalCents += it.AmountCents
		}
	}
	if err := itemRows.Err(); err != nil {
		return nil, err
	}

	if includeAttachments {
		attRows, err := s.db.QueryContext(ctx, `
			SELECT id, entry_id, term_id, class_id, filename, content_type, size_bytes, storage_name, created_at
			FROM term_attachments WHERE term_id = ? AND deleted_at = ''
			ORDER BY created_at ASC
		`, termID)
		if err != nil {
			return nil, err
		}
		defer attRows.Close()
		for attRows.Next() {
			var a Attachment
			if err := attRows.Scan(&a.ID, &a.EntryID, &a.TermID, &a.ClassID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.StorageName, &a.CreatedAt); err != nil {
				return nil, err
			}
			if idx, ok := entryIdx[a.EntryID]; ok {
				entries[idx].Attachments = append(entries[idx].Attachments, a)
			}
		}
		if err := attRows.Err(); err != nil {
			return nil, err
		}
	}

	var sum LedgerSummary
	sum.EntryCount = len(entries)
	var running int64
	payerMap := map[string]*PayerReimbursement{}
	catMap := map[string]*CategoryStat{}

	for i := range entries {
		e := &entries[i]
		if e.Kind == "income" {
			sum.TotalIncomeCents += e.TotalCents
			running += e.TotalCents
		} else {
			sum.TotalExpenseCents += e.TotalCents
			running -= e.TotalCents

			cat := strings.TrimSpace(e.Category)
			if cat == "" {
				cat = "未分类"
			}
			cs := catMap[cat]
			if cs == nil {
				cs = &CategoryStat{Category: cat}
				catMap[cat] = cs
			}
			cs.AmountCents += e.TotalCents
			cs.Count++

			for _, it := range e.Items {
				payer := strings.TrimSpace(it.Payer)
				if payer == "" {
					continue
				}
				pr := payerMap[payer]
				if pr == nil {
					pr = &PayerReimbursement{Payer: payer, Items: []ReimburseItem{}}
					payerMap[payer] = pr
				}
				pr.TotalCents += it.AmountCents
				if it.Reimbursed {
					pr.ReimbursedCents += it.AmountCents
				} else {
					pr.PendingCents += it.AmountCents
					pr.PendingCount++
					sum.PendingReimburseCents += it.AmountCents
				}
				pr.Items = append(pr.Items, ReimburseItem{
					ItemID:       it.ID,
					EntryID:      e.ID,
					EntryTitle:   e.Title,
					OccurredOn:   e.OccurredOn,
					Title:        it.Title,
					Formula:      it.Formula,
					AmountCents:  it.AmountCents,
					Reimbursed:   it.Reimbursed,
					ReimbursedAt: it.ReimbursedAt,
					Note:         it.Note,
				})
			}
		}
		e.RunningBalanceCents = running
	}
	sum.BalanceCents = running

	reimbursements := make([]PayerReimbursement, 0, len(payerMap))
	for _, pr := range payerMap {
		reimbursements = append(reimbursements, *pr)
	}
	sort.Slice(reimbursements, func(i, j int) bool {
		if reimbursements[i].PendingCents != reimbursements[j].PendingCents {
			return reimbursements[i].PendingCents > reimbursements[j].PendingCents
		}
		return reimbursements[i].TotalCents > reimbursements[j].TotalCents
	})

	categories := make([]CategoryStat, 0, len(catMap))
	for _, cs := range catMap {
		categories = append(categories, *cs)
	}
	sort.Slice(categories, func(i, j int) bool {
		return categories[i].AmountCents > categories[j].AmountCents
	})

	auditLogs, err := s.ListAuditLogs(ctx, termID)
	if err != nil {
		return nil, err
	}

	return &TermDetail{
		Class:          *c,
		Term:           *t,
		Summary:        sum,
		Entries:        entries,
		Reimbursements: reimbursements,
		Categories:     categories,
		AuditLogs:      auditLogs,
	}, nil
}

// --- Entries ---

type UpsertEntryItemInput struct {
	Title          string  `json:"title"`
	Quantity       float64 `json:"quantity"`
	UnitPriceCents int64   `json:"unitPriceCents"`
	Formula        string  `json:"formula"`
	AmountCents    int64   `json:"amountCents"`
	Payer          string  `json:"payer"`
	Reimbursed     bool    `json:"reimbursed"`
	Note           string  `json:"note"`
}

type UpsertEntryInput struct {
	Kind       string                 `json:"kind"`
	Title      string                 `json:"title"`
	Category   string                 `json:"category"`
	OccurredOn string                 `json:"occurredOn"`
	Note       string                 `json:"note"`
	Items      []UpsertEntryItemInput `json:"items"`
}

func validateEntryInput(in *UpsertEntryInput) error {
	if in.Kind != "income" && in.Kind != "expense" {
		return errors.New("类型必须是 income 或 expense")
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return errors.New("请填写标题")
	}
	in.OccurredOn = strings.TrimSpace(in.OccurredOn)
	if _, err := time.Parse("2006-01-02", in.OccurredOn); err != nil {
		return errors.New("日期格式需为 YYYY-MM-DD")
	}
	maxDate := time.Now().UTC().Add(14 * time.Hour).Format("2006-01-02")
	if in.OccurredOn > maxDate {
		return errors.New("日期不能晚于今天")
	}
	if len(in.Items) == 0 {
		return errors.New("请至少填写一条明细")
	}
	for i := range in.Items {
		it := &in.Items[i]
		it.Title = strings.TrimSpace(it.Title)
		if it.Title == "" {
			return fmt.Errorf("请填写第 %d 条明细名称", i+1)
		}
		it.Formula = strings.TrimSpace(it.Formula)
		if it.Formula != "" {
			cents, err := EvalFormulaCents(it.Formula)
			if err != nil {
				return fmt.Errorf("第 %d 条明细算式错误：%w", i+1, err)
			}
			it.AmountCents = cents
			if it.Quantity <= 0 {
				it.Quantity = 1
			}
			if it.UnitPriceCents <= 0 {
				it.UnitPriceCents = cents
			}
		} else {
			if it.Quantity <= 0 {
				return fmt.Errorf("第 %d 条明细数量必须大于 0", i+1)
			}
			if it.UnitPriceCents < 0 {
				return fmt.Errorf("第 %d 条明细单价不能为负", i+1)
			}
			if it.UnitPriceCents > 0 {
				it.AmountCents = int64(math.Round(it.Quantity * float64(it.UnitPriceCents)))
			} else if it.AmountCents > 0 {
				it.UnitPriceCents = int64(math.Round(float64(it.AmountCents) / it.Quantity))
			}
		}
		if it.AmountCents < 0 {
			return fmt.Errorf("第 %d 条明细金额不能为负", i+1)
		}
		it.Payer = strings.TrimSpace(it.Payer)
		it.Note = strings.TrimSpace(it.Note)
	}
	return nil
}

func kindCN(kind string) string {
	if kind == "income" {
		return "收入"
	}
	return "支出"
}

func kindSign(kind string) string {
	if kind == "income" {
		return "+"
	}
	return "-"
}

func (s *Store) CreateEntry(ctx context.Context, termID, actorID, actorName string, in UpsertEntryInput) (*Entry, error) {
	t, err := s.GetTerm(ctx, termID)
	if err != nil {
		return nil, err
	}
	role, err := s.MemberRole(ctx, t.ClassID, actorID)
	if err != nil {
		return nil, err
	}
	if !canEditRole(role) {
		return nil, errForbidden
	}
	if err := validateEntryInput(&in); err != nil {
		return nil, err
	}
	now := nowISO()
	eid := uuid.NewString()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var maxOrder int
	_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order), -1) + 1 FROM term_entries WHERE term_id = ? AND occurred_on = ? AND deleted_at = ''`, termID, in.OccurredOn).Scan(&maxOrder)

	_, err = tx.ExecContext(ctx, `
		INSERT INTO term_entries (id, term_id, class_id, kind, title, category, occurred_on, sort_order, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, eid, termID, t.ClassID, in.Kind, in.Title, strings.TrimSpace(in.Category), in.OccurredOn, maxOrder, strings.TrimSpace(in.Note), now, now)
	if err != nil {
		return nil, err
	}

	items := make([]EntryItem, 0, len(in.Items))
	var total int64
	for i, it := range in.Items {
		iid := uuid.NewString()
		reim := 0
		reimAt := ""
		if it.Payer != "" && it.Reimbursed {
			reim = 1
			reimAt = now
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO term_entry_items (id, entry_id, title, quantity, unit_price_cents, formula, amount_cents, payer, reimbursed, reimbursed_at, note, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, iid, eid, it.Title, it.Quantity, it.UnitPriceCents, it.Formula, it.AmountCents, it.Payer, reim, reimAt, it.Note, i)
		if err != nil {
			return nil, err
		}
		total += it.AmountCents
		items = append(items, EntryItem{
			ID:             iid,
			EntryID:        eid,
			Title:          it.Title,
			Quantity:       it.Quantity,
			UnitPriceCents: it.UnitPriceCents,
			Formula:        it.Formula,
			AmountCents:    it.AmountCents,
			Payer:          it.Payer,
			Reimbursed:     reim != 0,
			ReimbursedAt:   reimAt,
			Note:           it.Note,
			SortOrder:      i,
		})
	}

	summary := fmt.Sprintf("新增%s「%s」（%s）%s¥%s，共 %d 项明细", kindCN(in.Kind), in.Title, in.OccurredOn, kindSign(in.Kind), formatYuan(total), len(items))
	if err := insertAuditLog(ctx, tx, termID, t.ClassID, actorID, actorName, "create_entry", eid, in.Title, summary, now); err != nil {
		return nil, err
	}

	_, _ = tx.ExecContext(ctx, `UPDATE terms SET updated_at = ? WHERE id = ?`, now, termID)
	_, _ = tx.ExecContext(ctx, `UPDATE classes SET updated_at = ? WHERE id = ?`, now, t.ClassID)
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &Entry{
		ID:          eid,
		TermID:      termID,
		ClassID:     t.ClassID,
		Kind:        in.Kind,
		Title:       in.Title,
		Category:    strings.TrimSpace(in.Category),
		OccurredOn:  in.OccurredOn,
		SortOrder:   maxOrder,
		Note:        strings.TrimSpace(in.Note),
		TotalCents:  total,
		Items:       items,
		Attachments: []Attachment{},
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

func (s *Store) entrySnapshot(ctx context.Context, entryID string) (termID, classID, kind, title, occurredOn string, totalCents int64, err error) {
	err = s.db.QueryRowContext(ctx, `
		SELECT e.term_id, e.class_id, e.kind, e.title, e.occurred_on
		FROM term_entries e
		JOIN terms t ON t.id = e.term_id
		JOIN classes c ON c.id = e.class_id
		WHERE e.id = ? AND e.deleted_at = '' AND t.deleted_at = '' AND c.deleted_at = ''
	`, entryID).
		Scan(&termID, &classID, &kind, &title, &occurredOn)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", "", "", 0, errNotFound
	}
	if err != nil {
		return "", "", "", "", "", 0, err
	}
	_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_cents), 0) FROM term_entry_items WHERE entry_id = ?`, entryID).Scan(&totalCents)
	return termID, classID, kind, title, occurredOn, totalCents, nil
}

func (s *Store) UpdateEntry(ctx context.Context, entryID, actorID, actorName string, in UpsertEntryInput) (*Entry, error) {
	termID, classID, oldKind, oldTitle, _, oldTotal, err := s.entrySnapshot(ctx, entryID)
	if err != nil {
		return nil, err
	}
	role, err := s.MemberRole(ctx, classID, actorID)
	if err != nil {
		return nil, err
	}
	if !canEditRole(role) {
		return nil, errForbidden
	}
	if err := validateEntryInput(&in); err != nil {
		return nil, err
	}
	now := nowISO()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
		UPDATE term_entries SET kind = ?, title = ?, category = ?, occurred_on = ?, note = ?, updated_at = ?
		WHERE id = ? AND deleted_at = ''
	`, in.Kind, in.Title, strings.TrimSpace(in.Category), in.OccurredOn, strings.TrimSpace(in.Note), now, entryID)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM term_entry_items WHERE entry_id = ?`, entryID); err != nil {
		return nil, err
	}

	items := make([]EntryItem, 0, len(in.Items))
	var total int64
	for i, it := range in.Items {
		iid := uuid.NewString()
		reim := 0
		reimAt := ""
		if it.Payer != "" && it.Reimbursed {
			reim = 1
			reimAt = now
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO term_entry_items (id, entry_id, title, quantity, unit_price_cents, formula, amount_cents, payer, reimbursed, reimbursed_at, note, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, iid, entryID, it.Title, it.Quantity, it.UnitPriceCents, it.Formula, it.AmountCents, it.Payer, reim, reimAt, it.Note, i)
		if err != nil {
			return nil, err
		}
		total += it.AmountCents
		items = append(items, EntryItem{
			ID:             iid,
			EntryID:        entryID,
			Title:          it.Title,
			Quantity:       it.Quantity,
			UnitPriceCents: it.UnitPriceCents,
			Formula:        it.Formula,
			AmountCents:    it.AmountCents,
			Payer:          it.Payer,
			Reimbursed:     reim != 0,
			ReimbursedAt:   reimAt,
			Note:           it.Note,
			SortOrder:      i,
		})
	}

	var summary string
	if oldTitle == in.Title && oldKind == in.Kind && oldTotal == total {
		summary = fmt.Sprintf("修改%s「%s」（%s）明细，金额仍为 %s¥%s", kindCN(in.Kind), in.Title, in.OccurredOn, kindSign(in.Kind), formatYuan(total))
	} else {
		summary = fmt.Sprintf("修改%s「%s」→「%s」：%s¥%s → %s¥%s",
			kindCN(oldKind), oldTitle, in.Title, kindSign(oldKind), formatYuan(oldTotal), kindSign(in.Kind), formatYuan(total))
	}
	if err := insertAuditLog(ctx, tx, termID, classID, actorID, actorName, "update_entry", entryID, in.Title, summary, now); err != nil {
		return nil, err
	}

	_, _ = tx.ExecContext(ctx, `UPDATE terms SET updated_at = ? WHERE id = ?`, now, termID)
	_, _ = tx.ExecContext(ctx, `UPDATE classes SET updated_at = ? WHERE id = ?`, now, classID)
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &Entry{
		ID:         entryID,
		TermID:     termID,
		ClassID:    classID,
		Kind:       in.Kind,
		Title:      in.Title,
		Category:   strings.TrimSpace(in.Category),
		OccurredOn: in.OccurredOn,
		Note:       strings.TrimSpace(in.Note),
		TotalCents: total,
		Items:      items,
		UpdatedAt:  now,
	}, nil
}

func (s *Store) DeleteEntry(ctx context.Context, entryID, actorID, actorName string) error {
	termID, classID, oldKind, oldTitle, oldDate, oldTotal, err := s.entrySnapshot(ctx, entryID)
	if err != nil {
		return err
	}
	role, err := s.MemberRole(ctx, classID, actorID)
	if err != nil {
		return err
	}
	if !canEditRole(role) {
		return errForbidden
	}
	now := nowISO()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `UPDATE term_entries SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at = ''`, now, now, entryID); err != nil {
		return err
	}
	summary := fmt.Sprintf("删除%s「%s」（%s）%s¥%s", kindCN(oldKind), oldTitle, oldDate, kindSign(oldKind), formatYuan(oldTotal))
	if err := insertAuditLog(ctx, tx, termID, classID, actorID, actorName, "delete_entry", entryID, oldTitle, summary, now); err != nil {
		return err
	}
	_, _ = tx.ExecContext(ctx, `UPDATE terms SET updated_at = ? WHERE id = ?`, now, termID)
	_, _ = tx.ExecContext(ctx, `UPDATE classes SET updated_at = ? WHERE id = ?`, now, classID)
	return tx.Commit()
}

func (s *Store) SetItemReimbursed(ctx context.Context, itemID, actorID, actorName string, reimbursed bool) error {
	var termID, classID, entryID, entryTitle, itemTitle, payer string
	var amountCents int64
	err := s.db.QueryRowContext(ctx, `
		SELECT e.term_id, e.class_id, e.id, e.title, i.title, i.payer, i.amount_cents
		FROM term_entry_items i
		JOIN term_entries e ON e.id = i.entry_id
		JOIN terms t ON t.id = e.term_id
		WHERE i.id = ? AND e.deleted_at = '' AND t.deleted_at = ''
	`, itemID).Scan(&termID, &classID, &entryID, &entryTitle, &itemTitle, &payer, &amountCents)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	role, err := s.MemberRole(ctx, classID, actorID)
	if err != nil {
		return err
	}
	if !canEditRole(role) {
		return errForbidden
	}
	now := nowISO()
	reim := 0
	reimAt := ""
	actionText := "撤销报销"
	if reimbursed {
		reim = 1
		reimAt = now
		actionText = "标记已报销"
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE term_entry_items SET reimbursed = ?, reimbursed_at = ? WHERE id = ?`, reim, reimAt, itemID); err != nil {
		return err
	}
	summary := fmt.Sprintf("%s：%s 垫付「%s · %s」¥%s", actionText, payer, entryTitle, itemTitle, formatYuan(amountCents))
	_ = insertAuditLog(ctx, s.db, termID, classID, actorID, actorName, "reimburse", entryID, entryTitle, summary, now)
	return nil
}

func (s *Store) ReimbursePayer(ctx context.Context, termID, actorID, actorName, payer string, reimbursed bool) (int64, error) {
	t, err := s.GetTerm(ctx, termID)
	if err != nil {
		return 0, err
	}
	role, err := s.MemberRole(ctx, t.ClassID, actorID)
	if err != nil {
		return 0, err
	}
	if !canEditRole(role) {
		return 0, errForbidden
	}
	now := nowISO()
	reim := 0
	reimAt := ""
	actionText := "批量撤销报销"
	if reimbursed {
		reim = 1
		reimAt = now
		actionText = "批量标记已报销"
	}
	payer = strings.TrimSpace(payer)
	res, err := s.db.ExecContext(ctx, `
		UPDATE term_entry_items
		SET reimbursed = ?, reimbursed_at = ?
		WHERE payer = ? AND entry_id IN (SELECT id FROM term_entries WHERE term_id = ? AND kind = 'expense' AND deleted_at = '')
	`, reim, reimAt, payer, termID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		summary := fmt.Sprintf("%s：%s（%d 项明细）", actionText, payer, n)
		_ = insertAuditLog(ctx, s.db, termID, t.ClassID, actorID, actorName, "reimburse", "", payer, summary, now)
	}
	return n, nil
}

func (s *Store) SaveAttachment(ctx context.Context, entryID, userID, filename, contentType string, data []byte) (*Attachment, error) {
	termID, classID, _, _, _, _, err := s.entrySnapshot(ctx, entryID)
	if err != nil {
		return nil, err
	}
	role, err := s.MemberRole(ctx, classID, userID)
	if err != nil {
		return nil, err
	}
	if !canEditRole(role) {
		return nil, errForbidden
	}
	ext := extForContentType(contentType)
	id := uuid.NewString()
	storageName := id + ext
	fullPath := filepath.Join(s.receiptDir, storageName)
	if err := os.WriteFile(fullPath, data, 0o644); err != nil {
		return nil, err
	}
	att := &Attachment{
		ID:          id,
		EntryID:     entryID,
		TermID:      termID,
		ClassID:     classID,
		Filename:    filename,
		ContentType: contentType,
		SizeBytes:   int64(len(data)),
		StorageName: storageName,
		CreatedAt:   nowISO(),
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO term_attachments (id, entry_id, term_id, class_id, filename, content_type, size_bytes, storage_name, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, att.ID, att.EntryID, att.TermID, att.ClassID, att.Filename, att.ContentType, att.SizeBytes, att.StorageName, att.CreatedAt)
	if err != nil {
		_ = os.Remove(fullPath)
		return nil, err
	}
	return att, nil
}

func (s *Store) GetAttachment(ctx context.Context, id string) (*Attachment, error) {
	var a Attachment
	err := s.db.QueryRowContext(ctx, `
		SELECT a.id, a.entry_id, a.term_id, a.class_id, a.filename, a.content_type, a.size_bytes, a.storage_name, a.created_at
		FROM term_attachments a
		JOIN term_entries e ON e.id = a.entry_id
		JOIN terms t ON t.id = a.term_id
		JOIN classes c ON c.id = a.class_id
		WHERE a.id = ? AND a.deleted_at = '' AND e.deleted_at = '' AND t.deleted_at = '' AND c.deleted_at = ''
	`, id).Scan(&a.ID, &a.EntryID, &a.TermID, &a.ClassID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.StorageName, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) DeleteAttachment(ctx context.Context, id, userID string) error {
	a, err := s.GetAttachment(ctx, id)
	if err != nil {
		return err
	}
	role, err := s.MemberRole(ctx, a.ClassID, userID)
	if err != nil {
		return err
	}
	if !canEditRole(role) {
		return errForbidden
	}
	_, err = s.db.ExecContext(ctx, `UPDATE term_attachments SET deleted_at = ? WHERE id = ? AND deleted_at = ''`, nowISO(), id)
	return err
}

func (s *Store) AttachmentPath(storageName string) string {
	return filepath.Join(s.receiptDir, storageName)
}

func extForContentType(ct string) string {
	switch ct {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	default:
		return ".bin"
	}
}

// --- Class-level Public Shares ---

func (s *Store) ListShares(ctx context.Context, classID, userID string) ([]ShareLink, error) {
	role, err := s.MemberRole(ctx, classID, userID)
	if err != nil {
		return nil, err
	}
	if !canEditRole(role) {
		return []ShareLink{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, class_id, token, code, expires_at, revoked, show_attachments, view_count, created_at
		FROM class_shares WHERE class_id = ? AND revoked = 0
		ORDER BY created_at DESC
	`, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ShareLink{}
	for rows.Next() {
		var sh ShareLink
		var rev, showAtt int
		if err := rows.Scan(&sh.ID, &sh.ClassID, &sh.Token, &sh.Code, &sh.ExpiresAt, &rev, &showAtt, &sh.ViewCount, &sh.CreatedAt); err != nil {
			return nil, err
		}
		sh.Revoked = rev != 0
		sh.ShowAttachments = showAtt != 0
		out = append(out, sh)
	}
	return out, rows.Err()
}

func (s *Store) CreateShare(ctx context.Context, classID, userID, code string, expireDays int, showAttachments bool) (*ShareLink, error) {
	role, err := s.MemberRole(ctx, classID, userID)
	if err != nil {
		return nil, err
	}
	if !canEditRole(role) {
		return nil, errForbidden
	}
	token, err := randomHex(24)
	if err != nil {
		return nil, err
	}
	code = strings.TrimSpace(code)
	if len(code) > 12 {
		return nil, errors.New("提取码最多 12 位")
	}
	expiresAt := ""
	if expireDays > 0 {
		expiresAt = time.Now().UTC().Add(time.Duration(expireDays) * 24 * time.Hour).Format(time.RFC3339)
	}
	showInt := 0
	if showAttachments {
		showInt = 1
	}
	sh := &ShareLink{
		ID:              uuid.NewString(),
		ClassID:         classID,
		Token:           token,
		Code:            code,
		ExpiresAt:       expiresAt,
		Revoked:         false,
		ShowAttachments: showAttachments,
		ViewCount:       0,
		CreatedAt:       nowISO(),
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO class_shares (id, class_id, token, code, expires_at, revoked, show_attachments, view_count, created_at)
		VALUES (?, ?, ?, ?, ?, 0, ?, 0, ?)
	`, sh.ID, sh.ClassID, sh.Token, sh.Code, sh.ExpiresAt, showInt, sh.CreatedAt)
	if err != nil {
		return nil, err
	}
	return sh, nil
}

func (s *Store) RevokeShare(ctx context.Context, shareID, userID string) error {
	var classID string
	err := s.db.QueryRowContext(ctx, `SELECT class_id FROM class_shares WHERE id = ?`, shareID).Scan(&classID)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	role, err := s.MemberRole(ctx, classID, userID)
	if err != nil {
		return err
	}
	if !canEditRole(role) {
		return errForbidden
	}
	_, err = s.db.ExecContext(ctx, `UPDATE class_shares SET revoked = 1 WHERE id = ?`, shareID)
	return err
}

func (s *Store) ShareByToken(ctx context.Context, token string) (*ShareLink, error) {
	var sh ShareLink
	var rev, showAtt int
	err := s.db.QueryRowContext(ctx, `
		SELECT s.id, s.class_id, s.token, s.code, s.expires_at, s.revoked, s.show_attachments, s.view_count, s.created_at
		FROM class_shares s
		JOIN classes c ON c.id = s.class_id
		WHERE s.token = ? AND c.deleted_at = ''
	`, token).Scan(&sh.ID, &sh.ClassID, &sh.Token, &sh.Code, &sh.ExpiresAt, &rev, &showAtt, &sh.ViewCount, &sh.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	sh.Revoked = rev != 0
	sh.ShowAttachments = showAtt != 0
	return &sh, nil
}

func (s *Store) IncrementShareView(ctx context.Context, shareID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE class_shares SET view_count = view_count + 1 WHERE id = ?`, shareID)
	return err
}

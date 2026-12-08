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

type Ledger struct {
	ID                string   `json:"id"`
	OwnerID           string   `json:"ownerId"`
	OwnerName         string   `json:"ownerName"`
	Name              string   `json:"name"`
	Grade             string   `json:"grade"`
	Semester          string   `json:"semester"`
	Term              string   `json:"term"`
	StudentCount      int      `json:"studentCount"`
	Note              string   `json:"note"`
	ExpenseCategories []string `json:"expenseCategories"`
	IncomeCategories  []string `json:"incomeCategories"`
	MyRole            string   `json:"myRole,omitempty"`
	CreatedAt         string   `json:"createdAt"`
	UpdatedAt         string   `json:"updatedAt"`
}

func (l Ledger) FullName() string {
	if l.Grade != "" || l.Semester != "" {
		return l.Grade + l.Semester + l.Name
	}
	if l.Term != "" {
		return l.Term + l.Name
	}
	return l.Name
}

type LedgerMember struct {
	LedgerID    string `json:"ledgerId"`
	UserID      string `json:"userId"`
	Role        string `json:"role"`
	DisplayName string `json:"displayName"`
	Photo       string `json:"photo,omitempty"`
	JoinedAt    string `json:"joinedAt"`
}

type LedgerSummary struct {
	TotalIncomeCents      int64 `json:"totalIncomeCents"`
	TotalExpenseCents     int64 `json:"totalExpenseCents"`
	BalanceCents          int64 `json:"balanceCents"`
	PendingReimburseCents int64 `json:"pendingReimburseCents"`
	EntryCount            int   `json:"entryCount"`
}

type LedgerWithSummary struct {
	Ledger
	Summary LedgerSummary `json:"summary"`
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
	LedgerID    string `json:"ledgerId"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
	StorageName string `json:"-"`
	CreatedAt   string `json:"createdAt"`
}

type Entry struct {
	ID                  string       `json:"id"`
	LedgerID            string       `json:"ledgerId"`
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
	LedgerID   string `json:"ledgerId"`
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

type LedgerDetail struct {
	Ledger         Ledger               `json:"ledger"`
	Summary        LedgerSummary        `json:"summary"`
	Entries        []Entry              `json:"entries"`
	Reimbursements []PayerReimbursement `json:"reimbursements"`
	Categories     []CategoryStat       `json:"categories"`
	AuditLogs      []AuditLog           `json:"auditLogs"`
}

type ShareLink struct {
	ID              string `json:"id"`
	LedgerID        string `json:"ledgerId"`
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
CREATE TABLE IF NOT EXISTS ledgers (
	id TEXT PRIMARY KEY,
	owner_id TEXT NOT NULL,
	owner_name TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL,
	grade TEXT NOT NULL DEFAULT '',
	semester TEXT NOT NULL DEFAULT '',
	term TEXT NOT NULL DEFAULT '',
	student_count INTEGER NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	expense_categories TEXT NOT NULL DEFAULT '',
	income_categories TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ledgers_owner ON ledgers(owner_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS ledger_members (
	ledger_id TEXT NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
	user_id TEXT NOT NULL,
	role TEXT NOT NULL CHECK(role IN ('owner', 'admin', 'member')),
	display_name TEXT NOT NULL DEFAULT '',
	joined_at TEXT NOT NULL,
	PRIMARY KEY (ledger_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_ledger_members_user ON ledger_members(user_id);

CREATE TABLE IF NOT EXISTS entries (
	id TEXT PRIMARY KEY,
	ledger_id TEXT NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
	kind TEXT NOT NULL CHECK(kind IN ('income', 'expense')),
	title TEXT NOT NULL,
	category TEXT NOT NULL DEFAULT '',
	occurred_on TEXT NOT NULL,
	sort_order INTEGER NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_entries_ledger ON entries(ledger_id, occurred_on, sort_order, created_at);

CREATE TABLE IF NOT EXISTS entry_items (
	id TEXT PRIMARY KEY,
	entry_id TEXT NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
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
CREATE INDEX IF NOT EXISTS idx_entry_items_entry ON entry_items(entry_id, sort_order);

CREATE TABLE IF NOT EXISTS attachments (
	id TEXT PRIMARY KEY,
	entry_id TEXT NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	ledger_id TEXT NOT NULL,
	filename TEXT NOT NULL,
	content_type TEXT NOT NULL,
	size_bytes INTEGER NOT NULL,
	storage_name TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_attachments_entry ON attachments(entry_id, created_at);
CREATE INDEX IF NOT EXISTS idx_attachments_ledger ON attachments(ledger_id);

CREATE TABLE IF NOT EXISTS shares (
	id TEXT PRIMARY KEY,
	ledger_id TEXT NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
	token TEXT NOT NULL UNIQUE,
	code TEXT NOT NULL DEFAULT '',
	expires_at TEXT NOT NULL DEFAULT '',
	revoked INTEGER NOT NULL DEFAULT 0,
	show_attachments INTEGER NOT NULL DEFAULT 1,
	view_count INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_shares_ledger ON shares(ledger_id, created_at DESC);

CREATE TABLE IF NOT EXISTS audit_logs (
	id TEXT PRIMARY KEY,
	ledger_id TEXT NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
	actor_id TEXT NOT NULL,
	actor_name TEXT NOT NULL DEFAULT '',
	action TEXT NOT NULL,
	entry_id TEXT NOT NULL DEFAULT '',
	entry_title TEXT NOT NULL DEFAULT '',
	summary TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_logs_ledger ON audit_logs(ledger_id, created_at DESC);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}

	alters := []string{
		`ALTER TABLE ledgers ADD COLUMN grade TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE ledgers ADD COLUMN semester TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE ledgers ADD COLUMN expense_categories TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE ledgers ADD COLUMN income_categories TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE entry_items ADD COLUMN quantity REAL NOT NULL DEFAULT 1`,
		`ALTER TABLE entry_items ADD COLUMN unit_price_cents INTEGER NOT NULL DEFAULT 0`,
	}
	for _, stmt := range alters {
		_, _ = s.db.Exec(stmt)
	}

	_, err := s.db.Exec(`
		INSERT OR IGNORE INTO ledger_members (ledger_id, user_id, role, display_name, joined_at)
		SELECT id, owner_id, 'owner', owner_name, created_at FROM ledgers
	`)
	return err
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

func scanLedger(scanner interface{ Scan(dest ...any) error }, l *Ledger) error {
	var expRaw, incRaw string
	if err := scanner.Scan(
		&l.ID, &l.OwnerID, &l.OwnerName, &l.Name, &l.Grade, &l.Semester, &l.Term,
		&l.StudentCount, &l.Note, &expRaw, &incRaw, &l.CreatedAt, &l.UpdatedAt,
	); err != nil {
		return err
	}
	l.ExpenseCategories = parseCategories(expRaw, defaultExpenseCategories)
	l.IncomeCategories = parseCategories(incRaw, defaultIncomeCategories)
	return nil
}

type sqlExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func insertAuditLog(ctx context.Context, ex sqlExecer, ledgerID, actorID, actorName, action, entryID, entryTitle, summary, createdAt string) error {
	if strings.TrimSpace(actorName) == "" {
		actorName = actorID
	}
	_, err := ex.ExecContext(ctx, `
		INSERT INTO audit_logs (id, ledger_id, actor_id, actor_name, action, entry_id, entry_title, summary, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, uuid.NewString(), ledgerID, actorID, actorName, action, entryID, entryTitle, summary, createdAt)
	return err
}

func (s *Store) MemberRole(ctx context.Context, ledgerID, userID string) (string, error) {
	var role string
	err := s.db.QueryRowContext(ctx, `SELECT role FROM ledger_members WHERE ledger_id = ? AND user_id = ?`, ledgerID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		var exists int
		if e2 := s.db.QueryRowContext(ctx, `SELECT 1 FROM ledgers WHERE id = ?`, ledgerID).Scan(&exists); errors.Is(e2, sql.ErrNoRows) {
			return "", errNotFound
		}
		return "", errForbidden
	}
	return role, err
}

func (s *Store) ListLedgers(ctx context.Context, userID string) ([]LedgerWithSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.id, l.owner_id, l.owner_name, l.name, l.grade, l.semester, l.term,
		       l.student_count, l.note, l.expense_categories, l.income_categories, l.created_at, l.updated_at,
		       m.role
		FROM ledgers l
		JOIN ledger_members m ON m.ledger_id = l.id
		WHERE m.user_id = ?
		ORDER BY l.updated_at DESC, l.created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []LedgerWithSummary{}
	for rows.Next() {
		var l Ledger
		var expRaw, incRaw, role string
		if err := rows.Scan(
			&l.ID, &l.OwnerID, &l.OwnerName, &l.Name, &l.Grade, &l.Semester, &l.Term,
			&l.StudentCount, &l.Note, &expRaw, &incRaw, &l.CreatedAt, &l.UpdatedAt, &role,
		); err != nil {
			return nil, err
		}
		l.ExpenseCategories = parseCategories(expRaw, defaultExpenseCategories)
		l.IncomeCategories = parseCategories(incRaw, defaultIncomeCategories)
		l.MyRole = role
		out = append(out, LedgerWithSummary{Ledger: l})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range out {
		sum, err := s.ledgerSummary(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Summary = sum
	}
	return out, nil
}

func (s *Store) ledgerSummary(ctx context.Context, ledgerID string) (LedgerSummary, error) {
	var sum LedgerSummary
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM entries WHERE ledger_id = ?`, ledgerID).Scan(&sum.EntryCount); err != nil {
		return sum, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.kind, i.amount_cents, i.payer, i.reimbursed
		FROM entry_items i
		JOIN entries e ON e.id = i.entry_id
		WHERE e.ledger_id = ?
	`, ledgerID)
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

type CreateLedgerInput struct {
	OwnerID           string
	OwnerName         string
	Name              string
	Grade             string
	Semester          string
	Term              string
	StudentCount      int
	Note              string
	CarryFromLedgerID string
	CarryTitle        string
	CarryBalanceCents *int64
}

func (s *Store) CreateLedger(ctx context.Context, in CreateLedgerInput) (*Ledger, error) {
	now := nowISO()
	grade := strings.TrimSpace(in.Grade)
	semester := strings.TrimSpace(in.Semester)
	term := strings.TrimSpace(in.Term)
	if term == "" && (grade != "" || semester != "") {
		term = grade + semester
	}

	expCats := defaultExpenseCategories
	incCats := defaultIncomeCategories

	var carryCents int64
	var carryTitle string
	var srcMembers []LedgerMember
	if in.CarryFromLedgerID != "" {
		role, err := s.MemberRole(ctx, in.CarryFromLedgerID, in.OwnerID)
		if err != nil {
			return nil, err
		}
		if !canEditRole(role) {
			return nil, errForbidden
		}
		src, err := s.GetLedger(ctx, in.CarryFromLedgerID)
		if err != nil {
			return nil, err
		}
		expCats = src.ExpenseCategories
		incCats = src.IncomeCategories
		srcMembers, _ = s.ListMembers(ctx, src.ID)

		if in.CarryBalanceCents != nil {
			carryCents = *in.CarryBalanceCents
		} else {
			sum, err := s.ledgerSummary(ctx, src.ID)
			if err != nil {
				return nil, err
			}
			if sum.BalanceCents > 0 {
				carryCents = sum.BalanceCents
			}
		}

		carryTitle = strings.TrimSpace(in.CarryTitle)
		if carryTitle == "" {
			if grade != "" && src.Grade != "" && grade != src.Grade {
				carryTitle = "上学年结余"
			} else {
				carryTitle = "上学期结余"
			}
		}
	}

	l := &Ledger{
		ID:                uuid.NewString(),
		OwnerID:           in.OwnerID,
		OwnerName:         in.OwnerName,
		Name:              strings.TrimSpace(in.Name),
		Grade:             grade,
		Semester:          semester,
		Term:              term,
		StudentCount:      in.StudentCount,
		Note:              strings.TrimSpace(in.Note),
		ExpenseCategories: expCats,
		IncomeCategories:  incCats,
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
		INSERT INTO ledgers (id, owner_id, owner_name, name, grade, semester, term, student_count, note, expense_categories, income_categories, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, l.ID, l.OwnerID, l.OwnerName, l.Name, l.Grade, l.Semester, l.Term, l.StudentCount, l.Note,
		encodeCategories(expCats, defaultExpenseCategories),
		encodeCategories(incCats, defaultIncomeCategories),
		l.CreatedAt, l.UpdatedAt)
	if err != nil {
		return nil, err
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO ledger_members (ledger_id, user_id, role, display_name, joined_at)
		VALUES (?, ?, 'owner', ?, ?)
	`, l.ID, l.OwnerID, l.OwnerName, now)
	if err != nil {
		return nil, err
	}

	// 结转新学期时自动沿用原班级成员与管理员
	for _, m := range srcMembers {
		if m.UserID == l.OwnerID {
			continue
		}
		mRole := m.Role
		if mRole == RoleOwner {
			mRole = RoleAdmin
		}
		_, _ = tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO ledger_members (ledger_id, user_id, role, display_name, joined_at)
			VALUES (?, ?, ?, ?, ?)
		`, l.ID, m.UserID, mRole, m.DisplayName, now)
	}

	if carryCents > 0 {
		today := time.Now().Format("2006-01-02")
		eid := uuid.NewString()
		_, err = tx.ExecContext(ctx, `
			INSERT INTO entries (id, ledger_id, kind, title, category, occurred_on, sort_order, note, created_at, updated_at)
			VALUES (?, ?, 'income', ?, '上期结转', ?, 0, '', ?, ?)
		`, eid, l.ID, carryTitle, today, now, now)
		if err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO entry_items (id, entry_id, title, quantity, unit_price_cents, formula, amount_cents, payer, reimbursed, reimbursed_at, note, sort_order)
			VALUES (?, ?, ?, 1, ?, '', ?, '', 0, '', '', 0)
		`, uuid.NewString(), eid, carryTitle, carryCents, carryCents)
		if err != nil {
			return nil, err
		}
		_ = insertAuditLog(ctx, tx, l.ID, in.OwnerID, in.OwnerName, "create_entry", eid, carryTitle,
			fmt.Sprintf("结转收入「%s」+¥%s", carryTitle, formatYuan(carryCents)), now)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return l, nil
}

func (s *Store) GetLedger(ctx context.Context, id string) (*Ledger, error) {
	var l Ledger
	row := s.db.QueryRowContext(ctx, `
		SELECT id, owner_id, owner_name, name, grade, semester, term, student_count, note, expense_categories, income_categories, created_at, updated_at
		FROM ledgers WHERE id = ?
	`, id)
	err := scanLedger(row, &l)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Store) UpdateLedger(ctx context.Context, id, userID, name, grade, semester string, studentCount int, note string) (*Ledger, error) {
	role, err := s.MemberRole(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if role != RoleOwner {
		return nil, errForbidden
	}
	l, err := s.GetLedger(ctx, id)
	if err != nil {
		return nil, err
	}
	l.Name = strings.TrimSpace(name)
	l.Grade = strings.TrimSpace(grade)
	l.Semester = strings.TrimSpace(semester)
	l.Term = l.Grade + l.Semester
	l.StudentCount = studentCount
	l.Note = strings.TrimSpace(note)
	l.MyRole = role
	l.UpdatedAt = nowISO()
	_, err = s.db.ExecContext(ctx, `
		UPDATE ledgers SET name = ?, grade = ?, semester = ?, term = ?, student_count = ?, note = ?, updated_at = ?
		WHERE id = ?
	`, l.Name, l.Grade, l.Semester, l.Term, l.StudentCount, l.Note, l.UpdatedAt, l.ID)
	if err != nil {
		return nil, err
	}
	return l, nil
}

func (s *Store) UpdateCategories(ctx context.Context, id, userID string, expenseCats, incomeCats []string) (*Ledger, error) {
	role, err := s.MemberRole(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if !canEditRole(role) {
		return nil, errForbidden
	}
	l, err := s.GetLedger(ctx, id)
	if err != nil {
		return nil, err
	}
	expJSON := encodeCategories(expenseCats, defaultExpenseCategories)
	incJSON := encodeCategories(incomeCats, defaultIncomeCategories)
	l.ExpenseCategories = parseCategories(expJSON, defaultExpenseCategories)
	l.IncomeCategories = parseCategories(incJSON, defaultIncomeCategories)
	l.MyRole = role
	l.UpdatedAt = nowISO()
	_, err = s.db.ExecContext(ctx, `
		UPDATE ledgers SET expense_categories = ?, income_categories = ?, updated_at = ?
		WHERE id = ?
	`, expJSON, incJSON, l.UpdatedAt, l.ID)
	if err != nil {
		return nil, err
	}
	return l, nil
}

func (s *Store) DeleteLedger(ctx context.Context, id, userID string) error {
	role, err := s.MemberRole(ctx, id, userID)
	if err != nil {
		return err
	}
	if role != RoleOwner {
		return errForbidden
	}
	files, err := s.listStorageNamesByLedger(ctx, id)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM ledgers WHERE id = ?`, id); err != nil {
		return err
	}
	for _, f := range files {
		_ = os.Remove(filepath.Join(s.receiptDir, f))
	}
	return nil
}

// --- Class Members ---

func (s *Store) ListMembers(ctx context.Context, ledgerID string) ([]LedgerMember, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT ledger_id, user_id, role, display_name, joined_at
		FROM ledger_members WHERE ledger_id = ?
		ORDER BY CASE role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END, joined_at ASC
	`, ledgerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LedgerMember{}
	for rows.Next() {
		var m LedgerMember
		if err := rows.Scan(&m.LedgerID, &m.UserID, &m.Role, &m.DisplayName, &m.JoinedAt); err != nil {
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

func (s *Store) AddMembers(ctx context.Context, ledgerID, actorID string, list []AddMemberInput) error {
	role, err := s.MemberRole(ctx, ledgerID, actorID)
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
			INSERT OR IGNORE INTO ledger_members (ledger_id, user_id, role, display_name, joined_at)
			VALUES (?, ?, 'member', ?, ?)
		`, ledgerID, uid, strings.TrimSpace(m.DisplayName), now)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) SetMemberRole(ctx context.Context, ledgerID, actorID, targetUserID, newRole string) error {
	role, err := s.MemberRole(ctx, ledgerID, actorID)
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
		UPDATE ledger_members SET role = ? WHERE ledger_id = ? AND user_id = ? AND role != 'owner'
	`, newRole, ledgerID, targetUserID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	return nil
}

func (s *Store) RemoveMember(ctx context.Context, ledgerID, actorID, targetUserID string) error {
	role, err := s.MemberRole(ctx, ledgerID, actorID)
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
		DELETE FROM ledger_members WHERE ledger_id = ? AND user_id = ? AND role != 'owner'
	`, ledgerID, targetUserID)
	return err
}

func (s *Store) LeaveLedger(ctx context.Context, ledgerID, userID string) error {
	role, err := s.MemberRole(ctx, ledgerID, userID)
	if err != nil {
		return err
	}
	if role == RoleOwner {
		return errors.New("创建者不能直接退出班级，可选择解散班级")
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM ledger_members WHERE ledger_id = ? AND user_id = ?`, ledgerID, userID)
	return err
}

// --- Audit Logs (Append-only, immutable) ---

func (s *Store) ListAuditLogs(ctx context.Context, ledgerID string) ([]AuditLog, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, ledger_id, actor_id, actor_name, action, entry_id, entry_title, summary, created_at
		FROM audit_logs WHERE ledger_id = ?
		ORDER BY created_at DESC, rowid DESC
		LIMIT 500
	`, ledgerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditLog{}
	for rows.Next() {
		var a AuditLog
		if err := rows.Scan(&a.ID, &a.LedgerID, &a.ActorID, &a.ActorName, &a.Action, &a.EntryID, &a.EntryTitle, &a.Summary, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// --- Ledger Detail ---

func (s *Store) GetLedgerDetail(ctx context.Context, ledgerID, viewerRole string, includeAttachments bool) (*LedgerDetail, error) {
	l, err := s.GetLedger(ctx, ledgerID)
	if err != nil {
		return nil, err
	}
	l.MyRole = viewerRole

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, ledger_id, kind, title, category, occurred_on, sort_order, note, created_at, updated_at
		FROM entries WHERE ledger_id = ?
		ORDER BY occurred_on ASC, sort_order ASC, created_at ASC
	`, ledgerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []Entry{}
	entryIdx := map[string]int{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.LedgerID, &e.Kind, &e.Title, &e.Category, &e.OccurredOn, &e.SortOrder, &e.Note, &e.CreatedAt, &e.UpdatedAt); err != nil {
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
		FROM entry_items i
		JOIN entries e ON e.id = i.entry_id
		WHERE e.ledger_id = ?
		ORDER BY i.sort_order ASC, i.rowid ASC
	`, ledgerID)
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
			SELECT id, entry_id, ledger_id, filename, content_type, size_bytes, storage_name, created_at
			FROM attachments WHERE ledger_id = ?
			ORDER BY created_at ASC
		`, ledgerID)
		if err != nil {
			return nil, err
		}
		defer attRows.Close()
		for attRows.Next() {
			var a Attachment
			if err := attRows.Scan(&a.ID, &a.EntryID, &a.LedgerID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.StorageName, &a.CreatedAt); err != nil {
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

	auditLogs, err := s.ListAuditLogs(ctx, ledgerID)
	if err != nil {
		return nil, err
	}

	return &LedgerDetail{
		Ledger:         *l,
		Summary:        sum,
		Entries:        entries,
		Reimbursements: reimbursements,
		Categories:     categories,
		AuditLogs:      auditLogs,
	}, nil
}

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
	// 不能选择未来日期（允许 UTC+14 以兼容全球各时区的「今天」）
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
		} else if it.UnitPriceCents > 0 || it.Quantity > 0 {
			if it.Quantity <= 0 {
				it.Quantity = 1
			}
			if it.UnitPriceCents < 0 {
				return fmt.Errorf("第 %d 条明细单价不能为负", i+1)
			}
			if it.UnitPriceCents > 0 {
				it.AmountCents = int64(math.Round(it.Quantity * float64(it.UnitPriceCents)))
			} else if it.AmountCents > 0 {
				it.UnitPriceCents = it.AmountCents
			}
		}
		if it.Quantity <= 0 {
			it.Quantity = 1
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

func (s *Store) CreateEntry(ctx context.Context, ledgerID, actorID, actorName string, in UpsertEntryInput) (*Entry, error) {
	role, err := s.MemberRole(ctx, ledgerID, actorID)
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
	_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order), -1) + 1 FROM entries WHERE ledger_id = ? AND occurred_on = ?`, ledgerID, in.OccurredOn).Scan(&maxOrder)

	_, err = tx.ExecContext(ctx, `
		INSERT INTO entries (id, ledger_id, kind, title, category, occurred_on, sort_order, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, eid, ledgerID, in.Kind, in.Title, strings.TrimSpace(in.Category), in.OccurredOn, maxOrder, strings.TrimSpace(in.Note), now, now)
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
			INSERT INTO entry_items (id, entry_id, title, quantity, unit_price_cents, formula, amount_cents, payer, reimbursed, reimbursed_at, note, sort_order)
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
	if err := insertAuditLog(ctx, tx, ledgerID, actorID, actorName, "create_entry", eid, in.Title, summary, now); err != nil {
		return nil, err
	}

	_, _ = tx.ExecContext(ctx, `UPDATE ledgers SET updated_at = ? WHERE id = ?`, now, ledgerID)
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &Entry{
		ID:          eid,
		LedgerID:    ledgerID,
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

func (s *Store) entrySnapshot(ctx context.Context, entryID string) (ledgerID, kind, title, occurredOn string, totalCents int64, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT ledger_id, kind, title, occurred_on FROM entries WHERE id = ?`, entryID).
		Scan(&ledgerID, &kind, &title, &occurredOn)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", "", 0, errNotFound
	}
	if err != nil {
		return "", "", "", "", 0, err
	}
	_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_cents), 0) FROM entry_items WHERE entry_id = ?`, entryID).Scan(&totalCents)
	return ledgerID, kind, title, occurredOn, totalCents, nil
}

func (s *Store) entryLedgerID(ctx context.Context, entryID string) (string, error) {
	var ledgerID string
	err := s.db.QueryRowContext(ctx, `SELECT ledger_id FROM entries WHERE id = ?`, entryID).Scan(&ledgerID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errNotFound
	}
	return ledgerID, err
}

func (s *Store) UpdateEntry(ctx context.Context, entryID, actorID, actorName string, in UpsertEntryInput) (*Entry, error) {
	ledgerID, oldKind, oldTitle, _, oldTotal, err := s.entrySnapshot(ctx, entryID)
	if err != nil {
		return nil, err
	}
	role, err := s.MemberRole(ctx, ledgerID, actorID)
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
		UPDATE entries SET kind = ?, title = ?, category = ?, occurred_on = ?, note = ?, updated_at = ?
		WHERE id = ?
	`, in.Kind, in.Title, strings.TrimSpace(in.Category), in.OccurredOn, strings.TrimSpace(in.Note), now, entryID)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM entry_items WHERE entry_id = ?`, entryID); err != nil {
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
			INSERT INTO entry_items (id, entry_id, title, quantity, unit_price_cents, formula, amount_cents, payer, reimbursed, reimbursed_at, note, sort_order)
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
	if err := insertAuditLog(ctx, tx, ledgerID, actorID, actorName, "update_entry", entryID, in.Title, summary, now); err != nil {
		return nil, err
	}

	_, _ = tx.ExecContext(ctx, `UPDATE ledgers SET updated_at = ? WHERE id = ?`, now, ledgerID)
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &Entry{
		ID:         entryID,
		LedgerID:   ledgerID,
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
	ledgerID, oldKind, oldTitle, oldDate, oldTotal, err := s.entrySnapshot(ctx, entryID)
	if err != nil {
		return err
	}
	role, err := s.MemberRole(ctx, ledgerID, actorID)
	if err != nil {
		return err
	}
	if !canEditRole(role) {
		return errForbidden
	}
	files, err := s.listStorageNamesByEntry(ctx, entryID)
	if err != nil {
		return err
	}
	now := nowISO()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM entries WHERE id = ?`, entryID); err != nil {
		return err
	}
	summary := fmt.Sprintf("删除%s「%s」（%s）%s¥%s", kindCN(oldKind), oldTitle, oldDate, kindSign(oldKind), formatYuan(oldTotal))
	if err := insertAuditLog(ctx, tx, ledgerID, actorID, actorName, "delete_entry", entryID, oldTitle, summary, now); err != nil {
		return err
	}
	_, _ = tx.ExecContext(ctx, `UPDATE ledgers SET updated_at = ? WHERE id = ?`, now, ledgerID)
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, f := range files {
		_ = os.Remove(filepath.Join(s.receiptDir, f))
	}
	return nil
}

func (s *Store) SetItemReimbursed(ctx context.Context, itemID, actorID, actorName string, reimbursed bool) error {
	var ledgerID, entryID, entryTitle, itemTitle, payer string
	var amountCents int64
	err := s.db.QueryRowContext(ctx, `
		SELECT e.ledger_id, e.id, e.title, i.title, i.payer, i.amount_cents
		FROM entry_items i
		JOIN entries e ON e.id = i.entry_id
		WHERE i.id = ?
	`, itemID).Scan(&ledgerID, &entryID, &entryTitle, &itemTitle, &payer, &amountCents)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	role, err := s.MemberRole(ctx, ledgerID, actorID)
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
	if _, err := s.db.ExecContext(ctx, `UPDATE entry_items SET reimbursed = ?, reimbursed_at = ? WHERE id = ?`, reim, reimAt, itemID); err != nil {
		return err
	}
	summary := fmt.Sprintf("%s：%s 垫付「%s · %s」¥%s", actionText, payer, entryTitle, itemTitle, formatYuan(amountCents))
	_ = insertAuditLog(ctx, s.db, ledgerID, actorID, actorName, "reimburse", entryID, entryTitle, summary, now)
	_, _ = s.db.ExecContext(ctx, `UPDATE ledgers SET updated_at = ? WHERE id = ?`, now, ledgerID)
	return nil
}

func (s *Store) ReimbursePayer(ctx context.Context, ledgerID, actorID, actorName, payer string, reimbursed bool) (int64, error) {
	role, err := s.MemberRole(ctx, ledgerID, actorID)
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
		UPDATE entry_items
		SET reimbursed = ?, reimbursed_at = ?
		WHERE payer = ? AND entry_id IN (SELECT id FROM entries WHERE ledger_id = ? AND kind = 'expense')
	`, reim, reimAt, payer, ledgerID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		summary := fmt.Sprintf("%s：%s（%d 项明细）", actionText, payer, n)
		_ = insertAuditLog(ctx, s.db, ledgerID, actorID, actorName, "reimburse", "", payer, summary, now)
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE ledgers SET updated_at = ? WHERE id = ?`, now, ledgerID)
	return n, nil
}

func (s *Store) SaveAttachment(ctx context.Context, entryID, userID, filename, contentType string, data []byte) (*Attachment, error) {
	ledgerID, err := s.entryLedgerID(ctx, entryID)
	if err != nil {
		return nil, err
	}
	role, err := s.MemberRole(ctx, ledgerID, userID)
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
		LedgerID:    ledgerID,
		Filename:    filename,
		ContentType: contentType,
		SizeBytes:   int64(len(data)),
		StorageName: storageName,
		CreatedAt:   nowISO(),
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO attachments (id, entry_id, ledger_id, filename, content_type, size_bytes, storage_name, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, att.ID, att.EntryID, att.LedgerID, att.Filename, att.ContentType, att.SizeBytes, att.StorageName, att.CreatedAt)
	if err != nil {
		_ = os.Remove(fullPath)
		return nil, err
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE ledgers SET updated_at = ? WHERE id = ?`, att.CreatedAt, ledgerID)
	return att, nil
}

func (s *Store) GetAttachment(ctx context.Context, id string) (*Attachment, error) {
	var a Attachment
	err := s.db.QueryRowContext(ctx, `
		SELECT id, entry_id, ledger_id, filename, content_type, size_bytes, storage_name, created_at
		FROM attachments WHERE id = ?
	`, id).Scan(&a.ID, &a.EntryID, &a.LedgerID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.StorageName, &a.CreatedAt)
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
	role, err := s.MemberRole(ctx, a.LedgerID, userID)
	if err != nil {
		return err
	}
	if !canEditRole(role) {
		return errForbidden
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM attachments WHERE id = ?`, id); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(s.receiptDir, a.StorageName))
	return nil
}

func (s *Store) AttachmentPath(storageName string) string {
	return filepath.Join(s.receiptDir, storageName)
}

func (s *Store) listStorageNamesByLedger(ctx context.Context, ledgerID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT storage_name FROM attachments WHERE ledger_id = ?`, ledgerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func (s *Store) listStorageNamesByEntry(ctx context.Context, entryID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT storage_name FROM attachments WHERE entry_id = ?`, entryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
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

// --- Public Shares ---

func (s *Store) ListShares(ctx context.Context, ledgerID, userID string) ([]ShareLink, error) {
	role, err := s.MemberRole(ctx, ledgerID, userID)
	if err != nil {
		return nil, err
	}
	if !canEditRole(role) {
		return []ShareLink{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, ledger_id, token, code, expires_at, revoked, show_attachments, view_count, created_at
		FROM shares WHERE ledger_id = ? AND revoked = 0
		ORDER BY created_at DESC
	`, ledgerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ShareLink{}
	for rows.Next() {
		var sh ShareLink
		var rev, showAtt int
		if err := rows.Scan(&sh.ID, &sh.LedgerID, &sh.Token, &sh.Code, &sh.ExpiresAt, &rev, &showAtt, &sh.ViewCount, &sh.CreatedAt); err != nil {
			return nil, err
		}
		sh.Revoked = rev != 0
		sh.ShowAttachments = showAtt != 0
		out = append(out, sh)
	}
	return out, rows.Err()
}

func (s *Store) CreateShare(ctx context.Context, ledgerID, userID, code string, expireDays int, showAttachments bool) (*ShareLink, error) {
	role, err := s.MemberRole(ctx, ledgerID, userID)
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
		LedgerID:        ledgerID,
		Token:           token,
		Code:            code,
		ExpiresAt:       expiresAt,
		Revoked:         false,
		ShowAttachments: showAttachments,
		ViewCount:       0,
		CreatedAt:       nowISO(),
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO shares (id, ledger_id, token, code, expires_at, revoked, show_attachments, view_count, created_at)
		VALUES (?, ?, ?, ?, ?, 0, ?, 0, ?)
	`, sh.ID, sh.LedgerID, sh.Token, sh.Code, sh.ExpiresAt, showInt, sh.CreatedAt)
	if err != nil {
		return nil, err
	}
	return sh, nil
}

func (s *Store) RevokeShare(ctx context.Context, shareID, userID string) error {
	var ledgerID string
	err := s.db.QueryRowContext(ctx, `SELECT ledger_id FROM shares WHERE id = ?`, shareID).Scan(&ledgerID)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	role, err := s.MemberRole(ctx, ledgerID, userID)
	if err != nil {
		return err
	}
	if !canEditRole(role) {
		return errForbidden
	}
	_, err = s.db.ExecContext(ctx, `UPDATE shares SET revoked = 1 WHERE id = ?`, shareID)
	return err
}

func (s *Store) ShareByToken(ctx context.Context, token string) (*ShareLink, error) {
	var sh ShareLink
	var rev, showAtt int
	err := s.db.QueryRowContext(ctx, `
		SELECT id, ledger_id, token, code, expires_at, revoked, show_attachments, view_count, created_at
		FROM shares WHERE token = ?
	`, token).Scan(&sh.ID, &sh.LedgerID, &sh.Token, &sh.Code, &sh.ExpiresAt, &rev, &showAtt, &sh.ViewCount, &sh.CreatedAt)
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
	_, err := s.db.ExecContext(ctx, `UPDATE shares SET view_count = view_count + 1 WHERE id = ?`, shareID)
	return err
}

package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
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

type Ledger struct {
	ID           string `json:"id"`
	OwnerID      string `json:"ownerId"`
	OwnerName    string `json:"ownerName"`
	Name         string `json:"name"`
	Term         string `json:"term"`
	StudentCount int    `json:"studentCount"`
	Note         string `json:"note"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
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
	ID           string `json:"id"`
	EntryID      string `json:"entryId"`
	Title        string `json:"title"`
	Formula      string `json:"formula"`
	AmountCents  int64  `json:"amountCents"`
	Payer        string `json:"payer"`
	Reimbursed   bool   `json:"reimbursed"`
	ReimbursedAt string `json:"reimbursedAt"`
	Note         string `json:"note"`
	SortOrder    int    `json:"sortOrder"`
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
	Payer            string          `json:"payer"`
	PendingCents     int64           `json:"pendingCents"`
	ReimbursedCents  int64           `json:"reimbursedCents"`
	TotalCents       int64           `json:"totalCents"`
	PendingCount     int             `json:"pendingCount"`
	Items            []ReimburseItem `json:"items"`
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
	term TEXT NOT NULL DEFAULT '',
	student_count INTEGER NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ledgers_owner ON ledgers(owner_id, updated_at DESC);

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
`
	_, err := s.db.Exec(schema)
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

func (s *Store) ListLedgers(ctx context.Context, ownerID string) ([]LedgerWithSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, owner_id, owner_name, name, term, student_count, note, created_at, updated_at
		FROM ledgers WHERE owner_id = ?
		ORDER BY updated_at DESC, created_at DESC
	`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []LedgerWithSummary{}
	for rows.Next() {
		var l Ledger
		if err := rows.Scan(&l.ID, &l.OwnerID, &l.OwnerName, &l.Name, &l.Term, &l.StudentCount, &l.Note, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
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
	OwnerID             string
	OwnerName           string
	Name                string
	Term                string
	StudentCount        int
	Note                string
	InitialBalanceCents int64
	InitialFormula      string
	InitialTitle        string
	CarryFromLedgerID   string
}

func (s *Store) CreateLedger(ctx context.Context, in CreateLedgerInput) (*Ledger, error) {
	now := nowISO()
	l := &Ledger{
		ID:           uuid.NewString(),
		OwnerID:      in.OwnerID,
		OwnerName:    in.OwnerName,
		Name:         strings.TrimSpace(in.Name),
		Term:         strings.TrimSpace(in.Term),
		StudentCount: in.StudentCount,
		Note:         strings.TrimSpace(in.Note),
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	var carryCents int64
	var carryTitle string
	if in.CarryFromLedgerID != "" {
		src, err := s.GetLedgerOwned(ctx, in.CarryFromLedgerID, in.OwnerID)
		if err != nil {
			return nil, err
		}
		sum, err := s.ledgerSummary(ctx, src.ID)
		if err != nil {
			return nil, err
		}
		if sum.BalanceCents > 0 {
			carryCents = sum.BalanceCents
			label := src.Name
			if src.Term != "" {
				label += "（" + src.Term + "）"
			}
			carryTitle = "结转自 " + label
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO ledgers (id, owner_id, owner_name, name, term, student_count, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, l.ID, l.OwnerID, l.OwnerName, l.Name, l.Term, l.StudentCount, l.Note, l.CreatedAt, l.UpdatedAt)
	if err != nil {
		return nil, err
	}

	today := time.Now().Format("2006-01-02")
	if carryCents > 0 {
		eid := uuid.NewString()
		_, err = tx.ExecContext(ctx, `
			INSERT INTO entries (id, ledger_id, kind, title, category, occurred_on, sort_order, note, created_at, updated_at)
			VALUES (?, ?, 'income', ?, '上期结转', ?, 0, '', ?, ?)
		`, eid, l.ID, carryTitle, today, now, now)
		if err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO entry_items (id, entry_id, title, formula, amount_cents, payer, reimbursed, reimbursed_at, note, sort_order)
			VALUES (?, ?, ?, '', ?, '', 0, '', '', 0)
		`, uuid.NewString(), eid, carryTitle, carryCents)
		if err != nil {
			return nil, err
		}
	} else if in.InitialBalanceCents > 0 {
		title := strings.TrimSpace(in.InitialTitle)
		if title == "" {
			title = "期初班费"
		}
		eid := uuid.NewString()
		_, err = tx.ExecContext(ctx, `
			INSERT INTO entries (id, ledger_id, kind, title, category, occurred_on, sort_order, note, created_at, updated_at)
			VALUES (?, ?, 'income', ?, '班费收取', ?, 0, '', ?, ?)
		`, eid, l.ID, title, today, now, now)
		if err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO entry_items (id, entry_id, title, formula, amount_cents, payer, reimbursed, reimbursed_at, note, sort_order)
			VALUES (?, ?, ?, ?, ?, '', 0, '', '', 0)
		`, uuid.NewString(), eid, title, strings.TrimSpace(in.InitialFormula), in.InitialBalanceCents)
		if err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return l, nil
}

func (s *Store) GetLedger(ctx context.Context, id string) (*Ledger, error) {
	var l Ledger
	err := s.db.QueryRowContext(ctx, `
		SELECT id, owner_id, owner_name, name, term, student_count, note, created_at, updated_at
		FROM ledgers WHERE id = ?
	`, id).Scan(&l.ID, &l.OwnerID, &l.OwnerName, &l.Name, &l.Term, &l.StudentCount, &l.Note, &l.CreatedAt, &l.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Store) GetLedgerOwned(ctx context.Context, id, ownerID string) (*Ledger, error) {
	l, err := s.GetLedger(ctx, id)
	if err != nil {
		return nil, err
	}
	if l.OwnerID != ownerID {
		return nil, errForbidden
	}
	return l, nil
}

func (s *Store) UpdateLedger(ctx context.Context, id, ownerID, name, term string, studentCount int, note string) (*Ledger, error) {
	l, err := s.GetLedgerOwned(ctx, id, ownerID)
	if err != nil {
		return nil, err
	}
	l.Name = strings.TrimSpace(name)
	l.Term = strings.TrimSpace(term)
	l.StudentCount = studentCount
	l.Note = strings.TrimSpace(note)
	l.UpdatedAt = nowISO()
	_, err = s.db.ExecContext(ctx, `
		UPDATE ledgers SET name = ?, term = ?, student_count = ?, note = ?, updated_at = ?
		WHERE id = ?
	`, l.Name, l.Term, l.StudentCount, l.Note, l.UpdatedAt, l.ID)
	if err != nil {
		return nil, err
	}
	return l, nil
}

func (s *Store) DeleteLedger(ctx context.Context, id, ownerID string) error {
	if _, err := s.GetLedgerOwned(ctx, id, ownerID); err != nil {
		return err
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

func (s *Store) GetLedgerDetail(ctx context.Context, ledgerID string, includeAttachments bool) (*LedgerDetail, error) {
	l, err := s.GetLedger(ctx, ledgerID)
	if err != nil {
		return nil, err
	}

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
		SELECT i.id, i.entry_id, i.title, i.formula, i.amount_cents, i.payer, i.reimbursed, i.reimbursed_at, i.note, i.sort_order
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
		if err := itemRows.Scan(&it.ID, &it.EntryID, &it.Title, &it.Formula, &it.AmountCents, &it.Payer, &reim, &it.ReimbursedAt, &it.Note, &it.SortOrder); err != nil {
			return nil, err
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

	return &LedgerDetail{
		Ledger:         *l,
		Summary:        sum,
		Entries:        entries,
		Reimbursements: reimbursements,
		Categories:     categories,
	}, nil
}

type UpsertEntryItemInput struct {
	Title       string `json:"title"`
	Formula     string `json:"formula"`
	AmountCents int64  `json:"amountCents"`
	Payer       string `json:"payer"`
	Reimbursed  bool   `json:"reimbursed"`
	Note        string `json:"note"`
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
	if len(in.Items) == 0 {
		return errors.New("请至少填写一条明细")
	}
	for i := range in.Items {
		it := &in.Items[i]
		it.Title = strings.TrimSpace(it.Title)
		if it.Title == "" {
			if len(in.Items) == 1 {
				it.Title = in.Title
			} else {
				return fmt.Errorf("第 %d 条明细缺少名称", i+1)
			}
		}
		it.Formula = strings.TrimSpace(it.Formula)
		if it.Formula != "" {
			cents, err := EvalFormulaCents(it.Formula)
			if err != nil {
				return fmt.Errorf("第 %d 条明细算式错误：%w", i+1, err)
			}
			it.AmountCents = cents
		}
		if it.AmountCents < 0 {
			return fmt.Errorf("第 %d 条明细金额不能为负", i+1)
		}
		it.Payer = strings.TrimSpace(it.Payer)
		it.Note = strings.TrimSpace(it.Note)
	}
	return nil
}

func (s *Store) CreateEntry(ctx context.Context, ledgerID, ownerID string, in UpsertEntryInput) (*Entry, error) {
	if _, err := s.GetLedgerOwned(ctx, ledgerID, ownerID); err != nil {
		return nil, err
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
			INSERT INTO entry_items (id, entry_id, title, formula, amount_cents, payer, reimbursed, reimbursed_at, note, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, iid, eid, it.Title, it.Formula, it.AmountCents, it.Payer, reim, reimAt, it.Note, i)
		if err != nil {
			return nil, err
		}
		total += it.AmountCents
		items = append(items, EntryItem{
			ID:           iid,
			EntryID:      eid,
			Title:        it.Title,
			Formula:      it.Formula,
			AmountCents:  it.AmountCents,
			Payer:        it.Payer,
			Reimbursed:   reim != 0,
			ReimbursedAt: reimAt,
			Note:         it.Note,
			SortOrder:    i,
		})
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

func (s *Store) entryLedgerOwner(ctx context.Context, entryID string) (ledgerID, ownerID string, err error) {
	err = s.db.QueryRowContext(ctx, `
		SELECT e.ledger_id, l.owner_id
		FROM entries e JOIN ledgers l ON l.id = e.ledger_id
		WHERE e.id = ?
	`, entryID).Scan(&ledgerID, &ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", errNotFound
	}
	return ledgerID, ownerID, err
}

func (s *Store) UpdateEntry(ctx context.Context, entryID, ownerID string, in UpsertEntryInput) (*Entry, error) {
	ledgerID, owner, err := s.entryLedgerOwner(ctx, entryID)
	if err != nil {
		return nil, err
	}
	if owner != ownerID {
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
			INSERT INTO entry_items (id, entry_id, title, formula, amount_cents, payer, reimbursed, reimbursed_at, note, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, iid, entryID, it.Title, it.Formula, it.AmountCents, it.Payer, reim, reimAt, it.Note, i)
		if err != nil {
			return nil, err
		}
		total += it.AmountCents
		items = append(items, EntryItem{
			ID:           iid,
			EntryID:      entryID,
			Title:        it.Title,
			Formula:      it.Formula,
			AmountCents:  it.AmountCents,
			Payer:        it.Payer,
			Reimbursed:   reim != 0,
			ReimbursedAt: reimAt,
			Note:         it.Note,
			SortOrder:    i,
		})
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

func (s *Store) DeleteEntry(ctx context.Context, entryID, ownerID string) error {
	ledgerID, owner, err := s.entryLedgerOwner(ctx, entryID)
	if err != nil {
		return err
	}
	if owner != ownerID {
		return errForbidden
	}
	files, err := s.listStorageNamesByEntry(ctx, entryID)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM entries WHERE id = ?`, entryID); err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE ledgers SET updated_at = ? WHERE id = ?`, nowISO(), ledgerID)
	for _, f := range files {
		_ = os.Remove(filepath.Join(s.receiptDir, f))
	}
	return nil
}

func (s *Store) SetItemReimbursed(ctx context.Context, itemID, ownerID string, reimbursed bool) error {
	var ledgerID, owner string
	err := s.db.QueryRowContext(ctx, `
		SELECT e.ledger_id, l.owner_id
		FROM entry_items i
		JOIN entries e ON e.id = i.entry_id
		JOIN ledgers l ON l.id = e.ledger_id
		WHERE i.id = ?
	`, itemID).Scan(&ledgerID, &owner)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	if owner != ownerID {
		return errForbidden
	}
	now := nowISO()
	reim := 0
	reimAt := ""
	if reimbursed {
		reim = 1
		reimAt = now
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE entry_items SET reimbursed = ?, reimbursed_at = ? WHERE id = ?`, reim, reimAt, itemID); err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE ledgers SET updated_at = ? WHERE id = ?`, now, ledgerID)
	return nil
}

func (s *Store) ReimbursePayer(ctx context.Context, ledgerID, ownerID, payer string, reimbursed bool) (int64, error) {
	if _, err := s.GetLedgerOwned(ctx, ledgerID, ownerID); err != nil {
		return 0, err
	}
	now := nowISO()
	reim := 0
	reimAt := ""
	if reimbursed {
		reim = 1
		reimAt = now
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE entry_items
		SET reimbursed = ?, reimbursed_at = ?
		WHERE payer = ? AND entry_id IN (SELECT id FROM entries WHERE ledger_id = ? AND kind = 'expense')
	`, reim, reimAt, strings.TrimSpace(payer), ledgerID)
	if err != nil {
		return 0, err
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE ledgers SET updated_at = ? WHERE id = ?`, now, ledgerID)
	n, _ := res.RowsAffected()
	return n, nil
}

func (s *Store) SaveAttachment(ctx context.Context, entryID, ownerID, filename, contentType string, data []byte) (*Attachment, error) {
	ledgerID, owner, err := s.entryLedgerOwner(ctx, entryID)
	if err != nil {
		return nil, err
	}
	if owner != ownerID {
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

func (s *Store) GetAttachment(ctx context.Context, id string) (*Attachment, string, error) {
	var a Attachment
	var ownerID string
	err := s.db.QueryRowContext(ctx, `
		SELECT a.id, a.entry_id, a.ledger_id, a.filename, a.content_type, a.size_bytes, a.storage_name, a.created_at, l.owner_id
		FROM attachments a JOIN ledgers l ON l.id = a.ledger_id
		WHERE a.id = ?
	`, id).Scan(&a.ID, &a.EntryID, &a.LedgerID, &a.Filename, &a.ContentType, &a.SizeBytes, &a.StorageName, &a.CreatedAt, &ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", errNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return &a, ownerID, nil
}

func (s *Store) DeleteAttachment(ctx context.Context, id, ownerID string) error {
	a, owner, err := s.GetAttachment(ctx, id)
	if err != nil {
		return err
	}
	if owner != ownerID {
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

func (s *Store) ListShares(ctx context.Context, ledgerID, ownerID string) ([]ShareLink, error) {
	if _, err := s.GetLedgerOwned(ctx, ledgerID, ownerID); err != nil {
		return nil, err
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

func (s *Store) CreateShare(ctx context.Context, ledgerID, ownerID, code string, expireDays int, showAttachments bool) (*ShareLink, error) {
	if _, err := s.GetLedgerOwned(ctx, ledgerID, ownerID); err != nil {
		return nil, err
	}
	// 24 random bytes = 192 bits of entropy (>= 128 bits required by Vibebooth spec)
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

func (s *Store) RevokeShare(ctx context.Context, shareID, ownerID string) error {
	var owner string
	err := s.db.QueryRowContext(ctx, `
		SELECT l.owner_id FROM shares s JOIN ledgers l ON l.id = s.ledger_id WHERE s.id = ?
	`, shareID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	if owner != ownerID {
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

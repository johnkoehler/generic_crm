// Package store persists the mock CRM's relational data in SQLite.
//
// Deliberately rudimentary: a single *sql.DB with MaxOpenConns(1) means
// every query runs on one connection, so there's no concurrent-write
// locking to worry about. The flip side: while a *sql.Tx is open, every
// statement must go through that tx (using s.db would deadlock).
package store

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrValidation = errors.New("validation error")
	ErrDuplicate  = errors.New("duplicate email")
	ErrConflict   = errors.New("conflict")
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrValidation, fmt.Sprintf(format, a...))
}

// Notifier is notified after every successful mutation. Implementations
// must not block the caller for long (the webhook dispatcher fires async).
type Notifier interface {
	Notify(event, resource, id string)
}

type noopNotifier struct{}

func (noopNotifier) Notify(string, string, string) {}

type Store struct {
	db       *sql.DB
	notifier Notifier
}

// querier is satisfied by both *sql.DB and *sql.Tx.
type querier interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

type rowScanner interface {
	Scan(dest ...any) error
}

const schemaVersion = 3

const schema = `
CREATE TABLE IF NOT EXISTS leads (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	company TEXT NOT NULL DEFAULT '',
	email TEXT NOT NULL,
	source TEXT NOT NULL,
	status TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS organisations (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	website TEXT,
	phone TEXT,
	industry TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS contacts (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	email TEXT NOT NULL COLLATE NOCASE,
	phone TEXT,
	company TEXT NOT NULL DEFAULT '',
	organisation_id TEXT REFERENCES organisations(id),
	notes TEXT NOT NULL DEFAULT '[]', -- JSON array of "<timestamp>|<text>"
	last_contacted_at TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_contacts_email_unique ON contacts(email);
CREATE TABLE IF NOT EXISTS deals (
	id TEXT PRIMARY KEY,
	title TEXT NOT NULL,
	value REAL NOT NULL DEFAULT 0,
	stage TEXT NOT NULL,
	contact_id TEXT NOT NULL REFERENCES contacts(id),
	owner TEXT NOT NULL,
	expected_close_date TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS activities (
	id TEXT PRIMARY KEY,
	type TEXT NOT NULL,
	subject TEXT NOT NULL,
	due_date TEXT NOT NULL,
	completed INTEGER NOT NULL DEFAULT 0,
	contact_id TEXT REFERENCES contacts(id),
	deal_id TEXT REFERENCES deals(id),
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS emails (
	id TEXT PRIMARY KEY,
	from_addr TEXT NOT NULL,
	to_addr TEXT NOT NULL,
	subject TEXT NOT NULL,
	body TEXT NOT NULL,
	timestamp TEXT NOT NULL,
	direction TEXT NOT NULL,
	contact_id TEXT REFERENCES contacts(id),
	deal_id TEXT REFERENCES deals(id),
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
`

// domainTables lists the tables wiped by ResetDemoData (children first).
var domainTables = []string{"emails", "activities", "deals", "contacts", "organisations", "leads"}

// Open migrates the database to the current schema and returns a ready Store.
// db should already be configured with SetMaxOpenConns(1).
//
// A fresh database is created and seeded with demo data. A database from the
// original accounts/contacts/deals version is upgraded in place: its tables
// are kept as legacy_* (nothing is deleted), its contacts and deals are
// imported into the new schema, and the demo data is added alongside.
func Open(db *sql.DB, notifier Notifier) (*Store, error) {
	if notifier == nil {
		notifier = noopNotifier{}
	}
	s := &Store{db: db, notifier: notifier}

	var ver int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&ver); err != nil {
		return nil, fmt.Errorf("read schema version: %w", err)
	}
	if ver >= schemaVersion {
		return s, nil
	}
	if ver == 2 {
		// v3 adds organisations. Existing data is kept as is (no reseed); use
		// "Reset demo data" to get the seeded organisations.
		return s, upgradeV2ToV3(db)
	}

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := migrate(tx); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	if err := seed(tx); err != nil {
		return nil, fmt.Errorf("seed data: %w", err)
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s, nil
}

func migrate(tx *sql.Tx) error {
	var legacy int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='accounts'`).Scan(&legacy); err != nil {
		return err
	}
	if legacy > 0 {
		for _, stmt := range []string{
			`DROP INDEX IF EXISTS idx_contacts_email`,
			`ALTER TABLE deals RENAME TO legacy_deals`,
			`ALTER TABLE contacts RENAME TO legacy_contacts`,
			`ALTER TABLE accounts RENAME TO legacy_accounts`,
		} {
			if _, err := tx.Exec(stmt); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(schema); err != nil {
		return err
	}
	if legacy > 0 {
		return importLegacy(tx)
	}
	return nil
}

// importLegacy copies legacy contacts and deals into the new schema. Deals
// attach to their account's first contact; a deal whose account has no
// contact can't satisfy deals.contact_id and stays only in legacy_deals.
func importLegacy(tx *sql.Tx) error {
	rows, err := tx.Query(`
		SELECT c.id, c.first_name || ' ' || c.last_name, COALESCE(c.email, ''), c.phone, a.name, c.created_at, c.updated_at
		FROM legacy_contacts c JOIN legacy_accounts a ON a.id = c.account_id ORDER BY c.created_at`)
	if err != nil {
		return err
	}
	type lc struct {
		id, name, email, company, created, updated string
		phone                                      sql.NullString
	}
	var cs []lc
	for rows.Next() {
		var c lc
		if err := rows.Scan(&c.id, &c.name, &c.email, &c.phone, &c.company, &c.created, &c.updated); err != nil {
			rows.Close()
			return err
		}
		cs = append(cs, c)
	}
	rows.Close()
	for _, c := range cs {
		if c.email == "" { // email is required in the new model
			c.email = c.id + "@imported.invalid"
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO contacts (id, name, email, phone, company, notes, created_at, updated_at) VALUES (?,?,?,?,?,'[]',?,?)`,
			c.id, c.name, c.email, c.phone, c.company, legacyTime(c.created), legacyTime(c.updated)); err != nil {
			return err
		}
	}

	_, err = tx.Exec(`
		INSERT INTO deals (id, title, value, stage, contact_id, owner, expected_close_date, created_at, updated_at)
		SELECT d.id, d.name, COALESCE(d.amount, 0), CASE d.stage WHEN 'won' THEN 'Won' WHEN 'lost' THEN 'Lost' ELSE 'Lead In' END,
		       (SELECT c.id FROM legacy_contacts c WHERE c.account_id = d.account_id ORDER BY c.created_at LIMIT 1),
		       'Unassigned', COALESCE(NULLIF(d.close_date, ''), substr(d.created_at, 1, 10)), d.created_at, d.updated_at
		FROM legacy_deals d
		WHERE EXISTS (SELECT 1 FROM legacy_contacts c WHERE c.account_id = d.account_id)`)
	if err != nil {
		return err
	}
	// Re-format the imported timestamps to the new fixed-width layout.
	return normalizeDealTimes(tx)
}

func normalizeDealTimes(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT id, created_at, updated_at FROM deals WHERE length(created_at) != ?`, len(timeLayout))
	if err != nil {
		return err
	}
	type r struct{ id, c, u string }
	var all []r
	for rows.Next() {
		var x r
		if err := rows.Scan(&x.id, &x.c, &x.u); err != nil {
			rows.Close()
			return err
		}
		all = append(all, x)
	}
	rows.Close()
	for _, x := range all {
		if _, err := tx.Exec(`UPDATE deals SET created_at=?, updated_at=? WHERE id=?`, legacyTime(x.c), legacyTime(x.u), x.id); err != nil {
			return err
		}
	}
	return nil
}

// legacyTime converts the old nanosecond layout to the current one.
func legacyTime(s string) string {
	t, err := time.Parse("2006-01-02T15:04:05.000000000Z", s)
	if err != nil {
		return s
	}
	return formatTime(t)
}

// ---- helpers ----

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// timeLayout is fixed-width UTC, so lexical (TEXT) comparison in SQL and in
// JS agrees with chronological order, and it is a valid RFC 3339 / JS date.
const timeLayout = "2006-01-02T15:04:05.000Z"

func formatTime(t time.Time) string { return t.UTC().Format(timeLayout) }
func now() string                   { return formatTime(time.Now()) }

// normalizeTime parses any RFC 3339 timestamp and re-renders it in timeLayout.
func normalizeTime(field, v string) (string, error) {
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return "", invalid("%s must be an RFC3339 timestamp", field)
	}
	return formatTime(t), nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func normalizeLimit(limit int) int {
	if limit <= 0 {
		return -1 // SQLite treats LIMIT -1 as "no limit"
	}
	return limit
}

func (s *Store) exists(q querier, table, id string) (bool, error) {
	var n int
	err := q.QueryRow(fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE id = ?`, table), id).Scan(&n)
	return n > 0, err
}

// checkRef validates an optional foreign key.
func (s *Store) checkRef(q querier, field, table, id string) error {
	if id == "" {
		return nil
	}
	ok, err := s.exists(q, table, id)
	if err != nil {
		return err
	}
	if !ok {
		return invalid("%s %q does not exist", field, id)
	}
	return nil
}

func isUniqueErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// ---- admin / generic schema introspection ----
//
// Deliberately schema-agnostic: it reflects whatever tables and columns
// exist via sqlite_master rather than knowing about the CRM entities, so the
// admin view stays a plain relational-database browser.

type TableData struct {
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
}

func (s *Store) ListTables() ([]string, error) {
	rows, err := s.db.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func (s *Store) TableRows(table string) (TableData, error) {
	tables, err := s.ListTables()
	if err != nil {
		return TableData{}, err
	}
	sort.Strings(tables)
	found := false
	for _, t := range tables {
		if t == table {
			found = true
			break
		}
	}
	if !found {
		return TableData{}, ErrNotFound
	}

	// table is validated against the live sqlite_master listing above, so
	// it's safe to interpolate as an identifier here.
	rows, err := s.db.Query(fmt.Sprintf(`SELECT * FROM %q ORDER BY rowid`, table))
	if err != nil {
		return TableData{}, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return TableData{}, err
	}
	data := TableData{Columns: cols, Rows: [][]any{}}

	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return TableData{}, err
		}
		for i, v := range vals {
			if b, ok := v.([]byte); ok {
				vals[i] = string(b)
			}
		}
		data.Rows = append(data.Rows, vals)
	}
	return data, rows.Err()
}

// upgradeV2ToV3 adds the organisations table and contacts.organisation_id.
func upgradeV2ToV3(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(schema); err != nil { // creates organisations (IF NOT EXISTS)
		return err
	}
	var has int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('contacts') WHERE name = 'organisation_id'`).Scan(&has); err != nil {
		return err
	}
	if has == 0 {
		if _, err := tx.Exec(`ALTER TABLE contacts ADD COLUMN organisation_id TEXT REFERENCES organisations(id)`); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`PRAGMA user_version = 3`); err != nil {
		return err
	}
	return tx.Commit()
}

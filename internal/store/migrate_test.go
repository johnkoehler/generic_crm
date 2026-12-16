package store

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"

	"mockcrm/internal/model"
)

// A database from the original accounts/contacts/deals version is upgraded
// in place: legacy tables are kept, contacts and deals are imported.
func TestMigratesLegacyDatabase(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	ts := "2026-01-02T03:04:05.123456789Z"
	for _, q := range []string{
		`CREATE TABLE accounts (id TEXT PRIMARY KEY, name TEXT NOT NULL, industry TEXT, website TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE contacts (id TEXT PRIMARY KEY, account_id TEXT NOT NULL REFERENCES accounts(id), first_name TEXT NOT NULL, last_name TEXT NOT NULL, email TEXT, phone TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE UNIQUE INDEX idx_contacts_email ON contacts(email) WHERE email IS NOT NULL AND email != ''`,
		`CREATE TABLE deals (id TEXT PRIMARY KEY, account_id TEXT NOT NULL REFERENCES accounts(id), name TEXT NOT NULL, stage TEXT NOT NULL DEFAULT 'open', amount REAL, close_date TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`INSERT INTO accounts VALUES ('a1','Acme',NULL,NULL,'` + ts + `','` + ts + `'), ('a2','Empty Co',NULL,NULL,'` + ts + `','` + ts + `')`,
		`INSERT INTO contacts VALUES ('lc1','a1','Wile','Coyote','wile@acme.example.com','555','` + ts + `','` + ts + `')`,
		`INSERT INTO deals VALUES ('ld1','a1','Old won deal','won',500,'2026-03-01','` + ts + `','` + ts + `'), ('ld2','a2','No contact deal','open',1,NULL,'` + ts + `','` + ts + `')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("setup %q: %v", q, err)
		}
	}

	s, err := Open(db, nil)
	if err != nil {
		t.Fatalf("open/migrate: %v", err)
	}

	c, err := s.GetContact("lc1")
	if err != nil || c.Name != "Wile Coyote" || c.Company != "Acme" || c.UpdatedAt != "2026-01-02T03:04:05.123Z" {
		t.Fatalf("imported contact: %+v, %v", c, err)
	}
	d, err := s.GetDeal("ld1")
	if err != nil || d.Stage != "Won" || d.ContactID != "lc1" || d.Value != 500 || d.Title != "Old won deal" {
		t.Fatalf("imported deal: %+v, %v", d, err)
	}
	if _, err := s.GetDeal("ld2"); err != ErrNotFound {
		t.Fatalf("deal whose account has no contact can't be imported; got %v", err)
	}

	var n int
	for _, tbl := range []string{"legacy_accounts", "legacy_contacts", "legacy_deals"} {
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + tbl).Scan(&n); err != nil || n == 0 {
			t.Fatalf("%s should be kept with its rows: n=%d err=%v", tbl, n, err)
		}
	}
	if st, _ := s.State(); len(st.Leads) == 0 || len(st.Contacts) < 6 {
		t.Fatalf("demo data should be seeded alongside imports: %+v", st)
	}

	// Reopening must not migrate (or seed) again.
	before, _ := s.State()
	s2, err := Open(db, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s2.State()
	if len(before.Contacts) != len(after.Contacts) || len(before.Deals) != len(after.Deals) {
		t.Fatal("reopen changed data")
	}
}

// A v2 database (no organisations) is upgraded in place without reseeding.
func TestUpgradesV2AddsOrganisations(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	for _, q := range []string{
		`CREATE TABLE contacts (id TEXT PRIMARY KEY, name TEXT NOT NULL, email TEXT NOT NULL COLLATE NOCASE, phone TEXT, company TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '[]', last_contacted_at TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`INSERT INTO contacts VALUES ('k1','Old Timer','old@x.test',NULL,'Old Co','[]',NULL,'2026-01-01T00:00:00.000Z','2026-01-01T00:00:00.000Z')`,
		`PRAGMA user_version = 2`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("setup %q: %v", q, err)
		}
	}
	s, err := Open(db, nil)
	if err != nil {
		t.Fatalf("open/upgrade: %v", err)
	}
	c, err := s.GetContact("k1")
	if err != nil || c.Company != "Old Co" || c.OrganisationID != "" {
		t.Fatalf("existing contact: %+v %v", c, err)
	}
	if st, _ := s.State(); len(st.Contacts) != 1 || len(st.Organisations) != 0 {
		t.Fatalf("must not reseed: %d contacts, %d organisations", len(st.Contacts), len(st.Organisations))
	}
	if _, err := s.CreateOrganisation(model.Organisation{Name: "New Org"}); err != nil {
		t.Fatal(err)
	}
	var v int
	_ = db.QueryRow(`PRAGMA user_version`).Scan(&v)
	if v != 3 {
		t.Fatalf("user_version = %d", v)
	}
}

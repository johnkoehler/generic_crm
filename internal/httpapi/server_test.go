package httpapi

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"mockcrm/internal/model"
	"mockcrm/internal/store"
)

const testToken = "test-token"

func newTestServer(t *testing.T) *Server {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })

	s, err := store.Open(db, nil)
	if err != nil {
		t.Fatalf("init test store: %v", err)
	}
	return New(s, testToken, nil)
}

func do(t *testing.T, srv *Server, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body != nil {
		b, _ := json.Marshal(body)
		r = httptest.NewRequest(method, path, bytes.NewReader(b))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, r)
	return w
}

// call is do() with the valid token, asserting the status and decoding into dst.
func call[T any](t *testing.T, srv *Server, method, path string, body any, wantStatus int) T {
	t.Helper()
	w := do(t, srv, method, path, testToken, body)
	if w.Code != wantStatus {
		t.Fatalf("%s %s: expected %d, got %d: %s", method, path, wantStatus, w.Code, w.Body.String())
	}
	var out T
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %q: %v", w.Body.String(), err)
		}
	}
	return out
}

func state(t *testing.T, srv *Server) model.State {
	return call[model.State](t, srv, "GET", "/api/state", nil, 200)
}

func TestHealthAndAuth(t *testing.T) {
	srv := newTestServer(t)
	if w := do(t, srv, "GET", "/health", "", nil); w.Code != 200 {
		t.Fatalf("health: %d", w.Code)
	}
	for _, tok := range []string{"", "wrong"} {
		if w := do(t, srv, "GET", "/api/contacts", tok, nil); w.Code != 401 {
			t.Fatalf("token %q: expected 401, got %d", tok, w.Code)
		}
	}
}

func TestUIServedWithSPAFallback(t *testing.T) {
	srv := newTestServer(t)
	for _, p := range []string{"/", "/contacts", "/insights"} {
		if w := do(t, srv, "GET", p, "", nil); w.Code != 200 {
			t.Fatalf("GET %s: expected 200, got %d", p, w.Code)
		}
	}
	if w := do(t, srv, "GET", "/api/nope", testToken, nil); w.Code != 404 {
		t.Fatalf("unknown api path: expected 404, got %d", w.Code)
	}
}

func TestSeedDataPresent(t *testing.T) {
	st := state(t, newTestServer(t))
	if len(st.Leads) == 0 || len(st.Contacts) == 0 || len(st.Deals) == 0 || len(st.Activities) == 0 || len(st.Emails) == 0 {
		t.Fatalf("expected every entity seeded, got %d/%d/%d/%d/%d", len(st.Leads), len(st.Contacts), len(st.Deals), len(st.Activities), len(st.Emails))
	}
}

func TestDealCRUDAndUpdatedSince(t *testing.T) {
	srv := newTestServer(t)
	contact := state(t, srv).Contacts[0]

	d := call[model.Deal](t, srv, "POST", "/api/deals", map[string]any{"title": "Test deal", "value": 100, "contactId": contact.ID}, 201)
	if d.Stage != "Lead In" || d.ID == "" {
		t.Fatalf("unexpected deal: %+v", d)
	}
	cutoff := d.UpdatedAt
	time.Sleep(3 * time.Millisecond)

	u := call[model.Deal](t, srv, "PATCH", "/api/deals/"+d.ID, map[string]any{"stage": "Won"}, 200)
	if u.Stage != "Won" || u.Title != "Test deal" || u.UpdatedAt <= cutoff {
		t.Fatalf("patch should change only stage and bump updatedAt: %+v", u)
	}

	list := call[[]model.Deal](t, srv, "GET", "/api/deals?updated_since="+cutoff, nil, 200)
	if len(list) != 1 || list[0].ID != d.ID {
		t.Fatalf("updated_since should return just the patched deal, got %+v", list)
	}

	call[any](t, srv, "DELETE", "/api/deals/"+d.ID, nil, 204)
	call[any](t, srv, "GET", "/api/deals/"+d.ID, nil, 404)
}

func TestValidation(t *testing.T) {
	srv := newTestServer(t)
	c := state(t, srv).Contacts[0]
	call[any](t, srv, "POST", "/api/deals", map[string]any{"title": "x", "contactId": "nope"}, 400)
	call[any](t, srv, "POST", "/api/deals", map[string]any{"title": "x", "contactId": c.ID, "stage": "bogus"}, 400)
	call[any](t, srv, "POST", "/api/leads", map[string]any{"name": "A", "email": "a@x.io", "status": "bogus"}, 400)
	call[any](t, srv, "POST", "/api/activities", map[string]any{"subject": "s", "dueDate": "not-a-date"}, 400)
	call[any](t, srv, "POST", "/api/contacts", map[string]any{"name": "Dup", "email": c.Email}, 409)
	call[any](t, srv, "POST", "/api/contacts", map[string]any{"name": "Dup", "email": "DUP@x.io", "bogus": 1}, 400)
}

func TestConvertLeadReusesContactAndRemovesLead(t *testing.T) {
	srv := newTestServer(t)
	before := state(t, srv)

	// l6 shares hermione@ministryofmagic.org with an existing contact.
	res := call[struct {
		Contact model.Contact `json:"contact"`
		Deal    model.Deal    `json:"deal"`
	}](t, srv, "POST", "/api/leads/l6/convert", nil, 201)
	if res.Contact.ID != "c1" || res.Deal.ContactID != "c1" || res.Deal.Stage != "Lead In" {
		t.Fatalf("unexpected conversion: %+v", res)
	}
	// l1 has a brand-new email: a contact must be created.
	call[any](t, srv, "POST", "/api/leads/l1/convert", nil, 201)

	after := state(t, srv)
	if len(after.Leads) != len(before.Leads)-2 || len(after.Contacts) != len(before.Contacts)+1 || len(after.Deals) != len(before.Deals)+2 {
		t.Fatalf("counts after convert: leads %d contacts %d deals %d", len(after.Leads), len(after.Contacts), len(after.Deals))
	}
	call[any](t, srv, "POST", "/api/leads/l6/convert", nil, 404)
}

func TestEmailAutoAssociation(t *testing.T) {
	srv := newTestServer(t)

	// hermione@ministryofmagic.org is contact c1, whose open deal is d1 (Negotiation).
	in := call[model.EmailMessage](t, srv, "POST", "/api/emails", map[string]any{"from": "Hermione@MinistryOfMagic.org", "to": model.Me, "subject": "hi", "body": "b"}, 201)
	if in.ContactID != "c1" || in.DealID != "d1" || in.Direction != "inbound" {
		t.Fatalf("inbound not associated: %+v", in)
	}

	// Sending marks the contact as contacted.
	out := call[model.EmailMessage](t, srv, "POST", "/api/emails", map[string]any{"from": model.Me, "to": "albus@hogwarts.edu", "subject": "s", "body": "b"}, 201)
	if out.ContactID != "c2" || out.Direction != "outbound" {
		t.Fatalf("outbound not associated: %+v", out)
	}
	c2 := call[model.Contact](t, srv, "GET", "/api/contacts/c2", nil, 200)
	if c2.LastContactedAt != out.Timestamp {
		t.Fatalf("lastContactedAt %q, want %q", c2.LastContactedAt, out.Timestamp)
	}

	// Unmatched mail stays unlinked until reassigned manually (deal follows).
	un := call[model.EmailMessage](t, srv, "POST", "/api/emails", map[string]any{"from": "who@nowhere.io", "to": model.Me, "subject": "s", "body": "b"}, 201)
	if un.ContactID != "" {
		t.Fatalf("unexpected match: %+v", un)
	}
	re := call[model.EmailMessage](t, srv, "PATCH", "/api/emails/"+un.ID, map[string]any{"contactId": "c3"}, 200)
	if re.ContactID != "c3" || re.DealID != "d3" {
		t.Fatalf("reassign should link c3's open deal: %+v", re)
	}

	sim := call[model.EmailMessage](t, srv, "POST", "/api/emails/simulate", nil, 201)
	if sim.Direction != "inbound" {
		t.Fatalf("simulated email: %+v", sim)
	}
}

func TestNewContactAdoptsUnmatchedEmails(t *testing.T) {
	srv := newTestServer(t)
	// Seed email e4 is from gilderoy@lockhartenterprises.com and unmatched.
	c := call[model.Contact](t, srv, "POST", "/api/contacts", map[string]any{"name": "Stranger", "email": "gilderoy@lockhartenterprises.com"}, 201)
	e := call[model.EmailMessage](t, srv, "GET", "/api/emails/e4", nil, 200)
	if e.ContactID != c.ID {
		t.Fatalf("e4 should attach to the new contact, got %q", e.ContactID)
	}
}

func TestCompletingActivityUpdatesLastContacted(t *testing.T) {
	srv := newTestServer(t)
	before := call[model.Contact](t, srv, "GET", "/api/contacts/c1", nil, 200)
	a := call[model.Activity](t, srv, "PATCH", "/api/activities/a1", map[string]any{"completed": true}, 200)
	if !a.Completed {
		t.Fatalf("activity not completed: %+v", a)
	}
	after := call[model.Contact](t, srv, "GET", "/api/contacts/c1", nil, 200)
	if after.LastContactedAt <= before.LastContactedAt {
		t.Fatalf("lastContactedAt not advanced: %q -> %q", before.LastContactedAt, after.LastContactedAt)
	}
}

func TestNotesAndContactDelete(t *testing.T) {
	srv := newTestServer(t)
	c := call[model.Contact](t, srv, "POST", "/api/contacts/c1/notes", map[string]any{"text": "called back"}, 200)
	if len(c.Notes) != 2 {
		t.Fatalf("expected seeded note + new note, got %v", c.Notes)
	}
	call[any](t, srv, "DELETE", "/api/contacts/c1", nil, 409) // still has deals

	// A contact without deals can go; its emails/activities are unlinked, not deleted.
	n := call[model.Contact](t, srv, "POST", "/api/contacts", map[string]any{"name": "Temp", "email": "temp@x.io"}, 201)
	call[any](t, srv, "DELETE", "/api/contacts/"+n.ID, nil, 204)
}

func TestResetDemoData(t *testing.T) {
	srv := newTestServer(t)
	call[any](t, srv, "DELETE", "/api/activities/a1", nil, 204)
	call[any](t, srv, "POST", "/api/admin/reset", nil, 200)
	call[any](t, srv, "GET", "/api/activities/a1", nil, 200)
}

func TestAdminTableBrowser(t *testing.T) {
	srv := newTestServer(t)
	tables := call[[]string](t, srv, "GET", "/api/admin/tables", nil, 200)
	if len(tables) < 5 {
		t.Fatalf("expected the CRM tables, got %v", tables)
	}
	data := call[store.TableData](t, srv, "GET", "/api/admin/tables/contacts", nil, 200)
	if len(data.Rows) == 0 || len(data.Columns) == 0 {
		t.Fatalf("empty table data: %+v", data)
	}
	call[any](t, srv, "GET", "/api/admin/tables/nope", nil, 404)
}

func TestOrganisationsCRUDAndContactLink(t *testing.T) {
	srv := newTestServer(t)
	if st := state(t, srv); len(st.Organisations) != 5 {
		t.Fatalf("seed organisations = %d, want 5", len(st.Organisations))
	}

	org := call[model.Organisation](t, srv, "POST", "/api/organisations", map[string]any{"name": " Acme ", "website": "https://acme.test", "industry": "Tools"}, 201)
	if org.ID == "" || org.Name != "Acme" || org.UpdatedAt == "" {
		t.Fatalf("created = %+v", org)
	}
	call[map[string]any](t, srv, "POST", "/api/organisations", map[string]any{"name": " "}, 400)

	// A contact joining an organisation takes its name as company.
	c := call[model.Contact](t, srv, "POST", "/api/contacts", map[string]any{"name": "Wile Coyote", "email": "wile@acme.test", "company": "ignored", "organisationId": org.ID}, 201)
	if c.OrganisationID != org.ID || c.Company != "Acme" {
		t.Fatalf("contact = %+v", c)
	}
	call[map[string]any](t, srv, "POST", "/api/contacts", map[string]any{"name": "X", "email": "x@acme.test", "organisationId": "nope"}, 400)

	// Renaming the organisation renames members' company and bumps them for pollers.
	before := c.UpdatedAt
	call[model.Organisation](t, srv, "PATCH", "/api/organisations/"+org.ID, map[string]any{"name": "Acme Inc"}, 200)
	got := call[model.Contact](t, srv, "GET", "/api/contacts/"+c.ID, nil, 200)
	if got.Company != "Acme Inc" || got.UpdatedAt <= before {
		t.Fatalf("after rename: %+v (before %s)", got, before)
	}

	// Deleting an organisation that still has contacts is refused.
	call[map[string]any](t, srv, "DELETE", "/api/organisations/"+org.ID, nil, 409)
	call[map[string]any](t, srv, "DELETE", "/api/contacts/"+c.ID, nil, 204)
	call[map[string]any](t, srv, "DELETE", "/api/organisations/"+org.ID, nil, 204)
	call[map[string]any](t, srv, "GET", "/api/organisations/"+org.ID, nil, 404)
}

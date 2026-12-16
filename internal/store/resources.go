package store

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"mockcrm/internal/model"
)

// inTx runs fn in a transaction. Inside fn, use only the tx (never s.db).
func (s *Store) inTx(fn func(tx *sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func listRows[T any](q querier, cols, table, order string, since *time.Time, limit, offset int, scan func(rowScanner) (T, error)) ([]T, error) {
	query := `SELECT ` + cols + ` FROM ` + table
	args := []any{}
	if since != nil {
		query += ` WHERE updated_at > ?`
		args = append(args, formatTime(*since))
	}
	query += ` ORDER BY ` + order + `, id LIMIT ? OFFSET ?`
	args = append(args, normalizeLimit(limit), offset)
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func getRow[T any](q querier, cols, table, id string, scan func(rowScanner) (T, error)) (T, error) {
	return scan(q.QueryRow(`SELECT `+cols+` FROM `+table+` WHERE id = ?`, id))
}

func notFound(err error) error {
	if err == sql.ErrNoRows {
		return ErrNotFound
	}
	return err
}

func deleteRow(q querier, table, id string) error {
	res, err := q.Exec(`DELETE FROM `+table+` WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- leads ----

const leadCols = `id, name, company, email, source, status, created_at, updated_at`

func scanLead(rs rowScanner) (l model.Lead, err error) {
	err = rs.Scan(&l.ID, &l.Name, &l.Company, &l.Email, &l.Source, &l.Status, &l.CreatedAt, &l.UpdatedAt)
	return l, notFound(err)
}

func (s *Store) ListLeads(since *time.Time, limit, offset int) ([]model.Lead, error) {
	return listRows(s.db, leadCols, "leads", "created_at", since, limit, offset, scanLead)
}

func (s *Store) GetLead(id string) (model.Lead, error) {
	return getRow(s.db, leadCols, "leads", id, scanLead)
}

func validateLead(l *model.Lead) error {
	l.Name, l.Email = strings.TrimSpace(l.Name), strings.TrimSpace(l.Email)
	if l.Name == "" || l.Email == "" {
		return invalid("name and email are required")
	}
	if l.Source == "" {
		l.Source = "Web"
	}
	if l.Status == "" {
		l.Status = "New"
	}
	if !model.Valid(model.LeadSources, l.Source) {
		return invalid("source must be one of %v", model.LeadSources)
	}
	if !model.Valid(model.LeadStatuses, l.Status) {
		return invalid("status must be one of %v", model.LeadStatuses)
	}
	return nil
}

func insertLead(q querier, l model.Lead) error {
	_, err := q.Exec(`INSERT INTO leads (`+leadCols+`) VALUES (?,?,?,?,?,?,?,?)`,
		l.ID, l.Name, l.Company, l.Email, l.Source, l.Status, l.CreatedAt, l.UpdatedAt)
	return err
}

func (s *Store) CreateLead(l model.Lead) (model.Lead, error) {
	if err := validateLead(&l); err != nil {
		return l, err
	}
	l.ID, l.CreatedAt, l.UpdatedAt = newID(), now(), now()
	if err := insertLead(s.db, l); err != nil {
		return l, err
	}
	s.notifier.Notify("created", "leads", l.ID)
	return l, nil
}

func (s *Store) UpdateLead(id string, l model.Lead) (model.Lead, error) {
	cur, err := s.GetLead(id)
	if err != nil {
		return l, err
	}
	if err := validateLead(&l); err != nil {
		return l, err
	}
	l.ID, l.CreatedAt, l.UpdatedAt = id, cur.CreatedAt, now()
	if _, err := s.db.Exec(`UPDATE leads SET name=?, company=?, email=?, source=?, status=?, updated_at=? WHERE id=?`,
		l.Name, l.Company, l.Email, l.Source, l.Status, l.UpdatedAt, id); err != nil {
		return l, err
	}
	s.notifier.Notify("updated", "leads", id)
	return l, nil
}

func (s *Store) DeleteLead(id string) error {
	if err := deleteRow(s.db, "leads", id); err != nil {
		return err
	}
	s.notifier.Notify("deleted", "leads", id)
	return nil
}

// ConvertLead turns a lead into a contact (reusing one with the same email)
// plus a Lead In deal, and removes the lead. All-or-nothing.
func (s *Store) ConvertLead(id string) (model.Contact, model.Deal, error) {
	var contact model.Contact
	var deal model.Deal
	created := false
	err := s.inTx(func(tx *sql.Tx) error {
		lead, err := getRow(tx, leadCols, "leads", id, scanLead)
		if err != nil {
			return err
		}
		contact, err = contactByEmail(tx, lead.Email)
		if err == ErrNotFound {
			contact = model.Contact{ID: newID(), Name: lead.Name, Email: lead.Email, Company: lead.Company, Notes: []string{}, UpdatedAt: now()}
			if err = insertContact(tx, contact, contact.UpdatedAt); err != nil {
				return err
			}
			created = true
		} else if err != nil {
			return err
		}
		title := lead.Company + " deal"
		if lead.Company == "" {
			title = lead.Name + " deal"
		}
		deal = model.Deal{
			ID: newID(), Title: title, Stage: model.StageLeadIn, ContactID: contact.ID, Owner: "Unassigned",
			ExpectedCloseDate: time.Now().AddDate(0, 0, 30).Format("2006-01-02"), UpdatedAt: now(),
		}
		if err := insertDeal(tx, deal, deal.UpdatedAt); err != nil {
			return err
		}
		if err := relinkEmails(tx, contact); err != nil {
			return err
		}
		return deleteRow(tx, "leads", id)
	})
	if err != nil {
		return contact, deal, err
	}
	if created {
		s.notifier.Notify("created", "contacts", contact.ID)
	}
	s.notifier.Notify("created", "deals", deal.ID)
	s.notifier.Notify("deleted", "leads", id)
	return contact, deal, nil
}

// ---- organisations ----

const organisationCols = `id, name, website, phone, industry, updated_at`

func scanOrganisation(rs rowScanner) (o model.Organisation, err error) {
	var web, phone, industry sql.NullString
	if err = rs.Scan(&o.ID, &o.Name, &web, &phone, &industry, &o.UpdatedAt); err != nil {
		return o, notFound(err)
	}
	o.Website, o.Phone, o.Industry = web.String, phone.String, industry.String
	return o, nil
}

func (s *Store) ListOrganisations(since *time.Time, limit, offset int) ([]model.Organisation, error) {
	return listRows(s.db, organisationCols, "organisations", "created_at", since, limit, offset, scanOrganisation)
}

func (s *Store) GetOrganisation(id string) (model.Organisation, error) {
	return getRow(s.db, organisationCols, "organisations", id, scanOrganisation)
}

func validateOrganisation(o *model.Organisation) error {
	o.Name = strings.TrimSpace(o.Name)
	if o.Name == "" {
		return invalid("name is required")
	}
	return nil
}

func insertOrganisation(q querier, o model.Organisation, createdAt string) error {
	_, err := q.Exec(`INSERT INTO organisations (id, name, website, phone, industry, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
		o.ID, o.Name, nullable(o.Website), nullable(o.Phone), nullable(o.Industry), createdAt, o.UpdatedAt)
	return err
}

func (s *Store) CreateOrganisation(o model.Organisation) (model.Organisation, error) {
	if err := validateOrganisation(&o); err != nil {
		return o, err
	}
	o.ID, o.UpdatedAt = newID(), now()
	if err := insertOrganisation(s.db, o, o.UpdatedAt); err != nil {
		return o, err
	}
	s.notifier.Notify("created", "organisations", o.ID)
	return o, nil
}

// UpdateOrganisation saves o. If the name changed, member contacts' company
// is updated (and their updatedAt bumped, so pollers see them change).
func (s *Store) UpdateOrganisation(id string, o model.Organisation) (model.Organisation, error) {
	cur, err := s.GetOrganisation(id)
	if err != nil {
		return o, err
	}
	if err := validateOrganisation(&o); err != nil {
		return o, err
	}
	o.ID, o.UpdatedAt = id, now()
	var renamed []string
	err = s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE organisations SET name=?, website=?, phone=?, industry=?, updated_at=? WHERE id=?`,
			o.Name, nullable(o.Website), nullable(o.Phone), nullable(o.Industry), o.UpdatedAt, id); err != nil {
			return err
		}
		if o.Name == cur.Name {
			return nil
		}
		rows, err := tx.Query(`SELECT id FROM contacts WHERE organisation_id = ?`, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var cid string
			if err := rows.Scan(&cid); err != nil {
				rows.Close()
				return err
			}
			renamed = append(renamed, cid)
		}
		rows.Close()
		_, err = tx.Exec(`UPDATE contacts SET company = ?, updated_at = ? WHERE organisation_id = ?`, o.Name, o.UpdatedAt, id)
		return err
	})
	if err != nil {
		return o, err
	}
	s.notifier.Notify("updated", "organisations", id)
	for _, cid := range renamed {
		s.notifier.Notify("updated", "contacts", cid)
	}
	return o, nil
}

// DeleteOrganisation refuses (ErrConflict) while contacts still belong to it.
func (s *Store) DeleteOrganisation(id string) error {
	err := s.inTx(func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM contacts WHERE organisation_id = ?`, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrConflict
		}
		return deleteRow(tx, "organisations", id)
	})
	if err != nil {
		return err
	}
	s.notifier.Notify("deleted", "organisations", id)
	return nil
}

// ---- contacts ----

const contactCols = `id, name, email, phone, company, organisation_id, notes, last_contacted_at, updated_at`

func scanContact(rs rowScanner) (c model.Contact, err error) {
	var phone, last, org sql.NullString
	var notes string
	if err = rs.Scan(&c.ID, &c.Name, &c.Email, &phone, &c.Company, &org, &notes, &last, &c.UpdatedAt); err != nil {
		return c, notFound(err)
	}
	c.Phone, c.LastContactedAt, c.OrganisationID = phone.String, last.String, org.String
	if json.Unmarshal([]byte(notes), &c.Notes) != nil || c.Notes == nil {
		c.Notes = []string{}
	}
	return c, nil
}

func (s *Store) ListContacts(since *time.Time, limit, offset int) ([]model.Contact, error) {
	return listRows(s.db, contactCols, "contacts", "created_at", since, limit, offset, scanContact)
}

func (s *Store) GetContact(id string) (model.Contact, error) {
	return getRow(s.db, contactCols, "contacts", id, scanContact)
}

func contactByEmail(q querier, email string) (model.Contact, error) {
	return scanContact(q.QueryRow(`SELECT `+contactCols+` FROM contacts WHERE email = ? COLLATE NOCASE`, email))
}

// validateContact normalises c. When it belongs to an organisation, company
// is set to that organisation's name, so the two never disagree.
func validateContact(q querier, c *model.Contact) error {
	c.Name, c.Email = strings.TrimSpace(c.Name), strings.TrimSpace(c.Email)
	if c.Name == "" || c.Email == "" {
		return invalid("name and email are required")
	}
	if c.OrganisationID != "" {
		org, err := getRow(q, organisationCols, "organisations", c.OrganisationID, scanOrganisation)
		if err == ErrNotFound {
			return invalid("organisationId %q does not exist", c.OrganisationID)
		}
		if err != nil {
			return err
		}
		c.Company = org.Name
	}
	if c.Notes == nil {
		c.Notes = []string{}
	}
	if c.LastContactedAt != "" {
		t, err := normalizeTime("lastContactedAt", c.LastContactedAt)
		if err != nil {
			return err
		}
		c.LastContactedAt = t
	}
	return nil
}

func insertContact(q querier, c model.Contact, createdAt string) error {
	notes, _ := json.Marshal(c.Notes)
	_, err := q.Exec(`INSERT INTO contacts (id, name, email, phone, company, organisation_id, notes, last_contacted_at, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		c.ID, c.Name, c.Email, nullable(c.Phone), c.Company, nullable(c.OrganisationID), string(notes), nullable(c.LastContactedAt), createdAt, c.UpdatedAt)
	if isUniqueErr(err) {
		return ErrDuplicate
	}
	return err
}

func (s *Store) CreateContact(c model.Contact) (model.Contact, error) {
	c.ID, c.UpdatedAt = newID(), now()
	err := s.inTx(func(tx *sql.Tx) error {
		if err := validateContact(tx, &c); err != nil {
			return err
		}
		if err := insertContact(tx, c, c.UpdatedAt); err != nil {
			return err
		}
		return relinkEmails(tx, c)
	})
	if err != nil {
		return c, err
	}
	s.notifier.Notify("created", "contacts", c.ID)
	return c, nil
}

func (s *Store) UpdateContact(id string, c model.Contact) (model.Contact, error) {
	if _, err := s.GetContact(id); err != nil {
		return c, err
	}
	c.ID, c.UpdatedAt = id, now()
	err := s.inTx(func(tx *sql.Tx) error {
		if err := validateContact(tx, &c); err != nil {
			return err
		}
		notes, _ := json.Marshal(c.Notes)
		_, err := tx.Exec(`UPDATE contacts SET name=?, email=?, phone=?, company=?, organisation_id=?, notes=?, last_contacted_at=?, updated_at=? WHERE id=?`,
			c.Name, c.Email, nullable(c.Phone), c.Company, nullable(c.OrganisationID), string(notes), nullable(c.LastContactedAt), c.UpdatedAt, id)
		if isUniqueErr(err) {
			return ErrDuplicate
		}
		if err != nil {
			return err
		}
		return relinkEmails(tx, c)
	})
	if err != nil {
		return c, err
	}
	s.notifier.Notify("updated", "contacts", id)
	return c, nil
}

// AddNote appends a server-timestamped note ("<timestamp>|<text>").
func (s *Store) AddNote(id, text string) (model.Contact, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return model.Contact{}, invalid("text is required")
	}
	c, err := s.GetContact(id)
	if err != nil {
		return c, err
	}
	c.Notes = append(c.Notes, now()+"|"+text)
	return s.UpdateContact(id, c)
}

// DeleteContact refuses while deals still reference the contact; activities
// and emails are kept but unlinked.
func (s *Store) DeleteContact(id string) error {
	err := s.inTx(func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM deals WHERE contact_id = ?`, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrConflict
		}
		if err := deleteRow(tx, "contacts", id); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE activities SET contact_id = NULL WHERE contact_id = ?`, id); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE emails SET contact_id = NULL, deal_id = NULL WHERE contact_id = ?`, id)
		return err
	})
	if err != nil {
		return err
	}
	s.notifier.Notify("deleted", "contacts", id)
	return nil
}

// ---- deals ----

const dealCols = `id, title, value, stage, contact_id, owner, expected_close_date, updated_at`

func scanDeal(rs rowScanner) (d model.Deal, err error) {
	err = rs.Scan(&d.ID, &d.Title, &d.Value, &d.Stage, &d.ContactID, &d.Owner, &d.ExpectedCloseDate, &d.UpdatedAt)
	return d, notFound(err)
}

func (s *Store) ListDeals(since *time.Time, limit, offset int) ([]model.Deal, error) {
	return listRows(s.db, dealCols, "deals", "created_at", since, limit, offset, scanDeal)
}

func (s *Store) GetDeal(id string) (model.Deal, error) {
	return getRow(s.db, dealCols, "deals", id, scanDeal)
}

func (s *Store) validateDeal(q querier, d *model.Deal) error {
	d.Title = strings.TrimSpace(d.Title)
	if d.Title == "" {
		return invalid("title is required")
	}
	if d.Value < 0 {
		return invalid("value must be >= 0")
	}
	if d.Stage == "" {
		d.Stage = model.StageLeadIn
	}
	if !model.Valid(model.DealStages, d.Stage) {
		return invalid("stage must be one of %v", model.DealStages)
	}
	if d.Owner == "" {
		d.Owner = "Unassigned"
	}
	if d.ExpectedCloseDate == "" {
		d.ExpectedCloseDate = time.Now().AddDate(0, 0, 30).Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", d.ExpectedCloseDate); err != nil {
		return invalid("expectedCloseDate must be YYYY-MM-DD")
	}
	if d.ContactID == "" {
		return invalid("contactId is required")
	}
	return s.checkRef(q, "contactId", "contacts", d.ContactID)
}

func insertDeal(q querier, d model.Deal, createdAt string) error {
	_, err := q.Exec(`INSERT INTO deals (id, title, value, stage, contact_id, owner, expected_close_date, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		d.ID, d.Title, d.Value, d.Stage, d.ContactID, d.Owner, d.ExpectedCloseDate, createdAt, d.UpdatedAt)
	return err
}

func (s *Store) CreateDeal(d model.Deal) (model.Deal, error) {
	if err := s.validateDeal(s.db, &d); err != nil {
		return d, err
	}
	d.ID, d.UpdatedAt = newID(), now()
	if err := insertDeal(s.db, d, d.UpdatedAt); err != nil {
		return d, err
	}
	s.notifier.Notify("created", "deals", d.ID)
	return d, nil
}

func (s *Store) UpdateDeal(id string, d model.Deal) (model.Deal, error) {
	if _, err := s.GetDeal(id); err != nil {
		return d, err
	}
	if err := s.validateDeal(s.db, &d); err != nil {
		return d, err
	}
	d.ID, d.UpdatedAt = id, now()
	if _, err := s.db.Exec(`UPDATE deals SET title=?, value=?, stage=?, contact_id=?, owner=?, expected_close_date=?, updated_at=? WHERE id=?`,
		d.Title, d.Value, d.Stage, d.ContactID, d.Owner, d.ExpectedCloseDate, d.UpdatedAt, id); err != nil {
		return d, err
	}
	s.notifier.Notify("updated", "deals", id)
	return d, nil
}

func (s *Store) DeleteDeal(id string) error {
	err := s.inTx(func(tx *sql.Tx) error {
		if err := deleteRow(tx, "deals", id); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE activities SET deal_id = NULL WHERE deal_id = ?`, id); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE emails SET deal_id = NULL WHERE deal_id = ?`, id)
		return err
	})
	if err != nil {
		return err
	}
	s.notifier.Notify("deleted", "deals", id)
	return nil
}

// latestOpenDeal returns the id of the contact's most recently updated deal
// that isn't Won or Lost, or "" if none.
func latestOpenDeal(q querier, contactID string) string {
	var id string
	_ = q.QueryRow(`SELECT id FROM deals WHERE contact_id = ? AND stage NOT IN ('Won','Lost') ORDER BY updated_at DESC, id LIMIT 1`, contactID).Scan(&id)
	return id
}

// ---- activities ----

const activityCols = `id, type, subject, due_date, completed, contact_id, deal_id, updated_at`

func scanActivity(rs rowScanner) (a model.Activity, err error) {
	var contact, deal sql.NullString
	var done int
	if err = rs.Scan(&a.ID, &a.Type, &a.Subject, &a.DueDate, &done, &contact, &deal, &a.UpdatedAt); err != nil {
		return a, notFound(err)
	}
	a.Completed, a.ContactID, a.DealID = done != 0, contact.String, deal.String
	return a, nil
}

func (s *Store) ListActivities(since *time.Time, limit, offset int) ([]model.Activity, error) {
	return listRows(s.db, activityCols, "activities", "due_date", since, limit, offset, scanActivity)
}

func (s *Store) GetActivity(id string) (model.Activity, error) {
	return getRow(s.db, activityCols, "activities", id, scanActivity)
}

func (s *Store) validateActivity(q querier, a *model.Activity) error {
	a.Subject = strings.TrimSpace(a.Subject)
	if a.Subject == "" {
		return invalid("subject is required")
	}
	if a.Type == "" {
		a.Type = "Follow-up"
	}
	if !model.Valid(model.ActivityTypes, a.Type) {
		return invalid("type must be one of %v", model.ActivityTypes)
	}
	due, err := normalizeTime("dueDate", a.DueDate)
	if err != nil {
		return err
	}
	a.DueDate = due
	if err := s.checkRef(q, "contactId", "contacts", a.ContactID); err != nil {
		return err
	}
	return s.checkRef(q, "dealId", "deals", a.DealID)
}

func insertActivity(q querier, a model.Activity, createdAt string) error {
	done := 0
	if a.Completed {
		done = 1
	}
	_, err := q.Exec(`INSERT INTO activities (id, type, subject, due_date, completed, contact_id, deal_id, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		a.ID, a.Type, a.Subject, a.DueDate, done, nullable(a.ContactID), nullable(a.DealID), createdAt, a.UpdatedAt)
	return err
}

func (s *Store) CreateActivity(a model.Activity) (model.Activity, error) {
	if err := s.validateActivity(s.db, &a); err != nil {
		return a, err
	}
	a.ID, a.UpdatedAt = newID(), now()
	if err := insertActivity(s.db, a, a.UpdatedAt); err != nil {
		return a, err
	}
	s.notifier.Notify("created", "activities", a.ID)
	return a, nil
}

// UpdateActivity also stamps lastContactedAt on the linked contact when the
// activity flips to completed.
func (s *Store) UpdateActivity(id string, a model.Activity) (model.Activity, error) {
	cur, err := s.GetActivity(id)
	if err != nil {
		return a, err
	}
	if err := s.validateActivity(s.db, &a); err != nil {
		return a, err
	}
	a.ID, a.UpdatedAt = id, now()
	done := 0
	if a.Completed {
		done = 1
	}
	touched := ""
	err = s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE activities SET type=?, subject=?, due_date=?, completed=?, contact_id=?, deal_id=?, updated_at=? WHERE id=?`,
			a.Type, a.Subject, a.DueDate, done, nullable(a.ContactID), nullable(a.DealID), a.UpdatedAt, id); err != nil {
			return err
		}
		if a.Completed && !cur.Completed && a.ContactID != "" {
			touched = a.ContactID
			_, err := tx.Exec(`UPDATE contacts SET last_contacted_at=?, updated_at=? WHERE id=?`, a.UpdatedAt, a.UpdatedAt, a.ContactID)
			return err
		}
		return nil
	})
	if err != nil {
		return a, err
	}
	s.notifier.Notify("updated", "activities", id)
	if touched != "" {
		s.notifier.Notify("updated", "contacts", touched)
	}
	return a, nil
}

func (s *Store) DeleteActivity(id string) error {
	if err := deleteRow(s.db, "activities", id); err != nil {
		return err
	}
	s.notifier.Notify("deleted", "activities", id)
	return nil
}

// ---- emails ----

const emailCols = `id, from_addr, to_addr, subject, body, timestamp, direction, contact_id, deal_id, updated_at`

func scanEmail(rs rowScanner) (e model.EmailMessage, err error) {
	var contact, deal sql.NullString
	if err = rs.Scan(&e.ID, &e.From, &e.To, &e.Subject, &e.Body, &e.Timestamp, &e.Direction, &contact, &deal, &e.UpdatedAt); err != nil {
		return e, notFound(err)
	}
	e.ContactID, e.DealID = contact.String, deal.String
	return e, nil
}

func (s *Store) ListEmails(since *time.Time, limit, offset int) ([]model.EmailMessage, error) {
	return listRows(s.db, emailCols, "emails", "timestamp", since, limit, offset, scanEmail)
}

func (s *Store) GetEmail(id string) (model.EmailMessage, error) {
	return getRow(s.db, emailCols, "emails", id, scanEmail)
}

func insertEmail(q querier, e model.EmailMessage, createdAt string) error {
	_, err := q.Exec(`INSERT INTO emails (id, from_addr, to_addr, subject, body, timestamp, direction, contact_id, deal_id, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		e.ID, e.From, e.To, e.Subject, e.Body, e.Timestamp, e.Direction, nullable(e.ContactID), nullable(e.DealID), createdAt, e.UpdatedAt)
	return err
}

func (s *Store) validateEmail(e *model.EmailMessage) error {
	e.From, e.To = strings.TrimSpace(e.From), strings.TrimSpace(e.To)
	if e.From == "" || e.To == "" {
		return invalid("from and to are required")
	}
	if e.Direction == "" {
		e.Direction = "inbound"
		if strings.EqualFold(e.From, model.Me) {
			e.Direction = "outbound"
		}
	}
	if !model.Valid(model.EmailDirections, e.Direction) {
		return invalid("direction must be inbound or outbound")
	}
	if e.Timestamp == "" {
		e.Timestamp = now()
	} else {
		t, err := normalizeTime("timestamp", e.Timestamp)
		if err != nil {
			return err
		}
		e.Timestamp = t
	}
	if err := s.checkRef(s.db, "contactId", "contacts", e.ContactID); err != nil {
		return err
	}
	return s.checkRef(s.db, "dealId", "deals", e.DealID)
}

// CreateEmail applies the auto-association rule: unless a contactId is given,
// match from/to against Contact.email; link the contact's most recent open
// deal unless a dealId is given. Sending mail also stamps lastContactedAt.
func (s *Store) CreateEmail(e model.EmailMessage) (model.EmailMessage, error) {
	if err := s.validateEmail(&e); err != nil {
		return e, err
	}
	e.ID, e.UpdatedAt = newID(), now()
	var contactTouched bool
	err := s.inTx(func(tx *sql.Tx) error {
		if e.ContactID == "" {
			e.ContactID = matchContact(tx, e.From, e.To)
		}
		if e.ContactID != "" && e.DealID == "" {
			e.DealID = latestOpenDeal(tx, e.ContactID)
		}
		if err := insertEmail(tx, e, e.UpdatedAt); err != nil {
			return err
		}
		if e.Direction == "outbound" && e.ContactID != "" {
			contactTouched = true
			_, err := tx.Exec(`UPDATE contacts SET last_contacted_at=?, updated_at=? WHERE id=?`, e.Timestamp, e.UpdatedAt, e.ContactID)
			return err
		}
		return nil
	})
	if err != nil {
		return e, err
	}
	s.notifier.Notify("created", "emails", e.ID)
	if contactTouched {
		s.notifier.Notify("updated", "contacts", e.ContactID)
	}
	return e, nil
}

// UpdateEmail supports manual reassignment: changing contactId without
// touching dealId re-links the new contact's most recent open deal.
func (s *Store) UpdateEmail(id string, e model.EmailMessage) (model.EmailMessage, error) {
	cur, err := s.GetEmail(id)
	if err != nil {
		return e, err
	}
	if err := s.validateEmail(&e); err != nil {
		return e, err
	}
	if e.ContactID != cur.ContactID && e.DealID == cur.DealID {
		e.DealID = ""
		if e.ContactID != "" {
			e.DealID = latestOpenDeal(s.db, e.ContactID)
		}
	}
	e.ID, e.UpdatedAt = id, now()
	if _, err := s.db.Exec(`UPDATE emails SET from_addr=?, to_addr=?, subject=?, body=?, timestamp=?, direction=?, contact_id=?, deal_id=?, updated_at=? WHERE id=?`,
		e.From, e.To, e.Subject, e.Body, e.Timestamp, e.Direction, nullable(e.ContactID), nullable(e.DealID), e.UpdatedAt, id); err != nil {
		return e, err
	}
	s.notifier.Notify("updated", "emails", id)
	return e, nil
}

func (s *Store) DeleteEmail(id string) error {
	if err := deleteRow(s.db, "emails", id); err != nil {
		return err
	}
	s.notifier.Notify("deleted", "emails", id)
	return nil
}

func matchContact(q querier, addrs ...string) string {
	for _, a := range addrs {
		if strings.EqualFold(a, model.Me) {
			continue
		}
		var id string
		if q.QueryRow(`SELECT id FROM contacts WHERE email = ? COLLATE NOCASE`, a).Scan(&id) == nil {
			return id
		}
	}
	return ""
}

// relinkEmails attaches previously unmatched emails to a newly created or
// re-addressed contact (and its most recent open deal).
func relinkEmails(q querier, c model.Contact) error {
	deal := latestOpenDeal(q, c.ID)
	_, err := q.Exec(`UPDATE emails SET contact_id = ?, deal_id = ? WHERE contact_id IS NULL AND (from_addr = ? COLLATE NOCASE OR to_addr = ? COLLATE NOCASE)`,
		c.ID, nullable(deal), c.Email, c.Email)
	return err
}

var canned = [][2]string{
	{"Quick question on pricing", "Hi, could you share a breakdown of the pricing tiers? We are comparing options this week."},
	{"Re: Next steps", "Thanks for the call earlier. Please send over the follow-up materials when you get a chance."},
	{"Can we reschedule?", "Something came up on our side. Could we move our meeting to later this week?"},
	{"Contract feedback", "We reviewed the draft internally and have a few small edits. Sending them over shortly."},
}

// SimulateEmail receives a canned inbound email. It cycles through known
// contacts and then one unknown sender, so both association paths get demoed.
func (s *Store) SimulateEmail() (model.EmailMessage, error) {
	contacts, err := s.ListContacts(nil, 0, 0)
	if err != nil {
		return model.EmailMessage{}, err
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM emails`).Scan(&n); err != nil {
		return model.EmailMessage{}, err
	}
	from := "lead" + time.Now().Format("150405") + "@newprospect.dev"
	if i := n % (len(contacts) + 1); i < len(contacts) {
		from = contacts[i].Email
	}
	c := canned[n%len(canned)]
	return s.CreateEmail(model.EmailMessage{From: from, To: model.Me, Subject: c[0], Body: c[1], Direction: "inbound"})
}

// ---- whole-state helpers ----

func (s *Store) State() (model.State, error) {
	var st model.State
	var err error
	if st.Leads, err = s.ListLeads(nil, 0, 0); err != nil {
		return st, err
	}
	if st.Organisations, err = s.ListOrganisations(nil, 0, 0); err != nil {
		return st, err
	}
	if st.Contacts, err = s.ListContacts(nil, 0, 0); err != nil {
		return st, err
	}
	if st.Deals, err = s.ListDeals(nil, 0, 0); err != nil {
		return st, err
	}
	if st.Activities, err = s.ListActivities(nil, 0, 0); err != nil {
		return st, err
	}
	st.Emails, err = s.ListEmails(nil, 0, 0)
	return st, err
}

// ResetDemoData wipes the CRM tables and restores the seed data. Legacy
// tables from an upgraded database are left alone.
func (s *Store) ResetDemoData() error {
	err := s.inTx(func(tx *sql.Tx) error {
		for _, t := range domainTables {
			if _, err := tx.Exec(`DELETE FROM ` + t); err != nil {
				return err
			}
		}
		return seed(tx)
	})
	if err != nil {
		return err
	}
	s.notifier.Notify("reset", "all", "")
	return nil
}

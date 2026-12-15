package store

import (
	"time"

	"mockcrm/internal/model"
)

// seed inserts the deterministic demo dataset. Every date is a fixed offset
// from "now", so there are always overdue, today and upcoming activities.
func seed(q querier) error {
	at := func(days, hour int) string {
		d := time.Now().Local()
		d = time.Date(d.Year(), d.Month(), d.Day()+days, hour, 0, 0, 0, time.Local)
		return formatTime(d)
	}
	day := func(days int) string { return time.Now().AddDate(0, 0, days).Format("2006-01-02") }
	ts := now()

	leads := []model.Lead{
		{ID: "l1", Name: "Dana Whitfield", Company: "Northwind Labs", Email: "dana@northwindlabs.io", Source: "Web", Status: "New", CreatedAt: at(-1, 9)},
		{ID: "l2", Name: "Marcus Reyes", Company: "Brightpath Logistics", Email: "marcus@brightpath.co", Source: "Referral", Status: "Contacted", CreatedAt: at(-3, 9)},
		{ID: "l3", Name: "Sofia Lindqvist", Company: "Fjord Analytics", Email: "sofia@fjordanalytics.com", Source: "Cold Outreach", Status: "Qualified", CreatedAt: at(-5, 9)},
		{ID: "l4", Name: "Tom Okafor", Company: "Okafor & Sons", Email: "tom@okaforsons.com", Source: "Web", Status: "Disqualified", CreatedAt: at(-9, 9)},
		{ID: "l5", Name: "Hannah Park", Company: "Lumen Health", Email: "hannah@lumenhealth.org", Source: "Referral", Status: "New", CreatedAt: at(0, 8)},
		// Same email as an existing contact: converting reuses that contact.
		{ID: "l6", Name: "Priya Raman", Company: "Acme Corp", Email: "priya@acme.com", Source: "Web", Status: "Qualified", CreatedAt: at(-2, 9)},
	}
	for _, l := range leads {
		l.UpdatedAt = ts
		if err := insertLead(q, l); err != nil {
			return err
		}
	}

	contacts := []model.Contact{
		{ID: "c1", Name: "Priya Raman", Email: "priya@acme.com", Phone: "555-0101", Company: "Acme Corp", Notes: []string{at(-6, 10) + "|Prefers email over calls."}, LastContactedAt: at(-4, 9)},
		{ID: "c2", Name: "James Holloway", Email: "james@globex.com", Phone: "555-0102", Company: "Globex", Notes: []string{}, LastContactedAt: at(-10, 9)},
		{ID: "c3", Name: "Mei Tanaka", Email: "mei@initech.com", Phone: "555-0103", Company: "Initech", Notes: []string{at(-7, 14) + "|Budget approval due end of quarter."}, LastContactedAt: at(-2, 9)},
		{ID: "c4", Name: "Luca Bianchi", Email: "luca@umbrella.io", Company: "Umbrella Ltd", Notes: []string{}},
		{ID: "c5", Name: "Grace Adeyemi", Email: "grace@hooli.com", Phone: "555-0105", Company: "Hooli", Notes: []string{}, LastContactedAt: at(-20, 9)},
	}
	for _, c := range contacts {
		c.UpdatedAt = ts
		if err := insertContact(q, c, ts); err != nil {
			return err
		}
	}

	deals := []model.Deal{
		{ID: "d1", Title: "Acme annual license", Value: 48000, Stage: "Negotiation", ContactID: "c1", Owner: "Alice Chen", ExpectedCloseDate: day(10), UpdatedAt: at(-1, 9)},
		{ID: "d2", Title: "Globex onboarding package", Value: 12500, Stage: "Proposal Sent", ContactID: "c2", Owner: "Ben Ortiz", ExpectedCloseDate: day(21), UpdatedAt: at(-3, 9)},
		{ID: "d3", Title: "Initech pilot", Value: 8000, Stage: "Contact Made", ContactID: "c3", Owner: "Priya Nair", ExpectedCloseDate: day(35), UpdatedAt: at(-2, 9)},
		{ID: "d4", Title: "Umbrella platform rollout", Value: 90000, Stage: "Lead In", ContactID: "c4", Owner: "Alice Chen", ExpectedCloseDate: day(60), UpdatedAt: at(-6, 9)},
		{ID: "d5", Title: "Hooli support renewal", Value: 22000, Stage: "Won", ContactID: "c5", Owner: "Ben Ortiz", ExpectedCloseDate: day(-5), UpdatedAt: at(-5, 9)},
		{ID: "d6", Title: "Globex add-on seats", Value: 6000, Stage: "Won", ContactID: "c2", Owner: "Alice Chen", ExpectedCloseDate: day(-15), UpdatedAt: at(-15, 9)},
		{ID: "d7", Title: "Initech data migration", Value: 15000, Stage: "Lost", ContactID: "c3", Owner: "Priya Nair", ExpectedCloseDate: day(-8), UpdatedAt: at(-8, 9)},
		{ID: "d8", Title: "Acme training workshop", Value: 4500, Stage: "Won", ContactID: "c1", Owner: "Priya Nair", ExpectedCloseDate: day(-30), UpdatedAt: at(-30, 9)},
	}
	for _, d := range deals {
		if err := insertDeal(q, d, ts); err != nil {
			return err
		}
	}

	activities := []model.Activity{
		{ID: "a1", Type: "Call", Subject: "Chase contract redlines", DueDate: at(-2, 10), ContactID: "c1", DealID: "d1"},
		{ID: "a2", Type: "Meeting", Subject: "Proposal walkthrough", DueDate: at(0, 15), ContactID: "c2", DealID: "d2"},
		{ID: "a3", Type: "Follow-up", Subject: "Send pilot success criteria", DueDate: at(1, 11), ContactID: "c3", DealID: "d3"},
		{ID: "a4", Type: "Call", Subject: "Intro call with Luca", DueDate: at(3, 14), ContactID: "c4", DealID: "d4"},
		{ID: "a5", Type: "Meeting", Subject: "Quarterly business review", DueDate: at(6, 10), ContactID: "c5"},
		{ID: "a6", Type: "Follow-up", Subject: "Thank-you note after close", DueDate: at(-5, 9), Completed: true, ContactID: "c5", DealID: "d5"},
	}
	for _, a := range activities {
		a.UpdatedAt = ts
		if err := insertActivity(q, a, ts); err != nil {
			return err
		}
	}

	emails := []model.EmailMessage{
		{ID: "e1", From: "priya@acme.com", To: model.Me, Subject: "Re: Annual license terms", Body: "Thanks for the revised terms. Legal has two small comments on section 4; will send tomorrow.", Timestamp: at(-4, 16), Direction: "inbound", ContactID: "c1", DealID: "d1"},
		{ID: "e2", From: model.Me, To: "james@globex.com", Subject: "Onboarding proposal", Body: "Hi James, attached is the onboarding proposal we discussed. Happy to walk through it this week.", Timestamp: at(-3, 11), Direction: "outbound", ContactID: "c2", DealID: "d2"},
		{ID: "e3", From: "mei@initech.com", To: model.Me, Subject: "Pilot scope question", Body: "Could the pilot include the reporting module? Our finance team would love to see it.", Timestamp: at(-2, 9), Direction: "inbound", ContactID: "c3", DealID: "d3"},
		{ID: "e4", From: "stranger@unknown.dev", To: model.Me, Subject: "Partnership idea", Body: "Hello! We build integrations and would love to explore a partnership.", Timestamp: at(-1, 13), Direction: "inbound"},
	}
	for _, e := range emails {
		e.UpdatedAt = ts
		if err := insertEmail(q, e, ts); err != nil {
			return err
		}
	}
	return nil
}

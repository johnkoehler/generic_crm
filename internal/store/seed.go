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
		{ID: "l1", Name: "Neville Longbottom", Company: "Longbottom Greenhouses", Email: "neville@longbottomgreenhouses.com", Source: "Web", Status: "New", CreatedAt: at(-1, 9)},
		{ID: "l2", Name: "Fred Weasley", Company: "Weasleys' Wizard Wheezes", Email: "fred@wizardwheezes.com", Source: "Referral", Status: "Contacted", CreatedAt: at(-3, 9)},
		{ID: "l3", Name: "Rita Skeeter", Company: "Daily Prophet", Email: "rita@dailyprophet.com", Source: "Cold Outreach", Status: "Qualified", CreatedAt: at(-5, 9)},
		{ID: "l4", Name: "Peter Pettigrew", Company: "Knockturn Alley Traders", Email: "wormtail@knockturntraders.com", Source: "Web", Status: "Disqualified", CreatedAt: at(-9, 9)},
		{ID: "l5", Name: "Rubeus Hagrid", Company: "Hagrid's Magical Creatures", Email: "hagrid@magicalcreatures.org", Source: "Referral", Status: "New", CreatedAt: at(0, 8)},
		// Same email as an existing contact: converting reuses that contact.
		{ID: "l6", Name: "Hermione Granger", Company: "Ministry of Magic", Email: "hermione@ministryofmagic.org", Source: "Web", Status: "Qualified", CreatedAt: at(-2, 9)},
	}
	for _, l := range leads {
		l.UpdatedAt = ts
		if err := insertLead(q, l); err != nil {
			return err
		}
	}

	orgs := []model.Organisation{
		{ID: "o1", Name: "Ministry of Magic", Website: "https://ministryofmagic.org", Industry: "Government"},
		{ID: "o2", Name: "Hogwarts", Website: "https://hogwarts.edu", Industry: "Education"},
		{ID: "o3", Name: "The Quibbler", Website: "https://thequibbler.com", Industry: "Media"},
		{ID: "o4", Name: "Malfoy Manor", Industry: "Real Estate"},
		{ID: "o5", Name: "Ollivanders", Website: "https://ollivanders.com", Phone: "555-0150", Industry: "Retail"},
	}
	for _, o := range orgs {
		o.UpdatedAt = ts
		if err := insertOrganisation(q, o, ts); err != nil {
			return err
		}
	}

	contacts := []model.Contact{
		{ID: "c1", OrganisationID: "o1", Name: "Hermione Granger", Email: "hermione@ministryofmagic.org", Phone: "555-0101", Company: "Ministry of Magic", Notes: []string{at(-6, 10) + "|Prefers owl post over calls. Read the whole contract twice."}, LastContactedAt: at(-4, 9)},
		{ID: "c2", OrganisationID: "o2", Name: "Albus Dumbledore", Email: "albus@hogwarts.edu", Phone: "555-0102", Company: "Hogwarts", Notes: []string{}, LastContactedAt: at(-10, 9)},
		{ID: "c3", OrganisationID: "o3", Name: "Luna Lovegood", Email: "luna@thequibbler.com", Phone: "555-0103", Company: "The Quibbler", Notes: []string{at(-7, 14) + "|Budget approval due end of term."}, LastContactedAt: at(-2, 9)},
		{ID: "c4", OrganisationID: "o4", Name: "Lucius Malfoy", Email: "lucius@malfoymanor.com", Company: "Malfoy Manor", Notes: []string{}},
		{ID: "c5", OrganisationID: "o5", Name: "Garrick Ollivander", Email: "garrick@ollivanders.com", Phone: "555-0105", Company: "Ollivanders", Notes: []string{}, LastContactedAt: at(-20, 9)},
	}
	for _, c := range contacts {
		c.UpdatedAt = ts
		if err := insertContact(q, c, ts); err != nil {
			return err
		}
	}

	deals := []model.Deal{
		{ID: "d1", Title: "Ministry annual license", Value: 48000, Stage: "Negotiation", ContactID: "c1", Owner: "Harry Potter", ExpectedCloseDate: day(10), UpdatedAt: at(-1, 9)},
		{ID: "d2", Title: "Hogwarts onboarding package", Value: 12500, Stage: "Proposal Sent", ContactID: "c2", Owner: "Ron Weasley", ExpectedCloseDate: day(21), UpdatedAt: at(-3, 9)},
		{ID: "d3", Title: "Quibbler subscription pilot", Value: 8000, Stage: "Contact Made", ContactID: "c3", Owner: "Ginny Weasley", ExpectedCloseDate: day(35), UpdatedAt: at(-2, 9)},
		{ID: "d4", Title: "Malfoy Manor security rollout", Value: 90000, Stage: "Lead In", ContactID: "c4", Owner: "Harry Potter", ExpectedCloseDate: day(60), UpdatedAt: at(-6, 9)},
		{ID: "d5", Title: "Ollivanders wand supply renewal", Value: 22000, Stage: "Won", ContactID: "c5", Owner: "Ron Weasley", ExpectedCloseDate: day(-5), UpdatedAt: at(-5, 9)},
		{ID: "d6", Title: "Hogwarts add-on house seats", Value: 6000, Stage: "Won", ContactID: "c2", Owner: "Harry Potter", ExpectedCloseDate: day(-15), UpdatedAt: at(-15, 9)},
		{ID: "d7", Title: "Quibbler data migration", Value: 15000, Stage: "Lost", ContactID: "c3", Owner: "Ginny Weasley", ExpectedCloseDate: day(-8), UpdatedAt: at(-8, 9)},
		{ID: "d8", Title: "Ministry training workshop", Value: 4500, Stage: "Won", ContactID: "c1", Owner: "Ginny Weasley", ExpectedCloseDate: day(-30), UpdatedAt: at(-30, 9)},
	}
	for _, d := range deals {
		if err := insertDeal(q, d, ts); err != nil {
			return err
		}
	}

	activities := []model.Activity{
		{ID: "a1", Type: "Call", Subject: "Chase contract redlines", DueDate: at(-2, 10), ContactID: "c1", DealID: "d1"},
		{ID: "a2", Type: "Meeting", Subject: "Proposal walkthrough", DueDate: at(0, 15), ContactID: "c2", DealID: "d2"},
		{ID: "a3", Type: "Follow-up", Subject: "Send pilot success criteria to Luna", DueDate: at(1, 11), ContactID: "c3", DealID: "d3"},
		{ID: "a4", Type: "Call", Subject: "Intro call with Lucius", DueDate: at(3, 14), ContactID: "c4", DealID: "d4"},
		{ID: "a5", Type: "Meeting", Subject: "Quarterly wand review", DueDate: at(6, 10), ContactID: "c5"},
		{ID: "a6", Type: "Follow-up", Subject: "Thank-you owl after close", DueDate: at(-5, 9), Completed: true, ContactID: "c5", DealID: "d5"},
	}
	for _, a := range activities {
		a.UpdatedAt = ts
		if err := insertActivity(q, a, ts); err != nil {
			return err
		}
	}

	emails := []model.EmailMessage{
		{ID: "e1", From: "hermione@ministryofmagic.org", To: model.Me, Subject: "Re: Annual license terms", Body: "Thanks for the revised terms. Magical Law Enforcement has two small comments on section 4; will send tomorrow.", Timestamp: at(-4, 16), Direction: "inbound", ContactID: "c1", DealID: "d1"},
		{ID: "e2", From: model.Me, To: "albus@hogwarts.edu", Subject: "Onboarding proposal", Body: "Hi Albus, attached is the onboarding proposal we discussed. Happy to walk through it this week.", Timestamp: at(-3, 11), Direction: "outbound", ContactID: "c2", DealID: "d2"},
		{ID: "e3", From: "luna@thequibbler.com", To: model.Me, Subject: "Pilot scope question", Body: "Could the pilot include the reporting module? Our editors would love to see it.", Timestamp: at(-2, 9), Direction: "inbound", ContactID: "c3", DealID: "d3"},
		{ID: "e4", From: "gilderoy@lockhartenterprises.com", To: model.Me, Subject: "Partnership idea", Body: "Hello! We write bestselling memoirs and would love to explore a partnership.", Timestamp: at(-1, 13), Direction: "inbound"},
	}
	for _, e := range emails {
		e.UpdatedAt = ts
		if err := insertEmail(q, e, ts); err != nil {
			return err
		}
	}
	return nil
}

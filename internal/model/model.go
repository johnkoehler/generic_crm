// Package model defines the record shapes stored by the mock CRM. JSON field
// names match the TypeScript types in agents.md exactly (camelCase), and all
// timestamps are fixed-width UTC strings so they sort lexically.
package model

type Lead struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Company   string `json:"company"`
	Email     string `json:"email"`
	Source    string `json:"source"`
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// Organisation is a company contacts can belong to. A contact's `company`
// string always mirrors its organisation's name when organisationId is set.
type Organisation struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Website   string `json:"website,omitempty"`
	Phone     string `json:"phone,omitempty"`
	Industry  string `json:"industry,omitempty"`
	UpdatedAt string `json:"updatedAt"`
}

type Contact struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Email           string   `json:"email"`
	Phone           string   `json:"phone,omitempty"`
	Company         string   `json:"company"`
	OrganisationID  string   `json:"organisationId,omitempty"`
	Notes           []string `json:"notes"` // "<RFC3339 timestamp>|<text>"
	LastContactedAt string   `json:"lastContactedAt,omitempty"`
	UpdatedAt       string   `json:"updatedAt"`
}

type Deal struct {
	ID                string  `json:"id"`
	Title             string  `json:"title"`
	Value             float64 `json:"value"`
	Stage             string  `json:"stage"`
	ContactID         string  `json:"contactId"`
	Owner             string  `json:"owner"`
	ExpectedCloseDate string  `json:"expectedCloseDate"` // YYYY-MM-DD
	UpdatedAt         string  `json:"updatedAt"`
}

type Activity struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Subject   string `json:"subject"`
	DueDate   string `json:"dueDate"`
	Completed bool   `json:"completed"`
	ContactID string `json:"contactId,omitempty"`
	DealID    string `json:"dealId,omitempty"`
	UpdatedAt string `json:"updatedAt"`
}

type EmailMessage struct {
	ID        string `json:"id"`
	From      string `json:"from"`
	To        string `json:"to"`
	Subject   string `json:"subject"`
	Body      string `json:"body"`
	Timestamp string `json:"timestamp"`
	Direction string `json:"direction"`
	ContactID string `json:"contactId,omitempty"` // auto-matched via email address
	DealID    string `json:"dealId,omitempty"`    // contact's most recent open deal
	UpdatedAt string `json:"updatedAt"`
}

// State is the whole dataset, returned by GET /api/state for the UI.
type State struct {
	Leads         []Lead         `json:"leads"`
	Organisations []Organisation `json:"organisations"`
	Contacts      []Contact      `json:"contacts"`
	Deals         []Deal         `json:"deals"`
	Activities    []Activity     `json:"activities"`
	Emails        []EmailMessage `json:"emails"`
}

var (
	LeadSources     = []string{"Web", "Referral", "Cold Outreach"}
	LeadStatuses    = []string{"New", "Contacted", "Qualified", "Disqualified"}
	DealStages      = []string{"Lead In", "Contact Made", "Proposal Sent", "Negotiation", "Won", "Lost"}
	ActivityTypes   = []string{"Call", "Meeting", "Follow-up"}
	EmailDirections = []string{"inbound", "outbound"}
)

const (
	StageLeadIn = "Lead In"
	StageWon    = "Won"
	StageLost   = "Lost"

	// Me is the mailbox owner; mail from/to this address is the CRM user's.
	Me = "me@crm.local"
)

func Valid(set []string, v string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}

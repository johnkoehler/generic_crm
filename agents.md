# AGENTS.md

## Project Overview

A super lightweight, minimal mock CRM built for fast prototyping, local/demo workflows, and as an external test system for an iPaaS integration layer. It is a single Go binary: a REST API over SQLite plus an embedded React UI. Prioritize simplicity, zero-bloat architecture, clean state management, and fast UI feedback over enterprise complexity.

## Core Design Principles

- **Minimalism First:** Avoid heavy abstractions, complex RBAC, multi-tenant logic, or bloated third-party libraries. Keep dependencies lean.
- **Mock-Friendly Data:** Persist in a local SQLite file (`mockcrm.db`) with realistic, deterministic seed data so the app works immediately out of the box without external API keys. Data survives restarts.
- **Relational Clarity:** All entities (`Lead`, `Contact`, `Deal`, `Activity`, `EmailMessage`) must stay cleanly linked via simple string IDs so updates propagate seamlessly across views.

---

## Domain Model & Core Entities

Keep schemas flat and minimal:

```ts
type Lead = {
  id: string;
  name: string;
  company: string;
  email: string;
  source: 'Web' | 'Referral' | 'Cold Outreach';
  status: 'New' | 'Contacted' | 'Qualified' | 'Disqualified';
  createdAt: string;
};

type Contact = {
  id: string;
  name: string;
  email: string;
  phone?: string;
  company: string;
  notes: string[];
  lastContactedAt?: string;
};

type DealStage =
  | 'Lead In'
  | 'Contact Made'
  | 'Proposal Sent'
  | 'Negotiation'
  | 'Won'
  | 'Lost';

type Deal = {
  id: string;
  title: string;
  value: number;
  stage: DealStage;
  contactId: string;
  owner: string;
  expectedCloseDate: string;
  updatedAt: string;
};

type Activity = {
  id: string;
  type: 'Call' | 'Meeting' | 'Follow-up';
  subject: string;
  dueDate: string; // ISO string
  completed: boolean;
  contactId?: string;
  dealId?: string;
};

type EmailMessage = {
  id: string;
  from: string;
  to: string;
  subject: string;
  body: string;
  timestamp: string;
  direction: 'inbound' | 'outbound';
  contactId?: string; // Auto-matched via email address
  dealId?: string;    // Auto-linked to active deal for that contact
};
```

---

## Feature Specifications (Keep Minimal)

### 1. Deals & Pipelines (`/deals`)

**UI:** Horizontal Kanban board with one column per `DealStage` (Lead In → Won / Lost).

**Behavior:**
- Drag-and-drop or quick-select stage dropdown on cards to move deals between stages.
- Display total column value at the top of each stage.
- Clicking a deal opens a lightweight slide-over drawer showing the linked Contact, Activities, and Emails.
- Include a "+ New Deal" modal or inline form.

### 2. Leads Inbox (`/leads`)

**UI:** Clean filterable table/list acting as a pre-pipeline holding area.

**Behavior:**
- Filter by status (New, Contacted, Qualified, Disqualified).
- **Core action — "Convert to Deal":** clicking convert on a lead:
  1. Creates a Contact (if the email doesn't already exist).
  2. Creates a Deal in the `Lead In` stage linked to that contact.
  3. Removes or archives the lead from the active Leads Inbox.

### 3. Contacts (`/contacts`)

**UI:** Searchable single-pane address book table + detail view/drawer.

**Behavior:**
- Search by name, email, or company.
- Detail view displays contact info, quick-add timestamped notes, linked deals, scheduled activities, and past email interactions in a unified chronological feed.

### 4. Activities & Calendar (`/activities`)

**UI:** Split or toggled view: To-Do List (Overdue, Today, Upcoming) + Simple Calendar (Week/Month grid).

**Behavior:**
- One-click checkbox to mark activities complete (updates `lastContactedAt` on the linked contact).
- Creating or editing an activity updates both the list and calendar views immediately.

### 5. Sales Inbox (`/inbox`)

**UI:** Two-column email client (thread list on left, message reader + quick reply on right) with a "Simulate Incoming Email" button for demoing sync.

**Behavior:**
- **Auto-association rule:** when an email arrives or is sent, match `from`/`to` against `Contact.email`. Automatically attach `contactId` and the contact's most recent open `dealId`.
- Display a subtle badge showing the linked Contact/Deal and allow manual reassignment if unmatched.

### 6. Insights & Reporting (`/insights`)

**UI:** Single-page dashboard with 3–4 clean metric cards and simple charts. Avoid heavy charting libraries; use lightweight SVG/CSS bars or a minimal chart wrapper.

**Metrics (computed dynamically from the store):**
- **Pipeline Value & Weighted Forecast:** sum of open deals, weighted by stage probability (see table below).
- **Win Rate:** `Won / (Won + Lost)`.
- **Deals by Stage:** simple horizontal bar breakdown.
- **Team Performance:** leaderboard table showing deals won and total revenue per owner.

**Stage probabilities:**

| Stage         | Probability |
| ------------- | ----------- |
| Lead In       | 10%         |
| Contact Made  | 25%         |
| Proposal Sent | 50%         |
| Negotiation   | 80%         |
| Won           | 100%        |
| Lost          | 0%          |

---

## Architecture & Conventions

### Stack & layout

- **Backend:** Go, `net/http` (no framework), SQLite via pure-Go `modernc.org/sqlite` (no cgo). One DB connection (`SetMaxOpenConns(1)`) so every query is serialized; inside a `*sql.Tx` use only the tx.
- **Frontend:** React + TypeScript + Tailwind via Vite in `app/`. `npm run build` writes into `internal/httpapi/web/`, which the server embeds (`go:embed`) and serves at `/` with SPA fallback. The built output is committed so `go run ./cmd/server` needs no Node.
- **Layout:** `cmd/server` (main), `internal/model` (types), `internal/store` (SQLite, migration, seed, business rules), `internal/httpapi` (routes, auth), `internal/webhook`, `app/` (UI source).

### State & persistence

- The server owns all data. The UI loads `GET /api/state` and re-fetches after each action, so business rules live only in `internal/store` (lead conversion, email auto-association, `lastContactedAt`). Stage moves and checkbox toggles are applied optimistically.
- `resetDemoData()` is `POST /api/admin/reset` (sidebar button): wipes the CRM tables and re-seeds. A fresh DB is seeded automatically; later runs keep your data.
- Schema versioning uses `PRAGMA user_version`. A DB from the original accounts/contacts/deals version is upgraded in place: old tables are kept as `legacy_*`, contacts and deals are imported (deals whose account has no contact stay only in `legacy_deals`), and demo data is added alongside.
- Timestamps are fixed-width UTC strings (`2006-01-02T15:04:05.000Z`) so they sort lexically in SQL and JS. Contact notes are stored as `"<timestamp>|<text>"` strings.

### UI & styling

Use clean utility classes, consistent spacing, and subtle borders. Navigation is a persistent left sidebar with the 6 core routes (Deals, Leads, Contacts, Activities, Inbox, Insights). Below them sit utilities only: **DB browser** (`/admin`, a read-only, schema-agnostic view of every SQLite table), **Reset demo data**, **Quit server**.

## API

JSON in/out under `/api`; JSON field names match the TypeScript types above (camelCase). Every endpoint except `GET /health` and the static UI requires `Authorization: Bearer <API_TOKEN>`.

- **Entities:** `leads`, `contacts`, `deals`, `activities`, `emails`, each with:
  - `GET /api/{resource}?updated_since=<RFC3339>&limit=&offset=` (default limit 100, max 500)
  - `GET /api/{resource}/{id}`, `POST /api/{resource}`
  - `PATCH` or `PUT /api/{resource}/{id}`: partial update; omitted fields keep their value
  - `DELETE /api/{resource}/{id}`: hard delete. Deleting a contact that still has deals returns 409; its activities and emails are kept but unlinked.
- **Actions:**
  - `GET /api/state`: all entities (used by the UI).
  - `POST /api/leads/{id}/convert`: the "Convert to Deal" transaction; returns `{contact, deal}`.
  - `POST /api/contacts/{id}/notes` `{text}`: appends a server-timestamped note.
  - `POST /api/emails/simulate`: receives a canned inbound email.
- **Email rules (server-side):** `POST /api/emails` without `contactId` matches `from`/`to` against `Contact.email` (case-insensitive) and links that contact's most recent open deal. Creating or re-addressing a contact adopts earlier unmatched emails from its address. `PATCH` with a new `contactId` re-links the deal. Sending an email or completing an activity sets the contact's `lastContactedAt`.
- **Admin:** `POST /api/admin/reset`, `GET /api/admin/tables`, `GET /api/admin/tables/{name}`, `POST /api/admin/shutdown`.
- **Errors:** consistent `{"error": {"code": "...", "message": "..."}}` with `400/401/404/409`.

### Auth

A single static bearer token, no OAuth, accounts, or roles. `API_TOKEN` sets it; if unset a random one is generated and printed at startup together with a ready-to-open URL (`http://localhost:8080/#token=...`) that the UI stores in `localStorage`. Without a stored token the UI asks for one.

### Change tracking & webhooks

- Every row has `updated_at`; `updated_since` on list endpoints is the primary sync mechanism an iPaaS layer polls.
- If `WEBHOOK_URL` is set, each mutation fires an async `POST` of `{"event": "created"|"updated"|"deleted"|"reset", "resource": "leads"|"contacts"|"deals"|"activities"|"emails"|"all", "id": "..."}`. Fire-and-forget with a 5s timeout; failures are logged, never surfaced to the caller. Derived changes notify too (e.g. converting a lead emits `deleted` leads, `created` deals, and `created` contacts when one was made).

### Configuration

`PORT` (8080), `API_TOKEN`, `DB_PATH` (`mockcrm.db`), `WEBHOOK_URL`.

### Testing

`go test ./...`: health and auth, SPA serving, seed data, CRUD with `updated_since`, validation, lead conversion, email auto-association, activity completion, reset, admin browser, and legacy-database migration. This is a test double, not a production system: no load testing or exhaustive edge cases.

## Scope Guardrails

- Do **NOT** build real OAuth/IMAP email servers, real calendar webhooks, authentication flows, or complex permission systems unless explicitly requested.
- Do **NOT** add UI pagination, complex query builders, or heavy form libraries when native inputs and client-side filtering work instantaneously. (API list pagination exists only for integration clients.)

## Verification Checklist

Before finishing any feature change, ensure:

- [ ] `go test ./...` and `cd app && npm run build` pass (rebuild so the embedded UI is current).
- [ ] Seed data renders cleanly with zero console errors.
- [ ] Data persists across a server restart.
- [ ] Cross-entity links work:
  - Converting a lead appears in Deals & Contacts.
  - Simulating an email attaches to the right Contact & Deal.
  - Winning a deal updates Insights.

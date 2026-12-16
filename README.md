# Mock CRM

A minimal, self-contained CRM: a Go REST API over SQLite plus an embedded
React UI. Use it as a demo CRM, or as an external target/source system for
testing an iPaaS integration layer alongside a Salesforce sandbox. See
`agents.md` for the full spec.

Entities: **Leads, Contacts, Deals, Activities, Emails**, all linked by string
ids. UI routes: Deals (kanban), Leads (convert to deal), Contacts, Activities
(to-do + calendar), Inbox (auto-linking email), Insights, plus a raw DB browser.

## Running

```bash
go run ./cmd/server
```

The server prints a link like `http://localhost:8080/#token=...`; open it.
Data lives in `mockcrm.db` and persists across restarts. Use **Reset demo
data** in the sidebar to restore the seed.

- `PORT` — defaults to `8080`.
- `API_TOKEN` — bearer token for every `/api` endpoint. If unset, a random one
  is generated and printed at startup.
- `DB_PATH` — SQLite file, default `mockcrm.db`.
- `WEBHOOK_URL` — optional; each create/update/delete is `POST`ed as
  `{"event": "created"|"updated"|"deleted"|"reset", "resource": "...", "id": "..."}`
  (fire-and-forget, failures are logged).

### Upgrading an older database

A `mockcrm.db` from the previous accounts/contacts/deals version is upgraded
automatically on first start: the old tables are kept as `legacy_*`, contacts
and deals are imported into the new model, and demo data is added next to
them. Back the file up first if you want a way back.

## Frontend development

The built UI is committed under `internal/httpapi/web/` and embedded in the
binary, so Node is only needed to change the UI:

```bash
go run ./cmd/server            # API on :8080
cd app && npm install && npm run dev   # UI on :5173, proxies /api to :8080
cd app && npm run build        # rebuild the embedded UI
```

## API

See the API section of `agents.md`. In short: `/api/{leads,contacts,deals,activities,emails}`
with `GET ?updated_since=&limit=&offset=`, `GET/PATCH/PUT/DELETE /{id}`, `POST`;
plus `GET /api/state`, `POST /api/leads/{id}/convert`,
`POST /api/contacts/{id}/notes`, `POST /api/emails/simulate`, and admin
endpoints. All except `GET /health` need `Authorization: Bearer <API_TOKEN>`.

> **Breaking change for integrations:** the API moved under `/api`, and the
> The old `accounts` resource is gone. `organisations` replaces it: a contact may have an optional `organisationId`, and when set its `company` string mirrors the organisation's name (renaming the organisation renames its members' company). An organisation with contacts can't be deleted (409). A pre-organisations database is upgraded in place (no reseed); use "Reset demo data" to get the seeded organisations.

## Tests

```bash
go test ./...
```

// Package httpapi wires the mock CRM's REST endpoints (under /api): auth,
// routing, request/response JSON handling, and translating store errors into
// the API's error envelope. It also serves the embedded web UI at /.
package httpapi

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"mockcrm/internal/store"
)

// web holds the built UI (vite build -> internal/httpapi/web).
//
//go:embed web
var webFS embed.FS

const (
	defaultLimit = 100
	maxLimit     = 500
)

type Server struct {
	store           *store.Store
	token           string
	mux             *http.ServeMux
	requestShutdown func()
}

// New wires up the server's routes. requestShutdown is invoked when a client
// hits POST /api/admin/shutdown with a valid token; the caller (main) is
// responsible for actually stopping the HTTP server once notified.
func New(s *store.Store, token string, requestShutdown func()) *Server {
	srv := &Server{store: s, token: token, mux: http.NewServeMux(), requestShutdown: requestShutdown}
	srv.routes()
	return srv
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	logRequest(s.mux).ServeHTTP(w, r)
}

func logRequest(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		h.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.handleHealth)

	// Entities: GET list (?updated_since=&limit=&offset=), GET/PATCH/PUT/DELETE by id, POST.
	register(s, "leads", s.store.ListLeads, s.store.GetLead, s.store.CreateLead, s.store.UpdateLead, s.store.DeleteLead)
	register(s, "organisations", s.store.ListOrganisations, s.store.GetOrganisation, s.store.CreateOrganisation, s.store.UpdateOrganisation, s.store.DeleteOrganisation)
	register(s, "contacts", s.store.ListContacts, s.store.GetContact, s.store.CreateContact, s.store.UpdateContact, s.store.DeleteContact)
	register(s, "deals", s.store.ListDeals, s.store.GetDeal, s.store.CreateDeal, s.store.UpdateDeal, s.store.DeleteDeal)
	register(s, "activities", s.store.ListActivities, s.store.GetActivity, s.store.CreateActivity, s.store.UpdateActivity, s.store.DeleteActivity)
	register(s, "emails", s.store.ListEmails, s.store.GetEmail, s.store.CreateEmail, s.store.UpdateEmail, s.store.DeleteEmail)

	// Domain actions.
	s.mux.HandleFunc("GET /api/state", s.auth(s.handleState))
	s.mux.HandleFunc("POST /api/leads/{id}/convert", s.auth(s.handleConvertLead))
	s.mux.HandleFunc("POST /api/contacts/{id}/notes", s.auth(s.handleAddNote))
	s.mux.HandleFunc("POST /api/emails/simulate", s.auth(s.handleSimulateEmail))

	// Admin.
	s.mux.HandleFunc("POST /api/admin/reset", s.auth(s.handleReset))
	s.mux.HandleFunc("GET /api/admin/tables", s.auth(s.listTables))
	s.mux.HandleFunc("GET /api/admin/tables/{name}", s.auth(s.tableRows))
	s.mux.HandleFunc("POST /api/admin/shutdown", s.auth(s.handleShutdown))

	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "no such endpoint")
	})
	s.mux.HandleFunc("/", s.serveUI)
}

// serveUI serves the embedded SPA, falling back to index.html so client-side
// routes like /contacts survive a page reload.
func (s *Server) serveUI(w http.ResponseWriter, r *http.Request) {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if info, err := fs.Stat(sub, name); name == "" || err != nil || info.IsDir() {
		name = "index.html"
	}
	http.ServeFileFS(w, r, sub, name)
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if got == "" || got != s.token {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid bearer token")
			return
		}
		next(w, r)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleShutdown lets the UI's "Quit Server" button trigger a graceful
// shutdown. The response is written before the shutdown is requested.
func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "shutting_down"})
	if s.requestShutdown != nil {
		go s.requestShutdown()
	}
}

// ---- shared helpers ----

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, store.ErrValidation):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, store.ErrDuplicate):
		writeError(w, http.StatusConflict, "duplicate_email", err.Error())
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "record is still referenced by other records")
	default:
		log.Printf("internal error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
	}
}

// listParams parses the shared ?updated_since=&limit=&offset= query params.
func listParams(r *http.Request) (updatedSince *time.Time, limit, offset int, err error) {
	q := r.URL.Query()
	limit = defaultLimit

	if v := q.Get("updated_since"); v != "" {
		t, perr := time.Parse(time.RFC3339Nano, v)
		if perr != nil {
			return nil, 0, 0, errors.New("updated_since must be an RFC3339 timestamp")
		}
		updatedSince = &t
	}
	if v := q.Get("limit"); v != "" {
		n, perr := strconv.Atoi(v)
		if perr != nil || n < 0 {
			return nil, 0, 0, errors.New("limit must be a non-negative integer")
		}
		if n > 0 {
			limit = min(n, maxLimit)
		}
	}
	if v := q.Get("offset"); v != "" {
		n, perr := strconv.Atoi(v)
		if perr != nil || n < 0 {
			return nil, 0, 0, errors.New("offset must be a non-negative integer")
		}
		offset = n
	}
	return updatedSince, limit, offset, nil
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

// register mounts the five standard CRUD routes for one entity. PATCH/PUT
// both mean "partial update": the body is decoded over the current record,
// so omitted fields keep their value.
func register[T any](
	s *Server, name string,
	list func(*time.Time, int, int) ([]T, error),
	get func(string) (T, error),
	create func(T) (T, error),
	update func(string, T) (T, error),
	del func(string) error,
) {
	base := "/api/" + name

	s.mux.HandleFunc("GET "+base, s.auth(func(w http.ResponseWriter, r *http.Request) {
		since, limit, offset, err := listParams(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		out, err := list(since, limit, offset)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	}))

	s.mux.HandleFunc("GET "+base+"/{id}", s.auth(func(w http.ResponseWriter, r *http.Request) {
		v, err := get(r.PathValue("id"))
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, v)
	}))

	s.mux.HandleFunc("POST "+base, s.auth(func(w http.ResponseWriter, r *http.Request) {
		var in T
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		v, err := create(in)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, v)
	}))

	patch := s.auth(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		cur, err := get(id)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		if err := decodeJSON(r, &cur); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		v, err := update(id, cur)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, v)
	})
	s.mux.HandleFunc("PATCH "+base+"/{id}", patch)
	s.mux.HandleFunc("PUT "+base+"/{id}", patch)

	s.mux.HandleFunc("DELETE "+base+"/{id}", s.auth(func(w http.ResponseWriter, r *http.Request) {
		if err := del(r.PathValue("id")); err != nil {
			writeStoreError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}

// ---- domain actions ----

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.State()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleConvertLead(w http.ResponseWriter, r *http.Request) {
	c, d, err := s.store.ConvertLead(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"contact": c, "deal": d})
}

func (s *Server) handleAddNote(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := s.store.AddNote(r.PathValue("id"), in.Text)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleSimulateEmail(w http.ResponseWriter, r *http.Request) {
	e, err := s.store.SimulateEmail()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ResetDemoData(); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset"})
}

// ---- admin (generic DB browser) ----

func (s *Server) listTables(w http.ResponseWriter, r *http.Request) {
	tables, err := s.store.ListTables()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tables)
}

func (s *Server) tableRows(w http.ResponseWriter, r *http.Request) {
	data, err := s.store.TableRows(r.PathValue("name"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

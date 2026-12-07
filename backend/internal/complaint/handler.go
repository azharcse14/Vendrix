package complaint

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"vendrix/backend/internal/auth"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/phone"
)

type Handlers struct {
	db        *sql.DB
	log       *slog.Logger
	turnstile auth.Turnstile
	IPLimit   *httpx.Limit // public form: client IP te ghontay 5 (7.8); test e ghori
}

func NewHandlers(d *sql.DB, log *slog.Logger, ts auth.Turnstile) *Handlers {
	return &Handlers{db: d, log: log, turnstile: ts, IPLimit: httpx.NewLimit(5, time.Hour)}
}

// Routes: public form; session nai.
func (h *Handlers) Routes(mux *http.ServeMux, public httpx.Middleware) {
	mux.Handle("POST /api/complaints", public(h.IPLimit.Middleware(http.HandlerFunc(h.create))))
}

// AdminRoutes: complaint e customer er PII, tai shudhu owner/admin (11.10 item 2).
func (h *Handlers) AdminRoutes(mux *http.ServeMux, staff httpx.Middleware) {
	admin := func(f http.HandlerFunc) http.Handler { return staff(httpx.RequireRole("owner", "admin")(f)) }
	mux.Handle("GET /api/admin/complaints", admin(h.list))
	mux.Handle("PATCH /api/admin/complaints/{id}", admin(h.update))
}

// text: trim kora lekha min–max rune. NUL Postgres TEXT e 500 dey, tai age atkano.
func text(s string, min, max int) (string, bool) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	return s, n >= min && n <= max && !strings.ContainsRune(s, 0)
}

// create: POST /api/complaints (7.2) → 201 {received: true}. Format age, Turnstile pore (bhul form e token
// khoroch na).
func (h *Handlers) create(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct {
		Name           string `json:"name"`
		Phone          string `json:"phone"`
		Message        string `json:"message"`
		OrderNumber    string `json:"order_number"`
		TurnstileToken string `json:"turnstile_token"`
		Website        string `json:"website"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		invalid(w, r, map[string]string{"body": "invalid"})
		return
	}
	bad := map[string]string{}
	check := func(field string, p *string, min, max int) {
		var ok bool
		if *p, ok = text(*p, min, max); !ok {
			bad[field] = "invalid"
		}
	}
	check("name", &in.Name, 1, 100)
	check("message", &in.Message, 1, 2000)
	check("order_number", &in.OrderNumber, 0, 20)
	ph, err := phone.Normalize(in.Phone)
	if err != nil {
		bad["phone"] = "invalid_phone"
	}
	if in.Website != "" { // honeypot
		bad["website"] = "invalid"
	}
	if len(bad) > 0 {
		invalid(w, r, bad)
		return
	}
	s, _ := httpx.ShopFrom(r.Context())
	ok, err := h.turnstile.Verify(r.Context(), in.TurnstileToken, httpx.IP(r.Context()), s.Domain)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !ok {
		httpx.WriteError(w, r, http.StatusBadRequest, httpx.ErrorBody{Code: "turnstile_failed"})
		return
	}
	// order number er prefix boro hater (order.Track er moto)
	if err := insert(r.Context(), h.db, s.ID, in.Name, ph, in.Message, strings.ToUpper(in.OrderNumber)); err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]bool{"received": true})
}

func validStatus(s string) bool { return s == "open" || s == "in_progress" || s == "resolved" }

// list: GET /api/admin/complaints?status=&page= (7.7).
func (h *Handlers) list(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	page, limit, ok := httpx.Page(w, r)
	if !ok {
		return
	}
	status := r.URL.Query().Get("status")
	if status != "" && !validStatus(status) {
		invalid(w, r, map[string]string{"status": "invalid"})
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	items, total, err := rows(r.Context(), h.db, st.ShopID, 0, status, limit, (page-1)*limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.NewPaged(items, page, limit, total))
}

// update: PATCH /api/admin/complaints/{id} {status, resolution?} → row.
func (h *Handlers) update(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		h.fail(w, r, sql.ErrNoRows)
		return
	}
	var in struct {
		Status     string  `json:"status"`
		Resolution *string `json:"resolution"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		invalid(w, r, map[string]string{"body": "invalid"})
		return
	}
	if !validStatus(in.Status) {
		invalid(w, r, map[string]string{"status": "invalid"})
		return
	}
	// resolution shudhu ar obosshoi resolved e
	var resolution any
	ok := in.Resolution == nil
	if in.Status == "resolved" {
		ok = false
		if in.Resolution != nil {
			resolution, ok = text(*in.Resolution, 1, 2000)
		}
	}
	if !ok {
		invalid(w, r, map[string]string{"resolution": "invalid"})
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	row, err := setStatus(r.Context(), h.db, st, id, in.Status, resolution)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, row)
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		httpx.WriteError(w, r, http.StatusNotFound, httpx.ErrorBody{Code: "not_found"})
	case errors.Is(err, errTransition):
		httpx.WriteError(w, r, http.StatusConflict, httpx.ErrorBody{Code: "invalid_transition"})
	default:
		h.log.ErrorContext(r.Context(), "complaint", "request_id", httpx.RequestIDFrom(r.Context()), "err", err)
		httpx.WriteError(w, r, http.StatusInternalServerError, httpx.ErrorBody{Code: "internal"})
	}
}

func invalid(w http.ResponseWriter, r *http.Request, fields map[string]string) {
	httpx.WriteError(w, r, http.StatusBadRequest, httpx.ErrorBody{Code: "validation_failed", Fields: fields})
}

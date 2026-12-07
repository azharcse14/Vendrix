package privacy

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"vendrix/backend/internal/httpx"
)

type Handlers struct {
	db  *sql.DB
	log *slog.Logger
}

func NewHandlers(d *sql.DB, log *slog.Logger) *Handlers { return &Handlers{db: d, log: log} }

// Routes (7.3): wrap = public + RequireCustomer (Rule 16). user_id shudhu session theke.
func (h *Handlers) Routes(mux *http.ServeMux, wrap func(http.Handler) http.Handler) {
	mux.Handle("GET /api/me/privacy-requests", wrap(http.HandlerFunc(h.mine)))
	mux.Handle("POST /api/me/privacy-requests", wrap(http.HandlerFunc(h.create)))
	mux.Handle("GET /api/me/export", wrap(http.HandlerFunc(h.export)))
}

// AdminRoutes (7.7): PII, ar delete ferano jay na, tai shudhu owner/admin.
func (h *Handlers) AdminRoutes(mux *http.ServeMux, staff httpx.Middleware) {
	admin := func(f http.HandlerFunc) http.Handler { return staff(httpx.RequireRole("owner", "admin")(f)) }
	mux.Handle("GET /api/admin/privacy-requests", admin(h.list))
	mux.Handle("PATCH /api/admin/privacy-requests/{id}", admin(h.decide))
}

func owner(r *http.Request) (shopID, userID int64) {
	s, _ := httpx.ShopFrom(r.Context())
	c, _ := httpx.CustomerFrom(r.Context())
	return s.ID, c.UserID
}

func (h *Handlers) mine(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	shopID, userID := owner(r)
	items, err := userRequests(r.Context(), h.db, shopID, userID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// create: notun hole 201, oi kind er pending thakle seta-i 200.
func (h *Handlers) create(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct {
		Kind string `json:"kind"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		invalid(w, r, "body")
		return
	}
	if in.Kind != "export" && in.Kind != "delete" {
		invalid(w, r, "kind")
		return
	}
	shopID, userID := owner(r)
	row, created, err := request(r.Context(), h.db, shopID, userID, in.Kind)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	code := http.StatusOK
	if created {
		code = http.StatusCreated
	}
	httpx.WriteJSON(w, code, row)
}

// export (7.3): request er shomoy banano file, kothao save na (11.10 item 4).
func (h *Handlers) export(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	shopID, userID := owner(r)
	data, err := exportData(r.Context(), h.db, shopID, userID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="my-data.json"`)
	httpx.WriteJSON(w, http.StatusOK, data)
}

func (h *Handlers) list(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	page, limit, ok := httpx.Page(w, r)
	if !ok {
		return
	}
	status := r.URL.Query().Get("status")
	if status != "" && status != "pending" && status != "done" && status != "rejected" {
		invalid(w, r, "status")
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	items, total, err := adminRows(r.Context(), h.db, st.ShopID, 0, status, limit, (page-1)*limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.NewPaged(items, page, limit, total))
}

// decide: PATCH {status: done|rejected, reason?}; reason shudhu ar obosshoi rejected e (1–500).
func (h *Handlers) decide(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		h.fail(w, r, sql.ErrNoRows)
		return
	}
	var in struct {
		Status string  `json:"status"`
		Reason *string `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		invalid(w, r, "body")
		return
	}
	reason := ""
	switch {
	case in.Status != "done" && in.Status != "rejected":
		invalid(w, r, "status")
		return
	case in.Status == "rejected" && in.Reason != nil:
		reason = strings.TrimSpace(*in.Reason)
		if n := utf8.RuneCountInString(reason); n < 1 || n > 500 || strings.ContainsRune(reason, 0) {
			invalid(w, r, "reason")
			return
		}
	case (in.Status == "rejected") != (in.Reason != nil):
		invalid(w, r, "reason")
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	row, err := decide(r.Context(), h.db, st, id, in.Status, reason)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, row)
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	var blocked blockedError
	switch {
	case errors.As(err, &blocked):
		httpx.WriteError(w, r, http.StatusConflict, httpx.ErrorBody{Code: "invalid_transition",
			Details: map[string]any{"open_orders": blocked.orders, "pending_refunds": blocked.refunds}})
	case errors.Is(err, sql.ErrNoRows):
		httpx.WriteError(w, r, http.StatusNotFound, httpx.ErrorBody{Code: "not_found"})
	case errors.Is(err, errTransition):
		httpx.WriteError(w, r, http.StatusConflict, httpx.ErrorBody{Code: "invalid_transition"})
	default:
		h.log.ErrorContext(r.Context(), "privacy", "request_id", httpx.RequestIDFrom(r.Context()), "err", err)
		httpx.WriteError(w, r, http.StatusInternalServerError, httpx.ErrorBody{Code: "internal"})
	}
}

func invalid(w http.ResponseWriter, r *http.Request, field string) {
	httpx.WriteError(w, r, http.StatusBadRequest, httpx.ErrorBody{Code: "validation_failed", Fields: map[string]string{field: "invalid"}})
}

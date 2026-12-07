package review

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"vendrix/backend/internal/httpx"
)

type Handlers struct {
	db  *sql.DB
	log *slog.Logger
}

func NewHandlers(d *sql.DB, log *slog.Logger) *Handlers { return &Handlers{db: d, log: log} }

// Routes: public shudhu; session middleware nai, token-i onumoti (8.14 item 6). Limit public er upore (7.8).
func (h *Handlers) Routes(mux *http.ServeMux, public httpx.Middleware) {
	mux.Handle("POST /api/reviews", public(httpx.RateLimit(10, time.Minute)(http.HandlerFunc(h.save))))
}

// save: POST /api/reviews → notun 201, edit 200 (7.5).
func (h *Handlers) save(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		field := "body"
		if te := (*json.UnmarshalTypeError)(nil); errors.As(err, &te) && te.Field != "" {
			field = te.Field // rating 4.5 ba "5"
		}
		invalid(w, r, field)
		return
	}
	s, _ := httpx.ShopFrom(r.Context())
	rv, created, err := Save(r.Context(), h.db, s.ID, in)
	var fe fieldError
	switch {
	case err == nil:
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		httpx.WriteJSON(w, status, rv)
	case errors.As(err, &fe):
		invalid(w, r, string(fe))
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, httpx.ErrorBody{Code: "not_found"})
	case errors.Is(err, ErrNotAllowed):
		httpx.WriteError(w, r, http.StatusConflict, httpx.ErrorBody{Code: "review_not_allowed"})
	case errors.Is(err, ErrLocked):
		httpx.WriteError(w, r, http.StatusConflict, httpx.ErrorBody{Code: "review_locked"})
	default:
		h.log.ErrorContext(r.Context(), "review save", "request_id", httpx.RequestIDFrom(r.Context()), "err", err)
		httpx.WriteError(w, r, http.StatusInternalServerError, httpx.ErrorBody{Code: "internal"})
	}
}

func invalid(w http.ResponseWriter, r *http.Request, field string) {
	httpx.WriteError(w, r, http.StatusBadRequest, httpx.ErrorBody{Code: "validation_failed", Fields: map[string]string{field: "invalid"}})
}

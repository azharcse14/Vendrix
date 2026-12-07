package complaint

import (
	"database/sql"
	"log/slog"
	"net/http"
	"time"

	"vendrix/backend/internal/auth"
	"vendrix/backend/internal/httpx"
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

func (h *Handlers) Routes(mux *http.ServeMux, public httpx.Middleware) {}

func (h *Handlers) AdminRoutes(mux *http.ServeMux, staff httpx.Middleware) {}

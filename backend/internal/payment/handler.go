package payment

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/order"
)

// Handlers: payment er route (7.5). PayLimit export shudhu test er ghori-r jonno.
type Handlers struct {
	s        *Service
	PayLimit *httpx.Limit // 7.8: token prti 10 minute e 5
}

func NewHandlers(s *Service) *Handlers {
	return &Handlers{s: s, PayLimit: httpx.NewLimit(5, 10*time.Minute)}
}

// Routes: wrap = order er onno public route er moto.
func (h *Handlers) Routes(mux *http.ServeMux, wrap func(http.Handler) http.Handler) {
	mux.Handle("POST /api/orders/{token}/pay", wrap(http.HandlerFunc(h.Pay)))
}

// Pay: POST /api/orders/{token}/pay (7.5); body lage na, dam order theke (Rule 1).
func (h *Handlers) Pay(w http.ResponseWriter, r *http.Request) {
	shop, _ := httpx.ShopFrom(r.Context())
	token := r.PathValue("token")
	id, err := orderByToken(r.Context(), h.s.DB, shop.ID, token)
	var url *string
	if err == nil {
		// asol token er por gona: ochena token e limit er map bhore na
		if ok, retry := h.PayLimit.TakeKey(shop.ID, token); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(max(retry, 1)))
			httpx.WriteError(w, r, http.StatusTooManyRequests, httpx.ErrorBody{Code: "rate_limited"})
			return
		}
		url, err = h.s.Start(r.Context(), shop.ID, id)
	}
	switch {
	case errors.Is(err, order.ErrNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, httpx.ErrorBody{Code: "not_found"})
	case errors.Is(err, order.ErrInvalidTransition):
		httpx.WriteError(w, r, http.StatusConflict, httpx.ErrorBody{Code: "invalid_transition"})
	case err != nil:
		h.s.Log.ErrorContext(r.Context(), "order pay", "request_id", httpx.RequestIDFrom(r.Context()), "err", err)
		httpx.WriteError(w, r, http.StatusInternalServerError, httpx.ErrorBody{Code: "internal"})
	default:
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, map[string]*string{"payment_url": url})
	}
}

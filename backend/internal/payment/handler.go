package payment

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/order"
)

// Handlers: payment er route (7.5, 7.7). Limit duita export shudhu test er ghori-r jonno.
type Handlers struct {
	s            *Service
	PayLimit     *httpx.Limit // 7.8: token prti 10 minute e 5
	GatewayLimit *httpx.Limit // 7.8: IPN ar return mile client IP te minute e 120
}

func NewHandlers(s *Service) *Handlers {
	return &Handlers{s: s, PayLimit: httpx.NewLimit(5, 10*time.Minute), GatewayLimit: httpx.NewLimit(120, time.Minute)}
}

// Routes: wrap = order er onno public route er moto. IPN ar return e X-Shop-Host nai (shop tran_id theke, 3.2), tai
// wrap chhara.
func (h *Handlers) Routes(mux *http.ServeMux, wrap func(http.Handler) http.Handler) {
	mux.Handle("POST /api/orders/{token}/pay", wrap(http.HandlerFunc(h.Pay)))
	gateway := func(f http.HandlerFunc) http.Handler { return h.GatewayLimit.Middleware(f) }
	mux.Handle("POST /api/payments/sslcommerz/ipn", gateway(h.IPN))
	mux.Handle("GET /api/payments/sslcommerz/return/{result}", gateway(h.Return))
	mux.Handle("POST /api/payments/sslcommerz/return/{result}", gateway(h.Return)) // CrossOriginProtection bypass (4.2)
}

// maxForm: gateway er form koyek KB; endpoint unauthenticated.
const maxForm = 64 << 10

// gatewayForm: SSLCommerz er form. tran_id amader rand.Text (26), tai lomba, NUL ba bhanga UTF-8 (Postgres e error,
// 500 hoto) khali dhora hoy; val_id o.
func gatewayForm(w http.ResponseWriter, r *http.Request) (tranID, status, valID string, ok bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	if err := r.ParseForm(); err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, httpx.ErrorBody{Code: "validation_failed"})
		return "", "", "", false
	}
	clean := func(key string, max int) string {
		v := r.Form.Get(key)
		if len(v) > max || !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
			return ""
		}
		return v
	}
	return clean("tran_id", 64), r.Form.Get("status"), clean("val_id", 128), true
}

// IPN (8.9 "Validation"): 200 = ar pathio na; 404 ochena tran_id; 500 = abar pathao.
func (h *Handlers) IPN(w http.ResponseWriter, r *http.Request) {
	tranID, status, valID, ok := gatewayForm(w, r)
	if !ok {
		return
	}
	err := order.ErrNotFound
	if tranID != "" {
		_, err = h.s.Validate(r.Context(), tranID, status, valID)
	}
	switch {
	case errors.Is(err, order.ErrNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, httpx.ErrorBody{Code: "not_found"})
	case err != nil:
		h.fail(w, r, "payment ipn", err)
	default:
		w.WriteHeader(http.StatusOK)
	}
}

// Return (8.9 "Return URL"): browser er ferot. success e IPN er ekoi validation; fail/cancel e DB bodlay na.
// Validation fail holeo redirect: done page API er payment_status dekhay.
func (h *Handlers) Return(w http.ResponseWriter, r *http.Request) {
	result := r.PathValue("result")
	tranID, status, valID, ok := gatewayForm(w, r)
	if !ok {
		return
	}
	if tranID == "" || (result != "success" && result != "fail" && result != "cancel") {
		httpx.WriteError(w, r, http.StatusNotFound, httpx.ErrorBody{Code: "not_found"})
		return
	}
	if result == "success" {
		if _, err := h.s.Validate(r.Context(), tranID, status, valID); err != nil && !errors.Is(err, order.ErrNotFound) {
			h.s.Log.ErrorContext(r.Context(), "payment return", "request_id", httpx.RequestIDFrom(r.Context()), "err", err)
		}
	}
	page, err := donePage(r.Context(), h.s.DB, tranID)
	switch {
	case errors.Is(err, order.ErrNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, httpx.ErrorBody{Code: "not_found"})
	case err != nil:
		h.fail(w, r, "payment return", err)
	default:
		w.Header().Set("Cache-Control", "no-store") // URL e public_token
		http.Redirect(w, r, page+"?payment="+result, http.StatusSeeOther)
	}
}

func (h *Handlers) fail(w http.ResponseWriter, r *http.Request, msg string, err error) {
	h.s.Log.ErrorContext(r.Context(), msg, "request_id", httpx.RequestIDFrom(r.Context()), "err", err)
	httpx.WriteError(w, r, http.StatusInternalServerError, httpx.ErrorBody{Code: "internal"})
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
		h.fail(w, r, "order pay", err)
	default:
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, map[string]*string{"payment_url": url})
	}
}

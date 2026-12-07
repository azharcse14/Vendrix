package payment

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"vendrix/backend/internal/audit"
	"vendrix/backend/internal/db"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/order"
)

// AdminRoutes (7.7, 11.2): taka, tai shudhu owner/admin; shop session theke (Rule 3).
func (h *Handlers) AdminRoutes(mux *http.ServeMux, staff httpx.Middleware) {
	admin := func(f http.HandlerFunc) http.Handler {
		next := staff(httpx.RequireRole("owner", "admin")(f))
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r)
		})
	}
	mux.Handle("POST /api/admin/orders/{id}/refunds", admin(h.createRefund))
	mux.Handle("PATCH /api/admin/refunds/{id}", admin(h.finishRefund))
	mux.Handle("GET /api/admin/refunds", admin(h.refunds))
	mux.Handle("GET /api/admin/payments", admin(h.payments))
	mux.Handle("PATCH /api/admin/payments/{id}/settlement", admin(h.settle))
	mux.Handle("GET /api/admin/cod-settlements/unsettled", admin(h.unsettled))
	mux.Handle("GET /api/admin/cod-settlements", admin(h.settlements))
	mux.Handle("POST /api/admin/cod-settlements", admin(h.createSettlement))
	mux.Handle("GET /api/admin/cod-settlements/{id}", admin(h.getSettlement))
	mux.Handle("PATCH /api/admin/cod-settlements/{id}", admin(h.updateSettlement))
}

// cleanText: trim kora lekha min–max rune. NUL Postgres TEXT e 500 dey, tai age atkano.
func cleanText(s string, min, max int) (string, bool) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	return s, n >= min && n <= max && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

// target: path er {id}; bhul hole 404 likhe false.
func (h *Handlers) target(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		h.adminError(w, r, order.ErrNotFound)
		return 0, false
	}
	return id, true
}

// logAudit: kaj er ek-i tx e; before/after e shudhu id, taka, status, ref (karon, phone na, 12.2).
func logAudit(ctx context.Context, tx *sql.Tx, st httpx.Staff, action, entity string, id int64, before, after map[string]any) error {
	e := audit.Entry{ShopID: st.ShopID, StaffID: st.ID, Action: action, EntityType: entity, EntityID: id, IP: httpx.IP(ctx)}
	for dst, v := range map[*json.RawMessage]map[string]any{&e.Before: before, &e.After: after} {
		if v == nil {
			continue
		}
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		*dst = b
	}
	return audit.Log(ctx, tx, e)
}

// refundRow: shop er ekta refund, list er shape e.
func (h *Handlers) refundRow(w http.ResponseWriter, r *http.Request, code int, shopID, id int64) {
	rows, _, err := order.RefundRows(r.Context(), h.s.DB, shopID, 0, id, "", 1, 0)
	if err != nil || len(rows) != 1 {
		if err == nil {
			err = order.ErrNotFound
		}
		h.adminError(w, r, err)
		return
	}
	httpx.WriteJSON(w, code, rows[0])
}

// createRefund: POST /api/admin/orders/{id}/refunds → 201 row (pending). Duibar submit baki takar beshi hoy na.
func (h *Handlers) createRefund(w http.ResponseWriter, r *http.Request) {
	orderID, ok := h.target(w, r)
	if !ok {
		return
	}
	var in order.RefundIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		invalid(w, r, "body")
		return
	}
	if in.Reason, ok = cleanText(in.Reason, 1, 500); !ok {
		invalid(w, r, "reason")
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	var id int64
	err := db.InTx(r.Context(), h.s.DB, func(tx *sql.Tx) error {
		var kind string
		var err error
		if id, kind, err = order.CreateRefund(r.Context(), tx, st.ShopID, orderID, st.ID, in); err != nil {
			return err
		}
		return logAudit(r.Context(), tx, st, "refund.create", "refund", id, nil,
			map[string]any{"order_id": orderID, "amount": in.Amount, "method": in.Method, "kind": kind})
	})
	if err != nil {
		h.adminError(w, r, err)
		return
	}
	h.refundRow(w, r, http.StatusCreated, st.ShopID, id)
}

// finishRefund: PATCH /api/admin/refunds/{id} {status: done|failed, provider_ref?} → 200 row.
func (h *Handlers) finishRefund(w http.ResponseWriter, r *http.Request) {
	id, ok := h.target(w, r)
	if !ok {
		return
	}
	var in struct {
		Status      string `json:"status"`
		ProviderRef string `json:"provider_ref"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		invalid(w, r, "body")
		return
	}
	if in.Status != "done" && in.Status != "failed" {
		invalid(w, r, "status")
		return
	}
	if in.ProviderRef, ok = cleanText(in.ProviderRef, 0, 100); !ok {
		invalid(w, r, "provider_ref")
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	err := db.InTx(r.Context(), h.s.DB, func(tx *sql.Tx) error {
		orderID, amount, err := order.FinishRefund(r.Context(), tx, st.ShopID, id, in.Status, in.ProviderRef)
		if err != nil {
			return err
		}
		return logAudit(r.Context(), tx, st, "refund.update", "refund", id, map[string]any{"status": "pending"},
			map[string]any{"status": in.Status, "order_id": orderID, "amount": amount, "provider_ref": in.ProviderRef})
	})
	if err != nil {
		h.adminError(w, r, err)
		return
	}
	h.refundRow(w, r, http.StatusOK, st.ShopID, id)
}

// refunds: GET /api/admin/refunds?status=&page=.
func (h *Handlers) refunds(w http.ResponseWriter, r *http.Request) {
	page, limit, ok := httpx.Page(w, r)
	if !ok {
		return
	}
	status := r.URL.Query().Get("status")
	if status != "" && status != "pending" && status != "done" && status != "failed" {
		invalid(w, r, "status")
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	items, total, err := order.RefundRows(r.Context(), h.s.DB, st.ShopID, 0, 0, status, limit, (page-1)*limit)
	if err != nil {
		h.adminError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.NewPaged(items, page, limit, total))
}

// payments: GET /api/admin/payments?unsettled=true&page= (succeeded matro).
func (h *Handlers) payments(w http.ResponseWriter, r *http.Request) {
	page, limit, ok := httpx.Page(w, r)
	if !ok {
		return
	}
	unsettled := r.URL.Query().Get("unsettled")
	if unsettled != "" && unsettled != "true" {
		invalid(w, r, "unsettled")
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	items, total, err := order.PaymentRows(r.Context(), h.s.DB, st.ShopID, 0, "succeeded", unsettled == "true", limit, (page-1)*limit)
	if err != nil {
		h.adminError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.NewPaged(items, page, limit, total))
}

// pastDate: YYYY-MM-DD ar shop er ajker por na; na hole FieldError(field).
func pastDate(ctx context.Context, tx *sql.Tx, shopID int64, date, field string) error {
	if !httpx.ValidDate(date) {
		return order.FieldError(field)
	}
	var ok bool
	if err := tx.QueryRowContext(ctx, `SELECT $2::date <= (now() AT TIME ZONE timezone)::date FROM shops WHERE id = $1`,
		shopID, date).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return order.FieldError(field)
	}
	return nil
}

// settle: PATCH /api/admin/payments/{id}/settlement {settled_at, settlement_ref} → 204; abar dile bodlay.
func (h *Handlers) settle(w http.ResponseWriter, r *http.Request) {
	id, ok := h.target(w, r)
	if !ok {
		return
	}
	var in struct {
		SettledAt string `json:"settled_at"`
		Ref       string `json:"settlement_ref"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		invalid(w, r, "body")
		return
	}
	if in.Ref, ok = cleanText(in.Ref, 1, 100); !ok {
		invalid(w, r, "settlement_ref")
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	err := db.InTx(r.Context(), h.s.DB, func(tx *sql.Tx) error {
		var status string
		var at, ref *string
		err := tx.QueryRowContext(r.Context(), `SELECT status, settled_at::text, settlement_ref FROM payments
			WHERE shop_id = $1 AND id = $2 FOR UPDATE`, st.ShopID, id).Scan(&status, &at, &ref)
		if errors.Is(err, sql.ErrNoRows) {
			return order.ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "succeeded" {
			return order.ErrInvalidTransition
		}
		if err := pastDate(r.Context(), tx, st.ShopID, in.SettledAt, "settled_at"); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE payments SET settled_at = $3, settlement_ref = $4, updated_at = now()
			WHERE shop_id = $1 AND id = $2`, st.ShopID, id, in.SettledAt, in.Ref); err != nil {
			return err
		}
		return logAudit(r.Context(), tx, st, "payment.settlement", "payment", id,
			map[string]any{"settled_at": at, "settlement_ref": ref},
			map[string]any{"settled_at": in.SettledAt, "settlement_ref": in.Ref})
	})
	if err != nil {
		h.adminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) adminError(w http.ResponseWriter, r *http.Request, err error) {
	var field order.FieldError
	var settled settledError
	switch {
	case errors.As(err, &settled):
		httpx.WriteError(w, r, http.StatusConflict, httpx.ErrorBody{Code: "invalid_transition",
			Details: map[string]any{"shipment_id": settled.shipmentID}})
	case errors.As(err, &field):
		invalid(w, r, string(field))
	case errors.Is(err, order.ErrNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, httpx.ErrorBody{Code: "not_found"})
	case errors.Is(err, order.ErrInvalidTransition):
		httpx.WriteError(w, r, http.StatusConflict, httpx.ErrorBody{Code: "invalid_transition"})
	default:
		h.fail(w, r, "payment admin", err)
	}
}

func invalid(w http.ResponseWriter, r *http.Request, field string) {
	httpx.WriteError(w, r, http.StatusBadRequest, httpx.ErrorBody{Code: "validation_failed", Fields: map[string]string{field: "invalid"}})
}

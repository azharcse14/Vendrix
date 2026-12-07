package payment

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"vendrix/backend/internal/db"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/order"
)

// COD settlement (11.10 item 1, 7.7 v1.67): courier ba rider theke taka jama mela. orders.payment_status bodlay na.

const (
	maxCODItems = 200
	maxPoisha   = 1_000_000_000_000 // protiti item er shima: 200 ta jog korle int64 uporay na
)

type codItem struct {
	ShipmentID int64 `json:"shipment_id"`
	Collected  int64 `json:"collected"`
	Fee        int64 `json:"fee"`
}

// codBody: POST ar PATCH er shadharon ongsho (PATCH e carrier bodlay na).
type codBody struct {
	Reference  string    `json:"reference"`
	ReceivedAt string    `json:"received_at"`
	Note       string    `json:"note"`
	Amount     int64     `json:"amount"`
	Fee        int64     `json:"fee"`
	Items      []codItem `json:"items"`
}

// check: DB chhara ja dhora jay; item shipment_id er kram e (lock er kram). Bhul field er naam, thik hole "".
func (b *codBody) check() string {
	var ok bool
	if b.Reference, ok = cleanText(b.Reference, 0, 100); !ok {
		return "reference"
	}
	if b.Note, ok = cleanText(b.Note, 0, 500); !ok {
		return "note"
	}
	if len(b.Items) == 0 || len(b.Items) > maxCODItems {
		return "items"
	}
	slices.SortFunc(b.Items, func(x, y codItem) int { return int(x.ShipmentID - y.ShipmentID) })
	var collected, fee int64
	for i, it := range b.Items {
		if it.ShipmentID <= 0 || i > 0 && it.ShipmentID == b.Items[i-1].ShipmentID ||
			it.Collected < 0 || it.Collected > maxPoisha || it.Fee < 0 || it.Fee > maxPoisha {
			return "items"
		}
		collected, fee = collected+it.Collected, fee+it.Fee
	}
	switch {
	case b.Fee != fee:
		return "fee"
	case b.Amount != collected-fee || b.Amount < 0:
		return "amount"
	}
	return ""
}

func (b *codBody) columns() (ids, collected, fees []int64) {
	for _, it := range b.Items {
		ids, collected, fees = append(ids, it.ShipmentID), append(collected, it.Collected), append(fees, it.Fee)
	}
	return ids, collected, fees
}

// audit: shudhu taka (reference, note e naam/phone thakte pare).
func (b *codBody) audit(carrier string) map[string]any {
	return map[string]any{"carrier": carrier, "received_at": b.ReceivedAt, "amount": b.Amount, "fee": b.Fee, "items": b.Items}
}

// settledError: shipment er status mile na ba age settled → 409 invalid_transition + details {shipment_id}.
type settledError struct{ shipmentID int64 }

func (e settledError) Error() string { return "payment: shipment settle kora jay na" }

type codShipment struct {
	carrier, status string
	cod             int64
}

// lockShipments: id er kram e FOR UPDATE; shop e na thakle ErrNotFound. ids sorted.
func lockShipments(ctx context.Context, tx *sql.Tx, shopID int64, ids []int64) (map[int64]codShipment, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, carrier, status, cod_amount FROM shipments
		WHERE shop_id = $1 AND id = ANY($2) ORDER BY id FOR UPDATE`, shopID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]codShipment{}
	for rows.Next() {
		var id int64
		var s codShipment
		if err := rows.Scan(&id, &s.carrier, &s.status, &s.cod); err != nil {
			return nil, err
		}
		out[id] = s
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) != len(ids) {
		return nil, order.ErrNotFound
	}
	return out, nil
}

// checkTaka: returned e collected 0, delivered e cod_amount er beshi na; kom pele note lagbe.
func checkTaka(b *codBody, ships map[int64]codShipment) error {
	for _, it := range b.Items {
		s := ships[it.ShipmentID]
		if it.Collected > s.cod || s.status == "returned" && it.Collected > 0 {
			return order.FieldError("items")
		}
		if s.status == "delivered" && it.Collected < s.cod && b.Note == "" {
			return order.FieldError("note")
		}
	}
	return nil
}

func (h *Handlers) createSettlement(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Carrier string `json:"carrier"`
		codBody
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		invalid(w, r, "body")
		return
	}
	if !order.ValidCarrier(in.Carrier) {
		invalid(w, r, "carrier")
		return
	}
	if field := in.check(); field != "" {
		invalid(w, r, field)
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	ids, collected, fees := in.columns()
	var id int64
	err := db.InTx(r.Context(), h.s.DB, func(tx *sql.Tx) error {
		ctx := r.Context()
		if err := pastDate(ctx, tx, st.ShopID, in.ReceivedAt, "received_at"); err != nil {
			return err
		}
		ships, err := lockShipments(ctx, tx, st.ShopID, ids)
		if err != nil {
			return err
		}
		// lock er por alada statement: parallel settle commit korle ekhane dekha jay
		var settled sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT min(shipment_id) FROM cod_settlement_items WHERE shop_id = $1 AND shipment_id = ANY($2)`,
			st.ShopID, ids).Scan(&settled); err != nil {
			return err
		}
		for _, sid := range ids {
			s := ships[sid]
			if s.carrier != in.Carrier {
				return order.FieldError("items")
			}
			if s.status != "returned" && (s.status != "delivered" || s.cod == 0) {
				return settledError{sid}
			}
		}
		if settled.Valid {
			return settledError{settled.Int64}
		}
		if err := checkTaka(&in.codBody, ships); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO cod_settlements (shop_id, carrier, reference, amount, fee, received_at, note, created_by)
			VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, NULLIF($7, ''), $8) RETURNING id`,
			st.ShopID, in.Carrier, in.Reference, in.Amount, in.Fee, in.ReceivedAt, in.Note, st.ID).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO cod_settlement_items (shop_id, settlement_id, shipment_id, collected, fee)
			SELECT $1, $2, * FROM unnest($3::bigint[], $4::bigint[], $5::bigint[])`, st.ShopID, id, ids, collected, fees); err != nil {
			return err
		}
		return logAudit(ctx, tx, st, "cod_settlement.create", "cod_settlement", id, nil, in.audit(in.Carrier))
	})
	if err != nil {
		h.adminError(w, r, err)
		return
	}
	h.settlementRow(w, r, http.StatusCreated, st.ShopID, id)
}

// updateSettlement: bhul entry thik kora: header ar item er taka; shipment jog/bad, carrier bodol, delete nai.
func (h *Handlers) updateSettlement(w http.ResponseWriter, r *http.Request) {
	id, ok := h.target(w, r)
	if !ok {
		return
	}
	var in codBody
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		invalid(w, r, "body")
		return
	}
	if field := in.check(); field != "" {
		invalid(w, r, field)
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	ids, collected, fees := in.columns()
	err := db.InTx(r.Context(), h.s.DB, func(tx *sql.Tx) error {
		ctx := r.Context()
		var carrier string
		var old codBody
		var items []byte
		err := tx.QueryRowContext(ctx, `SELECT carrier, received_at::text, amount, fee FROM cod_settlements
			WHERE shop_id = $1 AND id = $2 FOR UPDATE`, st.ShopID, id).Scan(&carrier, &old.ReceivedAt, &old.Amount, &old.Fee)
		if errors.Is(err, sql.ErrNoRows) {
			return order.ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT jsonb_agg(jsonb_build_object('shipment_id', shipment_id, 'collected', collected, 'fee', fee)
			ORDER BY shipment_id) FROM cod_settlement_items WHERE shop_id = $1 AND settlement_id = $2`, st.ShopID, id).Scan(&items); err != nil {
			return err
		}
		if err := json.Unmarshal(items, &old.Items); err != nil {
			return err
		}
		if oldIDs, _, _ := old.columns(); !slices.Equal(oldIDs, ids) {
			return order.FieldError("items")
		}
		if err := pastDate(ctx, tx, st.ShopID, in.ReceivedAt, "received_at"); err != nil {
			return err
		}
		ships, err := lockShipments(ctx, tx, st.ShopID, ids)
		if err != nil {
			return err
		}
		if err := checkTaka(&in, ships); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE cod_settlements SET reference = NULLIF($3, ''), amount = $4, fee = $5, received_at = $6,
			note = NULLIF($7, '') WHERE shop_id = $1 AND id = $2`,
			st.ShopID, id, in.Reference, in.Amount, in.Fee, in.ReceivedAt, in.Note); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE cod_settlement_items i SET collected = x.collected, fee = x.fee
			FROM unnest($3::bigint[], $4::bigint[], $5::bigint[]) x (shipment_id, collected, fee)
			WHERE i.shop_id = $1 AND i.settlement_id = $2 AND i.shipment_id = x.shipment_id`, st.ShopID, id, ids, collected, fees); err != nil {
			return err
		}
		return logAudit(ctx, tx, st, "cod_settlement.update", "cod_settlement", id, old.audit(carrier), in.audit(carrier))
	})
	if err != nil {
		h.adminError(w, r, err)
		return
	}
	h.settlementRow(w, r, http.StatusOK, st.ShopID, id)
}

// settlementRows: list (id 0) ba detail (note, items shoho), notun age. short = delivered e cod_amount − collected.
func settlementRows(ctx context.Context, d *sql.DB, shopID, id int64, carrier string, limit, offset int) ([]json.RawMessage, int64, error) {
	return order.JSONRows(d.QueryContext(ctx, `SELECT jsonb_build_object('id', s.id, 'carrier', s.carrier, 'reference', s.reference,
			'received_at', s.received_at, 'amount', s.amount, 'fee', s.fee, 'short', x.short, 'item_count', x.n, 'created_at', s.created_at)
			|| CASE WHEN $2::bigint = 0 THEN '{}'::jsonb ELSE jsonb_build_object('note', s.note, 'items', x.items) END,
			count(*) OVER ()
		FROM cod_settlements s CROSS JOIN LATERAL (
			SELECT count(*) n, COALESCE(sum(CASE WHEN h.status = 'delivered' THEN h.cod_amount - i.collected ELSE 0 END), 0) short,
				jsonb_agg(jsonb_build_object('shipment_id', h.id, 'order_id', h.order_id, 'order_number', o.order_number,
					'status', h.status, 'cod_amount', h.cod_amount, 'collected', i.collected, 'fee', i.fee,
					'short', CASE WHEN h.status = 'delivered' THEN h.cod_amount - i.collected ELSE 0 END) ORDER BY h.id) items
			FROM cod_settlement_items i
			JOIN shipments h ON h.shop_id = i.shop_id AND h.id = i.shipment_id
			JOIN orders o ON o.shop_id = h.shop_id AND o.id = h.order_id
			WHERE i.shop_id = s.shop_id AND i.settlement_id = s.id) x
		WHERE s.shop_id = $1 AND ($2::bigint = 0 OR s.id = $2) AND ($3::text = '' OR s.carrier = $3)
		ORDER BY s.id DESC LIMIT $4 OFFSET $5`, shopID, id, carrier, limit, offset))
}

// unsettledRows: kono settlement e na thaka delivered (cod_amount > 0) ba returned parcel, purono age.
func unsettledRows(ctx context.Context, d *sql.DB, shopID int64, carrier string, limit, offset int) ([]json.RawMessage, int64, error) {
	return order.JSONRows(d.QueryContext(ctx, `SELECT jsonb_build_object('shipment_id', h.id, 'order_id', h.order_id,
			'order_number', o.order_number, 'carrier', h.carrier, 'tracking_code', h.tracking_code, 'status', h.status,
			'cod_amount', h.cod_amount, 'delivered_at', h.delivered_at), count(*) OVER ()
		FROM shipments h JOIN orders o ON o.shop_id = h.shop_id AND o.id = h.order_id
		WHERE h.shop_id = $1 AND ($2::text = '' OR h.carrier = $2)
		  AND (h.status = 'returned' OR h.status = 'delivered' AND h.cod_amount > 0)
		  AND NOT EXISTS (SELECT 1 FROM cod_settlement_items i WHERE i.shop_id = h.shop_id AND i.shipment_id = h.id)
		ORDER BY h.id LIMIT $3 OFFSET $4`, shopID, carrier, limit, offset))
}

func (h *Handlers) settlementRow(w http.ResponseWriter, r *http.Request, code int, shopID, id int64) {
	rows, _, err := settlementRows(r.Context(), h.s.DB, shopID, id, "", 1, 0)
	if err == nil && len(rows) != 1 {
		err = order.ErrNotFound
	}
	if err != nil {
		h.adminError(w, r, err)
		return
	}
	httpx.WriteJSON(w, code, rows[0])
}

func (h *Handlers) getSettlement(w http.ResponseWriter, r *http.Request) {
	id, ok := h.target(w, r)
	if !ok {
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	h.settlementRow(w, r, http.StatusOK, st.ShopID, id)
}

// codList: carrier filter ar paging, history ar unsettled duitar.
func (h *Handlers) codList(w http.ResponseWriter, r *http.Request,
	query func(shopID int64, carrier string, limit, offset int) ([]json.RawMessage, int64, error)) {
	page, limit, ok := httpx.Page(w, r)
	if !ok {
		return
	}
	carrier := r.URL.Query().Get("carrier")
	if carrier != "" && !order.ValidCarrier(carrier) {
		invalid(w, r, "carrier")
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	items, total, err := query(st.ShopID, carrier, limit, (page-1)*limit)
	if err != nil {
		h.adminError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.NewPaged(items, page, limit, total))
}

func (h *Handlers) settlements(w http.ResponseWriter, r *http.Request) {
	h.codList(w, r, func(shopID int64, carrier string, limit, offset int) ([]json.RawMessage, int64, error) {
		return settlementRows(r.Context(), h.s.DB, shopID, 0, carrier, limit, offset)
	})
}

func (h *Handlers) unsettled(w http.ResponseWriter, r *http.Request) {
	h.codList(w, r, func(shopID int64, carrier string, limit, offset int) ([]json.RawMessage, int64, error) {
		return unsettledRows(r.Context(), h.s.DB, shopID, carrier, limit, offset)
	})
}

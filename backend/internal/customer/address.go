package customer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"vendrix/backend/internal/db"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/phone"
)

// maxAddresses: ek customer er (11.10 item 6).
const maxAddresses = 10

var errTooMany = errors.New("address er shima")

// AddressRoutes (7.3): wrap = public + RequireCustomer (Rule 16).
func (h *Handlers) AddressRoutes(mux *http.ServeMux, wrap func(http.Handler) http.Handler) {
	for pattern, f := range map[string]http.HandlerFunc{
		"GET /api/me/addresses":         h.Addresses,
		"POST /api/me/addresses":        h.AddAddress,
		"PATCH /api/me/addresses/{id}":  h.EditAddress,
		"DELETE /api/me/addresses/{id}": h.DeleteAddress,
	} {
		mux.Handle(pattern, wrap(f))
	}
}

type addressIn struct {
	Label          *string `json:"label"`
	RecipientName  *string `json:"recipient_name"`
	RecipientPhone *string `json:"recipient_phone"`
	District       *string `json:"district"`
	Area           *string `json:"area"`
	AddressLine    *string `json:"address_line"`
	IsDefault      *bool   `json:"is_default"`
}

// clean: trim + 8.19 item 10 er seema (label 11.10 item 6); create e label chhara shob field lage. Zone
// ekhane dekha hoy na, checkout e. NUL Postgres TEXT e 500 dey, tai age atkano.
func (in *addressIn) clean(create bool) map[string]string {
	bad := map[string]string{}
	check := func(name string, p *string, min, max int, required bool) {
		if p == nil {
			if required {
				bad[name] = "invalid"
			}
			return
		}
		*p = strings.TrimSpace(*p)
		if n := utf8.RuneCountInString(*p); n < min || n > max || strings.ContainsRune(*p, 0) {
			bad[name] = "invalid"
		}
	}
	check("label", in.Label, 0, 40, false)
	check("recipient_name", in.RecipientName, 1, 100, create)
	check("district", in.District, 1, 100, create)
	check("area", in.Area, 1, 100, create)
	check("address_line", in.AddressLine, 5, 500, create)
	if in.RecipientPhone != nil {
		if p, err := phone.Normalize(*in.RecipientPhone); err == nil {
			*in.RecipientPhone = p
		} else {
			bad["recipient_phone"] = "invalid_phone"
		}
	} else if create {
		bad["recipient_phone"] = "invalid_phone"
	}
	return bad
}

func decodeAddress(w http.ResponseWriter, r *http.Request, create bool) (addressIn, bool) {
	var in addressIn
	bad := map[string]string{"body": "invalid"}
	if err := httpx.DecodeJSON(w, r, &in); err == nil {
		bad = in.clean(create)
	}
	if len(bad) > 0 {
		httpx.WriteError(w, r, http.StatusBadRequest, httpx.ErrorBody{Code: "validation_failed", Fields: bad})
		return in, false
	}
	return in, true
}

// addressReq: shop, user, path er id (POST/GET e 0). Response shob shomoy no-store (PII).
func addressReq(w http.ResponseWriter, r *http.Request) (shopID, userID, id int64) {
	w.Header().Set("Cache-Control", "no-store")
	s, _ := httpx.ShopFrom(r.Context())
	c, _ := httpx.CustomerFrom(r.Context())
	id, _ = strconv.ParseInt(r.PathValue("id"), 10, 64) // bhul hole 0 / max: kono row mile na → 404
	return s.ID, c.UserID, id
}

func (h *Handlers) Addresses(w http.ResponseWriter, r *http.Request) {
	shopID, userID, _ := addressReq(w, r)
	items, err := listAddresses(r.Context(), h.db, shopID, userID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// AddAddress: prothom ta shob shomoy default (11.10 item 6).
func (h *Handlers) AddAddress(w http.ResponseWriter, r *http.Request) {
	shopID, userID, _ := addressReq(w, r)
	in, ok := decodeAddress(w, r, true)
	if !ok {
		return
	}
	var row json.RawMessage
	err := h.addressTx(r.Context(), shopID, userID, func(tx *sql.Tx) error {
		n, err := countAddresses(r.Context(), tx, shopID, userID)
		if err != nil {
			return err
		}
		if n >= maxAddresses {
			return errTooMany
		}
		def := n == 0 || (in.IsDefault != nil && *in.IsDefault)
		if def {
			if err := clearDefault(r.Context(), tx, shopID, userID); err != nil {
				return err
			}
		}
		row, err = insertAddress(r.Context(), tx, shopID, userID, in, def)
		return err
	})
	if errors.Is(err, errTooMany) {
		httpx.WriteError(w, r, http.StatusBadRequest, httpx.ErrorBody{Code: "validation_failed", Fields: map[string]string{"address": "too_many"}})
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, row)
}

func (h *Handlers) EditAddress(w http.ResponseWriter, r *http.Request) {
	shopID, userID, id := addressReq(w, r)
	in, ok := decodeAddress(w, r, false)
	if !ok {
		return
	}
	var row json.RawMessage
	err := h.addressTx(r.Context(), shopID, userID, func(tx *sql.Tx) error {
		// onno er id hole update e ErrNoRows → rollback, tai ager default thake
		if in.IsDefault != nil && *in.IsDefault {
			if err := clearDefault(r.Context(), tx, shopID, userID); err != nil {
				return err
			}
		}
		var err error
		row, err = updateAddress(r.Context(), tx, shopID, userID, id, in)
		return err
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, row)
}

func (h *Handlers) DeleteAddress(w http.ResponseWriter, r *http.Request) {
	shopID, userID, id := addressReq(w, r)
	err := h.addressTx(r.Context(), shopID, userID, func(tx *sql.Tx) error {
		return deleteAddress(r.Context(), tx, shopID, userID, id)
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// addressTx: user row lock, tai limit ar default er hishab parallel request e bhange na. Anonymize hoya
// user (11.10 item 5) e ErrNoRows, notun PII boshe na.
func (h *Handlers) addressTx(ctx context.Context, shopID, userID int64, fn func(*sql.Tx) error) error {
	return db.InTx(ctx, h.db, func(tx *sql.Tx) error {
		if err := lockUser(ctx, tx, shopID, userID); err != nil {
			return err
		}
		return fn(tx)
	})
}

// Item = row theke shop_id, user_id, created_at bad (7.3); notun column hole TestAddressIntegration dhore.
func listAddresses(ctx context.Context, q querier, shopID, userID int64) ([]json.RawMessage, error) {
	rows, err := q.QueryContext(ctx, `SELECT to_jsonb(a) - '{shop_id,user_id,created_at}'::text[] FROM addresses a
		WHERE shop_id = $1 AND user_id = $2 ORDER BY is_default DESC, created_at DESC, id DESC`, shopID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var v json.RawMessage
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func lockUser(ctx context.Context, tx *sql.Tx, shopID, userID int64) error {
	var id int64
	return tx.QueryRowContext(ctx, `SELECT id FROM users WHERE shop_id = $1 AND id = $2 AND deleted_at IS NULL FOR UPDATE`,
		shopID, userID).Scan(&id)
}

func countAddresses(ctx context.Context, q querier, shopID, userID int64) (n int, err error) {
	err = q.QueryRowContext(ctx, `SELECT count(*) FROM addresses WHERE shop_id = $1 AND user_id = $2`, shopID, userID).Scan(&n)
	return n, err
}

func clearDefault(ctx context.Context, tx *sql.Tx, shopID, userID int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE addresses SET is_default = false WHERE shop_id = $1 AND user_id = $2 AND is_default`, shopID, userID)
	return err
}

func insertAddress(ctx context.Context, tx *sql.Tx, shopID, userID int64, in addressIn, def bool) (json.RawMessage, error) {
	var row json.RawMessage
	err := tx.QueryRowContext(ctx, `INSERT INTO addresses
		(shop_id, user_id, label, recipient_name, recipient_phone, district, area, address_line, is_default)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7, $8, $9)
		RETURNING to_jsonb(addresses.*) - '{shop_id,user_id,created_at}'::text[]`,
		shopID, userID, in.Label, in.RecipientName, in.RecipientPhone, in.District, in.Area, in.AddressLine, def).Scan(&row)
	return row, err
}

// updateAddress: nil field ager moto; label "" muche. is_default false e kichu bodlay na.
func updateAddress(ctx context.Context, tx *sql.Tx, shopID, userID, id int64, in addressIn) (json.RawMessage, error) {
	var row json.RawMessage
	err := tx.QueryRowContext(ctx, `UPDATE addresses SET
			label = CASE WHEN $4::text IS NULL THEN label ELSE NULLIF($4, '') END,
			recipient_name = coalesce($5, recipient_name), recipient_phone = coalesce($6, recipient_phone),
			district = coalesce($7, district), area = coalesce($8, area), address_line = coalesce($9, address_line),
			is_default = is_default OR coalesce($10, false)
		WHERE shop_id = $1 AND user_id = $2 AND id = $3
		RETURNING to_jsonb(addresses.*) - '{shop_id,user_id,created_at}'::text[]`,
		shopID, userID, id, in.Label, in.RecipientName, in.RecipientPhone, in.District, in.Area, in.AddressLine, in.IsDefault).Scan(&row)
	return row, err
}

// deleteAddress: default muchle shobcheye notun ta default.
func deleteAddress(ctx context.Context, tx *sql.Tx, shopID, userID, id int64) error {
	var wasDefault bool
	err := tx.QueryRowContext(ctx, `DELETE FROM addresses WHERE shop_id = $1 AND user_id = $2 AND id = $3 RETURNING is_default`,
		shopID, userID, id).Scan(&wasDefault)
	if err != nil || !wasDefault {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE addresses SET is_default = true WHERE id = (SELECT id FROM addresses
		WHERE shop_id = $1 AND user_id = $2 ORDER BY created_at DESC, id DESC LIMIT 1) AND shop_id = $1 AND user_id = $2`, shopID, userID)
	return err
}

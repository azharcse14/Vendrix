package review

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"

	"vendrix/backend/internal/audit"
	"vendrix/backend/internal/db"
	"vendrix/backend/internal/httpx"
)

// AdminRoutes: moderation, shudhu owner/admin (11.2, 11.9). Delete ba reply nai.
func (h *Handlers) AdminRoutes(mux *http.ServeMux, staff httpx.Middleware) {
	admin := func(f http.HandlerFunc) http.Handler { return staff(httpx.RequireRole("owner", "admin")(f)) }
	mux.Handle("GET /api/admin/reviews", admin(h.adminList))
	mux.Handle("PATCH /api/admin/reviews/{id}", admin(h.moderate))
}

// adminList: GET /api/admin/reviews?hidden=0|1&rating=&page= (7.7).
func (h *Handlers) adminList(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	page, limit, ok := httpx.Page(w, r)
	if !ok {
		return
	}
	var f filter
	switch r.URL.Query().Get("hidden") {
	case "":
	case "0":
		f.hidden = sql.NullBool{Valid: true}
	case "1":
		f.hidden = sql.NullBool{Bool: true, Valid: true}
	default:
		invalid(w, r, "hidden")
		return
	}
	if s := r.URL.Query().Get("rating"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 5 {
			invalid(w, r, "rating")
			return
		}
		f.rating = sql.NullInt64{Int64: int64(n), Valid: true}
	}
	st, _ := httpx.StaffFrom(r.Context())
	items, total, err := adminRows(r.Context(), h.db, st.ShopID, f, limit, (page-1)*limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.NewPaged(items, page, limit, total))
}

// moderate: PATCH /api/admin/reviews/{id} {is_hidden} → row.
func (h *Handlers) moderate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		h.fail(w, r, ErrNotFound)
		return
	}
	var in struct {
		IsHidden *bool `json:"is_hidden"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		invalid(w, r, "body")
		return
	}
	if in.IsHidden == nil {
		invalid(w, r, "is_hidden")
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	row, err := setHidden(r.Context(), h.db, st, id, *in.IsHidden)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, row)
}

// setHidden: review row FOR UPDATE → product er rating → audit, ek tx e (8.14 item 10). Ekoi value no-op.
func setHidden(ctx context.Context, d *sql.DB, st httpx.Staff, id int64, hidden bool) (row json.RawMessage, err error) {
	err = db.InTx(ctx, d, func(tx *sql.Tx) error {
		productID, rating, was, err := lockByID(ctx, tx, st.ShopID, id)
		if err != nil {
			return err
		}
		if was != hidden {
			if err := updateHidden(ctx, tx, st.ShopID, id, hidden); err != nil {
				return err
			}
			action, sum, count := "review.unhide", rating, 1
			if hidden {
				action, sum, count = "review.hide", -rating, -1
			}
			if err := addRating(ctx, tx, st.ShopID, productID, sum, count); err != nil {
				return err
			}
			// naam ba comment audit e na (11.9 item 2)
			if err := audit.Log(ctx, tx, audit.Entry{ShopID: st.ShopID, StaffID: st.ID, Action: action, EntityType: "review",
				EntityID: id, Before: isHidden(was), After: isHidden(hidden), IP: httpx.IP(ctx)}); err != nil {
				return err
			}
		}
		rows, _, err := adminRows(ctx, tx, st.ShopID, filter{id: sql.NullInt64{Int64: id, Valid: true}}, 1, 0)
		if err == nil {
			row = rows[0] // upore lock kora row
		}
		return err
	})
	return row, err
}

func isHidden(v bool) json.RawMessage {
	return json.RawMessage(`{"is_hidden":` + strconv.FormatBool(v) + `}`)
}

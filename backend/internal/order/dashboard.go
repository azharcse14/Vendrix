package order

import (
	"context"
	"database/sql"
	"net/http"

	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/inventory"
)

// Dashboard (11.7 item 13 viii, v1.46): shudhu count; list order list tab ar /inventory/variants?low=1 e.
type Dashboard struct {
	Date         string `json:"date"`
	Orders       int64  `json:"orders"`
	Sales        int64  `json:"sales"`
	Pending      int64  `json:"pending"`
	ToPack       int64  `json:"to_pack"`
	LowStock     int64  `json:"low_stock"`
	Expiring     int64  `json:"expiring"`
	DeadlineSoon int64  `json:"deadline_soon"`
	// 11.10 item 8: vendor role e shob shomoy 0
	ComplaintsDue  int64 `json:"complaints_due"`
	RefundsOverdue int64 `json:"refunds_overdue"`
	PrepaidLate    int64 `json:"prepaid_late"`
	PrivacyPending int64 `json:"privacy_pending"`
}

// AdminDashboard: GET /api/admin/dashboard (shob role, vendor nijer).
func (h *Handlers) AdminDashboard(w http.ResponseWriter, r *http.Request) {
	st, _ := httpx.StaffFrom(r.Context())
	d, err := LoadDashboard(r.Context(), h.db, st.ShopID, scope(ByStaff(st)))
	if err != nil {
		h.adminError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, d)
}

// LoadDashboard: "aj" shop er timezone e (Rule 5). vendor 0 = shob, > 0 nijer fulfillment/variant, -1 = kichu na.
// orders/sales aj placed, cancelled bad; sales e online unpaid na (bikri hoyni), vendor e nijer fulfillment er
// total. pending = COD pending (confirm er opekkhay tab), to_pack = pick list er moto, deadline = order list tab
// er moto, low stock ar expiring inventory.AlertCounts (alert.inventory er sathe ek), complaint/refund/prepaid
// er shorto shudhu Due te (alert job er sathe ek).
func LoadDashboard(ctx context.Context, d *sql.DB, shopID, vendor int64) (Dashboard, error) {
	var x Dashboard
	err := d.QueryRowContext(ctx, `WITH sh AS (SELECT timezone tz, (now() AT TIME ZONE timezone)::date d FROM shops WHERE id = $1),
		day AS (SELECT d::timestamp AT TIME ZONE tz lo, (d + 1)::timestamp AT TIME ZONE tz hi FROM sh),
		mine AS (SELECT o.* FROM orders o WHERE o.shop_id = $1 AND ($2::bigint = 0 OR EXISTS (SELECT 1 FROM order_fulfillments f
			WHERE f.shop_id = o.shop_id AND f.order_id = o.id AND f.vendor_id = $2))),
		today AS (SELECT m.* FROM mine m, day WHERE m.placed_at >= day.lo AND m.placed_at < day.hi AND m.status <> 'cancelled')
		SELECT to_char((SELECT d FROM sh), 'YYYY-MM-DD'),
		(SELECT count(*) FROM today),
		(SELECT coalesce(sum(CASE WHEN $2::bigint = 0 THEN t.total ELSE (SELECT coalesce(sum(f.total), 0) FROM order_fulfillments f
			WHERE f.shop_id = t.shop_id AND f.order_id = t.id AND f.vendor_id = $2 AND f.status <> 'cancelled') END), 0)::bigint
			FROM today t WHERE t.payment_method = 'cod' OR t.payment_status IN ('paid', 'partially_refunded', 'refunded')),
		(SELECT count(*) FROM mine WHERE status = 'pending' AND payment_method = 'cod'),
		(SELECT count(*) FROM order_fulfillments f JOIN orders o ON o.shop_id = f.shop_id AND o.id = f.order_id
			WHERE f.shop_id = $1 AND ($2::bigint = 0 OR f.vendor_id = $2) AND f.status = 'open' AND o.status = 'confirmed'),
		(SELECT count(*) FROM mine WHERE delivery_deadline < now() + interval '24 hours'
			AND display_status NOT IN ('delivered', 'returned', 'cancelled')),
		(SELECT count(*) FROM privacy_requests WHERE shop_id = $1 AND $2::bigint = 0 AND status = 'pending')`, shopID, vendor).Scan(
		&x.Date, &x.Orders, &x.Sales, &x.Pending, &x.ToPack, &x.DeadlineSoon, &x.PrivacyPending)
	if err != nil {
		return x, err
	}
	if x.LowStock, x.Expiring, err = inventory.AlertCounts(ctx, d, shopID, vendor); err != nil || vendor != 0 {
		return x, err // vendor != 0: Due(0) shob shop, tai vendor er jonno daka-i na
	}
	// ponytail: item gulo ene gona; hajar hajar due item hole Due er SQL e count.
	due, err := Due(ctx, d, shopID)
	for _, it := range due {
		switch it.Kind {
		case DueComplaint:
			x.ComplaintsDue++
		case DueRefund:
			x.RefundsOverdue++
		case DuePrepaid:
			x.PrepaidLate++
		}
	}
	return x, err
}

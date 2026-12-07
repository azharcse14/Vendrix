package order

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"

	"vendrix/backend/internal/alert"
	"vendrix/backend/internal/jobs"
)

// Due er Kind (8.15 item 5). ID: delivery ar prepaid e order, refund_due e refund, complaint_due e complaint.
const (
	DueDelivery  = "delivery"
	DuePrepaid   = "prepaid_late"
	DueRefund    = "refund_due"
	DueComplaint = "complaint_due"
)

// DueItem: deadline kache ba par ekta jinish. Number = order number (complaint e khali), Day = shop er aj.
type DueItem struct {
	Kind        string
	ShopID, ID  int64
	Number, Day string
}

// Due: alert er shorto shudhu ekhane; alert job ar dashboard er count (11.10 item 8) duitai eta diye.
// shopID 0 = shob shop (Rule 3 er chhar: shudhu scheduler; protiti item nijer ShopID niye jay).
func Due(ctx context.Context, d *sql.DB, shopID int64) ([]DueItem, error) {
	rows, err := d.QueryContext(ctx, `SELECT x.kind, x.shop_id, x.id, x.number, to_char((now() AT TIME ZONE s.timezone)::date, 'YYYY-MM-DD')
		FROM (
			SELECT 'delivery' kind, o.shop_id, o.id, o.order_number number FROM orders o
			WHERE o.status = 'confirmed' AND o.display_status NOT IN ('delivered', 'returned', 'cancelled')
				AND o.delivery_deadline < now() + interval '24 hours'
			UNION ALL
			SELECT 'prepaid_late', o.shop_id, o.id, o.order_number FROM orders o
			WHERE o.payment_method <> 'cod' AND o.status <> 'cancelled'
				AND (SELECT min(p.created_at) FROM payments p WHERE p.shop_id = o.shop_id AND p.order_id = o.id
					AND p.status = 'succeeded') < now() - interval '36 hours'
				AND EXISTS (SELECT 1 FROM order_fulfillments f WHERE f.shop_id = o.shop_id AND f.order_id = o.id
					AND f.status IN ('open', 'packed'))
			UNION ALL
			SELECT 'refund_due', r.shop_id, r.id, o.order_number FROM refunds r
			JOIN orders o ON o.shop_id = r.shop_id AND o.id = r.order_id
			WHERE r.status = 'pending' AND r.created_at < now() - interval '48 hours'
			UNION ALL
			SELECT 'complaint_due', c.shop_id, c.id, '' FROM complaints c
			WHERE c.status <> 'resolved' AND c.due_at < now() + interval '12 hours'
		) x JOIN shops s ON s.id = x.shop_id
		WHERE $1::bigint = 0 OR x.shop_id = $1
		ORDER BY x.shop_id, x.kind, x.id`, shopID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DueItem
	for rows.Next() {
		var it DueItem
		if err := rows.Scan(&it.Kind, &it.ShopID, &it.ID, &it.Number, &it.Day); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// dueJob: kon item kon job e (8.17). delivery ar prepaid ek job, tai ek order e dine ek alert.
var dueJob = map[string]string{
	DueDelivery: "alert.delivery_deadline", DuePrepaid: "alert.delivery_deadline",
	DueRefund: "alert.refund_due", DueComplaint: "alert.complaint_due",
}

type duePayload struct {
	Reason string `json:"reason"`
	ID     int64  `json:"id"`
	Number string `json:"number,omitempty"`
}

// ScheduleDeadlineAlerts (Worker.Recurring): protiti due item e ek job; dedupe_key e shop, item ar shop er
// tarikh, tai protiti slot e dakleo dine ekbar.
// ponytail: 5 minute er slot e due item protiti ta insert chesta; item hajar hole ghontay ekbar ba bulk insert.
func ScheduleDeadlineAlerts(ctx context.Context, d *sql.DB) error {
	items, err := Due(ctx, d, 0)
	if err != nil {
		return err
	}
	for _, it := range items {
		kind := dueJob[it.Kind]
		if err := jobs.Enqueue(ctx, d, jobs.New{ShopID: it.ShopID, Kind: kind,
			Payload:   duePayload{it.Kind, it.ID, it.Number},
			DedupeKey: fmt.Sprintf("%s:%d:%d:%s", kind, it.ShopID, it.ID, it.Day)}); err != nil {
			return err
		}
	}
	return nil
}

// DeadlineAlertJobs: log ar webhook; text e shudhu shop id, record id, order number (12.2).
func DeadlineAlertJobs(log *slog.Logger, hook *alert.Webhook) map[string]jobs.Handler {
	h := func(ctx context.Context, j jobs.Job) error {
		var p duePayload
		if err := json.Unmarshal(j.Payload, &p); err != nil {
			return err
		}
		var text string
		switch p.Reason {
		case DueDelivery:
			text = fmt.Sprintf("delivery deadline: order %s (id %d, shop %d)", p.Number, p.ID, j.ShopID)
		case DuePrepaid:
			text = fmt.Sprintf("prepaid ship hoyni: order %s (id %d, shop %d)", p.Number, p.ID, j.ShopID)
		case DueRefund:
			text = fmt.Sprintf("refund due: refund %d, order %s (shop %d)", p.ID, p.Number, j.ShopID)
		case DueComplaint:
			text = fmt.Sprintf("complaint due: complaint %d (shop %d)", p.ID, j.ShopID)
		default:
			return fmt.Errorf("%s: ochena reason %q", j.Kind, p.Reason)
		}
		log.WarnContext(ctx, j.Kind, "shop_id", j.ShopID, "reason", p.Reason, "id", p.ID, "order_number", p.Number)
		return hook.Send(ctx, text)
	}
	return map[string]jobs.Handler{"alert.delivery_deadline": h, "alert.refund_due": h, "alert.complaint_due": h}
}

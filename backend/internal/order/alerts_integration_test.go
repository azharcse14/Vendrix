package order_test

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"vendrix/backend/internal/alert/alerttest"
	"vendrix/backend/internal/jobs"
	"vendrix/backend/internal/order"
)

// TestDeadlineAlertIntegration (8.15 item 5, 8.17, 11.10 item 8): delivery 24h, prepaid 36h, refund 48h, complaint
// 12h er shimar duipashe; item onujayi shop er dine ek alert (duibar schedule e ek job, delivery ar prepaid duitai
// hole o order e ekta); Due shop dhore alada; webhook ar log e shudhu id, order number, shop id (PII na).
func TestDeadlineAlertIntegration(t *testing.T) {
	f := newCheckout(t)
	f.exec(`UPDATE shops SET timezone = 'Pacific/Kiritimati' WHERE id = $1`, f.shop)
	v := f.variant("v", 10000, 50)
	seed := func(method, pay, status, fst string) int64 {
		o, _ := f.seedOrder(method, pay, status, seedF{vendor: f.vnd, status: fst, items: [][2]int64{{v, 1}}})
		return o
	}
	deadline := func(oid int64, in string) {
		f.exec(`UPDATE orders SET delivery_deadline = now() + $2::interval WHERE id = $1`, oid, in)
	}
	paidAgo := func(oid int64, ago string) {
		f.exec(`UPDATE payments SET created_at = now() - $2::interval WHERE order_id = $1`, oid, ago)
	}
	var want []string
	expect := func(kind string, id int64) { want = append(want, fmt.Sprintf("%s:%d", kind, id)) }

	soon := seed("cod", "unpaid", "confirmed", "open")
	deadline(soon, "23 hours")
	expect("delivery", soon)
	late := seed("cod", "unpaid", "confirmed", "shipped")
	deadline(late, "-1 day")
	expect("delivery", late)
	deadline(seed("cod", "unpaid", "confirmed", "open"), "25 hours")
	deadline(seed("cod", "unpaid", "confirmed", "delivered"), "-1 day")
	deadline(seed("cod", "unpaid", "confirmed", "returned"), "-1 day")
	deadline(seed("cod", "unpaid", "cancelled", "cancelled"), "-1 day")
	deadline(seed("cod", "unpaid", "pending", "open"), "-1 day") // confirm hoyni

	for _, st := range []string{"open", "packed"} {
		o := seed("sslcommerz", "paid", "confirmed", st)
		paidAgo(o, "37 hours")
		expect("prepaid_late", o)
	}
	paidAgo(seed("sslcommerz", "paid", "confirmed", "open"), "35 hours")
	paidAgo(seed("sslcommerz", "paid", "confirmed", "shipped"), "37 hours")
	paidAgo(seed("sslcommerz", "paid", "cancelled", "cancelled"), "37 hours")
	failed := seed("sslcommerz", "paid", "confirmed", "open") // purono fail payment gona na
	f.exec(`INSERT INTO payments (shop_id, order_id, provider, tran_id, amount, status, created_at)
		VALUES ($1, $2, 'sslcommerz', 'failed-old', 10000, 'failed', now() - interval '40 hours')`, f.shop, failed)
	// delivery ar prepaid duitai
	both := seed("sslcommerz", "paid", "confirmed", "open")
	paidAgo(both, "37 hours")
	deadline(both, "1 hour")
	expect("delivery", both)
	expect("prepaid_late", both)

	refund := func(status, ago string) int64 {
		return f.id(`INSERT INTO refunds (shop_id, order_id, amount, method, reason, status, created_at)
			VALUES ($1, $2, 100, 'cash', 'secret reason', $3, now() - $4::interval) RETURNING id`, f.shop, soon, status, ago)
	}
	r := refund("pending", "49 hours")
	expect("refund_due", r)
	refund("pending", "47 hours")
	refund("done", "49 hours")

	complaintAt := func(shopID int64, status, due string) int64 {
		return f.id(`INSERT INTO complaints (shop_id, name, phone, message, status, due_at)
			VALUES ($1, 'Karim', '+8801711000123', 'secret message', $2, now() + $3::interval) RETURNING id`, shopID, status, due)
	}
	c1, c2 := complaintAt(f.shop, "open", "11 hours"), complaintAt(f.shop, "in_progress", "-1 day")
	expect("complaint_due", c1)
	expect("complaint_due", c2)
	complaintAt(f.shop, "open", "13 hours")
	complaintAt(f.shop, "resolved", "-1 day")
	shopB := f.id(`SELECT id FROM shops WHERE slug = 'b'`)
	cb := complaintAt(shopB, "open", "1 hour")

	keys := func(shopID int64) []string {
		items, err := order.Due(f.ctx, f.d, shopID)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range items {
			if it.ShopID != shopID {
				t.Errorf("shop %d er list e shop %d", shopID, it.ShopID)
			}
			out = append(out, fmt.Sprintf("%s:%d", it.Kind, it.ID))
		}
		slices.Sort(out)
		return out
	}
	slices.Sort(want)
	if got := keys(f.shop); !slices.Equal(got, want) {
		t.Errorf("due:\n %v\nchai:\n %v", got, want)
	}
	if got := keys(shopB); !slices.Equal(got, []string{fmt.Sprintf("complaint_due:%d", cb)}) {
		t.Errorf("shop b due: %v", got)
	}

	for range 2 {
		if err := order.ScheduleDeadlineAlerts(f.ctx, f.d); err != nil {
			t.Fatal(err)
		}
	}
	day := f.str(`SELECT to_char((now() AT TIME ZONE 'Pacific/Kiritimati')::date, 'YYYY-MM-DD')`)
	// delivery: soon, late, both; prepaid: open, packed (both agei) = 5; refund 1; complaint 2 + shop b 1
	for kind, n := range map[string]int64{"alert.delivery_deadline": 5, "alert.refund_due": 1, "alert.complaint_due": 3} {
		if got := f.id(`SELECT count(*) FROM jobs WHERE kind = $1`, kind); got != n {
			t.Errorf("%s job %d, chai %d", kind, got, n)
		}
	}
	if k := fmt.Sprintf("alert.delivery_deadline:%d:%d:%s", f.shop, soon, day); f.id(`SELECT count(*) FROM jobs WHERE dedupe_key = $1`, k) != 1 {
		t.Errorf("dedupe_key %q nai", k)
	}

	// shudhu alert job chalao (order er onno job o queue te thakte pare)
	f.exec(`DELETE FROM jobs WHERE kind NOT LIKE 'alert.%'`)
	hook, got := alerttest.New(t)
	logs := &logHook{}
	w := jobs.NewWorker(f.d, slog.New(logs), order.DeadlineAlertJobs(slog.New(logs), hook))
	for range 2 {
		if _, err := w.RunOnce(f.ctx); err != nil {
			t.Fatal(err)
		}
	}
	var texts []string
	for range 9 {
		texts = append(texts, got.Next(t))
	}
	got.None(t)
	all := strings.Join(texts, "\n")
	num := f.str(`SELECT order_number FROM orders WHERE id = $1`, soon)
	for _, s := range []string{
		fmt.Sprintf("[local] delivery deadline: order %s (id %d, shop %d)", num, soon, f.shop),
		fmt.Sprintf("[local] refund due: refund %d, order %s (shop %d)", r, num, f.shop),
		fmt.Sprintf("[local] complaint due: complaint %d (shop %d)", cb, shopB),
	} {
		if !slices.Contains(texts, s) {
			t.Errorf("text %q nai:\n%s", s, all)
		}
	}
	if !strings.Contains(all, "prepaid ship hoyni: order ") {
		t.Errorf("prepaid er alert nai:\n%s", all)
	}
	for _, pii := range []string{"Karim", "+880", "secret"} {
		if strings.Contains(all, pii) {
			t.Errorf("PII %q alert e:\n%s", pii, all)
		}
	}
}

package payment

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"vendrix/backend/internal/alert/alerttest"
	"vendrix/backend/internal/jobs"
)

func (f *payFx) reconcile() {
	f.t.Helper()
	if err := f.svc.JobHandlers()["payment.reconcile"](context.Background(), jobs.Job{Kind: "payment.reconcile"}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *payFx) autoCancel(orderID int64) error {
	payload, _ := json.Marshal(map[string]int64{"order_id": orderID})
	return f.svc.JobHandlers()["order.auto_cancel_unpaid"](context.Background(),
		jobs.Job{ShopID: f.shop, Kind: "order.auto_cancel_unpaid", Payload: payload})
}

// due: ei order er payment row age old purono, reconcile er shomoy hoyeche.
func (f *payFx) due(orderID int64, age string) {
	f.t.Helper()
	f.exec(`UPDATE payments SET created_at = now() - $2::interval, reconcile_after = now() - interval '1 second'
		WHERE order_id = $1`, orderID, age)
}

// next: reconcile_after - created_at (minute), "NULL", ba call fail er "now+<minute>".
func (f *payFx) next(orderID int64) string {
	f.t.Helper()
	return f.str(`SELECT CASE WHEN reconcile_after IS NULL THEN 'NULL'
		ELSE round(extract(epoch FROM reconcile_after - created_at) / 60)::text END FROM payments WHERE order_id = $1`, orderID)
}

// TestReconcilePaysIntegration (14.2 test 6g; 8.9 "Reconcile"): IPN na ashle Query er VALID attempt validation diye
// paid; alert; shomoy na hole call na.
func TestReconcilePaysIntegration(t *testing.T) {
	f := newPayFx(t)
	hook, got := alerttest.New(t)
	f.svc.Alert = hook
	rice := f.variant("rice", 50000)
	_, id := f.online(rice)
	_, later := f.online(rice)
	tran := f.tran(id)
	f.gateway(tran, "failed", "status", "FAILED")
	f.gateway(tran, "v1")
	f.attempts[tran] = []string{"failed", "v1"}
	f.due(id, "16 minutes")
	f.reconcile()
	f.want("reconcile", id, "confirmed|paid|confirmed ; succeeded ; - ; 1")
	if !slices.Equal(f.queried, []string{tran}) || !slices.Equal(f.asked, []string{"v1"}) {
		t.Errorf("query %v, validate %v", f.queried, f.asked)
	}
	f.want("shomoy hoyni", later, untouched)
	text := got.Next(t)
	if !strings.Contains(text, "IPN chhara") || !strings.Contains(text, "shop "+strconv.FormatInt(f.shop, 10)) {
		t.Errorf("alert: %q", text)
	}
	got.None(t)
	f.reconcile() // succeeded: reconcile_after NULL
	if len(f.queried) != 1 {
		t.Errorf("abar query: %v", f.queried)
	}
}

// TestReconcileOldTabIntegration (14.2 test 6h): /pay retry te local cancelled hoya purono payment o reconcile dhore.
func TestReconcileOldTabIntegration(t *testing.T) {
	f := newPayFx(t)
	token, id := f.online(f.variant("rice", 50000))
	old := f.tran(id)
	if rec := f.do("POST", "a.com", "/api/orders/"+token+"/pay", "", "", nil); rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	f.gateway(old, "v1")
	f.attempts[old] = []string{"v1"}
	f.due(id, "16 minutes")
	f.reconcile()
	f.want("purono tab", id, "confirmed|paid|confirmed ; succeeded,initiated ; - ; 1")
}

// TestReconcileScheduleIntegration (8.9 "Reconcile", 13.8): success na hole 15m, 1h, 6h, 24h er porer dhap, tarpor
// NULL; call fail e 1 ghonta por (NULL na); mismatch NULL-i thake; 30 minute er purono initiated alert (ekbar);
// ek run e purono age 20; job 10 minute e ekta.
func TestReconcileScheduleIntegration(t *testing.T) {
	f := newPayFx(t)
	hook, got := alerttest.New(t)
	f.svc.Alert = hook
	rice := f.variant("rice", 50000)
	_, id := f.online(rice)
	f.due(id, "16 minutes")
	f.reconcile()
	got.None(t) // 30 minute er kom
	if f.next(id) != "60" {
		t.Errorf("16m er por: %s", f.next(id))
	}
	for _, c := range []struct{ age, next string }{{"61 minutes", "360"}, {"7 hours", "1440"}, {"25 hours", "NULL"}} {
		f.due(id, c.age)
		f.reconcile()
		if f.next(id) != c.next {
			t.Errorf("%s: %s, chai %s", c.age, f.next(id), c.next)
		}
	}
	f.want("unpaid", id, untouched)
	if text := got.Next(t); !strings.Contains(text, "initiated") {
		t.Errorf("alert: %q", text)
	}
	got.None(t) // ek payment e ekbar

	inAnHour := func(name string) {
		t.Helper()
		if f.str(`SELECT reconcile_after BETWEEN now() + interval '59 minutes' AND now() + interval '61 minutes'
			FROM payments WHERE order_id = $1`, id) != "true" {
			t.Errorf("%s: %s", name, f.next(id))
		}
	}
	f.due(id, "25 hours")
	f.down = true
	f.reconcile()
	f.down = false
	inAnHour("gateway down")
	f.due(id, "25 hours")
	f.svc.Env = "production"
	f.reconcile()
	f.svc.Env = "local"
	inAnHour("credential")
	// Query VALID bole kintu Validation call fail
	tran := f.tran(id)
	f.gateway(tran, "v1")
	f.attempts[tran] = []string{"v1"}
	f.onQuery = func(string) { f.mu.Lock(); defer f.mu.Unlock(); f.down = true } // porer call (Validation) 500
	f.due(id, "25 hours")
	f.reconcile()
	f.onQuery, f.down = nil, false
	inAnHour("validation fail")
	f.want("validation fail", id, untouched)
	// mismatch: failed ar reconcile_after NULL-i thake
	f.gateway(tran, "v1", "amount", "1.00")
	f.due(id, "16 minutes")
	f.reconcile()
	f.want("mismatch", id, "pending|pending|pending ; failed ; - ; 0")
	if f.next(id) != "NULL" {
		t.Errorf("mismatch: %s", f.next(id))
	}

	// 21 due: ek run e 20, shobcheye purono age
	_, id = f.online(rice)
	f.exec(`UPDATE payments SET reconcile_after = NULL`)
	f.exec(`INSERT INTO payments (shop_id, order_id, provider, tran_id, amount, reconcile_after)
		SELECT shop_id, order_id, provider, 'bulk-' || n, amount, now() - make_interval(mins => n)
		FROM payments, generate_series(1, 21) n WHERE order_id = $1`, id)
	f.queried = nil
	f.reconcile()
	if len(f.queried) != 20 || f.queried[0] != "bulk-21" || slices.Contains(f.queried, "bulk-1") {
		t.Errorf("shima/kram: %d %v", len(f.queried), f.queried)
	}

	for range 2 {
		if err := ScheduleReconcile(context.Background(), f.d); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.str(`SELECT concat_ws('|', count(*), bool_and(shop_id IS NULL),
		bool_and(dedupe_key LIKE 'payment.reconcile:%')) FROM jobs WHERE kind = 'payment.reconcile'`); got != "1|t|t" && got != "2|t|t" {
		t.Errorf("job: %s", got) // 2: duita call er majhe 10 minute er shima
	}
}

// TestAutoCancelUnpaidIntegration (8.9 "Unpaid auto-cancel"; 14.2 test 26): age reconcile, tarpor cancel (fulfillment,
// stock, coupon ferot); paid, risk hold, COD te kichu na; gateway fail e retry, 2 ghontar purono hole cancel.
func TestAutoCancelUnpaidIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	f.exec(`INSERT INTO coupons (shop_id, code, kind, value, usage_limit) VALUES ($1, 'TEN', 'fixed', 1000, 10)`, f.shop)
	b := body(orderOpt{method: "sslcommerz", area: "Dhanmondi", phone: "01711000050", total: 55000})
	b["coupon_code"] = "TEN"
	p := f.decode(f.do("POST", "a.com", "/api/orders", f.cart(rice), "k-coupon-000000000000000000", b), http.StatusCreated)
	id := f.id(`SELECT id FROM orders WHERE public_token = $1`, p.Token)
	state := func() string {
		return f.str(`SELECT concat_ws('|', o.status, o.cancel_reason,
			(SELECT count(*) FROM order_fulfillments WHERE order_id = o.id AND status IN ('open', 'packed')),
			(SELECT stock FROM product_variants WHERE id = $2), (SELECT used_count FROM coupons))
			FROM orders o WHERE o.id = $1`, id, rice)
	}
	if got := state(); got != "pending|1|99|1" {
		t.Fatalf("age: %s", got)
	}
	for range 2 { // idempotent
		if err := f.autoCancel(id); err != nil {
			t.Fatal(err)
		}
	}
	if got := state(); got != "cancelled|auto_cancel_unpaid|0|100|0" {
		t.Errorf("cancel: %s", got)
	}
	if len(f.queried) != 1 {
		t.Errorf("query %v", f.queried)
	}

	// IPN na asha paid: cancel na
	_, id = f.online(rice)
	tran := f.tran(id)
	f.gateway(tran, "v1")
	f.attempts[tran] = []string{"v1"}
	if err := f.autoCancel(id); err != nil {
		t.Fatal(err)
	}
	f.want("reconcile e paid", id, "confirmed|paid|confirmed ; succeeded ; - ; 1")

	// Query er majhe IPN ashe: lock er por abar dekha
	_, id = f.online(rice)
	tran = f.tran(id)
	f.gateway(tran, "v2")
	f.onQuery = func(string) {
		if ok, err := f.ipn(tran, "v2"); !ok || err != nil {
			t.Errorf("ipn: %v %v", ok, err)
		}
	}
	if err := f.autoCancel(id); err != nil {
		t.Fatal(err)
	}
	f.onQuery = nil
	f.want("majhe IPN", id, "confirmed|paid|confirmed ; succeeded ; - ; 1")

	// risk hold (paid + pending): chhobe na, query o na
	_, id = f.online(rice)
	f.paid(f.tran(id), "k1", "risk_level", "1")
	n := len(f.queried)
	if err := f.autoCancel(id); err != nil {
		t.Fatal(err)
	}
	f.want("risk hold", id, "pending|paid|pending ; succeeded ; - ; 1")
	// COD: kichu na
	cod := f.decode(f.do("POST", "a.com", "/api/orders", f.cart(rice), "k-cod-00000000000000000000",
		body(orderOpt{method: "cod", area: "Dhanmondi", phone: "01711000051", total: 56000})), http.StatusCreated)
	codID := f.id(`SELECT id FROM orders WHERE public_token = $1`, cod.Token)
	before := f.str(`SELECT status FROM orders WHERE id = $1`, codID) // risk onujayi pending ba confirmed
	if err := f.autoCancel(codID); err != nil || f.str(`SELECT status FROM orders WHERE id = $1`, codID) != before || before == "cancelled" || len(f.queried) != n {
		t.Errorf("COD: %v, query %d", err, len(f.queried)-n)
	}

	// gateway fail: notun order e error (job retry), 2 ghontar purono hole cancel
	_, id = f.online(rice)
	f.down = true
	if err := f.autoCancel(id); err == nil || strings.Contains(err.Error(), "pw-marker") {
		t.Errorf("fail: %v", err)
	}
	f.want("retry", id, untouched)
	f.exec(`UPDATE orders SET placed_at = now() - interval '121 minutes' WHERE id = $1`, id)
	if err := f.autoCancel(id); err != nil {
		t.Fatal(err)
	}
	f.want("2 ghonta", id, "cancelled|pending|cancelled ; initiated ; - ; 0")
}

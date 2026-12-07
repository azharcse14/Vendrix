package payment

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"vendrix/backend/internal/db"
	"vendrix/backend/internal/jobs"
	"vendrix/backend/internal/order"
)

// validation: fake Validation API. down hole 500.
func (f *payFx) validation(w http.ResponseWriter, valID string) {
	f.mu.Lock()
	f.asked = append(f.asked, valID)
	hook, down := f.onValidate, f.down
	f.mu.Unlock()
	if hook != nil {
		hook(valID)
	}
	if down {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	f.mu.Lock()
	res := f.valid[valID]
	f.mu.Unlock()
	if res == nil {
		res = map[string]string{"status": "INVALID_TRANSACTION"}
	}
	json.NewEncoder(w).Encode(res)
}

// query: fake Transaction Query API; attempts e deoa val_id er uttor gulo element.
func (f *payFx) query(w http.ResponseWriter, tranID string) {
	f.mu.Lock()
	f.queried = append(f.queried, tranID)
	hook, down := f.onQuery, f.down
	f.mu.Unlock()
	if hook != nil {
		hook(tranID)
	}
	if down {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	element := []map[string]string{}
	for _, v := range f.attempts[tranID] {
		element = append(element, f.valid[v])
	}
	json.NewEncoder(w).Encode(map[string]any{"APIConnect": "DONE", "element": element})
}

func (f *payFx) tran(orderID int64) string {
	f.t.Helper()
	return f.str(`SELECT tran_id FROM payments WHERE order_id = $1 ORDER BY id DESC LIMIT 1`, orderID)
}

// gateway: tran er jonno valID te VALID uttor (amount payment row er); kv diye field bodol.
func (f *payFx) gateway(tran, valID string, kv ...string) {
	f.t.Helper()
	var amount int64
	if err := f.d.QueryRow(`SELECT amount FROM payments WHERE tran_id = $1`, tran).Scan(&amount); err != nil {
		f.t.Fatal(err)
	}
	res := map[string]string{"status": "VALID", "tran_id": tran, "val_id": valID, "bank_tran_id": "BANK-" + valID,
		"amount": Amount(amount), "store_amount": "546.00", "currency": "BDT", "currency_type": "BDT",
		"currency_amount": Amount(amount), "risk_level": "0", "risk_title": "Safe", "card_type": "VISA",
		"tran_date": "2026-12-07 10:00:00", "card_no": "432149XXXXXX0667", "cus_phone": "01800000000"}
	for i := 0; i < len(kv); i += 2 {
		res[kv[i]] = kv[i+1]
	}
	f.mu.Lock()
	f.valid[valID] = res
	f.mu.Unlock()
}

// ipn: gateway er form (status VALID) diye validation.
func (f *payFx) ipn(tran, valID string) (bool, error) {
	return f.svc.Validate(context.Background(), tran, "VALID", valID)
}

func (f *payFx) paid(tran, valID string, kv ...string) {
	f.t.Helper()
	f.gateway(tran, valID, kv...)
	if ok, err := f.ipn(tran, valID); !ok || err != nil {
		f.t.Fatalf("validate %s: %v %v", valID, ok, err)
	}
}

// state: order status|payment_status|display_status ; payment status gulo ; refund kind:status:amount:payment-er-kromik ; sms.paid job.
func (f *payFx) state(orderID int64) string {
	f.t.Helper()
	return f.str(`SELECT concat_ws(' ; ',
		(SELECT concat_ws('|', status, payment_status, display_status) FROM orders WHERE id = $1),
		(SELECT string_agg(status, ',' ORDER BY id) FROM payments WHERE order_id = $1),
		coalesce((SELECT string_agg(concat_ws(':', r.kind, r.status, r.amount, (SELECT count(*) FROM payments p
			WHERE p.order_id = $1 AND p.id <= r.payment_id)), ',' ORDER BY r.id) FROM refunds r WHERE r.order_id = $1), '-'),
		(SELECT count(*) FROM jobs WHERE kind = 'sms.paid' AND (payload->>'order_id')::bigint = $1))`, orderID)
}

func (f *payFx) want(name string, orderID int64, want string) {
	f.t.Helper()
	if got := f.state(orderID); got != want {
		f.t.Errorf("%s: %s, chai %s", name, got, want)
	}
}

func (f *payFx) transition(orderID int64, to order.Status, by order.Actor) error {
	return db.InTx(context.Background(), f.d, func(tx *sql.Tx) error {
		return order.TransitionOrder(context.Background(), tx, f.shop, orderID, to, order.By{Actor: by}, "test")
	})
}

const untouched = "pending|pending|pending ; initiated ; - ; 0"

// TestIPNPaidIntegration (8.9 "Validation" 3, 5): payment er field ar raw whitelist, order paid + confirmed
// (system), sms.paid; gateway call er shomoy kono row lock nai.
func TestIPNPaidIntegration(t *testing.T) {
	f := newPayFx(t)
	token, id := f.online(f.variant("rice", 50000))
	tran := f.tran(id)
	f.onValidate = func(string) {
		var n int64
		if err := f.d.QueryRow(`SELECT o.id FROM orders o JOIN payments p ON p.order_id = o.id WHERE o.id = $1
			FOR UPDATE OF o, p NOWAIT`, id).Scan(&n); err != nil {
			t.Errorf("Validation er shomoy: %v", err)
		}
	}
	f.paid(tran, "v1")
	f.onValidate = nil
	f.want("paid", id, "confirmed|paid|confirmed ; succeeded ; - ; 1")
	if got := f.str(`SELECT concat_ws('|', val_id, bank_tran_id, risk_level, store_amount, reconcile_after IS NULL)
		FROM payments WHERE order_id = $1`, id); got != "v1|BANK-v1|0|54600|t" {
		t.Errorf("payment row: %s", got)
	}
	if got := f.str(`SELECT string_agg(k, ',' ORDER BY k) FROM payments, jsonb_object_keys(raw) k WHERE order_id = $1`, id); got !=
		"amount,bank_tran_id,card_type,currency,currency_amount,currency_type,risk_level,risk_title,status,store_amount,tran_date,tran_id,val_id" {
		t.Errorf("raw: %s", got)
	}
	if got := f.str(`SELECT concat_ws('|', actor_type, from_status, to_status) FROM order_status_history
		WHERE order_id = $1 ORDER BY id DESC LIMIT 1`, id); got != "system|pending|confirmed" {
		t.Errorf("history: %s", got)
	}
	var v struct {
		PaymentStatus string `json:"payment_status"`
		CanPay        bool   `json:"can_pay"`
	}
	rec := f.do("GET", "a.com", "/api/orders/"+token, "", "", nil)
	if json.Unmarshal(rec.Body.Bytes(), &v) != nil || v.PaymentStatus != "paid" || v.CanPay {
		t.Errorf("view: %s", rec.Body.String())
	}

	// sms.paid: customer_phone e, poriman shoho
	var sent []string
	h := order.JobHandlers(f.d, smsFunc(func(_ context.Context, _ int64, phone, text string) error {
		sent = append(sent, phone+" "+text)
		return nil
	}), slog.New(slog.DiscardHandler), "test-confirm-secret-0123456789ab", nil)["sms.paid"]
	var j jobs.Job
	if err := f.d.QueryRow(`SELECT id, shop_id, kind, payload FROM jobs WHERE kind = 'sms.paid'`).
		Scan(&j.ID, &j.ShopID, &j.Kind, &j.Payload); err != nil || h == nil {
		t.Fatalf("job: %v %v", err, h == nil)
	}
	if err := h(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	phone := f.str(`SELECT customer_phone FROM orders WHERE id = $1`, id)
	if len(sent) != 1 || !strings.HasPrefix(sent[0], phone+" ") || !strings.Contains(sent[0], "৳560") {
		t.Errorf("sms: %q", sent)
	}
}

type smsFunc func(context.Context, int64, string, string) error

func (s smsFunc) Send(ctx context.Context, shopID int64, phone, text string) error {
	return s(ctx, shopID, phone, text)
}

// TestIPNInvalidIntegration (14.2 test 6a; 8.9 step 1, 4): ochena tran_id ErrNotFound; VALID chhara form status ba
// khali val_id te gateway call na; gateway VALID na bolle ba onno tran_id dile kichu bodlay na (reconcile_after o).
func TestIPNInvalidIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	_, id := f.online(rice)
	_, other := f.online(rice)
	tran := f.tran(id)
	reconcile := f.str(`SELECT reconcile_after::text FROM payments WHERE order_id = $1`, id)

	if ok, err := f.ipn("nai", "v"); ok || !errors.Is(err, order.ErrNotFound) {
		t.Errorf("ochena tran_id: %v %v", ok, err)
	}
	f.gateway(tran, "good")
	for name, c := range map[string][2]string{"FAILED form": {"FAILED", "good"}, "khali status": {"", "good"}, "khali val_id": {"VALID", ""}} {
		if ok, err := f.svc.Validate(context.Background(), tran, c[0], c[1]); ok || err != nil {
			t.Errorf("%s: %v %v", name, ok, err)
		}
	}
	if len(f.asked) != 0 {
		t.Errorf("gateway call hoyeche: %v", f.asked)
	}

	f.gateway(tran, "failed", "status", "FAILED", "amount", "1.00")
	f.gateway(f.tran(other), "others") // nijer onno payment er val_id
	for _, val := range []string{"unknown", "failed", "others"} {
		if ok, err := f.ipn(tran, val); ok || err != nil {
			t.Errorf("%s: %v %v", val, ok, err)
		}
		f.want(val, id, untouched)
	}
	if len(f.asked) != 3 || f.str(`SELECT reconcile_after::text FROM payments WHERE order_id = $1`, id) != reconcile {
		t.Errorf("call %v, reconcile_after bodleche", f.asked)
	}
	f.want("onno order", other, untouched)
	if !strings.Contains(f.log.String(), "tran_id mismatch") {
		t.Errorf("tran_id mismatch er alert nai: %s", f.log.String())
	}
	// pore asol VALID ele cholbe; VALIDATED o chole
	f.paid(tran, "good", "status", "VALIDATED")
	f.want("pore VALID", id, "confirmed|paid|confirmed ; succeeded ; - ; 1")
}

// TestIPNAmountMismatchIntegration (14.2 test 6b; 8.9 step 4, v1.5): amount ba currency na mille payment failed,
// reconcile_after NULL, alert, order confirm na.
func TestIPNAmountMismatchIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	for name, kv := range map[string][]string{
		"kom":             {"amount", "559.99"},
		"beshi":           {"amount", "560.01"},
		"poisha er niche": {"amount", "560.001"},
		"currency":        {"currency", "USD"},
		"currency_type":   {"currency_type", "USD"},
		"currency_amount": {"currency_amount", "5.00"},
	} {
		_, id := f.online(rice)
		tran := f.tran(id)
		f.gateway(tran, tran, kv...)
		f.log.Reset()
		if ok, err := f.ipn(tran, tran); ok || err != nil {
			t.Errorf("%s: %v %v", name, ok, err)
		}
		f.want(name, id, "pending|pending|pending ; failed ; - ; 0")
		if f.str(`SELECT reconcile_after IS NULL FROM payments WHERE order_id = $1`, id) != "true" || !strings.Contains(f.log.String(), "amount mismatch") {
			t.Errorf("%s: reconcile_after ba alert: %s", name, f.log.String())
		}
	}
	// failed payment er por gateway thik VALID bolle sheta-i shotti (step 2)
	_, id := f.online(rice)
	f.exec(`UPDATE payments SET status = 'failed' WHERE order_id = $1`, id)
	f.paid(f.tran(id), "after-failed")
	f.want("failed theke", id, "confirmed|paid|confirmed ; succeeded ; - ; 1")
}

// TestIPNTwiceIntegration (14.2 test 6c; 8.9 step 2, 5): ekoi IPN duibar ba ekshathe → ekbar; lock er por status abar,
// succeeded kokhono failed hoy na.
func TestIPNTwiceIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	const once = "confirmed|paid|confirmed ; succeeded ; - ; 1"
	_, id := f.online(rice)
	tran := f.tran(id)
	f.paid(tran, "v1")
	calls := len(f.asked)
	if ok, err := f.ipn(tran, "v1"); ok || err != nil || len(f.asked) != calls {
		t.Errorf("duibar: %v %v, call %d", ok, err, len(f.asked)-calls)
	}
	f.want("duibar", id, once)

	// ekshathe: shobar gateway call shesh howar por apply
	_, id = f.online(rice)
	tran = f.tran(id)
	f.gateway(tran, "v2")
	const n = 8
	var gate sync.WaitGroup
	gate.Add(n)
	f.onValidate = func(string) { gate.Done(); gate.Wait() }
	var wg sync.WaitGroup
	var mu sync.Mutex
	applied := 0
	for range n {
		wg.Go(func() {
			ok, err := f.ipn(tran, "v2")
			if err != nil {
				t.Error(err)
			}
			if ok {
				mu.Lock()
				applied++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if applied != 1 {
		t.Errorf("apply %d bar", applied)
	}
	f.want("ekshathe", id, once)

	// ek IPN er gateway call er moddhe onno ta paid kore: pore asha mismatch failed korte pare na
	_, id = f.online(rice)
	tran = f.tran(id)
	f.gateway(tran, "good")
	f.gateway(tran, "bad", "amount", "1.00")
	f.onValidate = func(val string) {
		if val == "bad" {
			if ok, err := f.ipn(tran, "good"); !ok || err != nil {
				t.Errorf("bhetorer IPN: %v %v", ok, err)
			}
		}
	}
	if ok, err := f.ipn(tran, "bad"); ok || err != nil {
		t.Errorf("baire: %v %v", ok, err)
	}
	f.want("mismatch pore", id, once)
}

// TestIPNValidationTimeoutIntegration (14.2 test 6d; 8.9 step 3): timeout, 5xx ba credential fail e error (IPN 500),
// payment failed na, reconcile_after thake.
func TestIPNValidationTimeoutIntegration(t *testing.T) {
	f := newPayFx(t)
	_, id := f.online(f.variant("rice", 50000))
	tran := f.tran(id)
	f.gateway(tran, "v1")
	check := func(name string) {
		t.Helper()
		ok, err := f.ipn(tran, "v1")
		if ok || err == nil || errors.Is(err, order.ErrNotFound) || strings.Contains(err.Error(), "pw-marker") {
			t.Errorf("%s: %v %v", name, ok, err)
		}
		f.want(name, id, untouched)
		if f.str(`SELECT reconcile_after IS NOT NULL FROM payments WHERE order_id = $1`, id) != "true" {
			t.Errorf("%s: reconcile_after gelo", name)
		}
	}
	f.down = true
	check("5xx")
	f.down = false
	f.svc.Client.HTTP.Timeout = 20 * time.Millisecond
	f.onValidate = func(string) { time.Sleep(60 * time.Millisecond) }
	check("timeout")
	f.svc.Client.HTTP.Timeout, f.onValidate = 10*time.Second, nil
	f.svc.Env = "production" // sandbox credential pora jay na
	check("credential")
	f.svc.Env = "local"
	f.paid(tran, "v1")
}

// TestIPNLatePaymentIntegration (14.2 test 6e; 8.9 step 6): auto-cancel (system) ba customer cancel er por taka:
// order cancelled-i, payment_status paid, late_payment refund oi payment e, sms.paid na, alert.
func TestIPNLatePaymentIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	for _, by := range []order.Actor{order.System, order.Customer} {
		_, id := f.online(rice)
		if err := f.transition(id, order.Cancelled, by); err != nil {
			t.Fatal(err)
		}
		f.log.Reset()
		f.paid(f.tran(id), "late-"+string(by))
		f.want(string(by), id, "cancelled|paid|cancelled ; succeeded ; late_payment:pending:56000:1 ; 0")
		if !strings.Contains(f.log.String(), "late_payment") {
			t.Errorf("alert nai: %s", f.log.String())
		}
	}
}

// TestIPNDuplicateIntegration (14.2 test 6f; 8.9 step 7; 8.8 v1.66 item 2): duita success e ekta duplicate refund oi
// payment e; porer cancel er refund asol payment e, duplicate taka dhore na; cancelled order eo duplicate age dekha.
func TestIPNDuplicateIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	twoTabs := func() (int64, string, string) {
		t.Helper()
		token, id := f.online(rice)
		first := f.tran(id)
		if rec := f.do("POST", "a.com", "/api/orders/"+token+"/pay", "", "", nil); rec.Code != http.StatusOK {
			t.Fatal(rec.Body.String())
		}
		return id, first, f.tran(id)
	}
	// purono (local cancelled) tab er taka age, tarpor notun ta
	id, first, second := twoTabs()
	f.paid(first, "d1")
	f.want("purono tab", id, "confirmed|paid|confirmed ; succeeded,initiated ; - ; 1")
	f.log.Reset()
	f.paid(second, "d2")
	f.want("duplicate", id, "confirmed|paid|confirmed ; succeeded,succeeded ; duplicate:pending:56000:2 ; 1")
	if !strings.Contains(f.log.String(), "duplicate") {
		t.Errorf("alert nai: %s", f.log.String())
	}
	if ok, err := f.ipn(second, "d2"); ok || err != nil {
		t.Errorf("duplicate abar: %v %v", ok, err)
	}
	// 8.8 item 2: cancel er refund duplicate na emon payment e (max id duplicate ta)
	if err := f.transition(id, order.Cancelled, order.Staff); err != nil {
		t.Fatal(err)
	}
	f.want("cancel", id, "cancelled|paid|cancelled ; succeeded,succeeded ; duplicate:pending:56000:2,cancel:pending:56000:1 ; 1")

	// cancel er por duita late: prothom ta late_payment, porer ta duplicate
	id, first, second = twoTabs()
	if err := f.transition(id, order.Cancelled, order.System); err != nil {
		t.Fatal(err)
	}
	f.paid(second, "l1")
	f.paid(first, "l2")
	f.want("late + duplicate", id, "cancelled|paid|cancelled ; succeeded,succeeded ; late_payment:pending:56000:2,duplicate:pending:56000:1 ; 0")

	// refunded order e-o duplicate (step 7)
	id, first, second = twoTabs()
	f.paid(first, "r1")
	f.exec(`UPDATE orders SET payment_status = 'refunded' WHERE id = $1`, id)
	f.paid(second, "r2")
	f.want("refunded", id, "confirmed|refunded|confirmed ; succeeded,succeeded ; duplicate:pending:56000:2 ; 1")
}

// TestIPNRiskIntegration (8.9 step 5, Q14; 8.8 v1.66 item 1): risk_level 1 e paid kintu confirm na (staff review
// alert); staff confirm kore; partially_refunded o paid (confirm, can_cancel).
func TestIPNRiskIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	token, id := f.online(rice)
	f.log.Reset()
	f.paid(f.tran(id), "k1", "risk_level", "1")
	f.want("held", id, "pending|paid|pending ; succeeded ; - ; 1")
	if f.str(`SELECT risk_level FROM payments WHERE order_id = $1`, id) != "1" || !strings.Contains(f.log.String(), "risk review") {
		t.Errorf("risk: %s", f.log.String())
	}
	f.exec(`UPDATE orders SET payment_status = 'partially_refunded' WHERE id = $1`, id)
	rec := f.do("GET", "a.com", "/api/orders/"+token, "", "", nil)
	if !strings.Contains(rec.Body.String(), `"can_cancel":true`) {
		t.Errorf("view: %s", rec.Body.String())
	}
	if err := f.transition(id, order.Confirmed, order.Staff); err != nil {
		t.Fatalf("partially_refunded er confirm: %v", err)
	}
	f.want("confirm", id, "confirmed|partially_refunded|confirmed ; succeeded ; - ; 1")
}

// TestIPNManualRefundCancelIntegration (8.8 v1.66 item 3): age manual refund thakle cancel er refund baki taka porjonto,
// baki 0 hole row na; cancel atke na.
func TestIPNManualRefundCancelIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	for manual, want := range map[int64]string{
		20000: "manual:done:20000:1,cancel:pending:36000:1",
		56000: "manual:done:56000:1",
	} {
		_, id := f.online(rice)
		f.paid(f.tran(id), f.tran(id))
		f.exec(`INSERT INTO refunds (shop_id, order_id, payment_id, amount, method, kind, status, reason, done_at)
			SELECT shop_id, order_id, id, $2, 'sslcommerz', 'manual', 'done', 'x', now() FROM payments WHERE order_id = $1`, id, manual)
		if err := f.transition(id, order.Cancelled, order.Staff); err != nil {
			t.Fatalf("%d: %v", manual, err)
		}
		f.want("manual", id, "cancelled|paid|cancelled ; succeeded ; "+want+" ; 1")
	}
}

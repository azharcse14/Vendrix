package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/jobs"
	"vendrix/backend/internal/order"
)

// staff: shop slug er owner er id te dewa role er session.
func (f *payFx) staff(slug, role string) httpx.Staff {
	f.t.Helper()
	var st httpx.Staff
	if err := f.d.QueryRow(`SELECT f.id, f.shop_id FROM staff f JOIN shops s ON s.id = f.shop_id
		WHERE s.slug = $1 AND f.role = 'owner'`, slug).Scan(&st.ID, &st.ShopID); err != nil {
		f.t.Fatal(err)
	}
	st.Role = role
	return st
}

func (f *payFx) adm(st httpx.Staff, method, path string, in any) *httptest.ResponseRecorder {
	var b bytes.Buffer
	if in != nil {
		if err := json.NewEncoder(&b).Encode(in); err != nil {
			f.t.Error(err)
		}
	}
	r := httptest.NewRequest(method, path, &b)
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, r.WithContext(httpx.WithStaff(r.Context(), st)))
	return rec
}

type m = map[string]any

// ok: status mile, body JSON object (204 e nil); number json.Number (taka float na).
func (f *payFx) ok(name string, rec *httptest.ResponseRecorder, status int) m {
	f.t.Helper()
	if rec.Code != status {
		f.t.Fatalf("%s: %d chai %d: %s", name, rec.Code, status, rec.Body.String())
	}
	var out m
	if status == http.StatusNoContent {
		return out
	}
	dec := json.NewDecoder(rec.Body)
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		f.t.Fatalf("%s: %v", name, err)
	}
	return out
}

// fails: error code, ar field dile fields[field].
func (f *payFx) fails(name string, rec *httptest.ResponseRecorder, status int, code, field string) {
	f.t.Helper()
	var out struct {
		Error struct {
			Code   string            `json:"code"`
			Fields map[string]string `json:"fields"`
		} `json:"error"`
	}
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Error.Code != code ||
		(field != "" && out.Error.Fields[field] == "") {
		f.t.Errorf("%s: %d %s, chai %d %s %s", name, rec.Code, rec.Body.String(), status, code, field)
	}
}

func (f *payFx) items(name string, st httpx.Staff, path string) []any {
	f.t.Helper()
	l := f.ok(name, f.adm(st, "GET", path, nil), http.StatusOK)
	items, _ := l["items"].([]any)
	if items == nil || l["total"].(json.Number).String() != fmt.Sprint(len(items)) {
		f.t.Fatalf("%s: %v", name, l)
	}
	return items
}

// race: ekshathe 5 ta ekoi request; status code er gona.
func (f *payFx) race(st httpx.Staff, method, path string, in any) map[int]int {
	var wg sync.WaitGroup
	codes := make(chan int, 5)
	for range 5 {
		wg.Go(func() { codes <- f.adm(st, method, path, in).Code })
	}
	wg.Wait()
	close(codes)
	got := map[int]int{}
	for c := range codes {
		got[c]++
	}
	return got
}

func (f *payFx) payStatus(orderID int64) string {
	return f.str(`SELECT payment_status FROM orders WHERE id = $1`, orderID)
}

func (f *payFx) refundSMS() int64 { return f.id(`SELECT count(*) FROM jobs WHERE kind = 'sms.refund'`) }

// codDelivered: COD order, ekta delivered shipment (cod_amount = total), payment_status paid.
func (f *payFx) codDelivered(variant int64) (orderID, shipmentID int64) {
	f.t.Helper()
	_, orderID = f.online(variant)
	f.exec(`DELETE FROM payments WHERE order_id = $1`, orderID)
	f.exec(`UPDATE orders SET payment_method = 'cod', payment_status = 'paid', status = 'confirmed', display_status = 'delivered' WHERE id = $1`, orderID)
	f.exec(`UPDATE order_fulfillments SET status = 'delivered' WHERE order_id = $1`, orderID)
	shipmentID = f.id(`INSERT INTO shipments (shop_id, order_id, fulfillment_id, vendor_id, carrier, status, cod_amount, delivered_at)
		SELECT shop_id, order_id, id, vendor_id, 'steadfast', 'delivered', total, now() FROM order_fulfillments WHERE order_id = $1
		RETURNING id`, orderID)
	return orderID, shipmentID
}

// TestRefundRecordIntegration (7.7 v1.66, 8.8 v1.66, M10 Q10, Q11): refund lekha ar done/failed; cap, duibar ar
// parallel e ekbar, payment_status, sms.refund, audit, role, shop alada, admin order detail.
func TestRefundRecordIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	own, other := f.staff("a", "owner"), f.staff("b", "owner")
	_, id := f.online(rice)
	f.paid(f.tran(id), "v1")
	pid := f.id(`SELECT id FROM payments WHERE order_id = $1`, id)
	ful := f.id(`SELECT id FROM order_fulfillments WHERE order_id = $1`, id)
	_, id2 := f.online(rice)
	f.paid(f.tran(id2), "v2")
	create := fmt.Sprintf("/api/admin/orders/%d/refunds", id)
	in := func(kv ...any) m {
		b := m{"amount": 10000, "method": "sslcommerz", "reason": "pochonsho na"}
		for i := 0; i < len(kv); i += 2 {
			b[kv[i].(string)] = kv[i+1]
		}
		return b
	}

	f.fails("staff role", f.adm(f.staff("a", "staff"), "POST", create, in()), 403, "forbidden", "")
	f.fails("onno shop", f.adm(other, "POST", create, in()), 404, "not_found", "")
	for name, c := range map[string]struct {
		field string
		body  m
	}{
		"0 taka": {"amount", in("amount", 0)}, "rinatmok": {"amount", in("amount", -1)}, "beshi": {"amount", in("amount", 56001)},
		"online e cash": {"method", in("method", "cash")}, "karon nai": {"reason", in("reason", " ")},
		"karon lomba":               {"reason", in("reason", strings.Repeat("ক", 501))},
		"onno order er fulfillment": {"fulfillment_id", in("fulfillment_id", f.id(`SELECT id FROM order_fulfillments WHERE order_id = $1`, id2))},
		"onno order er payment":     {"payment_id", in("payment_id", f.id(`SELECT id FROM payments WHERE order_id = $1`, id2))},
	} {
		f.fails(name, f.adm(own, "POST", create, c.body), 400, "validation_failed", c.field)
	}

	r := f.ok("create", f.adm(own, "POST", create, in("fulfillment_id", ful)), http.StatusCreated)
	if fmt.Sprintln(r["status"], r["kind"], r["amount"], r["payment_id"], r["fulfillment_id"], r["order_id"], r["method"]) !=
		fmt.Sprintln("pending", "manual", 10000, pid, ful, id, "sslcommerz") || r["order_number"] == "" || r["created_at"] == nil {
		t.Errorf("row: %v", r)
	}
	if f.payStatus(id) != "paid" || f.refundSMS() != 0 {
		t.Errorf("pending e kichu bodlay na: %s, sms %d", f.payStatus(id), f.refundSMS())
	}
	rid := r["id"].(json.Number).String()
	patch := "/api/admin/refunds/" + rid
	f.fails("ref nai", f.adm(own, "PATCH", patch, m{"status": "done"}), 400, "validation_failed", "provider_ref")
	f.fails("ref lomba", f.adm(own, "PATCH", patch, m{"status": "done", "provider_ref": strings.Repeat("x", 101)}), 400, "validation_failed", "provider_ref")
	f.fails("status", f.adm(own, "PATCH", patch, m{"status": "pending"}), 400, "validation_failed", "status")
	f.fails("onno shop patch", f.adm(other, "PATCH", patch, m{"status": "failed"}), 404, "not_found", "")
	r = f.ok("done", f.adm(own, "PATCH", patch, m{"status": "done", "provider_ref": "RF-1"}), http.StatusOK)
	if r["status"] != "done" || r["provider_ref"] != "RF-1" {
		t.Errorf("done row: %v", r)
	}
	if f.payStatus(id) != "partially_refunded" || f.refundSMS() != 1 {
		t.Errorf("done: %s, sms %d", f.payStatus(id), f.refundSMS())
	}
	f.fails("abar done", f.adm(own, "PATCH", patch, m{"status": "done", "provider_ref": "RF-1"}), 409, "invalid_transition", "")
	f.fails("done theke failed", f.adm(own, "PATCH", patch, m{"status": "failed"}), 409, "invalid_transition", "")

	// baki 46000: parallel e ekta-i row, parallel done e ekbar
	if got := f.race(own, "POST", create, in("amount", 40000)); got[201] != 1 || got[400] != 4 {
		t.Errorf("parallel create: %v", got)
	}
	big := f.id(`SELECT id FROM refunds WHERE order_id = $1 AND amount = 40000`, id)
	// failed: taka khali hoy, status ar sms bodlay na
	f.ok("failed", f.adm(own, "PATCH", fmt.Sprintf("/api/admin/refunds/%d", big), m{"status": "failed"}), http.StatusOK)
	if f.payStatus(id) != "partially_refunded" || f.refundSMS() != 1 {
		t.Errorf("failed: %s, sms %d", f.payStatus(id), f.refundSMS())
	}
	r = f.ok("baki", f.adm(own, "POST", create, in("amount", 46000)), http.StatusCreated)
	last := "/api/admin/refunds/" + r["id"].(json.Number).String()
	if got := f.race(own, "PATCH", last, m{"status": "done", "provider_ref": "RF-2"}); got[200] != 1 || got[409] != 4 {
		t.Errorf("parallel done: %v", got)
	}
	if f.payStatus(id) != "refunded" || f.refundSMS() != 2 {
		t.Errorf("puro: %s, sms %d", f.payStatus(id), f.refundSMS())
	}
	f.fails("baki nai", f.adm(own, "POST", create, in("amount", 1)), 400, "validation_failed", "amount")
	if got := f.str(`SELECT string_agg(action, ',' ORDER BY id) FROM audit_logs WHERE entity_type = 'refund' AND entity_id = $1`, rid); got !=
		"refund.create,refund.update" {
		t.Errorf("audit: %s", got)
	}
	if n := f.id(`SELECT count(*) FROM audit_logs WHERE entity_type = 'refund' AND (before::text || after::text) LIKE '%pochonsho%'`); n != 0 {
		t.Error("audit e karon")
	}

	// sms.refund: refund er poriman
	var sent []string
	h := order.JobHandlers(f.d, smsFunc(func(_ context.Context, _ int64, phone, text string) error {
		sent = append(sent, phone+" "+text)
		return nil
	}), slog.New(slog.DiscardHandler), "test-confirm-secret-0123456789ab", nil)["sms.refund"]
	var j jobs.Job
	if err := f.d.QueryRow(`SELECT id, shop_id, kind, payload FROM jobs WHERE kind = 'sms.refund' ORDER BY id LIMIT 1`).
		Scan(&j.ID, &j.ShopID, &j.Kind, &j.Payload); err != nil || h == nil {
		t.Fatalf("job: %v", err)
	}
	if err := h(context.Background(), j); err != nil || len(sent) != 1 || !strings.Contains(sent[0], "৳100") {
		t.Errorf("sms: %v %v", sent, err)
	}

	// duplicate: ditiyo taka-r auto refund failed hole payment_id diye abar lekha; order er status e dhora na
	token, dup := f.online(rice)
	first := f.tran(dup)
	f.decode(f.do("POST", "a.com", "/api/orders/"+token+"/pay", "", "", nil), http.StatusOK)
	second := f.tran(dup)
	f.paid(first, "d1")
	f.paid(second, "d2")
	dupPay := f.id(`SELECT id FROM payments WHERE tran_id = $1`, second)
	auto := f.id(`SELECT id FROM refunds WHERE order_id = $1 AND kind = 'duplicate'`, dup)
	createDup := fmt.Sprintf("/api/admin/orders/%d/refunds", dup)
	f.fails("duplicate pending thakte", f.adm(own, "POST", createDup, in("amount", 1, "payment_id", dupPay)), 400, "validation_failed", "amount")
	f.ok("auto failed", f.adm(own, "PATCH", fmt.Sprintf("/api/admin/refunds/%d", auto), m{"status": "failed"}), http.StatusOK)
	f.fails("duplicate er beshi", f.adm(own, "POST", createDup, in("amount", 56001, "payment_id", dupPay)), 400, "validation_failed", "amount")
	r = f.ok("duplicate", f.adm(own, "POST", createDup, in("amount", 56000, "payment_id", dupPay)), http.StatusCreated)
	if r["kind"] != "duplicate" {
		t.Errorf("kind: %v", r)
	}
	f.ok("duplicate done", f.adm(own, "PATCH", "/api/admin/refunds/"+r["id"].(json.Number).String(), m{"status": "done", "provider_ref": "RF-3"}), http.StatusOK)
	if f.payStatus(dup) != "paid" {
		t.Errorf("duplicate er por: %s", f.payStatus(dup))
	}
	// order er nijer taka puro ache
	f.ok("duplicate er por manual", f.adm(own, "POST", createDup, in("amount", 56000)), http.StatusCreated)

	// COD: cash/bank/bkash/nagad; cash e provider_ref lage na
	cod, _ := f.codDelivered(rice)
	createCOD := fmt.Sprintf("/api/admin/orders/%d/refunds", cod)
	f.fails("cod e sslcommerz", f.adm(own, "POST", createCOD, in()), 400, "validation_failed", "method")
	r = f.ok("bkash", f.adm(own, "POST", createCOD, in("method", "bkash")), http.StatusCreated)
	if r["payment_id"] != nil || r["fulfillment_id"] != nil {
		t.Errorf("cod row: %v", r)
	}
	f.fails("bkash ref nai", f.adm(own, "PATCH", "/api/admin/refunds/"+r["id"].(json.Number).String(), m{"status": "done"}), 400, "validation_failed", "provider_ref")
	r = f.ok("cash", f.adm(own, "POST", createCOD, in("method", "cash")), http.StatusCreated)
	f.ok("cash done", f.adm(own, "PATCH", "/api/admin/refunds/"+r["id"].(json.Number).String(), m{"status": "done"}), http.StatusOK)
	if f.payStatus(cod) != "partially_refunded" {
		t.Errorf("cod: %s", f.payStatus(cod))
	}

	// list: pending age
	all := f.items("list", own, "/api/admin/refunds")
	if all[0].(m)["status"] != "pending" || all[len(all)-1].(m)["status"] == "pending" {
		t.Errorf("kram: %v", all)
	}
	for _, v := range f.items("pending", own, "/api/admin/refunds?status=pending") {
		if v.(m)["status"] != "pending" {
			t.Errorf("filter: %v", v)
		}
	}
	f.fails("bhul status", f.adm(own, "GET", "/api/admin/refunds?status=x", nil), 400, "validation_failed", "status")
	if got := f.items("onno shop list", other, "/api/admin/refunds"); len(got) != 0 {
		t.Errorf("b: %v", got)
	}

	// admin order detail (7.7): owner/admin payment+refund; staff shudhu risk ar shipment; vendor kichu na
	detail := fmt.Sprintf("/api/admin/orders/%d", cod)
	d := f.ok("detail", f.adm(own, "GET", detail, nil), http.StatusOK)
	sh := d["shipments"].([]any)[0].(m)
	if d["payment_risk"] != false || len(d["refunds"].([]any)) != 2 || len(d["payments"].([]any)) != 0 ||
		fmt.Sprintln(sh["carrier"], sh["status"], sh["cod_amount"], sh["tracking_code"]) != fmt.Sprintln("steadfast", "delivered", 56000, nil) ||
		sh["fulfillment_id"] == nil {
		t.Errorf("owner detail: %v", d)
	}
	f.exec(`UPDATE payments SET risk_level = 1 WHERE id = $1`, pid)
	d = f.ok("admin detail", f.adm(f.staff("a", "admin"), "GET", fmt.Sprintf("/api/admin/orders/%d", id), nil), http.StatusOK)
	p := d["payments"].([]any)[0].(m)
	if d["payment_risk"] != true || fmt.Sprintln(p["status"], p["amount"], p["store_amount"], p["bank_tran_id"]) != fmt.Sprintln("succeeded", 56000, 54600, "BANK-v1") {
		t.Errorf("admin detail: %v", d)
	}
	d = f.ok("staff detail", f.adm(f.staff("a", "staff"), "GET", detail, nil), http.StatusOK)
	if d["payments"] != nil || d["refunds"] != nil || d["payment_risk"] != false || len(d["shipments"].([]any)) != 1 {
		t.Errorf("staff detail: %v", d)
	}
	vendor := f.staff("a", "vendor_owner")
	vendor.VendorID = &f.vnd
	d = f.ok("vendor detail", f.adm(vendor, "GET", detail, nil), http.StatusOK)
	if d["payments"] != nil || d["refunds"] != nil || d["payment_risk"] != nil || d["shipments"] != nil {
		t.Errorf("vendor detail: %v", d)
	}
}

// TestSettlementIntegration (7.7 v1.66, M10 Q11): gateway er taka bank e ashar record; shudhu succeeded, shop alada,
// ager man audit e.
func TestSettlementIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	own, other := f.staff("a", "owner"), f.staff("b", "owner")
	_, id := f.online(rice)
	f.paid(f.tran(id), "v1")
	pid := f.id(`SELECT id FROM payments WHERE order_id = $1`, id)
	_, open := f.online(rice)
	openPay := f.id(`SELECT id FROM payments WHERE order_id = $1`, open)

	list := f.items("unsettled", own, "/api/admin/payments?unsettled=true")
	if len(list) != 1 {
		t.Fatalf("list: %v", list)
	}
	p := list[0].(m)
	if fmt.Sprintln(p["id"], p["order_id"], p["amount"], p["store_amount"], p["risk_level"], p["bank_tran_id"], p["settled_at"], p["settlement_ref"]) !=
		fmt.Sprintln(pid, id, 56000, 54600, 0, "BANK-v1", nil, nil) || p["tran_id"] == "" || p["order_number"] == "" || p["created_at"] == nil {
		t.Errorf("row: %v", p)
	}
	f.fails("bhul filter", f.adm(own, "GET", "/api/admin/payments?unsettled=x", nil), 400, "validation_failed", "unsettled")
	f.fails("staff", f.adm(f.staff("a", "staff"), "GET", "/api/admin/payments", nil), 403, "forbidden", "")
	if got := f.items("onno shop", other, "/api/admin/payments"); len(got) != 0 {
		t.Errorf("b: %v", got)
	}

	path := fmt.Sprintf("/api/admin/payments/%d/settlement", pid)
	in := m{"settled_at": "2026-01-02", "settlement_ref": "BATCH-1"}
	f.fails("onno shop patch", f.adm(other, "PATCH", path, in), 404, "not_found", "")
	f.fails("succeeded na", f.adm(own, "PATCH", fmt.Sprintf("/api/admin/payments/%d/settlement", openPay), in), 409, "invalid_transition", "")
	for name, c := range map[string]struct {
		field string
		body  m
	}{
		"tarikh":     {"settled_at", m{"settled_at": "02-01-2026", "settlement_ref": "x"}},
		"bhobishyot": {"settled_at", m{"settled_at": "2999-01-01", "settlement_ref": "x"}},
		"ref nai":    {"settlement_ref", m{"settled_at": "2026-01-02", "settlement_ref": " "}},
		"ref lomba":  {"settlement_ref", m{"settled_at": "2026-01-02", "settlement_ref": strings.Repeat("x", 101)}},
	} {
		f.fails(name, f.adm(own, "PATCH", path, c.body), 400, "validation_failed", c.field)
	}
	f.ok("settle", f.adm(own, "PATCH", path, in), http.StatusNoContent)
	if got := f.items("settle er por", own, "/api/admin/payments?unsettled=true"); len(got) != 0 {
		t.Errorf("unsettled: %v", got)
	}
	f.ok("abar", f.adm(own, "PATCH", path, m{"settled_at": "2026-01-03", "settlement_ref": "BATCH-2"}), http.StatusNoContent)
	p = f.items("shob", own, "/api/admin/payments")[0].(m)
	if p["settled_at"] != "2026-01-03" || p["settlement_ref"] != "BATCH-2" {
		t.Errorf("bodol: %v", p)
	}
	if got := f.str(`SELECT string_agg(concat_ws('|', action, coalesce(before->>'settlement_ref', '-'), after->>'settlement_ref'), ',' ORDER BY id)
		FROM audit_logs WHERE entity_type = 'payment' AND entity_id = $1`, pid); got != "payment.settlement|-|BATCH-1,payment.settlement|BATCH-1|BATCH-2" {
		t.Errorf("audit: %s", got)
	}
	if f.payStatus(id) != "paid" {
		t.Errorf("payment_status: %s", f.payStatus(id))
	}
}

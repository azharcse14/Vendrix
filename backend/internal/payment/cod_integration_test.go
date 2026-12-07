package payment

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// line: settlement er ek item.
func line(shipment, collected, fee int64) m {
	return m{"shipment_id": shipment, "collected": collected, "fee": fee}
}

// TestCODSettlementIntegration (11.10 item 1, 7.7 v1.67): jog mile, collected ≤ cod_amount, kom hole note, returned e
// shudhu fee, duibar (parallel o) 409, onno carrier/shop, edit e ekoi shipment, audit, payment_status bodlay na.
func TestCODSettlementIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	own, other := f.staff("a", "owner"), f.staff("b", "owner")
	shipment := func(set string) int64 { // codDelivered: steadfast, delivered, cod 56000
		_, id := f.codDelivered(rice)
		switch set {
		case "returned":
			f.exec(`UPDATE shipments SET status = 'returned' WHERE id = $1`, id)
		case "transit":
			f.exec(`UPDATE shipments SET status = 'in_transit', delivered_at = NULL WHERE id = $1`, id)
		case "prepaid":
			f.exec(`UPDATE shipments SET cod_amount = 0 WHERE id = $1`, id)
		case "pathao":
			f.exec(`UPDATE shipments SET carrier = 'pathao' WHERE id = $1`, id)
		}
		return id
	}
	a, b, back := shipment(""), shipment(""), shipment("returned")
	transit, prepaid, pathao := shipment("transit"), shipment("prepaid"), shipment("pathao")
	const url = "/api/admin/cod-settlements"

	list := f.items("unsettled", own, url+"/unsettled?carrier=steadfast")
	var ids []string
	for _, v := range list {
		ids = append(ids, v.(m)["shipment_id"].(json.Number).String())
	}
	if got := strings.Join(ids, ","); got != fmt.Sprintf("%d,%d,%d", a, b, back) {
		t.Fatalf("unsettled: %s", got)
	}
	u := list[0].(m)
	if fmt.Sprintln(u["carrier"], u["status"], u["cod_amount"], u["tracking_code"]) != fmt.Sprintln("steadfast", "delivered", 56000, nil) ||
		u["order_id"] == nil || u["order_number"] == "" || u["delivered_at"] == nil {
		t.Errorf("unsettled row: %v", u)
	}
	if got := f.items("shob carrier", own, url+"/unsettled"); len(got) != 4 {
		t.Errorf("shob carrier: %d", len(got))
	}
	f.fails("bhul carrier", f.adm(own, "GET", url+"/unsettled?carrier=x", nil), 400, "validation_failed", "carrier")
	f.fails("staff", f.adm(f.staff("a", "staff"), "GET", url+"/unsettled", nil), 403, "forbidden", "")
	if got := f.items("onno shop", other, url+"/unsettled"); len(got) != 0 {
		t.Errorf("b: %v", got)
	}

	// a puro, b 1000 kom, back er fee 4000
	body := func(kv ...any) m {
		v := m{"carrier": "steadfast", "reference": "INV-1", "received_at": "2026-01-02", "note": "b kom diyeche",
			"amount": 56000 + 55000 - 16000, "fee": 16000, "items": []m{line(a, 56000, 6000), line(b, 55000, 6000), line(back, 0, 4000)}}
		for i := 0; i < len(kv); i += 2 {
			v[kv[i].(string)] = kv[i+1]
		}
		return v
	}
	one := func(l m, amount, fee int64) m { return body("items", []m{l}, "amount", amount, "fee", fee) }
	many := make([]m, 201)
	for i := range many {
		many[i] = line(int64(i+1), 0, 0)
	}
	for name, c := range map[string]struct {
		field string
		body  m
	}{
		"carrier":            {"carrier", body("carrier", "dhl")},
		"tarikh":             {"received_at", body("received_at", "2/1/2026")},
		"bhobishyot":         {"received_at", body("received_at", "2999-01-01")},
		"reference lomba":    {"reference", body("reference", strings.Repeat("x", 101))},
		"note lomba":         {"note", body("note", strings.Repeat("x", 501))},
		"item nai":           {"items", body("items", []m{}, "amount", 0, "fee", 0)},
		"201 item":           {"items", body("items", many, "amount", 0, "fee", 0)},
		"ek shipment duibar": {"items", body("items", []m{line(a, 1, 0), line(a, 1, 0)}, "amount", 2, "fee", 0)},
		"rinatmok collected": {"items", one(line(a, -1, 0), -1, 0)},
		"rinatmok fee":       {"items", one(line(a, 0, -1), 1, -1)},
		"bishal fee":         {"items", one(line(a, 0, 1<<62), 0, 1<<62)},
		"fee er jog":         {"fee", body("fee", 15999)},
		"amount er jog":      {"amount", body("amount", 56000+55000-16000+1)},
		"rinatmok amount":    {"amount", one(line(back, 0, 4000), -4000, 4000)},
		"cod er beshi":       {"items", one(line(a, 56001, 0), 56001, 0)},
		"returned e taka":    {"items", one(line(back, 1, 0), 1, 0)},
		"kom, note nai":      {"note", body("note", " ")},
		"onno carrier":       {"items", one(line(pathao, 56000, 0), 56000, 0)},
	} {
		f.fails(name, f.adm(own, "POST", url, c.body), 400, "validation_failed", c.field)
	}
	for name, id := range map[string]int64{"rasta e": transit, "prepaid delivered": prepaid} {
		rec := f.adm(own, "POST", url, one(line(id, 0, 0), 0, 0))
		if rec.Code != 409 || !strings.Contains(rec.Body.String(), fmt.Sprintf(`"details":{"shipment_id":%d}`, id)) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	f.fails("onno shop er shipment", f.adm(other, "POST", url, body()), 404, "not_found", "")
	f.fails("staff create", f.adm(f.staff("a", "staff"), "POST", url, body()), 403, "forbidden", "")
	if n := f.id(`SELECT count(*) FROM cod_settlements`) + f.id(`SELECT count(*) FROM audit_logs`); n != 0 {
		t.Fatalf("bhul request e row: %d", n)
	}

	d := f.ok("create", f.adm(own, "POST", url, body()), http.StatusCreated)
	if fmt.Sprintln(d["carrier"], d["reference"], d["received_at"], d["amount"], d["fee"], d["short"], d["item_count"], d["note"]) !=
		fmt.Sprintln("steadfast", "INV-1", "2026-01-02", 95000, 16000, 1000, 3, "b kom diyeche") || d["created_at"] == nil {
		t.Errorf("detail: %v", d)
	}
	it := d["items"].([]any)
	row := func(i int) string {
		v := it[i].(m)
		return fmt.Sprint(v["shipment_id"], " ", v["status"], " ", v["cod_amount"], " ", v["collected"], " ", v["fee"], " ", v["short"],
			" ", v["order_id"] != nil && v["order_number"] != "")
	}
	for i, want := range []string{fmt.Sprintf("%d delivered 56000 56000 6000 0 true", a), fmt.Sprintf("%d delivered 56000 55000 6000 1000 true", b),
		fmt.Sprintf("%d returned 56000 0 4000 0 true", back)} {
		if row(i) != want {
			t.Errorf("item %d: %s, chai %s", i, row(i), want)
		}
	}
	sid := d["id"].(json.Number).String()
	if got := f.str(`SELECT concat_ws('|', created_by IS NOT NULL, amount, fee) FROM cod_settlements WHERE id = $1`, sid); got != "t|95000|16000" {
		t.Errorf("db: %s", got)
	}
	if got := f.str(`SELECT string_agg(DISTINCT payment_status, ',') FROM orders`); got != "paid" {
		t.Errorf("payment_status: %s", got)
	}
	f.fails("abar", f.adm(own, "POST", url, body()), 409, "invalid_transition", "")
	if got := f.items("settle er por", own, url+"/unsettled?carrier=steadfast"); len(got) != 0 {
		t.Errorf("unsettled: %v", got)
	}

	// parallel: ekta-i
	c := shipment("")
	if got := f.race(own, "POST", url, m{"carrier": "steadfast", "received_at": "2026-01-03", "amount": 56000, "fee": 0,
		"items": []m{line(c, 56000, 0)}}); got[201] != 1 || got[409] != 4 {
		t.Errorf("parallel: %v", got)
	}

	l := f.items("history", own, url)
	if len(l) != 2 || l[1].(m)["id"] != d["id"] || fmt.Sprint(l[1].(m)["short"], " ", l[1].(m)["item_count"]) != "1000 3" || l[1].(m)["items"] != nil {
		t.Errorf("history: %v", l)
	}
	if got := f.items("onno carrier history", own, url+"?carrier=pathao"); len(got) != 0 {
		t.Errorf("pathao: %v", got)
	}
	if got := f.items("b history", other, url); len(got) != 0 {
		t.Errorf("b: %v", got)
	}
	f.fails("b detail", f.adm(other, "GET", url+"/"+sid, nil), 404, "not_found", "")
	if got := f.ok("detail", f.adm(own, "GET", url+"/"+sid, nil), http.StatusOK); len(got["items"].([]any)) != 3 {
		t.Errorf("get: %v", got)
	}

	// edit: b er taka pore dilo; ekoi shipment gulo-i
	fix := body("items", []m{line(a, 56000, 6000), line(b, 56000, 6000), line(back, 0, 4000)}, "amount", 96000)
	delete(fix, "carrier")
	delete(fix, "note")
	delete(fix, "reference")
	f.fails("b patch", f.adm(other, "PATCH", url+"/"+sid, fix), 404, "not_found", "")
	f.fails("carrier bodol", f.adm(own, "PATCH", url+"/"+sid, body()), 400, "validation_failed", "body")
	for name, items := range map[string][]m{
		"item bad":   {line(a, 56000, 6000), line(b, 56000, 10000)},
		"item bodol": {line(a, 56000, 6000), line(b, 56000, 6000), line(c, 0, 4000)},
	} {
		v := m{"received_at": "2026-01-02", "items": items, "amount": 96000, "fee": 16000}
		if name == "item bodol" {
			v["amount"] = 96000
		}
		f.fails(name, f.adm(own, "PATCH", url+"/"+sid, v), 400, "validation_failed", "items")
	}
	d = f.ok("edit", f.adm(own, "PATCH", url+"/"+sid, fix), http.StatusOK)
	if fmt.Sprintln(d["amount"], d["short"], d["note"], d["reference"], d["carrier"]) != fmt.Sprintln(96000, 0, nil, nil, "steadfast") {
		t.Errorf("edit: %v", d)
	}
	if got := f.str(`SELECT string_agg(concat_ws('|', action, coalesce(before->>'amount', '-'), after->>'amount'), ',' ORDER BY id)
		FROM audit_logs WHERE entity_type = 'cod_settlement' AND entity_id = $1`, sid); got != "cod_settlement.create|-|95000,cod_settlement.update|95000|96000" {
		t.Errorf("audit: %s", got)
	}
	if got := f.str(`SELECT before->'items'->1->>'collected' FROM audit_logs WHERE action = 'cod_settlement.update'`); got != "55000" {
		t.Errorf("audit item: %s", got)
	}
}

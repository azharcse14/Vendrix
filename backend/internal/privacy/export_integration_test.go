package privacy_test

import (
	"fmt"
	"strings"
	"testing"
)

// cust: ek customer er puro data. tag protiti dekhano lekhay, "SECRET" protiti gopon column e.
type cust struct {
	shop, user    int64
	phone, tag    string
	product, vari int64
}

func (f *fx) seed(shopID int64, phone, tag string) cust {
	c := cust{shop: shopID, phone: phone, tag: tag}
	c.user = f.user(shopID, phone, tag+" Name")
	f.exec(`UPDATE users SET email = $2 WHERE id = $1`, c.user, tag+"@x.com")
	vendor := f.id(`SELECT id FROM vendors WHERE shop_id = $1 AND is_house`, shopID)
	c.product = f.id(`INSERT INTO products (shop_id, vendor_id, slug, name) VALUES ($1, $2, $3, jsonb_build_object('bn', $3::text)) RETURNING id`,
		shopID, vendor, tag+"-rice")
	c.vari = f.id(`INSERT INTO product_variants (shop_id, product_id, vendor_id, sku, price, cost_price, stock)
		VALUES ($1, $2, $3, $4, 10000, 777701, 5) RETURNING id`, shopID, c.product, vendor, "SECRETSKU-"+tag)
	f.exec(`INSERT INTO addresses (shop_id, user_id, label, recipient_name, recipient_phone, district, area, address_line, is_default)
		VALUES ($1, $2, 'basha', $3, $4, 'Dhaka', 'Mirpur', $5, true)`, shopID, c.user, tag+" Recipient", phone, tag+" Road 1")
	f.exec(`INSERT INTO wishlists (shop_id, user_id, product_id) VALUES ($1, $2, $3)`, shopID, c.user, c.product)
	cart := f.id(`INSERT INTO carts (shop_id, user_id) VALUES ($1, $2) RETURNING id`, shopID, c.user)
	f.exec(`INSERT INTO cart_items (shop_id, cart_id, variant_id, quantity) VALUES ($1, $2, $3, 2)`, shopID, cart, c.vari)
	f.exec(`INSERT INTO otp_codes (shop_id, phone, purpose, code_hash, expires_at) VALUES ($1, $2, 'login', 'SECRETHASH', now())`,
		shopID, phone)
	return c
}

// order: c er ek delivered order (guest hole user_id NULL), item, history, payment, refund, review shoho.
func (f *fx) order(c cust, number string, guest bool, fstatus string) int64 {
	var user any
	if !guest {
		user = c.user
	}
	vendor := f.id(`SELECT id FROM vendors WHERE shop_id = $1 AND is_house`, c.shop)
	oid := f.id(`INSERT INTO orders (shop_id, order_number, public_token, idempotency_key, idempotency_hash, user_id,
		customer_name, customer_phone, recipient_name, recipient_phone, ship_district, ship_area, ship_address, note,
		subtotal, total, payment_method, status, display_status, ip, risk_flags, cancel_reason)
		VALUES ($1, $2, 'SECRETTOKEN-' || $2, 'SECRETIDEM-' || $2, 'SECRETBODY', $3, $4, $5, $4, $5, 'Dhaka', 'Mirpur', $6, $7,
		10000, 10000, 'cod', 'confirmed', 'confirmed', '203.0.113.9', '["SECRETRISK"]', 'SECRETCANCEL') RETURNING id`,
		c.shop, number, user, c.tag+" Name", c.phone, c.tag+" Road 1", c.tag+" note")
	fid := f.id(`INSERT INTO order_fulfillments (shop_id, order_id, vendor_id, seq, status, subtotal, total)
		VALUES ($1, $2, $3, 1, $4, 10000, 10000) RETURNING id`, c.shop, oid, vendor, fstatus)
	f.exec(`INSERT INTO order_items (shop_id, order_id, fulfillment_id, vendor_id, variant_id, product_name, sku, unit_price,
		cost_price, quantity, line_total, commission, commission_bps)
		VALUES ($1, $2, $3, $4, $5, jsonb_build_object('bn', $6::text), 'SECRETSKU', 10000, 777701, 1, 10000, 3333, 3333)`,
		c.shop, oid, fid, vendor, c.vari, c.tag+" chal")
	f.exec(`INSERT INTO order_status_history (shop_id, order_id, fulfillment_id, from_status, to_status, actor_type, note)
		VALUES ($1, $2, $3, 'open', $4, 'staff', 'SECRETHIST')`, c.shop, oid, fid, fstatus)
	staff := f.id(`SELECT id FROM staff WHERE shop_id = $1`, c.shop)
	f.exec(`INSERT INTO order_notes (shop_id, order_id, staff_id, note) VALUES ($1, $2, $3, 'SECRETNOTE')`, c.shop, oid, staff)
	pay := f.id(`INSERT INTO payments (shop_id, order_id, provider, tran_id, amount, status, val_id, bank_tran_id, store_amount, raw)
		VALUES ($1, $2, 'sslcommerz', 'SECRETTRAN-' || $3, 10000, 'succeeded', 'SECRETVAL-' || $3, 'SECRETBANK', 5555, '{"x":"SECRETRAW"}')
		RETURNING id`, c.shop, oid, number)
	f.exec(`INSERT INTO refunds (shop_id, order_id, payment_id, amount, method, reason, provider_ref, status, done_at)
		VALUES ($1, $2, $3, 500, 'sslcommerz', 'SECRETREASON', 'SECRETREF', 'done', now())`, c.shop, oid, pay)
	f.exec(`INSERT INTO reviews (shop_id, product_id, vendor_id, order_id, user_id, reviewer_name, rating, comment)
		VALUES ($1, $2, $3, $4, $5, $6, 4, $7)`, c.shop, c.product, vendor, oid, user, c.tag+" Reviewer", c.tag+" bhalo")
	f.exec(`INSERT INTO audit_logs (shop_id, staff_id, action, entity_type, entity_id, after) VALUES ($1, $2, 'order.x', 'order', $3,
		'{"x":"SECRETAUDIT"}')`, c.shop, staff, oid)
	return oid
}

func (f *fx) complaint(c cust, phone, message string) {
	f.exec(`INSERT INTO complaints (shop_id, name, phone, message, status, resolution, resolved_at)
		VALUES ($1, $2, $3, $4, 'resolved', $5, now())`, c.shop, c.tag+" Name", phone, message, message+" uttor")
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func first(v any) map[string]any {
	l, _ := v.([]any)
	if len(l) == 0 {
		return nil
	}
	return obj(l[0])
}

// TestPrivacyExportIntegration (11.10 item 4, 12.2 Data 9; Rule 3, 16): done request er 7 din e nijer shob data;
// field er golden list; onno customer, onno shop ar gopon column er kichu na.
func TestPrivacyExportIntegration(t *testing.T) {
	f := newFx(t)
	me := f.seed(f.a, rahim, "MINE")
	other := f.seed(f.a, karim, "OTHER")
	inB := f.seed(f.b, rahim, "BSHOP") // ekoi phone, onno shop
	f.order(me, "SA-1", false, "delivered")
	f.order(me, "SA-2", true, "delivered") // ekhono account e jora hoyni emon guest order
	theirs := f.order(other, "SA-3", false, "delivered")
	f.exec(`UPDATE orders SET recipient_phone = $2 WHERE id = $1`, theirs, rahim) // amake gift: tar data, amar na
	f.order(inB, "SB-1", false, "delivered")
	f.complaint(me, rahim, "MINE obhijog")
	f.complaint(other, karim, "OTHER obhijog")
	f.complaint(inB, rahim, "BSHOP obhijog")
	tok, otherTok := f.session(f.a, me.user), f.session(f.a, other.user)
	get := func(host, tok string) resp { return f.me(host, tok, "GET", "/export", nil) }

	f.want("guest", get("a.com", ""), 401, "unauthenticated")
	f.want("onno shop er token", get("b.com", tok), 401, "unauthenticated")
	f.want("request nai", get("a.com", tok), 404, "not_found")
	f.want("request", f.ask("a.com", tok, "export"), 201, "")
	f.want("pending", get("a.com", tok), 404, "not_found")
	id := f.reqID(me.user, "export")
	f.want("reject", f.patch("a", id, "rejected", "x"), 200, "")
	f.want("rejected", get("a.com", tok), 404, "not_found")
	f.exec(`INSERT INTO privacy_requests (shop_id, user_id, phone, kind, status, done_at) VALUES ($1, $2, $3, 'delete', 'done', now())`,
		f.a, me.user, rahim)
	f.want("delete er done export na", get("a.com", tok), 404, "not_found")
	f.want("abar request", f.ask("a.com", tok, "export"), 201, "")
	id = f.reqID(me.user, "export")
	f.want("done", f.patch("a", id, "done"), 200, "")
	f.want("onno customer er done e na", get("a.com", otherTok), 404, "not_found")

	r := get("a.com", tok)
	if r.code != 200 || r.headers.Get("Cache-Control") != "no-store" ||
		r.headers.Get("Content-Disposition") != `attachment; filename="my-data.json"` ||
		!strings.HasPrefix(r.headers.Get("Content-Type"), "application/json") {
		t.Fatalf("export: %d %v %s", r.code, r.headers, r.raw)
	}
	order := first(r.out["orders"])
	for name, c := range map[string]struct {
		got  map[string]any
		want string
	}{
		"top":             {r.out, "addresses cart complaints exported_at orders privacy_requests profile reviews wishlist"},
		"profile":         {obj(r.out["profile"]), "created_at email locale name phone"},
		"address":         {first(r.out["addresses"]), "address_line area created_at district is_default label recipient_name recipient_phone"},
		"wishlist":        {first(r.out["wishlist"]), "added_at product_name"},
		"cart":            {first(r.out["cart"]), "added_at options product_name quantity"},
		"order":           {order, "address_line area coupon_code customer_email customer_name customer_phone delivery_charge discount district fulfillments history ip items note order_number payment_method payment_status payments placed_at recipient_name recipient_phone refunds status subtotal total"},
		"item":            {first(order["items"]), "discount_share line_total ordered_weight_g packed_weight_g product_name quantity status unit_price variant_label"},
		"fulfillment":     {first(order["fulfillments"]), "cancelled_at delivered_at delivery_charge discount packed_at returned_at seq shipped_at status subtotal total"},
		"history":         {first(order["history"]), "created_at from_status fulfillment_seq to_status"},
		"payment":         {first(order["payments"]), "amount created_at method status"},
		"refund":          {first(order["refunds"]), "amount created_at done_at method status"},
		"review":          {first(r.out["reviews"]), "comment created_at order_number product_name rating reviewer_name updated_at"},
		"complaint":       {first(r.out["complaints"]), "created_at message name order_number phone resolution resolved_at status"},
		"privacy_request": {first(r.out["privacy_requests"]), "created_at done_at kind status"},
	} {
		if got := keys(c.got); got != c.want {
			t.Errorf("%s er field:\n %s\n chai %s", name, got, c.want)
		}
	}
	for key, n := range map[string]int{"addresses": 1, "wishlist": 1, "cart": 1, "orders": 2, "reviews": 2, "complaints": 1, "privacy_requests": 3} {
		if l, _ := r.out[key].([]any); len(l) != n {
			t.Errorf("%s: %d, chai %d", key, len(l), n)
		}
	}
	for _, want := range []string{rahim, "MINE@x.com", "SA-1", "SA-2", "MINE chal", "MINE-rice", "MINE obhijog uttor", "MINE bhalo", "203.0.113.9", "MINE note"} {
		if !strings.Contains(r.raw, want) {
			t.Errorf("%q nai", want)
		}
	}
	for _, bad := range []string{"OTHER", "BSHOP", "SA-3", "SB-1", karim, "SECRET", "777701", "3333", "5555", "tok-"} {
		if strings.Contains(r.raw, bad) {
			t.Errorf("%q export e: %s", bad, r.raw)
		}
	}
	// porte gele kichu bodlay na, ar file kothao save na: duibar-o chole
	f.want("abar download", get("a.com", tok), 200, "")
	f.exec(`UPDATE privacy_requests SET done_at = now() - interval '7 days 1 minute' WHERE id = $1`, id)
	f.want("7 din par", get("a.com", tok), 404, "not_found")
	f.exec(`UPDATE privacy_requests SET done_at = now() - interval '6 days 23 hours' WHERE id = $1`, id)
	f.want("7 din er moddhe", get("a.com", tok), 200, "")

	// khali account: list gulo [] (null na)
	empty := f.user(f.a, "+8801711000009", "E")
	etok := f.session(f.a, empty)
	f.want("khali request", f.ask("a.com", etok, "export"), 201, "")
	f.want("khali done", f.patch("a", f.reqID(empty, "export"), "done"), 200, "")
	e := get("a.com", etok)
	for _, k := range []string{"addresses", "wishlist", "cart", "orders", "reviews", "complaints"} {
		if fmt.Sprintf("%#v", e.out[k]) != "[]interface {}{}" {
			t.Errorf("khali %s: %#v", k, e.out[k])
		}
	}
}

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"vendrix/backend/internal/auth"
	"vendrix/backend/internal/dbtest"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/shop"
)

// auditExempt: audit row na lekha non-GET admin route, karon shoho (11.10 item 13).
var auditExempt = map[string]string{
	"POST /api/admin/auth/logout": "nijer session bondho; shop er kichu bodlay na (sessions.revoked_at e thake)",
}

// TestAdminWriteAuditIntegration (12.2 Operation 3, 11.10 item 13): adminRoutes er protiti non-GET route asol
// router, session ar Postgres e safol bhabe chaliye dekhe audit_logs e shop er notun row. Notun write route
// ekhane (ba auditExempt e) na thakle fail; TestAdminRouteRoles notun route ke adminRoutes e ante badhyo kore.
func TestAdminWriteAuditIntegration(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	shopID, tempPW, err := shop.Create(ctx, d, shop.Params{Slug: "a", Prefix: "SA", Domain: "a.com", NameBn: "দোকান",
		OwnerEmail: "o@a.com", OwnerName: "O", Preset: "organic"})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testConfig()
	cfg.TOTPKey, cfg.CredentialsKey = bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	cfg.RecoverySecret, cfg.PrintSecret = strings.Repeat("r", 32), strings.Repeat("p", 32)
	cfg.Storage, cfg.UploadDir = "local", t.TempDir()
	h, err := newHandler(cfg, quiet(), d, d)
	if err != nil {
		t.Fatal(err)
	}

	id := func(query string, args ...any) int64 {
		t.Helper()
		var n int64
		if err := d.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return n
	}
	var cookie string
	do := func(method, path, ctype string, body []byte) map[string]any {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.RemoteAddr = "192.0.2.1:1"
		r.Header.Set("Content-Type", ctype)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: httpx.AdminCookieName, Value: cookie})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code < 200 || rec.Code > 299 {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		for _, c := range rec.Result().Cookies() {
			if c.Name == httpx.AdminCookieName {
				cookie = c.Value
			}
		}
		out := map[string]any{}
		if rec.Body.Len() > 0 {
			dec := json.NewDecoder(rec.Body)
			dec.UseNumber()
			if err := dec.Decode(&out); err != nil {
				t.Fatalf("%s %s: %v", method, path, err)
			}
		}
		return out
	}
	covered := map[string]bool{}
	// send: route chalay ar audit row bereche kina dekhe. target = {id} (ba translation er path er baki) er man.
	send := func(route, ctype string, body []byte, target ...any) map[string]any {
		t.Helper()
		method, path, _ := strings.Cut(route, " ")
		for _, v := range target {
			i, j := strings.Index(path, "{"), strings.Index(path, "}")
			s, ok := v.(string)
			if !ok {
				s = strconv.FormatInt(v.(int64), 10)
			}
			path = path[:i] + s + path[j+1:]
		}
		const count = `SELECT count(*) FROM audit_logs WHERE shop_id = $1`
		before := id(count, shopID)
		out := do(method, path, ctype, body)
		if id(count, shopID) == before {
			t.Errorf("%s: audit row nai", route)
		}
		covered[route] = true
		return out
	}
	call := func(route string, body any, target ...any) map[string]any {
		t.Helper()
		var b []byte
		if body != nil {
			var err error
			if b, err = json.Marshal(body); err != nil {
				t.Fatal(err)
			}
		}
		return send(route, "application/json", b, target...)
	}
	upload := func(route string, target ...any) map[string]any {
		t.Helper()
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		part, err := w.CreateFormFile("file", "a.png")
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(part, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
			t.Fatal(err)
		}
		w.Close()
		return send(route, w.FormDataContentType(), b.Bytes(), target...)
	}
	num := func(m map[string]any, key string) int64 {
		t.Helper()
		n, ok := m[key].(json.Number)
		if !ok {
			t.Fatalf("%q nai: %v", key, m)
		}
		v, _ := n.Int64()
		return v
	}
	type M = map[string]any

	// staff auth (8.3): temp password → password, TOTP setup/enable → TOTP login → recovery login
	login := func(pw string) M {
		t.Helper()
		cookie = ""
		return call("POST /api/admin/auth/login", M{"shop": "a", "email": "o@a.com", "password": pw})
	}
	const pw = "notun-password-1234"
	login(tempPW)
	call("POST /api/admin/auth/password", M{"old": tempPW, "new": pw})
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(
		call("POST /api/admin/auth/totp/setup", nil)["secret"].(string))
	if err != nil {
		t.Fatal(err)
	}
	step := time.Now().Unix() / 30
	codes := call("POST /api/admin/auth/totp/enable", M{"code": auth.TOTPCode(secret, step)})["recovery_codes"].([]any)
	tmp := login(pw)["temp_token"]
	call("POST /api/admin/auth/totp", M{"temp_token": tmp, "code": auth.TOTPCode(secret, step+1)}) // ager step replay
	tmp = login(pw)["temp_token"]
	call("POST /api/admin/auth/recovery", M{"temp_token": tmp, "code": codes[0]})

	// catalog
	cat := num(call("POST /api/admin/categories", M{"slug": "chal", "name": M{"bn": "চাল"}}), "id")
	call("PATCH /api/admin/categories/{id}", M{"sort_order": 2}, cat)
	call("DELETE /api/admin/categories/{id}", nil, cat)
	prod := num(call("POST /api/admin/products", M{"slug": "lal-chal", "name": M{"bn": "লাল চাল"}}), "id")
	call("PATCH /api/admin/products/{id}", M{"name": M{"bn": "চাল"}}, prod)
	variant := num(call("POST /api/admin/products/{id}/variants", M{"sku": "CHAL", "price": 10000}, prod), "id")
	call("PATCH /api/admin/variants/{id}", M{"price": 11000}, variant)
	img := num(upload("POST /api/admin/products/{id}/images", prod), "id")
	call("PATCH /api/admin/products/{id}/images/order", M{"ids": []int64{img}}, prod)
	call("DELETE /api/admin/images/{id}", nil, img)
	upload("POST /api/admin/uploads")

	// inventory
	call("POST /api/admin/batches", M{"variant_id": variant, "quantity": 20, "cost_price": 5000})
	call("POST /api/admin/inventory/adjust", M{"variant_id": variant, "change": -1, "reason": "wastage", "note": "x"})

	// order: checkout chhara DB te (COD pending, ek fulfillment, 2 ta item)
	vendor := id(`SELECT id FROM vendors WHERE shop_id = $1 AND is_house`, shopID)
	seed := func() (oid, fid, item int64) {
		tok := rand.Text()
		oid = id(`INSERT INTO orders (shop_id, order_number, public_token, idempotency_key, idempotency_hash, customer_name,
			customer_phone, recipient_name, recipient_phone, ship_district, ship_area, ship_address, subtotal, total,
			payment_method, payment_status, status, display_status)
			VALUES ($1, $2, $2, $2, '\x00', 'R', '+8801711000009', 'R', '+8801711000009', 'Dhaka', 'Dhanmondi', 'x',
			20000, 20000, 'cod', 'unpaid', 'pending', 'pending') RETURNING id`, shopID, tok)
		fid = id(`INSERT INTO order_fulfillments (shop_id, order_id, vendor_id, seq, status, subtotal, total)
			VALUES ($1, $2, $3, 1, 'open', 20000, 20000) RETURNING id`, shopID, oid, vendor)
		item = id(`INSERT INTO order_items (shop_id, order_id, fulfillment_id, vendor_id, variant_id, product_name, sku,
			unit_price, quantity, line_total) VALUES ($1, $2, $3, $4, $5, '{"bn":"প"}', 'CHAL', 10000, 2, 20000)
			RETURNING id`, shopID, oid, fid, vendor, variant)
		return oid, fid, item
	}
	order, ful, item := seed()
	_, other, _ := seed()
	call("POST /api/admin/orders/{id}/notes", M{"note": "phone korlam"}, order)
	call("PATCH /api/admin/orders/{id}/items", M{"items": []M{{"item_id": item, "quantity": 1}}, "note": "ekta kom"}, order)
	call("POST /api/admin/orders/{id}/transition", M{"to": "confirmed"}, order)
	call("POST /api/admin/print-links", M{"kind": "invoice", "order_ids": []int64{order}})
	call("POST /api/admin/fulfillments/{id}/pack", M{"items": []M{}}, ful)
	ship := num(call("POST /api/admin/fulfillments/{id}/shipments", M{"carrier": "steadfast"}, ful), "id")
	call("PATCH /api/admin/shipments/{id}", M{"status": "delivered"}, ship)
	call("POST /api/admin/fulfillments/{id}/transition", M{"to": "cancelled"}, other)

	// COD settlement: upore er delivered parcel
	cod := M{"received_at": "2026-01-02", "note": "x", "amount": 0, "fee": 0, "items": []M{{"shipment_id": ship, "collected": 0, "fee": 0}}}
	cod["carrier"] = "steadfast"
	settlement := num(call("POST /api/admin/cod-settlements", cod), "id")
	delete(cod, "carrier")
	call("PATCH /api/admin/cod-settlements/{id}", cod, settlement)

	// taka: delivered COD order er refund; gateway payment er settlement
	refund := num(call("POST /api/admin/orders/{id}/refunds", M{"amount": 100, "method": "cash", "reason": "x"}, order), "id")
	call("PATCH /api/admin/refunds/{id}", M{"status": "done"}, refund)
	paidOrder, _, _ := seed()
	payment := id(`INSERT INTO payments (shop_id, order_id, provider, tran_id, amount, status)
		VALUES ($1, $2, 'sslcommerz', 'T1', 20000, 'succeeded') RETURNING id`, shopID, paidOrder)
	call("PATCH /api/admin/payments/{id}/settlement", M{"settled_at": "2026-01-02", "settlement_ref": "B1"}, payment)

	// zone, coupon, review, complaint, privacy, block
	zone := num(call("POST /api/admin/delivery-zones", M{"name": M{"bn": "ঢাকা"}, "district": "Dhaka", "charge": 6000, "same_city": true}), "id")
	call("PATCH /api/admin/delivery-zones/{id}", M{"charge": 7000}, zone)
	coupon := num(call("POST /api/admin/coupons", M{"code": "EID", "kind": "fixed", "value": 100}), "id")
	call("PATCH /api/admin/coupons/{id}", M{"is_active": false}, coupon)
	review := id(`INSERT INTO reviews (shop_id, product_id, vendor_id, order_id, reviewer_name, rating)
		VALUES ($1, $2, $3, $4, 'R', 5) RETURNING id`, shopID, prod, vendor, order)
	id(`UPDATE products SET review_count = 1, rating_sum = 5 WHERE id = $1 RETURNING id`, prod)
	call("PATCH /api/admin/reviews/{id}", M{"is_hidden": true}, review)
	complaint := id(`INSERT INTO complaints (shop_id, name, phone, message) VALUES ($1, 'C', '+8801711000009', 'm')
		RETURNING id`, shopID)
	call("PATCH /api/admin/complaints/{id}", M{"status": "in_progress"}, complaint)
	user := id(`INSERT INTO users (shop_id, phone) VALUES ($1, '+8801711000001') RETURNING id`, shopID)
	privacy := id(`INSERT INTO privacy_requests (shop_id, user_id, phone, kind) VALUES ($1, $2, '+8801711000001', 'export')
		RETURNING id`, shopID, user)
	call("PATCH /api/admin/privacy-requests/{id}", M{"status": "done"}, privacy)
	call("POST /api/admin/blocked-phones", M{"phone": "01711000001", "reason": "x"})
	call("DELETE /api/admin/blocked-phones", M{"phone": "01711000001"})

	// staff
	other = num(call("POST /api/admin/staff", M{"email": "s@a.com", "name": "S", "role": "staff"}), "id")
	call("PATCH /api/admin/staff/{id}", M{"name": "S2"}, other)
	call("POST /api/admin/staff/{id}/reset", nil, other)

	// settings, translation, credential
	settings := func() M { return do("GET", "/api/admin/settings", "", nil) }
	s := settings()
	call("PUT /api/admin/settings/draft", M{"draft": s["draft"], "updated_at": s["updated_at"]})
	call("POST /api/admin/settings/publish", M{"updated_at": settings()["updated_at"]})
	call("POST /api/admin/settings/rollback", M{"version": 1, "updated_at": settings()["updated_at"]})
	call("POST /api/admin/settings/preview-token", nil)
	call("PUT /api/admin/translations/{locale}/{key}", M{"value": "ঝুড়িতে দিন"}, "bn", "cart.add")
	call("DELETE /api/admin/translations/{locale}/{key}", nil, "bn", "cart.add")
	call("PUT /api/admin/credentials/{provider}", M{"api_key": "k"}, "sms")

	for route := range adminRoutes {
		if !strings.HasPrefix(route, "GET ") && !covered[route] && auditExempt[route] == "" {
			t.Errorf("%s: audit er test nai; ei test e call jog koro, ba karon shoho auditExempt e", route)
		}
	}
	for route := range auditExempt {
		if _, ok := adminRoutes[route]; !ok || covered[route] {
			t.Errorf("auditExempt er purono row: %s", route)
		}
	}
}

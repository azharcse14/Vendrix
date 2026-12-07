package review_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"vendrix/backend/internal/dbtest"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/review"
	"vendrix/backend/internal/shop"
)

type fx struct {
	t    *testing.T
	d    *sql.DB
	a, b int64
	srv  http.Handler
	peer atomic.Int64 // protiti request alada IP, jate 10/minute limit e na pore
}

func (f *fx) id(q string, args ...any) int64 {
	f.t.Helper()
	var id int64
	if err := f.d.QueryRow(q, args...).Scan(&id); err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
	return id
}

func (f *fx) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := f.d.Exec(q, args...); err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
}

func newFx(t *testing.T) *fx {
	f := &fx{t: t, d: dbtest.New(t)}
	ids := map[string]int64{}
	for _, s := range []string{"a", "b"} {
		id, _, err := shop.Create(context.Background(), f.d, shop.Params{Slug: s, Prefix: "S" + strings.ToUpper(s), Domain: s + ".com",
			NameBn: "দোকান", OwnerEmail: "o@" + s + ".com", OwnerName: "O", Preset: "organic"})
		if err != nil {
			t.Fatal(err)
		}
		ids[s] = id
	}
	f.a, f.b = ids["a"], ids["b"]
	mux := http.NewServeMux()
	log := slog.New(slog.DiscardHandler)
	review.NewHandlers(f.d, log).Routes(mux, httpx.ShopFromHost(log, func(_ context.Context, domain string) (httpx.Shop, bool, error) {
		id, ok := ids[strings.TrimSuffix(domain, ".com")]
		return httpx.Shop{ID: id, Status: "active"}, ok, nil
	}))
	// admin: cookie er value = shop er slug (role check TestAdminRouteRoles e)
	review.NewHandlers(f.d, log).AdminRoutes(mux, httpx.AdminSession(log, func(ctx context.Context, tok string) (st httpx.Staff, err error) {
		st = httpx.Staff{ShopID: ids[tok], Role: "owner"}
		err = f.d.QueryRowContext(ctx, `SELECT id FROM staff WHERE shop_id = $1`, st.ShopID).Scan(&st.ID)
		return st, err
	}))
	f.srv = httpx.ClientIP("")(httpx.JSONErrors(mux))
	return f
}

// product: house vendor er product + ek variant.
func (f *fx) product(slug string) (product, variant int64) {
	v := f.id(`SELECT id FROM vendors WHERE shop_id = $1 AND is_house`, f.a)
	product = f.id(`INSERT INTO products (shop_id, vendor_id, slug, name) VALUES ($1, $2, $3, '{"bn":"চাল"}') RETURNING id`, f.a, v, slug)
	variant = f.id(`INSERT INTO product_variants (shop_id, product_id, vendor_id, sku, price) VALUES ($1, $2, $3, $4, 100) RETURNING id`,
		f.a, product, v, slug)
	return
}

type ord struct {
	id, fulfillment, vendor int64
	token                   string
}

// order: shop a er order, ek fulfillment (status) e variant gulo.
func (f *fx) order(status string, user any, variants ...int64) ord {
	o := ord{token: fmt.Sprintf("tok-%d", f.peer.Add(1))}
	o.id = f.id(`INSERT INTO orders (shop_id, order_number, public_token, idempotency_key, idempotency_hash, user_id,
		customer_name, customer_phone, recipient_name, recipient_phone, ship_district, ship_area, ship_address,
		subtotal, total, payment_method, status, display_status)
		VALUES ($1, $2, $2, $2, '\x00', $3, 'C', '+8801711000001', 'C', '+8801711000001', 'Dhaka', 'Banani', 'R', 100, 100,
		'cod', 'confirmed', 'confirmed') RETURNING id`, f.a, o.token, user)
	o.vendor = f.id(`SELECT id FROM vendors WHERE shop_id = $1 AND is_house`, f.a)
	o.fulfillment = f.id(`INSERT INTO order_fulfillments (shop_id, order_id, vendor_id, seq, status, subtotal, total)
		VALUES ($1, $2, $3, 1, $4, 100, 100) RETURNING id`, f.a, o.id, o.vendor, status)
	for _, v := range variants {
		f.item(o, v, "active")
	}
	return o
}

func (f *fx) item(o ord, variant int64, status string) {
	total := 100
	if status == "removed" {
		total = 0
	}
	f.exec(`INSERT INTO order_items (shop_id, order_id, fulfillment_id, vendor_id, variant_id, product_name, sku, unit_price,
		quantity, line_total, status) VALUES ($1, $2, $3, $4, $5, '{"bn":"চাল"}', 's', 100, 1, $6, $7)`,
		f.a, o.id, o.fulfillment, o.vendor, variant, total, status)
}

func body(o ord, product int64, rating any, comment, name string) map[string]any {
	return map[string]any{"order_token": o.token, "product_id": product, "rating": rating, "comment": comment, "reviewer_name": name}
}

type resp struct {
	code    int
	err     string
	fields  map[string]any
	out     map[string]any
	headers http.Header
}

func (f *fx) send(host, peer string, b any, hdr ...string) resp {
	var buf bytes.Buffer
	if s, ok := b.(string); ok {
		buf.WriteString(s)
	} else {
		json.NewEncoder(&buf).Encode(b)
	}
	r := httptest.NewRequest("POST", "/api/reviews", &buf)
	r.RemoteAddr = peer
	r.Header.Set("X-Shop-Host", host)
	if len(hdr) == 2 {
		r.Header.Set(hdr[0], hdr[1])
	}
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	res := resp{code: w.Code, headers: w.Header()}
	json.Unmarshal(w.Body.Bytes(), &res.out)
	if e, ok := res.out["error"].(map[string]any); ok {
		res.err, _ = e["code"].(string)
		res.fields, _ = e["fields"].(map[string]any)
	}
	return res
}

func (f *fx) post(b any, hdr ...string) resp {
	n := f.peer.Add(1)
	return f.send("a.com", fmt.Sprintf("10.0.%d.%d:1", n/250, n%250), b, hdr...)
}

func (f *fx) want(name string, r resp, code int, errCode string) {
	f.t.Helper()
	if r.code != code || r.err != errCode {
		f.t.Errorf("%s: %d %v, chai %d %s", name, r.code, r.out, code, errCode)
	}
}

// rating: products er (rating_sum, review_count).
func (f *fx) rating(product int64) [2]int {
	f.t.Helper()
	var v [2]int
	if err := f.d.QueryRow(`SELECT rating_sum, review_count FROM products WHERE id = $1`, product).Scan(&v[0], &v[1]); err != nil {
		f.t.Fatal(err)
	}
	return v
}

// TestReviewCreateIntegration (7.5, 8.14 item 1, 4, 6, 7, 9; 7.8): shudhu delivered, field er shima, token er path.
func TestReviewCreateIntegration(t *testing.T) {
	f := newFx(t)
	p, v := f.product("rice")
	other, ov := f.product("oil")

	for _, st := range []string{"open", "packed", "shipped", "cancelled", "returned"} {
		f.want(st, f.post(body(f.order(st, nil, v), p, 5, "", "R")), 409, "review_not_allowed")
	}
	removed := f.order("delivered", nil, ov)
	f.item(removed, v, "removed")
	f.want("removed item", f.post(body(removed, p, 5, "", "R")), 404, "not_found")
	o := f.order("delivered", nil, v)
	f.want("order e nai", f.post(body(o, other, 5, "", "R")), 404, "not_found")
	f.want("product nai", f.post(body(o, 999999, 5, "", "R")), 404, "not_found")
	bad := o
	for _, tok := range []string{"", "nai", "x\x00y"} {
		bad.token = tok
		f.want("token "+tok, f.post(body(bad, p, 5, "", "R")), 404, "not_found")
	}
	f.want("onno shop", f.send("b.com", "10.9.9.9:1", body(o, p, 5, "", "R")), 404, "not_found")

	for _, c := range []struct {
		field string
		body  any
	}{
		{"rating", body(o, p, 0, "", "R")},
		{"rating", body(o, p, 6, "", "R")},
		{"rating", body(o, p, 4.5, "", "R")},
		{"rating", body(o, p, "5", "", "R")},
		{"product_id", body(o, 0, 5, "", "R")},
		{"reviewer_name", body(o, p, 5, "", "   ")},
		{"reviewer_name", body(o, p, 5, "", "\u200d \u200c\u200d")}, // dekha jay emon kichu nai
		{"reviewer_name", body(o, p, 5, "", strings.Repeat("ক", 51))},
		{"reviewer_name", body(o, p, 5, "", "a\nb")},
		{"reviewer_name", body(o, p, 5, "", "a‮b")},
		{"comment", body(o, p, 5, strings.Repeat("ক", 1001), "R")},
		{"comment", body(o, p, 5, "a\tb", "R")},
		{"comment", body(o, p, 5, "a\rb", "R")},
		{"comment", body(o, p, 5, "a‮b", "R")},
		{"body", `{"order_token":"x","user_id":1}`},
		{"body", `{`},
	} {
		r := f.post(c.body)
		if r.code != 400 || r.err != "validation_failed" || r.fields[c.field] == nil {
			t.Errorf("%v: %d %v, chai 400 field %s", c.body, r.code, r.out, c.field)
		}
	}
	if n := f.id(`SELECT count(*) FROM reviews`); n != 0 || f.rating(p) != [2]int{} {
		t.Fatalf("bhul request e row %d, rating %v", n, f.rating(p))
	}

	// vendor_id order item er snapshot (Rule 13), user_id order er; updated_at na bodlay; CRLF → LF, joiner chole
	vendor := f.id(`INSERT INTO vendors (shop_id, slug, name) VALUES ($1, 'v2', '{"bn":"V"}') RETURNING id`, f.a)
	user := f.id(`INSERT INTO users (shop_id, phone) VALUES ($1, '+8801711000001') RETURNING id`, f.a)
	o2 := f.order("delivered", user)
	f.exec(`UPDATE order_fulfillments SET vendor_id = $1 WHERE id = $2`, vendor, o2.fulfillment)
	o2.vendor = vendor
	f.item(o2, v, "active")
	f.exec(`UPDATE products SET is_active = false, updated_at = '2020-01-01' WHERE id = $1`, p)
	comment := " " + strings.Repeat("ক", 498) + "\r\n" + "র‍্যা" + strings.Repeat("ক", 496) + "\r\n"
	r := f.post(body(o2, p, 4, comment, "  র‍্যাব  "), "Authorization", "Bearer purono")
	want := strings.TrimSpace(strings.ReplaceAll(comment, "\r\n", "\n"))
	if r.code != 201 || r.out["rating"] != 4.0 || r.out["comment"] != want || r.out["reviewer_name"] != "র‍্যাব" ||
		r.out["is_editable"] != true || len(r.out) != 4 || r.headers.Get("Cache-Control") != "no-store" {
		t.Fatalf("create: %d %v", r.code, r.out)
	}
	if n := f.id(`SELECT count(*) FROM reviews r JOIN products p ON p.id = r.product_id WHERE r.shop_id = $1 AND r.order_id = $2
		AND r.vendor_id = $3 AND r.user_id = $4 AND p.updated_at = '2020-01-01'`, f.a, o2.id, vendor, user); n != 1 {
		t.Error("vendor_id/user_id/updated_at bhul")
	}
	// guest, khali comment = NULL
	if r := f.post(body(o, p, 5, " \r\n ", "R")); r.code != 201 || r.out["comment"] != nil {
		t.Fatalf("guest: %d %v", r.code, r.out)
	}
	if n := f.id(`SELECT count(*) FROM reviews WHERE order_id = $1 AND user_id IS NULL AND comment IS NULL`, o.id); n != 1 {
		t.Error("guest row")
	}
	if got := f.rating(p); got != [2]int{9, 2} {
		t.Errorf("rating %v, chai 9/2", got)
	}

	// Q5: returned er por notun review na
	f.exec(`UPDATE order_fulfillments SET status = 'returned' WHERE id = $1`, o2.fulfillment)
	f.item(o2, ov, "active")
	f.want("returned e notun", f.post(body(o2, other, 5, "", "R")), 409, "review_not_allowed")
	if r := f.post(body(o2, p, 3, "", "R")); r.code != 200 {
		t.Errorf("returned e ager review edit: %d %v", r.code, r.out)
	}

	// 7.8: ek IP te minute e 10; window er shima porleo 21 e ekta 429
	limited := false
	for range 21 {
		if r := f.send("a.com", "10.8.8.8:1", `{`); r.code == 429 {
			limited = r.err == "rate_limited" && r.headers.Get("Retry-After") != ""
		}
	}
	if !limited {
		t.Error("429 rate_limited pawa jayni")
	}
}

// TestReviewEditIntegration (8.14 item 3, 7): ekoi POST e edit 30 din porjonto; rating er parthokko; lukano edit.
func TestReviewEditIntegration(t *testing.T) {
	f := newFx(t)
	p, v := f.product("rice")
	o := f.order("delivered", nil, v)
	f.want("create", f.post(body(o, p, 2, "bhalo na", "R")), 201, "")
	age := func(d string) { f.exec(`UPDATE reviews SET created_at = now() - $1::interval`, d) }

	age("29 days 23 hours")
	r := f.post(body(o, p, 5, "", "Rahim"))
	if r.code != 200 || r.out["rating"] != 5.0 || r.out["comment"] != nil || r.out["reviewer_name"] != "Rahim" || r.out["is_editable"] != true {
		t.Fatalf("edit: %d %v", r.code, r.out)
	}
	if got := f.rating(p); got != [2]int{5, 1} {
		t.Errorf("rating %v, chai 5/1", got)
	}
	f.want("kom rating", f.post(body(o, p, 1, "", "Rahim")), 200, "")
	if got := f.rating(p); got != [2]int{1, 1} {
		t.Errorf("rating %v, chai 1/1", got)
	}
	if n := f.id(`SELECT count(*) FROM reviews WHERE updated_at > created_at`); n != 1 {
		t.Error("updated_at")
	}

	age("30 days 1 minute")
	f.want("30 din par", f.post(body(o, p, 4, "", "R")), 409, "review_locked")
	if got := f.rating(p); got != [2]int{1, 1} {
		t.Errorf("lock er por rating %v", got)
	}

	// lukano review edit: lukano-i thake, product er rating bodlay na
	age("1 day")
	f.exec(`UPDATE reviews SET is_hidden = true`)
	f.exec(`UPDATE products SET rating_sum = 0, review_count = 0`)
	f.want("lukano edit", f.post(body(o, p, 5, "notun", "R")), 200, "")
	if n := f.id(`SELECT count(*) FROM reviews WHERE is_hidden AND rating = 5`); n != 1 || f.rating(p) != [2]int{} {
		t.Errorf("lukano: row %d rating %v", n, f.rating(p))
	}
}

// TestReviewConcurrentIntegration (8.14 item 6): ekoi order+product e parallel submit e ek row, 500 na.
func TestReviewConcurrentIntegration(t *testing.T) {
	f := newFx(t)
	p, v := f.product("rice")
	for round := range 3 {
		o := f.order("delivered", nil, v)
		var wg sync.WaitGroup
		var created, edited atomic.Int64
		start := make(chan struct{})
		for range 10 {
			wg.Go(func() {
				<-start
				switch r := f.post(body(o, p, 4, "", "R")); r.code {
				case 201:
					created.Add(1)
				case 200:
					edited.Add(1)
				default:
					t.Errorf("parallel: %d %v", r.code, r.out)
				}
			})
		}
		close(start)
		wg.Wait()
		if created.Load() != 1 || edited.Load() != 9 {
			t.Errorf("201 %d, 200 %d", created.Load(), edited.Load())
		}
		if n := f.id(`SELECT count(*) FROM reviews WHERE order_id = $1`, o.id); n != 1 {
			t.Errorf("row %d", n)
		}
		if got := f.rating(p); got != [2]int{4 * (round + 1), round + 1} {
			t.Errorf("rating %v", got)
		}
	}

	// edit × hide: je kramei hok, product er rating = dekha jawa review er jog (8.14 item 10)
	op, ov := f.product("oil")
	o := f.order("delivered", nil, ov)
	f.want("create", f.post(body(o, op, 3, "", "R")), 201, "")
	review := f.id(`SELECT id FROM reviews WHERE order_id = $1`, o.id)
	for round := range 10 {
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := range 8 {
			wg.Go(func() {
				<-start
				var r resp
				if i%2 == 0 {
					r = f.post(body(o, op, 1+(round+i/2)%5, "", "R"))
				} else {
					r = f.patch("a", review, map[string]any{"is_hidden": i%4 == 1})
				}
				if r.code != 200 {
					t.Errorf("edit x hide: %d %v", r.code, r.out)
				}
			})
		}
		close(start)
		wg.Wait()
		want := [2]int{}
		if err := f.d.QueryRow(`SELECT COALESCE(sum(rating), 0), count(*) FROM reviews WHERE product_id = $1 AND NOT is_hidden`,
			op).Scan(&want[0], &want[1]); err != nil {
			t.Fatal(err)
		}
		if got := f.rating(op); got != want {
			t.Fatalf("round %d: rating %v, chai %v", round, got, want)
		}
	}
}

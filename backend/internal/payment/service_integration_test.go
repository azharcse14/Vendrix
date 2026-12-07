package payment

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"vendrix/backend/internal/auth"
	"vendrix/backend/internal/cart"
	"vendrix/backend/internal/dbtest"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/order"
	"vendrix/backend/internal/shop"
)

const gatewayPage = "https://sandbox.sslcommerz.com/EasyCheckOut/abc"

var testKey = []byte("0123456789abcdef0123456789abcdef")

// payFx: shop "a" (online chalu, credential shoho), shop "b"; checkout ar /pay router er moto, gateway fake.
type payFx struct {
	t         *testing.T
	d         *sql.DB
	srv       http.Handler
	shop, vnd int64
	log       *bytes.Buffer

	mu    sync.Mutex
	forms []url.Values // protiti Session call er form
	down  bool         // gateway 500
	probe func(url.Values)

	svc        *Service
	valid      map[string]map[string]string // val_id → Validation er uttor; na thakle INVALID_TRANSACTION
	asked      []string                     // protiti Validation call er val_id
	onValidate func(valID string)           // uttor deoar age (gateway call cholche emon obostha)
	attempts   map[string][]string          // tran_id → Transaction Query te dekhano val_id gulo
	queried    []string                     // protiti Query call er tran_id
	onQuery    func(tranID string)
}

func newPayFx(t *testing.T) *payFx {
	t.Helper()
	f := &payFx{t: t, d: dbtest.New(t), log: &bytes.Buffer{}}
	for _, s := range []string{"a", "b"} {
		id, _, err := shop.Create(context.Background(), f.d, shop.Params{Slug: s, Prefix: "S" + strings.ToUpper(s),
			Domain: s + ".com", NameBn: "দোকান", OwnerEmail: "o@" + s + ".com", OwnerName: "O", Preset: "organic"})
		if err != nil {
			t.Fatal(err)
		}
		if s == "a" {
			f.shop = id
		}
	}
	f.exec(`UPDATE shop_settings SET published = jsonb_set(jsonb_set(published, '{checkout,otp_mode}', '"never"'),
		'{checkout,payment_methods}', '["cod","sslcommerz"]') WHERE shop_id = $1`, f.shop)
	f.vnd = f.id(`SELECT id FROM vendors WHERE shop_id = $1 AND is_house`, f.shop)
	for _, z := range []struct {
		area   any
		charge int64
	}{{"Dhanmondi", 6000}, {nil, 0}} {
		f.exec(`INSERT INTO delivery_zones (shop_id, name, district, area, charge, same_city)
			VALUES ($1, '{"bn":"এলাকা"}', 'Dhaka', $2, $3, true)`, f.shop, z.area, z.charge)
	}
	if err := shop.SetCredential(context.Background(), f.d, testKey, "a", "sslcommerz",
		[]byte(`{"store_id":"s","store_passwd":"pw-marker","sandbox":true}`)); err != nil {
		t.Fatal(err)
	}

	f.valid, f.attempts = map[string]map[string]string{}, map[string][]string{}
	client := fakeClient(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "merchantTransID") {
			f.query(w, r.URL.Query().Get("tran_id"))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/validator/") {
			f.validation(w, r.URL.Query().Get("val_id"))
			return
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		f.mu.Lock()
		f.forms = append(f.forms, r.PostForm)
		down, probe := f.down, f.probe
		f.mu.Unlock()
		if probe != nil {
			probe(r.PostForm)
		}
		if down {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"status": "SUCCESS", "GatewayPageURL": gatewayPage})
	})
	sv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"success":true,"hostname":"a.com"}`))
	}))
	t.Cleanup(sv.Close)

	log := slog.New(slog.NewTextHandler(&syncWriter{w: f.log}, nil))
	public := httpx.ShopFromHost(log, shop.NewResolver(f.d).Resolve)
	opt := httpx.OptionalCustomer(log, auth.LookupSession(f.d))
	wrap := func(h http.Handler) http.Handler { return public(opt(h)) }
	svc := &Service{DB: f.d, Log: log, Client: client, Key: testKey, Env: "local"}
	mux := http.NewServeMux()
	oh := order.NewHandlers(f.d, log, order.Guard{Turnstile: auth.Turnstile{URL: sv.URL, Secret: "x"}, ConfirmSecret: "test-confirm-secret-0123456789ab",
		StartPayment: svc.Checkout, OnlineMin: MinAmount, OnlineMax: MaxAmount})
	oh.Routes(mux, wrap)
	f.svc = svc
	h := NewHandlers(svc)
	now := time.Now()
	h.PayLimit.SetClock(func() time.Time { return now }) // window er shimay flake na
	h.GatewayLimit.SetClock(func() time.Time { return now })
	h.Routes(mux, wrap)
	// admin: session er bodole request context e staff (f.adm); role check route er
	pass := func(h http.Handler) http.Handler { return h }
	oh.AdminRoutes(mux, pass)
	h.AdminRoutes(mux, pass)
	f.srv = httpx.JSONErrors(mux)
	return f
}

type syncWriter struct {
	mu sync.Mutex
	w  *bytes.Buffer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

func (f *payFx) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := f.d.Exec(q, args...); err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
}

func (f *payFx) id(q string, args ...any) int64 {
	f.t.Helper()
	var n int64
	if err := f.d.QueryRow(q, args...).Scan(&n); err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
	return n
}

func (f *payFx) str(q string, args ...any) string {
	f.t.Helper()
	var s sql.NullString
	if err := f.d.QueryRow(q, args...).Scan(&s); err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
	return s.String
}

func (f *payFx) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.forms)
}

func (f *payFx) variant(sku string, price int64) int64 {
	f.t.Helper()
	p := f.id(`INSERT INTO products (shop_id, vendor_id, slug, name)
		VALUES ($1, $2, $3, jsonb_build_object('bn', 'পণ্য ' || $3)) RETURNING id`, f.shop, f.vnd, sku)
	return f.id(`INSERT INTO product_variants (shop_id, product_id, vendor_id, sku, price, stock)
		VALUES ($1, $2, $3, $4, $5, 100) RETURNING id`, f.shop, p, f.vnd, sku, price)
}

func (f *payFx) cart(variants ...int64) string {
	f.t.Helper()
	key, hash := cart.NewKey()
	id := f.id(`INSERT INTO carts (shop_id, session_key) VALUES ($1, $2) RETURNING id`, f.shop, hash)
	for i, v := range variants {
		f.exec(`INSERT INTO cart_items (shop_id, cart_id, variant_id, quantity, added_at)
			VALUES ($1, $2, $3, 1, now() + make_interval(secs => $4))`, f.shop, id, v, i)
	}
	return key
}

func (f *payFx) do(method, host, path, cartKey, idem string, body any) *httptest.ResponseRecorder {
	var b bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&b).Encode(body); err != nil {
			f.t.Error(err)
		}
	}
	r := httptest.NewRequest(method, path, &b)
	r.Header.Set("X-Shop-Host", host)
	if cartKey != "" {
		r.Header.Set("X-Cart-Key", cartKey)
	}
	if idem != "" {
		r.Header.Set("Idempotency-Key", idem)
	}
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, r)
	return rec
}

type orderOpt struct {
	method, area, email, phone string
	total                      int64
}

func body(o orderOpt) map[string]any {
	return map[string]any{
		"customer":       map[string]any{"name": "Rahim", "phone": o.phone, "email": o.email},
		"address":        map[string]any{"district": "Dhaka", "area": o.area, "line": "Road 10, House 5"},
		"payment_method": o.method, "expected_total": o.total, "consent": true, "turnstile_token": "tok",
	}
}

type placedRes struct {
	Token      string  `json:"public_token"`
	Status     string  `json:"status"`
	PaymentURL *string `json:"payment_url"`
}

func (f *payFx) decode(rec *httptest.ResponseRecorder, status int) placedRes {
	f.t.Helper()
	var p placedRes
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &p) != nil {
		f.t.Fatalf("%d chai %d: %s", rec.Code, status, rec.Body.String())
	}
	return p
}

var phones int

// online: notun online order (rice 500 taka + delivery 60), tar public_token ar id.
func (f *payFx) online(variant int64) (string, int64) {
	f.t.Helper()
	phones++
	p := f.decode(f.do("POST", "a.com", "/api/orders", f.cart(variant), rand.Text(), body(orderOpt{method: "sslcommerz",
		area: "Dhanmondi", phone: "+88018" + strings.Repeat("0", 6) + string(rune('0'+phones/10%10)) + string(rune('0'+phones%10)),
		total: 56000})), http.StatusCreated)
	return p.Token, f.id(`SELECT id FROM orders WHERE public_token = $1`, p.Token)
}

func (f *payFx) payments(orderID int64) string {
	f.t.Helper()
	return f.str(`SELECT string_agg(status, ',' ORDER BY id) FROM payments WHERE order_id = $1`, orderID)
}

// TestCheckoutOnlineIntegration (8.6 step 14, 18, 19; 8.9 "Shuru"; Q4, Q5): online order pending, payment row,
// commit er por Session, auto-cancel job, gateway fail e payment_url null, gateway er shima.
func TestCheckoutOnlineIntegration(t *testing.T) {
	f := newPayFx(t)
	rice, oil := f.variant("rice", 50000), f.variant("oil", 20000)

	// gateway call er shomoy row commit hoye geche ar order e kono lock nai (8.9 step 2)
	f.probe = func(form url.Values) {
		var id int64
		if err := f.d.QueryRow(`SELECT o.id FROM orders o JOIN payments p ON p.order_id = o.id WHERE p.tran_id = $1
			FOR UPDATE OF o, p NOWAIT`, form.Get("tran_id")).Scan(&id); err != nil {
			t.Errorf("Session er shomoy: %v", err)
		}
	}
	key, ck := rand.Text(), f.cart(rice, oil)
	b := body(orderOpt{method: "sslcommerz", area: "Dhanmondi", email: "rahim@example.com", phone: "01711000009", total: 76000})
	p := f.decode(f.do("POST", "a.com", "/api/orders", ck, key, b), http.StatusCreated)
	f.probe = nil
	if p.Status != "pending" || p.PaymentURL == nil || *p.PaymentURL != gatewayPage {
		t.Fatalf("response: %+v", p)
	}
	id := f.id(`SELECT id FROM orders WHERE public_token = $1`, p.Token)
	if got := f.str(`SELECT concat_ws('|', o.payment_status, o.confirm_token_hash IS NULL, p.provider, p.status, p.amount,
		p.reconcile_after BETWEEN p.created_at + interval '14 minutes' AND p.created_at + interval '16 minutes')
		FROM orders o JOIN payments p ON p.order_id = o.id WHERE o.id = $1`, id); got != "pending|t|sslcommerz|initiated|76000|t" {
		t.Errorf("order/payment row: %s", got)
	}
	if got := f.str(`SELECT string_agg(concat_ws('|', j.kind, j.max_attempts, j.dedupe_key = 'order.auto_cancel_unpaid:' || $1,
		j.run_at = o.placed_at + interval '30 minutes'), ',') FROM jobs j JOIN orders o ON o.id = $1
		WHERE j.kind LIKE 'order.auto_cancel%'`, id); got != "order.auto_cancel_unpaid|6|t|t" {
		t.Errorf("job: %s", got)
	}
	form := f.forms[0]
	for k, want := range map[string]string{"tran_id": f.str(`SELECT tran_id FROM payments WHERE order_id = $1`, id),
		"total_amount": "760.00", "cus_name": "Rahim", "cus_phone": "+8801711000009", "cus_email": "rahim@example.com",
		"cus_add1": "Road 10, House 5", "cus_city": "Dhaka", "product_name": "পণ্য rice, পণ্য oil"} {
		if form.Get(k) != want {
			t.Errorf("%s = %q, chai %q", k, form.Get(k), want)
		}
	}
	var v struct {
		PaymentStatus string `json:"payment_status"`
		CanPay        bool   `json:"can_pay"`
	}
	rec := f.do("GET", "a.com", "/api/orders/"+p.Token, "", "", nil)
	if json.Unmarshal(rec.Body.Bytes(), &v) != nil || v.PaymentStatus != "pending" || !v.CanPay {
		t.Errorf("view: %s", rec.Body.String())
	}

	// replay: ager order, payment_url null, notun payment ba call na
	if r := f.decode(f.do("POST", "a.com", "/api/orders", ck, key, b), http.StatusOK); r.PaymentURL != nil || f.calls() != 1 || f.payments(id) != "initiated" {
		t.Errorf("replay: %v, call %d, %s", r.PaymentURL, f.calls(), f.payments(id))
	}

	// Q5: cus_email er kram: customer → branding.email → noreply@<primary domain>
	f.exec(`UPDATE shop_settings SET published = jsonb_set(published, '{branding,email}', '"shop@a.com"') WHERE shop_id = $1`, f.shop)
	f.online(rice)
	f.exec(`UPDATE shop_settings SET published = published #- '{branding,email}' WHERE shop_id = $1`, f.shop)
	f.online(rice)
	if a, c := f.forms[1].Get("cus_email"), f.forms[2].Get("cus_email"); a != "shop@a.com" || c != "noreply@a.com" {
		t.Errorf("email fallback: %q %q", a, c)
	}

	// gateway fail: order thake, payment_url null, row initiated (reconcile dhorbe), log e password na
	f.down = true
	_, failed := f.online(rice)
	f.down = false
	if f.payments(failed) != "initiated" {
		t.Errorf("fail er row: %s", f.payments(failed))
	}
	if l := f.log.String(); !strings.Contains(l, "sslcommerz session") || strings.Contains(l, "pw-marker") {
		t.Errorf("log: %s", l)
	}

	// COD: payment row ba call na
	calls := f.calls()
	cod := f.decode(f.do("POST", "a.com", "/api/orders", f.cart(rice), rand.Text(),
		body(orderOpt{method: "cod", area: "Dhanmondi", phone: "01711000010", total: 56000})), http.StatusCreated)
	if cod.PaymentURL != nil || f.calls() != calls || f.id(`SELECT count(*) FROM payments p JOIN orders o ON o.id = p.order_id WHERE o.public_token = $1`, cod.Token) != 0 {
		t.Errorf("COD: %+v", cod)
	}

	// Q4: gateway er shima 10.00 – 500000.00; baire quote ar order 400 fields.payment_method, kichu save na
	for i, c := range []struct {
		price int64
		ok    bool
	}{{MinAmount - 1, false}, {MinAmount, true}, {MaxAmount, true}, {MaxAmount + 1, false}} {
		v := f.variant("edge"+string(rune('a'+i)), c.price)
		ck := f.cart(v)
		orders := f.id(`SELECT count(*) FROM orders`)
		q := f.do("POST", "a.com", "/api/checkout/quote", ck, "", map[string]string{"district": "Dhaka", "area": "Uttara",
			"payment_method": "sslcommerz", "phone": "01711000011"})
		o := f.do("POST", "a.com", "/api/orders", ck, rand.Text(),
			body(orderOpt{method: "sslcommerz", area: "Uttara", phone: "0171100002" + string(rune('0'+i)), total: c.price}))
		if c.ok {
			if q.Code != http.StatusOK || o.Code != http.StatusCreated {
				t.Errorf("%d: quote %d order %d %s", c.price, q.Code, o.Code, o.Body.String())
			}
			continue
		}
		for _, r := range []*httptest.ResponseRecorder{q, o} {
			if r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), `"payment_method"`) {
				t.Errorf("%d: %d %s", c.price, r.Code, r.Body.String())
			}
		}
		if f.id(`SELECT count(*) FROM orders`) != orders || f.id(`SELECT stock FROM product_variants WHERE id = $1`, v) != 100 {
			t.Errorf("%d: order ba stock bodleche", c.price)
		}
	}
}

// TestPayRetryIntegration (7.5, 7.8, 8.9 "Shuru"): ager initiated cancelled + notun row; shorto na mille 409;
// gateway ba credential fail e 200 null; token prti 10 minute e 5; ekshathe cheshtay ekta-i initiated.
func TestPayRetryIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	pay := func(host, token string) *httptest.ResponseRecorder {
		return f.do("POST", host, "/api/orders/"+token+"/pay", "", "", nil)
	}
	url := func(rec *httptest.ResponseRecorder) string {
		t.Helper()
		p := f.decode(rec, http.StatusOK)
		if rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Body.String(), `"payment_url"`) {
			t.Errorf("header/body: %v %s", rec.Header(), rec.Body.String())
		}
		if p.PaymentURL == nil {
			return ""
		}
		return *p.PaymentURL
	}

	token, id := f.online(rice)
	runAt := f.str(`SELECT run_at::text FROM jobs WHERE kind = 'order.auto_cancel_unpaid'`)
	if got := url(pay("a.com", token)); got != gatewayPage {
		t.Errorf("pay: %q", got)
	}
	// purono ta local cancelled, reconcile_after thake (purono tab er session jibonto); tran_id alada
	if got := f.str(`SELECT string_agg(status || ':' || (reconcile_after IS NOT NULL), ',' ORDER BY id) || '|' || count(DISTINCT tran_id)
		FROM payments WHERE order_id = $1`, id); got != "cancelled:true,initiated:true|2" {
		t.Errorf("row: %s", got)
	}
	if got := f.str(`SELECT string_agg(run_at::text, ',') FROM jobs WHERE kind = 'order.auto_cancel_unpaid'`); got != runAt {
		t.Errorf("/pay auto-cancel er shomoy barae na: %s → %s", runAt, got)
	}
	f.exec(`UPDATE orders SET payment_status = 'unpaid' WHERE id = $1`, id)
	f.down = true
	if got := url(pay("a.com", token)); got != "" || f.payments(id) != "cancelled,cancelled,initiated" {
		t.Errorf("gateway fail: %q %s", got, f.payments(id))
	}
	f.down = false

	rejected := func(name string, rec *httptest.ResponseRecorder, status int, code string) {
		t.Helper()
		if rec.Code != status || !strings.Contains(rec.Body.String(), `"`+code+`"`) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	rejected("ochena token", pay("a.com", rand.Text()), 404, "not_found")
	rejected("onno shop", pay("b.com", token), 404, "not_found")
	for name, q := range map[string]string{
		"cod":       `UPDATE orders SET payment_method = 'cod', payment_status = 'unpaid' WHERE id = $1`,
		"cancelled": `UPDATE orders SET status = 'cancelled', display_status = 'cancelled', cancelled_at = now() WHERE id = $1`,
		"paid":      `UPDATE orders SET payment_status = 'paid' WHERE id = $1`,
		"method bondho": `UPDATE shop_settings SET published = jsonb_set(published, '{checkout,payment_methods}', '["cod"]')
			WHERE shop_id = (SELECT shop_id FROM orders WHERE id = $1)`,
	} {
		token, id := f.online(rice)
		f.exec(q, id)
		calls := f.calls()
		rejected(name, pay("a.com", token), 409, "invalid_transition")
		if f.calls() != calls || f.payments(id) != "initiated" {
			t.Errorf("%s: call/row bodleche: %s", name, f.payments(id))
		}
		f.exec(`UPDATE shop_settings SET published = jsonb_set(published, '{checkout,payment_methods}', '["cod","sslcommerz"]') WHERE shop_id = $1`, f.shop)
	}

	// ekshathe: order lock, tai ekta-i initiated
	token, id = f.online(rice)
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if rec := pay("a.com", token); rec.Code != http.StatusOK {
				t.Errorf("race: %d %s", rec.Code, rec.Body.String())
			}
		})
	}
	wg.Wait()
	if got := f.id(`SELECT count(*) FILTER (WHERE status = 'initiated') * 100 + count(*) FROM payments WHERE order_id = $1`, id); got != 106 {
		t.Errorf("race row: %d", got)
	}
	// 6th: limit (token prti), onno token cholbe
	rec := pay("a.com", token)
	rejected("limit", rec, 429, "rate_limited")
	if rec.Header().Get("Retry-After") == "" {
		t.Error("Retry-After nai")
	}
	other, oid := f.online(rice)
	url(pay("a.com", other))

	// credential na thakle (ba pora na gele) 200 null
	f.exec(`DELETE FROM shop_credentials`)
	if got := url(pay("a.com", other)); got != "" || f.payments(oid) == "" {
		t.Errorf("credential nai: %q", got)
	}
}

package order_test

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/shop"
)

// Batch reconcile (11.8 item 5). Ei test ekhane, karon open qty er jonno order fixture lage.

// settingsAPI: admin settings route diye draft e batch_expiry boshiye ek write (publish ba rollback).
type settingsAPI struct {
	f     *checkoutFx
	srv   http.Handler
	owner httpx.Staff
}

func newSettingsAPI(f *checkoutFx) settingsAPI {
	mux := http.NewServeMux()
	shop.NewHandlers(f.d, slog.New(slog.DiscardHandler), "", nil).AdminRoutes(mux, func(h http.Handler) http.Handler { return h })
	return settingsAPI{f: f, srv: httpx.JSONErrors(mux), owner: f.staffAs("owner", 0)}
}

func (a settingsAPI) call(method, path, body string) (int, string) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r = r.WithContext(httpx.WithStaff(r.Context(), a.owner))
	w := httptest.NewRecorder()
	a.srv.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func (a settingsAPI) updatedAt() string {
	a.f.t.Helper()
	var res struct {
		UpdatedAt string `json:"updated_at"`
	}
	code, b := a.call("GET", "/api/admin/settings", "")
	if code != 200 || json.Unmarshal([]byte(b), &res) != nil {
		a.f.t.Fatalf("settings: %d %s", code, b)
	}
	return res.UpdatedAt
}

func (a settingsAPI) draft(batchExpiry bool) {
	a.f.t.Helper()
	v := `[]`
	if batchExpiry {
		v = `["batch_expiry"]`
	}
	a.f.exec(`UPDATE shop_settings SET draft = jsonb_set(draft, '{features}', $2::jsonb) WHERE shop_id = $1`, a.f.shop, v)
}

func (a settingsAPI) publish(batchExpiry bool) {
	a.f.t.Helper()
	a.draft(batchExpiry)
	if code, b := a.call("POST", "/api/admin/settings/publish", `{"updated_at":"`+a.updatedAt()+`"}`); code != 200 {
		a.f.t.Fatalf("publish: %d %s", code, b)
	}
}

// audit: shesh settings.<action> row er after.batch_reduced (key na thakle "").
func (a settingsAPI) audit(action string) string {
	a.f.t.Helper()
	var s sql.NullString
	if err := a.f.d.QueryRow(`SELECT after->>'batch_reduced' FROM audit_logs WHERE shop_id = $1 AND action = $2 ORDER BY id DESC LIMIT 1`,
		a.f.shop, "settings."+action).Scan(&s); err != nil {
		a.f.t.Fatal(err)
	}
	return s.String
}

// TestSettingsBatchReconcileIntegration (8.12, 11.8 item 5): batch_expiry off → on publish ar rollback e protiti
// variant er sum(batch remaining) = stock + open fulfillment er active qty porjonto namano, FIFO kram e (expire batch
// shoho); stock ar movement bodlay na; audit e variant onujayi poriman. on → on, on → off ar bhul request e kichu na;
// onno shop er batch na.
func TestSettingsBatchReconcileIntegration(t *testing.T) {
	f := newCheckout(t)
	f.batchExpiry(false)
	api := newSettingsAPI(f)

	// a: stock 5 + open 2 (confirmed) + 1 (pending) = 8; batch 4+5+3 = 12, beshi 4
	a := f.variant("a", 10000, 5)
	aNull := f.batchAt(a, 4, nil, 30)  // sobcheye purono, expiry nai: FIFO te shesh e
	aSoon := f.batchAt(a, 5, 3, 10)    // dwitiyo
	aExpired := f.batchAt(a, 3, -1, 1) // sobcheye notun maal, expire: age
	// b: batch stock er niche: haat na. c: stock 0, open nai: shob 0
	b := f.variant("b", 10000, 10)
	bBatch := f.batchAt(b, 4, nil, 0)
	c := f.variant("c", 10000, 0)
	c1, c2 := f.batchAt(c, 2, 5, 0), f.batchAt(c, 3, nil, 0)
	order := func(status, fstatus string, v, qty int64, removed bool) {
		f.seedOrder("cod", "unpaid", status, seedF{vendor: f.vnd, status: fstatus, items: [][2]int64{{v, qty}}, removed: removed})
	}
	order("confirmed", "open", a, 2, false)
	order("pending", "open", a, 1, false)
	// open na: gona hoy na
	order("confirmed", "packed", a, 7, false)
	order("cancelled", "cancelled", a, 7, false)
	order("confirmed", "open", a, 7, true)

	other := f.id(`SELECT id FROM shops WHERE slug = 'b'`)
	op := f.id(`INSERT INTO products (shop_id, vendor_id, slug, name) SELECT $1, id, 'x', '{"bn":"প"}' FROM vendors
		WHERE shop_id = $1 AND is_house RETURNING id`, other)
	ov := f.id(`INSERT INTO product_variants (shop_id, product_id, vendor_id, sku, price, stock, options)
		SELECT $1, $2, vendor_id, 'x', 1, 0, '{}' FROM products WHERE id = $2 RETURNING id`, other, op)
	otherBatch := f.id(`INSERT INTO inventory_batches (shop_id, variant_id, quantity_received, quantity_remaining)
		VALUES ($1, $2, 9, 9) RETURNING id`, other, ov)

	check := func(name string, want map[int64]int64) {
		t.Helper()
		for id, w := range want {
			if got := f.rem(id); got != w {
				t.Errorf("%s: batch %d remaining %d, chai %d", name, id, got, w)
			}
		}
	}
	untouched := map[int64]int64{aNull: 4, aSoon: 5, aExpired: 3, bBatch: 4, c1: 2, c2: 3, otherBatch: 9}

	api.publish(false) // off → off
	check("off → off", untouched)
	api.draft(true)
	if code, body := api.call("POST", "/api/admin/settings/publish", `{"updated_at":"2020-01-01T00:00:00.000000Z"}`); code != http.StatusConflict {
		t.Fatalf("purono updated_at: %d %s", code, body)
	}
	check("409", untouched)

	api.publish(true) // off → on
	check("off → on", map[int64]int64{aExpired: 0, aSoon: 4, aNull: 4, bBatch: 4, c1: 0, c2: 0, otherBatch: 9})
	want := `[{"qty": 4, "variant_id": ` + s(a) + `}, {"qty": 5, "variant_id": ` + s(c) + `}]`
	if got := api.audit("publish"); got != want {
		t.Errorf("audit batch_reduced: %s, chai %s", got, want)
	}
	for _, x := range []struct {
		name      string
		got, want int64
	}{
		{"stock", f.count(`SELECT sum(stock) FROM product_variants WHERE shop_id = $1`, f.shop), 15},
		{"movement nai", f.count(`SELECT count(*) FROM inventory_movements`), 0},
	} {
		if x.got != x.want {
			t.Errorf("%s: %d, chai %d", x.name, x.got, x.want)
		}
	}

	// on → on ar on → off: beshi thakleo haat na
	f.exec(`UPDATE inventory_batches SET quantity_remaining = 5 WHERE id = $1`, aSoon)
	api.publish(true)
	check("on → on", map[int64]int64{aSoon: 5})
	if got := api.audit("publish"); got != "" {
		t.Errorf("on → on audit: %s", got)
	}
	api.publish(false)
	check("on → off", map[int64]int64{aSoon: 5})

	// rollback off → on: history te on wala ager version
	v := f.count(`SELECT max(version) FROM settings_history WHERE shop_id = $1 AND data->'features' ? 'batch_expiry'`, f.shop)
	if code, body := api.call("POST", "/api/admin/settings/rollback", `{"version":`+s(v)+`,"updated_at":"`+api.updatedAt()+`"}`); code != 200 {
		t.Fatalf("rollback: %d %s", code, body)
	}
	check("rollback", map[int64]int64{aExpired: 0, aSoon: 4, aNull: 4, bBatch: 4})
	if got, want := api.audit("rollback"), `[{"qty": 1, "variant_id": `+s(a)+`}]`; got != want {
		t.Errorf("rollback audit: %s, chai %s", got, want)
	}

	// kichu komanor na thakle key nai
	api.publish(false)
	api.publish(true)
	if got := api.audit("publish"); got != "" {
		t.Errorf("komanor kichu nai: %s", got)
	}
}

// TestSettingsReconcilePackRaceIntegration (11.8 item 5): off obosthay pack cholar majhe off → on publish: publish
// pack er variant lock er jonno opekkha kore, tai packed qty batch e beshi thake na.
func TestSettingsReconcilePackRaceIntegration(t *testing.T) {
	f := newCheckout(t)
	f.batchExpiry(false)
	api := newSettingsAPI(f)
	api.draft(true)
	rice := f.variant("rice", 10000, 5)
	batch := f.batchAt(rice, 9, nil, 0) // stock 5 + open 4
	_, fids := f.seedOrder("cod", "unpaid", "confirmed", seedF{vendor: f.vnd, status: "open", items: [][2]int64{{rice, 4}}})
	st := f.staffAs("staff", 0)

	// pack ke batch_expiry porar por atkano: tar audit row er staff FK ei lock e opekkha kore.
	hold, err := f.d.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Rollback()
	if _, err := hold.ExecContext(f.ctx, `SELECT 1 FROM staff WHERE id = $1 FOR UPDATE`, st.ID); err != nil {
		t.Fatal(err)
	}
	// waiting: n ta session lock e opekkha korche, ba done e kichu eseche.
	waiting := func(n int64, done chan int) {
		t.Helper()
		for range 500 {
			if len(done) > 0 || f.count(`SELECT count(*) FROM pg_stat_activity
				WHERE datname = current_database() AND wait_event_type = 'Lock'`) >= n {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("%d ta lock waiter pawa gelo na", n)
	}
	packed, published := make(chan int, 1), make(chan int, 1)
	go func() { packed <- f.adm(st, "POST", packPath(fids[0]), noItems()).Code }()
	waiting(1, packed)
	body := `{"updated_at":"` + api.updatedAt() + `"}`
	go func() {
		code, _ := api.call("POST", "/api/admin/settings/publish", body)
		published <- code
	}()
	waiting(2, published)
	if err := hold.Rollback(); err != nil {
		t.Fatal(err)
	}
	if p, s := <-packed, <-published; p != 200 || s != 200 {
		t.Fatalf("pack %d, publish %d", p, s)
	}
	if got := f.rem(batch); got != 5 {
		t.Errorf("batch remaining %d, chai 5 (stock 5, open 0)", got)
	}
}

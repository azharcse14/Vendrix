package shop

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"vendrix/backend/internal/dbtest"
	"vendrix/backend/internal/httpx"
)

// TestPublicSettings (7.2, 9.2, v1.10): whitelist er block ache, vitorer setting (risk, otp_mode,
// sms_daily_cap, inventory, commission) nai; ochena notun block o nai.
func TestPublicSettings(t *testing.T) {
	full, err := DefaultSettings("organic", map[string]string{"bn": "সবুজ"})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(full, &m)
	m["notun_block"] = map[string]any{"secret": 1}
	full, _ = json.Marshal(m)

	pub, err := PublicSettings(full)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(pub)
	s := string(b)
	for _, want := range []string{`"branding"`, `"theme"`, `"locales"`, `"features"`, `"homepage"`, `"seo"`, `"integrations"`,
		`"payment_methods"`, `"return_window_days"`, `"show_vendor_name"`} {
		if !strings.Contains(s, want) {
			t.Errorf("%s nai: %s", want, s)
		}
	}
	for _, no := range []string{"risk", "otp_mode", "cod_confirmation", "auto_cancel", "sms_daily_cap", "inventory",
		"delivery_charge_mode", "default_commission_bps", "notun_block"} {
		if strings.Contains(s, no) {
			t.Errorf("%s public e: %s", no, s)
		}
	}
	if _, err := PublicSettings([]byte("{")); err == nil {
		t.Error("bhul JSON")
	}
}

// TestSettingsIsolationIntegration (Rule 3, 7.2): duita shop er host e nijer published settings ar version;
// draft public e na.
func TestSettingsIsolationIntegration(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	for _, p := range []Params{
		{Slug: "a", Prefix: "AA", Domain: "a.com", NameBn: "দোকান এ", OwnerEmail: "o@a.com", OwnerName: "A", Preset: "organic"},
		{Slug: "b", Prefix: "BB", Domain: "b.com", NameBn: "দোকান বি", OwnerEmail: "o@b.com", OwnerName: "B", Preset: "fashion"},
	} {
		if _, _, err := Create(ctx, d, p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Exec(`UPDATE shop_settings SET version = 7, draft = jsonb_set(draft, '{branding,name,bn}', '"খসড়া"')
		WHERE shop_id = (SELECT id FROM shops WHERE slug = 'b')`); err != nil {
		t.Fatal(err)
	}
	h := NewHandlers(d, slog.New(slog.DiscardHandler), "", testKey)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/settings", h.Settings)
	mux.HandleFunc("GET /api/settings/version", h.SettingsVersion)
	mux.HandleFunc("GET /api/policies/{kind}", h.Policy)
	srv := httpx.ShopFromHost(slog.New(slog.DiscardHandler), NewResolver(d).Resolve)(mux)
	get := func(host, path string) string {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("X-Shop-Host", host)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, r)
		if rec.Code != 200 {
			t.Fatalf("%s %s: %d %s", host, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	a, b := get("a.com", "/api/settings"), get("b.com", "/api/settings")
	if !strings.Contains(a, "দোকান এ") || strings.Contains(a, "দোকান বি") || !strings.Contains(a, "#1F5A32") {
		t.Errorf("a: %s", a)
	}
	if !strings.Contains(b, "দোকান বি") || strings.Contains(b, "খসড়া") || !strings.Contains(b, "#2A3480") {
		t.Errorf("b (draft public e na): %s", b)
	}
	if v := strings.TrimSpace(get("b.com", "/api/settings/version")); v != `{"version":7}` {
		t.Errorf("version: %s", v)
	}

	// Policy (v1.13): shop er nijer published lekha; settings payload e na; ochena kind 404.
	if _, err := d.Exec(`UPDATE shop_settings SET published = jsonb_set(published, '{policies,terms,bn}', '"এ এর শর্ত"')
		WHERE shop_id = (SELECT id FROM shops WHERE slug = 'a')`); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(a, "policies") {
		t.Errorf("settings e policies: %s", a)
	}
	if p := get("a.com", "/api/policies/terms"); !strings.Contains(p, `"body":"এ এর শর্ত"`) {
		t.Errorf("a terms: %s", p)
	}
	if p := get("b.com", "/api/policies/terms"); !strings.Contains(p, policyPlaceholder) {
		t.Errorf("b terms: %s", p)
	}
	if p := get("a.com", "/api/policies/faq"); !strings.Contains(p, `"body":""`) {
		t.Errorf("faq: %s", p)
	}
	r := httptest.NewRequest("GET", "/api/policies/about", nil)
	r.Header.Set("X-Shop-Host", "a.com")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, r)
	if rec.Code != 404 {
		t.Errorf("about: %d", rec.Code)
	}

	// Admin (7.7, Rule 3): shop session er; a er owner b er draft, history ba row dekhe na, bodlay na.
	ids := map[string]httpx.Staff{}
	for _, slug := range []string{"a", "b"} {
		st := httpx.Staff{Role: "owner"}
		if err := d.QueryRow(`SELECT shop_id, id FROM staff WHERE email = $1`, "o@"+slug+".com").Scan(&st.ShopID, &st.ID); err != nil {
			t.Fatal(err)
		}
		ids[slug] = st
	}
	adm := http.NewServeMux()
	h.AdminRoutes(adm, func(h http.Handler) http.Handler { return h })
	f := &adminFx{t: t, d: d, srv: adm, a: ids["a"], b: ids["b"]}
	f.publish(f.b)
	before := f.state(f.b.ShopID)
	if cur := f.get(f.a); cur.Version != 1 || field(cur.Draft, "branding", "name", "bn") != "দোকান এ" {
		t.Errorf("admin a: %+v", cur)
	}
	if versions, _, _ := f.history(f.a); len(versions) != 0 {
		t.Errorf("a er history te: %v", versions)
	}
	cur := f.get(f.a)
	f.fail("b er version", f.a, "POST", "/api/admin/settings/rollback", map[string]any{"version": 7, "updated_at": cur.UpdatedAt}, 404)
	f.save(f.a, map[string]any{"branding.tagline": map[string]any{"bn": "এ"}})
	f.publish(f.a)
	set(cur.Draft, "branding.logo_key", "shops/"+itoa(f.b.ShopID)+"/logo.png")
	f.fail("b er chobi", f.a, "PUT", "/api/admin/settings/draft",
		map[string]any{"draft": cur.Draft, "updated_at": f.get(f.a).UpdatedAt}, 400, `"branding.logo_key":"invalid"`)
	if got := f.state(f.b.ShopID); got != before {
		t.Errorf("a er kaje b bodlalo:\n%s\n%s", before, got)
	}

	// translation (7.7): a er owner b er override dekhe na, muchte ba bodlate pare na.
	f.noContent(f.b, "PUT", "/api/admin/translations/bn/cart.add", map[string]any{"value": "বি এর লেখা"})
	before = f.state(f.b.ShopID) + f.translationRows(f.b.ShopID)
	if code, body := f.call(f.a, "GET", "/api/admin/translations?locale=bn", nil); code != 200 || !strings.Contains(body, `"overrides":{}`) {
		t.Errorf("a er translation: %d %s", code, body)
	}
	f.noContent(f.a, "DELETE", "/api/admin/translations/bn/cart.add", nil)
	f.noContent(f.a, "PUT", "/api/admin/translations/bn/cart.add", map[string]any{"value": "এ এর লেখা"})
	f.noContent(f.a, "DELETE", "/api/admin/translations/bn/cart.add", nil)
	if got := f.state(f.b.ShopID) + f.translationRows(f.b.ShopID); got != before {
		t.Errorf("a er translation kaje b bodlalo:\n%s\n%s", before, got)
	}

	// credential (11.8 item 9): a er owner b er row list e dekhe na, ekoi provider set korleo b er row bodlay na.
	f.noContent(f.b, "PUT", "/api/admin/credentials/sms", `{"api_key":"b-key"}`)
	rows := func(shopID int64) string {
		return f.str(`SELECT coalesce(jsonb_agg(to_jsonb(c) ORDER BY provider), '[]')::text FROM shop_credentials c WHERE shop_id = $1`, shopID) +
			f.state(shopID) + f.str(`SELECT count(*)::text FROM jobs WHERE shop_id = $1`, shopID)
	}
	before = rows(f.b.ShopID)
	if code, body := f.call(f.a, "GET", "/api/admin/credentials", nil); code != 200 || body != `{"items":[]}` {
		t.Errorf("a er credential list: %d %s", code, body)
	}
	f.noContent(f.a, "PUT", "/api/admin/credentials/sms", `{"api_key":"a-key"}`)
	if got := rows(f.b.ShopID); got != before {
		t.Errorf("a er credential kaje b bodlalo:\n%s\n%s", before, got)
	}
	for _, c := range []struct {
		st   httpx.Staff
		want string
	}{{f.a, `{"api_key":"a-key"}`}, {f.b, `{"api_key":"b-key"}`}} {
		if got, err := Credential(ctx, d, testKey, c.st.ShopID, "sms"); err != nil || string(got) != c.want {
			t.Errorf("shop %d: %q %v", c.st.ShopID, got, err)
		}
	}
}

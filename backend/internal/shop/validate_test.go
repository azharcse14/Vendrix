package shop

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"vendrix/backend/internal/order"
)

// settingsDoc: shop 1 er DefaultSettings map hishebe.
func settingsDoc(t *testing.T, preset string) map[string]any {
	t.Helper()
	b, err := DefaultSettings(preset, map[string]string{"bn": "সবুজ বাজার", "en": "Sobuj Bazar"})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

type remove struct{}

// set: dotted path e man boshay (array index na); remove{} hole key muche.
func set(m map[string]any, path string, v any) {
	keys := strings.Split(path, ".")
	for _, k := range keys[:len(keys)-1] {
		next, ok := m[k].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[k] = next
		}
		m = next
	}
	if _, ok := v.(remove); ok {
		delete(m, keys[len(keys)-1])
		return
	}
	m[keys[len(keys)-1]] = v
}

// validate: shop 1 er default e ekta bodol kore ValidateSettings.
func validate(t *testing.T, path string, v any) ([]byte, map[string]string) {
	t.Helper()
	m := settingsDoc(t, "organic")
	set(m, path, v)
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return ValidateSettings(1, b)
}

// noNulls: save e null key bad jete pare; tulonar age duita theke muche.
func noNulls(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			if e != nil {
				out[k] = noNulls(e)
			}
		}
		return out
	case []any:
		out := []any{}
		for _, e := range x {
			out = append(out, noNulls(e))
		}
		return out
	}
	return v
}

func sameJSON(t *testing.T, in, out []byte) {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(in, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out, &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(noNulls(a), noNulls(b)) {
		t.Errorf("bodle gelo:\n in %s\nout %s", in, out)
	}
}

func banner(key string, link any) map[string]any {
	return map[string]any{"image_key": key, "alt": map[string]any{"bn": "চাল"}, "link": link}
}

func repeat(n int, f func(i int) any) []any {
	out := []any{}
	for i := range n {
		out = append(out, f(i))
	}
	return out
}

// TestSettingsValidate (9.2 v1.54, 11.8 item 4): DefaultSettings (3 preset; dev-seed er shop eita-i) ar purono
// history er shape pass kore; baki protiti niyom er field ar code.
func TestSettingsValidate(t *testing.T) {
	for name := range presets {
		in, _ := json.Marshal(settingsDoc(t, name))
		out, bad := ValidateSettings(1, in)
		if bad != nil {
			t.Fatalf("%s default: %v", name, bad)
		}
		sameJSON(t, in, out)
	}

	// M1 er shape (v1.13 er age): policies nai; banano o hoy na. Optional block chhara o chole.
	old := settingsDoc(t, "organic")
	delete(old, "policies")
	for _, drop := range [][]string{{}, {"features", "homepage", "seo", "integrations"}} {
		for _, k := range drop {
			delete(old, k)
		}
		in, _ := json.Marshal(old)
		out, bad := ValidateSettings(1, in)
		if bad != nil {
			t.Fatalf("purono %v: %v", drop, bad)
		}
		sameJSON(t, in, out)
		for _, k := range append(drop, "policies") {
			if strings.Contains(string(out), `"`+k+`"`) {
				t.Errorf("%s banano holo: %s", k, out)
			}
		}
	}
	// Faka object, array ar false thake (omitempty te hariye jay na).
	out, _ := validate(t, "locales.bangla_digits", false)
	for _, want := range []string{`"bangla_digits":false`, `"tagline":{}`, `"banners":[]`, `"features":[]`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("%s nai: %s", want, out)
		}
	}

	// Normalize: phone E.164, "" → null, key er case DB reader er moto.
	m := settingsDoc(t, "organic")
	set(m, "branding.phone", "০১৭১২-৩৪৫৬৭৮")
	set(m, "branding.whatsapp", "8801812345678")
	set(m, "branding.email", "")
	set(m, "branding.logo_key", "")
	set(m, "branding.social.facebook", "")
	set(m, "integrations.ga4_id", "")
	set(m, "checkout.OTP_Mode", "all")
	set(m, "checkout.otp_mode", remove{})
	in, _ := json.Marshal(m)
	out, bad := ValidateSettings(1, in)
	if bad != nil {
		t.Fatalf("normalize: %v", bad)
	}
	s := string(out)
	for _, want := range []string{`"phone":"+8801712345678"`, `"whatsapp":"+8801812345678"`, `"otp_mode":"all"`} {
		if !strings.Contains(s, want) {
			t.Errorf("%s nai: %s", want, s)
		}
	}
	// Optional string er "" bad; localized object er "" (policy en) thake.
	for _, no := range []string{`"email"`, `"logo_key"`, `"facebook"`, `"ga4_id"`, "OTP_Mode"} {
		if strings.Contains(s, no) {
			t.Errorf("%s ache: %s", no, s)
		}
	}
	// DB reader (order.loadSettings) er type e porano jay.
	var read struct {
		Checkout order.Settings `json:"checkout"`
	}
	if err := json.Unmarshal(out, &read); err != nil {
		t.Fatal(err)
	}
	if c := read.Checkout; c.OTPMode != "all" || c.Risk.CODAmountOver != 300000 || c.Risk.MaxOrdersPerHour != 3 || c.AutoCancelHours != 24 {
		t.Errorf("order.Settings: %+v", c)
	}

	r := func(n int) string { return strings.Repeat("ক", n) }
	slug := func(i int) any { return fmt.Sprintf("s-%d", i) }
	longKey := "shops/1/" + strings.Repeat("a", 188) + ".png" // 200
	valid := []struct {
		path string
		v    any
	}{
		{"branding.name.bn", r(100)},
		{"branding.tagline", map[string]any{"bn": r(200), "en": ""}},
		{"branding.address.bn", "বাড়ি ১\r\n\tরোড ২"},
		{"branding.address.en", r(500)},
		{"branding.dbid_number", r(50)},
		{"branding.email", "hello@example.com"},
		{"branding.logo_key", "shops/1/uploads/Ab_9.png"},
		{"branding.favicon_key", longKey},
		{"seo.og_image_key", "shops/1/og.jpeg"},
		{"seo.description.bn", "এক\nদুই"},
		{"seo.noindex", false},
		{"theme.radius", 0},
		{"theme.radius", 24},
		{"theme.colors.primary", "#abcdef"},
		{"theme.fonts.heading", "Tiro Bangla"},
		{"features", []any{"unit_pricing", "variable_weight", "batch_expiry", "certification"}},
		{"locales.enabled", []any{"bn"}},
		{"locales.default", "en"},
		{"checkout.otp_mode", "never"},
		{"checkout.otp_mode", "all_cod"},
		{"checkout.cod_confirmation", "none"},
		{"checkout.auto_cancel_unconfirmed_hours", 1},
		{"checkout.auto_cancel_unconfirmed_hours", 168},
		{"checkout.risk.cod_amount_over", 0},
		{"checkout.risk.max_orders_per_hour", 100},
		{"checkout.sms_daily_cap", 10},
		{"checkout.sms_daily_cap", 10000},
		{"checkout.return_window_days", 0},
		{"checkout.return_window_days", 30},
		{"inventory.expiry_alert_days", 0},
		{"inventory.expiry_alert_days", 365},
		{"marketplace.delivery_charge_mode", "per_vendor"},
		{"marketplace.default_commission_bps", 10000},
		{"homepage.banners", repeat(10, func(int) any { return banner("shops/1/b.jpg", "/c/chal") })},
		{"homepage.banners", []any{map[string]any{"image_key": "shops/1/b.jpg"}}},
		{"homepage.featured_category_slugs", repeat(12, slug)},
		{"homepage.featured_product_slugs", []any{strings.Repeat("a", 80)}},
		{"policies.terms.bn", "ক\n" + r(19998)},
	}
	for _, c := range valid {
		if _, bad := validate(t, c.path, c.v); bad != nil {
			t.Errorf("%s = %.60v: %v", c.path, c.v, bad)
		}
	}

	invalid := []struct {
		path  string
		v     any
		field string
		code  string
	}{
		{"branding.name.bn", "  ", "branding.name.bn", "required"},
		{"branding.name", remove{}, "branding.name.bn", "required"},
		{"branding", remove{}, "branding.name.bn", "required"},
		{"branding.name.bn", r(101), "branding.name.bn", "too_long"},
		{"branding.name.en", r(101), "branding.name.en", "too_long"},
		{"branding.name.fr", "x", "branding.name.fr", "invalid"},
		{"branding.name.bn", "ক\nখ", "branding.name.bn", "invalid"},
		{"branding.tagline.bn", r(201), "branding.tagline.bn", "too_long"},
		{"branding.tagline.bn", "ক\x00", "branding.tagline.bn", "invalid"},
		{"branding.address.bn", r(501), "branding.address.bn", "too_long"},
		{"branding.address.bn", "ক\x00", "branding.address.bn", "invalid"},
		{"branding.address.bn", "ক\x1b", "branding.address.bn", "invalid"},
		{"branding.dbid_number", r(51), "branding.dbid_number", "too_long"},
		{"branding.bfsa_number", "1\n2", "branding.bfsa_number", "invalid"},
		{"branding.phone", "12345", "branding.phone", "invalid_phone"},
		{"branding.whatsapp", "+1 712 345 678", "branding.whatsapp", "invalid_phone"},
		{"branding.email", "hello", "branding.email", "invalid"},
		{"branding.email", "<a@b.com>", "branding.email", "invalid"},
		{"branding.email", "Ami <a@b.com>", "branding.email", "invalid"},
		{"branding.email", "a@b.com, c@d.com", "branding.email", "invalid"},
		{"branding.email", strings.Repeat("a", 250) + "@b.com", "branding.email", "too_long"},
		{"branding.logo_key", "shops/2/l.png", "branding.logo_key", "invalid"},
		{"branding.logo_key", "shops/10/l.png", "branding.logo_key", "invalid"},
		{"branding.logo_key", "shops/1/../2/l.png", "branding.logo_key", "invalid"},
		{"branding.logo_key", "shops/1/l.svg", "branding.logo_key", "invalid"},
		{"branding.logo_key", "shops/1/l.webp", "branding.logo_key", "invalid"},
		{"branding.logo_key", "shops/1/l x.png", "branding.logo_key", "invalid"},
		{"branding.logo_key", "https://x.com/shops/1/l.png", "branding.logo_key", "invalid"},
		{"branding.favicon_key", "shops/1/a" + longKey[8:], "branding.favicon_key", "invalid"},
		{"seo.og_image_key", "shops/2/og.jpg", "seo.og_image_key", "invalid"},
		{"seo.title.bn", r(201), "seo.title.bn", "too_long"},
		{"seo.description.en", r(501), "seo.description.en", "too_long"},
		{"theme", remove{}, "theme.preset", "required"},
		{"theme.preset", remove{}, "theme.preset", "required"},
		{"theme.preset", "x", "theme.preset", "invalid"},
		{"theme.colors.tint", remove{}, "theme.colors.tint", "required"},
		{"theme.colors.surface", "#FFFFFF", "theme.colors.surface", "invalid"},
		{"theme.colors.primary", "red", "theme.colors.primary", "invalid"},
		{"theme.colors.primary", "#12345", "theme.colors.primary", "invalid"},
		{"theme.colors.primary", "#1234567", "theme.colors.primary", "invalid"},
		{"theme.fonts.heading", "Comic Sans", "theme.fonts.heading", "invalid"},
		{"theme.fonts.body", remove{}, "theme.fonts.body", "required"},
		{"theme.radius", remove{}, "theme.radius", "required"},
		{"theme.radius", -1, "theme.radius", "out_of_range"},
		{"theme.radius", 25, "theme.radius", "out_of_range"},
		{"features", []any{"size_chart"}, "features.0", "invalid"},
		{"features", []any{nil}, "features.0", "invalid"},
		{"features", []any{"unit_pricing", "unit_pricing"}, "features.1", "invalid"}, // v1.60
		{"locales.enabled", []any{"bn", "bn"}, "locales.enabled", "invalid"},
		{"locales.enabled", []any{"bn", "en", "en"}, "locales.enabled", "invalid"},
		{"locales", remove{}, "locales.default", "required"},
		{"locales.enabled", []any{"en"}, "locales.enabled", "invalid"},
		{"locales.enabled", []any{"bn", "fr"}, "locales.enabled", "invalid"},
		{"locales.enabled", remove{}, "locales.enabled", "required"},
		{"locales.default", "fr", "locales.default", "invalid"},
		{"locales.default", remove{}, "locales.default", "required"},
		{"checkout", remove{}, "checkout.otp_mode", "required"},
		// v1.66 (9.2): cod, sslcommerz er khali na, duplicate chhara list (ager "shudhu cod" M10 porjonto)
		{"checkout.payment_methods", []any{"cod", "bkash"}, "checkout.payment_methods", "invalid"},
		{"checkout.payment_methods", []any{"cod", "cod"}, "checkout.payment_methods", "invalid"},
		{"checkout.payment_methods", []any{}, "checkout.payment_methods", "invalid"},
		{"checkout.payment_methods", remove{}, "checkout.payment_methods", "required"},
		{"checkout.otp_mode", "x", "checkout.otp_mode", "invalid"},
		{"checkout.cod_confirmation", "all_cod", "checkout.cod_confirmation", "invalid"},
		{"checkout.cod_confirmation", remove{}, "checkout.cod_confirmation", "required"},
		{"checkout.auto_cancel_unconfirmed_hours", 0, "checkout.auto_cancel_unconfirmed_hours", "out_of_range"},
		{"checkout.auto_cancel_unconfirmed_hours", 169, "checkout.auto_cancel_unconfirmed_hours", "out_of_range"},
		{"checkout.risk", remove{}, "checkout.risk.cod_amount_over", "required"},
		{"checkout.risk.cod_amount_over", -1, "checkout.risk.cod_amount_over", "out_of_range"},
		{"checkout.risk.new_phone_amount_over", -1, "checkout.risk.new_phone_amount_over", "out_of_range"},
		{"checkout.risk.new_phone_amount_over", remove{}, "checkout.risk.new_phone_amount_over", "required"},
		{"checkout.risk.max_orders_per_hour", 0, "checkout.risk.max_orders_per_hour", "out_of_range"},
		{"checkout.risk.max_orders_per_hour", 101, "checkout.risk.max_orders_per_hour", "out_of_range"},
		{"checkout.sms_daily_cap", 0, "checkout.sms_daily_cap", "out_of_range"},
		{"checkout.sms_daily_cap", 9, "checkout.sms_daily_cap", "out_of_range"},
		{"checkout.sms_daily_cap", 10001, "checkout.sms_daily_cap", "out_of_range"},
		{"checkout.sms_daily_cap", remove{}, "checkout.sms_daily_cap", "required"},
		{"checkout.return_window_days", -1, "checkout.return_window_days", "out_of_range"},
		{"checkout.return_window_days", 31, "checkout.return_window_days", "out_of_range"},
		{"checkout.risk.cod_amount_over", 1.5, "checkout.risk.cod_amount_over", "invalid"},
		{"checkout.sms_daily_cap", "500", "checkout.sms_daily_cap", "invalid"},
		{"inventory", remove{}, "inventory.expiry_alert_days", "required"},
		{"inventory.expiry_alert_days", -1, "inventory.expiry_alert_days", "out_of_range"},
		{"inventory.expiry_alert_days", 366, "inventory.expiry_alert_days", "out_of_range"},
		{"marketplace", remove{}, "marketplace.delivery_charge_mode", "required"},
		{"marketplace.delivery_charge_mode", "x", "marketplace.delivery_charge_mode", "invalid"},
		{"marketplace.default_commission_bps", -1, "marketplace.default_commission_bps", "out_of_range"},
		{"marketplace.default_commission_bps", 10001, "marketplace.default_commission_bps", "out_of_range"},
		{"marketplace.default_commission_bps", remove{}, "marketplace.default_commission_bps", "required"},
		{"homepage.announcement.bn", r(201), "homepage.announcement.bn", "too_long"},
		{"homepage.banners", repeat(11, func(int) any { return banner("shops/1/b.jpg", nil) }), "homepage.banners", "too_many"},
		{"homepage.banners", []any{map[string]any{}}, "homepage.banners.0.image_key", "required"},
		{"homepage.banners", []any{nil}, "homepage.banners.0.image_key", "required"},
		{"homepage.banners", []any{banner("shops/1/b.jpg", nil), banner("shops/2/b.jpg", nil)}, "homepage.banners.1.image_key", "invalid"},
		{"homepage.banners", []any{map[string]any{"image_key": "shops/1/b.jpg", "alt": map[string]any{"bn": r(201)}}}, "homepage.banners.0.alt.bn", "too_long"},
		{"homepage.featured_category_slugs", repeat(13, slug), "homepage.featured_category_slugs", "too_many"},
		{"homepage.featured_product_slugs", repeat(13, slug), "homepage.featured_product_slugs", "too_many"},
		{"homepage.featured_category_slugs", []any{"Chal"}, "homepage.featured_category_slugs.0", "invalid"},
		{"homepage.featured_product_slugs", []any{strings.Repeat("a", 81)}, "homepage.featured_product_slugs.0", "invalid"},
		{"homepage.featured_product_slugs", []any{"a", "a"}, "homepage.featured_product_slugs.1", "invalid"},
		{"integrations.ga4_id", "G-1", "integrations.ga4_id", "invalid"},
		{"integrations.facebook_pixel_id", "1", "integrations.facebook_pixel_id", "invalid"},
		{"policies.about", map[string]any{"bn": "x"}, "policies.about", "invalid"}, // faq v1.67 theke thik kind
		{"policies.faq.en", r(20001), "policies.faq.en", "too_long"},
		{"policies.terms.fr", "x", "policies.terms.fr", "invalid"},
		{"policies.terms.en", r(20001), "policies.terms.en", "too_long"},
		{"policies.privacy.bn", "ক\x00", "policies.privacy.bn", "invalid"},
	}
	for _, c := range invalid {
		out, bad := validate(t, c.path, c.v)
		if bad[c.field] != c.code || out != nil {
			t.Errorf("%s = %.60v: chai %s=%s, pelam %v", c.path, c.v, c.field, c.code, bad)
		}
	}

	// Strict decode: ochena key (je kono jaygay), object na, pore ar kichu.
	for _, path := range []string{"notun", "branding.notun", "theme.fonts.mono", "checkout.risk.notun", "seo.notun", "branding.social.youtube"} {
		if out, bad := validate(t, path, "x"); bad == nil || out != nil {
			t.Errorf("ochena key %s pass", path)
		}
	}
	full, _ := json.Marshal(settingsDoc(t, "organic"))
	for _, raw := range []string{"", "null", "[]", `"x"`, "{", "{}", string(full) + "{}", string(full) + "x"} {
		if out, bad := ValidateSettings(1, []byte(raw)); bad == nil || out != nil {
			t.Errorf("%.40q pass", raw)
		}
	}
}

// TestSettingsLinkValidation (14.2 test 37, 9.2 v1.5): banner link `/...` ba `https://`; social shudhu `https://`.
func TestSettingsLinkValidation(t *testing.T) {
	bad := []string{
		"//x", "///x", `/\x`, `/\/x`, `\\x`, "/\tx", "/\t/x", "/\n/x", "/a\rb", "/\x00x", "/\x7fx", "/\u0085x", " //x", " /x",
		"javascript:alert(1)", "JavaScript:alert(1)", "data:text/html,x", "mailto:a@b.com", "http://x.com", "HTTP://x.com",
		"x.com", "c/chal", "?q=1", "https:", "https://", "https:/x", "https:///x", "https://:443/x", `https://a.com\@b.com`,
		"https://a\tb.com", "https://a b.com", "https://x.com/\n", "/%zz",
	}
	check := func(path, field, link, want string) {
		t.Helper()
		var v any = link
		if path == "homepage.banners" {
			v = []any{banner("shops/1/b.jpg", link)}
		}
		out, got := validate(t, path, v)
		if want == "" {
			if got != nil {
				t.Errorf("%s %q: %v", field, link, got)
			}
			return
		}
		if got[field] != want || out != nil {
			t.Errorf("%s %q: chai %s, pelam %v", field, link, want, got)
		}
	}
	long := "/" + strings.Repeat("a", 499)
	for _, l := range bad {
		check("homepage.banners", "homepage.banners.0.link", l, "invalid")
	}
	for _, l := range []string{"/", "/c/chal", "/p/red-rice?x=1#y", "https://x.com/a?b=1", "https://facebook.com", long} {
		check("homepage.banners", "homepage.banners.0.link", l, "")
	}
	check("homepage.banners", "homepage.banners.0.link", long+"a", "too_long")

	for _, key := range []string{"branding.social.facebook", "branding.social.instagram"} {
		for _, l := range append(bad, "/c/chal", "/") {
			check(key, key, l, "invalid")
		}
		check(key, key, "https://facebook.com/sobuj", "")
		check(key, key, "https://x.com/"+strings.Repeat("a", 487), "too_long")
	}
}

package auth_test

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// TestAdminMeShopIntegration (7.7 v1.54, 11.8 item 10): GET /api/admin/me er shop protiti staff role e nijer shop er
// published branding.name, theme ar bangla_digits; draft, onno shop ar baki settings na; theme na thakle null,
// bangla_digits na thakle true.
func TestAdminMeShopIntegration(t *testing.T) {
	f := newStaffFixture(t)
	a, b := f.shops["a.com"], f.shops["b.com"]
	f.exec(t, `UPDATE shop_settings SET published = jsonb_set(jsonb_set(jsonb_set(published,
		'{branding,name}', '{"bn":"প্রকাশিত","en":"Published"}'), '{theme,colors,primary}', '"#112233"'),
		'{locales,bangla_digits}', 'false'),
		draft = jsonb_set(jsonb_set(draft, '{branding,name}', '{"bn":"খসড়া"}'), '{theme,colors,primary}', '"#999999"')
		WHERE shop_id = $1`, a)

	me := func(shopID, staffID int64) (shop map[string]any, body string) {
		t.Helper()
		tok := rand.Text()
		f.exec(t, `INSERT INTO sessions (shop_id, token_hash, subject_type, staff_id, stage, expires_at)
			VALUES ($1, $2, 'staff', $3, 'active', now() + interval '1 hour')`, shopID, hashOf(tok), staffID)
		rec := f.cookieReq("GET", "/api/admin/me", tok, nil)
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("me Cache-Control %q", rec.Header().Get("Cache-Control"))
		}
		var out struct {
			Shop map[string]any `json:"shop"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || len(out.Shop) != 3 {
			t.Fatalf("me: %d %s", rec.Code, rec.Body.String())
		}
		return out.Shop, rec.Body.String()
	}
	check := func(role string, shop map[string]any, nameBn, primary string, digits bool) {
		t.Helper()
		name, _ := shop["name"].(map[string]any)
		theme, _ := shop["theme"].(map[string]any)
		colors, _ := theme["colors"].(map[string]any)
		if name["bn"] != nameBn || colors["primary"] != primary || theme["fonts"] == nil || theme["radius"] == nil ||
			shop["bangla_digits"] != digits {
			t.Errorf("%s: shop %v", role, shop)
		}
	}

	shop, body := me(a, f.owner["a"])
	check("owner", shop, "প্রকাশিত", "#112233", false)
	for _, s := range []string{"checkout", "sms_daily_cap", "খসড়া", "#999999"} {
		if strings.Contains(body, s) {
			t.Errorf("/me te %q: %s", s, body)
		}
	}
	for _, role := range []string{"admin", "staff", "vendor_owner", "vendor_staff"} {
		var id int64
		if err := f.d.QueryRow(`INSERT INTO staff (shop_id, vendor_id, email, name, password_hash, role, must_change_password)
			VALUES ($1, CASE WHEN $2::text LIKE 'vendor%' THEN (SELECT id FROM vendors WHERE shop_id = $1 AND is_house) END,
			$2 || '@a.com', $2, 'x', $2, false) RETURNING id`, a, role).Scan(&id); err != nil {
			t.Fatal(err)
		}
		shop, _ := me(a, id)
		check(role, shop, "প্রকাশিত", "#112233", false)
	}

	shop, _ = me(b, f.owner["b"])
	check("onno shop", shop, "দোকান", "#1F5A32", true)

	f.exec(t, `UPDATE shop_settings SET published = published - 'theme' - 'locales' WHERE shop_id = $1`, b)
	shop, _ = me(b, f.owner["b"])
	if v, ok := shop["theme"]; !ok || v != nil || shop["bangla_digits"] != true {
		t.Errorf("theme ar locales chhara: %v", shop)
	}
}

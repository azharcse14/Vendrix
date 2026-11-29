package shop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/notify"
)

// noContent: 204 ar faka body chai.
func (f *adminFx) noContent(st httpx.Staff, method, path string, body any) {
	f.t.Helper()
	if code, b := f.call(st, method, path, body); code != http.StatusNoContent || b != "" {
		f.t.Fatalf("%s %s: %d %s", method, path, code, b)
	}
}

func (f *adminFx) translationRows(shopID int64) string {
	f.t.Helper()
	return f.str(`SELECT coalesce(jsonb_agg(jsonb_build_array(locale, key, value) ORDER BY locale, key), '[]')::text
		FROM translations WHERE shop_id = $1`, shopID)
}

// TestAdminTranslationIntegration (7.7, 8.16 v1.54, 11.8 item 1, 8; v1.57): override list, set, delete; version
// barhe, updated_at na; audit e key ar lekha; bhul locale, key, value 400 ar kichu bodlay na; sms.* er placeholder
// ar unit shima shop er naam shoho.
func TestAdminTranslationIntegration(t *testing.T) {
	f := newAdminFx(t)
	const base = "/api/admin/translations"
	type listRes struct {
		Overrides   map[string]string `json:"overrides"`
		SMSDefaults map[string]string `json:"sms_defaults"`
	}
	list := func(locale string) listRes {
		t.Helper()
		code, b := f.call(f.a, "GET", base+"?locale="+locale, nil)
		var res listRes
		if code != http.StatusOK || json.Unmarshal([]byte(b), &res) != nil || res.Overrides == nil {
			t.Fatalf("list %s: %d %s", locale, code, b)
		}
		return res
	}
	for _, locale := range []string{"bn", "en"} {
		if res := list(locale); len(res.Overrides) != 0 || !reflect.DeepEqual(res.SMSDefaults, notify.SMSDefaults(locale)) {
			t.Errorf("shuru %s: %+v", locale, res)
		}
	}
	r := httptest.NewRequest("GET", base+"?locale=bn", nil)
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, r.WithContext(httpx.WithStaff(r.Context(), f.a)))
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control: %q", cc)
	}

	// set, bodol, ekoi value abar: protibar version + 1, updated_at na; value trim
	start := f.get(f.a)
	const path = base + "/bn/cart.add"
	for _, v := range []string{"  ব্যাগে নিন \n", "ঝুড়িতে নিন", "ঝুড়িতে নিন"} {
		f.noContent(f.a, "PUT", path, map[string]any{"value": v})
		if v == "  ব্যাগে নিন \n" {
			if got := list("bn").Overrides; !reflect.DeepEqual(got, map[string]string{"cart.add": "ব্যাগে নিন"}) {
				t.Errorf("trim: %q", got)
			}
		}
	}
	if cur := f.get(f.a); cur.Version != 4 || cur.UpdatedAt != start.UpdatedAt {
		t.Errorf("tinbar set: version %d, updated_at %s (age %s)", cur.Version, cur.UpdatedAt, start.UpdatedAt)
	}
	if bn, en := list("bn").Overrides, list("en").Overrides; bn["cart.add"] != "ঝুড়িতে নিন" || len(en) != 0 {
		t.Errorf("list: %v %v", bn, en)
	}
	// translation save publish er conflict banay na (11.8 item 1)
	pub := f.ok(f.a, "POST", "/api/admin/settings/publish", map[string]any{"updated_at": start.UpdatedAt})
	if pub.Version != 5 {
		t.Errorf("publish: %+v", pub)
	}
	f.noContent(f.a, "DELETE", path, nil)
	if cur := f.get(f.a); cur.Version != 6 || cur.UpdatedAt != pub.UpdatedAt || len(list("bn").Overrides) != 0 {
		t.Errorf("delete: version %d, updated_at %s", cur.Version, cur.UpdatedAt)
	}
	// row na thakle 204, version ar audit na
	before := f.state(f.a.ShopID) + f.translationRows(f.a.ShopID)
	f.noContent(f.a, "DELETE", path, nil)
	if got := f.state(f.a.ShopID) + f.translationRows(f.a.ShopID); got != before {
		t.Errorf("na thaka key delete:\n%s\n%s", before, got)
	}

	// audit (v1.57): entity translation, entity_id NULL, before/after {locale, key, value}
	row := func(before, after any) []any { return []any{float64(f.a.ID), "translation", nil, before, after} }
	val := func(v string) map[string]any { return map[string]any{"locale": "bn", "key": "cart.add", "value": v} }
	for action, want := range map[string][]any{
		"translation.set": {row(nil, val("ব্যাগে নিন")), row(val("ব্যাগে নিন"), val("ঝুড়িতে নিন")),
			row(val("ঝুড়িতে নিন"), val("ঝুড়িতে নিন"))},
		"translation.delete": {row(val("ঝুড়িতে নিন"), nil)},
	} {
		var got []any
		raw := f.str(`SELECT jsonb_agg(jsonb_build_array(staff_id, entity_type, entity_id, before, after) ORDER BY id)::text
			FROM audit_logs WHERE shop_id = $1 AND action = $2`, f.a.ShopID, action)
		if err := json.Unmarshal([]byte(raw), &got); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %s", action, raw)
		}
	}

	// bhul request: 400, kichu bodlay na
	before = f.state(f.a.ShopID) + f.translationRows(f.a.ShopID)
	long := "a." + strings.Repeat("b", 99) // 101
	for _, p := range []string{"admin.nav.home", "cart", "Cart.add", "cart..add", "cart.add.", ".cart.add", "cart-x.add",
		"cart.%20add", long, "sms.delivered", "sms.otp.x"} {
		for _, method := range []string{"PUT", "DELETE"} {
			f.fail(method+" "+p, f.a, method, base+"/bn/"+p, map[string]any{"value": "ক {code}"}, 400, `"key":"invalid"`)
		}
	}
	for _, method := range []string{"PUT", "DELETE"} {
		f.fail(method+" fr", f.a, method, base+"/fr/cart.add", map[string]any{"value": "ক"}, 400, `"locale":"invalid"`)
	}
	for _, q := range []string{"", "?locale=fr"} {
		f.fail("GET "+q, f.a, "GET", base+q, nil, 400, `"locale":"invalid"`)
	}
	for _, c := range []struct{ name, key, value, code string }{
		{"khali", "cart.add", "", "required"},
		{"shudhu space", "cart.add", " \n\t ", "required"},
		{"1001 rune", "cart.add", strings.Repeat("ক", 1001), "too_long"},
		{"tab", "cart.add", "a\tb", "invalid"},
		{"CR", "cart.add", "a\r\nb", "invalid"},
		{"NUL", "cart.add", "a\x00b", "invalid"},
		{"otp code nai", "sms.otp", "কোড", "missing_placeholder"},
		{"shipped tracking nai", "sms.shipped", "{number} {link}", "missing_placeholder"},
		{"ochena placeholder", "sms.cancelled", "{number} {x}", "invalid"},
		{"sms lomba", "sms.cancelled", "{number}" + strings.Repeat("ক", 122), "too_long"},
	} {
		f.fail(c.name, f.a, "PUT", base+"/bn/"+c.key, map[string]any{"value": c.value}, 400, `"value":"`+c.code+`"`)
	}
	f.fail("value nai", f.a, "PUT", path, `{}`, 400, `"value":"required"`)
	f.fail("ochena body field", f.a, "PUT", path, `{"value":"ক","x":1}`, 400, `"body":"invalid"`)
	f.fail("bhul JSON", f.a, "PUT", path, `{`, 400, `"body":"invalid"`)
	if got := f.state(f.a.ShopID) + f.translationRows(f.a.ShopID); got != before {
		t.Errorf("bhul request e bodlalo:\n%s\n%s", before, got)
	}

	// shima: 100 okkhor er key, 1000 rune, newline; UI key er placeholder server dekhe na (11.8 item 8)
	f.noContent(f.a, "PUT", base+"/bn/"+long[:100], map[string]any{"value": strings.Repeat("ক", 1000)})
	f.noContent(f.a, "PUT", base+"/bn/error.out_of_stock", map[string]any{"value": "এক\nদুই"})
	f.noContent(f.a, "PUT", base+"/en/sms.otp", map[string]any{"value": "Code {code}"})
	f.noContent(f.a, "DELETE", base+"/en/sms.otp", nil)

	// sms er dairgho shop er naam (locale, khali hole bn) diye (8.16 v1.54)
	name := func(bn, en string) {
		t.Helper()
		if _, err := f.d.Exec(`UPDATE shops SET name = jsonb_build_object('bn', $2::text, 'en', $3::text) WHERE id = $1`,
			f.a.ShopID, bn, en); err != nil {
			t.Fatal(err)
		}
	}
	value := map[string]any{"value": "{shop}{number}"}
	for _, c := range []struct {
		bn, en, locale string
		ok             bool
	}{
		{"ক", strings.Repeat("x", 147), "en", true},
		{"ক", strings.Repeat("x", 148), "en", false},
		{strings.Repeat("x", 147), "", "en", true},
		{strings.Repeat("x", 148), "", "en", false},
		{strings.Repeat("ক", 121), "x", "bn", true},
		{strings.Repeat("ক", 122), "x", "bn", false},
	} {
		name(c.bn, c.en)
		p := base + "/" + c.locale + "/sms.cancelled"
		if c.ok {
			f.noContent(f.a, "PUT", p, value)
		} else {
			f.fail("shop er naam "+c.locale, f.a, "PUT", p, value, 400, `"value":"too_long"`)
		}
	}

	// ek shathe 8 ta set: protiti te ekbar kore version
	v := f.get(f.a).Version
	if got := f.race(8, f.a, "PUT", path, map[string]any{"value": "ক"}); got[http.StatusNoContent] != 8 {
		t.Errorf("race: %v", got)
	}
	if got := f.get(f.a).Version; got != v+8 {
		t.Errorf("race version: %d, chai %d", got, v+8)
	}
}

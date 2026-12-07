package shop

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"vendrix/backend/internal/dbtest"
	"vendrix/backend/internal/httpx"
)

// adminFx: duita shop (a, b) ar tader owner; admin route staff context diye (session cmd/api te).
type adminFx struct {
	t    *testing.T
	d    *sql.DB
	srv  http.Handler
	a, b httpx.Staff
}

func newAdminFx(t *testing.T) *adminFx {
	t.Helper()
	f := &adminFx{t: t, d: dbtest.New(t)}
	for slug, st := range map[string]*httpx.Staff{"a": &f.a, "b": &f.b} {
		id, _, err := Create(context.Background(), f.d, Params{Slug: slug, Prefix: strings.ToUpper(slug + slug), Domain: slug + ".com",
			NameBn: "দোকান " + slug, OwnerEmail: "o@" + slug + ".com", OwnerName: "Owner " + slug, Preset: "organic"})
		if err != nil {
			t.Fatal(err)
		}
		*st = httpx.Staff{ShopID: id, Role: "owner"}
		if err := f.d.QueryRow(`SELECT id FROM staff WHERE shop_id = $1`, id).Scan(&st.ID); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	NewHandlers(f.d, slog.New(slog.DiscardHandler), previewSecret, testKey).AdminRoutes(mux, func(h http.Handler) http.Handler { return h })
	f.srv = httpx.JSONErrors(mux)
	return f
}

// call: body string hole hubohu, na hole JSON.
func (f *adminFx) call(st httpx.Staff, method, path string, body any) (int, string) {
	var b bytes.Buffer
	switch v := body.(type) {
	case nil:
	case string:
		b.WriteString(v)
	default:
		if err := json.NewEncoder(&b).Encode(v); err != nil {
			f.t.Error(err)
		}
	}
	r := httptest.NewRequest(method, path, &b)
	r = r.WithContext(httpx.WithStaff(r.Context(), st))
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	return w.Code, strings.TrimSpace(w.Body.String())
}

type settingsRes struct {
	Draft     map[string]any    `json:"draft"`
	Published map[string]any    `json:"published"`
	Version   int               `json:"version"`
	UpdatedAt string            `json:"updated_at"`
	Warnings  []ContrastWarning `json:"warnings"`
}

// ok: 200 chai, body parse.
func (f *adminFx) ok(st httpx.Staff, method, path string, body any) settingsRes {
	f.t.Helper()
	code, b := f.call(st, method, path, body)
	var res settingsRes
	if code != http.StatusOK || json.Unmarshal([]byte(b), &res) != nil {
		f.t.Fatalf("%s %s: %d %s", method, path, code, b)
	}
	return res
}

func (f *adminFx) get(st httpx.Staff) settingsRes {
	f.t.Helper()
	return f.ok(st, "GET", "/api/admin/settings", nil)
}

// save: ekhon er draft e edit kore PUT.
func (f *adminFx) save(st httpx.Staff, edit map[string]any) settingsRes {
	f.t.Helper()
	cur := f.get(st)
	for path, v := range edit {
		set(cur.Draft, path, v)
	}
	return f.ok(st, "PUT", "/api/admin/settings/draft", map[string]any{"draft": cur.Draft, "updated_at": cur.UpdatedAt})
}

func (f *adminFx) publish(st httpx.Staff) settingsRes {
	f.t.Helper()
	return f.ok(st, "POST", "/api/admin/settings/publish", map[string]any{"updated_at": f.get(st).UpdatedAt})
}

// fail: status, code ar (dile) fields er ekta jora.
func (f *adminFx) fail(name string, st httpx.Staff, method, path string, body any, status int, want ...string) {
	f.t.Helper()
	code, b := f.call(st, method, path, body)
	if code != status {
		f.t.Errorf("%s: %d %s", name, code, b)
		return
	}
	for _, w := range want {
		if !strings.Contains(b, w) {
			f.t.Errorf("%s: %s e %s nai", name, b, w)
		}
	}
}

func (f *adminFx) str(q string, args ...any) string {
	f.t.Helper()
	var s sql.NullString
	if err := f.d.QueryRow(q, args...).Scan(&s); err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
	return s.String
}

// state: shop er settings, history, shop er naam ar audit; bhul request e hubohu eki thaka chai.
func (f *adminFx) state(shopID int64) string {
	f.t.Helper()
	return f.str(`SELECT jsonb_build_array(to_jsonb(s), (SELECT name FROM shops WHERE id = $1),
		(SELECT count(*) FROM settings_history WHERE shop_id = $1), (SELECT count(*) FROM audit_logs WHERE shop_id = $1))::text
		FROM shop_settings s WHERE shop_id = $1`, shopID)
}

func (f *adminFx) jsonMap(q string, args ...any) map[string]any {
	f.t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(f.str(q, args...)), &m); err != nil {
		f.t.Fatal(err)
	}
	return m
}

func field(m map[string]any, path ...string) any {
	var v any = m
	for _, k := range path {
		o, _ := v.(map[string]any)
		v = o[k]
	}
	return v
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// audits: ek action er row gulo "staff:entity:id before after" (11.8 item 2: puro document na).
func (f *adminFx) audits(shopID int64, action string) string {
	f.t.Helper()
	return f.str(`SELECT string_agg(concat_ws(' ', staff_id || ':' || entity_type || ':' || entity_id, coalesce(before::text, '-'), after::text), '; ' ORDER BY id)
		FROM audit_logs WHERE shop_id = $1 AND action = $2`, shopID, action)
}

// race: n ta ek-i request ek shathe; status → koyta.
func (f *adminFx) race(n int, st httpx.Staff, method, path string, body any) map[int]int {
	var wg sync.WaitGroup
	var mu sync.Mutex
	got := map[int]int{}
	for range n {
		wg.Go(func() {
			code, _ := f.call(st, method, path, body)
			mu.Lock()
			defer mu.Unlock()
			got[code]++
		})
	}
	wg.Wait()
	return got
}

// TestSettingsDraftIntegration (7.7, 9.2, 11.8 item 1; 14.2 test 37): draft normalize hoye save, published ar
// version bodlay na, contrast warning; purono updated_at 409; bhul draft 400 ar kichu bodlay na; duijon ek shathe
// save korle ekjon.
func TestSettingsDraftIntegration(t *testing.T) {
	f := newAdminFx(t)
	cur := f.get(f.a)
	if cur.Version != 1 || !reflect.DeepEqual(cur.Draft, cur.Published) || field(cur.Draft, "branding", "name", "bn") != "দোকান a" {
		t.Fatalf("shuru: %+v", cur)
	}
	if _, err := time.Parse(time.RFC3339Nano, cur.UpdatedAt); err != nil {
		t.Errorf("updated_at: %q", cur.UpdatedAt)
	}
	// thik rong e warnings faka array
	code, b := f.call(f.a, "PUT", "/api/admin/settings/draft", map[string]any{"draft": cur.Draft, "updated_at": cur.UpdatedAt})
	if code != 200 || !strings.Contains(b, `"warnings":[]`) {
		t.Fatalf("na bodlano draft: %d %s", code, b)
	}

	res := f.save(f.a, map[string]any{"branding.phone": "01711000001", "theme.colors.text": "#FBFBF6"})
	if field(res.Draft, "branding", "phone") != "+8801711000001" {
		t.Errorf("normalize: %v", field(res.Draft, "branding", "phone"))
	}
	if !slices.ContainsFunc(res.Warnings, func(w ContrastWarning) bool {
		return w.Code == "theme.low_contrast" && w.Foreground == "text" && w.Background == "background" && w.Ratio == 1
	}) {
		t.Errorf("warnings: %+v", res.Warnings)
	}
	after := f.get(f.a)
	if !reflect.DeepEqual(after.Draft, res.Draft) || !reflect.DeepEqual(after.Published, cur.Published) || after.Version != 1 ||
		after.UpdatedAt != res.UpdatedAt || res.UpdatedAt == cur.UpdatedAt {
		t.Errorf("save er por: %+v", after)
	}
	if got := f.str(`SELECT updated_by::text FROM shop_settings WHERE shop_id = $1`, f.a.ShopID); got != itoa(f.a.ID) {
		t.Errorf("updated_by: %s", got)
	}
	who := itoa(f.a.ID) + ":settings:" + itoa(f.a.ShopID)
	// DefaultSettings er null key normalize e bad gele "bodol" na
	if got, want := f.audits(f.a.ShopID, "settings.draft"),
		who+` - {"changed": []}; `+who+` - {"changed": ["branding", "theme"]}`; got != want {
		t.Errorf("audit: %s", got)
	}

	before := f.state(f.a.ShopID)
	body := func(edit map[string]any) map[string]any {
		cur := f.get(f.a)
		for path, v := range edit {
			set(cur.Draft, path, v)
		}
		return map[string]any{"draft": cur.Draft, "updated_at": cur.UpdatedAt}
	}
	const path = "/api/admin/settings/draft"
	f.fail("purono updated_at", f.a, "PUT", path, map[string]any{"draft": after.Draft, "updated_at": cur.UpdatedAt}, 409, `"code":"settings_conflict"`)
	f.fail("updated_at nai", f.a, "PUT", path, map[string]any{"draft": after.Draft}, 409, `"code":"settings_conflict"`)
	f.fail("banner link", f.a, "PUT", path, body(map[string]any{"homepage.banners": []any{map[string]any{
		"image_key": "shops/" + itoa(f.a.ShopID) + "/b.jpg", "link": `/\evil.com`}}}), 400,
		`"code":"validation_failed"`, `"homepage.banners.0.link":"invalid"`)
	f.fail("social link", f.a, "PUT", path, body(map[string]any{"branding.social.facebook": "javascript:alert(1)"}), 400,
		`"branding.social.facebook":"invalid"`)
	f.fail("onno shop er chobi", f.a, "PUT", path, body(map[string]any{"branding.logo_key": "shops/" + itoa(f.b.ShopID) + "/logo.png"}), 400,
		`"branding.logo_key":"invalid"`)
	f.fail("ochena key", f.a, "PUT", path, body(map[string]any{"checkout.otp_modes": "never"}), 400, `"draft":"invalid"`)
	f.fail("draft nai", f.a, "PUT", path, map[string]any{"updated_at": after.UpdatedAt}, 400, `"draft":"invalid"`)
	f.fail("ochena body field", f.a, "PUT", path, `{"published":{}}`, 400, `"body":"invalid"`)
	f.fail("JSON na", f.a, "PUT", path, `x`, 400, `"body":"invalid"`)
	f.fail("boro body", f.a, "PUT", path, `{"updated_at":"`+strings.Repeat("a", httpx.MaxBody)+`"}`, 413, `"code":"validation_failed"`)
	f.fail("staff", httpx.Staff{ID: f.a.ID, ShopID: f.a.ShopID, Role: "staff"}, "PUT", path, body(nil), 403, `"forbidden"`)
	if got := f.state(f.a.ShopID); got != before {
		t.Errorf("bhul request e bodol:\n%s\n%s", before, got)
	}

	if got := f.race(8, f.a, "PUT", path, body(map[string]any{"branding.tagline": map[string]any{"bn": "ক"}})); got[200] != 1 || got[409] != 7 {
		t.Errorf("ek shathe save: %v", got)
	}
}

// TestSettingsPublishIntegration (3.5, 7.7, 11.8 item 2): published = draft, version + 1, ager published history te,
// shops.name = branding.name, audit; purono updated_at 409, bhul draft 400; duita publish ek shathe ekta.
func TestSettingsPublishIntegration(t *testing.T) {
	f := newAdminFx(t)
	old := f.get(f.a)
	saved := f.save(f.a, map[string]any{"branding.name": map[string]any{"bn": "নতুন নাম", "en": "New Name"}})
	const path = "/api/admin/settings/publish"

	before := f.state(f.a.ShopID)
	f.fail("purono updated_at", f.a, "POST", path, map[string]any{"updated_at": old.UpdatedAt}, 409, `"code":"settings_conflict"`)
	f.fail("updated_at nai", f.a, "POST", path, `{}`, 409)
	f.fail("ochena field", f.a, "POST", path, `{"version":1}`, 400)
	if got := f.state(f.a.ShopID); got != before {
		t.Errorf("bhul publish e bodol:\n%s\n%s", before, got)
	}

	res := f.ok(f.a, "POST", path, map[string]any{"updated_at": saved.UpdatedAt})
	now := f.get(f.a)
	if res.Version != 2 || res.UpdatedAt == saved.UpdatedAt || now.Version != 2 || now.UpdatedAt != res.UpdatedAt ||
		!reflect.DeepEqual(now.Published, saved.Draft) || !reflect.DeepEqual(now.Draft, saved.Draft) {
		t.Errorf("publish: %+v %+v", res, now)
	}
	pub, version, err := publishedSettings(context.Background(), f.d, f.a.ShopID)
	if err != nil || version != 2 || !strings.Contains(string(pub), "নতুন নাম") {
		t.Errorf("public: %d %v", version, err)
	}
	if got := f.str(`SELECT version || ':' || created_by FROM settings_history WHERE shop_id = $1`, f.a.ShopID); got != "1:"+itoa(f.a.ID) {
		t.Errorf("history: %s", got)
	}
	if h := f.jsonMap(`SELECT data::text FROM settings_history WHERE shop_id = $1`, f.a.ShopID); !reflect.DeepEqual(h, old.Published) {
		t.Errorf("history data: %v", h)
	}
	if got := f.str(`SELECT name->>'bn' || '|' || (name->>'en') FROM shops WHERE id = $1`, f.a.ShopID); got != "নতুন নাম|New Name" {
		t.Errorf("shops.name: %s", got)
	}
	if got := f.str(`SELECT name->>'bn' FROM shops WHERE id = $1`, f.b.ShopID); got != "দোকান b" {
		t.Errorf("onno shop er naam: %s", got)
	}
	if got, want := f.audits(f.a.ShopID, "settings.publish"),
		itoa(f.a.ID)+":settings:"+itoa(f.a.ShopID)+` {"version": 1} {"changed": ["branding"], "version": 2}`; got != want {
		t.Errorf("audit: %s", got)
	}

	// na bodlano draft o publish hoy
	if res := f.publish(f.a); res.Version != 3 {
		t.Errorf("abar publish: %+v", res)
	}
	if got := f.race(2, f.a, "POST", path, map[string]any{"updated_at": f.get(f.a).UpdatedAt}); got[200] != 1 || got[409] != 1 {
		t.Errorf("ek shathe publish: %v", got)
	}

	// draft ajker validator e fail (purono data): publish hoy na
	f.str(`UPDATE shop_settings SET draft = jsonb_set(draft, '{theme,radius}', '99') WHERE shop_id = $1 RETURNING version::text`, f.a.ShopID)
	before = f.state(f.a.ShopID)
	f.fail("bhul draft", f.a, "POST", path, map[string]any{"updated_at": f.get(f.a).UpdatedAt}, 400, `"theme.radius":"out_of_range"`)
	if got := f.state(f.a.ShopID); got != before {
		t.Errorf("bhul draft publish:\n%s\n%s", before, got)
	}
}

type historyRes struct {
	Items []struct {
		Version   int       `json:"version"`
		CreatedAt time.Time `json:"created_at"`
		StaffName *string   `json:"staff_name"`
	} `json:"items"`
}

func (f *adminFx) history(st httpx.Staff) (versions []int, res historyRes, raw string) {
	f.t.Helper()
	code, b := f.call(st, "GET", "/api/admin/settings/history", nil)
	if code != 200 || json.Unmarshal([]byte(b), &res) != nil {
		f.t.Fatalf("history: %d %s", code, b)
	}
	for _, it := range res.Items {
		versions = append(versions, it.Version)
	}
	return versions, res, b
}

// TestSettingsRollbackIntegration (7.7, 11.8 item 2): history er data published ar draft e, version + 1, ekhon er
// published history te, shops.name; purono updated_at 409, ochena ba onno shop er version 404, ajker validator e
// fail data 400. History list notun age, max 50.
func TestSettingsRollbackIntegration(t *testing.T) {
	f := newAdminFx(t)
	if _, _, raw := f.history(f.a); raw != `{"items":[]}` {
		t.Errorf("faka history: %s", raw)
	}
	v1 := f.get(f.a).Published
	for _, name := range []string{"দুই", "তিন"} {
		f.save(f.a, map[string]any{"branding.name": map[string]any{"bn": name}})
		f.publish(f.a)
	}
	v3 := f.get(f.a).Published
	draft := f.save(f.a, map[string]any{"branding.name": map[string]any{"bn": "খসড়া"}})
	for range 4 { // shop b er version 5: a te nai
		f.publish(f.b)
	}
	f.publish(f.b)

	versions, h, _ := f.history(f.a)
	if !slices.Equal(versions, []int{2, 1}) || h.Items[0].StaffName == nil || *h.Items[0].StaffName != "Owner a" ||
		time.Since(h.Items[0].CreatedAt) > time.Minute {
		t.Errorf("history: %v %+v", versions, h)
	}

	const path = "/api/admin/settings/rollback"
	req := func(version int, updatedAt string) map[string]any {
		return map[string]any{"version": version, "updated_at": updatedAt}
	}
	before := f.state(f.a.ShopID)
	f.fail("purono updated_at", f.a, "POST", path, req(1, "2020-01-01T00:00:00.000000Z"), 409, `"code":"settings_conflict"`)
	f.fail("ochena version", f.a, "POST", path, req(99, draft.UpdatedAt), 404, `"code":"not_found"`)
	f.fail("onno shop er version", f.a, "POST", path, req(5, draft.UpdatedAt), 404, `"code":"not_found"`)
	f.fail("version nai", f.a, "POST", path, map[string]any{"updated_at": draft.UpdatedAt}, 404)
	f.fail("int4 er beshi version", f.a, "POST", path, req(1<<40, draft.UpdatedAt), 404)
	f.fail("ochena field", f.a, "POST", path, `{"data":{}}`, 400)
	if got := f.state(f.a.ShopID); got != before {
		t.Errorf("bhul rollback e bodol:\n%s\n%s", before, got)
	}

	res := f.ok(f.a, "POST", path, req(1, draft.UpdatedAt))
	now := f.get(f.a)
	if res.Version != 4 || now.Version != 4 || res.UpdatedAt == draft.UpdatedAt || now.UpdatedAt != res.UpdatedAt ||
		!reflect.DeepEqual(now.Published, noNulls(v1)) || !reflect.DeepEqual(now.Draft, noNulls(v1)) { // save normalize kore (9.2)
		t.Errorf("rollback: %+v %+v", res, now)
	}
	if versions, _, _ := f.history(f.a); !slices.Equal(versions, []int{3, 2, 1}) {
		t.Errorf("rollback er por history: %v", versions)
	}
	if h := f.jsonMap(`SELECT data::text FROM settings_history WHERE shop_id = $1 AND version = 3`, f.a.ShopID); !reflect.DeepEqual(h, v3) {
		t.Errorf("history 3: %v", h)
	}
	if got := f.str(`SELECT name->>'bn' FROM shops WHERE id = $1`, f.a.ShopID); got != "দোকান a" {
		t.Errorf("shops.name: %s", got)
	}
	if got, want := f.audits(f.a.ShopID, "settings.rollback"),
		itoa(f.a.ID)+":settings:"+itoa(f.a.ShopID)+` {"version": 3} {"changed": ["branding"], "version": 4, "restored_version": 1}`; got != want {
		t.Errorf("audit: %s", got)
	}

	f.str(`UPDATE settings_history SET data = jsonb_set(data, '{theme,radius}', '99') WHERE shop_id = $1 AND version = 2 RETURNING version::text`, f.a.ShopID)
	before = f.state(f.a.ShopID)
	f.fail("bhul history data", f.a, "POST", path, req(2, now.UpdatedAt), 400, `"theme.radius":"out_of_range"`)
	if got := f.state(f.a.ShopID); got != before {
		t.Errorf("bhul history rollback:\n%s\n%s", before, got)
	}

	// shesh 50; staff chhara row e staff_name null
	if _, err := f.d.Exec(`INSERT INTO settings_history (shop_id, version, data) SELECT $1, v, '{}' FROM generate_series(100, 160) v`, f.a.ShopID); err != nil {
		t.Fatal(err)
	}
	versions, h, raw := f.history(f.a)
	if len(versions) != 50 || versions[0] != 160 || versions[49] != 111 || h.Items[0].StaffName != nil || !strings.Contains(raw, `"staff_name":null`) {
		t.Errorf("50: %d %v", len(versions), versions)
	}
}

// TestSettingsOnlinePaymentIntegration (8.9 "Credential", 9.2 v1.66): sslcommerz draft e chole, kintu publish ar
// rollback e oi shop er credential row lagbe.
func TestSettingsOnlinePaymentIntegration(t *testing.T) {
	f := newAdminFx(t)
	credential := func(shopID int64) {
		f.str(`INSERT INTO shop_credentials (shop_id, provider, secret_enc, nonce) VALUES ($1, 'sslcommerz', '\x00', '\x00') RETURNING '1'`, shopID)
	}
	both := []any{"sslcommerz", "cod"}
	saved := f.save(f.a, map[string]any{"checkout.payment_methods": both})
	credential(f.b.ShopID) // onno shop er ta gona na
	before := f.state(f.a.ShopID)
	f.fail("credential nai", f.a, "POST", "/api/admin/settings/publish", map[string]any{"updated_at": saved.UpdatedAt}, 400,
		`"checkout.payment_methods":"invalid"`)
	if got := f.state(f.a.ShopID); got != before {
		t.Errorf("bhul publish e bodol:\n%s\n%s", before, got)
	}
	credential(f.a.ShopID)
	f.publish(f.a) // version 2
	f.save(f.a, map[string]any{"checkout.payment_methods": []any{"cod"}})
	f.publish(f.a) // version 3, history te version 2 (online shoho)
	f.str(`DELETE FROM shop_credentials WHERE shop_id = $1 RETURNING '1'`, f.a.ShopID)
	f.fail("rollback", f.a, "POST", "/api/admin/settings/rollback", map[string]any{"version": 2, "updated_at": f.get(f.a).UpdatedAt}, 400,
		`"checkout.payment_methods":"invalid"`)
}

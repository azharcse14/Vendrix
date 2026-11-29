package shop

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"vendrix/backend/internal/db"
	"vendrix/backend/internal/httpx"
)

const previewSecret = "0123456789abcdef0123456789abcdef"

// TestPreviewTokenIntegration (7.7, 11.8 item 3, 13.5): owner/admin 30 minute er preview link pay (token er shop,
// staff session theke); public preview oi shop er host e draft er public ongsho dey, no-store; signature, expiry,
// onno shop er host, inactive ba role haranor staff: ekoi 404. Token log ar audit e na.
func TestPreviewTokenIntegration(t *testing.T) {
	f := newAdminFx(t)
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	resolve := NewResolver(f.d).Resolve
	serve := func(h *Handlers) http.Handler {
		mux := http.NewServeMux()
		mux.Handle("GET /api/settings/preview", httpx.ShopFromHost(log, resolve)(http.HandlerFunc(h.Preview)))
		h.AdminRoutes(mux, func(h http.Handler) http.Handler { return h })
		return httpx.Chain(httpx.JSONErrors(mux), httpx.RequestID, httpx.Log(log, mux), httpx.Recover(log))
	}
	srv := serve(NewHandlers(f.d, log, previewSecret, testKey))
	do := func(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	preview := func(host, tok string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/settings/preview?token="+url.QueryEscape(tok), nil)
		r.Header.Set("X-Shop-Host", host)
		return do(srv, r)
	}
	var seen []string // log e khojar token
	issue := func(st httpx.Staff, host string) string {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/admin/settings/preview-token", nil)
		w := do(srv, r.WithContext(httpx.WithStaff(r.Context(), st)))
		var res struct {
			URL       string    `json:"url"`
			ExpiresAt time.Time `json:"expires_at"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &res) != nil || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("preview-token: %d %v %s", w.Code, w.Header(), w.Body)
		}
		tok, ok := strings.CutPrefix(res.URL, "https://"+host+"/_/preview?token=")
		// website er format check (11.8 item 3)
		if !ok || len(tok) > 512 || !regexp.MustCompile(`^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`).MatchString(tok) {
			t.Fatalf("url: %s", res.URL)
		}
		if left := time.Until(res.ExpiresAt); left < 29*time.Minute || left > 30*time.Minute {
			t.Errorf("expires_at: %v baki", left)
		}
		payload, _, _ := strings.Cut(tok, ".")
		raw, err := base64.RawURLEncoding.DecodeString(payload)
		var p map[string]int64
		if err != nil || json.Unmarshal(raw, &p) != nil || len(p) != 3 || p["shop_id"] != st.ShopID || p["staff_id"] != st.ID ||
			p["exp"] != res.ExpiresAt.Unix() {
			t.Errorf("payload: %s %v", raw, err)
		}
		seen = append(seen, tok)
		return tok
	}

	f.save(f.a, map[string]any{"branding.name.bn": "খসড়া ক"})
	f.save(f.b, map[string]any{"branding.name.bn": "খসড়া খ"})
	tokA := issue(f.a, "a.com")
	if got, want := f.audits(f.a.ShopID, "settings.preview"), itoa(f.a.ID)+":settings:"+itoa(f.a.ShopID)+" -"; got != want {
		t.Errorf("audit: %q, chai %q", got, want) // data (token) chhara
	}

	w := preview("a.com", tokA)
	var body map[string]any
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &body) != nil {
		t.Fatalf("preview: %d %v %s", w.Code, w.Header(), w.Body)
	}
	if got := field(body, "branding", "name", "bn"); got != "খসড়া ক" {
		t.Errorf("draft er naam: %v", got)
	}
	// GET /api/settings er whitelist: policies, inventory, risk, version nai
	keys := func(v any) []string { m, _ := v.(map[string]any); return slices.Sorted(maps.Keys(m)) }
	if got := keys(body); !slices.Equal(got, []string{"branding", "checkout", "features", "homepage", "integrations", "locales",
		"marketplace", "seo", "theme"}) {
		t.Errorf("key: %v", got)
	}
	if got := keys(body["checkout"]); !slices.Equal(got, []string{"payment_methods", "return_window_days"}) {
		t.Errorf("checkout: %v", got)
	}
	if got := keys(body["marketplace"]); !slices.Equal(got, []string{"show_vendor_name"}) {
		t.Errorf("marketplace: %v", got)
	}
	if got := field(f.get(f.a).Published, "branding", "name", "bn"); got != "দোকান a" {
		t.Errorf("published bodle geche: %v", got)
	}
	tokB := issue(f.b, "b.com")
	if w := preview("b.com", tokB); w.Code != 200 || !strings.Contains(w.Body.String(), "খসড়া খ") {
		t.Errorf("shop b: %d %s", w.Code, w.Body)
	}

	notFound := func(name, host, tok string) {
		t.Helper()
		w := preview(host, tok)
		if w.Code != 404 || !strings.Contains(w.Body.String(), `"code":"not_found"`) || w.Header().Get("Cache-Control") != "no-store" ||
			strings.Contains(w.Body.String(), "খসড়া") {
			t.Errorf("%s: %d %v %s", name, w.Code, w.Header(), w.Body)
		}
	}
	later := time.Now().Add(time.Minute).Unix()
	sign := func(secret string, shopID, staffID, exp int64) string {
		return signPreview(secret, previewToken{ShopID: shopID, StaffID: staffID, Exp: exp})
	}
	if w := preview("a.com", sign(previewSecret, f.a.ShopID, f.a.ID, later)); w.Code != 200 {
		t.Fatalf("hate banano thik token: %d %s", w.Code, w.Body)
	}
	pA, sA, _ := strings.Cut(tokA, ".")
	pB, _, _ := strings.Cut(tokB, ".")
	flip := "A"
	if sA[0] == 'A' {
		flip = "B"
	}
	// "preview:" prefix chhara HMAC: onno kajer token
	m := hmac.New(sha256.New, []byte(previewSecret))
	m.Write([]byte(pA))
	for name, c := range map[string][2]string{
		"token nai":             {"a.com", ""},
		"abol tabol":            {"a.com", "abc.def"},
		"signature nai":         {"a.com", pA},
		"tin ongsho":            {"a.com", tokA + ".x"},
		"signature bodla":       {"a.com", pA + "." + flip + sA[1:]},
		"payload bodla":         {"b.com", pB + "." + sA},
		"prefix chhara MAC":     {"a.com", pA + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))},
		"onno secret":           {"a.com", sign(strings.Repeat("x", 32), f.a.ShopID, f.a.ID, later)},
		"meyad shesh":           {"a.com", sign(previewSecret, f.a.ShopID, f.a.ID, time.Now().Unix())},
		"a er token b er host":  {"b.com", tokA},
		"b er token a er host":  {"a.com", tokB},
		"onno shop er staff id": {"a.com", sign(previewSecret, f.a.ShopID, f.b.ID, later)},
	} {
		notFound(name, c[0], c[1])
	}

	// admin role o pay; staff pore deactivate ba role haralे purono token ocol
	admin := httpx.Staff{ShopID: f.a.ShopID, Role: "admin"}
	if err := f.d.QueryRow(`INSERT INTO staff (shop_id, email, name, password_hash, role) VALUES ($1, 'ad@a.com', 'Ad', 'x', 'admin') RETURNING id`,
		f.a.ShopID).Scan(&admin.ID); err != nil {
		t.Fatal(err)
	}
	tokAd := issue(admin, "a.com")
	for _, c := range []struct {
		set    string
		status int
	}{
		{`is_active = true`, 200},
		{`is_active = false`, 404},
		{`is_active = true, role = 'staff'`, 404},
		{`role = 'owner'`, 200},
	} {
		if _, err := f.d.Exec(`UPDATE staff SET `+c.set+` WHERE id = $1`, admin.ID); err != nil { // rule12:ok test er nijer string
			t.Fatal(err)
		}
		if w := preview("a.com", tokAd); w.Code != c.status {
			t.Errorf("%s: %d %s", c.set, w.Code, w.Body)
		}
	}

	// DB bhul: 500 er log e-o token na (resolver er cache e shop ache, bhul handler er query te)
	closed, err := sql.Open(db.DriverName, "postgres://x@127.0.0.1:1/db?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer closed.Close()
	srv = serve(NewHandlers(closed, log, previewSecret, testKey))
	logs.Reset()
	if w := preview("a.com", tokA); w.Code != 500 {
		t.Errorf("DB bondho: %d %s", w.Code, w.Body)
	}
	srv = serve(NewHandlers(f.d, log, previewSecret, testKey))
	preview("a.com", tokA)
	preview("b.com", tokA)
	got := logs.String()
	if !strings.Contains(got, `"err"`) || !strings.Contains(got, `"route":"GET /api/settings/preview"`) {
		t.Fatalf("log dhora hoyni: %s", got)
	}
	for _, tok := range seen {
		for _, part := range strings.Split(tok, ".") {
			if strings.Contains(got, part) {
				t.Errorf("log e token: %s", got)
			}
		}
	}
}

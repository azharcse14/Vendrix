package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"vendrix/backend/internal/alert/alerttest"
	"vendrix/backend/internal/config"
	"vendrix/backend/internal/db"
	"vendrix/backend/internal/dbtest"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/shop"
)

type fakeDB struct{ err error }

func (f fakeDB) PingContext(context.Context) error { return f.err }

func quiet() *slog.Logger { return slog.New(slog.NewJSONHandler(io.Discard, nil)) }

func testConfig() config.Config {
	return config.Config{Env: "local", Addr: "127.0.0.1:0", AdminOrigins: []string{"http://localhost:3001"},
		JasprInternalSecret: "0123456789abcdef0123456789abcdef"}
}

// TestRouterBuild (M0, M1, 12.2 Server 7): puro router panic chhara bane; /healthz database er obostha dekhay;
// admin route staff chhara 401, public route shop chhara 404 (v1.10).
func TestRouterBuild(t *testing.T) {
	h, err := newHandler(testConfig(), quiet(), nil, fakeDB{})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) || rec.Header().Get("X-Request-Id") == "" {
		t.Errorf("healthz: %d %s", rec.Code, rec.Body.String())
	}
	down, err := newHandler(testConfig(), quiet(), nil, fakeDB{err: errors.New("down")})
	if err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	down.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "db_unavailable") {
		t.Errorf("database bondho: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/nai", nil))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Errorf("ochena path JSON na: %d %s", rec.Code, rec.Body.String())
	}
	for _, p := range []string{"/api/admin/categories", "/api/admin/products", "/api/admin/products/1"} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "unauthenticated") {
			t.Errorf("%s staff chhara: %d %s", p, rec.Code, rec.Body.String())
		}
	}
	for _, p := range []string{"/api/settings", "/api/settings/preview", "/api/categories", "/api/products", "/api/products/x", "/api/translations"} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "shop_not_found") {
			t.Errorf("%s X-Shop-Host chhara: %d %s", p, rec.Code, rec.Body.String())
		}
	}
	if _, err := newHandler(config.Config{AdminOrigins: []string{"not a url"}}, quiet(), nil, fakeDB{}); err == nil {
		t.Error("bhul ADMIN_ORIGINS e error ashe ni")
	}
}

// TestCrossOrigin (12.2 Server 3): onno site er browser theke POST 403; admin origin CrossOriginProtection paar hoy.
func TestCrossOrigin(t *testing.T) {
	h, err := newHandler(testConfig(), quiet(), nil, fakeDB{})
	if err != nil {
		t.Fatal(err)
	}
	post := func(origin string) int {
		r := httptest.NewRequest(http.MethodPost, "/healthz", nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	if c := post("https://evil.example"); c != http.StatusForbidden {
		t.Errorf("onno site: %d", c)
	}
	if c := post("http://localhost:3001"); c != http.StatusMethodNotAllowed { // CrossOriginProtection paar, tarpor mux er 405
		t.Errorf("admin origin: %d", c)
	}
	// 4.2, 8.9: shudhu SSLCommerz er return POST bypass; IPN server theke (Origin nai). tran_id chhara 404 (DB na).
	sslcommerz := func(path, origin string) int {
		r := httptest.NewRequest(http.MethodPost, "/api/payments/sslcommerz/"+path, nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
			r.Header.Set("Sec-Fetch-Site", "cross-site")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	for _, p := range []string{"return/success", "return/fail", "return/cancel"} {
		if c := sslcommerz(p, "https://sandbox.sslcommerz.com"); c != http.StatusNotFound {
			t.Errorf("%s: %d", p, c)
		}
	}
	if c := sslcommerz("ipn", ""); c != http.StatusNotFound {
		t.Errorf("IPN Origin chhara: %d", c)
	}
	if c := sslcommerz("ipn", "https://sandbox.sslcommerz.com"); c != http.StatusForbidden {
		t.Errorf("IPN browser theke: %d", c)
	}
}

// TestServeShutdown (2.2): ctx bondho hole server thame, timeout 4.2 er moto.
func TestServeShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	srv := newServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	done := make(chan error, 1)
	go func() { done <- serve(ctx, srv, ln, quiet()) }()
	resp, err := http.Get("http://" + ln.Addr().String() + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown hoyni")
	}
	if srv.ReadHeaderTimeout != 5*time.Second || srv.ReadTimeout != 15*time.Second || srv.WriteTimeout != 30*time.Second || srv.IdleTimeout != 60*time.Second {
		t.Error("timeout 4.2 er moto na")
	}
}

func TestRun(t *testing.T) {
	ctx := context.Background()
	var out bytes.Buffer
	noEnv := func(string) (string, bool) { return "", false }
	if err := run(ctx, []string{"version"}, noEnv, nil, &out); err != nil || out.Len() == 0 {
		t.Errorf("version: %v", err)
	}
	if err := run(ctx, []string{"nai"}, noEnv, nil, &out); err == nil {
		t.Error("ochena command e error ashe ni")
	}
	for _, cmd := range []string{"serve", "migrate"} {
		if err := run(ctx, []string{cmd}, noEnv, nil, &out); err == nil || !strings.Contains(err.Error(), "APP_ENV") {
			t.Errorf("%s env chhara: %v", cmd, err)
		}
	}
	env := map[string]string{"APP_ENV": "local", "DATABASE_URL": "postgres://x@127.0.0.1:1/db?connect_timeout=1",
		"JASPR_INTERNAL_SECRET": strings.Repeat("s", 32), "OTP_SECRET": strings.Repeat("o", 32), "RECOVERY_SECRET": strings.Repeat("r", 32),
		"CONFIRM_SECRET": strings.Repeat("c", 32), "PRINT_SECRET": strings.Repeat("p", 32), "PREVIEW_SECRET": strings.Repeat("v", 32),
		"STORAGE": "local", "UPLOAD_DIR": t.TempDir(),
		"TURNSTILE_SECRET": "1x0000000000000000000000000000000AA", "TOTP_KEY": "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=",
		"CREDENTIALS_KEY": "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	// config thik, tai error database theke (config er error e na)
	if err := run(ctx, nil, lookup, nil, &out); err == nil || strings.Contains(err.Error(), "_SECRET") || strings.Contains(err.Error(), "TOTP_KEY") ||
		strings.Contains(err.Error(), "CREDENTIALS_KEY") {
		t.Errorf("database chhara serve: %v", err)
	}
	for _, args := range [][]string{{"credentials"}, {"credentials", "get"}, {"credentials", "set", "--shop", "x"},
		{"credentials", "set", "--provider", "sms"}, {"credentials", "set", "--shop", "x", "--provider", "sms", "extra"}} {
		if err := run(ctx, args, noEnv, strings.NewReader("{}"), &out); err == nil || strings.Contains(err.Error(), "APP_ENV") {
			t.Errorf("%q: argument er error chai, pelam %v", args, err)
		}
	}
	for _, args := range [][]string{{"shop"}, {"shop", "delete"}, {"shop", "create", "--slug", "x"}, {"shop", "create", "--nai"}} {
		if err := run(ctx, args, noEnv, nil, &out); err == nil || strings.Contains(err.Error(), "APP_ENV") {
			t.Errorf("%q: argument er error chai, pelam %v", args, err)
		}
	}
	full := []string{"shop", "create", "--slug", "x", "--prefix", "XX", "--domain", "x.com", "--name-bn", "ক", "--owner-email", "a@x.com", "--owner-name", "A"}
	if err := run(ctx, full, noEnv, nil, &out); err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Errorf("env chhara shop create: %v", err)
	}
	// staff reset-2fa (8.3 item 6): bhul argument e usage, env er age
	for _, args := range [][]string{{"staff"}, {"staff", "nai"}, {"staff", "reset-2fa"}, {"staff", "reset-2fa", "--shop", "x"},
		{"staff", "reset-2fa", "--email", "a@x.com"}, {"staff", "reset-2fa", "--shop", "x", "--email", "a@x.com", "extra"}} {
		if err := run(ctx, args, noEnv, nil, &out); err == nil || !strings.Contains(err.Error(), "reset-2fa --shop") {
			t.Errorf("%q: usage error chai, pelam %v", args, err)
		}
	}
	if err := run(ctx, []string{"staff", "reset-2fa", "--shop", "x", "--email", "a@x.com"}, noEnv, nil, &out); err == nil ||
		!strings.Contains(err.Error(), "DATABASE_URL") {
		t.Errorf("env chhara staff reset-2fa: %v", err)
	}
	args := []string{"credentials", "set", "--shop", "x", "--provider", "sms"}
	if err := run(ctx, args, noEnv, strings.NewReader("{}"), &out); err == nil || !strings.Contains(err.Error(), "CREDENTIALS_KEY") {
		t.Errorf("env chhara credentials: %v", err)
	}
}

// fakeLimitClock: newHandler er IP limit er ghori (ei call er por bana handler e). Fixed window ghori-bhittik, tai
// asol ghori te request gulo window er shimar du pashe porle gona reset hoy.
func fakeLimitClock(t *testing.T, start time.Time) *time.Time {
	t.Helper()
	now := start
	old := limitClock
	limitClock = func() time.Time { return now }
	t.Cleanup(func() { limitClock = old })
	return &now
}

// TestOTPSendIPLimit (7.8, 3.2 Niyom 5, 14.2 test 18 er OTP ongsho): router diye OTP send e client IP te
// ghontay 10. Website (loopback + X-Internal-Auth) theke alada X-Client-IP e 11 ta 429 na, ekoi IP te 11 tomo
// 429; secret chhara X-Client-IP mane na (shob ek IP); porer window te abar chole.
func TestOTPSendIPLimit(t *testing.T) {
	now := fakeLimitClock(t, time.Time{})
	d := dbtest.New(t)
	if _, _, err := shop.Create(context.Background(), d, shop.Params{Slug: "a", Prefix: "SA", Domain: "a.com",
		NameBn: "দোকান", OwnerEmail: "o@a.com", OwnerName: "O", Preset: "organic"}); err != nil {
		t.Fatal(err)
	}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"success":true,"hostname":"a.com"}`))
	}))
	defer fake.Close()
	old := siteverifyURL
	siteverifyURL = fake.URL
	defer func() { siteverifyURL = old }()
	cfg := testConfig()
	cfg.OTPSecret, cfg.TurnstileSecret = "otp-secret-0123456789abcdef012345", "ts-secret"

	n := 0
	send := func(h http.Handler, ip, secret string) *httptest.ResponseRecorder {
		n++ // protibar notun phone, jate phone er 3/15 minute limit na lage
		r := httptest.NewRequest(http.MethodPost, "/api/auth/otp/send", strings.NewReader(
			`{"phone":"0171100`+fmt.Sprintf("%04d", n)+`","purpose":"login","turnstile_token":"x"}`))
		r.RemoteAddr = "127.0.0.1:40000"
		r.Header.Set("X-Shop-Host", "a.com")
		r.Header.Set("X-Client-IP", ip)
		r.Header.Set("X-Internal-Auth", secret)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	for name, c := range map[string]struct {
		sameIP bool
		secret string
		last   int
	}{
		"alada IP":      {false, cfg.JasprInternalSecret, http.StatusOK},
		"ekoi IP":       {true, cfg.JasprInternalSecret, http.StatusTooManyRequests},
		"secret chhara": {false, "", http.StatusTooManyRequests},
		"bhul secret":   {false, "bhul", http.StatusTooManyRequests},
	} {
		h, err := newHandler(cfg, quiet(), d, fakeDB{})
		if err != nil {
			t.Fatal(err)
		}
		*now = time.Date(2026, 11, 10, 12, 59, 59, 0, time.UTC) // 1 ghonta window er shesh second
		for i := range 11 {
			ip := "203.0.113.1"
			if !c.sameIP {
				ip = fmt.Sprintf("203.0.113.%d", i+1)
			}
			rec := send(h, ip, c.secret)
			if i < 10 && rec.Code != http.StatusOK {
				t.Fatalf("%s: %d tomo send %d", name, i+1, rec.Code)
			}
			if i < 10 {
				continue
			}
			if rec.Code != c.last {
				t.Errorf("%s: 11 tomo send %d, chai %d", name, rec.Code, c.last)
			}
			if c.last != http.StatusTooManyRequests {
				continue
			}
			if ra := rec.Header().Get("Retry-After"); ra != "1" {
				t.Errorf("%s: Retry-After %q, chai 1", name, ra)
			}
			*now = now.Add(time.Second)
			if rec := send(h, ip, c.secret); rec.Code != http.StatusOK {
				t.Errorf("%s: porer window %d %s", name, rec.Code, rec.Body.String())
			}
		}
	}
}

// TestAdminMFAIPLimit (7.8 v1.24): /api/admin/auth/totp ar /recovery e ek client IP te minute e 120 (duita
// route mile), tarpor 429 + Retry-After; onno IP te chole; porer window te abar chole.
func TestAdminMFAIPLimit(t *testing.T) {
	now := fakeLimitClock(t, time.Date(2026, 11, 10, 12, 14, 59, 0, time.UTC)) // 1 minute window er shesh second
	d := dbtest.New(t)
	cfg := testConfig()
	cfg.TOTPKey = bytes.Repeat([]byte{7}, 32)
	h, err := newHandler(cfg, quiet(), d, fakeDB{})
	if err != nil {
		t.Fatal(err)
	}
	post := func(path, ip string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"temp_token":"x","code":"000000"}`))
		r.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	for i := range 120 {
		path := "/api/admin/auth/totp"
		if i%2 == 1 {
			path = "/api/admin/auth/recovery"
		}
		if rec := post(path, "198.51.100.7"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("%d tomo: %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
	for _, p := range []string{"/api/admin/auth/totp", "/api/admin/auth/recovery"} {
		if rec := post(p, "198.51.100.7"); rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "1" {
			t.Errorf("%s 121 tomo: %d %q", p, rec.Code, rec.Header().Get("Retry-After"))
		}
	}
	if rec := post("/api/admin/auth/totp", "198.51.100.8"); rec.Code != http.StatusUnauthorized {
		t.Errorf("onno IP: %d", rec.Code)
	}
	*now = now.Add(time.Second)
	if rec := post("/api/admin/auth/totp", "198.51.100.7"); rec.Code != http.StatusUnauthorized {
		t.Errorf("porer window: %d %s", rec.Code, rec.Body.String())
	}
}

// TestSessionRouteKind (14.2 test 19, 3.2 Niyom 3, Rule 16): router diye session er dhoron. Customer token admin
// route e (Bearer ba cookie) 401; mfa_pending temp_token admin API te 401; setup_pending e setup route chole,
// baki admin API 403 setup_required; active staff cookie admin e chole kintu customer route e (cookie ba Bearer) 401.
func TestSessionRouteKind(t *testing.T) {
	d := dbtest.New(t)
	shopID, _, err := shop.Create(context.Background(), d, shop.Params{Slug: "a", Prefix: "SA", Domain: "a.com",
		NameBn: "দোকান", OwnerEmail: "o@a.com", OwnerName: "O", Preset: "organic"})
	if err != nil {
		t.Fatal(err)
	}
	var userID, staffID int64
	if err := d.QueryRow(`INSERT INTO users (shop_id, phone) VALUES ($1, '+8801711000001') RETURNING id`, shopID).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	// must_change_password false: setup_pending e totp/setup sora-sori chole (password er age 403 na)
	if err := d.QueryRow(`UPDATE staff SET must_change_password = false WHERE shop_id = $1 RETURNING id`, shopID).Scan(&staffID); err != nil {
		t.Fatal(err)
	}
	session := func(tok, kind, stage string) {
		h := sha256.Sum256([]byte(tok))
		var user, staff any
		if kind == "customer" {
			user = userID
		} else {
			staff = staffID
		}
		if _, err := d.Exec(`INSERT INTO sessions (shop_id, token_hash, subject_type, user_id, staff_id, stage, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, now() + interval '1 hour')`, shopID, h[:], kind, user, staff, stage); err != nil {
			t.Fatal(err)
		}
	}
	session("cust-token", "customer", "active")
	session("mfa-token", "staff", "mfa_pending")
	session("setup-token", "staff", "setup_pending")
	session("staff-token", "staff", "active")

	cfg := testConfig()
	cfg.TOTPKey = bytes.Repeat([]byte{7}, 32)
	h, err := newHandler(cfg, quiet(), d, fakeDB{})
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path, bearer, cookie string) (int, string) {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("X-Shop-Host", "a.com")
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "__Host-asid", Value: cookie})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code, rec.Body.String()
	}
	for _, c := range []struct {
		name, method, path, bearer, cookie string
		status                             int
		code                               string
	}{
		{"customer Bearer admin e", "GET", "/api/admin/me", "cust-token", "", 401, "unauthenticated"},
		{"customer token cookie te", "GET", "/api/admin/products", "", "cust-token", 401, "unauthenticated"},
		{"mfa_pending cookie te", "GET", "/api/admin/me", "", "mfa-token", 401, "unauthenticated"},
		{"mfa_pending Bearer", "GET", "/api/admin/products", "mfa-token", "", 401, "unauthenticated"},
		{"mfa_pending setup route e", "POST", "/api/admin/auth/totp/setup", "", "mfa-token", 401, "unauthenticated"},
		{"setup_pending product", "GET", "/api/admin/products", "", "setup-token", 403, "setup_required"},
		{"setup_pending category", "POST", "/api/admin/categories", "", "setup-token", 403, "setup_required"},
		{"setup_pending /me", "GET", "/api/admin/me", "", "setup-token", 403, "setup_required"},
		{"setup_pending setup route", "POST", "/api/admin/auth/totp/setup", "", "setup-token", 200, ""},
		{"active staff /me", "GET", "/api/admin/me", "", "staff-token", 200, ""},
		{"active staff product", "GET", "/api/admin/products", "", "staff-token", 200, ""},
		{"staff cookie customer route e", "GET", "/api/me", "", "staff-token", 401, "unauthenticated"},
		{"staff token Bearer customer route e", "GET", "/api/me", "staff-token", "", 401, "unauthenticated"},
		{"customer route", "GET", "/api/me", "cust-token", "", 200, ""},
		{"guest cart", "GET", "/api/cart", "", "", 200, ""},
		{"customer cart", "GET", "/api/cart", "cust-token", "", 200, ""},
		{"staff token Bearer cart e", "GET", "/api/cart", "staff-token", "", 401, "unauthenticated"},
		{"guest cart count", "GET", "/api/cart/count", "", "", 200, ""},
		{"customer cart count", "GET", "/api/cart/count", "cust-token", "", 200, ""},
		{"staff token Bearer cart count e", "GET", "/api/cart/count", "staff-token", "", 401, "unauthenticated"},
		{"guest wishlist", "GET", "/api/wishlist", "", "", 401, "unauthenticated"},
		{"customer wishlist", "GET", "/api/wishlist", "cust-token", "", 200, ""},
		{"guest quote (body nai)", "POST", "/api/checkout/quote", "", "", 400, "validation_failed"},
		{"staff token Bearer quote e", "POST", "/api/checkout/quote", "staff-token", "", 401, "unauthenticated"},
		{"guest order (key nai)", "POST", "/api/orders", "", "", 400, "missing_idempotency_key"},
		{"staff token Bearer order e", "POST", "/api/orders", "staff-token", "", 401, "unauthenticated"},
		{"guest order cancel (body nai)", "POST", "/api/orders/x/cancel", "", "", 400, "validation_failed"},
		{"staff token Bearer cancel e", "POST", "/api/orders/x/cancel", "staff-token", "", 401, "unauthenticated"},
		{"guest pay (ochena token)", "POST", "/api/orders/x/pay", "", "", 404, "not_found"},
		{"staff token Bearer pay e", "POST", "/api/orders/x/pay", "staff-token", "", 401, "unauthenticated"},
		{"guest confirm view (ochena token)", "GET", "/api/confirm/x", "", "", 404, "not_found"},
		{"guest confirm (ochena token)", "POST", "/api/confirm/x", "", "", 404, "not_found"},
		{"staff token Bearer confirm e", "POST", "/api/confirm/x", "staff-token", "", 401, "unauthenticated"},
		{"guest print (ochena token)", "GET", "/api/print?kind=packing_slip&token=x", "", "", 404, "not_found"},
		{"guest order view (ochena token)", "GET", "/api/orders/x", "", "", 404, "not_found"},
		{"staff token Bearer order view e", "GET", "/api/orders/x", "staff-token", "", 401, "unauthenticated"},
		{"guest invoice (ochena token)", "GET", "/api/orders/x/invoice", "", "", 404, "not_found"},
		{"guest track (body nai)", "POST", "/api/orders/track", "", "", 400, "validation_failed"},
		{"guest me/orders", "GET", "/api/me/orders", "", "", 401, "unauthenticated"},
		{"staff cookie me/orders e", "GET", "/api/me/orders", "", "staff-token", 401, "unauthenticated"},
		{"customer me/orders", "GET", "/api/me/orders", "cust-token", "", 200, ""},
		{"guest addresses", "GET", "/api/me/addresses", "", "", 401, "unauthenticated"},
		{"staff cookie addresses e", "GET", "/api/me/addresses", "", "staff-token", 401, "unauthenticated"},
		{"staff token Bearer addresses e", "POST", "/api/me/addresses", "staff-token", "", 401, "unauthenticated"},
		{"guest address delete", "DELETE", "/api/me/addresses/1", "", "", 401, "unauthenticated"},
		{"customer addresses", "GET", "/api/me/addresses", "cust-token", "", 200, ""},
		{"customer address bodol (nai)", "DELETE", "/api/me/addresses/1", "cust-token", "", 404, "not_found"},
		{"guest privacy request", "POST", "/api/me/privacy-requests", "", "", 401, "unauthenticated"},
		{"staff cookie privacy e", "GET", "/api/me/privacy-requests", "", "staff-token", 401, "unauthenticated"},
		{"staff token Bearer privacy e", "POST", "/api/me/privacy-requests", "staff-token", "", 401, "unauthenticated"},
		{"customer privacy", "GET", "/api/me/privacy-requests", "cust-token", "", 200, ""},
		{"guest export", "GET", "/api/me/export", "", "", 401, "unauthenticated"},
		{"staff cookie export e", "GET", "/api/me/export", "", "staff-token", 401, "unauthenticated"},
		{"staff token Bearer export e", "GET", "/api/me/export", "staff-token", "", 401, "unauthenticated"},
		{"customer export (approve nai)", "GET", "/api/me/export", "cust-token", "", 404, "not_found"},
		{"setup_pending logout", "POST", "/api/admin/auth/logout", "", "setup-token", 204, ""},
		{"logout er por", "POST", "/api/admin/auth/totp/setup", "", "setup-token", 401, "unauthenticated"},
	} {
		status, body := do(c.method, c.path, c.bearer, c.cookie)
		if status != c.status || (c.code != "" && !strings.Contains(body, `"code":"`+c.code+`"`)) {
			t.Errorf("%s: %d %s, chai %d %s", c.name, status, body, c.status, c.code)
		}
	}
}

// adminRoles (11.2, 7.7): protiti /api/admin/* route er role set. Notun admin route e ekhane row jog koro
// (TestAdminRouteRoles source er route er sathe mile kina dekhe). preLogin = session er age (login, MFA);
// setupOK = setup_pending session eo chole (8.3 step 4).
var (
	allRoles   = []string{"owner", "admin", "staff", "vendor_owner", "vendor_staff"}
	shopAdmin  = []string{"owner", "admin"}
	vendorProd = []string{"owner", "admin", "vendor_owner"}
	shopRoles  = []string{"owner", "admin", "staff"}
)

type routeRoles struct {
	roles    []string
	preLogin bool
	setupOK  bool
}

var adminRoutes = map[string]routeRoles{
	"POST /api/admin/auth/login":       {preLogin: true},
	"POST /api/admin/auth/totp":        {preLogin: true},
	"POST /api/admin/auth/recovery":    {preLogin: true},
	"POST /api/admin/auth/password":    {roles: allRoles, setupOK: true},
	"POST /api/admin/auth/totp/setup":  {setupOK: true}, // shudhu setup_pending (active e 403, 8.3)
	"POST /api/admin/auth/totp/enable": {setupOK: true},
	"POST /api/admin/auth/logout":      {roles: allRoles, setupOK: true},
	"GET /api/admin/me":                {roles: allRoles},

	"GET /api/admin/categories":         {roles: vendorProd}, // v1.37: vendor_owner shudhu list
	"POST /api/admin/categories":        {roles: shopAdmin},
	"PATCH /api/admin/categories/{id}":  {roles: shopAdmin},
	"DELETE /api/admin/categories/{id}": {roles: shopAdmin},

	"GET /api/admin/products":                {roles: vendorProd},
	"POST /api/admin/products":               {roles: vendorProd},
	"GET /api/admin/products/{id}":           {roles: vendorProd},
	"PATCH /api/admin/products/{id}":         {roles: vendorProd},
	"POST /api/admin/products/{id}/variants": {roles: vendorProd},
	"PATCH /api/admin/variants/{id}":         {roles: vendorProd},
	// chobi (11.7 item 9): product er moto, vendor_owner nijer product
	"POST /api/admin/products/{id}/images":        {roles: vendorProd},
	"PATCH /api/admin/products/{id}/images/order": {roles: vendorProd},
	"DELETE /api/admin/images/{id}":               {roles: vendorProd},

	// order (7.7, 11.2, 11.7 item 13 vii): dekha shob role (vendor nijer); order confirm/cancel/note shop er role
	// (cancel e staff 403 service e); fulfillment transition er role niyom service e (cancel staff/vendor_staff 403)
	"GET /api/admin/orders":                        {roles: allRoles},
	"GET /api/admin/orders/{id}":                   {roles: allRoles},
	"POST /api/admin/orders/{id}/transition":       {roles: shopRoles},
	"POST /api/admin/orders/{id}/notes":            {roles: shopRoles},
	"PATCH /api/admin/orders/{id}/items":           {roles: shopRoles}, // 11.7 item 7: vendor role na; staff er shima service e
	"GET /api/admin/fulfillments":                  {roles: allRoles},
	"POST /api/admin/fulfillments/{id}/transition": {roles: allRoles},
	"POST /api/admin/fulfillments/{id}/pack":       {roles: allRoles}, // 11.2: packing shob role, vendor nijer
	"POST /api/admin/fulfillments/{id}/shipments":  {roles: allRoles}, // 11.2: shipment shob role, vendor nijer
	"PATCH /api/admin/shipments/{id}":              {roles: allRoles}, // vendor er delivered state machine e 409
	"GET /api/admin/packing/pick-list":             {roles: allRoles}, // 11.7 item 4: vendor nijer
	"POST /api/admin/print-links":                  {roles: allRoles}, // 11.7 item 8: vendor invoice 403 service e

	// inventory (11.2 "stock entry ar wastage", 11.7 item 1, 2): shob role, vendor role nijer variant
	"GET /api/admin/inventory/variants":    {roles: allRoles},
	"GET /api/admin/variants/{id}/batches": {roles: allRoles},
	"POST /api/admin/batches":              {roles: allRoles},
	"POST /api/admin/inventory/adjust":     {roles: allRoles},
	"GET /api/admin/inventory/movements":   {roles: allRoles},

	// zone, coupon, customer + block (11.2, 11.7 item 12, 13 v, vi): shudhu owner/admin
	"GET /api/admin/delivery-zones":          {roles: shopAdmin},
	"POST /api/admin/delivery-zones":         {roles: shopAdmin},
	"PATCH /api/admin/delivery-zones/{id}":   {roles: shopAdmin},
	"GET /api/admin/coupons":                 {roles: shopAdmin},
	"POST /api/admin/coupons":                {roles: shopAdmin},
	"PATCH /api/admin/coupons/{id}":          {roles: shopAdmin},
	"GET /api/admin/reviews":                 {roles: shopAdmin},
	"PATCH /api/admin/reviews/{id}":          {roles: shopAdmin},
	"GET /api/admin/complaints":              {roles: shopAdmin},
	"PATCH /api/admin/complaints/{id}":       {roles: shopAdmin},
	"GET /api/admin/privacy-requests":        {roles: shopAdmin},
	"PATCH /api/admin/privacy-requests/{id}": {roles: shopAdmin},
	"GET /api/admin/customers":               {roles: shopAdmin},
	"GET /api/admin/customers/{id}":          {roles: shopAdmin},
	"GET /api/admin/blocked-phones":          {roles: shopAdmin},
	"POST /api/admin/blocked-phones":         {roles: shopAdmin},
	"DELETE /api/admin/blocked-phones":       {roles: shopAdmin},

	// taka (7.7 v1.66, 11.2): shudhu owner/admin
	"POST /api/admin/orders/{id}/refunds":       {roles: shopAdmin},
	"PATCH /api/admin/refunds/{id}":             {roles: shopAdmin},
	"GET /api/admin/refunds":                    {roles: shopAdmin},
	"GET /api/admin/payments":                   {roles: shopAdmin},
	"PATCH /api/admin/payments/{id}/settlement": {roles: shopAdmin},
	"GET /api/admin/cod-settlements/unsettled":  {roles: shopAdmin},
	"GET /api/admin/cod-settlements":            {roles: shopAdmin},
	"POST /api/admin/cod-settlements":           {roles: shopAdmin},
	"GET /api/admin/cod-settlements/{id}":       {roles: shopAdmin},
	"PATCH /api/admin/cod-settlements/{id}":     {roles: shopAdmin},

	// staff, audit, dashboard (11.2, 11.7 item 11, 13 viii): staff shudhu owner, audit owner/admin, dashboard shob (vendor nijer)
	"GET /api/admin/staff":             {roles: []string{"owner"}},
	"POST /api/admin/staff":            {roles: []string{"owner"}},
	"PATCH /api/admin/staff/{id}":      {roles: []string{"owner"}},
	"POST /api/admin/staff/{id}/reset": {roles: []string{"owner"}},
	"GET /api/admin/audit-logs":        {roles: shopAdmin},
	"GET /api/admin/dashboard":         {roles: allRoles},

	// store settings (11.2, 7.7 v1.54): shudhu owner/admin
	"GET /api/admin/settings":                       {roles: shopAdmin},
	"PUT /api/admin/settings/draft":                 {roles: shopAdmin},
	"POST /api/admin/settings/publish":              {roles: shopAdmin},
	"GET /api/admin/settings/history":               {roles: shopAdmin},
	"POST /api/admin/settings/rollback":             {roles: shopAdmin},
	"POST /api/admin/settings/preview-token":        {roles: shopAdmin},
	"GET /api/admin/translations":                   {roles: shopAdmin},
	"PUT /api/admin/translations/{locale}/{key}":    {roles: shopAdmin},
	"DELETE /api/admin/translations/{locale}/{key}": {roles: shopAdmin},
	"POST /api/admin/uploads":                       {roles: shopAdmin}, // logo, banner, category er chobi (11.8 item 7)

	// credential (11.2, 11.8 item 9): shudhu owner
	"GET /api/admin/credentials":            {roles: []string{"owner"}},
	"PUT /api/admin/credentials/{provider}": {roles: []string{"owner"}},
}

// registeredAdminRoutes: backend er (test chhara) Go source e "METHOD /api/admin/..." pattern gulo. ServeMux
// pattern er list dey na, tai source theke; route literal chhara register hole ei test dhore na.
func registeredAdminRoutes(t *testing.T) map[string]bool {
	t.Helper()
	re := regexp.MustCompile(`"((?:GET|POST|PUT|PATCH|DELETE) /api/admin/[^"]*)"`)
	out := map[string]bool{}
	err := filepath.WalkDir("../..", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		b, err := os.ReadFile(p)
		for _, m := range re.FindAllSubmatch(b, -1) {
			out[string(m[1])] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestAdminRouteRoles (11.2, 11.7 item 13 i, M7a acceptance): router diye protiti /api/admin/* route × 5 role:
// table er role e 401/403 na (handler porjonto jay; DB nai tai 500 ba 400), baki role e 403 forbidden; cookie
// chhara 401; setup_pending e 403 setup_required (setup route chhara). Session DB chhara (fake lookup).
func TestAdminRouteRoles(t *testing.T) {
	src := registeredAdminRoutes(t)
	for r := range src {
		if _, ok := adminRoutes[r]; !ok {
			t.Errorf("%s: adminRoutes e row nai", r)
		}
	}
	for r := range adminRoutes {
		if !src[r] {
			t.Errorf("%s: router e nai", r)
		}
	}

	old := lookupStaffSession
	defer func() { lookupStaffSession = old }()
	vendorID := int64(9)
	lookupStaffSession = func(*sql.DB) httpx.LookupStaff {
		return func(_ context.Context, tok string) (httpx.Staff, error) {
			st := httpx.Staff{ID: 1, ShopID: 1, SessionID: 1, Role: tok}
			switch {
			case tok == "setup":
				st.Role, st.Setup = "owner", true
			case strings.HasPrefix(tok, "vendor_"):
				st.VendorID = &vendorID
			case !slices.Contains(allRoles, tok):
				return httpx.Staff{}, httpx.ErrNoSession
			}
			return st, nil
		}
	}
	d, err := sql.Open(db.DriverName, "postgres://x@127.0.0.1:1/db?connect_timeout=1") // DB nai: handler 500
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	h, err := newHandler(testConfig(), quiet(), d, fakeDB{})
	if err != nil {
		t.Fatal(err)
	}
	do := func(route, cookie string) (int, string) {
		method, path, _ := strings.Cut(route, " ")
		path = strings.ReplaceAll(path, "{id}", "2") // fake staff ID 1: nijer reset 403 (v1.46), tai onno id
		r := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		r.RemoteAddr = "192.0.2.1:1"
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: httpx.AdminCookieName, Value: cookie})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code, rec.Body.String()
	}
	for route, want := range adminRoutes {
		if want.preLogin {
			continue
		}
		if c, b := do(route, ""); c != http.StatusUnauthorized || !strings.Contains(b, `"unauthenticated"`) {
			t.Errorf("%s cookie chhara: %d %s", route, c, b)
		}
		c, b := do(route, "setup")
		if setupBlocked := c == http.StatusForbidden && strings.Contains(b, `"setup_required"`); setupBlocked == want.setupOK {
			t.Errorf("%s setup_pending: %d %s", route, c, b)
		}
		for _, role := range allRoles {
			c, b := do(route, role)
			switch ok := slices.Contains(want.roles, role); {
			case ok && (c == http.StatusUnauthorized || c == http.StatusForbidden):
				t.Errorf("%s %s: %d %s, chai onumoti", route, role, c, b)
			case !ok && (c != http.StatusForbidden || !strings.Contains(b, `"forbidden"`)):
				t.Errorf("%s %s: %d %s, chai 403 forbidden", route, role, c, b)
			}
		}
	}
}

// Test5xxAlertRouter (13.8, M12 Q5): router er 5xx (log middleware er status) 10 ta hole config er webhook e alert.
func Test5xxAlertRouter(t *testing.T) {
	_, hook := alerttest.New(t)
	cfg := testConfig()
	cfg.AlertWebhookURL = hook.URL
	h, err := newHandler(cfg, quiet(), nil, fakeDB{err: errors.New("down")})
	if err != nil {
		t.Fatal(err)
	}
	for range 10 {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	}
	if got := hook.Next(t); !strings.Contains(got, "5xx") {
		t.Errorf("alert %q", got)
	}
	hook.None(t)
}

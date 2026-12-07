package payment

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const (
	ipnPath    = "/api/payments/sslcommerz/ipn"
	returnPath = "/api/payments/sslcommerz/return/"
)

// send: SSLCommerz er moto form; X-Shop-Host nai (3.2). kv jora.
func (f *payFx) send(method, path string, kv ...string) *httptest.ResponseRecorder {
	v := url.Values{}
	for i := 0; i < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	var r *http.Request
	if method == http.MethodGet {
		r = httptest.NewRequest(method, path+"?"+v.Encode(), nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, r)
	return rec
}

// redirected: 303 + done page; token wala URL cache hoy na.
func (f *payFx) redirected(name string, rec *httptest.ResponseRecorder, to string) {
	f.t.Helper()
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != to || rec.Header().Get("Cache-Control") != "no-store" {
		f.t.Errorf("%s: %d %q %q, chai 303 %q", name, rec.Code, rec.Header().Get("Location"), rec.Header().Get("Cache-Control"), to)
	}
}

// TestFakeReturnIntegration (14.2 test 6i; 8.9 step 1, 4, "Return URL"): bhul ba onno payment er val_id diye return,
// failed attempt er IPN, fail/cancel return: payment bodlay na, reconcile_after thake; pore asol return paid kore.
func TestFakeReturnIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	token, id := f.online(rice)
	_, other := f.online(rice)
	tran := f.tran(id)
	reconcile := f.str(`SELECT reconcile_after::text FROM payments WHERE order_id = $1`, id)
	done := "https://a.com/order/" + token + "/done?payment="
	f.gateway(f.tran(other), "others")
	for _, val := range []string{"unknown", "others"} {
		f.redirected(val, f.send("POST", returnPath+"success", "tran_id", tran, "status", "VALID", "val_id", val), done+"success")
		f.want(val, id, untouched)
	}
	if rec := f.send("POST", ipnPath, "tran_id", tran, "status", "FAILED"); rec.Code != http.StatusOK {
		t.Errorf("failed IPN: %d %s", rec.Code, rec.Body.String())
	}
	// fail/cancel e asol val_id thakleo gateway call ba DB bodol na
	f.gateway(tran, "good")
	calls := len(f.asked)
	for _, result := range []string{"fail", "cancel"} {
		f.redirected(result, f.send("POST", returnPath+result, "tran_id", tran, "status", "VALID", "val_id", "good"), done+result)
	}
	f.want("fail/cancel", id, untouched)
	if len(f.asked) != calls || f.str(`SELECT reconcile_after::text FROM payments WHERE order_id = $1`, id) != reconcile {
		t.Errorf("call %d, reconcile_after bodleche", len(f.asked)-calls)
	}
	f.redirected("asol", f.send("POST", returnPath+"success", "tran_id", tran, "status", "VALID", "val_id", "good"), done+"success")
	f.want("asol", id, "confirmed|paid|confirmed ; succeeded ; - ; 1")
}

// TestReturnRedirectIntegration (7.7, 8.9 "Return URL"): en order /en, GET o chole, gateway fail eo redirect,
// ochena tran_id ba result 404.
func TestReturnRedirectIntegration(t *testing.T) {
	f := newPayFx(t)
	token, id := f.online(f.variant("rice", 50000))
	tran := f.tran(id)
	f.gateway(tran, "v1")
	f.exec(`UPDATE orders SET locale = 'en' WHERE id = $1`, id)
	done := "https://a.com/en/order/" + token + "/done?payment=success"
	f.down = true
	f.redirected("gateway down", f.send("POST", returnPath+"success", "tran_id", tran, "status", "VALID", "val_id", "v1"), done)
	f.down = false
	f.want("gateway down", id, untouched)
	if !strings.Contains(f.log.String(), "sslcommerz validation") || strings.Contains(f.log.String(), "pw-marker") {
		t.Errorf("log: %s", f.log.String())
	}
	f.redirected("GET", f.send("GET", returnPath+"success", "tran_id", tran, "status", "VALID", "val_id", "v1"), done)
	f.want("GET", id, "confirmed|paid|confirmed ; succeeded ; - ; 1")

	for name, c := range map[string][2]string{
		"ochena tran success": {"success", "nai"}, "ochena tran fail": {"fail", "nai"}, "khali": {"cancel", ""},
		"ochena result": {"paid", tran},
	} {
		if rec := f.send("POST", returnPath+c[0], "tran_id", c[1]); rec.Code != http.StatusNotFound || rec.Header().Get("Location") != "" {
			t.Errorf("%s: %d %v", name, rec.Code, rec.Header())
		}
	}
}

// TestIPNRouteIntegration (7.7, 7.8, 8.9): 200/404/500, boro body, NUL; client IP te minute e 120; uttor ba log e
// secret na.
func TestIPNRouteIntegration(t *testing.T) {
	f := newPayFx(t)
	_, id := f.online(f.variant("rice", 50000))
	tran := f.tran(id)
	f.gateway(tran, "v1")
	n := 0
	ipn := func(name string, status int, kv ...string) {
		t.Helper()
		n++
		rec := f.send("POST", ipnPath, kv...)
		if rec.Code != status || strings.Contains(rec.Body.String(), "pw-marker") {
			t.Errorf("%s: %d %s, chai %d", name, rec.Code, rec.Body.String(), status)
		}
	}
	ipn("ochena", 404, "tran_id", "nai", "status", "VALID", "val_id", "v1")
	ipn("khali", 404)
	ipn("NUL", 404, "tran_id", tran+"\x00", "status", "VALID", "val_id", "v1")
	ipn("UTF-8 na", 404, "tran_id", "\xff\xfe", "status", "VALID", "val_id", "v1")
	ipn("lomba", 404, "tran_id", strings.Repeat("a", 65))
	ipn("boro body", 400, "tran_id", tran, "x", strings.Repeat("a", 1<<17))
	ipn("val_id NUL", 200, "tran_id", tran, "status", "VALID", "val_id", "v\x00")
	f.want("bad input", id, untouched)
	f.down = true
	ipn("gateway down", 500, "tran_id", tran, "status", "VALID", "val_id", "v1")
	f.down = false
	f.want("gateway down", id, untouched)
	ipn("paid", 200, "tran_id", tran, "status", "VALID", "val_id", "v1")
	ipn("abar", 200, "tran_id", tran, "status", "VALID", "val_id", "v1")
	f.want("paid", id, "confirmed|paid|confirmed ; succeeded ; - ; 1")
	if rec := f.send("GET", ipnPath, "tran_id", tran); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET ipn: %d", rec.Code)
	}
	if strings.Contains(f.log.String(), "pw-marker") {
		t.Error("log e store_passwd")
	}
	for ; n < 120; n++ {
		f.send("POST", ipnPath)
	}
	// IPN ar return er ekoi gona
	for _, p := range []string{ipnPath, returnPath + "success"} {
		if rec := f.send("POST", p, "tran_id", tran); rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
			t.Errorf("%s limit: %d", p, rec.Code)
		}
	}
}

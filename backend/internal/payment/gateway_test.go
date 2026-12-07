package payment

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"vendrix/backend/internal/shop"
)

const passwd = "pw-marker&x=1"

var cred = shop.SSLCommerz{StoreID: "store1", StorePasswd: passwd, Sandbox: true}

// TestAmount (8.9, Rule 2): poisha ↔ taka string, float chhara.
func TestAmount(t *testing.T) {
	for p, want := range map[int64]string{20400: "204.00", 1000: "10.00", 1005: "10.05", 5: "0.05", 0: "0.00", 50000000: "500000.00"} {
		if got := Amount(p); got != want {
			t.Errorf("Amount(%d) = %q, chai %q", p, got, want)
		}
	}
	for s, want := range map[string]int64{"204.00": 20400, "204": 20400, "204.5": 20450, "0.05": 5, "204.0000": 20400} {
		if got, ok := ParseAmount(s); !ok || got != want {
			t.Errorf("ParseAmount(%q) = %d %v, chai %d", s, got, ok, want)
		}
	}
	for _, s := range []string{"", "204.001", "-1.00", "+1", "1,000.00", "1e3", " 204", "204.", ".5", "abc", "1.-5", "99999999999999999999"} {
		if got, ok := ParseAmount(s); ok {
			t.Errorf("ParseAmount(%q) = %d, chai bhul", s, got)
		}
	}
}

// TestSessionFields (8.9 "Shuru" step 2, 3): mandatory field, URL, sandbox/live host.
func TestSessionFields(t *testing.T) {
	var got url.Values
	var target, method, ctype string
	c := fakeClient(func(w http.ResponseWriter, r *http.Request) {
		target, method, ctype = r.URL.String(), r.Method, r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		got, _ = url.ParseQuery(string(b))
		io.WriteString(w, `{"status":"SUCCESS","sessionkey":"k","GatewayPageURL":"https://sandbox.sslcommerz.com/EasyCheckOut/abc"}`)
	})
	in := SessionRequest{TranID: "T1", Amount: 20400, Name: "Rahim", Email: "a@b.com", Phone: "+8801712345678",
		Address: "Road 1", City: "Dhaka", ProductName: strings.Repeat("চ", 300)}
	u, err := c.Session(context.Background(), cred, in)
	if err != nil || u != "https://sandbox.sslcommerz.com/EasyCheckOut/abc" {
		t.Fatalf("%q %v", u, err)
	}
	if method != "POST" || ctype != "application/x-www-form-urlencoded" || target != "https://sandbox.sslcommerz.com/gwprocess/v4/api.php" {
		t.Errorf("request: %s %s %s", method, target, ctype)
	}
	if n := utf8.RuneCountInString(got.Get("product_name")); n != 255 {
		t.Errorf("product_name %d rune", n)
	}
	got.Del("product_name")
	const ret = "https://api.example.test/api/payments/sslcommerz/"
	want := map[string]string{"store_id": "store1", "store_passwd": passwd, "total_amount": "204.00", "currency": "BDT", "tran_id": "T1",
		"success_url": ret + "return/success", "fail_url": ret + "return/fail", "cancel_url": ret + "return/cancel", "ipn_url": ret + "ipn",
		"cus_name": "Rahim", "cus_email": "a@b.com", "cus_add1": "Road 1", "cus_city": "Dhaka", "cus_postcode": "1000",
		"cus_country": "Bangladesh", "cus_phone": "+8801712345678", "shipping_method": "NO",
		"product_category": "general", "product_profile": "general"}
	flat := map[string]string{}
	for k := range got {
		flat[k] = got.Get(k)
	}
	if !reflect.DeepEqual(flat, want) {
		t.Errorf("field:\n%v\n%v", flat, want)
	}
	live := cred
	live.Sandbox = false
	if _, err := c.Session(context.Background(), live, in); err != nil || target != "https://securepay.sslcommerz.com/gwprocess/v4/api.php" {
		t.Errorf("live: %s %v", target, err)
	}
}

// TestValidateAndQuery (8.9 "Validation" step 3, "Reconcile"): GET query, whitelist field (Q8), shonkhya ba string.
func TestValidateAndQuery(t *testing.T) {
	var seen *url.URL
	body := `{"APIConnect":"DONE","status":"VALID","tran_id":"T1","val_id":"V1","amount":"204.00","store_amount":198.90,
		"currency":"BDT","currency_type":"BDT","currency_amount":"204.00","risk_level":1,"risk_title":"Risk","card_type":"BKASH",
		"bank_tran_id":"B1","tran_date":"2026-12-07 10:00:00","card_no":"4111XXXX","cus_phone":"017","cus_email":"a@b.com"}`
	c := fakeClient(func(w http.ResponseWriter, r *http.Request) {
		seen = r.URL
		io.WriteString(w, body)
	})
	tx, err := c.Validate(context.Background(), cred, "V1")
	if err != nil {
		t.Fatal(err)
	}
	q := seen.Query()
	if seen.Host != "sandbox.sslcommerz.com" || seen.Path != "/validator/api/validationserverAPI.php" ||
		q.Get("val_id") != "V1" || q.Get("store_id") != "store1" || q.Get("store_passwd") != passwd || q.Get("format") != "json" {
		t.Errorf("url: %s", seen)
	}
	raw, _ := json.Marshal(tx)
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"status": "VALID", "tran_id": "T1", "val_id": "V1", "bank_tran_id": "B1", "amount": "204.00",
		"store_amount": "198.90", "currency": "BDT", "currency_type": "BDT", "currency_amount": "204.00", "risk_level": "1",
		"risk_title": "Risk", "card_type": "BKASH", "tran_date": "2026-12-07 10:00:00"}
	if !reflect.DeepEqual(m, want) {
		t.Errorf("raw:\n%v\n%v", m, want)
	}

	body = `{"APIConnect":"DONE","no_of_trans_found":2,"element":[{"status":"FAILED","tran_id":"T1"},{"status":"VALIDATED","tran_id":"T1","val_id":"V2"}]}`
	list, err := c.Query(context.Background(), cred, "T1")
	if err != nil || len(list) != 2 || list[1].Status != "VALIDATED" || list[1].ValID != "V2" {
		t.Fatalf("%+v %v", list, err)
	}
	if seen.Path != "/validator/api/merchantTransIDvalidationAPI.php" || seen.Query().Get("tran_id") != "T1" || seen.Query().Get("format") != "json" {
		t.Errorf("url: %s", seen)
	}
	body = `{"APIConnect":"DONE","no_of_trans_found":0,"element":[]}`
	if list, err := c.Query(context.Background(), cred, "T1"); err != nil || len(list) != 0 {
		t.Errorf("faka: %v %v", list, err)
	}
}

// TestGatewayErrors (8.9, 12.2): call fail (timeout, 5xx, redirect, JSON na, APIConnect) error; store_passwd kono
// error e na (GET query te jay); gateway page er host exact list.
func TestGatewayErrors(t *testing.T) {
	ctx := context.Background()
	reply := func(code int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "https://evil.test/")
			w.WriteHeader(code)
			io.WriteString(w, body)
		}
	}
	check := func(name string, err error) {
		t.Helper()
		if err == nil {
			t.Errorf("%s: error nai", name)
		} else if s := err.Error(); strings.Contains(s, "pw-marker") || strings.Contains(s, "store_passwd") {
			t.Errorf("%s: error e secret: %s", name, s)
		}
	}
	calls := func(name string, c *Client) {
		t.Helper()
		_, err := c.Session(ctx, cred, SessionRequest{TranID: "T", Amount: 1000})
		check(name+" session", err)
		_, err = c.Validate(ctx, cred, "V")
		check(name+" validate", err)
		_, err = c.Query(ctx, cred, "T")
		check(name+" query", err)
	}
	for name, h := range map[string]http.HandlerFunc{
		"500": reply(500, `{"status":"VALID","APIConnect":"DONE"}`), "redirect": reply(307, ""), "JSON na": reply(200, "<html>"),
		"faka": reply(200, `{}`), "auth": reply(200, `{"APIConnect":"FAILED","status":"FAILED","failedreason":"bad `+passwd+`"}`),
	} {
		calls(name, fakeClient(h))
	}
	down := NewClient("https://api.example.test")
	down.HTTP.Transport = roundErr{}
	calls("transport", down)

	slow := fakeClient(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	if slow.HTTP.Timeout != 10*time.Second {
		t.Errorf("timeout %v", slow.HTTP.Timeout)
	}
	slow.HTTP.Timeout = 10 * time.Millisecond
	_, err := slow.Validate(ctx, cred, "V")
	check("timeout", err)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("timeout: %v", err)
	}

	for _, u := range []string{"", "http://sandbox.sslcommerz.com/x", "https://evil.test/x", "https://sandbox.sslcommerz.com.evil.test/x",
		"https://sandbox.sslcommerz.com@evil.test/x", "https://u@sandbox.sslcommerz.com/x", "https://sandbox.sslcommerz.com:8443/x",
		"//sandbox.sslcommerz.com/x", "https://sslcommerz.com/x"} {
		b, _ := json.Marshal(map[string]string{"status": "SUCCESS", "GatewayPageURL": u})
		got, err := fakeClient(reply(200, string(b))).Session(ctx, cred, SessionRequest{TranID: "T", Amount: 1000})
		if err == nil || got != "" {
			t.Errorf("GatewayPageURL %q nilo", u)
		}
	}
}

// roundErr: dial fail; http.Client eta ke url.Error (puro query shoho) e morae.
type roundErr struct{}

func (roundErr) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("dial tcp: refused")
}

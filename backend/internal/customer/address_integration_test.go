package customer_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"vendrix/backend/internal/auth"
	"vendrix/backend/internal/customer"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/shop"
)

// addrServer: asol ShopFromHost ar customer session middleware (Rule 16).
func addrServer(f *fx) http.Handler {
	log := slog.New(slog.DiscardHandler)
	shopMW := httpx.ShopFromHost(log, shop.NewResolver(f.d).Resolve)
	cust := httpx.RequireCustomer(log, auth.LookupSession(f.d))
	mux := http.NewServeMux()
	customer.NewHandlers(f.d, log).AddressRoutes(mux, func(h http.Handler) http.Handler { return shopMW(cust(h)) })
	return httpx.JSONErrors(mux)
}

func (f *fx) session(shopID, user int64) string {
	tok := fmt.Sprintf("tok-%d", user)
	h := sha256.Sum256([]byte(tok))
	f.id(`INSERT INTO sessions (shop_id, token_hash, subject_type, user_id, stage, expires_at)
		VALUES ($1, $2, 'customer', $3, 'active', now() + interval '1 hour') RETURNING id`, shopID, h[:], user)
	return tok
}

type addrResp struct {
	code  int
	body  map[string]any
	cache string
}

func addrCall(srv http.Handler, host, tok, method, path string, body any) addrResp {
	var b bytes.Buffer
	if s, ok := body.(string); ok {
		b.WriteString(s)
	} else if body != nil {
		json.NewEncoder(&b).Encode(body)
	}
	r := httptest.NewRequest(method, path, &b)
	r.Header.Set("X-Shop-Host", host)
	if tok != "" {
		r.Header.Set("Authorization", "Bearer "+tok)
	}
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, r)
	out := addrResp{code: w.Code, cache: w.Header().Get("Cache-Control")}
	json.Unmarshal(w.Body.Bytes(), &out.body)
	return out
}

func addr(over map[string]any) map[string]any {
	m := map[string]any{"recipient_name": "Rahim", "recipient_phone": "01711-000001", "district": "Dhaka",
		"area": "Mirpur", "address_line": "Road 10, House 5"}
	for k, v := range over {
		m[k] = v
	}
	return m
}

// TestAddressIntegration (7.3, 11.10 item 6, 8.19 item 10, Rule 16): CRUD, validation, default er niyom,
// max 10, parallel write, onno user/shop er id 404.
func TestAddressIntegration(t *testing.T) {
	f := newFx(t)
	srv := addrServer(f)
	karimID := f.id(`SELECT id FROM users WHERE shop_id = $1 AND phone = $2`, f.a, karim)
	me, other, meB := f.session(f.a, f.rahim), f.session(f.a, karimID), f.session(f.b, f.rahimB)
	call := func(method, path string, body any) addrResp { return addrCall(srv, "a.com", me, method, path, body) }
	const base = "/api/me/addresses"
	path := func(id any) string { return fmt.Sprintf("%s/%.0f", base, id) }
	list := func() []map[string]any {
		t.Helper()
		r := call("GET", base, nil)
		if r.code != 200 || r.cache != "no-store" {
			t.Fatalf("list: %+v", r)
		}
		out := []map[string]any{}
		for _, v := range r.body["items"].([]any) {
			out = append(out, v.(map[string]any))
		}
		return out
	}
	// ids: list er kram; default ta shudhu prothom e
	order := func(want ...any) {
		t.Helper()
		var got []any
		for i, a := range list() {
			got = append(got, a["id"])
			if a["is_default"] != (i == 0) {
				t.Errorf("default: %d %v", i, a)
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("kram: %v, chai %v", got, want)
		}
	}

	if r := addrCall(srv, "a.com", "", "GET", base, nil); r.code != 401 {
		t.Errorf("guest: %+v", r)
	}
	if l := list(); len(l) != 0 {
		t.Errorf("khali list: %v", l)
	}

	// prothom address default (is_default false dileo); item er field
	r := call("POST", base, addr(map[string]any{"label": "  Basa  ", "recipient_name": " Rahim ", "is_default": false}))
	if r.code != 201 || r.cache != "no-store" {
		t.Fatalf("create: %+v", r)
	}
	one := r.body["id"]
	want := map[string]any{"id": one, "label": "Basa", "recipient_name": "Rahim", "recipient_phone": "+8801711000001",
		"district": "Dhaka", "area": "Mirpur", "address_line": "Road 10, House 5", "is_default": true}
	if fmt.Sprint(r.body) != fmt.Sprint(want) {
		t.Errorf("item: %v", r.body)
	}
	r = call("POST", base, addr(nil))
	two := r.body["id"]
	if r.code != 201 || r.body["is_default"] != false || r.body["label"] != nil {
		t.Fatalf("second: %+v", r)
	}
	r = call("POST", base, addr(map[string]any{"label": ""}))
	three := r.body["id"]
	order(one, three, two)
	r = call("POST", base, addr(map[string]any{"is_default": true}))
	four := r.body["id"]
	if r.code != 201 || r.body["is_default"] != true {
		t.Fatalf("default create: %+v", r)
	}
	order(four, three, two, one)

	// PATCH: shudhu deya field; default bodol; is_default false e kichu na
	r = call("PATCH", path(two), map[string]any{"area": " Banani ", "label": "Office"})
	if r.code != 200 || r.cache != "no-store" || r.body["area"] != "Banani" || r.body["label"] != "Office" ||
		r.body["address_line"] != "Road 10, House 5" || r.body["is_default"] != false {
		t.Errorf("patch: %+v", r)
	}
	if r := call("PATCH", path(two), map[string]any{"label": ""}); r.code != 200 || r.body["label"] != nil || r.body["area"] != "Banani" {
		t.Errorf("label muche: %+v", r)
	}
	if r := call("PATCH", path(four), map[string]any{"is_default": false}); r.code != 200 || r.body["is_default"] != true {
		t.Errorf("default false: %+v", r)
	}
	if r := call("PATCH", path(two), map[string]any{"is_default": true}); r.code != 200 || r.body["is_default"] != true {
		t.Errorf("default true: %+v", r)
	}
	order(two, four, three, one)

	// validation (8.19 item 10): POST ar PATCH ekoi seema
	long := func(n int) string { return strings.Repeat("ক", n) }
	for _, c := range []struct {
		field, code string
		value       any
	}{
		{"recipient_name", "invalid", " "}, {"recipient_name", "invalid", long(101)},
		{"recipient_phone", "invalid_phone", "123"},
		{"district", "invalid", ""}, {"area", "invalid", long(101)},
		{"address_line", "invalid", "abcd"}, {"address_line", "invalid", long(501)}, {"address_line", "invalid", "abc\x00def"},
		{"label", "invalid", long(41)},
	} {
		for _, m := range []string{"POST", "PATCH"} {
			p, body := base, addr(map[string]any{c.field: c.value})
			if m == "PATCH" {
				p, body = path(one), map[string]any{c.field: c.value}
			}
			r := call(m, p, body)
			if code, fields := errOf(r.body); r.code != 400 || code != "validation_failed" || fields[c.field] != c.code {
				t.Errorf("%s %s=%q: %+v", m, c.field, c.value, r)
			}
		}
	}
	r = call("POST", base, map[string]any{})
	if _, fields := errOf(r.body); r.code != 400 || len(fields) != 5 {
		t.Errorf("khali POST: %+v", r)
	}
	for _, b := range []any{addr(map[string]any{"user_id": karimID}), addr(map[string]any{"id": 1}), "{"} {
		if r := call("POST", base, b); r.code != 400 {
			t.Errorf("ochena field %v: %+v", b, r)
		}
	}
	if r := call("POST", base, addr(map[string]any{"label": long(40), "address_line": long(500), "recipient_name": long(100)})); r.code != 201 {
		t.Errorf("seema: %+v", r)
	} else if r := call("DELETE", path(r.body["id"]), nil); r.code != 204 {
		t.Errorf("seema muche: %+v", r)
	}

	// IDOR (Rule 16): onno user, onno shop er ekoi phone, ochena id
	for _, who := range [][2]string{{"a.com", other}, {"b.com", meB}} {
		if r := addrCall(srv, who[0], who[1], "GET", base, nil); r.code != 200 || len(r.body["items"].([]any)) != 0 {
			t.Errorf("onno list: %+v", r)
		}
		for _, m := range []string{"PATCH", "DELETE"} {
			r := addrCall(srv, who[0], who[1], m, path(one), map[string]any{"area": "Hack", "is_default": true})
			if code, _ := errOf(r.body); r.code != 404 || code != "not_found" {
				t.Errorf("IDOR %s %s: %+v", who[0], m, r)
			}
		}
	}
	if r := addrCall(srv, "b.com", me, "GET", base, nil); r.code != 401 {
		t.Errorf("a er token b te: %+v", r)
	}
	for _, p := range []string{base + "/0", base + "/x", base + "/999999"} {
		if r := call("PATCH", p, map[string]any{}); r.code != 404 {
			t.Errorf("%s: %+v", p, r)
		}
	}
	order(two, four, three, one)

	// DELETE: default na hole default thake; default muchle shobcheye notun ta
	if r := call("DELETE", path(three), nil); r.code != 204 || r.cache != "no-store" {
		t.Errorf("delete: %+v", r)
	}
	order(two, four, one)
	call("DELETE", path(two), nil)
	order(four, one)
	if r := call("DELETE", path(two), nil); r.code != 404 {
		t.Errorf("abar delete: %+v", r)
	}
	call("DELETE", path(four), nil)
	call("DELETE", path(one), nil)
	order()

	// parallel: 15 POST (shob default chay) e thik 10 ta, ekta default
	parallel := func(n int, fn func(i int) addrResp) map[int]int {
		var mu sync.Mutex
		var wg sync.WaitGroup
		codes := map[int]int{}
		for i := range n {
			wg.Go(func() {
				r := fn(i)
				mu.Lock()
				defer mu.Unlock()
				codes[r.code]++
				if r.code == 400 {
					if _, fields := errOf(r.body); fields["address"] != "too_many" {
						t.Errorf("limit: %+v", r)
					}
				}
			})
		}
		wg.Wait()
		return codes
	}
	codes := parallel(15, func(int) addrResp { return call("POST", base, addr(map[string]any{"is_default": true})) })
	if codes[201] != 10 || codes[400] != 5 {
		t.Errorf("parallel create: %v", codes)
	}
	l := list()
	defaults := func() int64 {
		return f.id(`SELECT count(*) FROM addresses WHERE user_id = $1 AND is_default`, f.rahim)
	}
	if len(l) != 10 || defaults() != 1 {
		t.Errorf("list %d default %d", len(l), defaults())
	}
	codes = parallel(10, func(i int) addrResp { return call("PATCH", path(l[i]["id"]), map[string]any{"is_default": true}) })
	if codes[200] != 10 || defaults() != 1 {
		t.Errorf("parallel default: %v %d", codes, defaults())
	}
	codes = parallel(9, func(i int) addrResp { return call("DELETE", path(list()[0]["id"]), nil) })
	if codes[204]+codes[404] != 9 || defaults() != 1 {
		t.Errorf("parallel delete: %v %d", codes, defaults())
	}
	// onno user er limit alada
	if r := addrCall(srv, "a.com", other, "POST", base, addr(nil)); r.code != 201 || r.body["is_default"] != true {
		t.Errorf("onno user create: %+v", r)
	}
}

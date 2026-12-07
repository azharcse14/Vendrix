package privacy_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"vendrix/backend/internal/auth"
	"vendrix/backend/internal/dbtest"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/privacy"
	"vendrix/backend/internal/shop"
)

const (
	rahim = "+8801711000001"
	karim = "+8801711000002"
)

type fx struct {
	t     *testing.T
	d     *sql.DB
	a, b  int64
	srv   http.Handler
	logs  bytes.Buffer
	token int
}

type resp struct {
	code    int
	err     string
	raw     string
	out     map[string]any
	headers http.Header
}

// newFx: asol ShopFromHost ar customer session (Rule 16); admin cookie er value = shop er slug (role check
// TestAdminRouteRoles e).
func newFx(t *testing.T) *fx {
	f := &fx{t: t, d: dbtest.New(t)}
	ids := map[string]int64{}
	for _, s := range []string{"a", "b"} {
		id, _, err := shop.Create(context.Background(), f.d, shop.Params{Slug: s, Prefix: "S" + strings.ToUpper(s), Domain: s + ".com",
			NameBn: "দোকান", OwnerEmail: "o@" + s + ".com", OwnerName: "O", Preset: "organic"})
		if err != nil {
			t.Fatal(err)
		}
		ids[s] = id
	}
	f.a, f.b = ids["a"], ids["b"]
	log := slog.New(slog.NewTextHandler(&f.logs, nil))
	shopMW := httpx.ShopFromHost(log, shop.NewResolver(f.d).Resolve)
	cust := httpx.RequireCustomer(log, auth.LookupSession(f.d))
	h := privacy.NewHandlers(f.d, log)
	mux := http.NewServeMux()
	h.Routes(mux, func(h http.Handler) http.Handler { return shopMW(cust(h)) })
	h.AdminRoutes(mux, httpx.AdminSession(log, func(ctx context.Context, tok string) (st httpx.Staff, err error) {
		st = httpx.Staff{ShopID: ids[tok], Role: "owner"}
		err = f.d.QueryRowContext(ctx, `SELECT id FROM staff WHERE shop_id = $1`, st.ShopID).Scan(&st.ID)
		return st, err
	}))
	f.srv = httpx.JSONErrors(mux)
	return f
}

func (f *fx) id(q string, args ...any) int64 {
	f.t.Helper()
	var id int64
	if err := f.d.QueryRow(q, args...).Scan(&id); err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
	return id
}

func (f *fx) str(q string, args ...any) string {
	f.t.Helper()
	var s string
	if err := f.d.QueryRow(q, args...).Scan(&s); err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
	return s
}

func (f *fx) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := f.d.Exec(q, args...); err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
}

func (f *fx) user(shopID int64, phone, name string) int64 {
	return f.id(`INSERT INTO users (shop_id, phone, name) VALUES ($1, $2, $3) RETURNING id`, shopID, phone, name)
}

func (f *fx) session(shopID, user int64) string {
	f.token++
	tok := fmt.Sprintf("tok-%d", f.token)
	h := sha256.Sum256([]byte(tok))
	f.exec(`INSERT INTO sessions (shop_id, token_hash, subject_type, user_id, expires_at)
		VALUES ($1, $2, 'customer', $3, now() + interval '1 hour')`, shopID, h[:], user)
	return tok
}

func (f *fx) do(r *http.Request, body any) resp {
	if body != nil {
		var b bytes.Buffer
		if s, ok := body.(string); ok {
			b.WriteString(s)
		} else {
			json.NewEncoder(&b).Encode(body)
		}
		r2 := httptest.NewRequest(r.Method, r.URL.String(), &b)
		r2.Header = r.Header
		r = r2
	}
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	res := resp{code: w.Code, raw: w.Body.String(), headers: w.Header()}
	json.Unmarshal(w.Body.Bytes(), &res.out)
	if e, ok := res.out["error"].(map[string]any); ok {
		res.err, _ = e["code"].(string)
	}
	return res
}

// me: customer request; host = shop er domain.
func (f *fx) me(host, tok, method, path string, body any) resp {
	r := httptest.NewRequest(method, "/api/me"+path, nil)
	r.Header.Set("X-Shop-Host", host)
	if tok != "" {
		r.Header.Set("Authorization", "Bearer "+tok)
	}
	return f.do(r, body)
}

func (f *fx) ask(host, tok, kind string) resp {
	return f.me(host, tok, "POST", "/privacy-requests", map[string]string{"kind": kind})
}

func (f *fx) admin(method, shop, path string, body any) resp {
	r := httptest.NewRequest(method, "/api/admin/privacy-requests"+path, nil)
	r.AddCookie(&http.Cookie{Name: httpx.AdminCookieName, Value: shop})
	return f.do(r, body)
}

func (f *fx) patch(shop string, id int64, status string, reason ...string) resp {
	m := map[string]string{"status": status}
	if len(reason) > 0 {
		m["reason"] = reason[0]
	}
	return f.admin("PATCH", shop, fmt.Sprintf("/%d", id), m)
}

// reqID: user er oi kind er shesh request.
func (f *fx) reqID(user int64, kind string) int64 {
	return f.id(`SELECT id FROM privacy_requests WHERE user_id = $1 AND kind = $2 ORDER BY id DESC LIMIT 1`, user, kind)
}

func (f *fx) want(name string, r resp, code int, errCode string) {
	f.t.Helper()
	if r.code != code || r.err != errCode {
		f.t.Errorf("%s: %d %s, chai %d %s", name, r.code, r.raw, code, errCode)
	}
}

func items(r resp) []map[string]any {
	var out []map[string]any
	list, _ := r.out["items"].([]any)
	for _, v := range list {
		out = append(out, v.(map[string]any))
	}
	return out
}

func keys(m map[string]any) string { return strings.Join(slices.Sorted(maps.Keys(m)), " ") }

// TestPrivacyRequestIntegration (7.3, 7.7, 11.10 item 3 ar 13; Rule 3, 16): ek kind e ekta pending (parallel o),
// customer shudhu nijer ta, admin er done/rejected ekbar, audit, onno shop er kichu na.
func TestPrivacyRequestIntegration(t *testing.T) {
	f := newFx(t)
	r1, r2, rb := f.user(f.a, rahim, "Rahim"), f.user(f.a, karim, "Karim"), f.user(f.b, rahim, "B Rahim")
	me, other, meB := f.session(f.a, r1), f.session(f.a, r2), f.session(f.b, rb)

	f.want("guest", f.ask("a.com", "", "export"), 401, "unauthenticated")
	f.want("onno shop er token", f.ask("b.com", me, "export"), 401, "unauthenticated")
	for name, body := range map[string]any{"kind nai": `{}`, "ochena kind": map[string]string{"kind": "erase"},
		"ochena field": `{"kind":"export","user_id":1}`, "bhanga": `{`} {
		f.want(name, f.me("a.com", me, "POST", "/privacy-requests", body), 400, "validation_failed")
	}
	r := f.ask("a.com", me, "export")
	if r.code != 201 || keys(r.out) != "created_at done_at kind status" || r.out["kind"] != "export" ||
		r.out["status"] != "pending" || r.out["done_at"] != nil || r.headers.Get("Cache-Control") != "no-store" {
		t.Fatalf("create: %d %s", r.code, r.raw)
	}
	if got := f.str(`SELECT concat_ws('|', shop_id = $1, user_id = $2, phone) FROM privacy_requests`, f.a, r1); got != "t|t|"+rahim {
		t.Errorf("row: %s", got)
	}
	again := f.ask("a.com", me, "export")
	if again.code != 200 || again.raw != r.raw {
		t.Errorf("abar: %d %s", again.code, again.raw)
	}
	// parallel: ekta-i row
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if c := f.ask("a.com", me, "delete").code; c != 201 && c != 200 {
				t.Errorf("parallel: %d", c)
			}
		}()
	}
	wg.Wait()
	if n := f.id(`SELECT count(*) FROM privacy_requests WHERE user_id = $1 AND kind = 'delete'`, r1); n != 1 {
		t.Fatalf("parallel e %d row", n)
	}

	f.want("other create", f.ask("a.com", other, "export"), 201, "")
	f.want("b create", f.ask("b.com", meB, "export"), 201, "")
	l := f.me("a.com", me, "GET", "/privacy-requests", nil)
	if l.code != 200 || l.headers.Get("Cache-Control") != "no-store" || len(items(l)) != 2 ||
		items(l)[0]["kind"] != "delete" || items(l)[1]["kind"] != "export" || keys(items(l)[0]) != "created_at done_at kind status" {
		t.Errorf("nijer list: %d %s", l.code, l.raw)
	}
	if l := f.me("b.com", meB, "GET", "/privacy-requests", nil); len(items(l)) != 1 {
		t.Errorf("b er list: %s", l.raw)
	}

	// admin list: pending purono age; onno shop er na
	exp, del := f.reqID(r1, "export"), f.reqID(r1, "delete")
	al := f.admin("GET", "a", "", nil)
	if al.code != 200 || al.out["total"] != 3.0 || al.headers.Get("Cache-Control") != "no-store" ||
		keys(items(al)[0]) != "created_at done_at id kind phone status user_id" || items(al)[0]["id"] != float64(exp) ||
		items(al)[0]["phone"] != rahim || items(al)[0]["user_id"] != float64(r1) || items(al)[1]["id"] != float64(del) {
		t.Fatalf("admin list: %d %s", al.code, al.raw)
	}
	f.want("bhul status filter", f.admin("GET", "a", "?status=open", nil), 400, "validation_failed")

	for name, body := range map[string]any{
		"status nai": `{}`, "pending e fera": map[string]string{"status": "pending"},
		"karon chhara reject": map[string]string{"status": "rejected"},
		"khali karon":         map[string]string{"status": "rejected", "reason": "  "},
		"boro karon":          map[string]string{"status": "rejected", "reason": strings.Repeat("ক", 501)},
		"done e karon":        map[string]string{"status": "done", "reason": "x"},
		"ochena field":        `{"status":"done","phone":"x"}`,
	} {
		f.want(name, f.admin("PATCH", "a", fmt.Sprintf("/%d", exp), body), 400, "validation_failed")
	}
	f.want("b er PATCH", f.patch("b", exp, "done"), 404, "not_found")
	f.want("b er reject", f.patch("b", exp, "rejected", "x"), 404, "not_found")
	f.want("ochena id", f.patch("a", 999999, "done"), 404, "not_found")
	f.want("bhul id", f.admin("PATCH", "a", "/x", map[string]string{"status": "done"}), 404, "not_found")
	if n := f.id(`SELECT count(*) FROM audit_logs`); n != 0 {
		t.Errorf("atkano request e audit %d", n)
	}

	d := f.patch("a", exp, "done")
	if d.code != 200 || d.out["status"] != "done" || d.out["done_at"] == nil || d.out["id"] != float64(exp) ||
		keys(d.out) != "created_at done_at id kind phone status user_id" {
		t.Fatalf("done: %d %s", d.code, d.raw)
	}
	f.want("abar done", f.patch("a", exp, "done"), 409, "invalid_transition")
	f.want("done theke reject", f.patch("a", exp, "rejected", "x"), 409, "invalid_transition")
	f.want("done er por notun", f.ask("a.com", me, "export"), 201, "")
	exp2 := f.reqID(r1, "export")
	rj := f.patch("a", exp2, "rejected", "  porichoy mile na  ")
	if rj.code != 200 || rj.out["status"] != "rejected" || rj.out["done_at"] == nil {
		t.Fatalf("reject: %d %s", rj.code, rj.raw)
	}
	f.want("rejected theke done", f.patch("a", exp2, "done"), 409, "invalid_transition")
	// pending age, tarpor shesh howa
	if al := f.admin("GET", "a", "", nil); items(al)[0]["id"] != float64(del) || items(al)[len(items(al))-1]["status"] == "pending" {
		t.Errorf("kram: %s", al.raw)
	}
	if p := f.admin("GET", "a", "?status=rejected", nil); p.out["total"] != 1.0 {
		t.Errorf("filter: %s", p.raw)
	}

	log := f.str(`SELECT string_agg(concat_ws(' ', action, entity_type, entity_id, after::text), '; ' ORDER BY id)
		FROM audit_logs WHERE shop_id = $1 AND staff_id IS NOT NULL`, f.a)
	want := fmt.Sprintf(`privacy.done privacy_request %d {"kind": "export"}; privacy.reject privacy_request %d {"kind": "export", "reason": "porichoy mile na"}`, exp, exp2)
	if log != want {
		t.Errorf("audit: %s", log)
	}
}

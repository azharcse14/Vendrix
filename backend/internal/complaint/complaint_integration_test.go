package complaint_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"vendrix/backend/internal/auth"
	"vendrix/backend/internal/complaint"
	"vendrix/backend/internal/dbtest"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/shop"
)

type fx struct {
	t        *testing.T
	d        *sql.DB
	a, b     int64
	srv      http.Handler
	logs     bytes.Buffer
	now      time.Time // IP limit er ghori
	peer     int
	verified int // siteverify koybar
}

type resp struct {
	code    int
	err     string
	fields  map[string]any
	out     map[string]any
	headers http.Header
}

func newFx(t *testing.T) *fx {
	f := &fx{t: t, d: dbtest.New(t), now: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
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
	// token "tok" thik, "other" onno site er, "down" e Cloudflare er bhul
	sv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.verified++
		switch r.PostFormValue("response") {
		case "tok":
			w.Write([]byte(`{"success":true,"hostname":"a.com"}`))
		case "tokb":
			w.Write([]byte(`{"success":true,"hostname":"b.com"}`))
		case "down":
			w.WriteHeader(http.StatusBadGateway)
		default:
			w.Write([]byte(`{"success":false}`))
		}
	}))
	t.Cleanup(sv.Close)
	log := slog.New(slog.NewTextHandler(&f.logs, nil))
	h := complaint.NewHandlers(f.d, log, auth.Turnstile{URL: sv.URL, Secret: "s"})
	h.IPLimit.SetClock(func() time.Time { return f.now })
	mux := http.NewServeMux()
	h.Routes(mux, httpx.ShopFromHost(log, func(_ context.Context, domain string) (httpx.Shop, bool, error) {
		id, ok := ids[strings.TrimSuffix(domain, ".com")]
		return httpx.Shop{ID: id, Domain: domain, Status: "active"}, ok, nil
	}))
	// admin: cookie er value = shop er slug (role check TestAdminRouteRoles e)
	h.AdminRoutes(mux, httpx.AdminSession(log, func(ctx context.Context, tok string) (st httpx.Staff, err error) {
		st = httpx.Staff{ShopID: ids[tok], Role: "owner"}
		err = f.d.QueryRowContext(ctx, `SELECT id FROM staff WHERE shop_id = $1`, st.ShopID).Scan(&st.ID)
		return st, err
	}))
	f.srv = httpx.ClientIP("")(httpx.JSONErrors(mux))
	return f
}

func (f *fx) do(r *http.Request) resp {
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	res := resp{code: w.Code, headers: w.Header()}
	json.Unmarshal(w.Body.Bytes(), &res.out)
	if e, ok := res.out["error"].(map[string]any); ok {
		res.err, _ = e["code"].(string)
		res.fields, _ = e["fields"].(map[string]any)
	}
	return res
}

func encode(b any) *bytes.Buffer {
	var buf bytes.Buffer
	if s, ok := b.(string); ok {
		buf.WriteString(s)
	} else if b != nil {
		json.NewEncoder(&buf).Encode(b)
	}
	return &buf
}

func (f *fx) sendFrom(host, peer string, b any) resp {
	r := httptest.NewRequest("POST", "/api/complaints", encode(b))
	r.RemoteAddr = peer
	r.Header.Set("X-Shop-Host", host)
	return f.do(r)
}

// send: protibar notun IP, jate limit e na pore.
func (f *fx) send(host string, b any) resp {
	f.peer++
	return f.sendFrom(host, fmt.Sprintf("192.0.2.%d:1", f.peer), b)
}

func (f *fx) admin(method, shop, path string, b any) resp {
	r := httptest.NewRequest(method, "/api/admin/complaints"+path, encode(b))
	r.AddCookie(&http.Cookie{Name: httpx.AdminCookieName, Value: shop})
	return f.do(r)
}

func (f *fx) id(q string, args ...any) int64 {
	f.t.Helper()
	var id int64
	if err := f.d.QueryRow(q, args...).Scan(&id); err != nil {
		f.t.Fatalf("%s: %v", q, err)
	}
	return id
}

func (f *fx) want(name string, r resp, code int, errCode string) {
	f.t.Helper()
	if r.code != code || r.err != errCode {
		f.t.Errorf("%s: %d %v, chai %d %s", name, r.code, r.out, code, errCode)
	}
}

// order: shop er order, customer ar recipient alada phone.
func (f *fx) order(shopID int64, number string) int64 {
	return f.id(`INSERT INTO orders (shop_id, order_number, public_token, idempotency_key, idempotency_hash,
		customer_name, customer_phone, recipient_name, recipient_phone, ship_district, ship_area, ship_address,
		subtotal, total, payment_method, status, display_status)
		VALUES ($1, $2, $2, $2, '\x00', 'C', '+8801711000001', 'R', '+8801711000002', 'Dhaka', 'Banani', 'Road', 100, 100,
		'cod', 'confirmed', 'confirmed') RETURNING id`, shopID, number)
}

func form(over ...any) map[string]any {
	m := map[string]any{"name": "Rahim", "phone": "01711-000001", "message": "ponno pai ni", "turnstile_token": "tok"}
	for i := 0; i < len(over); i += 2 {
		m[over[i].(string)] = over[i+1]
	}
	return m
}

// TestComplaintIntegration (7.2, 7.8, 11.10 item 2, 12.1, 14.2 test 18): form er validation, Turnstile, honeypot,
// order jora (na mille chupchap NULL), due_at 72 ghonta, IP te ghontay 5, log e PII na.
func TestComplaintIntegration(t *testing.T) {
	f := newFx(t)
	mine := f.order(f.a, "SA-1001")
	f.order(f.b, "SB-1001")

	r := f.send("a.com", form("name", "  Rahim  "))
	if r.code != 201 || fmt.Sprint(r.out) != "map[received:true]" || r.headers.Get("Cache-Control") != "no-store" {
		t.Fatalf("create: %d %v", r.code, r.out)
	}
	var row string
	if err := f.d.QueryRow(`SELECT concat_ws('|', shop_id = $1, name, phone, message, status, order_id IS NULL, vendor_id IS NULL,
		due_at - created_at = interval '72 hours', resolution IS NULL, resolved_at IS NULL) FROM complaints`, f.a).Scan(&row); err != nil {
		t.Fatal(err)
	}
	if row != "t|Rahim|+8801711000001|ponno pai ni|open|t|t|t|t|t" {
		t.Errorf("row: %s", row)
	}

	// order jora: number + phone (customer ba recipient). Na mille uttor ekoi, order_id NULL.
	for name, c := range map[string]struct {
		number, phone string
		linked        bool
	}{
		"customer":      {" sa-1001 ", "01711000001", true},
		"recipient":     {"SA-1001", "+8801711000002", true},
		"bhul phone":    {"SA-1001", "01711000009", false},
		"onno shop er":  {"SB-1001", "01711000001", false},
		"ochena number": {"SA-9999", "01711000001", false},
	} {
		msg := "order " + name
		r := f.send("a.com", form("order_number", c.number, "phone", c.phone, "message", msg))
		if r.code != 201 || fmt.Sprint(r.out) != "map[received:true]" {
			t.Errorf("%s: %d %v", name, r.code, r.out)
		}
		n := f.id(`SELECT coalesce(order_id, 0) FROM complaints WHERE message = $1`, msg)
		if (c.linked && n != mine) || (!c.linked && n != 0) {
			t.Errorf("%s: order_id %d", name, n)
		}
	}

	before, calls := f.id(`SELECT count(*) FROM complaints`), f.verified
	for name, c := range map[string]struct {
		field, code string
		body        any
	}{
		"naam nai":        {"name", "invalid", form("name", "  ")},
		"naam boro":       {"name", "invalid", form("name", strings.Repeat("ক", 101))},
		"phone":           {"phone", "invalid_phone", form("phone", "123")},
		"message nai":     {"message", "invalid", form("message", "")},
		"message boro":    {"message", "invalid", form("message", strings.Repeat("ক", 2001))},
		"NUL":             {"message", "invalid", form("message", "a\x00b")},
		"order_number":    {"order_number", "invalid", form("order_number", strings.Repeat("1", 21))},
		"honeypot":        {"website", "invalid", form("website", "http://spam")},
		"ochena field":    {"body", "invalid", form("status", "resolved")},
		"bhanga JSON":     {"body", "invalid", "{"},
		"order_id pathay": {"body", "invalid", form("order_id", 1)},
	} {
		r := f.send("a.com", c.body)
		if r.code != 400 || r.err != "validation_failed" || r.fields[c.field] != c.code {
			t.Errorf("%s: %d %v", name, r.code, r.out)
		}
	}
	if f.verified != calls {
		t.Errorf("bhul form e siteverify %d bar", f.verified-calls)
	}
	for name, tok := range map[string]string{"nai": "", "bhul": "x", "onno site": "tokb"} {
		f.want("Turnstile "+name, f.send("a.com", form("turnstile_token", tok)), 400, "turnstile_failed")
	}
	f.want("siteverify down", f.send("a.com", form("turnstile_token", "down", "message", "gopon-kotha")), 500, "internal")
	if n := f.id(`SELECT count(*) FROM complaints`); n != before {
		t.Errorf("atkano request e row: %d → %d", before, n)
	}
	if s := f.logs.String(); !strings.Contains(s, "complaint") || strings.Contains(s, "gopon-kotha") || strings.Contains(s, "1711000001") || strings.Contains(s, "Rahim") {
		t.Errorf("log: %s", s)
	}
	f.want("seema porjonto", f.send("a.com", form("name", strings.Repeat("ক", 100), "message", strings.Repeat("ক", 2000))), 201, "")

	// IP te ghontay 5 (7.8): bhul request o gone; shop alada
	const ip = "198.51.100.7:1"
	for i := range 5 {
		f.want(fmt.Sprint("limit ", i), f.sendFrom("a.com", ip, form()), 201, "")
	}
	r = f.sendFrom("a.com", ip, form())
	f.want("6 tomo", r, 429, "rate_limited")
	if r.headers.Get("Retry-After") != "3600" {
		t.Errorf("Retry-After %q", r.headers.Get("Retry-After"))
	}
	f.want("onno IP", f.sendFrom("a.com", "198.51.100.8:1", form()), 201, "")
	f.want("onno shop", f.sendFrom("b.com", ip, form("turnstile_token", "tokb")), 201, "")
	f.now = f.now.Add(time.Hour)
	f.want("porer ghonta", f.sendFrom("a.com", ip, form()), 201, "")
}

const adminKeys = "[created_at due_at id message name order_id order_number phone resolution resolved_at status]"

func items(r resp) []map[string]any {
	var out []map[string]any
	list, _ := r.out["items"].([]any)
	for _, v := range list {
		out = append(out, v.(map[string]any))
	}
	return out
}

func names(r resp) string {
	var out []string
	for _, it := range items(r) {
		out = append(out, it["name"].(string))
	}
	return strings.Join(out, " ")
}

// TestComplaintAdminIntegration (7.7, 11.10 item 2, 13; Rule 3): list er kram ar filter, status er niyom, audit e
// shudhu status, due_at bodlay na, onno shop er kichu na.
func TestComplaintAdminIntegration(t *testing.T) {
	f := newFx(t)
	oid := f.order(f.a, "SA-1001")
	add := func(name, status string, due, resolved int) int64 {
		return f.id(`INSERT INTO complaints (shop_id, name, phone, message, status, due_at, resolved_at)
			VALUES ($1, $2, '+8801711000001', 'm', $3, now() + make_interval(hours => $4),
				CASE WHEN $3 = 'resolved' THEN now() - make_interval(hours => $5) END) RETURNING id`, f.a, name, status, due, resolved)
	}
	late := add("late", "in_progress", -5, 0)
	soon := add("soon", "open", 5, 0)
	add("old", "resolved", -100, 50)
	add("new", "resolved", -200, 1)
	if _, err := f.d.Exec(`UPDATE complaints SET order_id = $1 WHERE id = $2`, oid, late); err != nil {
		t.Fatal(err)
	}

	r := f.admin("GET", "a", "", nil)
	f.want("list", r, 200, "")
	if names(r) != "late soon new old" || r.out["total"] != 4.0 || r.headers.Get("Cache-Control") != "no-store" {
		t.Fatalf("kram: %s %v", names(r), r.out)
	}
	it := items(r)[0]
	if fmt.Sprint(slices.Sorted(maps.Keys(it))) != adminKeys || it["order_id"] != float64(oid) || it["order_number"] != "SA-1001" ||
		it["phone"] != "+8801711000001" || it["resolution"] != nil || it["resolved_at"] != nil || items(r)[1]["order_number"] != nil {
		t.Errorf("row: %v", it)
	}
	for q, want := range map[string]string{"?status=open": "soon", "?status=in_progress": "late", "?status=resolved": "new old",
		"?page=2&limit=1": "soon"} {
		if got := names(f.admin("GET", "a", q, nil)); got != want {
			t.Errorf("%s: %q", q, got)
		}
	}
	for field, q := range map[string]string{"status": "?status=closed", "limit": "?limit=101"} {
		if r := f.admin("GET", "a", q, nil); r.code != 400 || r.fields[field] == nil {
			t.Errorf("%s: %d %v", q, r.code, r.out)
		}
	}

	patch := func(shop string, id int64, b any) resp { return f.admin("PATCH", shop, fmt.Sprintf("/%d", id), b) }
	st := func(s string, res ...string) map[string]any {
		m := map[string]any{"status": s}
		if len(res) > 0 {
			m["resolution"] = res[0]
		}
		return m
	}
	for name, c := range map[string]struct {
		field string
		body  any
	}{
		"status nai":               {"status", `{}`},
		"ochena status":            {"status", st("closed")},
		"resolution chhara":        {"resolution", st("resolved")},
		"khali resolution":         {"resolution", st("resolved", "  ")},
		"boro resolution":          {"resolution", st("resolved", strings.Repeat("ক", 2001))},
		"NUL":                      {"resolution", st("resolved", "a\x00")},
		"in_progress e resolution": {"resolution", st("in_progress", "x")},
		"ochena field":             {"body", `{"status":"resolved","due_at":"2027-01-01"}`},
	} {
		if r := patch("a", soon, c.body); r.code != 400 || r.err != "validation_failed" || r.fields[c.field] == nil {
			t.Errorf("%s: %d %v", name, r.code, r.out)
		}
	}
	f.want("ochena id", patch("a", 999999, st("in_progress")), 404, "not_found")
	f.want("bhul id", f.admin("PATCH", "a", "/x", st("in_progress")), 404, "not_found")
	if r := f.admin("GET", "b", "", nil); r.code != 200 || r.out["total"] != 0.0 {
		t.Errorf("b er list: %d %v", r.code, r.out)
	}
	f.want("b er PATCH", patch("b", soon, st("in_progress")), 404, "not_found")

	due := f.id(`SELECT extract(epoch FROM due_at)::bigint FROM complaints WHERE id = $1`, soon)
	f.want("ekoi", patch("a", soon, st("open")), 409, "invalid_transition")
	r = patch("a", soon, st("in_progress"))
	if r.code != 200 || r.out["status"] != "in_progress" || r.out["resolved_at"] != nil || r.headers.Get("Cache-Control") != "no-store" ||
		fmt.Sprint(slices.Sorted(maps.Keys(r.out))) != adminKeys {
		t.Fatalf("in_progress: %d %v", r.code, r.out)
	}
	f.want("ulta", patch("a", soon, st("open")), 409, "invalid_transition")
	f.want("abar in_progress", patch("a", soon, st("in_progress")), 409, "invalid_transition")
	r = patch("a", soon, st("resolved", "  ferot dewa holo  "))
	if r.code != 200 || r.out["status"] != "resolved" || r.out["resolution"] != "ferot dewa holo" || r.out["resolved_at"] == nil {
		t.Fatalf("resolved: %d %v", r.code, r.out)
	}
	for _, to := range []map[string]any{st("open"), st("in_progress"), st("resolved", "abar")} {
		f.want("reopen na", patch("a", soon, to), 409, "invalid_transition")
	}
	if got := f.id(`SELECT extract(epoch FROM due_at)::bigint FROM complaints WHERE id = $1`, soon); got != due {
		t.Errorf("due_at bodleche")
	}
	open := add("direct", "open", 5, 0)
	f.want("open → resolved", patch("a", open, st("resolved", "ok")), 200, "")

	var log string
	if err := f.d.QueryRow(`SELECT string_agg(concat_ws(' ', action, entity_type, before::text, after::text), '; ' ORDER BY id)
		FROM audit_logs WHERE shop_id = $1 AND entity_id = $2 AND staff_id IS NOT NULL`, f.a, soon).Scan(&log); err != nil {
		t.Fatal(err)
	}
	if want := `complaint.update complaint {"status": "open"} {"status": "in_progress"}; ` +
		`complaint.update complaint {"status": "in_progress"} {"status": "resolved"}`; log != want {
		t.Errorf("audit: %s", log)
	}
	if n := f.id(`SELECT count(*) FROM audit_logs`); n != 3 {
		t.Errorf("audit %d, chai 3", n)
	}
}

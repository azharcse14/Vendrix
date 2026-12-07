package review_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"vendrix/backend/internal/httpx"
)

// admin: shop (slug) er owner er cookie diye admin route.
func (f *fx) admin(method, shop, path string, b any) resp {
	var buf bytes.Buffer
	if s, ok := b.(string); ok {
		buf.WriteString(s)
	} else if b != nil {
		json.NewEncoder(&buf).Encode(b)
	}
	r := httptest.NewRequest(method, "/api/admin/reviews"+path, &buf)
	r.AddCookie(&http.Cookie{Name: httpx.AdminCookieName, Value: shop})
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

func (f *fx) patch(shop string, id int64, b any) resp {
	return f.admin("PATCH", shop, fmt.Sprintf("/%d", id), b)
}

const adminKeys = "[comment created_at id is_hidden order_id order_number product_id product_name rating reviewer_name updated_at]"

// TestReviewModerationIntegration (7.7, 8.14 item 10, 11.9): list ar filter; hide biyog, unhide jog, ekoi value
// no-op, audit e shudhu is_hidden.
func TestReviewModerationIntegration(t *testing.T) {
	f := newFx(t)
	p, v := f.product("rice")
	var ids []int64
	var o ord
	for i, name := range []string{"n1", "n2"} { // n1 purono
		o = f.order("delivered", nil, v)
		f.want(name, f.post(body(o, p, 2+3*i, "", name)), 201, "")
		ids = append(ids, f.id(`SELECT id FROM reviews WHERE order_id = $1`, o.id))
		f.exec(`UPDATE reviews SET created_at = now() - make_interval(days => $2) WHERE order_id = $1`, o.id, 10-i)
	}

	r := f.admin("GET", "a", "", nil)
	f.want("list", r, 200, "")
	list := items(r)
	if r.out["total"] != 2.0 || r.out["page"] != 1.0 || len(list) != 2 || r.headers.Get("Cache-Control") != "no-store" {
		t.Fatalf("list: %v", r.out)
	}
	it := list[0] // notun age
	if keys(it) != adminKeys || it["id"] != float64(ids[1]) || it["product_id"] != float64(p) || it["order_id"] != float64(o.id) ||
		it["order_number"] != o.token || it["rating"] != 5.0 || it["reviewer_name"] != "n2" || it["comment"] != nil ||
		it["is_hidden"] != false || fmt.Sprint(it["product_name"]) != "map[bn:চাল]" {
		t.Errorf("row: %v", it)
	}

	hide := map[string]any{"is_hidden": true}
	r = f.patch("a", ids[1], hide)
	if r.code != 200 || keys(r.out) != adminKeys || r.out["is_hidden"] != true || r.headers.Get("Cache-Control") != "no-store" {
		t.Fatalf("hide: %d %v", r.code, r.out)
	}
	if got := f.rating(p); got != [2]int{2, 1} {
		t.Errorf("hide er por %v, chai 2/1", got)
	}
	if r := f.patch("a", ids[1], hide); r.code != 200 || r.out["is_hidden"] != true || f.rating(p) != [2]int{2, 1} {
		t.Errorf("abar hide: %d %v %v", r.code, r.out, f.rating(p))
	}

	for q, want := range map[string]int64{"?hidden=1": ids[1], "?hidden=0": ids[0], "?rating=5": ids[1], "?hidden=0&rating=2": ids[0]} {
		if got := items(f.admin("GET", "a", q, nil)); len(got) != 1 || got[0]["id"] != float64(want) {
			t.Errorf("%s: %v", q, got)
		}
	}
	if r := f.admin("GET", "a", "?rating=3", nil); r.code != 200 || fmt.Sprint(r.out["items"]) != "[]" {
		t.Errorf("khali: %d %v", r.code, r.out)
	}
	if got := items(f.admin("GET", "a", "?page=2&limit=1", nil)); len(got) != 1 || got[0]["id"] != float64(ids[0]) {
		t.Errorf("page 2: %v", got)
	}
	for field, q := range map[string]string{"hidden": "?hidden=true", "rating": "?rating=6", "limit": "?limit=101"} {
		if r := f.admin("GET", "a", q, nil); r.code != 400 || r.fields[field] == nil {
			t.Errorf("%s: %d %v", q, r.code, r.out)
		}
	}

	for field, b := range map[string]any{"is_hidden": `{}`, "body": `{"is_hidden":true,"rating":1}`} {
		if r := f.patch("a", ids[0], b); r.code != 400 || r.err != "validation_failed" || r.fields[field] == nil {
			t.Errorf("%v: %d %v", b, r.code, r.out)
		}
	}
	f.want("ochena id", f.patch("a", 999999, hide), 404, "not_found")
	f.want("bhul id", f.admin("PATCH", "a", "/x", hide), 404, "not_found")

	if r := f.patch("a", ids[1], map[string]any{"is_hidden": false}); r.code != 200 || r.out["is_hidden"] != false {
		t.Fatalf("unhide: %d %v", r.code, r.out)
	}
	f.want("abar unhide", f.patch("a", ids[1], map[string]any{"is_hidden": false}), 200, "")
	if got := f.rating(p); got != [2]int{7, 2} {
		t.Errorf("unhide er por %v, chai 7/2", got)
	}

	// no-op e audit na
	if n := f.id(`SELECT count(*) FROM audit_logs WHERE entity_type = 'review'`); n != 2 {
		t.Errorf("audit %d, chai 2", n)
	}
	for action, h := range map[string]string{"review.hide": "false>true", "review.unhide": "true>false"} {
		var got string
		if err := f.d.QueryRow(`SELECT (before->>'is_hidden') || '>' || (after->>'is_hidden') FROM audit_logs
			WHERE shop_id = $1 AND action = $2 AND entity_id = $3 AND staff_id IS NOT NULL
			AND before - 'is_hidden' = '{}' AND after - 'is_hidden' = '{}'`, f.a, action, ids[1]).Scan(&got); err != nil || got != h {
			t.Errorf("%s: %q %v", action, got, err)
		}
	}
}

// TestReviewShopIsolationIntegration (14.2 test 5, Rule 3): onno shop er staff dekhe na, bodlate pare na.
func TestReviewShopIsolationIntegration(t *testing.T) {
	f := newFx(t)
	p, v := f.product("rice")
	o := f.order("delivered", nil, v)
	f.want("create", f.post(body(o, p, 4, "", "R")), 201, "")
	id := f.id(`SELECT id FROM reviews`)
	if r := f.admin("GET", "b", "", nil); r.code != 200 || fmt.Sprint(r.out["items"]) != "[]" || r.out["total"] != 0.0 {
		t.Errorf("b er list: %d %v", r.code, r.out)
	}
	f.want("b er PATCH", f.patch("b", id, map[string]any{"is_hidden": true}), 404, "not_found")
	if n := f.id(`SELECT count(*) FROM reviews WHERE is_hidden`); n != 0 || f.rating(p) != [2]int{4, 1} {
		t.Errorf("a er review bodleche: %d %v", n, f.rating(p))
	}
	if n := f.id(`SELECT count(*) FROM audit_logs WHERE entity_type = 'review'`); n != 0 {
		t.Errorf("audit %d", n)
	}
}

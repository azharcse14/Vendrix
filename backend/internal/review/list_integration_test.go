package review_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http/httptest"
	"slices"
	"testing"

	"vendrix/backend/internal/order"
)

func (f *fx) get(host, path string) resp {
	r := httptest.NewRequest("GET", path, nil)
	r.RemoteAddr = "10.8.8.8:1"
	r.Header.Set("X-Shop-Host", host)
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	res := resp{code: w.Code, headers: w.Header()}
	json.Unmarshal(w.Body.Bytes(), &res.out)
	if e, ok := res.out["error"].(map[string]any); ok {
		res.err, _ = e["code"].(string)
	}
	return res
}

func items(r resp) (out []map[string]any) {
	list, _ := r.out["items"].([]any)
	for _, it := range list {
		out = append(out, it.(map[string]any))
	}
	return out
}

func keys(m map[string]any) string { return fmt.Sprint(slices.Sorted(maps.Keys(m))) }

// TestReviewListIntegration (7.2, 8.14): public list; lukano na, notun age, paged, order/user/phone na.
func TestReviewListIntegration(t *testing.T) {
	f := newFx(t)
	p, v := f.product("rice")
	// n1 shobcheye purono; "hidden" lukano
	for i, name := range []string{"n1", "n2", "hidden", "n3"} {
		o := f.order("delivered", nil, v)
		f.want(name, f.post(body(o, p, i+1, "", name)), 201, "")
		f.exec(`UPDATE reviews SET created_at = now() - make_interval(days => $2), is_hidden = $3 WHERE order_id = $1`,
			o.id, 10-i, name == "hidden")
	}
	names := func(r resp) (s []any) {
		for _, it := range items(r) {
			s = append(s, it["reviewer_name"])
		}
		return s
	}
	r := f.get("a.com", "/api/products/rice/reviews")
	f.want("list", r, 200, "")
	if fmt.Sprint(names(r)) != "[n3 n2 n1]" || r.out["total"] != 3.0 || r.out["page"] != 1.0 || r.out["limit"] != 24.0 {
		t.Fatalf("list: %v", r.out)
	}
	if it := items(r)[0]; keys(it) != "[comment created_at rating reviewer_name]" || it["comment"] != nil || it["rating"] != 4.0 {
		t.Errorf("item: %v", it)
	}
	r = f.get("a.com", "/api/products/rice/reviews?page=2&limit=2")
	if fmt.Sprint(names(r)) != "[n1]" || r.out["total"] != 3.0 {
		t.Errorf("page 2: %v", r.out)
	}
	f.want("bhul limit", f.get("a.com", "/api/products/rice/reviews?limit=101"), 400, "validation_failed")

	f.product("oil")
	if r := f.get("a.com", "/api/products/oil/reviews"); r.code != 200 || fmt.Sprint(r.out["items"]) != "[]" {
		t.Errorf("khali list: %d %v", r.code, r.out)
	}
	f.want("nai", f.get("a.com", "/api/products/nai/reviews"), 404, "not_found")
	f.want("NUL", f.get("a.com", "/api/products/x%00y/reviews"), 404, "not_found")
	f.want("onno shop", f.get("b.com", "/api/products/rice/reviews"), 404, "not_found")
	f.exec(`UPDATE product_variants SET is_active = false WHERE id = $1`, v)
	f.want("active variant nai", f.get("a.com", "/api/products/rice/reviews"), 404, "not_found")
	f.exec(`UPDATE product_variants SET is_active = true WHERE id = $1`, v)
	f.exec(`UPDATE products SET is_active = false WHERE id = $1`, p)
	f.want("inactive", f.get("a.com", "/api/products/rice/reviews"), 404, "not_found")
}

// TestReviewOrderViewIntegration (7.5, 8.14 item 8): review page er item ar order view er can_review.
func TestReviewOrderViewIntegration(t *testing.T) {
	f := newFx(t)
	p, v := f.product("rice")
	p2, v2 := f.product("oil")

	list := func(o ord) []map[string]any {
		t.Helper()
		r := f.get("a.com", "/api/orders/"+o.token+"/reviews")
		f.want("order reviews", r, 200, "")
		if r.headers.Get("Cache-Control") != "no-store" || r.out["items"] == nil {
			t.Errorf("header/items: %v %v", r.headers, r.out)
		}
		return items(r)
	}
	canReview := func(o ord) any {
		t.Helper()
		view, err := order.ViewByToken(context.Background(), f.d, f.a, o.token)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(view)
		var m map[string]any
		json.Unmarshal(b, &m)
		return m["can_review"]
	}

	shipped := f.order("shipped", nil, v)
	if got := list(shipped); len(got) != 0 || canReview(shipped) != false {
		t.Errorf("delivered na: %v %v", got, canReview(shipped))
	}

	// ek product dui line e ekbar; removed item er product na
	o := f.order("delivered", nil, v, v)
	f.item(o, v2, "removed")
	got := list(o)
	if len(got) != 1 || keys(got[0]) != "[can_review name product_id review]" || got[0]["product_id"] != float64(p) ||
		got[0]["can_review"] != true || got[0]["review"] != nil || fmt.Sprint(got[0]["name"]) != "map[bn:চাল]" {
		t.Fatalf("delivered: %v", got)
	}
	if canReview(o) != true {
		t.Error("view can_review: true chai")
	}

	// ager review: bhora, lukano holeo; porer return eo thake ar edit chole
	f.want("create", f.post(body(o, p, 4, "valo", "R")), 201, "")
	f.exec(`UPDATE reviews SET is_hidden = true WHERE order_id = $1`, o.id)
	f.exec(`UPDATE order_fulfillments SET status = 'returned' WHERE id = $1`, o.fulfillment)
	got = list(o)
	want := "map[comment:valo is_editable:true rating:4 reviewer_name:R]"
	if len(got) != 1 || got[0]["can_review"] != true || fmt.Sprint(got[0]["review"]) != want || canReview(o) != true {
		t.Fatalf("ager review: %v %v", got, canReview(o))
	}

	f.exec(`UPDATE reviews SET created_at = now() - interval '31 days' WHERE order_id = $1`, o.id)
	got = list(o)
	rv, _ := got[0]["review"].(map[string]any)
	if got[0]["can_review"] != false || rv["is_editable"] != false || canReview(o) != false {
		t.Errorf("30 din par: %v %v", got, canReview(o))
	}

	// ek product bondho holeo onno delivered product baki thakle order e can_review
	f.item(o, v2, "active")
	f.exec(`UPDATE order_fulfillments SET status = 'delivered' WHERE id = $1`, o.fulfillment)
	got = list(o)
	if len(got) != 2 || got[0]["product_id"] != float64(p) || got[1]["product_id"] != float64(p2) || canReview(o) != true {
		t.Errorf("dui product: %v", got)
	}

	f.want("token nai", f.get("a.com", "/api/orders/nai/reviews"), 404, "not_found")
	f.want("NUL", f.get("a.com", "/api/orders/x%00y/reviews"), 404, "not_found")
	f.want("onno shop", f.get("b.com", "/api/orders/"+o.token+"/reviews"), 404, "not_found")
}

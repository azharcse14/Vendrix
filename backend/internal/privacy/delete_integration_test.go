package privacy_test

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"vendrix/backend/internal/auth"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/shop"
)

// state: ek customer er shob kichu, jate onno er delete e kichu bodlalo kina ek tulonay dhora jay.
func (f *fx) state(c cust) string {
	return f.str(`SELECT concat_ws(' | ',
		(SELECT concat_ws(',', phone, name, email, deleted_at) FROM users WHERE id = $2),
		(SELECT count(*) FROM addresses WHERE user_id = $2),
		(SELECT count(*) FROM wishlists WHERE user_id = $2),
		(SELECT count(*) FROM carts c JOIN cart_items i ON i.cart_id = c.id WHERE c.user_id = $2),
		(SELECT count(*) FROM otp_codes WHERE shop_id = $1 AND phone = $3),
		(SELECT string_agg((revoked_at IS NULL)::text, ',' ORDER BY id) FROM sessions WHERE user_id = $2),
		(SELECT string_agg(concat_ws(',', order_number, user_id, customer_name, customer_phone, ship_address, total), ';' ORDER BY id)
			FROM orders WHERE shop_id = $1 AND customer_phone = $3),
		(SELECT string_agg(r.reviewer_name || ',' || r.comment, ';' ORDER BY r.id) FROM reviews r
			JOIN orders o ON o.id = r.order_id WHERE o.shop_id = $1 AND o.customer_phone = $3),
		(SELECT string_agg(concat_ws(',', name, phone, message, resolution), ';' ORDER BY id) FROM complaints
			WHERE shop_id = $1 AND phone = $3),
		(SELECT string_agg(concat_ws(',', kind, status, phone), ';' ORDER BY id) FROM privacy_requests WHERE user_id = $2))`,
		c.shop, c.user, c.phone)
}

// TestPrivacyDeleteIntegration (11.10 item 5, 6 er delete niyom, 8.2 step 5, 8.14 item 5): open order ba pending
// refund e 409 ar kichu bodlay na; na hole anonymize (shop_app role e, DB CHECK shoho); order, complaint, audit
// thake; onno customer ar onno shop er kichu bodlay na.
func TestPrivacyDeleteIntegration(t *testing.T) {
	f := newFx(t)
	me := f.seed(f.a, rahim, "MINE")
	other := f.seed(f.a, karim, "OTHER")
	inB := f.seed(f.b, rahim, "BSHOP") // ekoi phone, onno shop
	f.order(me, "SA-1", false, "delivered")
	guest := f.order(me, "SA-2", true, "shipped") // jora-na-hoya guest order o atkay
	f.order(other, "SA-3", false, "open")
	f.order(inB, "SB-1", false, "open")
	f.order(inB, "SB-2", true, "delivered")
	f.complaint(me, rahim, "MINE obhijog")
	f.exec(`INSERT INTO blocked_phones (shop_id, phone) VALUES ($1, $2)`, f.a, rahim)
	tok, tok2, otherTok, bTok := f.session(f.a, me.user), f.session(f.a, me.user), f.session(f.a, other.user), f.session(f.b, inB.user)
	for _, c := range []struct{ host, tok string }{{"a.com", otherTok}, {"b.com", bTok}} {
		f.want("onno der request", f.ask(c.host, c.tok, "delete"), 201, "")
	}
	f.want("export request", f.ask("a.com", tok, "export"), 201, "")
	f.want("delete request", f.ask("a.com", tok, "delete"), 201, "")
	id, expID := f.reqID(me.user, "delete"), f.reqID(me.user, "export")
	mine, others, bs := f.state(me), f.state(other), f.state(inB)

	blocked := func(name string, orders, refunds float64) {
		t.Helper()
		r := f.patch("a", id, "done")
		f.want(name, r, 409, "invalid_transition")
		d := obj(obj(r.out["error"])["details"])
		if d["open_orders"] != orders || d["pending_refunds"] != refunds {
			t.Errorf("%s: details %v", name, d)
		}
		if got := f.state(me); got != mine {
			t.Errorf("%s: 409 er por bodlalo (guest order jora shoho rollback hobe):\n %s\n %s", name, mine, got)
		}
		if n := f.id(`SELECT count(*) FROM audit_logs WHERE action LIKE 'privacy.%'`); n != 0 {
			t.Errorf("%s: audit %d", name, n)
		}
	}
	for _, st := range []string{"open", "packed", "shipped"} {
		f.exec(`UPDATE order_fulfillments SET status = $2 WHERE order_id = $1`, guest, st)
		blocked(st+" order", 1, 0)
	}
	f.exec(`UPDATE order_fulfillments SET status = 'returned' WHERE order_id = $1`, guest)
	f.exec(`UPDATE refunds SET status = 'pending', done_at = NULL WHERE order_id = $1`, guest)
	blocked("pending refund", 0, 1)
	f.exec(`UPDATE refunds SET status = 'failed' WHERE order_id = $1`, guest)
	// cancelled order er open fulfillment dhora na
	dead := f.order(me, "SA-4", false, "open")
	f.exec(`UPDATE orders SET status = 'cancelled', display_status = 'cancelled' WHERE id = $1`, dead)

	// asol app role e (12.2 Data 6): kono onumoti kom pore ki na
	hasRole := f.str(`SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'shop_app')::text`) == "true"
	if hasRole {
		f.d.SetMaxOpenConns(1)
		f.exec(`SET ROLE shop_app`)
	} else {
		t.Log("shop_app role nai: owner role e cholche")
	}
	// duita admin eksathe: ekta-i hoy
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = f.patch("a", id, "done").code
		}()
	}
	wg.Wait()
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) {
		t.Fatalf("done: %v %s", codes, f.logs.String())
	}
	if hasRole {
		if u := f.str(`SELECT current_user::text`); u != "shop_app" {
			t.Fatalf("role: %s", u)
		}
		f.exec(`RESET ROLE`)
		f.d.SetMaxOpenConns(10)
	}

	if got := f.str(`SELECT concat_ws('|', phone IS NULL, name IS NULL, email IS NULL, deleted_at IS NOT NULL) FROM users WHERE id = $1`, me.user); got != "t|t|t|t" {
		t.Errorf("user: %s", got)
	}
	if got := f.str(`SELECT concat_ws('|',
		(SELECT count(*) FROM addresses WHERE user_id = $1),
		(SELECT count(*) FROM wishlists WHERE user_id = $1),
		(SELECT count(*) FROM carts WHERE user_id = $1),
		(SELECT count(*) FROM cart_items i JOIN carts c ON c.id = i.cart_id WHERE c.user_id = $1),
		(SELECT count(*) FROM otp_codes WHERE shop_id = $2 AND phone = $3),
		(SELECT count(*) FROM sessions WHERE user_id = $1 AND revoked_at IS NULL))`, me.user, f.a, rahim); got != "0|0|0|0|0|0" {
		t.Errorf("muche jawar kotha: %s", got)
	}
	// order er snapshot, taka thake; guest order account e jora
	if got := f.str(`SELECT string_agg(concat_ws(',', order_number, user_id = $1, customer_name, customer_phone, recipient_name, ship_address, total), ';' ORDER BY id)
		FROM orders WHERE shop_id = $2 AND customer_phone = $3`, me.user, f.a, rahim); got !=
		"SA-1,t,MINE Name,"+rahim+",MINE Name,MINE Road 1,10000;SA-2,t,MINE Name,"+rahim+",MINE Name,MINE Road 1,10000;SA-4,t,MINE Name,"+rahim+",MINE Name,MINE Road 1,10000" {
		t.Errorf("order: %s", got)
	}
	// review thake, naam bade (guest review o)
	if got := f.str(`SELECT string_agg(r.reviewer_name || ',' || r.comment || ',' || r.rating, ';' ORDER BY r.id) FROM reviews r
		JOIN orders o ON o.id = r.order_id WHERE o.shop_id = $1 AND o.customer_phone = $2`, f.a, rahim); got !=
		"Deleted user,MINE bhalo,4;Deleted user,MINE bhalo,4;Deleted user,MINE bhalo,4" {
		t.Errorf("review: %s", got)
	}
	if got := f.str(`SELECT concat_ws('|',
		(SELECT concat_ws(',', name, phone, message) FROM complaints WHERE shop_id = $2 AND phone = $3),
		(SELECT count(*) FROM blocked_phones WHERE shop_id = $2 AND phone = $3),
		(SELECT string_agg(concat_ws(',', kind, status, phone, done_at IS NOT NULL), ';' ORDER BY id) FROM privacy_requests WHERE user_id = $1))`,
		me.user, f.a, rahim); got != "MINE Name,"+rahim+",MINE obhijog|1|export,rejected,"+rahim+",t;delete,done,"+rahim+",t" {
		t.Errorf("je gulo thake: %s", got)
	}
	if got := f.str(`SELECT string_agg(concat_ws(' ', action, entity_id, after::text), '; ') FROM audit_logs WHERE action LIKE 'privacy.%'`); strings.Contains(got, "1711") ||
		!strings.HasPrefix(got, "privacy.done ") || !strings.HasSuffix(got, `{"kind": "delete"}`) || strings.Contains(got, ";") {
		t.Errorf("audit: %s", got)
	}
	// onno customer ar onno shop er kichu bodlay nai
	if got := f.state(other); got != others {
		t.Errorf("onno customer:\n %s\n %s", others, got)
	}
	if got := f.state(inB); got != bs {
		t.Errorf("onno shop:\n %s\n %s", bs, got)
	}
	f.want("onno customer er session", f.me("a.com", otherTok, "GET", "/privacy-requests", nil), 200, "")
	f.want("onno shop er session", f.me("b.com", bTok, "GET", "/privacy-requests", nil), 200, "")

	for _, tk := range []string{tok, tok2} {
		f.want("session", f.me("a.com", tk, "GET", "/privacy-requests", nil), 401, "unauthenticated")
	}
	f.want("abar", f.patch("a", id, "done"), 409, "invalid_transition")
	f.want("baki export", f.patch("a", expID, "done"), 409, "invalid_transition")

	// ekoi phone e OTP login: notun account, purono order pay na (8.2 step 4, 5)
	f.exec(`INSERT INTO otp_codes (shop_id, phone, purpose, code_hash, expires_at) VALUES ($1, $2, 'login', $3, now() + interval '5 minutes')`,
		f.a, rahim, auth.HashOTP("s", rahim, "login", "123456"))
	log := slog.New(slog.DiscardHandler)
	login := httpx.ShopFromHost(log, shop.NewResolver(f.d).Resolve)(http.HandlerFunc(
		auth.NewHandlers(f.d, log, "s", auth.Turnstile{},
			func(context.Context, *sql.Tx, int64, int64, string, string) (any, error) { return nil, nil }).VerifyOTP))
	req := httptest.NewRequest("POST", "/api/auth/otp/verify", strings.NewReader(`{"phone":"`+rahim+`","code":"123456"}`))
	req.Header.Set("X-Shop-Host", "a.com")
	rec := httptest.NewRecorder()
	login.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	fresh := f.id(`SELECT id FROM users WHERE shop_id = $1 AND phone = $2`, f.a, rahim)
	if fresh == me.user || f.id(`SELECT count(*) FROM orders WHERE user_id = $1`, fresh) != 0 {
		t.Errorf("notun account purono data pelo: user %d", fresh)
	}
}

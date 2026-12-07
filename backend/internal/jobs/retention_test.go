package jobs

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"vendrix/backend/internal/dbtest"
)

// TestRetentionIntegration (8.17 data.retention, 11.10 item 10): protidin ekbar (UTC din er dedupe_key); orders
// (placed_at), sessions ar audit_logs (created_at) er ip 180 din por NULL, shob shop e; baki column thake;
// shop_app role e chole (audit_logs e shudhu ip er onumoti); abar chalale kichu bodlay na.
func TestRetentionIntegration(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	w := NewWorker(d, slog.New(slog.DiscardHandler), nil)
	t0 := time.Date(2026, 11, 10, 23, 58, 0, 0, time.UTC)
	for _, at := range []time.Time{t0, t0.Add(time.Minute), t0.Add(5 * time.Minute), t0.Add(30 * time.Minute)} {
		if err := w.schedule(ctx, at); err != nil {
			t.Fatal(err)
		}
	}
	str := func(q string, args ...any) string {
		t.Helper()
		var s string
		if err := d.QueryRow(q, args...).Scan(&s); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return s
	}
	if got := str(`SELECT string_agg(dedupe_key, ' ' ORDER BY dedupe_key) FROM jobs WHERE kind = 'data.retention'`); got !=
		"data.retention:2026-11-10 data.retention:2026-11-11" {
		t.Errorf("data.retention keys = %q", got)
	}

	for i, slug := range []string{"a", "b"} {
		shop := str(`INSERT INTO shops (slug, name, order_prefix) VALUES ($1::text, jsonb_build_object('bn', $1::text), upper($1::text) || 'X') RETURNING id`, slug)
		for _, r := range []struct{ tag, ago string }{{"old", "181 days"}, {"new", "179 days"}} {
			n := slug + r.tag
			str(`INSERT INTO orders (shop_id, order_number, public_token, idempotency_key, idempotency_hash, customer_name,
				customer_phone, recipient_name, recipient_phone, ship_district, ship_area, ship_address, subtotal, total,
				payment_method, ip, placed_at) VALUES ($1, $2, $2, $2, '\x00', 'R', '+8801711000009', 'R', '+8801711000009',
				'Dhaka', 'x', 'x', 100, 100, 'cod', '10.0.0.1', now() - $3::interval) RETURNING id`, shop, n, r.ago)
			u := str(`INSERT INTO users (shop_id, phone) VALUES ($1, $2) RETURNING id`, shop,
				[]string{"+880171100000", "+880171100001"}[i]+map[string]string{"old": "1", "new": "2"}[r.tag])
			str(`INSERT INTO sessions (shop_id, token_hash, subject_type, user_id, ip, created_at, expires_at)
				VALUES ($1, convert_to($2, 'UTF8'), 'customer', $3, '10.0.0.2', now() - $4::interval, now()) RETURNING id`, shop, n, u, r.ago)
			str(`INSERT INTO audit_logs (shop_id, action, entity_type, ip, created_at)
				VALUES ($1, $2, 'x', '10.0.0.3', now() - $3::interval) RETURNING id`, shop, n, r.ago)
		}
	}

	// asol app role e (12.2 Data 6): audit_logs e ip chhara kono column UPDATE kora jay na
	hasRole := str(`SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'shop_app')::text`) == "true"
	if hasRole {
		d.SetMaxOpenConns(1)
		if _, err := d.Exec(`SET ROLE shop_app`); err != nil {
			t.Fatal(err)
		}
	} else {
		t.Log("shop_app role nai: owner role e cholche")
	}
	h, ok := w.handlers["data.retention"]
	if !ok {
		t.Fatal("data.retention handler nai")
	}
	state := func() string {
		return str(`SELECT string_agg(x, ' ' ORDER BY x COLLATE "C") FROM (
			SELECT 'order:' || order_number || '=' || coalesce(ip, '-') || '/' || customer_name x FROM orders
			UNION ALL SELECT 'session:' || convert_from(token_hash, 'UTF8') || '=' || coalesce(ip, '-') FROM sessions
			UNION ALL SELECT 'audit:' || action || '=' || coalesce(ip, '-') FROM audit_logs) s`)
	}
	const want = "audit:anew=10.0.0.3 audit:aold=- audit:bnew=10.0.0.3 audit:bold=- " +
		"order:anew=10.0.0.1/R order:aold=-/R order:bnew=10.0.0.1/R order:bold=-/R " +
		"session:anew=10.0.0.2 session:aold=- session:bnew=10.0.0.2 session:bold=-"
	for range 2 {
		if err := h(ctx, Job{Kind: "data.retention"}); err != nil {
			t.Fatal(err)
		}
		if got := state(); got != want {
			t.Errorf("state:\n %s\nchai:\n %s", got, want)
		}
	}
	if hasRole {
		if u := str(`SELECT current_user::text`); u != "shop_app" {
			t.Errorf("role: %s", u)
		}
	}
}

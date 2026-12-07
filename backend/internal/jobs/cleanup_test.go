package jobs

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"vendrix/backend/internal/alert"
	"vendrix/backend/internal/alert/alerttest"
	"vendrix/backend/internal/dbtest"
)

// TestSessionCleanupIntegration (8.17 session.cleanup): protidin ekbar; expire er 1 din por session, 2 din er
// purono otp_codes muche (shob shop); 24 ghontar phone lock, send limit ar diner SMS cap er row thake.
func TestSessionCleanupIntegration(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	w := NewWorker(d, slog.New(slog.DiscardHandler), nil)
	t0 := time.Date(2026, 11, 10, 23, 58, 0, 0, time.UTC)
	for _, at := range []time.Time{t0, t0.Add(time.Minute), t0.Add(5 * time.Minute)} {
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
	if got := str(`SELECT string_agg(dedupe_key, ' ' ORDER BY dedupe_key) FROM jobs WHERE kind = 'session.cleanup'`); got !=
		"session.cleanup:2026-11-10 session.cleanup:2026-11-11" {
		t.Errorf("session.cleanup keys = %q", got)
	}
	for i, slug := range []string{"a", "b"} {
		shop := str(`INSERT INTO shops (slug, name, order_prefix) VALUES ($1::text, jsonb_build_object('bn', $1::text), upper($1::text) || 'X') RETURNING id`, slug)
		u := str(`INSERT INTO users (shop_id, phone) VALUES ($1, '+8801711000001') RETURNING id`, shop)
		for tag, expired := range map[string]string{"old": "25 hours", "grace": "23 hours", "live": "-1 hour"} {
			str(`INSERT INTO sessions (shop_id, token_hash, subject_type, user_id, expires_at)
				VALUES ($1, convert_to($2, 'UTF8'), 'customer', $3, now() - $4::interval) RETURNING id`, shop, slug+tag, u, expired)
		}
		for _, ago := range []string{"49 hours", "47 hours", "1 minute"} {
			str(`INSERT INTO otp_codes (shop_id, phone, purpose, code_hash, created_at, expires_at)
				VALUES ($1, $2, 'login', '\x00', now() - $3::interval, now() - $3::interval + interval '5 minutes') RETURNING id`,
				shop, []string{"+8801711000001", "+8801711000002"}[i], ago)
		}
	}
	h, ok := w.handlers["session.cleanup"]
	if !ok {
		t.Fatal("session.cleanup handler nai")
	}
	for range 2 {
		if err := h(ctx, Job{Kind: "session.cleanup"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := str(`SELECT string_agg(convert_from(token_hash, 'UTF8'), ' ' ORDER BY token_hash) FROM sessions`); got != "agrace alive bgrace blive" {
		t.Errorf("session: %s", got)
	}
	if got := str(`SELECT count(*) || '/' || count(*) FILTER (WHERE created_at < now() - interval '48 hours') FROM otp_codes`); got != "4/0" {
		t.Errorf("otp mot/purono: %s", got)
	}
}

// TestBackupVerifyIntegration (8.17 backup.verify, 13.7 item 5): UTC mash e ekbar (28 tarikh er por na, karon
// done row 30 din e muche gele ekoi mash e abar hoto); webhook e restore test reminder; pathate na parle error.
func TestBackupVerifyIntegration(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	w := NewWorker(d, slog.New(slog.DiscardHandler), nil)
	for _, day := range []time.Time{
		time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 28, 0, 0, 0, 0, time.UTC),
	} {
		if err := w.schedule(ctx, day); err != nil {
			t.Fatal(err)
		}
	}
	var keys string
	if err := d.QueryRow(`SELECT string_agg(dedupe_key, ' ' ORDER BY dedupe_key) FROM jobs WHERE kind = 'backup.verify'`).Scan(&keys); err != nil {
		t.Fatal(err)
	}
	if keys != "backup.verify:2026-11 backup.verify:2027-01" {
		t.Errorf("backup.verify keys = %q", keys)
	}
	h, ok := w.handlers["backup.verify"]
	if !ok {
		t.Fatal("backup.verify handler nai")
	}
	if err := h(ctx, Job{Kind: "backup.verify"}); err != nil { // webhook nai: shudhu log
		t.Fatal(err)
	}
	wh, hook := alerttest.New(t)
	w.Alert = wh
	if err := h(ctx, Job{Kind: "backup.verify"}); err != nil {
		t.Fatal(err)
	}
	if got := hook.Next(t); !strings.Contains(got, "restore test") {
		t.Errorf("text %q", got)
	}
	w.Alert = alert.New("http://127.0.0.1:0", "local", slog.New(slog.DiscardHandler))
	if err := h(ctx, Job{Kind: "backup.verify"}); err == nil {
		t.Error("pathano fail e error chai (retry)")
	}
}

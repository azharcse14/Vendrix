package notify

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"vendrix/backend/internal/alert"
	"vendrix/backend/internal/alert/alerttest"
	"vendrix/backend/internal/jobs"
)

// TestSecurityAlertJob (8.17 alert.security, 12.2): webhook e event, shop ar id; phone (mask-o) ar ochena field na;
// webhook fail e error (job retry).
func TestSecurityAlertJob(t *testing.T) {
	ctx := context.Background()
	wh, hook := alerttest.New(t)
	h := SecurityAlertJob(slog.New(slog.DiscardHandler), wh)
	for payload, want := range map[string]string{
		`{"event":"otp_phone_lock","phone":"********001","x":"y"}`:       "security: otp_phone_lock (shop 7)",
		`{"event":"staff_mfa_lock","staff_id":3,"count":10}`:             "security: staff_mfa_lock (shop 7) staff_id=3 count=10",
		`{"provider":"sslcommerz","staff_id":3}`:                         "security: credential_changed (shop 7) staff_id=3 provider=sslcommerz",
		`{"event":"sms_cap_80","count":400,"cap":500}`:                   "security: sms_cap_80 (shop 7) count=400 cap=500",
		`{"event":"owner_added","staff_id":9,"by_staff_id":3,"name":""}`: "security: owner_added (shop 7) staff_id=9 by_staff_id=3",
	} {
		if err := h(ctx, jobs.Job{ShopID: 7, Payload: json.RawMessage(payload)}); err != nil {
			t.Fatal(err)
		}
		if got := hook.Next(t); got != "[local] "+want {
			t.Errorf("%s: %q, chai %q", payload, got, want)
		}
	}
	bad := SecurityAlertJob(slog.New(slog.DiscardHandler), alert.New("http://127.0.0.1:0/x", "local", slog.New(slog.DiscardHandler)))
	if err := bad(ctx, jobs.Job{Payload: json.RawMessage(`{}`)}); err == nil {
		t.Error("webhook fail e error chai")
	}
}

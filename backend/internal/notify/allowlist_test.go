package notify

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

type recordSMS struct{ to []string }

func (r *recordSMS) Send(_ context.Context, _ int64, to, _ string) error {
	r.to = append(r.to, to)
	return nil
}

// TestSMSAllowlist (13.1, 13.5 SMS_ALLOWLIST): staging e shudhu list er number e; baki skip (error na, job done) ar
// log e mask; khali list hole kichu na. Onno env e list-er kono probhab nai.
func TestSMSAllowlist(t *testing.T) {
	ctx := context.Background()
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	next := &recordSMS{}
	s := Allowlist(next, "staging", []string{"+8801711000001"}, log)
	for _, to := range []string{"+8801711000001", "+8801722000002"} {
		if err := s.Send(ctx, 1, to, "secret-text"); err != nil {
			t.Fatal(err)
		}
	}
	if err := Allowlist(next, "staging", nil, log).Send(ctx, 1, "+8801711000001", "x"); err != nil {
		t.Fatal(err)
	}
	if len(next.to) != 1 || next.to[0] != "+8801711000001" {
		t.Errorf("geche: %v", next.to)
	}
	if out := logs.String(); !strings.Contains(out, "002") || strings.Contains(out, "8801722000002") || strings.Contains(out, "secret-text") {
		t.Errorf("log: %s", out)
	}
	// provider na thakle list er number e ager moto fail (sms.send retry)
	if err := Allowlist(NewSMS("staging", log), "staging", []string{"+8801711000001"}, log).Send(ctx, 1, "+8801711000001", "x"); !errors.Is(err, ErrNoProvider) {
		t.Errorf("provider nai: %v", err)
	}
	for _, env := range []string{"local", "production"} {
		if got := Allowlist(next, env, nil, log); got != SMS(next) {
			t.Errorf("%s: wrapper chai na", env)
		}
	}
}

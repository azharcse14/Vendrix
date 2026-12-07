package config

import (
	"slices"
	"strings"
	"testing"
)

// TestLoadSMSAllowlist (13.5, M12 Q8): comma diye number, E.164 e; bhul number ba APP_ENV=production e set
// thakle config error; error e number na (PII).
func TestLoadSMSAllowlist(t *testing.T) {
	load := func(appEnv, list string) (Config, error) {
		kv := append([]string{"APP_ENV", appEnv, "DATABASE_URL", "postgres://a@h/db", "JASPR_INTERNAL_SECRET", secret,
			"ADMIN_ORIGINS", "https://admin.x.com", "SMS_ALLOWLIST", list}, authEnv...)
		return Load(env(kv...), Serve)
	}
	c, err := load("staging", " 01711-000001, +8801722000002 ,")
	if err != nil || !slices.Equal(c.SMSAllowlist, []string{"+8801711000001", "+8801722000002"}) {
		t.Errorf("staging: %v %v", c.SMSAllowlist, err)
	}
	for _, e := range []string{"staging", "production"} {
		if c, err := load(e, ""); err != nil || len(c.SMSAllowlist) != 0 {
			t.Errorf("%s khali: %v %v", e, c.SMSAllowlist, err)
		}
	}
	for _, bad := range [][2]string{{"production", "01711000001"}, {"staging", "01711000001,12345"}} {
		_, err := load(bad[0], bad[1])
		if err == nil || !strings.Contains(err.Error(), "SMS_ALLOWLIST") || strings.Contains(err.Error(), "12345") ||
			strings.Contains(err.Error(), "01711000001") {
			t.Errorf("%v: %v", bad, err)
		}
	}
}

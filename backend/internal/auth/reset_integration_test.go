package auth_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"vendrix/backend/internal/auth"
)

// TestStaffReset2FAIntegration (8.3 item 6, 7.7, Q8): reset-2fa ek transaction e TOTP (secret, nonce, key_version,
// last_step, v1.25: pending o) ar recovery code muche, shob session (active, mfa_pending) revoke, audit staff.reset_2fa (actor CLI:
// staff_id NULL, entity_id = staff). v1.72 (16.1 v1.47): notun temporary password, must_change_password, lock khole; purono
// password ar chole na, temp diye login setup_pending; audit e password na. Onno shop er staff e hat na; ochena shop/email e
// spashto error, kichu bodlay na.
func TestStaffReset2FAIntegration(t *testing.T) {
	f := newStaffFixture(t)
	ctx := context.Background()
	a, own := f.shops["a.com"], f.owner["a"]
	b, ownB := f.shops["b.com"], f.owner["b"]

	rec := f.totp(f.tempToken(t, "a"), f.code(own, 0))
	active := adminCookie(t, rec, 43200, "active")
	f.tempToken(t, "a") // mfa_pending session o thake
	f.tempToken(t, "b")
	f.exec(t, `INSERT INTO staff_recovery_codes (shop_id, staff_id, code_hash) VALUES ($1, $2, '\x01'), ($3, $4, '\x02')`, a, own, b, ownB)
	f.exec(t, `UPDATE staff SET totp_pending_enc = '\x01', totp_pending_nonce = '\x02', totp_pending_key_version = 1 WHERE id = $1`, own)

	for _, c := range []struct {
		slug, email string
		want        error
	}{
		{"nai", "o@a.com", auth.ErrShopNotFound},
		{"a", "nai@a.com", auth.ErrStaffNotFound},
		{"a", "o@b.com", auth.ErrStaffNotFound}, // shop b er staff shop a te na
	} {
		if pw, err := auth.ResetStaff2FA(ctx, f.d, c.slug, c.email); !errors.Is(err, c.want) || pw != "" {
			t.Errorf("%s %s: %v, chai %v", c.slug, c.email, err, c.want)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM audit_logs WHERE action = 'staff.reset_2fa'`); n != 0 {
		t.Errorf("ochena e audit %d", n)
	}

	f.exec(t, `UPDATE staff SET failed_logins = 7, locked_until = now() + interval '1 hour' WHERE id = $1`, own)
	temp, err := auth.ResetStaff2FA(ctx, f.d, "a", "O@A.com")
	if err != nil || len(temp) != 26 {
		t.Fatalf("temp password %d okkhor: %v", len(temp), err)
	}
	if n := f.count(t, `SELECT count(*) FROM staff WHERE id = $1 AND must_change_password AND failed_logins = 0
		AND locked_until IS NULL`, own); n != 1 {
		t.Error("must_change_password ba lock thik hoyni")
	}
	if n := f.count(t, `SELECT count(*) FROM audit_logs WHERE strpos(coalesce(after::text, ''), $1) > 0`, temp); n != 0 {
		t.Error("audit e password")
	}
	if rec := f.login("a", "o@a.com", staffPW); rec.Code == http.StatusOK {
		t.Error("purono password ekhono chole")
	}
	if n := f.count(t, `SELECT count(*) FROM staff WHERE id = $1 AND shop_id = $2 AND totp_secret_enc IS NULL
		AND totp_nonce IS NULL AND totp_key_version IS NULL AND totp_last_step IS NULL AND totp_pending_enc IS NULL
		AND totp_pending_nonce IS NULL AND totp_pending_key_version IS NULL`, own, a); n != 1 {
		t.Error("TOTP muche ni")
	}
	if n := f.count(t, `SELECT count(*) FROM staff_recovery_codes WHERE shop_id = $1 AND staff_id = $2`, a, own); n != 0 {
		t.Errorf("recovery code %d ta baki", n)
	}
	if n := f.count(t, `SELECT count(*) FROM sessions WHERE shop_id = $1 AND staff_id = $2 AND revoked_at IS NULL`, a, own); n != 0 {
		t.Errorf("session %d ta revoke hoyni", n)
	}
	wantErr(t, f.cookieReq("GET", "/api/admin/me", active, nil), 401, "unauthenticated", "reset er por purono cookie")
	if n := f.count(t, `SELECT count(*) FROM audit_logs WHERE shop_id = $1 AND action = 'staff.reset_2fa'
		AND staff_id IS NULL AND entity_type = 'staff' AND entity_id = $2 AND after->>'actor' = 'cli'`, a, own); n != 1 {
		t.Errorf("audit row %d ta", n)
	}
	f.setupSession(t, "a", temp) // porer login setup_pending (password ar TOTP setup)

	// shop b er owner e hat na
	if n := f.count(t, `SELECT count(*) FROM staff_recovery_codes WHERE shop_id = $1`, b); n != 1 {
		t.Errorf("shop b er recovery code %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM sessions WHERE shop_id = $1 AND revoked_at IS NULL`, b); n != 1 {
		t.Errorf("shop b er session %d", n)
	}
	if rec := f.login("b", "o@b.com", staffPW); rec.Code != http.StatusOK || f.count(t,
		`SELECT count(*) FROM staff WHERE id = $1 AND totp_secret_enc IS NOT NULL`, ownB) != 1 {
		t.Errorf("shop b: %d %s", rec.Code, rec.Body.String())
	}
}

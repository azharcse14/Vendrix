package auth_test

import (
	"log/slog"
	"net/http"
	"testing"

	"vendrix/backend/internal/auth"
	"vendrix/backend/internal/httpx"
)

// TestSMSCapAlertIntegration (13.8, 16.1 M12 Q11): ajker OTP cap er 80% chhule alert.security sms_cap_80,
// shop e dine ekta; tar age na.
func TestSMSCapAlertIntegration(t *testing.T) {
	f := newOTPFixture(t)
	a := f.shops["a.com"]
	f.exec(t, `UPDATE shop_settings SET published = jsonb_set(published, '{checkout,sms_daily_cap}', '10') WHERE shop_id = $1`, a)
	jobs := func() int {
		return f.count(t, `SELECT count(*) FROM jobs WHERE kind = 'alert.security' AND shop_id = $1`, a)
	}
	for i := range 7 {
		sent(t, f.send(t, "a.com", "0171100010"+string(rune('0'+i)), "ok:a.com"), "80% er age")
	}
	if n := jobs(); n != 0 {
		t.Fatalf("7/10 e alert %d", n)
	}
	sent(t, f.send(t, "a.com", "01711000108", "ok:a.com"), "8 tomo")
	sent(t, f.send(t, "a.com", "01711000109", "ok:a.com"), "9 tomo")
	if n := f.count(t, `SELECT count(*) FROM jobs WHERE kind = 'alert.security' AND shop_id = $1
		AND payload = '{"event":"sms_cap_80","count":8,"cap":10}'
		AND dedupe_key = 'alert.sms_cap:' || $1 || ':' || to_char(now() AT TIME ZONE 'Asia/Dhaka', 'YYYY-MM-DD')`, a); n != 1 || jobs() != 1 {
		t.Errorf("sms_cap alert %d, mot %d", n, jobs())
	}
}

// TestOwnerAddedAlertIntegration (16.1 v1.47, M12 Q4): notun owner (create ba promote) e alert.security
// owner_added; onno role ba bodol chhara patch e na.
func TestOwnerAddedAlertIntegration(t *testing.T) {
	sf := newStaffFixture(t)
	f := &staffAdminFx{staffFixture: sf, t: t, log: &syncBuf{}}
	mux := http.NewServeMux()
	auth.NewStaffAdmin(f.d, slog.New(slog.DiscardHandler)).AdminRoutes(mux, func(h http.Handler) http.Handler { return h })
	f.srv = httpx.JSONErrors(mux)
	a := f.shops["a.com"]
	owner := httpx.Staff{ID: f.owner["a"], ShopID: a, Role: "owner"}
	add := func(email, role string) int64 {
		p := f.want(owner, "POST", "/api/admin/staff", map[string]string{"email": email, "name": "N", "role": role}, http.StatusCreated, "")
		return int64(p["id"].(float64))
	}
	notices := func(id int64) int {
		return f.count(t, `SELECT count(*) FROM jobs WHERE kind = 'alert.security' AND shop_id = $1
			AND payload = jsonb_build_object('event', 'owner_added', 'staff_id', $2::bigint, 'by_staff_id', $3::bigint)`, a, id, owner.ID)
	}
	co, st := add("co@a.com", "owner"), add("st@a.com", "staff")
	if notices(co) != 1 || notices(st) != 0 {
		t.Fatalf("create: owner %d staff %d", notices(co), notices(st))
	}
	f.want(owner, "PATCH", path(co, ""), map[string]string{"name": "N2"}, http.StatusOK, "")
	f.want(owner, "PATCH", path(st, ""), map[string]string{"role": "admin"}, http.StatusOK, "")
	if notices(co) != 1 || notices(st) != 0 {
		t.Errorf("naam/admin: owner %d staff %d", notices(co), notices(st))
	}
	f.want(owner, "PATCH", path(st, ""), map[string]string{"role": "owner"}, http.StatusOK, "")
	if notices(st) != 1 {
		t.Errorf("promote: %d", notices(st))
	}
}

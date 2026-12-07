package alert

import (
	"testing"
	"time"
)

// Check5xx: Test5xxAlert er bhetor (ghori fake korte package er bhetore).
func Check5xx(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	var got []string
	s := &spike{now: func() time.Time { return now }, notify: func(text string) { got = append(got, text) }}
	hit := func(n, status int, step time.Duration) {
		for range n {
			now = now.Add(step)
			s.observe(status)
		}
	}
	want := func(n int, why string) {
		t.Helper()
		if len(got) != n {
			t.Fatalf("%s: %d alert, chai %d", why, len(got), n)
		}
	}
	hit(100, 404, time.Second)
	hit(9, 500, time.Second)
	want(0, "9 ta")
	hit(1, 503, time.Second)
	want(1, "10 tomo")
	hit(100, 500, time.Second)
	want(1, "ghontar bhetore abar na")
	now = now.Add(time.Hour)
	hit(9, 500, time.Second)
	want(1, "purono gulo gona na")
	hit(1, 500, time.Second)
	want(2, "ghontar por")
	now = now.Add(2 * time.Hour)
	hit(30, 500, 40*time.Second) // 10 ta 6 minute e
	want(2, "dhire")
}

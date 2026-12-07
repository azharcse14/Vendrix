// Package alerttest: test er fake alert webhook.
//
// Feature doc: docs/features/ops.md
package alerttest

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"vendrix/backend/internal/alert"
)

// Hook: fake server; Texts e protiti alert er "text".
type Hook struct {
	URL   string
	Texts chan string
}

func New(t *testing.T) (*alert.Webhook, *Hook) {
	t.Helper()
	h := &Hook{Texts: make(chan string, 100)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil || r.Method != http.MethodPost ||
			r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("alert request: %s %q %v", r.Method, r.Header.Get("Content-Type"), err)
		}
		h.Texts <- m.Text
	}))
	t.Cleanup(srv.Close)
	h.URL = srv.URL
	return alert.New(srv.URL, "local", slog.New(slog.DiscardHandler)), h
}

// Next: porer alert; 2 second e na ele test fail.
func (h *Hook) Next(t *testing.T) string {
	t.Helper()
	select {
	case s := <-h.Texts:
		return s
	case <-time.After(2 * time.Second):
		t.Fatal("alert ashe ni")
		return ""
	}
}

// None: 200ms e kono alert na.
func (h *Hook) None(t *testing.T) {
	t.Helper()
	select {
	case s := <-h.Texts:
		t.Errorf("alert chai na: %q", s)
	case <-time.After(200 * time.Millisecond):
	}
}

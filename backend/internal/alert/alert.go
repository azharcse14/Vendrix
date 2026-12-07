// Package alert: admin alert er ek-i rasta (13.8, M12 Q4): ALERT_WEBHOOK_URL e JSON {"text": ...} POST.
// URL na thakle kichu na (caller er log thake). Text e personal data, token ba handler er error dewa jabe na
// (12.2); URL nije secret, tai error ar log e jay na.
//
// Feature doc: docs/features/ops.md
package alert

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"
)

const timeout = 10 * time.Second

// Webhook: nil ba khali URL e Send ar Go kichu kore na.
type Webhook struct {
	url, env string
	log      *slog.Logger
	client   *http.Client
}

// New: env (APP_ENV) text er age boshe, jate staging ar production ek channel e alada chena jay.
func New(url, env string, log *slog.Logger) *Webhook {
	// redirect mana na: POST er body GET hoye hariye jeto, ar "pathano holo" mone hoto
	return &Webhook{url: url, env: env, log: log, client: &http.Client{Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Send: job er handler e (error dile retry).
func (w *Webhook) Send(ctx context.Context, text string) error {
	if w == nil || w.url == "" {
		return nil
	}
	body, err := json.Marshal(map[string]string{"text": "[" + w.env + "] " + text})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.url, bytes.NewReader(body))
	if err != nil {
		return errors.New("alert webhook: URL bhul")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := w.client.Do(req)
	if err != nil {
		var ue *url.Error // tar Error() e puro URL
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("alert webhook: %w", err)
	}
	res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("alert webhook: status %d", res.StatusCode)
	}
	return nil
}

// Go: request ba worker na atkiye pathay; fail hole shudhu log.
// ponytail: retry, queue ar throttle nai (process bondho hole hariye jay, onek job fail e onek message);
// lagle jobs table diye.
func (w *Webhook) Go(text string) {
	if w == nil || w.url == "" {
		return
	}
	go func() {
		if err := w.Send(context.Background(), text); err != nil {
			w.log.Error("alert pathano jay ni", "text", text, "err", err)
		}
	}()
}

// 13.8, M12 Q5: window te limit ta 5xx hole alert, tarpor every porjonto chup.
const (
	spikeLimit  = 10
	spikeWindow = 5 * time.Minute
	spikeEvery  = time.Hour
)

type spike struct {
	mu     sync.Mutex
	now    func() time.Time
	notify func(string)
	last   [spikeLimit]time.Time // shesh 5xx gulo, ghurano
	i      int
	sent   time.Time
}

// Watch5xx: httpx.Log er status observer; memory te gone, tai restart e shunno.
func (w *Webhook) Watch5xx() func(status int) {
	return (&spike{now: time.Now, notify: w.Go}).observe
}

func (s *spike) observe(status int) {
	if status < 500 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.last[s.i] = now
	s.i = (s.i + 1) % spikeLimit
	oldest := s.last[s.i]
	if oldest.IsZero() || now.Sub(oldest) > spikeWindow || now.Sub(s.sent) < spikeEvery {
		return
	}
	s.sent = now
	s.notify(fmt.Sprintf("API 5xx: %d minute e %d ta ba beshi (log dekho)", int(spikeWindow.Minutes()), spikeLimit))
}

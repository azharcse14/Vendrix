package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"

	"vendrix/backend/internal/alert/alerttest"
	"vendrix/backend/internal/dbtest"
)

// TestJobFailedAlert (6.4, 8.17, 13.8): shesh attempt e fail ar sweep e webhook (kind, job id, shop; handler er
// error na, tate PII thakte pare); majher attempt e na.
func TestJobFailedAlert(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	wh, hook := alerttest.New(t)
	w := NewWorker(d, slog.New(slog.DiscardHandler), map[string]Handler{
		"t.bad": func(context.Context, Job) error { return errors.New("phone +8801711000001") },
	})
	w.Alert = wh
	if err := Enqueue(ctx, d, New{Kind: "t.bad", MaxAttempts: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	hook.None(t)
	if _, err := d.Exec(`UPDATE jobs SET run_at = now()`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := d.QueryRow(`SELECT id FROM jobs`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if got, want := hook.Next(t), fmt.Sprintf("[local] job failed: t.bad (job %d, shop 0)", id); got != want {
		t.Errorf("alert %q, chai %q", got, want)
	}
	if err := d.QueryRow(`INSERT INTO jobs (kind, attempts, max_attempts, locked_at) VALUES ('t.crash', 1, 1, now() - interval '6 minutes')
		RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := w.sweep(ctx, Job{}); err != nil {
		t.Fatal(err)
	}
	if got, want := hook.Next(t), fmt.Sprintf("[local] job failed: t.crash (job %d, shop 0)", id); got != want {
		t.Errorf("sweep alert %q, chai %q", got, want)
	}
}

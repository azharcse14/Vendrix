package alert_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"vendrix/backend/internal/alert"
	"vendrix/backend/internal/alert/alerttest"
)

// TestAlertWebhook (13.8, M12 Q4): JSON {"text"} e env shoho; URL khali ba nil hole kichu na; 2xx chhara
// (redirect o) error; error ar log e webhook URL (secret) na.
func TestAlertWebhook(t *testing.T) {
	ctx := context.Background()
	wh, hook := alerttest.New(t)
	if err := wh.Send(ctx, "job failed"); err != nil {
		t.Fatal(err)
	}
	if got := hook.Next(t); got != "[local] job failed" {
		t.Errorf("text %q", got)
	}
	wh.Go("async")
	if got := hook.Next(t); got != "[local] async" {
		t.Errorf("Go text %q", got)
	}

	var nilHook *alert.Webhook
	if err := nilHook.Send(ctx, "x"); err != nil {
		t.Error(err)
	}
	nilHook.Go("x")
	if err := alert.New("", "local", slog.New(slog.DiscardHandler)).Send(ctx, "x"); err != nil {
		t.Error(err)
	}

	redirect := httptest.NewServer(http.RedirectHandler(hook.URL, http.StatusFound))
	defer redirect.Close()
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	for _, u := range []string{redirect.URL, down.URL, "http://127.0.0.1:0", "://bad"} {
		err := alert.New(u+"/hook/TOPSECRET", "local", log).Send(ctx, "x")
		if err == nil {
			t.Errorf("%s: error chai", u)
		} else if strings.Contains(err.Error(), "TOPSECRET") {
			t.Errorf("error e URL: %v", err)
		}
	}
	hook.None(t)
}

// Test5xxAlert (13.8, M12 Q5): 5 minute e 10 ta 5xx e alert, ghontay ekbar; 4xx gona na.
func Test5xxAlert(t *testing.T) {
	alert.Check5xx(t)
}

// TestBackupFailAlert (13.7 item 7): shop-backup fail e (dhap fail ba config bhul) webhook; URL na thakle chup.
func TestBackupFailAlert(t *testing.T) {
	_, hook := alerttest.New(t)
	dir := t.TempDir()
	for name, script := range map[string]string{"psql": "echo /nowhere", "pg_dump": "exit 1", "age": "cat", "walg": "exit 1"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := func(env string) {
		t.Helper()
		f := filepath.Join(dir, "backup.env")
		if err := os.WriteFile(f, []byte(env), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", "../../../infra/backup/backup.sh")
		cmd.Env = []string{"PATH=" + dir + ":" + os.Getenv("PATH"), "BACKUP_ENV=" + f, "SHOP_WALG=" + filepath.Join(dir, "walg")}
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Fatalf("backup fail chai: %s", out)
		}
	}
	full := "AGE_RECIPIENT=age1x\nDUMP_DEST=x:y\n"
	for _, env := range []string{full, "DUMP_DEST=x:y\n"} {
		run(env + "ALERT_WEBHOOK_URL=" + hook.URL + "\n")
		if got := hook.Next(t); !strings.Contains(got, "backup fail") {
			t.Errorf("text %q", got)
		}
	}
	run(full)
	hook.None(t)
}

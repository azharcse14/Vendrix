# Ops: admin alert

Design: 8.17, 13.7, 13.8 · Milestone: M12 · Code: `backend/internal/alert`

## Ki kore

Kichu bhangle ba nojor dewar moto hole ekta webhook (`ALERT_WEBHOOK_URL`) e message jay. Deploy, server, backup er dhap [infra/README.md](../../infra/README.md) te.

## Kivabe kaj kore

1. `alert.New(url, APP_ENV, log)`; message JSON `{"text": "[production] ..."}`, 10 second timeout, redirect mana na. URL khali hole kichu jay na (log thake); local chhara env e `serve` shurute `WARN` dey.
2. `Send` job er handler e (fail hole job retry); `Go` request ar worker er jonno (alada goroutine, retry nai).
3. Ki ki jay:

| Kokhon | Text | Rasta |
|---|---|---|
| Job `failed_at` (shesh attempt ba sweep) | `job failed: <kind> (job, shop)` | `jobs.Worker.alert` → `Go` |
| OTP phone lock, staff login 10/50 bhul, MFA lock, credential bodol, notun owner, OTP cap er 80% | `security: <event> (shop) staff_id= ...` | `alert.security` job → `notify.SecurityAlertJob` → `Send` |
| Notun order | `new order <number>: Tk <total> <method> (shop)` | `alert.new_order` job → `Send` |
| Pack e batch nai | `batch short: fulfillment, variant, available (shop)` | pack handler → `Go` |
| API te 5 minute e 10 ta 5xx (ghontay ekbar) | `API 5xx: ...` | `httpx.Log` er observer → `Webhook.Watch5xx` |
| `batch_expiry` shop e batch ar stock na mile (protidin) | `inventory mil nai: <n> variant [id...] (shop)` | `inventory.reconcile` job → `Send` |
| Mashe ekbar | `backup: ei mash er restore test koro ...` | `backup.verify` job → `Send` |
| `shop-backup` fail | `[<hostname>] backup fail: journalctl -u shop-backup` | `infra/backup/backup.sh` er `finish` trap (`curl`; `backup.env` er `ALERT_WEBHOOK_URL`) |

Database ba puro server bondho hole ei rasta kaj kore na: bairer uptime monitor `/healthz` dekhe (13.8, user er setup).

## Code er map

Ei kram e poro:

| File → function | Ki kore |
|---|---|
| `backend/internal/alert/alert.go` → `New`, `Send`, `Go`, `Watch5xx`, `observe` | Webhook ar 5xx gona |
| `backend/internal/alert/alerttest/alerttest.go` → `New`, `Next`, `None` | Test er fake webhook |
| `backend/cmd/api/main.go` → `runServe`, `backend/cmd/api/router.go` → `newHandler` | Wiring |
| `backend/internal/auth/service.go` → `capAlert`, `backend/internal/auth/staff_admin.go` → `ownerAdded` | OTP cap ar notun owner er event |
| `infra/backup/backup.sh` → `finish` | Backup fail |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| JSON `{"text"}`, env prefix; URL khali hole chup; non-2xx error; error e URL na (13.8) | `Send` | `TestAlertWebhook` |
| `ALERT_WEBHOOK_URL` ichchha; dile https (http shudhu local loopback); config error e URL na (13.5) | `config.webhookURL` | `TestLoadAlertWebhook` |
| Failed job er alert; handler er error webhook e na (12.2) | `jobs.Worker.alert` | `TestJobFailedAlert` |
| Security event e phone (mask-o) ar ochena field na (12.2) | `SecurityAlertJob` | `TestSecurityAlertJob` |
| Order alert e phone, token na (8.17) | `order.JobHandlers` | `TestNewOrderAlertIntegration` |
| Batch short er alert (8.11) | `order` pack handler | `TestPackBatchShortIntegration` |
| 5 minute e 10 ta 5xx, ghontay ekbar (13.8) | `observe`, `newHandler` | `Test5xxAlert`, `Test5xxAlertRouter` |
| OTP cap er 80% e shop e dine ekbar (13.8, 16.1) | `auth.capAlert` | `TestSMSCapAlertIntegration` |
| Notun owner (create ba promote) e alert (16.1 v1.47) | `auth.ownerAdded` | `TestOwnerAddedAlertIntegration` |
| Backup er je kono fail e alert, exit 1 (13.7) | `backup.sh` | `TestBackupFailAlert` |

## Data

Notun table nai. `alert.security`, `alert.new_order` `jobs` row ([jobs.md](jobs.md)).

## Bhul hole ki hoy

- Webhook down: job er alert retry (1, 5, 15, 60 minute), shesh e `failed_at`; `Go` er alert (job failed, batch short, 5xx) shudhu `ERROR` log `alert pathano jay ni`.
- 5xx er gona memory te: restart e shunno. Website (Jaspr) er 5xx gona hoy na.
- Onek job ek shathe fail hole onek message (throttle nai).

## Bodlanor age mone rakho

- Alert er text bairer service e jay: phone, naam, thikana, token, handler er error dibe na (12.2).
- `alert.security` e notun field lagle `SecurityAlertJob` e hate jog koro; na hole webhook e jay na.
- Payment er alert (validation mismatch, purono `initiated`, IPN chhara paid ...) `payment.Service.alert` theke `Webhook.Go` diye ([payment.md](payment.md)).

## Proshno-uttor

- **Local e kivabe dekhbo?** `backend/.env` e `ALERT_WEBHOOK_URL=http://127.0.0.1:<port>/` dile oi port e POST ashe.
- **Slack/Discord?** Slack er incoming webhook `text` bojhe; Discord e URL er shesh e `/slack`.

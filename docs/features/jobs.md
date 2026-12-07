# Background job ar SMS

Design: 6.4, 8.2, 8.16, 8.17, 12.2, 13.4 · Milestone: M0, M4, M5, M6, M7a · Code: `backend/internal/jobs`, `backend/internal/notify`

## Ki kore

Request er baire je kaj (SMS, alert, auto-cancel, reconcile) `jobs` table e queue hoy; `shop-api serve` er bhetore ekta worker goroutine kaj nay ar chalay. Fail hole pore abar chesta, bar bar fail hole thame ar admin alert. Local e SMS pathano hoy na, log e lekha hoy.

## Kivabe kaj kore

1. Kaj jog: `jobs.Enqueue` (`*sql.DB` ba order er `*sql.Tx`). `DedupeKey` thakle ekoi key e duibar row hoy na. `RunAt` khali hole database er `now()` (app er ghori na).
2. `serve` (`cmd/api/main.go` → `runServe`): `jobs.NewWorker` e kind → handler (`sms.send` → `notify.SendSMSJob` (OTP er jonno `auth.SMSCode` shoho), `alert.security` → `notify.SecurityAlertJob`, `cart.cleanup` → `cart.CleanupJob`, `inventory.expire` → `inventory.ExpireJob`, `inventory.reconcile` → `inventory.ReconcileJob`; `alert.inventory` → `inventory.AlertJob`; `order.DeadlineAlertJobs`: `alert.delivery_deadline`, `alert.refund_due`, `alert.complaint_due`; `payment.Service.JobHandlers`: `payment.reconcile`, `order.auto_cancel_unpaid` ([payment](payment.md)); `order.JobHandlers`: `sms.order_placed`, `sms.cancelled`, `sms.total_changed`, `sms.shipped` ar `sms.delivered` ([fulfillment](fulfillment.md) pack, shipment ar deliver), `sms.paid` ar `sms.refund` ([payment](payment.md)), `alert.new_order`, `order.auto_cancel_unconfirmed`, [checkout](checkout.md)), `Worker.Run` goroutine e; shutdown e worker thame, cholche emon kaj er result lekha hoy, tarpor database close.
3. `Worker.Run`: protiti 2 second e `schedule` (recurring `jobs.sweep` 5 minute er slot `dedupe_key`, `jobs.cleanup`, `cart.cleanup`, `data.retention` ar `session.cleanup` UTC din er `dedupe_key`, `backup.verify` UTC mash er (1–28 tarikh e, karon done row 30 din e muche gele 31 tarikh e abar hoto); `Recurring` e onno package er scheduler, jemon `inventory.ScheduleExpire`: shop er timezone e 00:10, `dedupe_key` e shop ar shop er tarikh; `inventory.ScheduleAlert`: 08:00; `order.ScheduleDeadlineAlerts`; `payment.ScheduleReconcile`: 10 minute e ekta), tarpor `RunOnce`. 10 ta pele shathe shathe abar.
4. `RunOnce`: 6.4 er claim query (`FOR UPDATE SKIP LOCKED`, `attempts + 1`, `locked_at`). Protiti kaj er age lock notun kore (onno worker niye thakle bad), `call` (1 minute timeout; panic o error), tarpor `finish`.
5. `finish`: shofol hole `done_at` (`sms.send` hole payload `{}`, PII); fail hole `last_error`, `run_at = now + backoff` (1, 5, 15, 60 minute); `attempts = max_attempts` hole `failed_at` ar `alert`. `locked_at` claim er sathe na mille (5 minute por onno worker niyeche) kichu lekhe na.
6. `jobs.sweep`: shesh attempt e crash kora job (`attempts >= max_attempts`, lock 5 minute er purono) `failed_at` ar alert. `jobs.cleanup` (protidin): `done_at` 30 din ar `failed_at` 90 din er purono row muche (`dedupe_key` shoho). `cart.cleanup` (protidin): 30 din er purono guest cart muche ([cart](cart.md)). `inventory.expire` (protidin, `batch_expiry` on shop): expire batch ([inventory](inventory.md)). `data.retention` (protidin): `orders.ip` (`placed_at`), `sessions.ip` ar `audit_logs.ip` (`created_at`) 180 din por `NULL`; shudhu IP, shob shop ek shathe (platform job). `session.cleanup` (protidin): expire er 1 din por `sessions`, 2 din er purono `otp_codes` muche (platform job; 24 ghontar OTP limit ar diner SMS cap er row thake). `backup.verify` (mashe): restore test er reminder webhook e ([ops.md](ops.md)).
7. **Deadline alert** (8.15 item 5; `order/alerts.go`): shorto shudhu `order.Due` e (dashboard er count o eta diye): `delivery` (`confirmed` order, `delivered`/`returned`/`cancelled` na, `delivery_deadline < now + 24h`), `prepaid_late` (prothom `succeeded` payment 36 ghontar purono, cancelled na, kono fulfillment `open`/`packed`), `refund_due` (`pending` refund 48 ghontar purono), `complaint_due` (`resolved` na, `due_at < now + 12h`). `ScheduleDeadlineAlerts` protiti slot e due item protiti te ek job, `dedupe_key` `<kind>:<shop>:<id>:<shop er tarikh>`, tai dine ekbar; delivery ar prepaid ek job (`alert.delivery_deadline`), ek order e ekta. Handler `slog.Warn` ar webhook; text e shudhu shop id, record id, order number. `alert.inventory` (shop e dine ekta): [inventory](inventory.md).
8. `notify.NewSMS`: `APP_ENV=local` e log (`phone.Mask`, shesh 3 digit); onno env e `ErrNoProvider` (provider M12 er age, 16.1), tai production e kokhono log mode na. Staging e `notify.Allowlist`: shudhu `SMS_ALLOWLIST` er number e, baki skip (job done, mask kora log); khali list e kichu jay na. OTP er lekha `OTPText`: kram shop override[locale] → default[locale] → override[bn] → default[bn] (9.8), `{code}` chhara lekha bad; default bn/en Go te (`otpDefault`). Order SMS er lekha `OrderText` (`sms.order_placed`, `sms.order_confirm`, `sms.cancelled`; `{shop}`, `{number}`, `{link}`), ekoi kram; `{number}` ba (link thakle) `{link}` chhara override bad; default `orderDefault`. `sms.total_changed`, `sms.paid` ar `sms.refund` er lekha `AmountText` (`TotalText` o; `{shop}`, `{number}`, `{total}`; `{number}` ba `{total}` chhara override bad); `{total}` `taka`: bn `৳1,23,456.50`, en `Tk 1,23,456.50` (GSM-7 e ৳ nai), lakh-style comma, English digit, poisha 0 hole doshomik na (8.16 v1.42). `sms.shipped` er lekha `ShippedText` (`{shop}`, `{number}`, `{link}`, `{tracking}` = `" (code)"` ba khali); tracking shoho shima (`fitsSMS`: printable ASCII hole 160 GSM-7 unit, `[ ] \ ^ | ~ { }` 2 unit; na hole ba backtick thakle 134 UTF-16 unit) chhariye gele tracking chhara (11.7 item 5, 8.16 v1.60). `sms.delivered` er lekha `OrderText` (`{number}`, `{link}`); link `/order/<public_token>/review`; pathanor shomoy oi fulfillment `delivered` na thakle (returned) pathay na, job shesh (8.16 v1.65, v1.69).

## Code er map

Ei kram e poro:

| File → function | Ki kore |
|---|---|
| `backend/internal/jobs/jobs.go` → `Enqueue`, `NewWorker`, `Run`, `RunOnce`, `release`, `finish`, `sweep`, `cleanup`, `retention`, `sessionCleanup`, `backupVerify`, `backoff` | Queue ar worker |
| `backend/internal/notify/notify.go` → `NewSMS`, `SendSMSJob`, `OTP`, `OTPSource`, `OTPText`, `otpDefault`, `OrderText`, `TotalText`, `AmountText`, `ShippedText`, `fitsSMS`, `taka`, `orderDefault`, `smsRequired`, `SMSDefaults`, `CheckSMS`, `SecurityAlertJob` | SMS sender, `sms.send` handler (OTP payload shoho), `alert.security` |
| `backend/internal/notify/allowlist.go` → `Allowlist` | Staging er SMS shima |
| `backend/cmd/api/main.go` → `runServe` | Worker chalu (handler register) ar shutdown |
| `backend/internal/order/jobs.go` → `JobHandlers` | Order er job ([checkout](checkout.md)) |
| `backend/internal/inventory/jobs.go` → `ScheduleExpire`, `ExpireJob`, `ReconcileJob`, `ScheduleAlert`, `AlertJob` | `inventory.expire`, `inventory.reconcile`, `alert.inventory` ([inventory](inventory.md)) |
| `backend/internal/order/alerts.go` → `Due`, `ScheduleDeadlineAlerts`, `DeadlineAlertJobs` | Deadline alert er shorto, scheduler, handler |
| `backend/internal/dbtest/dbtest.go` → `New` | Test er database |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| Backoff 1, 5, 15, 60 minute (8.17) | `backoff` | `TestBackoff` |
| Ek kaj ek worker, fail e retry, `max_attempts` e `failed_at` ar alert (6.4) | `RunOnce`, `finish` | `TestWorkerIntegration` |
| Lock 5 minute er por onno worker nile purono worker er result bad (8.17) | `finish` | `TestWorkerIntegration` |
| Batch e chalanor age lock notun; churi hole job bad (SMS duibar na); handler 1 minute er shima | `RunOnce` | `TestBatchStolenLockIntegration` |
| `dedupe_key` e duibar na; panic = fail (8.17) | `Enqueue`, `call` | `TestWorkerIntegration` |
| Crash kora shesh attempt sweep e failed (6.4) | `sweep` | `TestWorkerIntegration` |
| Duita worker ek shathe: protiti job ekbar; 5 minute er purono lock abar neya jay (6.4) | `RunOnce` | `TestConcurrentClaimIntegration` |
| Shutdown ba DB error e batch er baki job chere dey, attempt ferot (8.17) | `RunOnce`, `release` | `TestShutdownReleasesIntegration` |
| `jobs.sweep` protiti 5 minute e ekbar (8.17) | `schedule` | `TestScheduleSweep` |
| `jobs.cleanup` dine ekbar; done 30 din, failed 90 din er purono row muche, `dedupe_key` abar khali (8.17 v1.19) | `schedule`, `cleanup` | `TestJobsCleanupIntegration` |
| `data.retention` dine ekbar; 180 din er purono IP muche, baki column thake, `shop_app` role e, abar chalale kichu na (8.17, 11.10 item 10) | `schedule`, `retention` | `TestRetentionIntegration` |
| Deadline alert: 24h, 36h, 48h, 12h er shima; item onujayi shop er dine ekbar; shop alada; text e PII na (8.15 item 5, 8.17) | `Due`, `ScheduleDeadlineAlerts`, `DeadlineAlertJobs` | `TestDeadlineAlertIntegration` |
| `alert.inventory` shop er timezone e 08:00 dine ekbar, shudhu shonkhya (8.17) | `inventory.ScheduleAlert`, `inventory.AlertJob` | `TestInventoryAlertIntegration` |
| `cart.cleanup` dine ekbar (UTC din er `dedupe_key`); handler `cart` package e (8.17 v1.28) | `schedule`, `cart.CleanupJob` | `TestJobsCleanupIntegration`, `TestCartCleanupIntegration` |
| `inventory.expire` shop er timezone e 00:10 dine ekbar, shudhu `batch_expiry` on shop (`Recurring`); idempotent, self-heal (8.17, 11.7 item 3) | `schedule`, `inventory.ScheduleExpire`, `inventory.ExpireJob` | `TestExpireBatchesIntegration` |
| `sms.otp` bn ≤ 70 unit (UCS-2), en ≤ 160 (GSM-7), `{code}`, override ar locale er kram (8.16, 9.8) | `OTPText` | `TestOTPTemplateLength` |
| Order SMS bn ≤ 134 unit (2 part), en ≤ 160; `{number}`/`{link}` chhara override bad (8.16, 8.19 item 7) | `OrderText` | `TestOrderSMSTemplateLength` |
| Order job: SMS retry e ekoi link, auto-cancel idempotent ([checkout](checkout.md); 8.17) | `order.JobHandlers` | `TestOrderPlacedSMSIntegration`, `TestAutoCancelUnconfirmedIntegration` |
| `sms.paid` shudhu shadharon paid path e (`late_payment`, `duplicate` e na), poriman oi payment er; bn ≤ 134, en ≤ 160 (8.16 v1.66) | `order.PaymentReceived`, `order.JobHandlers`, `AmountText` | `TestIPNPaidIntegration`, `TestIPNLatePaymentIntegration`, `TestPaidSMSLength` |
| `sms.delivered` deliver er tx e, fulfillment e ekbar; review link, locale, override; ar delivered na hole skip (8.16 v1.65) | `transitionFulfillment`, `order.JobHandlers` | `TestDeliveredSMSIntegration`, `TestOrderSMSTemplateLength` |
| SMS shudhu local e log, production e log mode na (8.2 step 4); log e phone mask (12.2) | `NewSMS` | `TestNewSMS` |
| `sms.total_changed` bn ≤ 134 unit, en ≤ 160 GSM-7, `{total}` format, override er kram (8.16 v1.42) | `TotalText`, `taka` | `TestTotalChangedSMSLength` |
| `sms.shipped` bn ≤ 134 unit, en ≤ 160 GSM-7, tracking `" (code)"`, lomba tracking hole bad, `{number}`/`{link}` chhara override bad (8.16, 11.7 item 5) | `ShippedText` | `TestShippedSMSLength` |
| Admin override er editable key, placeholder ar unit shima; GSM-7 e extension character 2 unit, backtick UCS-2 (8.16 v1.54, v1.60, [store-settings](store-settings.md)) | `SMSDefaults`, `CheckSMS`, `fitsSMS` | `TestCheckSMS`, `TestShippedSMSLength` |
| `session.cleanup` dine ekbar: expire er 1 din por session, 2 din er purono OTP; notun gulo thake (8.17) | `sessionCleanup` | `TestSessionCleanupIntegration` |
| `backup.verify` mashe ekbar (1–28), webhook; pathate na parle retry (8.17, 13.7) | `schedule`, `backupVerify` | `TestBackupVerifyIntegration` |
| Staging e shudhu `SMS_ALLOWLIST` er number e SMS, baki skip + mask kora log (13.1, 13.5) | `Allowlist` | `TestSMSAllowlist` |
| `sms.send` payload e phone ar text lage; OTP payload (`{otp_id, nonce, ct}`) e `OTPSource` theke phone ar code (8.2 step 4) | `SendSMSJob` | `TestSendSMSJob` |
| OTP `sms.send`: `max_attempts` 2 (1 minute por ekbar), done hole payload `{}` (8.17 v1.19) | `auth.sendOTP`, `finish` | `TestOTPJobPayload` |

## Data

`jobs` (`001_init.sql`, 6.3): `kind`, `payload`, `dedupe_key`, `run_at`, `attempts`, `max_attempts`, `locked_at`, `done_at`, `failed_at`, `last_error`. Index `jobs_due_idx`.

## Bhul hole ki hoy

- Ochena `kind`: error, retry, shesh e `failed_at` ar alert.
- Database e jete na parle: `job worker` error log, 2 second por abar.
- Local chhara env e `sms.send`: `ErrNoProvider` (retry, shesh e failed ar alert); provider M12 er age (16.1).
- Failed job: `level=ERROR` log `admin alert: job failed` ar webhook ([ops.md](ops.md); handler er error shudhu log e).

## Bodlanor age mone rakho

- Handler idempotent rakho: lock 5 minute er beshi hole ekoi kaj abar chole.
- Handler e HTTP call thakle ctx mano; shutdown e ctx bondho hoy.
- Notun recurring job: `schedule` e slot er `dedupe_key` (din ba ghonta, shop shoho). `dedupe_key` puro table e UNIQUE, tai shop er job er key e shop_id rakho, na hole ek shop er job onno shop er ta atkay.
- `last_error` ar alert log e handler er error puro jay: provider er error e body, URL, phone ba OTP rakhbe na, shudhu status ar provider er code (12.2).
- OTP er `sms.send` `max_attempts` 2: `backoff(1)` = 1 minute, tai alada retry niyom nai; backoff bodlale OTP o bodlay.
- `otpDefault` bodlale `TestOTPTemplateLength` (bn 70 unit) dekho: juktakkhor ar kar-fola alada unit (8.16). Shop er override er length save er shomoy `CheckSMS` e (admin translation API).
- `jobs.cleanup` er por purono `dedupe_key` abar khali; recurring key e tarikh thake bole purono slot abar ashe na.
- `alert.security` (`level=WARN` log `security alert`) ar `alert.new_order` (`level=INFO` log `new order`) webhook eo jay; webhook fail e job retry ([ops.md](ops.md)).
- `alert.security` er payload event onujayi: login ar OTP lock e `event` shoho `dedupe_key` (din e ekbar); credential bodole ([credentials.md](credentials.md)) shudhu `{provider, staff_id}`, `dedupe_key` nai (11.8 item 9, v1.59); OTP cap er 80% (`sms_cap_80`, dine ekta) ar notun owner (`owner_added`) ([auth.md](auth.md)).
- `orderDefault` bodlale `TestOrderSMSTemplateLength` (bn 134 unit, lomba shop/domain diye) dekho.

## Proshno-uttor

- **Integration test kivabe chalabo?** `make db-up`, tarpor `cd backend && TEST_DATABASE_URL=postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable go test ./internal/jobs/`.
- **Shop er `sms.otp` override e `{code}` na thakle?** Override bad, default lekha (`OTPText`); na hole SMS e code-i jay na.
- **Customer er account na thakle OTP SMS kon bhashay?** Bangla (`users` e row nai; prothom login e notun user er locale `Accept-Language` theke, [auth](auth.md)).

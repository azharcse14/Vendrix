# Payment: SSLCommerz, refund, COD settlement

Design: 7.7, 8.8, 8.9, 11.10, 12.2, 13.5 · Milestone: M10, M11 · Code: `backend/internal/payment`

## Ki kore

Shop `payment_methods` e `sslcommerz` chalu korle (credential row lagbe) customer online order dite pare: checkout `payment_url` dey, fail hole ba tab bondho hole `POST /api/orders/{token}/pay` e abar cheshta (M10 step 2). Taka asha dhora `Service.Validate` e (step 3), IPN ar return route diye (step 4); IPN na ashle `payment.reconcile` job dhore, 30 minute e unpaid order auto-cancel (step 5). Website: checkout theke gateway te redirect, order/done page e obostha ar pay button (step 7, [website-pages.md](website-pages.md) item 11–12, [website.md](website.md) BFF ar CSP). Refund er record ar gateway settlement admin API te (step 6). Website er pay button M10 step 7, admin screen step 8.

## Kivabe kaj kore

Shuru (8.9; checkout step 19 `Service.Checkout`, ar `POST /api/orders/{token}/pay`):

1. `/pay`: public + optional login; shop er `public_token` → order id (na pele `404`), tarpor token prti 10 minute e 5 (`429` + `Retry-After`).
2. `Service.Start` er tx: `order.LockPayable` (order row `FOR UPDATE`; `sslcommerz`, `pending`, `payment_status` `pending`/`unpaid`, method chalu; na hole `409 invalid_transition`), ager `initiated` payment `cancelled` (`reconcile_after` thake), notun row (`tran_id` random, `amount` = `order.total`, `reconcile_after` 15 minute por). Commit.
3. Tx er baire `LoadCredential` ar `Client.Session`. `cus_email`: customer → `branding.email` → `noreply@<primary domain>`; `product_name` = active item er naam (order er locale) jora.
4. Fail (credential ba gateway): log, `payment_url: null`, row `initiated` thake. `/pay` er uttor `200 {payment_url}`, `no-store`.

Validation (`Service.Validate(tranID, status, valID)`; IPN, success return ar reconcile er ekoi function, 8.9 step 1–7):

1. `tran_id` → payment row; shop sekhan theke. Na pele `order.ErrNotFound`.
2. Form er `status` `VALID`/`VALIDATED` na ba `val_id` khali: gateway call na, kichu bodlay na. Payment already `succeeded`: kichu na. Local `cancelled`/`failed` holeo cholbe.
3. Credential + `Client.Validate`, kono tx ba lock chhara. Fail: error (IPN `500`), row jemon chhilo.
4. Gateway `VALID` na, ba uttor er `tran_id` alada (alert): row bodlay na (`reconcile_after` o).
5. Ek tx: order row → payment row `FOR UPDATE`, `succeeded` hole kichu na. Amount, `currency_amount` (poisha) ba currency na mille payment `failed`, `reconcile_after` NULL, `raw`, alert. Mille `succeeded` (`val_id`, `bank_tran_id`, `risk_level`, `store_amount`, `raw`), tarpor `order.PaymentReceived`:
   - order age-i `paid`/`partially_refunded`/`refunded`: `duplicate` refund (ei payment, puro amount).
   - na hole `payment_status = 'paid'`; order `cancelled` hole `late_payment` refund.
   - na hole `sms.paid`; `risk_level = 1` hole `pending`-i (staff confirm kore), na hole `TransitionOrder(pending → confirmed, system)`.
6. Alert (`Service.alert`, commit er por): `slog` `payment alert: …` ar `ALERT_WEBHOOK_URL` ([ops.md](ops.md)): amount mismatch, `tran_id` mismatch, `risk review`, `late_payment`, `duplicate`; reconcile er `IPN chhara reconcile e paid` ar `30 minute er purono initiated`. Webhook e ek payment er ek alert process e ekbar; text e shudhu shop, order, payment id.

Return `true` shudhu jei call row `succeeded` korlo.

IPN ar return (7.7; shop middleware chhara, client IP te mile minute e 120):

1. Form (`MaxBytesReader` 64 KB; boro ba bhanga hole `400`). `tran_id` > 64, NUL ba bhanga UTF-8 = khali (`404`); `val_id` > 128 hole o khali.
2. `POST /api/payments/sslcommerz/ipn`: `Validate`; `200`, ochena `tran_id` `404`, onno error `500` (SSLCommerz abar pathay).
3. `GET`/`POST .../return/{result}`: `success` e `Validate` (fail holeo log kore cholte thake), `fail`/`cancel` e DB bodlay na; `303 https://<primary domain>[/en]/order/{public_token}/done?payment=<result>`, `no-store`. Ochena `tran_id` ba result `404`.
4. `POST .../return/{result}` customer er browser theke SSLCommerz er page diye ashe, tai CrossOriginProtection bypass (4.2); IPN e bypass nai (server call, `Origin` thake na).

Job (`jobs.go`; `cmd/api/main.go` register kore):

1. `payment.reconcile` (10 minute e ekta, platform job): `reconcile_after <= now()` er payment (local `cancelled` o), purono age max 20; run er 40 second par hole notun ta na.
2. Protitir `check`: Transaction Query, `VALID`/`VALIDATED` attempt er `val_id` diye `Validate`.
3. `reschedule`: row toiri howar 15 minute, 1, 6, 24 ghonta er porer dhap, tarpor `NULL`; call fail (gateway, credential, Validation) hole 1 ghonta por. `succeeded` ba mismatch (`NULL`) row chhoy na.
4. `order.auto_cancel_unpaid` (checkout er 30 minute por): order `pending`, online, unpaid na hole kichu na (risk hold paid, tai chhoy na). `succeeded` na shob payment ekbar `check` (call mile 45 second). Call fail e error (retry, 6 attempt); order 2 ghontar purono hole fail holeo cancel.
5. Cancel `order.CancelUnpaid`: lock er por abar unpaid dekhe `TransitionOrder(cancelled, system)`: fulfillment, stock, coupon ferot, `sms.cancelled`.

Refund ar settlement (`admin.go`; shudhu owner/admin, `no-store`, shop session theke; niyom 7.7 v1.66, 8.8 v1.66):

1. `POST /api/admin/orders/{id}/refunds {amount, method, reason, fulfillment_id?, payment_id?}` → `201` row (`pending`). `order.CreateRefund` order row lock kore: online e `method` payment er, COD e `cash`/`bank_transfer`/`bkash`/`nagad`; shima `refundLeft` (duplicate chhara succeeded payment + delivered `cod_amount` − `failed` chhara refund); `payment_id` duplicate payment hole `kind = 'duplicate'`, shima oi payment er `amount`. Duibar submit e duita row hote pare (idempotency key nai), kintu mot kokhono shimar beshi na.
2. `PATCH /api/admin/refunds/{id} {status: done|failed, provider_ref?}` → `200` row. `order.FinishRefund`: order → refund row lock, `pending` theke ekbar (`409`), `done` e `cash` chhara `provider_ref`; `done` e `payment_status` (`paid`/`partially_refunded`/`refunded`; `duplicate` gona hoy na) ar `sms.refund`.
3. `GET /api/admin/refunds?status=&page=`: `pending` age (purono theke), tarpor baki (notun age).
4. `GET /api/admin/payments?unsettled=true&page=`: shudhu `succeeded`. `PATCH /api/admin/payments/{id}/settlement {settled_at, settlement_ref}` → `204`; `settled_at` shop er ajker por na; abar dile bodlay (audit e ager man).
5. `GET /api/admin/orders/{id}` (`order.moneyDetail`): shop staff `payment_risk`, `shipments`; owner/admin `payments`, `refunds`; vendor role kichu na.
6. Audit: `refund.create`, `refund.update`, `payment.settlement` (karon ba phone na).

COD settlement (`cod.go`; shudhu owner/admin; 11.10 item 1): courier ba rider er jama dewa taka shipment dhore mela.

1. `GET /api/admin/cod-settlements/unsettled?carrier=&page=`: kono settlement e na thaka `delivered` (`cod_amount > 0`) ar `returned` parcel.
2. `POST /api/admin/cod-settlements {carrier, reference?, received_at, note?, amount, fee, items: [{shipment_id, collected, fee}]}` → `201`. Server mele: `fee` = item fee er jog, `amount` = `collected` er jog − `fee`, `amount ≥ 0`; item 1–200, ek shipment ekbar. Ek tx: shipment row `FOR UPDATE` (`id` kram), tarpor age settled kina; status mile na ba settled `409 invalid_transition` + `details {shipment_id}`, onno carrier `400 fields.items`, onno shop `404`. `returned` e `collected` 0; `delivered` e `cod_amount` er beshi na, kom hole `note`.
3. `GET /api/admin/cod-settlements?carrier=&page=` (notun age), `GET .../{id}` (`note`, `items`). `short` = `delivered` e `cod_amount − collected`.
4. `PATCH .../{id}`: header ar item er taka puro notun kore; shipment gulo ager-i (`400 fields.items`), carrier bodol, delete nai. Audit `cod_settlement.create`, `cod_settlement.update` (before/after taka; `reference`, `note` na). `orders.payment_status` bodlay na.

Gateway client:

1. `LoadCredential`: `shop.Credential` (`sslcommerz` row decrypt) → `shop.ParseSSLCommerz`; `APP_ENV=production` e `sandbox: true` hole error.
2. `sandbox` onujayi host: `sandbox.sslcommerz.com` ba `securepay.sslcommerz.com`.
3. `Client.Session`: `POST /gwprocess/v4/api.php` (form) → `status` `SUCCESS` ar `GatewayPageURL` `https` + duita host er ekta hole URL, na hole error.
4. `Client.Validate`: `GET /validator/api/validationserverAPI.php?val_id=...` → `Transaction`. `INVALID_TRANSACTION` ityadi error na, `Status` e.
5. `Client.Query`: `GET /validator/api/merchantTransIDvalidationAPI.php?tran_id=...` → `element` er `[]Transaction` (faka hote pare).

Error mane "uttor pawa jayni" (timeout 10 second, `200` chhara status, redirect, JSON na, `APIConnect` `DONE` na): tokhon payment `failed` kora jabe na.

## Code er map

Ei kram e poro:

| File → function | Ki kore |
|---|---|
| `backend/internal/payment/handler.go` → `Handlers`, `NewHandlers`, `Routes`, `Pay` | `/pay` route ar limit |
| `handler.go` → `IPN`, `Return`, `gatewayForm`; `store.go` → `donePage` | Gateway er ferot ar redirect |
| `backend/cmd/api/router.go` → `newHandler` | Return er CrossOriginProtection bypass |
| `backend/internal/payment/jobs.go` → `ScheduleReconcile`, `JobHandlers`, `reconcile`, `check`, `autoCancel`; `store.go` → `duePayments`, `reschedule`, `unpaidPayments` | Reconcile ar auto-cancel |
| `backend/internal/order/payable.go` → `CancelUnpaid` | Unpaid order cancel |
| `backend/internal/payment/service.go` → `alert` | Payment alert (13.8) |
| `backend/internal/payment/service.go` → `Service`, `Start`, `Checkout` | Payment shuru |
| `backend/internal/payment/service.go` → `Validate`, `valid` | Validation step 1–7 |
| `backend/internal/payment/store.go` → `orderByToken`, `newPayment`, `sessionData`, `paymentByTran`, `lockPayment`, `failPayment`, `succeedPayment` | Query |
| `backend/internal/order/payable.go` → `canPay`, `LockPayable` | Payable kina (view er `can_pay` o) |
| `backend/internal/order/payable.go` → `PaymentReceived`, `PaymentOutcome` | Taka ashle order: paid, confirm, late/duplicate refund, `sms.paid` |
| `backend/internal/payment/admin.go` → `AdminRoutes`, `createRefund`, `finishRefund`, `refunds`, `payments`, `settle`, `pastDate`, `logAudit`, `adminError` | Admin er refund ar settlement route |
| `backend/internal/payment/cod.go` → `createSettlement`, `updateSettlement`, `codBody.check`, `lockShipments`, `checkTaka`, `settlementRows`, `unsettledRows`, `codList`; `order/money.go` → `ValidCarrier`, `JSONRows` | COD settlement |
| `backend/internal/order/money.go` → `CreateRefund`, `FinishRefund`, `refundLeft`, `addRefund`, `RefundRows`, `PaymentRows`, `moneyDetail` | Refund er shima, `payment_status`, list, order detail |
| `backend/internal/payment/gateway.go` → `LoadCredential` | Shop er credential, production e sandbox na |
| `gateway.go` → `Client`, `NewClient`, `Session`, `Validate`, `Query`, `call` | Gateway call |
| `gateway.go` → `Transaction`, `Amount`, `ParseAmount`, `MinAmount`, `MaxAmount` | Uttor er whitelist field, taka ↔ poisha |
| `backend/internal/shop/credentials.go` → `SSLCommerz`, `ParseSSLCommerz`, `checkSecret` | Secret er akar ([credentials.md](credentials.md)) |
| `backend/internal/payment/fake_test.go` → `fakeClient` | Test er fake gateway (`RoundTripper`) |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| Online order `pending`, payment row ar tx er baire Session; auto-cancel job (30 minute, 6 attempt); `cus_email` er kram; gateway fail ba replay e `payment_url: null`; shimar baire quote/order `400` (8.6 step 18–19, 8.9) | `Start`, `PlaceOrder`, `Guard.amountOK` | `TestCheckoutOnlineIntegration` |
| `/pay`: ager `initiated` → `cancelled`; shorto na mille `409`, onno shop `404`; token prti 5/10 minute; ekshathe cheshtay ekta-i `initiated` (7.5, 7.8, 8.9) | `Pay`, `Start`, `LockPayable` | `TestPayRetryIntegration`, `TestSessionRouteKind` |
| `sslcommerz` publish/rollback e credential row lagbe (8.9, 9.2) | `shop.goLive`, `hasCredential` | `TestSettingsOnlinePaymentIntegration` |
| Poisha ↔ `"204.00"`, float chhara; poisha er niche ba onno akar reject (8.9, Rule 2) | `Amount`, `ParseAmount` | `TestAmount` |
| Session er mandatory field, return/IPN URL `API_PUBLIC_URL` e, `product_name` 255, sandbox/live host (8.9) | `Session` | `TestSessionFields` |
| Gateway page shudhu `https` + exact host (8.9, 12.2) | `Session`, `gatewayHosts` | `TestSessionFields`, `TestGatewayErrors` |
| Validation/Query er GET param; `raw` er whitelist field, card/phone/email na (8.9 step 3, 5) | `Validate`, `Query`, `Transaction` | `TestValidateAndQuery` |
| Timeout 10s, 5xx, redirect, `APIConnect` fail error; `store_passwd` kono error e na (8.9, 12.2) | `call`, `NewClient` | `TestGatewayErrors` |
| Credential: set na thakle `ErrNoCredential`; production e sandbox na (8.9) | `LoadCredential` | `TestCredentialIntegration` |
| Paid: row er field, `raw` whitelist, order `paid` + `confirmed` (system), `sms.paid`; gateway call e lock nai (8.9 step 3, 5) | `Validate`, `PaymentReceived` | `TestIPNPaidIntegration` |
| `VALID` na, onno `tran_id`, form `FAILED` → row bodlay na; ochena `tran_id` `ErrNotFound` (8.9 step 1, 4; 14.2 test 6a) | `Validate` | `TestIPNInvalidIntegration` |
| Amount/currency mismatch → `failed`, `reconcile_after` NULL; `failed` er por asol `VALID` chole (14.2 test 6b) | `Validate`, `failPayment` | `TestIPNAmountMismatchIntegration` |
| Duibar ba ekshathe → ekbar; `succeeded` kokhono `failed` na (14.2 test 6c) | `lockPayment` | `TestIPNTwiceIntegration` |
| Timeout, 5xx, credential fail → error, row jemon chhilo (14.2 test 6d) | `Validate` | `TestIPNValidationTimeoutIntegration` |
| Cancel er por taka → `late_payment` refund, `sms.paid` na (14.2 test 6e) | `PaymentReceived` | `TestIPNLatePaymentIntegration` |
| Ditiyo success → `duplicate` refund; porer cancel er refund asol payment e (14.2 test 6f; 8.8 v1.66) | `PaymentReceived`, `insertRefund` | `TestIPNDuplicateIntegration` |
| `risk_level` 1 → confirm na; `partially_refunded` o paid (8.9 step 5, 8.8 v1.66) | `PaymentReceived`, `isPaid` | `TestIPNRiskIntegration` |
| IPN `200`/`404`/`500`; boro body `400`, NUL/lomba `tran_id` `404`; minute e 120 (IPN + return); uttor ba log e secret na (7.8, 8.9) | `IPN`, `gatewayForm` | `TestIPNRouteIntegration` |
| Fake return (bhul ba onno payment er `val_id`), failed IPN, `fail`/`cancel` → payment bodlay na (14.2 test 6i) | `Return`, `Validate` | `TestFakeReturnIntegration` |
| Return `303` done page (`/en`), gateway fail eo; ochena `tran_id`/result `404` (8.9) | `Return`, `donePage` | `TestReturnRedirectIntegration` |
| Shudhu return POST cross-site e chole, IPN browser theke `403` (4.2) | `newHandler` | `TestCrossOrigin` |
| IPN na ashle reconcile paid kore, alert; shomoy na hole call na (14.2 test 6g) | `reconcile`, `check` | `TestReconcilePaysIntegration` |
| Purono tab (local `cancelled`) o reconcile (14.2 test 6h) | `duePayments` | `TestReconcileOldTabIntegration` |
| Dhap 15m/1h/6h/24h → `NULL`, call fail e 1h, mismatch `NULL`; purono `initiated` alert ekbar; ek run e 20; job 10 minute e ekta (8.9, 13.8) | `reschedule`, `ScheduleReconcile`, `alert` | `TestReconcileScheduleIntegration` |
| Auto-cancel: age reconcile, stock/coupon ferot; paid, risk hold, COD te na; lock er por abar; fail e retry, 2 ghontay cancel (8.9, 14.2 test 26) | `autoCancel`, `CancelUnpaid` | `TestAutoCancelUnpaidIntegration` |
| IPN × `/pay` × auto-cancel ekshathe deadlock na (14.2 test 30) | `lockPayment`, `LockPayable`, `CancelUnpaid` | `TestPaymentPayIPNRaceIntegration` |
| Refund: shima, method, `pending` theke ekbar (parallel o), `provider_ref`, `payment_status`, duplicate, `sms.refund`, audit, role, shop, order detail (7.7, 8.8 v1.66) | `CreateRefund`, `FinishRefund`, `moneyDetail` | `TestRefundRecordIntegration`, `TestRefundSMSLength`, `TestAdminRouteRoles`, `TestAdminWriteAuditIntegration` |
| Settlement: shudhu `succeeded`, tarikh bhobishyote na, ager man audit e (7.7) | `settle` | `TestSettlementIntegration` |
| COD settlement: jog mile, duibar/parallel `409`, onno carrier/shop, returned e shudhu fee, kom hole note, edit e ekoi shipment, audit, role (11.10 item 1) | `createSettlement`, `updateSettlement` | `TestCODSettlementIntegration`, `TestAdminRouteRoles`, `TestAdminWriteAuditIntegration` |

## Data

`shop_credentials` (`sslcommerz`); `payments` (`tran_id`, `amount`, `status`, `reconcile_after`); `orders` (`status`, `payment_status`); `refunds`; `cod_settlements`, `cod_settlement_items` (`shipment_id UNIQUE`), `shipments` (pora ar lock); `jobs`. Notun migration nai.

## Bhul hole ki hoy

- Validation fail (gateway, credential, DB): error, kichu likha na; IPN `500` bole abar ashe, reconcile dhore.
- Reconcile e gateway fail: log `payment reconcile`, 1 ghonta por abar. Worker ek goroutine, tai run (max 1 minute) er shomoy onno job opekkha kore.
- Session fail: order thake, `payment_url: null`, log e `payment session` (secret chhara).
- Credential nai: `shop.ErrNoCredential`. Akar bhul ba production e sandbox: error, secret chhara.
- Gateway call fail: `sslcommerz session|validation|query: ...`; URL (tate `store_passwd`) error e thake na. Session er `failedreason` error e jay (200 okkhor, password `***`).

## Bodlanor age mone rakho

- **Jachai baki** (developer docs automated fetch e `403`; fake amader dhore newa shape): response er field naam (`status`, `failedreason`, `GatewayPageURL`, `APIConnect`, `element`), gateway page er host, 10.00–500000.00 shima, `cus_*` er dairgho, `emi_option`/`num_of_item` lage kina. Sandbox e (M10 step 10) na mille age fake ar test, tarpor code.
- `Transaction` e field jog korle seta `payments.raw` e jabe: PII dio na.
- Gateway call er shomoy DB transaction khola rakhbe na (8.9).
- Check er kram duplicate → late → paid (`PaymentReceived`); ulto korle refund hoya cancel order er ditiyo taka `late_payment` hoto.
- Lock er kram order → payment (8.8); `order` `payment` import kore na, tai `cmd/api` `Guard` e func ar shima dey.
- `Client.HTTP` er `Timeout` ar redirect bondho rakho.

## Proshno-uttor

- **Fake gateway alada server na keno?** `RoundTripper` e asol host o URL dekha jay, ar production code e base URL bodlanor kono rasta rakhte hoy na (secret onno host e jawar upay nai).

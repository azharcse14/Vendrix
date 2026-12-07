# Payment: SSLCommerz

Design: 8.9, 12.2, 13.5 · Milestone: M10 · Code: `backend/internal/payment`

## Ki kore

Shop `payment_methods` e `sslcommerz` chalu korle (credential row lagbe) customer online order dite pare: checkout `payment_url` dey, fail hole ba tab bondho hole `POST /api/orders/{token}/pay` e abar cheshta (M10 step 2). **Ekhono nai**: IPN/return route, validation (taka asha dhora), reconcile, auto-cancel er handler ar refund (step 3–6); totodin online order `pending` e thake, tai production e chalu kora jabe na.

## Kivabe kaj kore

Shuru (8.9; checkout step 19 `Service.Checkout`, ar `POST /api/orders/{token}/pay`):

1. `/pay`: public + optional login; shop er `public_token` → order id (na pele `404`), tarpor token prti 10 minute e 5 (`429` + `Retry-After`).
2. `Service.Start` er tx: `order.LockPayable` (order row `FOR UPDATE`; `sslcommerz`, `pending`, `payment_status` `pending`/`unpaid`, method chalu; na hole `409 invalid_transition`), ager `initiated` payment `cancelled` (`reconcile_after` thake), notun row (`tran_id` random, `amount` = `order.total`, `reconcile_after` 15 minute por). Commit.
3. Tx er baire `LoadCredential` ar `Client.Session`. `cus_email`: customer → `branding.email` → `noreply@<primary domain>`; `product_name` = active item er naam (order er locale) jora.
4. Fail (credential ba gateway): log, `payment_url: null`, row `initiated` thake. `/pay` er uttor `200 {payment_url}`, `no-store`.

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
| `backend/internal/payment/service.go` → `Service`, `Start`, `Checkout` | Payment shuru |
| `backend/internal/payment/store.go` → `orderByToken`, `newPayment`, `sessionData` | Query |
| `backend/internal/order/payable.go` → `canPay`, `LockPayable` | Payable kina (view er `can_pay` o) |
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

## Data

`shop_credentials` (`sslcommerz`); `payments` (`tran_id`, `amount`, `status`, `reconcile_after`); `orders` pore; `jobs`. `refunds` step 3 theke. Notun migration nai.

## Bhul hole ki hoy

- Session fail: order thake, `payment_url: null`, log e `payment session` (secret chhara).
- Credential nai: `shop.ErrNoCredential`. Akar bhul ba production e sandbox: error, secret chhara.
- Gateway call fail: `sslcommerz session|validation|query: ...`; URL (tate `store_passwd`) error e thake na. Session er `failedreason` error e jay (200 okkhor, password `***`).

## Bodlanor age mone rakho

- **Jachai baki** (developer docs automated fetch e `403`; fake amader dhore newa shape): response er field naam (`status`, `failedreason`, `GatewayPageURL`, `APIConnect`, `element`), gateway page er host, 10.00–500000.00 shima, `cus_*` er dairgho, `emi_option`/`num_of_item` lage kina. Sandbox e (M10 step 10) na mille age fake ar test, tarpor code.
- `Transaction` e field jog korle seta `payments.raw` e jabe: PII dio na.
- Gateway call er shomoy DB transaction khola rakhbe na (8.9).
- Lock er kram order → payment (8.8); `order` `payment` import kore na, tai `cmd/api` `Guard` e func ar shima dey.
- `Client.HTTP` er `Timeout` ar redirect bondho rakho.

## Proshno-uttor

- **Fake gateway alada server na keno?** `RoundTripper` e asol host o URL dekha jay, ar production code e base URL bodlanor kono rasta rakhte hoy na (secret onno host e jawar upay nai).

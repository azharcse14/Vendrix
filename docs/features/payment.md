# Payment: SSLCommerz

Design: 8.9, 12.2, 13.5 · Milestone: M10 · Code: `backend/internal/payment`

## Ki kore

Ekhon (M10 step 1) customer kichu dekhe na: shudhu SSLCommerz er server-to-server client, taka er string, ar shop er credential pora. Payment row, `/pay`, IPN/return route, reconcile, auto-cancel ar refund step 2–6 e; checkout e online payment ekhono bondho (`payment_methods` e shudhu `cod`).

## Kivabe kaj kore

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
| `backend/internal/payment/gateway.go` → `LoadCredential` | Shop er credential, production e sandbox na |
| `gateway.go` → `Client`, `NewClient`, `Session`, `Validate`, `Query`, `call` | Gateway call |
| `gateway.go` → `Transaction`, `Amount`, `ParseAmount`, `MinAmount`, `MaxAmount` | Uttor er whitelist field, taka ↔ poisha |
| `backend/internal/shop/credentials.go` → `SSLCommerz`, `ParseSSLCommerz`, `checkSecret` | Secret er akar ([credentials.md](credentials.md)) |
| `backend/internal/payment/fake_test.go` → `fakeClient` | Test er fake gateway (`RoundTripper`) |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| Poisha ↔ `"204.00"`, float chhara; poisha er niche ba onno akar reject (8.9, Rule 2) | `Amount`, `ParseAmount` | `TestAmount` |
| Session er mandatory field, return/IPN URL `API_PUBLIC_URL` e, `product_name` 255, sandbox/live host (8.9) | `Session` | `TestSessionFields` |
| Gateway page shudhu `https` + exact host (8.9, 12.2) | `Session`, `gatewayHosts` | `TestSessionFields`, `TestGatewayErrors` |
| Validation/Query er GET param; `raw` er whitelist field, card/phone/email na (8.9 step 3, 5) | `Validate`, `Query`, `Transaction` | `TestValidateAndQuery` |
| Timeout 10s, 5xx, redirect, `APIConnect` fail error; `store_passwd` kono error e na (8.9, 12.2) | `call`, `NewClient` | `TestGatewayErrors` |
| Credential: set na thakle `ErrNoCredential`; production e sandbox na (8.9) | `LoadCredential` | `TestCredentialIntegration` |

## Data

`shop_credentials` (`sslcommerz`). `payments`, `refunds` (`001`) step 2 theke; notun migration nai.

## Bhul hole ki hoy

- Credential nai: `shop.ErrNoCredential`. Akar bhul ba production e sandbox: error, secret chhara.
- Gateway call fail: `sslcommerz session|validation|query: ...`; URL (tate `store_passwd`) error e thake na. Session er `failedreason` error e jay (200 okkhor, password `***`).

## Bodlanor age mone rakho

- **Jachai baki** (developer docs automated fetch e `403`; fake amader dhore newa shape): response er field naam (`status`, `failedreason`, `GatewayPageURL`, `APIConnect`, `element`), gateway page er host, 10.00–500000.00 shima, `cus_*` er dairgho, `emi_option`/`num_of_item` lage kina. Sandbox e (M10 step 10) na mille age fake ar test, tarpor code.
- `Transaction` e field jog korle seta `payments.raw` e jabe: PII dio na.
- Gateway call er shomoy DB transaction khola rakhbe na (8.9).
- `Client.HTTP` er `Timeout` ar redirect bondho rakho.

## Proshno-uttor

- **Fake gateway alada server na keno?** `RoundTripper` e asol host o URL dekha jay, ar production code e base URL bodlanor kono rasta rakhte hoy na (secret onno host e jawar upay nai).

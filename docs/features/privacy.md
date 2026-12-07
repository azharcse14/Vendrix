# Privacy request

Design: 7.3, 7.7, 11.10 item 3–5 ar 13, 12.1, 12.2 · Milestone: M11 · Code: `backend/internal/privacy`

## Ki kore

Login kora customer tar data r export ba account delete chay; shop er owner/admin onumodon ba batil kore. Ekhon shudhu API; `/account/privacy` step 13 e, admin screen step 20 e. Delete er onumodon ekhono bondho (`409`).

## Kivabe kaj kore

1. `POST /api/me/privacy-requests {kind: export|delete}` → `request`: user row `FOR UPDATE` → oi kind er `pending` thakle seta (`200`), na hole notun (`201`). `phone` user row theke.
2. `GET /api/me/privacy-requests` → `{items: [{kind, status, created_at, done_at}]}`, nijer, notun age, max 20.
3. `GET /api/admin/privacy-requests?status=&page=`: `pending` age (purono age), tarpor shesh howa (notun age). Item `{id, user_id, phone, kind, status, created_at, done_at}`.
4. `PATCH /api/admin/privacy-requests/{id} {status: done|rejected, reason?}` → `decide`: user lock → request lock → shudhu `pending` theke → `done_at` → audit, ek tx e.

5. `GET /api/me/export` → `exportData`: `done` export request er 7 din er moddhe hole JSON file (`Content-Disposition: attachment; filename="my-data.json"`, `no-store`), na hole `404`. Kothao save na.

### Export file e ki thake

Taka poisha, shomoy UTC. `exported_at`, `profile`, `addresses`, `wishlist`, `cart`, `orders` (snapshot, `items`, `fulfillments`, `history`, `payments`, `refunds`, `ip`), `reviews`, `complaints`, `privacy_requests`. Order = nijer `user_id` er, ar oi phone er ekhono jora-na-hoya guest order; gift hisebe onno karo order (shudhu `recipient_phone` amar) na. Complaint = oi phone er. Thake na: cost price, commission, SKU, risk flag, staff note, history note, cancel er karon, refund er `reason`, gateway id/`raw`, audit, token/hash.

## Code er map

| File → function | Ki kore |
|---|---|
| `backend/internal/privacy/handler.go` → `Routes`, `mine`, `create`, `AdminRoutes`, `list`, `decide` | HTTP, validation |
| `service.go` → `request`, `decide` | Niyom, lock, audit |
| `export.go` → `exportData` | Export er ek SQL, allow-list |
| `store.go` → `lockUser`, `pending`, `insert`, `userRequests`, `adminRows`, `lockRequest`, `finish` | SQL |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| Shudhu login customer, nijer request (Rule 16, 7.3) | `Routes`, `owner` | `TestPrivacyRequestIntegration`, `TestSessionRouteKind` |
| Ek kind e ekta `pending`, parallel o (11.10 item 3) | `request`, `lockUser` | `TestPrivacyRequestIntegration` |
| `pending` theke ekbar `done`/`rejected`; duitatei `done_at`; `reason` 1–500 shudhu `rejected` e (7.7) | `decide` | `TestPrivacyRequestIntegration` |
| Audit `privacy.done`/`privacy.reject` `{kind}` (reject e `reason`), phone na (11.10 item 13) | `decide` | `TestPrivacyRequestIntegration` |
| Shudhu owner/admin; onno shop `404` (Rule 3) | `AdminRoutes`, protiti query `shop_id` | `TestAdminRouteRoles`, `TestAdminShopIsolationIntegration` |
| Export shudhu approve er 7 din, nijer data, allow-list field; onno customer/shop ar gopon column na (11.10 item 4, 12.2) | `exportData` | `TestPrivacyExportIntegration`, `TestSessionRouteKind` |

## Data

`privacy_requests` (`001`). Notun migration nai.

## Bhul hole ki hoy

- Bhul field `400 validation_failed` + `fields`; ochena field ba bhanga JSON `fields.body`.
- Export approve chhara ba 7 din par `404 not_found`.
- Shesh howa request abar `409 invalid_transition`; ochena ba onno shop er id `404`.

## Bodlanor age mone rakho

- Customer er data r notun table ba column hole `exportData` ar `TestPrivacyExportIntegration` er field list e jog korbe kina dekho.
- Lock er kram: user → request. Ulta korle duita admin er kaj e deadlock.
- Dashboard `privacy_pending` (11.10 item 8, step 17) = `status = 'pending'` er count.

## Proshno-uttor

Nai.

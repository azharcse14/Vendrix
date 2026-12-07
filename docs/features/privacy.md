# Privacy request

Design: 7.3, 7.7, 10.9, 10.16 item 3, 11.10 item 3–5 ar 13, 12.1, 12.2 · Milestone: M11 · Code: `backend/internal/privacy`

## Ki kore

Login kora customer tar data r export ba account delete chay; shop er owner/admin onumodon ba batil kore. Customer er page `/account/privacy` (website); admin screen step 20 e. Delete er onumodon mane anonymize; ferano jay na.

## Kivabe kaj kore

1. `POST /api/me/privacy-requests {kind: export|delete}` → `request`: user row `FOR UPDATE` → oi kind er `pending` thakle seta (`200`), na hole notun (`201`). `phone` user row theke.
2. `GET /api/me/privacy-requests` → `{items: [{kind, status, created_at, done_at}]}`, nijer, notun age, max 20.
3. `GET /api/admin/privacy-requests?status=&page=`: `pending` age (purono age), tarpor shesh howa (notun age). Item `{id, user_id, phone, kind, status, created_at, done_at}`.
4. `PATCH /api/admin/privacy-requests/{id} {status: done|rejected, reason?}` → `decide`: user lock → request lock → shudhu `pending` theke → `done_at` → audit, ek tx e. `kind = delete` ar `done` hole sathe `anonymize` (nicher).

5. `GET /api/me/export` → `exportData`: `done` export request er 7 din er moddhe hole JSON file (`Content-Disposition: attachment; filename="my-data.json"`, `no-store`), na hole `404`. Kothao save na.

### Website (`/account/privacy`, `/en` shoho)

`PrivacyPage`: login chhara `/login?next=`; SSR e `GET /api/me/privacy-requests` → download button (kono `done` export er `done_at` 7 din er moddhe), request er list (dhoron, tarikh, obostha), duita JS chhara form `POST /_/account/privacy-requests` (hidden `kind`). Delete er `required` confirm checkbox er `name` nai, tai Go te jay na. BFF `303` page e (bhul hole `?error=<code>`). Download `GET /_/account/export` (`/en` e `?lang=en`): Go er body, `Content-Type`, `Content-Disposition` hubohu; Go `404` hole JSON na dekhiye `303` page e `?error=not_found`, `401` hole `/login`. Delete `done` hole session revoke, tai porer request `/login`.

### Delete = anonymize

`anonymize` (admin er `done` er tx, user row `FOR UPDATE`):

1. Oi phone er guest order account e jora (`auth.LinkGuestOrders`).
2. Cancelled na emon order e `open`/`packed`/`shipped` fulfillment, ba `pending` refund thakle `409 invalid_transition` + `details {open_orders, pending_refunds}`; puro tx rollback (jora o).
3. Muche: `addresses`, `wishlists`, `carts` (item cascade), oi shop e oi phone er `otp_codes`. Session revoke. Review (nijer `user_id` ba nijer order er) `reviewer_name = 'Deleted user'`. Baki `pending` request `rejected`. `users`: `phone`, `name`, `email` `NULL`, `deleted_at`.
4. Thake: order er snapshot (naam, phone, thikana, taka), review er rating ar comment, complaint, privacy request er `phone`, `blocked_phones`, `coupon_redemptions`, audit, session row (IP 180 din e muche: `data.retention` job `orders.ip`, `sessions.ip`, `audit_logs.ip`, [jobs](jobs.md)).

Ekoi phone e porer OTP login notun account; purono order `user_id` boshano thake, tai notun account pay na.

### Export file e ki thake

Taka poisha, shomoy UTC. `exported_at`, `profile`, `addresses`, `wishlist`, `cart`, `orders` (snapshot, `items`, `fulfillments`, `history`, `payments`, `refunds`, `ip`), `reviews`, `complaints`, `privacy_requests`. Order = nijer `user_id` er, ar oi phone er ekhono jora-na-hoya guest order; gift hisebe onno karo order (shudhu `recipient_phone` amar) na. Complaint = oi phone er. Thake na: cost price, commission, SKU, risk flag, staff note, history note, cancel er karon, refund er `reason`, gateway id/`raw`, audit, token/hash.

## Code er map

| File → function | Ki kore |
|---|---|
| `backend/internal/privacy/handler.go` → `Routes`, `mine`, `create`, `AdminRoutes`, `list`, `decide` | HTTP, validation |
| `service.go` → `request`, `decide` | Niyom, lock, audit |
| `anonymize.go` → `anonymize`, `blockedError` | Delete = anonymize |
| `export.go` → `exportData` | Export er ek SQL, allow-list |
| `store.go` → `lockUser`, `pending`, `insert`, `userRequests`, `adminRows`, `lockRequest`, `finish` | SQL |
| `website/lib/pages/privacy.dart` → `PrivacyPage`; `website/lib/services/bff.dart` → `bffRoutes` | Customer er page, form ar download |
| `packages/shared` → `PrivacyRequest`, `AccountRepository.privacyRequests` | Model ar list |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| Shudhu login customer, nijer request (Rule 16, 7.3) | `Routes`, `owner` | `TestPrivacyRequestIntegration`, `TestSessionRouteKind` |
| Ek kind e ekta `pending`, parallel o (11.10 item 3) | `request`, `lockUser` | `TestPrivacyRequestIntegration` |
| `pending` theke ekbar `done`/`rejected`; duitatei `done_at`; `reason` 1–500 shudhu `rejected` e (7.7) | `decide` | `TestPrivacyRequestIntegration` |
| Audit `privacy.done`/`privacy.reject` `{kind}` (reject e `reason`), phone na (11.10 item 13) | `decide` | `TestPrivacyRequestIntegration` |
| Shudhu owner/admin; onno shop `404` (Rule 3) | `AdminRoutes`, protiti query `shop_id` | `TestAdminRouteRoles`, `TestAdminShopIsolationIntegration` |
| Export shudhu approve er 7 din, nijer data, allow-list field; onno customer/shop ar gopon column na (11.10 item 4, 12.2) | `exportData` | `TestPrivacyExportIntegration`, `TestSessionRouteKind` |
| Open order ba pending refund e delete `409`, kichu bodlay na (11.10 item 5) | `anonymize` | `TestPrivacyDeleteIntegration` |
| Anonymize: ki muche, ki thake; `shop_app` role e, `users_deleted_*` CHECK; onno customer ar shop bodlay na; ekoi phone e purono order na (11.10 item 5, 6, 8.2 step 5, 8.14 item 5) | `anonymize`, `decide` | `TestPrivacyDeleteIntegration` |

| Page: login chay; form e Go r jonno shudhu `kind`, delete e `required` checkbox; obostha; download link shudhu `done` export er 7 din; `noindex` (10.16 item 3) | `PrivacyPage` | `website/test/pages/privacy_test.dart` → `group('Privacy page (10.16 item 3)')` |
| BFF: form `303`; export er body ar `Content-Disposition` hubohu; link er bhul e page ba `/login` e `303` (10.9, 10.16 item 3) | `bff`, `bffRoutes` | `website/test/bff/bff_privacy_test.dart` → `group('BFF privacy (10.9, 10.16 item 3)')` |
| `/account/privacy`, `/_/account/export` `private, no-store` (10.3, 14.2 test 24) | `cacheControl` | `website/test/server/cache_control_test.dart` |

## Data

`privacy_requests` (`001`); delete e upore-r table gulo. Notun migration nai.

## Bhul hole ki hoy

- Bhul field `400 validation_failed` + `fields`; ochena field ba bhanga JSON `fields.body`.
- Export approve chhara ba 7 din par `404 not_found`.
- Shesh howa request abar `409 invalid_transition`; ochena ba onno shop er id `404`.

## Bodlanor age mone rakho

- Customer er data r notun table ba column hole `exportData` ar `TestPrivacyExportIntegration` er field list e jog korbe kina dekho.
- Customer er PII r notun table hole `anonymize` e jog (ar `state` helper in test). `FOR UPDATE` komio na: eta-i parallel login ar order er FK ke thamay.
- Lock er kram: user → request. Ulta korle duita admin er kaj e deadlock.
- Dashboard `privacy_pending` (11.10 item 8, step 17) = `status = 'pending'` er count.

## Proshno-uttor

Nai.

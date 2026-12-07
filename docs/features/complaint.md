# Complaint

Design: 7.2, 7.7, 7.8, 10.9, 10.16 item 5, 11.10 item 2 ar 13, 12.1, 12.2 · Milestone: M11 · Code: `backend/internal/complaint`, `website/lib/pages/complaint.dart`

## Ki kore

Je keu (login chhara) obhijog janay; shop er `due_at` 72 ghonta (DCOG 2021). Owner/admin list dekhe, status bodlay ar shomadhan lekhe. Customer er form website er `/complaint` (`/en` shoho); admin screen M11 step 20 e, ekhon shudhu API.

## Kivabe kaj kore

0. Website: `ComplaintPage` form (`required`, `maxlength` Go er shima; honeypot; Turnstile) → `@client ComplaintForm` JSON e BFF `POST /_/complaint` (thik 6 field) → Go. `201` e form lukiye `#complaint-done`; bhul e lekha form e thake, Turnstile reset. JS na cholle form er `303` `/complaint?sent=1` ba `?error=<code>`.
1. `POST /api/complaints {name, phone, message, order_number?, turnstile_token, website}`: `public` (`ShopFromHost`, 120/minute) → `IPLimit` (ghontay 5) → `create`. Format check, tarpor Turnstile, tarpor `insert`. Uttor `201 {received: true}`, `no-store`.
2. `order_number` (boro hater kore) + phone (`customer_phone` ba `recipient_phone`) mille `order_id` boshe, na mille `NULL`; uttor ekoi.
3. `GET /api/admin/complaints?status=&page=`: shesh na howa age (`due_at` kram), tarpor `resolved` (`resolved_at` notun age). Item `{id, order_id, order_number, name, phone, message, status, resolution, due_at, created_at, resolved_at}`.
4. `PATCH /api/admin/complaints/{id} {status, resolution?}` → `setStatus`: row `FOR UPDATE` → `canMove` → update → audit `complaint.update`, ek tx e. Uttor oi row.

## Code er map

| File → function | Ki kore |
|---|---|
| `backend/internal/complaint/handler.go` → `Routes`, `create`, `AdminRoutes`, `list`, `update` | HTTP, validation |
| `service.go` → `setStatus`, `canMove` | Status er niyom, audit |
| `store.go` → `insert`, `rows`, `lock`, `update` | SQL |
| `website/lib/pages/complaint.dart` → `ComplaintPage`; `lib/components/complaint_form.dart` → `ComplaintForm` | Form, JS er kaj |
| `website/lib/services/bff.dart` → `bffRoutes`; `security_headers.dart` → `securityHeaders` | `/_/complaint`, `/complaint` e Turnstile CSP |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| Naam 1–100, message 1–2000 rune, `order_number` max 20, phone 8.1, honeypot (7.2) | `create`, `text` | `TestComplaintIntegration` |
| Turnstile, hostname = shop domain (10.11) | `create` | `TestComplaintIntegration` |
| Client IP te ghontay 5, shop alada (7.8, 14.2 test 18) | `NewHandlers`, `IPLimit` | `TestComplaintIntegration` |
| Order na mille chupchap `NULL` (11.10 item 2) | `insert` | `TestComplaintIntegration` |
| Log ar audit e phone, message, resolution na (12.2) | `fail`, `setStatus` | `TestComplaintIntegration`, `TestComplaintAdminIntegration` |
| `open → in_progress → resolved`, `open → resolved`; reopen na; `resolution` shudhu ar obosshoi `resolved` e; `due_at` bodlay na (11.10 item 2) | `canMove`, `update` | `TestComplaintAdminIntegration` |
| Form e Go er shima, honeypot, Turnstile widget, ei kota field-i; JS chhara `?sent=1`/`?error=` (10.16 item 5) | `ComplaintPage` | `website/test/pages/support_test.dart` → `group('Complaint page (10.16 item 5)')` |
| BFF body hubohu, shop ar client IP, `Retry-After`, onno Origin `403`; CSP e Turnstile (10.9, 10.11 item 3) | `bffRoutes`, `securityHeaders` | `website/test/bff/bff_complaint_test.dart` → `group('BFF complaint (10.9, 10.16 item 5)')`, `website/test/server/security_headers_test.dart` → `group('Security header ar CSP (12.2, 10.10)')` |
| Shudhu owner/admin; onno shop `404` (Rule 3, 11.2) | `AdminRoutes`, protiti query `shop_id` | `TestAdminRouteRoles`, `TestComplaintAdminIntegration`, `TestAdminShopIsolationIntegration` |

## Data

`complaints` (`001`): `due_at` default `now() + 72h`, `status` CHECK, `complaints_status_idx`, `complaints_due_idx`. `vendor_id` MV porjonto `NULL`. Notun migration nai.

## Bhul hole ki hoy

- Bhul field `400 validation_failed` + `fields` (`invalid`, phone e `invalid_phone`); ochena field ba bhanga JSON `fields.body`.
- Turnstile fail `400 turnstile_failed`; Cloudflare na paile `500`, row hoy na.
- 6 tomo request `429 rate_limited` + `Retry-After`; bhul request o gone.
- Ulta ba ekoi status `409 invalid_transition`; ochena ba onno shop er id `404`.

## Bodlanor age mone rakho

- Form er seema ba field bodlale `ComplaintPage` ar `ComplaintForm` o (Go ochena field e `400`).
- `alert.complaint_due` ar dashboard `complaints_due` (11.10 item 8, step 15 ar 17): `status <> 'resolved' AND due_at < now() + 12h`, ek jaygay.
- Privacy export (step 11) oi phone er complaint pore; anonymize complaint muche na (11.10 item 5).

## Proshno-uttor

Nai.

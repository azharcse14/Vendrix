# Review

Design: 7.2, 7.5, 7.7, 7.8, 8.14, 11.9 · Milestone: M9 · Code: `backend/internal/review`

## Ki kore

Delivered product e customer order er token diye rating (1–5), naam ar comment dey; 30 din porjonto ekoi form e bodlay. Product er rating shathe shathe bodlay. Product er review list public (`GET /api/products/{slug}/reviews`); review page er data order er token diye (`GET /api/orders/{token}/reviews`), ar order view er `can_review`. Owner/admin review lukay ba abar dekhay (`/api/admin/reviews`); delete ba reply nai. Admin screen `/reviews` ([admin-app.md](admin-app.md)); website: `/order/{token}/review` er JS chhara form ([website-pages.md](website-pages.md) item 12), product page e prothom 20 review (item 4).

## Kivabe kaj kore

1. `Routes` (`handler.go`): `public` (shop, 120/minute) + ek IP te minute e 10. Session middleware nai, `Authorization` pora hoy na.
2. `save`: `DisallowUnknownFields`, `no-store`; bhul type (`rating: 4.5`) hole oi field er naam e `400`.
3. `Save` (`service.go`): field check (`clean`), tarpor ek tx: `lockOrder` (token + `shop_id`, `FOR SHARE`) → `lockReview` (`FOR UPDATE`).
4. Row thakle edit: 30 din dekhe, `update`, lukano na hole `addRating` e parthokko.
5. Row na thakle `orderProduct` (active item, delivered, item er `vendor_id`) → `insert` (`ON CONFLICT DO NOTHING`) → `addRating(+rating, +1)`. Parallel submit e je insert hare se abar `lockReview` kore edit hoy (`200`).
6. `list` → `List`: slug er product `GET /api/products/{slug}` er moto dekha gele (`visibleProduct`) lukano na emon review, notun age, paged (7.1).
7. `forOrder` → `ForToken` → `ForOrder` (`no-store`): delivered ba age review kora product ek-ekbar, naam order item er snapshot. `can_review`: review thakle 30 din er moddhe, na thakle true (delivered). Nijer lukano review o ferot ashe. `order.ViewByToken` eki `ForOrder` theke `can_review` banay.
8. `AdminRoutes` (`admin.go`, owner/admin): `adminList` → `adminRows` (`?hidden=0|1&rating=&page=&limit=`, paged, notun age, `no-store`).
9. `moderate` → `setHidden`, ek tx: `lockByID` (`FOR UPDATE`) → value bodlale `updateHidden` → `addRating(∓rating, ∓1)` → `audit.Log` (`review.hide` / `review.unhide`); response notun row.

## Code er map

Ei kram e poro:

| File → function | Ki kore |
|---|---|
| `handler.go` → `Routes`, `save`, `list`, `forOrder`, `fail` | Route, limit, error → HTTP code |
| `service.go` → `Save`, `clean`, `List`, `ForToken` | Field niyom, create/edit er siddhanto, transaction; list er dui path |
| `store.go` → `ForOrder` ar baki | SQL: lock, order er product, insert, update, rating, public list, review-joggo product |
| `admin.go` → `AdminRoutes`, `adminList`, `moderate`, `setHidden` | Admin list ar hide/unhide |
| `store.go` → `adminRows`, `lockByID`, `updateHidden` | Admin er SQL; list ar PATCH er row ek query theke |
| `internal/order/view.go` → `ViewByToken` | Order view er `can_review` |
| `website/lib/pages/review.dart` → `ReviewPage`; `services/bff.dart` → `/_/review/{token}` | Customer er page ar form forward |
| `website/lib/pages/product.dart` → `_reviews` | Product page er public list |
| `cmd/api/router.go` | `review.NewHandlers(d, log).Routes(mux, public)` ar `.AdminRoutes(mux, staff)` |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| Shudhu delivered; removed ba order e na thaka product `404` (8.14 item 1, 6) | `orderProduct` | `TestReviewCreateIntegration` |
| `user_id` order er, `vendor_id` item er (8.14 item 4, 6) | `Save`, `insert` | `TestReviewCreateIntegration` |
| Field shima, `\r\n` → `\n` (8.14 item 9) | `clean`, `Save` | `TestReviewCreateIntegration` |
| 30 din e edit, parthokko, lukano edit e rating bodlay na (8.14 item 3, 7) | `Save`, `lockReview` | `TestReviewEditIntegration` |
| Order + product e ek row, parallel e `500` na (8.14 item 3, 6) | `insert` er `ON CONFLICT` | `TestReviewConcurrentIntegration` |
| Log e review page, BFF ar `/api/orders/{token}/reviews` er token mask (10.14 item 3, 13.3) | `infra/caddy/Caddyfile`, `Caddyfile.local` | `scripts/caddy-test.sh` |
| Ek IP te minute e 10 (7.8) | `Routes` | `TestReviewCreateIntegration` |
| Public list e lukano, order, user, phone, ID na; product dekha na gele `404` (7.2) | `listPublic`, `visibleProduct` | `TestReviewListIntegration` |
| Review-joggo item, `can_review`, `is_editable`, order view er `can_review` (8.14 item 8) | `ForOrder` | `TestReviewOrderViewIntegration` |
| Admin list, filter; hide biyog, unhide jog, ekoi value no-op (audit o na); audit e shudhu `{is_hidden}` (8.14 item 10, 11.9) | `adminRows`, `setHidden` | `TestReviewModerationIntegration` |
| Edit × hide parallel e `rating_sum` = dekha jawa review er jog (8.14 item 10) | `lockByID`, `lockReview` | `TestReviewConcurrentIntegration` |
| Shudhu owner/admin; onno shop er review list e na, `PATCH` `404` (11.2, Rule 3) | `AdminRoutes`, `adminRows`, `lockByID` | `TestAdminRouteRoles`, `TestReviewShopIsolationIntegration` |

## Data

`reviews` (`UNIQUE (order_id, product_id)`, `shop_app` er DELETE nai), `products.rating_sum`, `products.review_count` (`001_init.sql`). Product er `updated_at` bodlay na; review er `updated_at` shudhu customer er edit e (hide/unhide e na).

## Bhul hole ki hoy

| Obostha | Response |
|---|---|
| Token mile na (onno shop er o), ba order er active item e product nai | `404 not_found` |
| List er product nai, bondho, active variant nai ba onno shop er | `404 not_found` |
| Order e delivered ba review kora kichu nai | `200 {items: []}` |
| Product ache kintu delivered na (`returned` o) ar ager review nai | `409 review_not_allowed` |
| Review er 30 din par | `409 review_locked` |
| Field bhul | `400 validation_failed` + `fields` |
| Minute e 10 er beshi | `429 rate_limited` |
| Admin: ochena ba onno shop er review id | `404 not_found` |
| Admin: `hidden`, `rating` filter ba `is_hidden` bhul | `400 validation_failed` + `fields` |
| Admin: `staff` ba vendor role | `403 forbidden` |

## Bodlanor age mone rakho

- Review row bodlano mane `products` er rating o, ek tx e. Lock er kram order → review → product.
- Control/bidi bad, kintu ZWJ/ZWNJ chole (Bangla juktakkhor). Shudhu ZWJ/ZWNJ/space holey khali dhora hoy (`clean`): naam `400`, comment `NULL`.
- `ForOrder` er `can_review` ar `Save` er shorto ek-i thakte hobe (30 din er shorto `lockReview` ar `ForOrder` duitatei lekha); ekta bodlale duita.
- `visibleProduct` er shorto `catalog.productBySlug` er sathe milate hobe.
- Success response e review ba order er ID jog koro na (Rule 11).

## Proshno-uttor

- **BFF er rate limit?** Website er request e Go customer er IP pay (`X-Client-IP`), tai minute e 10 customer proti.

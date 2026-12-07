# Review

Design: 7.5, 7.8, 8.14 · Milestone: M9 · Code: `backend/internal/review`

## Ki kore

Delivered product e customer order er token diye rating (1–5), naam ar comment dey; 30 din porjonto ekoi form e bodlay. Product er rating shathe shathe bodlay. Ekhon shudhu `POST /api/reviews`; list, moderation, website ar admin screen M9 er porer step.

## Kivabe kaj kore

1. `Routes` (`handler.go`): `public` (shop, 120/minute) + ek IP te minute e 10. Session middleware nai, `Authorization` pora hoy na.
2. `save`: `DisallowUnknownFields`, `no-store`; bhul type (`rating: 4.5`) hole oi field er naam e `400`.
3. `Save` (`service.go`): field check (`clean`), tarpor ek tx: `lockOrder` (token + `shop_id`, `FOR SHARE`) → `lockReview` (`FOR UPDATE`).
4. Row thakle edit: 30 din dekhe, `update`, lukano na hole `addRating` e parthokko.
5. Row na thakle `orderProduct` (active item, delivered, item er `vendor_id`) → `insert` (`ON CONFLICT DO NOTHING`) → `addRating(+rating, +1)`. Parallel submit e je insert hare se abar `lockReview` kore edit hoy (`200`).

## Code er map

Ei kram e poro:

| File → function | Ki kore |
|---|---|
| `handler.go` → `Routes`, `save` | Route, limit, error → HTTP code |
| `service.go` → `Save`, `clean` | Field niyom, create/edit er siddhanto, transaction |
| `store.go` | SQL: lock, order er product, insert, update, rating |
| `cmd/api/router.go` | `review.NewHandlers(d, log).Routes(mux, public)` |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| Shudhu delivered; removed ba order e na thaka product `404` (8.14 item 1, 6) | `orderProduct` | `TestReviewCreateIntegration` |
| `user_id` order er, `vendor_id` item er (8.14 item 4, 6) | `Save`, `insert` | `TestReviewCreateIntegration` |
| Field shima, `\r\n` → `\n` (8.14 item 9) | `clean`, `Save` | `TestReviewCreateIntegration` |
| 30 din e edit, parthokko, lukano edit e rating bodlay na (8.14 item 3, 7) | `Save`, `lockReview` | `TestReviewEditIntegration` |
| Order + product e ek row, parallel e `500` na (8.14 item 3, 6) | `insert` er `ON CONFLICT` | `TestReviewConcurrentIntegration` |
| Ek IP te minute e 10 (7.8) | `Routes` | `TestReviewCreateIntegration` |

## Data

`reviews` (`UNIQUE (order_id, product_id)`, `shop_app` er DELETE nai), `products.rating_sum`, `products.review_count` (`001_init.sql`). Product er `updated_at` bodlay na.

## Bhul hole ki hoy

| Obostha | Response |
|---|---|
| Token mile na (onno shop er o), ba order er active item e product nai | `404 not_found` |
| Product ache kintu delivered na (`returned` o) ar ager review nai | `409 review_not_allowed` |
| Review er 30 din par | `409 review_locked` |
| Field bhul | `400 validation_failed` + `fields` |
| Minute e 10 er beshi | `429 rate_limited` |

## Bodlanor age mone rakho

- Review row bodlano mane `products` er rating o, ek tx e. Lock er kram order → review → product.
- Control/bidi bad, kintu ZWJ/ZWNJ chole (Bangla juktakkhor).
- Success response e review ba order er ID jog koro na (Rule 11).

## Proshno-uttor

Nai.

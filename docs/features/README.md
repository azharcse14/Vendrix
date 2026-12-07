# Feature doc

Protiti feature ekhon kivabe kaj kore: code er kothay, kon niyom kon test dhore, data, bhul hole ki hoy. Design (`docs/design/`) bole ki ar keno; ekhane kivabe ar kothay (4.7). Shudhu ekhon er obostha; itihash git e.

Notun feature: [_template.md](_template.md) copy, tarpor ei index ar niche-r code map e row (`feature-doc` skill). `backend/internal/docsync` test dekhe: dorkari heading, link, test er naam code e ache kina, ar `backend` er protiti package ei map e ache kina.

## Index

| Feature | Doc | Design | Milestone | Obostha |
|---|---|---|---|---|
| Server, config, healthz, CLI | [server.md](server.md) | 2.2, 4.2, 13.5 | M0 | chalu (serve, migrate, shop, staff, credentials) |
| HTTP er bhitti: client IP, log, error, session middleware | [http-foundation.md](http-foundation.md) | 3.2, 7.1, 11.3, 12.2 | M0, M1, M4, M5, M6 | chalu |
| Migration ar database | [migration.md](migration.md) | 6.1, 6.7, 13.6 | M0 | chalu |
| Shop chena ar khola (`X-Shop-Host`, `shop create`) | [shop.md](shop.md) | 3.2, 3.8, 9.2 | M1 | cholche |
| Store settings: validation, contrast, draft/publish/history/rollback, preview | [store-settings.md](store-settings.md) | 7.7, 9.2, 9.3, 11.8 | M8 | cholche (validator, admin settings API, preview token, translation, upload ar credential API; website preview ar screen baki) |
| Catalog: category, product, search | [catalog.md](catalog.md) | 6.4, 7.2, 7.7 | M1 | cholche |
| Audit log | [audit.md](audit.md) | 12 | M1, M7a | cholche (category, product, variant, order admin, inventory, zone, coupon, customer block, staff; list `GET /audit-logs`) |
| Bhasha, taka ar tarikh (shared Dart) | [l10n.md](l10n.md) | 9.8 | M2 | cholche (taka, tarikh, translator, website ar checkout/order er lekha) |
| Theme token ar contrast (shared Dart) | [theme.md](theme.md) | 9.3, 9.4, 9.6 | M2, M8 | cholche |
| API client ar model (shared Dart) | [api-client.md](api-client.md) | 7.1, 7.2, 7.3, 7.4, 7.5, 7.7 | M2, M4, M5, M6, M7a, M8 | cholche (catalog, settings, account, cart, wishlist, checkout, order, admin) |
| Website (Jaspr): route, bhasha, API, layout | [website.md](website.md) | 10, 3.2, 13.5 | M3, M4, M5, M6 | cholche (layout, home, category, product, search, policy, login, account, BFF auth, cart, wishlist, checkout, order, confirm, track, `/account/orders`) |
| Website er page: home, product, cart, checkout, order, track ... (UI, l10n key) | [website-pages.md](website-pages.md) | 10.1, 10.5–10.7, 10.11–10.13 | M3, M4, M5, M6, MU | cholche |
| SEO: meta, OG, JSON-LD, sitemap, robots | [seo.md](seo.md) | 10.4 | M3 | cholche |
| Shop er credential | [credentials.md](credentials.md) | 2.2, 3.8, 11.8, 12.2 | M0, M8 | chalu (CLI, admin API, porar helper; SMS provider ar M10 use korbe) |
| Background job ar SMS | [jobs.md](jobs.md) | 6.4, 8.16, 8.17 | M0, M4, M5, M6 | chalu (OTP SMS, cleanup, `cart.cleanup`, order SMS, `alert.new_order`, auto-cancel; SMS provider M12 e) |
| Ops: admin alert | [ops.md](ops.md) | 8.17, 13.7, 13.8 | M12 | cholche (webhook alert; payment alert M10 er sathe, uptime monitor user er) |
| Dam er hishab | [pricing.md](pricing.md) | 8.5 | checkout (M6), packing (M7) e use | chalu (code-i spec) |
| Order ar fulfillment er status | [order-status.md](order-status.md) | 3.7, 8.8 | M6, M7 e use | chalu (code-i spec; DB e cancel ar confirm, admin order list/detail/transition/note M7a; pack/shipment er kram [fulfillment.md](fulfillment.md)) |
| Fulfillment: pick list, pack (FIFO, ojon, +10%), undo, order edit, shipment, deliver, return + refund | [fulfillment.md](fulfillment.md) | 8.5, 8.8, 8.11, 8.12, 11.7 | M7a, M7b | cholche (backend shob; admin screen [admin-app.md](admin-app.md)) |
| Checkout: quote, order, risk/OTP, COD confirm, order page, tracking | [checkout.md](checkout.md) | 7.5, 8.6, 8.7, 8.10, 8.19 | M6 | cholche (quote, order create, checkout OTP, COD confirm, job, order view/track, `/api/me/orders`; online payment M10, admin [fulfillment.md](fulfillment.md)) |
| Login: OTP, customer session, staff login, TOTP, recovery | [auth.md](auth.md) | 8.2, 8.3 | M4, M6, M7a | chalu (OTP send/verify, checkout OTP, customer session, guest order jog, staff login + TOTP/recovery, setup, admin session, `reset-2fa`, staff management `/staff`) |
| Phone number | [phone.md](phone.md) | 8.1 | M4, M6 e use | chalu (code-i spec) |
| Cart ar wishlist | [cart.md](cart.md) | 8.4, 7.4 | M5, M6 | cholche (key, quantity, cart API, merge, wishlist, `cart.cleanup`, checkout er line ar khali; website `/cart`, heart) |
| Delivery zone | [delivery-zone.md](delivery-zone.md) | 7.2, 8.6, 8.19, 11.7 | M6, M7a | cholche (lookup, `GET /api/delivery-zones`, dev seed, admin list/create/update) |
| Inventory: variant khoja, batch, adjust, movement | [inventory.md](inventory.md) | 6.4, 8.12, 11.7 | M7a | cholche (variant khoja, batch, adjust, movement, `inventory.expire` job, pack er FIFO `Allocate`) |
| Pick list ar print link (packing slip, invoice, pick list) | [print.md](print.md) | 8.11, 11.6, 11.7 | M7a | cholche (pick list, link, `/api/print`, website print page A4/80mm) |
| Chobi upload ar storage (local, R2 SigV4) | [media.md](media.md) | 2.2, 7.7, 11.7, 12.2 | M7a | cholche (product chobi upload/order/delete; `POST /uploads` M8 e) |
| Coupon | [coupon.md](coupon.md) | 8.13, 6.4, 8.19, 11.7 | M6, M7a | cholche (use, peek, release; quote, checkout ar cancel e; admin list/create/update) |
| Admin: customer, phone block ar dashboard | [admin-api.md](admin-api.md) | 7.7, 11.2, 11.7 | M7a | cholche (customer list/detail, block/unblock, dashboard; staff [auth.md](auth.md), audit list [audit.md](audit.md)) |
| Address book (customer) | [address.md](address.md) | 7.3, 11.10 | M11 | cholche (API; website page ar checkout e saved address baki) |
| Admin app (Flutter web): login, TOTP, setup, router guard, role, theme, bhasha, build | [admin-app.md](admin-app.md) | 11.1–11.3, 11.7, 9.7, 9.8, 13.3 | M7b | cholche (login, setup, dashboard, order, packing, shipment, product, category, inventory, staff, coupon, zone, customer, audit; Safari proman baki) |
| Review: create ar 30 din e edit, product er rating, list, moderation | [review.md](review.md) | 7.2, 7.5, 7.7, 7.8, 8.14, 11.9 | M9 | cholche (API, delivered SMS, website review page ar product er list, admin `/reviews`; browser proman baki) |
| Complaint: public form, admin status | [complaint.md](complaint.md) | 7.2, 7.7, 7.8, 11.10, 12.1 | M11 | cholche (API, website `/complaint`; admin screen baki) |
| Privacy request: export, delete (anonymize) | [privacy.md](privacy.md) | 7.3, 7.7, 11.10, 12.1 | M11 | cholche (request, export, delete API; website page ar admin screen baki) |
| Payment: SSLCommerz, refund, settlement, COD settlement | [payment.md](payment.md) | 7.5, 7.7, 8.8, 8.9, 11.10, 12.2, 13.5 | M10, M11 | cholche (API shob; admin screen, sandbox proman baki) |
| Doc er pahara (docsync) | [doc-sync.md](doc-sync.md) | 4.7, 14.2 test 28 | M0 | chalu |

## Code map (backend)

| Package | Ki | Feature doc |
|---|---|---|
| `backend/cmd/api` | Binary `shop-api`: serve, migrate, shop create, staff reset-2fa, credentials, version; router, job register, healthz | [server.md](server.md) |
| `backend/internal/config` | Env theke config, validation | [server.md](server.md) |
| `backend/internal/httpx` | Middleware, client IP, log, JSON error, rate limit, customer/admin session, admin cookie | [http-foundation.md](http-foundation.md) |
| `backend/internal/db` | Connection, transaction, migration runner | [migration.md](migration.md) |
| `backend/migrations` | SQL migration (embed), constraint test | [migration.md](migration.md) |
| `backend/internal/dbtest` | Asol Postgres e test er database | [migration.md](migration.md) |
| `backend/internal/shop` | Shop er data: resolve, credential encrypt ar save, settings validation ar contrast, admin settings (draft, publish, history, rollback), preview token, translation override | [shop.md](shop.md), [credentials.md](credentials.md), [store-settings.md](store-settings.md) |
| `backend/internal/catalog` | Category, product, variant: public read, search, admin CRUD, product chobi | [catalog.md](catalog.md), [media.md](media.md) |
| `backend/internal/storage` | Object store: local dir, Cloudflare R2 (SigV4) | [media.md](media.md) |
| `backend/internal/audit` | Admin kaj er log, kaj er transaction e; `GET /api/admin/audit-logs` | [audit.md](audit.md) |
| `backend/internal/auth` | Staff password hash, OTP/TOTP primitive, OTP send/verify, checkout OTP (send/verify/consume), customer session, staff login (`/api/admin/auth/login`, `/totp`, `/recovery`), setup (`/password`, `/totp/setup`, `/totp/enable`), admin session, `/api/admin/me`, `staff reset-2fa`, staff management (`/api/admin/staff`) | [auth.md](auth.md) |
| `backend/internal/jobs` | Job queue, worker, sweep, cleanup | [jobs.md](jobs.md) |
| `backend/internal/notify` | SMS sender, `sms.send` (OTP template), order SMS template (`OrderText`), `alert.security` | [jobs.md](jobs.md) |
| `backend/internal/alert` | Admin alert webhook, 5xx gona | [ops.md](ops.md) |
| `backend/internal/alert/alerttest` | Test er fake webhook | [ops.md](ops.md) |
| `backend/internal/pricing` | Taka er hishab (pure) | [pricing.md](pricing.md) |
| `backend/internal/cart` | Cart: guest key, quantity niyom, cart API, merge, wishlist, `cart.cleanup`, checkout er line (`CheckoutLines`, `ClearVariants`) | [cart.md](cart.md) |
| `backend/internal/shipping` | Delivery zone: lookup (area → district-wide), `GET /api/delivery-zones`, admin zone CRUD | [delivery-zone.md](delivery-zone.md) |
| `backend/internal/coupon` | Coupon: atomic use, phone limit, karon, read-only peek, cancel e ferot, admin coupon | [coupon.md](coupon.md) |
| `backend/internal/customer` | Admin customer list/detail, phone block/unblock; customer er address book (`/api/me/addresses`) | [admin-api.md](admin-api.md), [address.md](address.md) |
| `backend/internal/inventory` | Admin stock: variant khoja, batch, adjust (wastage), movement, FIFO `Allocate`, `inventory.expire` job | [inventory.md](inventory.md) |
| `backend/internal/order` | Status er state machine (pure) ar DB transition/cancel, checkout quote ar order create, risk flag/OTP, COD confirm, order view/track/me, order job, admin order (list/detail/transition/note), pack/undo/edit/shipment/return, pick list, print link, admin dashboard | [order-status.md](order-status.md), [checkout.md](checkout.md), [fulfillment.md](fulfillment.md), [print.md](print.md), [admin-api.md](admin-api.md) |
| `backend/internal/review` | Review create/edit, public ar token list, admin hide/unhide, `products.rating_sum/review_count` | [review.md](review.md) |
| `backend/internal/complaint` | Public complaint form (`POST /api/complaints`), admin list ar status | [complaint.md](complaint.md) |
| `backend/internal/privacy` | Customer er privacy request (`/api/me/privacy-requests`), admin onumodon | [privacy.md](privacy.md) |
| `backend/internal/payment` | SSLCommerz client (session, validation, query), amount, credential, payment shuru ar `/pay`, admin er refund, settlement ar COD settlement | [payment.md](payment.md) |
| `backend/internal/phone` | Phone normalize | [phone.md](phone.md) |
| `backend/internal/docsync` | Doc er test | [doc-sync.md](doc-sync.md) |

## Code map (packages/shared)

| Folder | Ki | Doc |
|---|---|---|
| `packages/shared/lib/format` | Taka ar tarikh format | [l10n.md](l10n.md) |
| `packages/shared/lib/l10n` | Translator, default lekha | [l10n.md](l10n.md) |
| `packages/shared/lib/validation` | Phone (Go er sathe ekoi) | [phone.md](phone.md) |
| `packages/shared/lib/theme` | Token derive, contrast, preset, font list | [theme.md](theme.md) |
| `packages/shared/lib/api` | `ApiClient`, `ApiError`, repository | [api-client.md](api-client.md) |
| `packages/shared/lib/models` | API er model (catalog, settings, `User`, `Cart`, order/checkout, admin, admin settings; `LocalizedText` [l10n.md](l10n.md) e) | [api-client.md](api-client.md) |

## Code map (website)

| Folder | Ki | Doc |
|---|---|---|
| `website/lib/services` | Env, URL theke bhasha, request theke `ApiClient`, BFF, cache, security header | [website.md](website.md) |
| `website/lib` (`main.*.dart`, `app.dart`, `pages/`, `components/`) | Entry, route, layout, page | [website.md](website.md), page: [website-pages.md](website-pages.md) |
| `website/lib/seo` | Meta, OG, JSON-LD, sitemap, robots | [seo.md](seo.md) |

## Code map (admin)

| Folder | Ki | Doc |
|---|---|---|
| `admin/lib` (`main.dart`, `di.dart`, `app.dart`, `router.dart`) | Entry, DI, route guard | [admin-app.md](admin-app.md) |
| `admin/lib/core` | `AuthBloc`, `canOpen`, theme, l10n (`admin.*`) | [admin-app.md](admin-app.md) |
| `admin/lib/core/auth`, `core/widgets` | `SessionClient` (`401` → login), `AppShell` menu, `common.dart` (confirm, taka/din field) | [admin-app.md](admin-app.md) |
| `admin/lib/features/<screen>/{bloc,pages,widgets}` | Screen: auth, dashboard, orders, packing, shipments, products, categories, inventory, staff, coupons, zones, customers, audit | [admin-app.md](admin-app.md) |

## Shobdo

| Shobdo | Mane | Code e |
|---|---|---|
| Shop (tenant) | Ekta website ba brand: domain, theme, customer, payment | `shops`, `shop_id` |
| Vendor | Shop er bhetore seller; single store e shop nijei (house vendor) | `vendors`, `vendors.is_house` |
| Order | Customer er ek bar er kena ar payment | `orders`, `order.Status` |
| Fulfillment | Ek order e ek vendor er pack-ship-deliver | `order_fulfillments`, `order.FStatus` |
| Poisha | Taka × 100; shob jaygay integer | `int64`, `BIGINT` |
| Ojon-variable | Packing e asol ojon diye dam | `variable_weight`, `pricing.Line.WeightG` |
| Snapshot | Order er shomoyer naam, dam, coupon er copy | `order_items`, `orders.coupon_*` |
| Reprice | Packing ba edit er por notun hishab | `pricing.Reprice` |

# Catalog: category, product, search

Design: 6.4, 6.7, 7.1, 7.2, 7.7 · Milestone: M1 · Code: `backend/internal/catalog`

## Ki kore

Website/app shop er category tree, product list (filter, sort, paging, search) ar product detail pay; lekha `Accept-Language` er bhasha e (na thakle bn). Protiti query shudhu oi shop er (Rule 3). Admin (`/api/admin`, staff session [auth.md](auth.md)): owner/admin category banay, bodlay, muche (vendor_owner shudhu list dekhe, v1.37); owner/admin/vendor_owner product ar variant banay ar bodlay (vendor staff shudhu nijer vendor er); protiti kaj audit log e. Product er chobi upload/kram/muche: [media.md](media.md). Admin screen (product, variant, category tree): [admin-app.md](admin-app.md).

## Kivabe kaj kore

1. `httpx.ShopFromHost` shop context e rakhe (shop.md); handler `httpx.ShopFrom` er `ID` diye query kore.
2. `GET /api/categories` (`Handlers.Categories`): `categories` (active, `sort_order`) → `tree` (parent → children; inactive parent er child o bad), naam `Text.In(httpx.Locale(r))`.
3. `GET /api/products` (`Handlers.Products`): `httpx.Page`, query check (`min_price`/`max_price` poisha ≥ 0, `in_stock` bool, `sort` `newest|price_asc|price_desc|popular`, `q` max 100 okkhor) → `searchTerm` → `listProducts`. Shudhu active product jar ontoto ekta active variant ache; card er `price` sobcheye kom active variant er dam, `in_stock` kono active variant e `stock > 0`.
4. Search (6.4): `q` 2 okkhorer kom hole search na (list cholbe). Go te `\ % _` escape kore `ILIKE '%' || normalize(q, NFC) || '%'` (`search_text` generated, NFC); `q` thakle ar `sort` na dile `word_similarity` diye relevance; puro shobdo ba shobder shuru r mil age ashe (`TestSearchRankingIntegration`), tai 6.4 er alada prefix order lage nai. Hasanta er karone juktakkhor er majher tukro (`গানিক`) o puro mil pay (6.4 v1.7).
5. `GET /api/products/{slug}` (`Handlers.Product`): `productBySlug`: active product, active variant (`sort_order`), chobi (`sort_order`); `seo` locale er ongsho; `rating` = `rating_sum/review_count` (ek dosomik).
6. Admin route (`Handlers.Routes`): `staff` (router er `httpx.AdminSession`) → `httpx.RequireRole` (`RequireStaff` shoho) (category list: owner, admin, vendor_owner (v1.37, product form er jonno); category lekha: owner, admin; product, variant: owner, admin, vendor_owner; 11.2; puro matrix `cmd/api` er `TestAdminRouteRoles`). Shop staff er `ShopID` theke, host theke na. Lekhar kaj `write` e (`audited`: `db.InTx`, kaj, `audit.Log`); response `to_jsonb(row) - 'shop_id'`.
7. Category (`CreateCategory`, `UpdateCategory`, `DeleteCategory`): `categoryInput.check` (slug, `name.bn`); `image_key` nijer shop er jpg/png, create e ar bodlale (`storage.ShopImageKey`, [media.md](media.md)); PATCH e shudhu je key ache (`opt` diye `null` = muche dao); parent bodlale `changeCategory` (service): `lockCategoryParents` (shop er category `FOR UPDATE`) → `makesCycle`. Delete e FK error → `409 category_not_empty`.
8. Product (`AdminProducts`, `AdminProduct`, `CreateProduct`, `UpdateProduct`; owner, admin, vendor_owner): `vendorScope` vendor staff er query te `vendor_id` (Rule 13), onno vendor/shop er id `404`. Create e `productVendor` (service): `vendor_id` na dile shop staff e house vendor, vendor staff e nijer; onno vendor `404`. UPDATE er SQL e o vendor filter. PATCH e `vendor_id` na (`400 read_only`), `updated_at = now()`; hard delete nai, `is_active` (6.1). `unit`/`variable_weight` er mil DB CHECK dhore.
9. Variant (`CreateVariant`, `UpdateVariant`): `variantInput.check` (`sku`, `price` poisha ≥ 0, `options` er lekha); `stock` field nai (ochena field `400`; stock M7 er batch/adjust e, 8.12). `createVariant` `shop_id` ar `vendor_id` product theke ney (Rule 13).
10. DB error `writeErr` e (shudhu `categories_`, `products_`, `product_variants_` constraint; baki jemon audit er staff FK `500`): unique `sku` → `409 sku_taken`, unique `slug` → `409 slug_taken`; FK/CHECK → `400 validation_failed` (`constraintField` field dey); nai → `404`.

`products.attributes` (6.7) er `origin`, `bfsa_number`, `certification` server e shudhu "JSON object" check hoy (11.10 item 11); admin form e likhe ([admin-app.md](admin-app.md)), website escape kore dekhay ([website-pages.md](website-pages.md)). `PATCH` e `attributes` dile puro object bodlay.

## Code er map

Ei kram e poro:

| File → function | Ki kore |
|---|---|
| `backend/internal/catalog/handler.go` → `NewHandlers`, `Categories`, `Products`, `Product`, `tree`, `rating`, `seoIn` | Public HTTP |
| `backend/internal/catalog/admin.go` → `Routes`, `write`, `writeErr`, `catalogConstraint`, `constraintField`, `int32OK`, `AdminCategories`, `CreateCategory`, `UpdateCategory`, `DeleteCategory` | Admin HTTP, audit, DB error → 7.1 |
| `backend/internal/catalog/admin_product.go` → `vendorScope`, `productInput.check`, `AdminProducts`, `AdminProduct`, `CreateProduct`, `UpdateProduct`, `variantInput.check`, `CreateVariant`, `UpdateVariant` | Admin product ar variant HTTP |
| `backend/internal/catalog/image.go` → `UploadImage`, `OrderImages`, `DeleteImage` | Chobi ([media.md](media.md)) |
| `backend/internal/catalog/store_admin.go` → `createCategory`, `updateCategory`, `deleteCategory`, `lockCategoryParents`, `adminProducts`, `adminProduct`, `createProduct`, `updateProduct`, `createVariant`, `updateVariant` | Admin SQL |
| `backend/internal/catalog/service.go` → `Text`, `In`, `searchTerm`, `validSlug`, `makesCycle`, `changeCategory`, `productVendor` | Niyom |
| `backend/internal/catalog/store.go` → `categories`, `listProducts`, `productBySlug` | SQL |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| Public lekha `Accept-Language` er bhasha e, khali hole `bn` (7.1) | `Text.In` | `TestLocalizedText` |
| Category tree: shudhu active, `sort_order`, naam locale e (7.2) | `Categories`, `tree` | `TestCategoryTreeIntegration` |
| List: filter, sort (`popular` = `review_count`, `rating_sum`), paging; inactive ba active variant chhara product nai; bhul query `400` (7.1, 7.2, v1.10) | `Products`, `listProducts` | `TestListProductsIntegration` |
| Detail: active variant ar chobi `sort_order` e; inactive ba nai → `404 not_found` (7.2) | `Product`, `productBySlug` | `TestGetProductIntegration` |
| Search: Bangla, juktakkhor, English, Banglish keyword, NFC, `%`/`_` escape, 2 okkhorer kom e search na (6.4) | `searchTerm`, `listProducts` | `TestSearchIntegration`, `TestSearchTerm` |
| Search ranking: `q` e default relevance, puro shobdo/shobder shuru age, majhe mil pore (6.4 v1.7) | `listProducts` er `ORDER BY` | `TestSearchRankingIntegration` |
| Protiti host e shudhu nijer shop er category ar product (Rule 3) | protiti query te `shop_id` | `TestShopIsolationIntegration` |
| Onno shop er category, vendor, parent ba product e reference → DB error (14.2 test 13) | `001_init.sql` er composite FK | `TestTenantForeignKeyIntegration` |
| Admin product: house vendor default, slug/naam/JSON check, `variable_weight` hole `kg`, onno shop er category/vendor `400` (500 na), PATCH `updated_at`, audit (7.7, 6.1, 14.2 test 13) | `CreateProduct`, `UpdateProduct`, `writeErr` | `TestAdminProductIntegration` |
| Admin variant: `price` ≥ 0, `compare_at_price > price`, `sku` ek vendor e unique (`409 sku_taken`), `stock` field na, vendor product theke; onno vendor/shop `404`; audit (7.7, 8.12, v1.10, v1.11) | `CreateVariant`, `UpdateVariant`, `createVariant` | `TestAdminVariantIntegration` |
| Vendor staff shudhu nijer vendor er product dekhe, bodlay, banay; onno shop er staff `404` (Rule 3, 13) | `vendorScope`, `CreateProduct` | `TestVendorScopeIntegration` |
| Category cycle atkano (7.7) | `makesCycle` | `TestCategoryCycle` |
| Category `image_key` shop prefix (9.2 item 6) | `CreateCategory`, `changeCategory` | `TestCategoryImageKeyIntegration` |
| Admin category: staff na thakle `401`, `vendor_owner` list `200` kintu lekha `403` (v1.37); slug/naam check, `409 slug_taken`, onno shop er parent `400`, cycle `400`, onno shop er category `404`, khali na hole `409 category_not_empty`; `sort_order` INT er baire `400`; onno shop er staff (session bug) `500`; protiti kaj audit e (7.7, 11.2, v1.10) | `Routes`, `CreateCategory`, `UpdateCategory`, `DeleteCategory` | `TestAdminCategoryIntegration` |
| Slug `^[a-z0-9]+(-[a-z0-9]+)*$`, max 80 (7.7, v1.10) | `validSlug` | `TestValidSlug` |

## Data

`categories` (`parent_id`, `slug`, `name` JSONB, `sort_order`, `is_active`), `products` (`name`, `description`, `seo` JSONB, `search_keywords`, `search_text` generated NFC, `rating_sum`, `review_count`, `is_active`), `product_variants` (`price` poisha, `compare_at_price`, `stock`, `options`, `is_active`), `product_images`; index `products_search_trgm`; `001_init.sql`.

## Bhul hole ki hoy

- Bhul `page`, `limit`, `sort`, dam, `in_stock` ba lomba `q`: `400 validation_failed` (`fields` e naam).
- Ochena category ba vendor slug: khali list (error na).
- Admin: staff nai `401`, role nai `403`, duplicate slug `409 slug_taken`, onno shop er id `404` ba `400`.
- Product inactive, active variant nai, ba onno shop er: `404 not_found`.
- Database error: `500 internal`, log e `catalog handler`.

## Bodlanor age mone rakho

- `total` `count(*) OVER ()` theke, tai shesh page er porer page e `total` 0 (`listProducts` er `ponytail:` comment).
- Stock er sonkhya public e jay na, shudhu `in_stock`.
- `search_text` e notun field lagle migration (generated column), ar `TestSearchIntegration` e case.
- Router (`cmd/api/router.go` → `newHandler`) `Routes(mux, public, staff)` dake; notun route `Routes` e, `TestRouterBuild` conflict dhore.

## Proshno-uttor

- **Slug Bangla te na keno?** Admin Banglish slug dey (`lal-chal`); Bangla theke auto slug bhalo hoy na (v1.10).

# Chobi upload ar storage

Design: 2.2 (upload, R2 SigV4), 7.7 (Product, Upload), 9.2 item 6, 11.7 item 9, 11.8 item 7, 12.2 item 8, 13.5, 14.2 test 29 · Milestone: M7a, M8 · Code: `backend/internal/storage`, `backend/internal/catalog` (`image.go`)

## Ki kore

Admin (owner, admin, vendor_owner nijer product e) product e JPEG/PNG chobi tole (max 10), kram bodlay ar muche. Server chobi decode kore abar encode kore (EXIF/GPS jay), object store e rakhe: staging/production e Cloudflare R2, local e `backend/.data/uploads` (Caddy `img.localhost` serve kore, M7a step 14). Website `IMAGE_BASE_URL` + `storage_key` diye dekhay. Owner/admin shop er onno chobi o tole (logo, favicon, banner, OG, category) ar `storage_key` pay, settings ba category te boshanor jonno. Admin screen (product form e chobi upload/kram/delete): [admin-app.md](admin-app.md); settings er upload screen ekhono nai (M8 step 10, 13).

## Kivabe kaj kore

1. `image.go` → `UploadImage` (`POST /api/admin/products/{id}/images`, multipart `file`, `alt_bn`, `alt_en`): `longUpload` (`http.ResponseController` diye read ar write deadline 2 minute, server er 15s/30s er bodle, 2.2).
2. `imageRoom` (`lockProduct` autocommit e): product shop/vendor scope e na thakle `404`, 10 ta chobi thakle `400 images=max`, body porar age.
3. `withImage` (duita upload route er): `h.sem` (cap 2) e jayga (request cancel e chhere dey; `defer` e ferot, panic holeo), tarpor `http.MaxBytesReader` 10 MB ar `readImageForm`: `r.MultipartReader()` stream (temp file na); shudhu ekta `file`, product route e `alt_bn`, `alt_en` o (trim, ≤ 200 rune).
4. `reencodeImage` (`reencode`): `image.DecodeConfig` e format (shudhu `jpeg`/`png`) ar maap (≤ 4000×4000) pixel decode er age; JPEG hole puro file e SOS marker (`FF DA`) `maxScans` (100) er beshi thakle `400 file=unsupported` (decode er age); `image.Decode` → JPEG quality 85 ba PNG encode.
5. `putImage` (duitar): key `{dir}/{rand.Text()}.{jpg|png}` → `store.Put` → `audited` tx → `201` e tx er `after`. Tx fail hole `store.Delete` (request cancel holeo), log. Product er `dir` `shops/{shop_id}/products/{product_id}`.
6. Product er tx: `imageRoom` abar (product `FOR UPDATE`, race e 11 ta na), `insertImage` (`sort_order` = max + 1), audit `image.create`.
7. `OrderImages` (`PATCH /products/{id}/images/order {ids}`): product lock, `ids` = product er shob chobi (duplicate/baki/onno na), `sort_order` = index; audit `product.images_order`; `200 {ids}`.
8. `DeleteImage` (`DELETE /images/{id}`): row age muche (vendor scope product theke, audit `image.delete`, commit), tarpor `store.Delete`; fail hole shudhu log, `204`.
9. `storage`: `Local` (`os.Root` e, dir er baire jete pare na) ar `R2` (`PUT`/`DELETE` path-style `/{bucket}/{key}`, `signV4` region `auto`, service `s3`, `x-amz-content-sha256`, client timeout 30s; DELETE e `404` ok). Router er `newStore` `STORAGE` dekhe.
10. `Upload` (`POST /api/admin/uploads`, owner/admin): step 1, 3, 4, 5; multipart e shudhu `file`; `dir` `shops/{session er shop}/uploads`; DB row nai, shudhu audit `upload.create` (`entity_type` `upload`, `entity_id` NULL, `after {storage_key}`) → `201 {storage_key}` (`url` na; client `IMAGE_BASE_URL` jore).
11. Client er pathano key `storage.ShopImageKey` diye dekha hoy: `shops/{ei shop}/` diye shuru, `[A-Za-z0-9._/-]`, `.jpg`/`.jpeg`/`.png`, `..` na, max 200 (9.2 item 6). Settings er image key ([store-settings.md](store-settings.md)) ar category `image_key`: `CreateCategory` e shob shomoy, `changeCategory` e shudhu man bodlale.

## Code er map

Ei kram e poro:

| File → function | Ki kore |
|---|---|
| `backend/internal/catalog/image.go` → `UploadImage`, `Upload`, `longUpload`, `withImage`, `putImage` | Duita upload route ar tader common ongsho |
| `image.go` → `readImageForm`, `bodyErr`, `reencode` | Multipart, decode/re-encode |
| `image.go` → `lockProduct`, `imageRoom`, `insertImage` | Product lock, max 10, row |
| `image.go` → `OrderImages`, `orderImages`, `DeleteImage`, `deleteImage` | Kram ar muche fela |
| `backend/internal/catalog/admin.go` → `Routes`, `audited` | Route (owner, admin, vendor_owner), tx + audit |
| `backend/internal/storage/storage.go` → `Store`, `ShopImageKey`, `validKey`, `Local` | Interface, client er key check, local dir |
| `backend/internal/catalog/service.go` → `changeCategory` | Category `image_key` bodlale check |
| `backend/internal/storage/r2.go` → `NewR2`, `R2.Put`, `R2.Delete`, `signV4`, `uriEncode` | R2, SigV4 |
| `backend/cmd/api/router.go` → `newStore` | `STORAGE` theke store |
| `backend/internal/config/config.go` → `Load` | `STORAGE`, `UPLOAD_DIR`, `R2_*` |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| JPEG/PNG decode + re-encode, EXIF nai; SVG/WebP/PDF/bhanga `400 file=unsupported`; 4000 px er beshi `400 file=too_large`; 10 MB er beshi `413` (MaxBytesReader, multipart er age); file nai/duita/ochena part/alt lomba `400` (2.2, 12.2 item 8) | `readImageForm`, `reencode` | `TestImageUploadIntegration` |
| JPEG e SOS marker 100 er beshi `400 file=unsupported`, decode er age; progressive ar EXIF thumbnail wala JPEG chole (2.2 v1.60) | `reencode`, `maxScans` | `TestReencodeScans`, `TestImageUploadIntegration`, `TestUploadIntegration` |
| Max 10 (`400 images=max`), onno vendor/shop er product ba chobi `404`, DB fail e object muche, key er akar, order PATCH er id set, DELETE row age tarpor object, audit (11.7 item 9, Rule 13) | `imageRoom`, `orderImages`, `deleteImage` | `TestImageUploadIntegration` |
| Body pora, decode/re-encode, Put ekshathe max 2, duita route mile (slot body porar age; panic e o ferot) (11.7 item 9, 11.8 item 7) | `Handlers.sem`, `withImage` | `TestImageUploadSemaphore`, `TestUploadSemaphore` |
| Server timeout er beshi shomoy newa upload er-o response, duita route e (14.2 test 29) | `longUpload` | `TestImageUploadDeadline`, `TestUploadDeadline` |
| `/uploads`: `201` shudhu `{storage_key}`, key session er shop er `uploads/` e, onno ba duibar part `400 fields.body`, `file` er `400` ar `413`, audit `upload.create`, Put ba audit fail e object nai (7.7, 11.8 item 7, Rule 3) | `Upload`, `withImage`, `putImage` | `TestUploadIntegration` |
| Category `image_key` nijer shop er jpg/png; `POST` e ar bodlale `PATCH` e, na hole `400 fields.image_key: invalid` (9.2 item 6) | `ShopImageKey`, `CreateCategory`, `changeCategory` | `TestCategoryImageKeyIntegration` |
| SigV4 AWS er published vector e mile; R2 request er akar (2.2) | `signV4`, `R2` | `TestSigV4`, `TestR2Store` |
| Local store key dir er baire na (11.7 item 9) | `validKey`, `Local` | `TestLocalStore` |
| `STORAGE=local` shudhu `APP_ENV=local` e; r2 e `R2_*` lagbe (13.5) | `config.Load` | `TestLoadStorage`, `TestRejectExampleSecrets` |
| Route er role; `/uploads` shudhu owner/admin (11.2) | `Routes` | `TestAdminRouteRoles`, `TestUploadIntegration` |

## Data

`product_images` (`storage_key`, `alt` JSONB `{bn, en}`, `width`, `height`, `sort_order`; `001_init.sql`), migration nai; `categories.image_key`, `shop_settings` er image key. Lekha `audit_logs` e (`image.create`, `image.delete`, `product.images_order`, `upload.create`). Object: R2 bucket ba `UPLOAD_DIR`.

## Bhul hole ki hoy

- Product nai/onno vendor ba shop: `404 not_found` (body pora hoy na).
- Bhul file: `400 validation_failed` `fields.file` (`required`, `unsupported`, `too_large`); 10 ta: `fields.images: max`; multipart bhul: `fields.body`.
- 10 MB er beshi: `413 validation_failed`.
- Category te onno shop er ba bhul `image_key`: `400 fields.image_key: invalid`, row bodlay na.
- R2 down: upload `500` (row ba audit nai); delete e row muche, object er error log e (orphan object, R2 versioning 13.6).
- `STORAGE=local` staging/production e, ba r2 e `R2_*` nai: `serve` start hoy na.

## Bodlanor age mone rakho

- `image.Decode` request er context ba deadline mane na: decode shomoy bandhe shudhu maap (4000 px) ar `maxScans`. Slot global 2 ta, dhire pathano body o dhore rakhe (16.1).
- Key er prefix `shops/{shop_id}/` (6.7 comment); bodlale website er `IMAGE_BASE_URL` ar Caddy (`img.localhost`) dekho.
- Notun format (WebP) chaile stdlib e decoder nai (2.2); design age.
- `uploadDeadline` server er `WriteTimeout` er beshi rakhte hobe; Caddy er timeout o (13.3).
- Semaphore slot body porar age theke response porjonto (Put, DB shoho): memory e ekshathe max 2 ta upload; worst case decode 4000×4000 16-bit PNG ≈ 128 MB protiti.
- `/uploads` er object settings ba category theke bad gele muche na (jana, 11.8 item 7); publish na kora upload o thake.
- Notun image key neya field e `storage.ShopImageKey` lagao.
- Niyom er ager rakha category `image_key` (free string) na bodlale thake; website seta-i dekhay.

## Proshno-uttor

- **100 scan keno?** Sadharon progressive JPEG e prai 10 ta, thumbnail shoho-o onek niche. Hazar choto scan er file (security review, M8) protiti scan e shob block ghure CPU ar upload slot onekkhon dhore rakhto.
- **`/uploads` handler `catalog` e keno, `shop` e na?** Semaphore, re-encode ar store ekhanei; `catalog` er test `shop` import kore, tai `shop` `catalog` import korle cycle.
- **Chobi resize hoy?** Na; Cloudflare image resizing URL diye (2.2).
- **EXIF keno muche?** Phone er chobi te GPS thake (krishok/dokan er thikana); re-encode e metadata jay.
- **Local e chobi kothay?** `backend/.data/uploads` (gitignore); `.env` e `STORAGE=local`, `UPLOAD_DIR=.data/uploads`.

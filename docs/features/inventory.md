# Inventory: batch, adjust, variant khoja, expire

Design: 8.12, 8.17, 11.7 item 1, 2, 3, 6.4, 7.7 (Inventory) · Milestone: M7a · Code: `backend/internal/inventory`

## Ki kore

Admin (owner, admin, staff, vendor_owner, vendor_staff) `/inventory` e variant khoje (naam/SKU, low stock), notun maal ele batch dey (stock barano shudhu eta), nosto ba bhul gona hole stock komay (wastage/adjust, note shoho), ar movement er itihash dekhe. Protidin `inventory.expire` job expire hoya batch er baki stock theke bad dey, tarpor `inventory.reconcile` batch ar stock er mil dekhe. Settings publish ba rollback e `batch_expiry` off theke on hole batch er baki stock ar open order er sathe milano hoy (reconcile). Vendor role shudhu nijer vendor er variant. `staff` ar `vendor_staff` kena dam (`cost_price`) dekhe na. Admin screen (`/inventory`, batch/komano dialog): [admin-app.md](admin-app.md).

## Kivabe kaj kore

1. `handler.go` → `Routes`: 5 ta route, role `RequireRole` (shob inventory role); body/query check (`CreateBatch`, `Adjust`, `Variants`, `Movements`, `Batches`), error → 7.1 (`fail`).
2. `service.go` → `CreateBatch`: `db.InTx` e `lockVariant` (vendor scope, na hole `ErrNotFound`), `expiry_date` shop er ajker age hole `FieldError`, `insertBatch` (received = remaining), `addStock` (+qty), `movement` `purchase` `batch_id` shoho, `audit.Log` `inventory.batch`. `batch_expiry` off eo batch row hoy.
3. `service.go` → `Adjust`: `lockVariant` → `stock < qty` hole `OutOfStockError{stock}` → `BatchExpiry` (shop er `published.features`; `order.pack` o dake). Off: `batch_id` dile `FieldError`, shudhu `variant.stock`. On: `batch_id` dile `lockBatch` (onno variant er hole `ErrNotFound`, kom hole `OutOfStockError{remaining}`) + `takeBatch`; na dile `Allocate` (FIFO), batch e na pawa ongsho purono stock (batch chhara movement). Tarpor `addStock` (−qty), protiti ongsher movement (`wastage`/`adjust`, note, staff), `audit.Log` `inventory.adjust` (before/after `stock`).
4. `store.go` → `Allocate`: variant lock er por batch gulo `id` kram e `FOR UPDATE` (deadlock na), tarpor 6.4 er FIFO (`expiry_date NULLS LAST, received_at`, expire batch bad) e qty porjonto komay; `rest` ferot. Pack ([fulfillment](fulfillment.md) `pack`) eo eta use kore: variant gulo age lock, `rest > 0` hole `409 out_of_stock`.
5. `jobs.go` → `ScheduleExpire` (worker er `Recurring`, protiti slot e): `batch_expiry` on protiti shop e shop er timezone er ajker 00:10 e `inventory.expire` (`dedupe_key` `inventory.expire:<shop>:<shop er tarikh>`, dine ekta). `ExpireJob`: `BatchExpiry` off hole kichu na; `shopToday`, `expiry_date < aj AND quantity_remaining > 0` er variant gulo, protiti variant alada tx e (`expireVariant`): `lockVariant`, batch `id` kram e `FOR UPDATE`, `takeBatch` (0), `addStock(−LEAST(qty, stock))`, movement `expired` (staff chhara; 0 hole movement na). Miss kora din o dhore (self-heal), abar chalale kichu pay na. `ScheduleExpire` ekoi bhabe 00:30 e `inventory.reconcile` o insert kore.
6. **Reconcile** (11.8 item 5; `store.go` → `Reconcile`): [store settings](store-settings.md) er `goLive` publish/rollback er tx e dake, shudhu `batch_expiry` off → on hole. Batch ache emon shob variant `id` kram e `FOR UPDATE`, tarpor ek query te `sum(batch remaining) - stock - open qty` (open qty = `open` fulfillment er active item, pending order shoho); beshi thakle `fifo` (`Allocate` er ek-i code, kintu expire batch shoho, tai age expire gulo) theke komay. `variant.stock` ar movement bodlay na; `[]Reduced{variant_id, qty}` audit e `after.batch_reduced`.
7. List: `Variants` (`listVariants`: `batch_remaining`, `next_expiry`), `Batches` (`listBatches`, FIFO kram), `Movements` (`listMovements`, batch er `cost_price` join); `hideCost` staff/vendor_staff e `cost_price` muche.
8. `?expiring=1` (11.10 item 9): `expiringVariants` er variant (remaining > 0 batch, `expiry_date` shop er aj theke aj + `inventory.expiry_alert_days` (default 7); `batch_expiry` off e khali); `low`, `q` er sathe AND.
9. `alert.inventory` (8.17): `ScheduleAlert` protiti shop e shop er timezone er 08:00 (`dedupe_key` `alert.inventory:<shop>:<tarikh>`), `AlertJob` `AlertCounts` (low stock variant, expiry kache batch; dashboard o eta) niye `slog.Warn` ar webhook; duitai 0 hole kichu na. Text e shudhu shonkhya ar shop id.

10. **Mil** (`inventory.reconcile`, 8.12; `jobs.go` → `ReconcileJob`; upore-r item 6 er publish er `Reconcile` theke alada): `batch_expiry` on shop e ek query te je variant er `sum(batch remaining) <> stock + open qty`; kichu bodlay na, `slog.Warn` (shob variant id) ar webhook (shonkhya, max 10 id). Mile gele kichu na.

## Code er map

Ei kram e poro:

| File → function | Ki kore |
|---|---|
| `backend/internal/inventory/handler.go` → `Routes`, `CreateBatch`, `Adjust`, `Variants`, `Batches`, `Movements`, `fail` | HTTP, input check, error map |
| `backend/internal/inventory/service.go` → `CreateBatch`, `Adjust`, `Variants`, `Batches`, `Movements`, `hideCost`, `vendorScope` | Niyom, transaction, audit |
| `backend/internal/inventory/store.go` → `lockVariant`, `lockBatch`, `Allocate`, `fifo`, `Reconcile`, `BatchExpiry`, `insertBatch`, `movement`, `listVariants`, `listBatches`, `listMovements` | SQL (static, Rule 12) |
| `backend/internal/inventory/jobs.go` → `ScheduleExpire`, `ExpireJob`, `expireVariant`, `ReconcileJob`, `ScheduleAlert`, `AlertJob` | `inventory.expire`, `inventory.reconcile` ar `alert.inventory` job |
| `backend/internal/inventory/store.go` → `AlertCounts`, `expiringVariants` | Low stock ar expiry kache er shorto |
| `backend/cmd/api/router.go` | `inventory.NewHandlers(d, log).Routes(mux, staff)` |
| `backend/cmd/api/main.go` → `runServe` | `inventory.expire`, `inventory.reconcile` handler ar `Recurring` e `ScheduleExpire` |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| Variant khoja: `q` naam (bn/en) ba SKU, `low=1` = `stock <= low_stock_at`, `batch_remaining`, `next_expiry`, dam nai; vendor role nijer (11.7 item 1, Rule 13) | `listVariants`, `Variants` | `TestInventoryVariantsIntegration` |
| `expiring=1` filter ar `alert.inventory`: shop timezone 08:00 dine ekta, `expiry_alert_days` er shima, 0 hole alert na (8.17, 11.10 item 9) | `ScheduleAlert`, `AlertJob`, `AlertCounts`, `expiringVariants` | `TestInventoryAlertIntegration` |
| `staff`/`vendor_staff` e batch ar movement e `cost_price` nai, purchase e pathate pare (11.7 item 1) | `hideCost` | `TestInventoryVariantsIntegration`, `TestBatchCreateIntegration`, `TestInventoryAdjustIntegration` |
| Batch: received = remaining, `variant.stock + qty`, movement `purchase` `batch_id` shoho, audit, ek tx; expiry ≥ harvest, expiry shop er ajker age na (8.12, 11.7 item 2) | `CreateBatch` | `TestBatchCreateIntegration` |
| Adjust shudhu komano (`change < 0`), reason `wastage`/`adjust`, note 1–500; stock er beshi `409 out_of_stock {available}`, kichu likha na (11.7 item 2) | `Adjust` (handler + service) | `TestInventoryAdjustIntegration` |
| `batch_expiry` on: `batch_id` ba FIFO (expire batch bad), baki purono stock; off: shudhu `variant.stock` (6.4, 11.7 item 2) | `Adjust`, `Allocate` | `TestInventoryAdjustIntegration` |
| Lock: variant tarpor batch `id` kram; checkout ar wastage ekshathe stock ≥ 0, deadlock na (11.7 item 2) | `lockVariant`, `Allocate` | `TestCheckoutWastageRaceIntegration` |
| `inventory.expire`: shudhu `batch_expiry` on shop, shop er timezone e 00:10 dine ekbar; `expiry_date < aj` er shob batch (miss kora din o) 0, `variant.stock - LEAST(qty, stock)`, movement `expired`; idempotent (8.12, 8.17, 11.7 item 3) | `ScheduleExpire`, `ExpireJob`, `expireVariant` | `TestExpireBatchesIntegration` |
| Pack FIFO (expire batch bad, `NULLS LAST`, `received_at`), batch kom `409`, pack × expire job ekshathe deadlock na (8.11 item 2, 11.7 item 2; [fulfillment](fulfillment.md)) | `Allocate`, `order.pack` | `TestPackFIFOIntegration`, `TestPackBatchShortIntegration`, `TestPackExpireRaceIntegration` |
| Restock (cancel, return) e expire batch er ongsho batch/stock e ferot na, movement `cancel`/`return` + `expired`; pack undo e batch e na, movement `expired` (11.7 item 3; [order-status](order-status.md), [fulfillment](fulfillment.md)) | `order.restock`, `order.unpack` | `TestRestockExpiredBatchIntegration` |
| `inventory.reconcile`: shop timezone 00:30 dine ekta; batch ≠ stock + open qty hole alert, kichu bodlay na; off shop e na (8.12, 8.17) | `ScheduleExpire`, `ReconcileJob` | `TestInventoryReconcileIntegration` |
| `batch_expiry` off → on (publish, rollback): batch remaining `stock + open qty` porjonto, FIFO kram e expire batch shoho; stock ar movement na; on → on, on → off e na; onno shop na (8.12, 11.8 item 5) | `Reconcile`, `shop.goLive` | `TestSettingsBatchReconcileIntegration` |
| Off obosthay pack cholar majhe on korle packed qty batch e beshi thake na (11.8 item 5) | `order.pack` er variant lock, `Reconcile` | `TestSettingsReconcilePackRaceIntegration` |
| Route role (11.2) | `Routes` | `TestAdminRouteRoles` |

## Data

`inventory_batches` (`quantity_received`, `quantity_remaining`, `cost_price`, `harvest_date`, `expiry_date`, `batch_code`), `inventory_movements` (`reason` `purchase`/`wastage`/`adjust`/`expired`, `batch_id`, `staff_id`, `note`), `product_variants.stock`/`low_stock_at`, `shop_settings.published.features` (`batch_expiry`), `audit_logs`, `jobs` (`inventory.expire`, `inventory.reconcile`); `001_init.sql`, migration lage na.

## Bhul hole ki hoy

- Bhul body/query: `400 validation_failed` + `fields` (`variant_id`, `quantity` 1–1,000,000, `cost_price`, `batch_code` max 64, `harvest_date`, `expiry_date` (`invalid` ba `expired`), `change`, `reason`, `note`, `batch_id` (off e `batch_expiry_off`), `q` max 100, `low`, `expiring`).
- Variant/batch nai, onno shop ba onno vendor er: `404 not_found`.
- Stock ba batch e kom: `409 out_of_stock` `details {available}`; transaction rollback, kichu likha na.
- `inventory.expire` e DB error: oi variant er tx rollback, job retry (8.17); ager variant gulo hoye geche, abar chalale bad pore.

## Bodlanor age mone rakho

- `inventory.reconcile` er alert protidin ashbe jotokkhon na thik hoy; pack-e batch na komle (off obosthay pack kora order er undo/cancel) eta dhora pore: staff notun batch ba adjust diye mile.
- Notun stock code (pack, expire job, restock) eo lock er kram variant → batch `id`; `Allocate` er FIFO 6.4 er sathe mile.
- `BatchExpiry` pore stock ba open qty bodlale variant lock er **por** poro (off holeo lock), na hole publish er `Reconcile` er sathe race.
- `shop` package `inventory` import kore; `inventory` (test chhara) `shop` import korbe na (cycle).
- `cost_price` notun response e dile `hideCost` lagao.
- Route bodlale `backend/cmd/api/main_test.go` er `adminRoutes`.

## Proshno-uttor

- **Stock barate adjust e `+` na keno?** Notun maal shob shomoy batch e (kena dam, expiry, recall); bhul gona thik korte notun batch (`batch_code` "count").
- **Wastage batch er stock komay, kintu order er stock?** Checkout shudhu `variant.stock` komay; batch kome packing e. Tai batch er mot `stock` er beshi thakte pare.
- **Off obosthay pack kora order on korar por undo ba cancel korle?** Tar `order_item_batches` nai, tai batch e kichu ferot ashe na; batch er mot `stock + open qty` er kom thake. Pack e batch kom `409` hole staff gune notun batch dey.
- **Expire job 00:10 e na cholle?** Server bondho thakle porer slot e job chole; porer din er job o `expiry_date < aj` er shob batch dhore, tai kichu baki thake na.
- **`variant_label` ki?** Variant er `options` JSON hubohu (`{"size": {"bn", "en"}}`); admin UI lekha banay.

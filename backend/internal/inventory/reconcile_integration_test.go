package inventory_test

import (
	"fmt"
	"log/slog"
	"testing"

	"vendrix/backend/internal/alert/alerttest"
	"vendrix/backend/internal/inventory"
	"vendrix/backend/internal/jobs"
)

// TestInventoryReconcileIntegration (8.12 Mil, 8.17 inventory.reconcile): batch_expiry on shop e
// sum(batch remaining) = stock + open fulfillment er active qty na mille alert (shonkhya ar variant id); kichu
// bodlay na; off shop e ar mil thakle chup. Shop er timezone e 00:30, dine ek job.
func TestInventoryReconcileIntegration(t *testing.T) {
	f := newFx(t)
	const tz = "Pacific/Kiritimati"
	f.exec(`UPDATE shops SET timezone = $2 WHERE id = $1`, f.shop, tz)
	f.batchExpiry(true)
	f.exec(`UPDATE shop_settings SET published = jsonb_set(published, '{features}', '[]') WHERE shop_id = $1`, f.shopB)
	batch := func(v int64, rem int) {
		t.Helper()
		f.exec(`INSERT INTO inventory_batches (shop_id, variant_id, quantity_received, quantity_remaining)
			SELECT shop_id, id, 10, $2 FROM product_variants WHERE id = $1`, v, rem)
	}
	ok := f.variant(f.shop, f.house, "OK", "ঠিক", "Ok", 3)
	batch(ok, 2)
	batch(ok, 3) // 3 stock + 2 open
	item := func(number, status string, v int64, qty int) {
		t.Helper()
		order := f.id(`INSERT INTO orders (shop_id, order_number, public_token, idempotency_key, idempotency_hash, customer_name,
			customer_phone, recipient_name, recipient_phone, ship_district, ship_area, ship_address, subtotal, total, payment_method)
			VALUES ($1, $2, $2, $2, '\x00', 'R', '+8801711000009', 'R', '+8801711000009', 'Dhaka', 'x', 'x', 100, 100, 'cod')
			RETURNING id`, f.shop, number)
		ff := f.id(`INSERT INTO order_fulfillments (shop_id, order_id, vendor_id, seq, status, subtotal, total)
			VALUES ($1, $2, $3, 1, $4, 100, 100) RETURNING id`, f.shop, order, f.house, status)
		f.exec(`INSERT INTO order_items (shop_id, order_id, fulfillment_id, vendor_id, variant_id, product_name, sku,
			unit_price, quantity, line_total) VALUES ($1, $2, $3, $4, $5, '{"bn":"প"}', 'x', 100, $6, 100)`,
			f.shop, order, ff, f.house, v, qty)
	}
	item("SA-1", "open", ok, 2)
	item("SA-2", "packed", ok, 5) // packed er batch age-i kome, gona na

	hook, got := alerttest.New(t)
	run := inventory.ReconcileJob(f.d, slog.New(slog.DiscardHandler), hook)
	send := func(shopID int64) {
		t.Helper()
		if err := run(f.ctx, jobs.Job{ShopID: shopID, Kind: "inventory.reconcile"}); err != nil {
			t.Fatal(err)
		}
	}
	send(f.shop)
	got.None(t)

	short := f.variant(f.shop, f.house, "SHORT", "কম", "Short", 5)
	batch(short, 4)
	nobatch := f.variant(f.shop, f.house, "NOBATCH", "নাই", "None", 1)
	houseB := f.id(`SELECT id FROM vendors WHERE shop_id = $1 AND is_house`, f.shopB)
	f.variant(f.shopB, houseB, "B", "খ", "B", 7)
	send(f.shop)
	if want, s := fmt.Sprintf("[local] inventory mil nai: %d variant [%d %d] (shop %d)", 2, short, nobatch, f.shop), got.Next(t); s != want {
		t.Errorf("text %q, chai %q", s, want)
	}
	send(f.shopB) // off
	got.None(t)
	if n := f.stock(short); n != 5 {
		t.Errorf("stock bodle geche: %d", n)
	}

	for range 2 {
		if err := inventory.ScheduleExpire(f.ctx, f.d); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.id(`SELECT count(*) FROM jobs WHERE kind = 'inventory.reconcile' AND shop_id = $1
		AND run_at = ((now() AT TIME ZONE $2)::date + time '00:30') AT TIME ZONE $2`, f.shop, tz); n != 1 {
		t.Errorf("inventory.reconcile job %d, 1 chai", n)
	}
	if n := f.id(`SELECT count(*) FROM jobs WHERE kind = 'inventory.reconcile' AND shop_id <> $1`, f.shop); n != 0 {
		t.Errorf("batch_expiry off shop e job %d", n)
	}
}

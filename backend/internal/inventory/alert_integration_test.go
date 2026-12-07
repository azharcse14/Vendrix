package inventory_test

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"testing"

	"vendrix/backend/internal/alert/alerttest"
	"vendrix/backend/internal/httpx"
	"vendrix/backend/internal/inventory"
	"vendrix/backend/internal/jobs"
)

// TestInventoryAlertIntegration (8.17 alert.inventory, 11.10 item 9): shop er timezone e 08:00, dine ek job;
// low stock variant ar expiry kache batch (aj theke aj + expiry_alert_days, remaining > 0, batch_expiry on)
// er shonkhya, duitai 0 hole alert na; GET /inventory/variants?expiring=1 ekoi shorto, vendor nijer.
func TestInventoryAlertIntegration(t *testing.T) {
	f := newFx(t)
	const tz = "Pacific/Kiritimati"
	f.exec(`UPDATE shops SET timezone = $2 WHERE id = $1`, f.shop, tz)
	f.batchExpiry(true)
	f.exec(`UPDATE shop_settings SET published = jsonb_set(published, '{inventory}', '{"expiry_alert_days": 3}') WHERE shop_id = $1`, f.shop)
	batch := func(v int64, rem, inDays int) {
		t.Helper()
		f.exec(`INSERT INTO inventory_batches (shop_id, variant_id, quantity_received, quantity_remaining, expiry_date)
			SELECT shop_id, id, 5, $2, (now() AT TIME ZONE $4)::date + $3::int FROM product_variants WHERE id = $1`, v, rem, inDays, tz)
	}
	vx := f.vendor("vx")
	today := f.variant(f.shop, f.house, "TODAY", "আজ", "Today", 50)
	batch(today, 1, 0)
	batch(today, 1, 3)
	edge := f.variant(f.shop, vx, "EDGE", "শেষ", "Edge", 1) // low o
	batch(edge, 1, 3)
	for sku, b := range map[string][2]int{"LATER": {1, 4}, "GONE": {1, -1}, "EMPTY": {0, 1}} {
		batch(f.variant(f.shop, f.house, sku, "প", sku, 50), b[0], b[1])
	}
	low := f.variant(f.shop, f.house, "LOW", "কম", "Low", 5) // low_stock_at 5

	owner, vs := f.staffAs("owner", 0), f.staffAs("vendor_staff", vx)
	ids := func(st httpx.Staff, q string) []int64 {
		t.Helper()
		var out []int64
		m := f.json(st, "GET", "/api/admin/inventory/variants"+q, nil, http.StatusOK)
		for _, it := range items(m) {
			n, _ := it["variant_id"].(json.Number).Int64()
			out = append(out, n)
		}
		if m["total"] != num(int64(len(out))) {
			t.Errorf("%q total %v, item %d", q, m["total"], len(out))
		}
		return out
	}
	for _, c := range []struct {
		st   httpx.Staff
		q    string
		want []int64
	}{
		{owner, "?expiring=1", []int64{today, edge}},
		{owner, "?expiring=1&low=1", []int64{edge}},
		{owner, "?expiring=1&q=today", []int64{today}},
		{vs, "?expiring=1", []int64{edge}},
	} {
		if got := ids(c.st, c.q); !slices.Equal(got, c.want) {
			t.Errorf("%s %q: %v, chai %v", c.st.Role, c.q, got, c.want)
		}
	}
	if all := ids(owner, "?expiring=0"); len(all) != 6 || !slices.Contains(all, low) {
		t.Errorf("expiring=0 shob: %v", all)
	}
	wantErr(t, "expiring=2", f.req(owner, "GET", "/api/admin/inventory/variants?expiring=2", nil), http.StatusBadRequest, "validation_failed")

	for range 2 {
		if err := inventory.ScheduleAlert(f.ctx, f.d); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.id(`SELECT count(*) FROM jobs WHERE kind = 'alert.inventory' AND shop_id = $1
		AND run_at = ((now() AT TIME ZONE $2)::date + time '08:00') AT TIME ZONE $2
		AND dedupe_key = 'alert.inventory:' || $1 || ':' || to_char((now() AT TIME ZONE $2)::date, 'YYYY-MM-DD')`, f.shop, tz); n != 1 {
		t.Errorf("shop a er alert.inventory job %d, 1 chai", n)
	}
	if n := f.id(`SELECT count(*) FROM jobs WHERE kind = 'alert.inventory'`); n != 2 {
		t.Errorf("shop protiti ekta: %d", n)
	}

	hook, got := alerttest.New(t)
	run := inventory.AlertJob(f.d, slog.New(slog.DiscardHandler), hook)
	send := func(shopID int64) {
		t.Helper()
		if err := run(f.ctx, jobs.Job{ShopID: shopID, Kind: "alert.inventory"}); err != nil {
			t.Fatal(err)
		}
	}
	send(f.shop)
	// low: EDGE, LOW; expiry kache batch: TODAY er duita, EDGE er ekta
	if want, s := fmt.Sprintf("[local] inventory: low stock %d, expiry kache %d (shop %d)", 2, 3, f.shop), got.Next(t); s != want {
		t.Errorf("text %q, chai %q", s, want)
	}
	send(f.shopB) // kichu nai
	got.None(t)

	f.batchExpiry(false)
	if got := ids(owner, "?expiring=1"); got != nil {
		t.Errorf("batch_expiry off: %v", got)
	}
	send(f.shop)
	if want, s := fmt.Sprintf("[local] inventory: low stock 2, expiry kache 0 (shop %d)", f.shop), got.Next(t); s != want {
		t.Errorf("off text %q, chai %q", s, want)
	}
}

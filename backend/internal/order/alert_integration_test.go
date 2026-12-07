package order_test

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"vendrix/backend/internal/alert/alerttest"
	"vendrix/backend/internal/order"
)

// TestNewOrderAlertIntegration (8.17 alert.new_order, 12.2): webhook e order number, total, method; phone, token na.
func TestNewOrderAlertIntegration(t *testing.T) {
	f := newCheckout(t)
	rice := f.variant("rice", 50000, 10)
	wh, hook := alerttest.New(t)
	h := order.JobHandlers(f.d, &smsLog{}, slog.New(slog.DiscardHandler), confirmSecret, wh)
	ck := f.guestCart([2]int64{rice, 1})
	phone := phoneN(1)
	p := decodePlaced(t, f.place(idemKey(), ck, orderBody(phone, f.quoteTotal(ck, "", "", "Dhaka", "Dhanmondi", phone))), http.StatusCreated)
	oid := f.id(`SELECT id FROM orders WHERE public_token = $1`, p.PublicToken)
	if err := f.runJob(h, "alert.new_order", oid); err != nil {
		t.Fatal(err)
	}
	got := hook.Next(t)
	if want := fmt.Sprintf("[local] new order %s: Tk 560.00 cod (shop %d)", p.OrderNumber, f.shop); got != want {
		t.Errorf("alert %q, chai %q", got, want)
	}
	if strings.Contains(got, phone) || strings.Contains(got, p.PublicToken) {
		t.Errorf("alert e PII/token: %q", got)
	}
}

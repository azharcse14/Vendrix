package order_test

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"testing"

	"vendrix/backend/internal/order"
)

// TestOrderInvoiceIntegration (7.5, 11.10 item 7, Rule 1, 8, 11): GET /api/orders/{token}/invoice shudhu public_token
// diye; phone mask, thikana shudhu district + area, customer er note na; taka order er snapshot theke; bhasha
// orders.locale; cancelled, ochena token ar onno shop 404; no-store.
func TestOrderInvoiceIntegration(t *testing.T) {
	f := newCheckout(t)
	rice := f.variant("rice", 50000, 10)
	cp, rp := phoneN(1), phoneN(2)
	p := f.guestOrder(rice, cp, rp)
	f.exec(`UPDATE orders SET note = 'secret gate note', locale = 'en' WHERE order_number = $1`, p.OrderNumber)
	// order er por dam bodol: invoice ager snapshot e thake
	f.exec(`UPDATE product_variants SET price = 99900 WHERE id = $1`, rice)
	get := func(host, tok string) (int, string, string) {
		rec := f.do("GET", host, "/api/orders/"+tok+"/invoice", "", nil)
		return rec.Code, rec.Body.String(), rec.Header().Get("Cache-Control")
	}

	code, body, cc := get("a.com", p.PublicToken)
	var v struct {
		order.Invoice
		Locale string `json:"locale"`
	}
	if code != http.StatusOK || json.Unmarshal([]byte(body), &v) != nil {
		t.Fatalf("invoice: %d %s", code, body)
	}
	if v.OrderNumber != p.OrderNumber || v.Locale != "en" || v.PlacedAt.IsZero() || v.CustomerName != "Rahim" ||
		v.CustomerPhone != masked(cp) || v.RecipientName != "Karim" || v.RecipientPhone != masked(rp) ||
		v.District != "Dhaka" || v.Area != "Dhanmondi" || v.Address != "" || v.PaymentMethod != "cod" ||
		v.PaymentStatus != "unpaid" || v.Subtotal != 50000 || v.Discount != 0 || v.DeliveryCharge != 6000 || v.Total != 56000 ||
		len(v.Items) != 1 || v.Items[0].Quantity != 1 || v.Items[0].UnitPrice != 50000 || v.Items[0].LineTotal != 50000 {
		t.Errorf("invoice: %s", body)
	}
	noSecret(t, "invoice", body, cp, rp, areaLine, "secret gate note", p.PublicToken)
	if cc != "no-store" {
		t.Errorf("Cache-Control %q", cc)
	}

	for _, tok := range []string{p.OrderNumber, rand.Text(), order.ConfirmToken(confirmSecret, p.PublicToken)} {
		wantErr(t, "token "+tok, f.do("GET", "a.com", "/api/orders/"+tok+"/invoice", "", nil), http.StatusNotFound, "not_found")
	}
	wantErr(t, "onno shop", f.do("GET", "b.com", "/api/orders/"+p.PublicToken+"/invoice", "", nil), http.StatusNotFound, "not_found")

	f.exec(`UPDATE orders SET status = 'cancelled', display_status = 'cancelled' WHERE order_number = $1`, p.OrderNumber)
	wantErr(t, "cancelled", f.do("GET", "a.com", "/api/orders/"+p.PublicToken+"/invoice", "", nil), http.StatusNotFound, "not_found")
}

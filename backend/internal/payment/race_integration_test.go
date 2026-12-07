package payment

import (
	"net/http"
	"slices"
	"sync"
	"testing"
)

// TestPaymentPayIPNRaceIntegration (14.2 test 30; 8.8 lock er kram order → payment): IPN, /pay retry ar auto-cancel
// ekshathe: deadlock ba 500 na; sheshe hoy paid + confirmed, noy cancelled + late_payment refund.
func TestPaymentPayIPNRaceIntegration(t *testing.T) {
	f := newPayFx(t)
	rice := f.variant("rice", 50000)
	for i := range 15 {
		token, id := f.online(rice)
		tran := f.tran(id)
		f.gateway(tran, tran)
		var wg sync.WaitGroup
		start := make(chan struct{})
		run := func(fn func()) {
			wg.Go(func() { <-start; fn() })
		}
		run(func() {
			if ok, err := f.ipn(tran, tran); !ok || err != nil {
				t.Errorf("%d ipn: %v %v", i, ok, err)
			}
		})
		run(func() {
			rec := f.do("POST", "a.com", "/api/orders/"+token+"/pay", "", "", nil)
			if rec.Code != http.StatusOK && rec.Code != http.StatusConflict {
				t.Errorf("%d pay: %d %s", i, rec.Code, rec.Body.String())
			}
		})
		run(func() {
			if err := f.autoCancel(id); err != nil {
				t.Errorf("%d auto-cancel: %v", i, err)
			}
		})
		close(start)
		wg.Wait()
		got := f.str(`SELECT concat_ws('|', o.status, o.payment_status,
			(SELECT count(*) FROM payments WHERE order_id = o.id AND status = 'succeeded'),
			coalesce((SELECT string_agg(kind, ',') FROM refunds WHERE order_id = o.id), '-'))
			FROM orders o WHERE o.id = $1`, id)
		if !slices.Contains([]string{"confirmed|paid|1|-", "cancelled|paid|1|late_payment"}, got) {
			t.Errorf("%d: %s", i, got)
		}
	}
}

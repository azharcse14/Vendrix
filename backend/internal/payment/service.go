package payment

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"sync"

	"vendrix/backend/internal/alert"
	"vendrix/backend/internal/db"
	"vendrix/backend/internal/order"
)

// Service: payment er niyom (8.9). Key, Env: shop er credential er jonno.
type Service struct {
	DB     *sql.DB
	Log    *slog.Logger
	Client *Client
	Key    []byte
	Env    string
	Alert  *alert.Webhook // nil hole shudhu log
	sent   sync.Map       // webhook e jawa alert er lekha
}

// alert (13.8): log protibar; webhook e ek process e ek payment er ek alert ekbar (return URL unauthenticated ar
// reconcile ekoi row barbar dekhe). Text e shudhu id (12.2).
func (s *Service) alert(ctx context.Context, p payment, what string, attrs ...any) {
	s.Log.WarnContext(ctx, "payment alert: "+what, append([]any{"shop_id", p.shopID, "order_id", p.orderID, "payment_id", p.id}, attrs...)...)
	text := fmt.Sprintf("payment alert: %s (shop %d, order %d, payment %d)", what, p.shopID, p.orderID, p.id)
	if _, sent := s.sent.LoadOrStore(text, true); !sent {
		s.Alert.Go(text)
	}
}

// Start (8.9 "Shuru"): tx e order lock + notun payment row, commit er por (kono lock chhara) Session call.
// Order payable na hole order.ErrInvalidTransition. Credential ba gateway fail e (nil, nil): row initiated thake,
// reconcile dhore.
func (s *Service) Start(ctx context.Context, shopID, orderID int64) (*string, error) {
	var req SessionRequest
	err := db.InTx(ctx, s.DB, func(tx *sql.Tx) error {
		amount, err := order.LockPayable(ctx, tx, shopID, orderID)
		if err != nil {
			return err
		}
		tranID := rand.Text() // random: order number shudhu shop er bhetore unique, IPN e eta diye shop chena hoy
		if err := newPayment(ctx, tx, shopID, orderID, amount, tranID); err != nil {
			return err
		}
		if req, err = sessionData(ctx, tx, shopID, orderID); err != nil {
			return err
		}
		req.TranID, req.Amount = tranID, amount
		return nil
	})
	if err != nil {
		return nil, err
	}
	cred, err := LoadCredential(ctx, s.DB, s.Key, shopID, s.Env)
	var url string
	if err == nil {
		url, err = s.Client.Session(ctx, cred, req)
	}
	if err != nil {
		s.Log.ErrorContext(ctx, "payment session", "shop_id", shopID, "order_id", orderID, "err", err)
		return nil, nil
	}
	return &url, nil
}

// Checkout (8.6 step 19, order.Guard.StartPayment): order hoye geche, tai kono bhul e checkout fail hoy na.
func (s *Service) Checkout(ctx context.Context, shopID, orderID int64) *string {
	url, err := s.Start(ctx, shopID, orderID)
	if err != nil {
		s.Log.ErrorContext(ctx, "checkout payment", "shop_id", shopID, "order_id", orderID, "err", err)
	}
	return url
}

// Validate (8.9 "Validation" 1–7): IPN, success return ar reconcile er ekoi function, idempotent. status, valID
// browser ba gateway er form theke, tai bisshash na: taka-r proman shudhu Validation API er uttor. true = ei call e
// payment succeeded holo. order.ErrNotFound = ochena tran_id (IPN 404); onno error = uttor ba apply holo na
// (IPN 500, abar ashbe); baki shob (false, nil) = 200.
func (s *Service) Validate(ctx context.Context, tranID, status, valID string) (bool, error) {
	p, err := paymentByTran(ctx, s.DB, tranID)
	if err != nil {
		s.Log.WarnContext(ctx, "payment validation: payment pawa gelo na", "err", err)
		return false, err
	}
	log := s.Log.With("shop_id", p.shopID, "order_id", p.orderID, "payment_id", p.id)
	if !valid(status) || valID == "" {
		log.InfoContext(ctx, "payment validation: form e VALID ba val_id nai", "status", fmt.Sprintf("%.40q", status))
		return false, nil
	}
	if p.status == "succeeded" {
		return false, nil
	}
	// gateway call kono tx ba row lock chhara (Q1)
	cred, err := LoadCredential(ctx, s.DB, s.Key, p.shopID, s.Env)
	if err != nil {
		return false, err
	}
	t, err := s.Client.Validate(ctx, cred, valID)
	if err != nil {
		return false, err
	}
	// INVALID ba onno tran_id e row bodlay na: return URL unauthenticated, na hole je keu failed korte parto (step 4)
	if !valid(string(t.Status)) {
		log.InfoContext(ctx, "payment validation: gateway VALID bole na", "status", fmt.Sprintf("%.40q", t.Status))
		return false, nil
	}
	if string(t.TranID) != tranID {
		s.alert(ctx, p, "tran_id mismatch")
		return false, nil
	}
	amount, ok := ParseAmount(string(t.Amount))
	currency, ok2 := ParseAmount(string(t.CurrencyAmount))
	match := ok && ok2 && amount == p.amount && currency == p.amount && t.Currency == "BDT" && t.CurrencyType == "BDT"
	if t.ValID == "" {
		t.ValID = text(valID)
	}
	raw, err := json.Marshal(t) // Transaction er field list-i whitelist
	if err != nil {
		return false, err
	}

	var applied bool
	var out order.PaymentOutcome
	err = db.InTx(ctx, s.DB, func(tx *sql.Tx) error {
		applied, out = false, ""
		// order → payment (8.8), tarpor status abar: onno IPN ei majhe apply kore thakte pare
		open, err := lockPayment(ctx, tx, p)
		if err != nil || !open {
			return err
		}
		if !match {
			return failPayment(ctx, tx, p, raw)
		}
		var risk sql.NullInt64
		if n, err := strconv.ParseInt(string(t.RiskLevel), 10, 16); err == nil {
			risk = sql.NullInt64{Int64: n, Valid: true}
		}
		store, ok := ParseAmount(string(t.StoreAmount))
		if err := succeedPayment(ctx, tx, p, t, risk, sql.NullInt64{Int64: store, Valid: ok}, raw); err != nil {
			return err
		}
		out, err = order.PaymentReceived(ctx, tx, p.shopID, p.orderID, p.id, p.amount, risk.Int64 == 1)
		applied = err == nil
		return err
	})
	if err != nil {
		return false, err
	}
	// alert commit er por (13.8; pathano M12)
	switch {
	case !match:
		s.alert(ctx, p, "amount mismatch", "amount", fmt.Sprintf("%.20q", t.Amount),
			"currency", fmt.Sprintf("%.10q", t.Currency), "chai", p.amount)
	case applied && out != order.PaymentPaid:
		s.alert(ctx, p, string(out), "amount", p.amount)
	}
	return applied, nil
}

// valid: gateway er shofol status.
func valid(status string) bool { return status == "VALID" || status == "VALIDATED" }

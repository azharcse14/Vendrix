package payment

import (
	"context"
	"crypto/rand"
	"database/sql"
	"log/slog"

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

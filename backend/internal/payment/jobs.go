package payment

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"vendrix/backend/internal/db"
	"vendrix/backend/internal/jobs"
	"vendrix/backend/internal/order"
)

// 8.9 "Reconcile": ek run e koyta payment, ar koto porjonto notun ta dhora (job er shima 1 minute, ek payment e
// duita 10 second er call).
const (
	reconcileBatch  = 20
	reconcileBudget = 40 * time.Second
)

// ScheduleReconcile (jobs.Worker.Recurring): 10 minute e ekta payment.reconcile, shob shop er (platform job).
func ScheduleReconcile(ctx context.Context, d *sql.DB) error {
	slot := time.Now().UTC().Truncate(10 * time.Minute)
	return jobs.Enqueue(ctx, d, jobs.New{Kind: "payment.reconcile", RunAt: slot,
		DedupeKey: "payment.reconcile:" + slot.Format(time.RFC3339)})
}

// JobHandlers (8.17): worker e register (cmd/api).
func (s *Service) JobHandlers() map[string]jobs.Handler {
	return map[string]jobs.Handler{"payment.reconcile": s.reconcile, "order.auto_cancel_unpaid": s.autoCancel}
}

// reconcile: IPN ar return na ashleo taka dhora. Success na hole porer dhap; call fail e 1 ghonta por.
func (s *Service) reconcile(ctx context.Context, _ jobs.Job) error {
	due, err := duePayments(ctx, s.DB, reconcileBatch)
	if err != nil {
		return err
	}
	start := time.Now()
	for _, p := range due {
		if time.Since(start) > reconcileBudget {
			break
		}
		paid, err := s.check(ctx, p.payment, p.tranID)
		if err != nil {
			s.Log.ErrorContext(ctx, "payment reconcile", "shop_id", p.shopID, "payment_id", p.id, "err", err)
		}
		if !paid && p.stale {
			s.alert(ctx, p.payment, "30 minute er purono initiated")
		}
		if err := reschedule(ctx, s.DB, p.payment, err != nil); err != nil {
			return err
		}
	}
	return nil
}

// check: Transaction Query; VALID attempt er val_id diye IPN er ekoi validation. true = ei call e paid (mane IPN
// ashe ni).
func (s *Service) check(ctx context.Context, p payment, tranID string) (bool, error) {
	cred, err := LoadCredential(ctx, s.DB, s.Key, p.shopID, s.Env)
	if err != nil {
		return false, err
	}
	attempts, err := s.Client.Query(ctx, cred, tranID)
	if err != nil {
		return false, err
	}
	for _, t := range attempts {
		if !valid(string(t.Status)) || t.ValID == "" {
			continue
		}
		paid, err := s.Validate(ctx, tranID, string(t.Status), string(t.ValID))
		if paid {
			s.alert(ctx, p, "IPN chhara reconcile e paid")
		}
		if paid || err != nil {
			return paid, err
		}
	}
	return false, nil
}

// autoCancel (order.auto_cancel_unpaid, 8.9 "Unpaid auto-cancel"): age shob payment ekbar reconcile. Call fail e retry;
// 2 ghontar purono order fail holeo cancel (stock atke na, pore taka ele late_payment).
func (s *Service) autoCancel(ctx context.Context, j jobs.Job) error {
	var in struct {
		OrderID int64 `json:"order_id"`
	}
	if err := json.Unmarshal(j.Payload, &in); err != nil {
		return err
	}
	old, payments, err := unpaidPayments(ctx, s.DB, j.ShopID, in.OrderID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // paid, confirm ba cancel hoye geche
	}
	if err != nil {
		return err
	}
	// call er shima job er 1 minute er kom, jate dhima gateway te-o niche-r cancel er shomoy thake
	calls, stop := context.WithTimeout(ctx, 45*time.Second)
	defer stop()
	var failed error
	for _, p := range payments {
		_, err := s.check(calls, p.payment, p.tranID)
		failed = errors.Join(failed, err)
	}
	if failed != nil && !old {
		return fmt.Errorf("order %d: auto-cancel er age reconcile: %w", in.OrderID, failed)
	}
	return db.InTx(ctx, s.DB, func(tx *sql.Tx) error {
		return order.CancelUnpaid(ctx, tx, j.ShopID, in.OrderID)
	})
}

package privacy

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"vendrix/backend/internal/audit"
	"vendrix/backend/internal/db"
	"vendrix/backend/internal/httpx"
)

var errTransition = errors.New("privacy: status bodol cholbe na") // 409 invalid_transition

// request (11.10 item 3): ek kind e ekta pending. User row lock, tai parallel POST e o ek row.
func request(ctx context.Context, d *sql.DB, shopID, userID int64, kind string) (row json.RawMessage, created bool, err error) {
	err = db.InTx(ctx, d, func(tx *sql.Tx) error {
		phone, err := lockUser(ctx, tx, shopID, userID)
		if err != nil {
			return err
		}
		row, err = pending(ctx, tx, shopID, userID, kind)
		created = errors.Is(err, sql.ErrNoRows)
		if created {
			row, err = insert(ctx, tx, shopID, userID, phone, kind)
		}
		return err
	})
	return row, created, err
}

// decide (11.10 item 3): shudhu pending theke, ekbar. Lock er kram shob shomoy user → request (request() o
// user dhore), nahole duita admin er kaj deadlock.
func decide(ctx context.Context, d *sql.DB, st httpx.Staff, id int64, to, reason string) (row json.RawMessage, err error) {
	err = db.InTx(ctx, d, func(tx *sql.Tx) error {
		userID, err := requestUser(ctx, tx, st.ShopID, id)
		if err != nil {
			return err
		}
		phone, err := lockUser(ctx, tx, st.ShopID, userID)
		gone := errors.Is(err, sql.ErrNoRows) // age-i delete hoye geche
		if err != nil && !gone {
			return err
		}
		kind, status, err := lockRequest(ctx, tx, st.ShopID, id)
		if err != nil {
			return err
		}
		if status != "pending" || (gone && to == "done") {
			return errTransition
		}
		// age finish: anonymize user er baki pending request rejected kore, eta-ke na
		if err := finish(ctx, tx, st.ShopID, id, to); err != nil {
			return err
		}
		if kind == "delete" && to == "done" {
			if err := anonymize(ctx, tx, st.ShopID, userID, phone); err != nil {
				return err
			}
		}
		action := "privacy.done"
		if to == "rejected" {
			action = "privacy.reject"
		}
		// phone ba naam audit e na (12.2); karon shudhu ekhanei thake
		after, err := json.Marshal(struct {
			Kind   string `json:"kind"`
			Reason string `json:"reason,omitempty"`
		}{kind, reason})
		if err != nil {
			return err
		}
		if err := audit.Log(ctx, tx, audit.Entry{ShopID: st.ShopID, StaffID: st.ID, Action: action,
			EntityType: "privacy_request", EntityID: id, After: after, IP: httpx.IP(ctx)}); err != nil {
			return err
		}
		items, _, err := adminRows(ctx, tx, st.ShopID, id, "", 1, 0)
		if err == nil {
			row = items[0] // upore lock kora row
		}
		return err
	})
	return row, err
}

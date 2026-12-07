package complaint

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"vendrix/backend/internal/audit"
	"vendrix/backend/internal/db"
	"vendrix/backend/internal/httpx"
)

var errTransition = errors.New("complaint: status bodol cholbe na") // 409 invalid_transition

// canMove (11.10 item 2): open → in_progress → resolved, open → resolved; reopen ba ekoi status na.
func canMove(from, to string) bool {
	return from == "open" && to != "open" || from == "in_progress" && to == "resolved"
}

// setStatus: row FOR UPDATE → niyom → update → audit, ek tx e. due_at bodlay na.
func setStatus(ctx context.Context, d *sql.DB, st httpx.Staff, id int64, to string, resolution any) (row json.RawMessage, err error) {
	err = db.InTx(ctx, d, func(tx *sql.Tx) error {
		from, err := lock(ctx, tx, st.ShopID, id)
		if err != nil {
			return err
		}
		if !canMove(from, to) {
			return errTransition
		}
		if err := update(ctx, tx, st.ShopID, id, to, resolution); err != nil {
			return err
		}
		// shudhu status; naam, phone, message, resolution audit e na (11.10 item 2)
		if err := audit.Log(ctx, tx, audit.Entry{ShopID: st.ShopID, StaffID: st.ID, Action: "complaint.update", EntityType: "complaint",
			EntityID: id, Before: statusJSON(from), After: statusJSON(to), IP: httpx.IP(ctx)}); err != nil {
			return err
		}
		items, _, err := rows(ctx, tx, st.ShopID, id, "", 1, 0)
		if err == nil {
			row = items[0] // upore lock kora row
		}
		return err
	})
	return row, err
}

// statusJSON: s validStatus ba DB er CHECK er man, tai escape lage na.
func statusJSON(s string) json.RawMessage { return json.RawMessage(`{"status":"` + s + `"}`) }

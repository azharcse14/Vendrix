package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"vendrix/backend/internal/audit"
	"vendrix/backend/internal/db"
	"vendrix/backend/internal/inventory"
)

// Admin er settings er niyom (7.7, 11.8 item 1, 2). by e ShopID, StaffID (session theke) ar IP; baki field
// ekhane bhora hoy.

// errConflict: client er updated_at row er sathe mile na (onno keu bodleche).
var errConflict = errors.New("settings_conflict")

// invalidSettings: ValidateSettings er fields.
type invalidSettings map[string]string

func (invalidSettings) Error() string { return "validation_failed" }

// stamp: updated_at er opaque string (RFC 3339, microsecond); client hubohu ferot dey.
func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000Z07:00") }

// writeTx: row lock → updated_at milano → fn → audit, ek transaction e.
func writeTx(ctx context.Context, d *sql.DB, by audit.Entry, updatedAt string,
	fn func(tx *sql.Tx, cur settingsRow) (before, after map[string]any, err error)) error {
	return db.InTx(ctx, d, func(tx *sql.Tx) error {
		cur, err := lockSettings(ctx, tx, by.ShopID)
		if err != nil {
			return err
		}
		if stamp(cur.updatedAt) != updatedAt {
			return errConflict
		}
		before, after, err := fn(tx, cur)
		if err != nil {
			return err
		}
		e := by
		e.EntityType, e.EntityID = "settings", by.ShopID
		if before != nil {
			if e.Before, err = json.Marshal(before); err != nil {
				return err
			}
		}
		if e.After, err = json.Marshal(after); err != nil {
			return err
		}
		return audit.Log(ctx, tx, e)
	})
}

type draftResult struct {
	Draft     json.RawMessage   `json:"draft"`
	UpdatedAt string            `json:"updated_at"`
	Warnings  []ContrastWarning `json:"warnings"`
}

// saveDraft: puro document; normalize kora ta save, kom contrast e shudhu warning (9.3).
func saveDraft(ctx context.Context, d *sql.DB, by audit.Entry, raw []byte, updatedAt string) (draftResult, error) {
	draft, fields := ValidateSettings(by.ShopID, raw)
	if fields != nil {
		return draftResult{}, invalidSettings(fields)
	}
	var doc struct {
		Theme themeBlock `json:"theme"`
	}
	if err := json.Unmarshal(draft, &doc); err != nil {
		return draftResult{}, err
	}
	res := draftResult{Draft: draft, Warnings: ContrastWarnings(doc.Theme.Colors)}
	by.Action = "settings.draft"
	err := writeTx(ctx, d, by, updatedAt, func(tx *sql.Tx, cur settingsRow) (map[string]any, map[string]any, error) {
		changed, err := changedBlocks(ctx, tx, cur.draft, draft)
		if err != nil {
			return nil, nil, err
		}
		at, err := updateDraft(ctx, tx, by.ShopID, by.StaffID, draft)
		res.UpdatedAt = stamp(at)
		return nil, map[string]any{"changed": changed}, err
	})
	return res, err
}

type publishResult struct {
	Version   int    `json:"version"`
	UpdatedAt string `json:"updated_at"`
}

// publish: draft → published.
func publish(ctx context.Context, d *sql.DB, by audit.Entry, updatedAt string) (publishResult, error) {
	by.Action = "settings.publish"
	return goLive(ctx, d, by, updatedAt, nil, func(_ *sql.Tx, cur settingsRow) ([]byte, error) { return cur.draft, nil })
}

// rollback: history er ek version er data → published ar draft (draft muche jay). Na thaka ba onno shop er
// version e sql.ErrNoRows.
func rollback(ctx context.Context, d *sql.DB, by audit.Entry, version int, updatedAt string) (publishResult, error) {
	by.Action = "settings.rollback"
	return goLive(ctx, d, by, updatedAt, map[string]any{"restored_version": version},
		func(tx *sql.Tx, _ settingsRow) ([]byte, error) { return historyData(ctx, tx, by.ShopID, version) })
}

// goLive: publish ar rollback er ek-i kaj: source er data abar validate, ager published history te, version + 1;
// batch_expiry off theke on hole oi tx e batch reconcile (11.8 item 5).
func goLive(ctx context.Context, d *sql.DB, by audit.Entry, updatedAt string, extra map[string]any,
	source func(*sql.Tx, settingsRow) ([]byte, error)) (publishResult, error) {
	var res publishResult
	err := writeTx(ctx, d, by, updatedAt, func(tx *sql.Tx, cur settingsRow) (map[string]any, map[string]any, error) {
		raw, err := source(tx, cur)
		if err != nil {
			return nil, nil, err
		}
		data, fields := ValidateSettings(by.ShopID, raw)
		if fields != nil {
			return nil, nil, invalidSettings(fields)
		}
		changed, err := changedBlocks(ctx, tx, cur.published, data)
		if err != nil {
			return nil, nil, err
		}
		if err := insertHistory(ctx, tx, by.ShopID, by.StaffID, cur.version, cur.published); err != nil {
			return nil, nil, err
		}
		wasOn, err := inventory.BatchExpiry(ctx, tx, by.ShopID)
		if err != nil {
			return nil, nil, err
		}
		version, at, err := updatePublished(ctx, tx, by.ShopID, by.StaffID, data)
		if err != nil {
			return nil, nil, err
		}
		isOn, err := inventory.BatchExpiry(ctx, tx, by.ShopID)
		if err != nil {
			return nil, nil, err
		}
		res = publishResult{Version: version, UpdatedAt: stamp(at)}
		after := map[string]any{"version": version, "changed": changed}
		for k, v := range extra {
			after[k] = v
		}
		if !wasOn && isOn {
			reduced, err := inventory.Reconcile(ctx, tx, by.ShopID)
			if err != nil {
				return nil, nil, err
			}
			if len(reduced) > 0 {
				after["batch_reduced"] = reduced
			}
		}
		return map[string]any{"version": cur.version}, after, nil
	})
	return res, err
}

package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"vendrix/backend/internal/audit"
	"vendrix/backend/internal/db"
	"vendrix/backend/internal/inventory"
	"vendrix/backend/internal/notify"
)

// Admin er settings ar translation er niyom (7.7, 11.8 item 1, 2, 8). by e ShopID, StaffID (session theke) ar IP; baki field
// ekhane bhora hoy.

// errConflict: client er updated_at row er sathe mile na (onno keu bodleche).
var errConflict = errors.New("settings_conflict")

// invalidSettings: 400 er fields (ValidateSettings, translation).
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
		var doc struct {
			Checkout checkoutBlock `json:"checkout"`
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil, nil, err
		}
		if slices.Contains(doc.Checkout.PaymentMethods, "sslcommerz") { // 8.9: credential chhara online chalu na
			ok, err := hasCredential(ctx, tx, by.ShopID, "sslcommerz")
			if err != nil {
				return nil, nil, err
			}
			if !ok {
				return nil, nil, invalidSettings{"checkout.payment_methods": "invalid"}
			}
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

// translationKeyRE (11.8 item 8): "bhag.jinish"; UI key shared e, Go jachai kore na (9.8).
var translationKeyRE = regexp.MustCompile(`^[a-z0-9_]+(\.[a-z0-9_]+)+$`)

// translationTarget: path er locale ar key; admin.* admin app er nijer lekha, sms.* shudhu Go er jana key.
func translationTarget(locale, key string) error {
	_, sms := notify.SMSDefaults("bn")[key]
	switch {
	case !knownLocale(locale):
		return invalidSettings{"locale": "invalid"}
	case len(key) > 100 || !translationKeyRE.MatchString(key) || strings.HasPrefix(key, "admin.") ||
		strings.HasPrefix(key, "sms.") && !sms:
		return invalidSettings{"key": "invalid"}
	}
	return nil
}

// setTranslation: trim, 1–1000 rune, newline chhara control character na; sms.* e 8.16 er niyom o.
func setTranslation(ctx context.Context, d *sql.DB, by audit.Entry, locale, key, value string) error {
	if err := translationTarget(locale, key); err != nil {
		return err
	}
	value = strings.TrimSpace(value)
	switch {
	case value == "":
		return invalidSettings{"value": "required"}
	case utf8.RuneCountInString(value) > 1000:
		return invalidSettings{"value": "too_long"}
	case strings.ContainsFunc(value, func(r rune) bool { return r != '\n' && unicode.IsControl(r) }):
		return invalidSettings{"value": "invalid"}
	}
	by.Action = "translation.set"
	return writeTranslation(ctx, d, by, locale, key, &value)
}

func deleteTranslation(ctx context.Context, d *sql.DB, by audit.Entry, locale, key string) error {
	if err := translationTarget(locale, key); err != nil {
		return err
	}
	by.Action = "translation.delete"
	return writeTranslation(ctx, d, by, locale, key, nil)
}

// writeTranslation: ek tx e settings row lock → upsert ba delete (value nil) → version + 1 (website er cache, 3.5
// item 6; updated_at na, 11.8 item 1) → audit (v1.57). Na thaka row delete e kichu na.
func writeTranslation(ctx context.Context, d *sql.DB, by audit.Entry, locale, key string, value *string) error {
	return db.InTx(ctx, d, func(tx *sql.Tx) error {
		// lock age: purono lekha ar audit er majhe onno write dhukbe na
		if _, err := lockSettings(ctx, tx, by.ShopID); err != nil {
			return err
		}
		if value != nil && strings.HasPrefix(key, "sms.") {
			shop, err := shopName(ctx, tx, by.ShopID, locale)
			if err != nil {
				return err
			}
			if code := notify.CheckSMS(key, locale, *value, shop); code != "" {
				return invalidSettings{"value": code}
			}
		}
		old, err := translation(ctx, tx, by.ShopID, locale, key)
		if err != nil || old == nil && value == nil {
			return err
		}
		if value == nil {
			err = removeTranslation(ctx, tx, by.ShopID, locale, key)
		} else {
			err = upsertTranslation(ctx, tx, by.ShopID, locale, key, *value)
		}
		if err != nil {
			return err
		}
		if err := bumpVersion(ctx, tx, by.ShopID); err != nil {
			return err
		}
		by.EntityType, by.NoEntity = "translation", true
		if by.Before, err = translationJSON(locale, key, old); err != nil {
			return err
		}
		if by.After, err = translationJSON(locale, key, value); err != nil {
			return err
		}
		return audit.Log(ctx, tx, by)
	})
}

// translationJSON: audit er before/after; lekha na thakle NULL.
func translationJSON(locale, key string, value *string) (json.RawMessage, error) {
	if value == nil {
		return nil, nil
	}
	return json.Marshal(map[string]string{"locale": locale, "key": key, "value": *value})
}

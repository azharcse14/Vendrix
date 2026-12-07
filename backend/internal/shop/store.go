package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"vendrix/backend/internal/jobs"
)

// publishedSettings: shop er published settings ar version.
func publishedSettings(ctx context.Context, d *sql.DB, shopID int64) (published []byte, version int, err error) {
	err = d.QueryRowContext(ctx, `SELECT published, version FROM shop_settings WHERE shop_id = $1`, shopID).
		Scan(&published, &version)
	return published, version, err
}

// translations: shop er ek locale er admin override (9.8).
func translations(ctx context.Context, d *sql.DB, shopID int64, locale string) (map[string]string, error) {
	rows, err := d.QueryContext(ctx, `SELECT key, value FROM translations WHERE shop_id = $1 AND locale = $2`, shopID, locale)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// translation: ekta override; na thakle nil.
func translation(ctx context.Context, tx *sql.Tx, shopID int64, locale, key string) (*string, error) {
	var v string
	err := tx.QueryRowContext(ctx, `SELECT value FROM translations WHERE shop_id = $1 AND locale = $2 AND key = $3`,
		shopID, locale, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func upsertTranslation(ctx context.Context, tx *sql.Tx, shopID int64, locale, key, value string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO translations (shop_id, locale, key, value) VALUES ($1, $2, $3, $4)
		ON CONFLICT (shop_id, locale, key) DO UPDATE SET value = EXCLUDED.value`, shopID, locale, key, value)
	return err
}

func removeTranslation(ctx context.Context, tx *sql.Tx, shopID int64, locale, key string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM translations WHERE shop_id = $1 AND locale = $2 AND key = $3`, shopID, locale, key)
	return err
}

// bumpVersion: shudhu version; updated_at draft er conflict er jonno, translation e bodlay na.
func bumpVersion(ctx context.Context, tx *sql.Tx, shopID int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE shop_settings SET version = version + 1 WHERE shop_id = $1`, shopID)
	return err
}

// shopName: SMS er {shop} (locale e, khali hole bn).
func shopName(ctx context.Context, tx *sql.Tx, shopID int64, locale string) (name string, err error) {
	err = tx.QueryRowContext(ctx, `SELECT coalesce(nullif(name ->> $2, ''), name ->> 'bn') FROM shops WHERE id = $1`,
		shopID, locale).Scan(&name)
	return name, err
}

func primaryDomain(ctx context.Context, d *sql.DB, shopID int64) (domain string, err error) {
	err = d.QueryRowContext(ctx, `SELECT domain FROM shop_domains WHERE shop_id = $1 AND is_primary`, shopID).Scan(&domain)
	return domain, err
}

// draftForStaff: draft shudhu staff ekhono active owner/admin hole (preview, 11.8 item 3).
func draftForStaff(ctx context.Context, d *sql.DB, shopID, staffID int64) (draft []byte, err error) {
	err = d.QueryRowContext(ctx, `SELECT ss.draft FROM shop_settings ss JOIN staff s ON s.shop_id = ss.shop_id
		WHERE ss.shop_id = $1 AND s.id = $2 AND s.is_active AND s.role IN ('owner', 'admin')`, shopID, staffID).Scan(&draft)
	return draft, err
}

type settingsRow struct {
	draft, published json.RawMessage
	version          int
	updatedAt        time.Time
}

func readSettings(ctx context.Context, d *sql.DB, shopID int64) (s settingsRow, err error) {
	err = d.QueryRowContext(ctx, `SELECT draft, published, version, updated_at FROM shop_settings WHERE shop_id = $1`, shopID).
		Scan(&s.draft, &s.published, &s.version, &s.updatedAt)
	return s, err
}

// lockSettings: admin er protiti write ei row lock diye shuru (11.8 item 1).
func lockSettings(ctx context.Context, tx *sql.Tx, shopID int64) (s settingsRow, err error) {
	err = tx.QueryRowContext(ctx, `SELECT draft, published, version, updated_at FROM shop_settings WHERE shop_id = $1 FOR UPDATE`, shopID).
		Scan(&s.draft, &s.published, &s.version, &s.updatedAt)
	return s, err
}

// updated_at e clock_timestamp: now() tx er shuru, lock e opekkha kora tx purono shomoy likhto.
func updateDraft(ctx context.Context, tx *sql.Tx, shopID, staffID int64, draft []byte) (updatedAt time.Time, err error) {
	err = tx.QueryRowContext(ctx, `UPDATE shop_settings SET draft = $3, updated_by = $2, updated_at = clock_timestamp()
		WHERE shop_id = $1 RETURNING updated_at`, shopID, staffID, string(draft)).Scan(&updatedAt)
	return updatedAt, err
}

// updatePublished: data published ar draft duitate, version + 1; shops.name o (SMS er {shop}, 11.8 item 2).
func updatePublished(ctx context.Context, tx *sql.Tx, shopID, staffID int64, data []byte) (version int, updatedAt time.Time, err error) {
	err = tx.QueryRowContext(ctx, `UPDATE shop_settings SET draft = $3, published = $3, version = version + 1, updated_by = $2,
		updated_at = clock_timestamp() WHERE shop_id = $1 RETURNING version, updated_at`, shopID, staffID, string(data)).Scan(&version, &updatedAt)
	if err != nil {
		return 0, updatedAt, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE shops SET name = $2::jsonb -> 'branding' -> 'name' WHERE id = $1`, shopID, string(data))
	return version, updatedAt, err
}

// changedBlocks: je top-level block alada, naam sajano; null key ar na thaka key ek (11.8 item 2).
func changedBlocks(ctx context.Context, tx *sql.Tx, before, after []byte) (names json.RawMessage, err error) {
	err = tx.QueryRowContext(ctx, `SELECT coalesce(jsonb_agg(k ORDER BY k), '[]') FROM jsonb_object_keys($1::jsonb || $2::jsonb) k
		WHERE jsonb_strip_nulls($1::jsonb) -> k IS DISTINCT FROM jsonb_strip_nulls($2::jsonb) -> k`,
		string(before), string(after)).Scan(&names)
	return names, err
}

// insertHistory: bodle jaoa published, tar version shoho; created_by/created_at = ke ar kokhon bodlalo.
func insertHistory(ctx context.Context, tx *sql.Tx, shopID, staffID int64, version int, data []byte) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO settings_history (shop_id, version, data, created_by) VALUES ($1, $2, $3, $4)`,
		shopID, version, string(data), staffID)
	return err
}

// $2::bigint: int4 er beshi version o "nai" (404), encode error na.
func historyData(ctx context.Context, tx *sql.Tx, shopID int64, version int) (data []byte, err error) {
	err = tx.QueryRowContext(ctx, `SELECT data FROM settings_history WHERE shop_id = $1 AND version = $2::bigint`, shopID, version).Scan(&data)
	return data, err
}

type historyItem struct {
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	StaffName *string   `json:"staff_name"`
}

// history: shesh 50, notun age (7.7).
func history(ctx context.Context, d *sql.DB, shopID int64) ([]historyItem, error) {
	rows, err := d.QueryContext(ctx, `SELECT h.version, h.created_at, s.name FROM settings_history h
		LEFT JOIN staff s ON s.shop_id = h.shop_id AND s.id = h.created_by
		WHERE h.shop_id = $1 ORDER BY h.version DESC LIMIT 50`, shopID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []historyItem{}
	for rows.Next() {
		var it historyItem
		if err := rows.Scan(&it.Version, &it.CreatedAt, &it.StaffName); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func shopIDBySlug(ctx context.Context, d *sql.DB, slug string) (id int64, err error) {
	err = d.QueryRowContext(ctx, `SELECT id FROM shops WHERE slug = $1`, slug).Scan(&id)
	return id, err
}

func upsertCredential(ctx context.Context, e jobs.Execer, shopID int64, provider string, ct, nonce []byte, version int) error {
	_, err := e.ExecContext(ctx, `INSERT INTO shop_credentials (shop_id, provider, secret_enc, nonce, key_version)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (shop_id, provider) DO UPDATE
		SET secret_enc = EXCLUDED.secret_enc, nonce = EXCLUDED.nonce, key_version = EXCLUDED.key_version, updated_at = now()`,
		shopID, provider, ct, nonce, version)
	return err
}

func credentialRow(ctx context.Context, d *sql.DB, shopID int64, provider string) (ct, nonce []byte, version int, err error) {
	err = d.QueryRowContext(ctx, `SELECT secret_enc, nonce, key_version FROM shop_credentials WHERE shop_id = $1 AND provider = $2`,
		shopID, provider).Scan(&ct, &nonce, &version)
	return ct, nonce, version, err
}

type credentialItem struct {
	Provider  string `json:"provider"`
	UpdatedAt string `json:"updated_at"`
}

// credentialList: secret column pora-i hoy na.
func credentialList(ctx context.Context, d *sql.DB, shopID int64) ([]credentialItem, error) {
	rows, err := d.QueryContext(ctx, `SELECT provider, updated_at FROM shop_credentials WHERE shop_id = $1 ORDER BY provider`, shopID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []credentialItem{}
	for rows.Next() {
		var it credentialItem
		var at time.Time
		if err := rows.Scan(&it.Provider, &at); err != nil {
			return nil, err
		}
		it.UpdatedAt = stamp(at)
		out = append(out, it)
	}
	return out, rows.Err()
}

func hasCredential(ctx context.Context, tx *sql.Tx, shopID int64, provider string) (ok bool, err error) {
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM shop_credentials WHERE shop_id = $1 AND provider = $2)`,
		shopID, provider).Scan(&ok)
	return ok, err
}

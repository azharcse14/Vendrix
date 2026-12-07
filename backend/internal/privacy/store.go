package privacy

import (
	"context"
	"database/sql"
	"encoding/json"
)

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// lockUser: FOR UPDATE order/session/address er FK lock o atkay, tai anonymize er moddhe notun kichu jora hoy
// na. Delete kora user ErrNoRows.
func lockUser(ctx context.Context, tx *sql.Tx, shopID, userID int64) (phone string, err error) {
	err = tx.QueryRowContext(ctx, `SELECT phone FROM users WHERE shop_id = $1 AND id = $2 AND deleted_at IS NULL FOR UPDATE`,
		shopID, userID).Scan(&phone)
	return phone, err
}

func pending(ctx context.Context, tx *sql.Tx, shopID, userID int64, kind string) (row json.RawMessage, err error) {
	err = tx.QueryRowContext(ctx, `SELECT jsonb_build_object('kind', kind, 'status', status, 'created_at', created_at, 'done_at', done_at)
		FROM privacy_requests WHERE shop_id = $1 AND user_id = $2 AND kind = $3 AND status = 'pending' LIMIT 1`,
		shopID, userID, kind).Scan(&row)
	return row, err
}

func insert(ctx context.Context, tx *sql.Tx, shopID, userID int64, phone, kind string) (row json.RawMessage, err error) {
	err = tx.QueryRowContext(ctx, `INSERT INTO privacy_requests (shop_id, user_id, phone, kind) VALUES ($1, $2, $3, $4)
		RETURNING jsonb_build_object('kind', kind, 'status', status, 'created_at', created_at, 'done_at', done_at)`,
		shopID, userID, phone, kind).Scan(&row)
	return row, err
}

// userRequests (7.3): nijer, notun age, max 20.
func userRequests(ctx context.Context, d *sql.DB, shopID, userID int64) ([]json.RawMessage, error) {
	r, err := d.QueryContext(ctx, `SELECT jsonb_build_object('kind', kind, 'status', status, 'created_at', created_at, 'done_at', done_at)
		FROM privacy_requests WHERE shop_id = $1 AND user_id = $2 ORDER BY created_at DESC, id DESC LIMIT 20`, shopID, userID)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out := []json.RawMessage{}
	for r.Next() {
		var v json.RawMessage
		if err := r.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, r.Err()
}

// adminRows (7.7): pending age (purono age), tarpor shesh howa (notun age). id 0 ar status "" = filter na.
func adminRows(ctx context.Context, q querier, shopID, id int64, status string, limit, offset int) ([]json.RawMessage, int64, error) {
	r, err := q.QueryContext(ctx, `SELECT jsonb_build_object('id', id, 'user_id', user_id, 'phone', phone, 'kind', kind,
			'status', status, 'created_at', created_at, 'done_at', done_at), count(*) OVER ()
		FROM privacy_requests
		WHERE shop_id = $1 AND ($2::bigint = 0 OR id = $2) AND ($3::text = '' OR status = $3)
		ORDER BY status <> 'pending', CASE WHEN status = 'pending' THEN created_at END, done_at DESC, id
		LIMIT $4 OFFSET $5`, shopID, id, status, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer r.Close()
	var out []json.RawMessage
	var total int64
	for r.Next() {
		var v json.RawMessage
		if err := r.Scan(&v, &total); err != nil {
			return nil, 0, err
		}
		out = append(out, v)
	}
	return out, total, r.Err()
}

func requestUser(ctx context.Context, tx *sql.Tx, shopID, id int64) (userID int64, err error) {
	err = tx.QueryRowContext(ctx, `SELECT coalesce(user_id, 0) FROM privacy_requests WHERE shop_id = $1 AND id = $2`,
		shopID, id).Scan(&userID)
	return userID, err
}

func lockRequest(ctx context.Context, tx *sql.Tx, shopID, id int64) (kind, status string, err error) {
	err = tx.QueryRowContext(ctx, `SELECT kind, status FROM privacy_requests WHERE shop_id = $1 AND id = $2 FOR UPDATE`,
		shopID, id).Scan(&kind, &status)
	return kind, status, err
}

func finish(ctx context.Context, tx *sql.Tx, shopID, id int64, status string) error {
	_, err := tx.ExecContext(ctx, `UPDATE privacy_requests SET status = $3, done_at = now() WHERE shop_id = $1 AND id = $2`,
		shopID, id, status)
	return err
}

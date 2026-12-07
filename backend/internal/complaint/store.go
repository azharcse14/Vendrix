package complaint

import (
	"context"
	"database/sql"
	"encoding/json"
)

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// insert: number + phone (customer ba recipient) mille order_id, na hole chupchap NULL (11.10 item 2); khali
// number e kono order mile na. status ar due_at (72 ghonta) DB er default.
func insert(ctx context.Context, d *sql.DB, shopID int64, name, phone, message, number string) error {
	_, err := d.ExecContext(ctx, `INSERT INTO complaints (shop_id, order_id, name, phone, message)
		VALUES ($1, (SELECT id FROM orders WHERE shop_id = $1 AND order_number = $5 AND (customer_phone = $3 OR recipient_phone = $3)),
			$2, $3, $4)`, shopID, name, phone, message, number)
	return err
}

// rows (7.7): shesh na howa age (due_at), tarpor resolved (notun age). id 0 ar status "" = filter na.
func rows(ctx context.Context, q querier, shopID, id int64, status string, limit, offset int) ([]json.RawMessage, int64, error) {
	r, err := q.QueryContext(ctx, `SELECT jsonb_build_object('id', c.id, 'order_id', c.order_id, 'order_number', o.order_number,
			'name', c.name, 'phone', c.phone, 'message', c.message, 'status', c.status, 'resolution', c.resolution,
			'due_at', c.due_at, 'created_at', c.created_at, 'resolved_at', c.resolved_at), count(*) OVER ()
		FROM complaints c LEFT JOIN orders o ON o.shop_id = c.shop_id AND o.id = c.order_id
		WHERE c.shop_id = $1 AND ($2::bigint = 0 OR c.id = $2) AND ($3::text = '' OR c.status = $3)
		ORDER BY c.status = 'resolved', CASE WHEN c.status <> 'resolved' THEN c.due_at END, c.resolved_at DESC, c.id DESC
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

func lock(ctx context.Context, tx *sql.Tx, shopID, id int64) (status string, err error) {
	err = tx.QueryRowContext(ctx, `SELECT status FROM complaints WHERE shop_id = $1 AND id = $2 FOR UPDATE`, shopID, id).Scan(&status)
	return status, err
}

func update(ctx context.Context, tx *sql.Tx, shopID, id int64, status string, resolution any) error {
	_, err := tx.ExecContext(ctx, `UPDATE complaints SET status = $3, resolution = $4,
		resolved_at = CASE WHEN $3 = 'resolved' THEN now() END WHERE shop_id = $1 AND id = $2`, shopID, id, status, resolution)
	return err
}

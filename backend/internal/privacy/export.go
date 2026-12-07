package privacy

import (
	"context"
	"database/sql"
	"encoding/json"
)

// exportData (11.10 item 4): customer er nijer data, protiti field hate lekha allow-list (SELECT * ba
// to_jsonb(row) na), jate pore notun column (cost, risk, staff note, gateway id) nije theke file e na dhoke.
// Ek statement, tai ek snapshot. `done` export request 7 din er moddhe na thakle ErrNoRows.
// Order: user er, ar oi phone er ekhono jora-na-hoya guest order. Complaint: oi phone er.
func exportData(ctx context.Context, d *sql.DB, shopID, userID int64) (out json.RawMessage, err error) {
	err = d.QueryRowContext(ctx, `
	WITH me AS (
		SELECT u.id, u.phone, u.name, u.email, u.locale, u.created_at FROM users u
		WHERE u.shop_id = $1 AND u.id = $2 AND u.deleted_at IS NULL
		  AND EXISTS (SELECT 1 FROM privacy_requests r WHERE r.shop_id = $1 AND r.user_id = $2 AND r.kind = 'export'
			AND r.status = 'done' AND r.done_at > now() - interval '7 days')
	), mine AS (
		SELECT o.id FROM orders o, me
		WHERE o.shop_id = $1 AND (o.user_id = me.id OR (o.user_id IS NULL AND o.customer_phone = me.phone))
	)
	SELECT jsonb_build_object(
		'exported_at', now(),
		'profile', jsonb_build_object('phone', me.phone, 'name', me.name, 'email', me.email, 'locale', me.locale,
			'created_at', me.created_at),
		'addresses', coalesce((SELECT jsonb_agg(jsonb_build_object('label', a.label, 'recipient_name', a.recipient_name,
				'recipient_phone', a.recipient_phone, 'district', a.district, 'area', a.area, 'address_line', a.address_line,
				'is_default', a.is_default, 'created_at', a.created_at) ORDER BY a.id)
			FROM addresses a WHERE a.shop_id = $1 AND a.user_id = $2), '[]'),
		'wishlist', coalesce((SELECT jsonb_agg(jsonb_build_object('product_name', p.name, 'added_at', w.created_at)
				ORDER BY w.created_at, w.product_id)
			FROM wishlists w JOIN products p ON p.shop_id = w.shop_id AND p.id = w.product_id
			WHERE w.shop_id = $1 AND w.user_id = $2), '[]'),
		'cart', coalesce((SELECT jsonb_agg(jsonb_build_object('product_name', p.name, 'options', v.options,
				'quantity', ci.quantity, 'added_at', ci.added_at) ORDER BY ci.added_at, ci.variant_id)
			FROM carts c
			JOIN cart_items ci ON ci.shop_id = c.shop_id AND ci.cart_id = c.id
			JOIN product_variants v ON v.shop_id = ci.shop_id AND v.id = ci.variant_id
			JOIN products p ON p.shop_id = v.shop_id AND p.id = v.product_id
			WHERE c.shop_id = $1 AND c.user_id = $2), '[]'),
		'orders', coalesce((SELECT jsonb_agg(jsonb_build_object(
				'order_number', o.order_number, 'placed_at', o.placed_at, 'status', o.display_status,
				'customer_name', o.customer_name, 'customer_phone', o.customer_phone, 'customer_email', o.customer_email,
				'recipient_name', o.recipient_name, 'recipient_phone', o.recipient_phone, 'district', o.ship_district,
				'area', o.ship_area, 'address_line', o.ship_address, 'note', o.note, 'payment_method', o.payment_method,
				'payment_status', o.payment_status, 'subtotal', o.subtotal, 'discount', o.discount,
				'delivery_charge', o.delivery_charge, 'total', o.total, 'coupon_code', o.coupon_code, 'ip', o.ip,
				'items', coalesce((SELECT jsonb_agg(jsonb_build_object('product_name', i.product_name,
						'variant_label', i.variant_label, 'quantity', i.quantity, 'unit_price', i.unit_price,
						'ordered_weight_g', i.ordered_weight_g, 'packed_weight_g', i.packed_weight_g, 'line_total', i.line_total,
						'discount_share', i.discount_share, 'status', i.status) ORDER BY i.id)
					FROM order_items i WHERE i.shop_id = $1 AND i.order_id = o.id), '[]'),
				'fulfillments', coalesce((SELECT jsonb_agg(jsonb_build_object('seq', f.seq, 'status', f.status,
						'subtotal', f.subtotal, 'discount', f.discount, 'delivery_charge', f.delivery_charge, 'total', f.total,
						'packed_at', f.packed_at, 'shipped_at', f.shipped_at, 'delivered_at', f.delivered_at,
						'cancelled_at', f.cancelled_at, 'returned_at', f.returned_at) ORDER BY f.seq)
					FROM order_fulfillments f WHERE f.shop_id = $1 AND f.order_id = o.id), '[]'),
				'history', coalesce((SELECT jsonb_agg(jsonb_build_object('fulfillment_seq', f.seq, 'from_status', h.from_status,
						'to_status', h.to_status, 'created_at', h.created_at) ORDER BY h.id)
					FROM order_status_history h
					LEFT JOIN order_fulfillments f ON f.shop_id = h.shop_id AND f.id = h.fulfillment_id
					WHERE h.shop_id = $1 AND h.order_id = o.id), '[]'),
				'payments', coalesce((SELECT jsonb_agg(jsonb_build_object('amount', p.amount, 'method', p.provider,
						'status', p.status, 'created_at', p.created_at) ORDER BY p.id)
					FROM payments p WHERE p.shop_id = $1 AND p.order_id = o.id), '[]'),
				'refunds', coalesce((SELECT jsonb_agg(jsonb_build_object('amount', r.amount, 'method', r.method,
						'status', r.status, 'created_at', r.created_at, 'done_at', r.done_at) ORDER BY r.id)
					FROM refunds r WHERE r.shop_id = $1 AND r.order_id = o.id), '[]')
			) ORDER BY o.placed_at, o.id)
			FROM orders o WHERE o.shop_id = $1 AND o.id IN (SELECT id FROM mine)), '[]'),
		'reviews', coalesce((SELECT jsonb_agg(jsonb_build_object('order_number', o.order_number, 'product_name', p.name,
				'reviewer_name', r.reviewer_name, 'rating', r.rating, 'comment', r.comment, 'created_at', r.created_at,
				'updated_at', r.updated_at) ORDER BY r.id)
			FROM reviews r
			JOIN orders o ON o.shop_id = r.shop_id AND o.id = r.order_id
			JOIN products p ON p.shop_id = r.shop_id AND p.id = r.product_id
			WHERE r.shop_id = $1 AND r.order_id IN (SELECT id FROM mine)), '[]'),
		'complaints', coalesce((SELECT jsonb_agg(jsonb_build_object('order_number', o.order_number, 'name', c.name,
				'phone', c.phone, 'message', c.message, 'status', c.status, 'resolution', c.resolution,
				'created_at', c.created_at, 'resolved_at', c.resolved_at) ORDER BY c.id)
			FROM complaints c LEFT JOIN orders o ON o.shop_id = c.shop_id AND o.id = c.order_id
			WHERE c.shop_id = $1 AND c.phone = me.phone), '[]'),
		'privacy_requests', coalesce((SELECT jsonb_agg(jsonb_build_object('kind', r.kind, 'status', r.status,
				'created_at', r.created_at, 'done_at', r.done_at) ORDER BY r.id)
			FROM privacy_requests r WHERE r.shop_id = $1 AND r.user_id = $2), '[]')
	) FROM me`, shopID, userID).Scan(&out)
	return out, err
}

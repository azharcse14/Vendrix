package review

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"vendrix/backend/internal/db"
)

var (
	ErrNotFound   = errors.New("review: order ba product nai")
	ErrNotAllowed = errors.New("review: delivered na")
	ErrLocked     = errors.New("review: 30 din par")
)

type fieldError string

func (f fieldError) Error() string { return "review: bhul field " + string(f) }

type Input struct {
	OrderToken   string `json:"order_token"`
	ProductID    int64  `json:"product_id"`
	Rating       int    `json:"rating"`
	Comment      string `json:"comment"`
	ReviewerName string `json:"reviewer_name"`
}

// Review: customer er nijer review; ID ba order er kichu na (Rule 11).
type Review struct {
	Rating       int     `json:"rating"`
	Comment      *string `json:"comment"`
	ReviewerName string  `json:"reviewer_name"`
	IsEditable   bool    `json:"is_editable"`
}

// Public: product er review list er item (7.2); order, user, phone, ID na.
type Public struct {
	Rating       int       `json:"rating"`
	Comment      *string   `json:"comment"`
	ReviewerName string    `json:"reviewer_name"`
	CreatedAt    time.Time `json:"created_at"`
}

// Item: review page er ek product (GET /api/orders/{token}/reviews).
type Item struct {
	ProductID int64           `json:"product_id"`
	Name      json.RawMessage `json:"name"`
	CanReview bool            `json:"can_review"`
	Review    *Review         `json:"review"`
}

// badText: path er NUL ba bhul UTF-8 e Postgres error dey; 500 na, 404.
func badText(s string) bool { return strings.ContainsRune(s, 0) || !utf8.ValidString(s) }

// List: dekha jawa product er lukano na emon review, notun age.
func List(ctx context.Context, d *sql.DB, shopID int64, slug string, page, limit int) ([]Public, int64, error) {
	if badText(slug) {
		return nil, 0, ErrNotFound
	}
	id, err := visibleProduct(ctx, d, shopID, slug)
	if err != nil {
		return nil, 0, err
	}
	return listPublic(ctx, d, shopID, id, page, limit)
}

// ForToken: order er public_token diye ForOrder.
func ForToken(ctx context.Context, d *sql.DB, shopID int64, token string) ([]Item, error) {
	if badText(token) {
		return nil, ErrNotFound
	}
	id, err := orderID(ctx, d, shopID, token)
	if err != nil {
		return nil, err
	}
	return ForOrder(ctx, d, shopID, id)
}

// clean (8.14 item 9): trim, max rune, control/bidi na. ZWJ/ZWNJ chole: Bangla lekhay lage (র‍্যা).
func clean(s string, max int, newline bool) (string, bool) {
	s = strings.TrimSpace(s)
	// Shudhu ZWJ/ZWNJ/space mane khali: public e naam chhara review dekhato.
	if strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == '\u200c' || r == '\u200d' }) == "" {
		s = ""
	}
	bad := strings.IndexFunc(s, func(r rune) bool {
		if r == '\n' && newline || r == '‌' || r == '‍' {
			return false
		}
		return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	}) >= 0
	return s, !bad && utf8.RuneCountInString(s) <= max
}

// Save: upsert; created = notun row. Review row ar product er rating ek tx e (8.14 item 4, 10).
func Save(ctx context.Context, d *sql.DB, shopID int64, in Input) (rv Review, created bool, err error) {
	if in.ProductID <= 0 {
		return rv, false, fieldError("product_id")
	}
	if in.Rating < 1 || in.Rating > 5 {
		return rv, false, fieldError("rating")
	}
	name, ok := clean(in.ReviewerName, 50, false)
	if !ok || name == "" {
		return rv, false, fieldError("reviewer_name")
	}
	comment, ok := clean(strings.ReplaceAll(in.Comment, "\r\n", "\n"), 1000, true) // textarea CRLF pathay
	if !ok {
		return rv, false, fieldError("comment")
	}
	if strings.ContainsRune(in.OrderToken, 0) { // Postgres text e NUL error dey, 500 na
		return rv, false, ErrNotFound
	}
	rv = Review{Rating: in.Rating, ReviewerName: name, IsEditable: true}
	if comment != "" {
		rv.Comment = &comment
	}
	err = db.InTx(ctx, d, func(tx *sql.Tx) error {
		created = false
		orderID, userID, err := lockOrder(ctx, tx, shopID, in.OrderToken)
		if err != nil {
			return err
		}
		// Parallel create e INSERT onno tx er commit porjonto thame ar row dey na; tokhon porer pak e edit.
		for range 2 {
			old, err := lockReview(ctx, tx, shopID, orderID, in.ProductID)
			switch {
			case err == nil:
				if !old.editable {
					return ErrLocked
				}
				if err := update(ctx, tx, shopID, old.id, rv); err != nil {
					return err
				}
				if old.hidden || old.rating == rv.Rating {
					return nil
				}
				return addRating(ctx, tx, shopID, in.ProductID, rv.Rating-old.rating, 0)
			case !errors.Is(err, sql.ErrNoRows):
				return err
			}
			vendorID, delivered, err := orderProduct(ctx, tx, shopID, orderID, in.ProductID)
			if err != nil {
				return err
			}
			if !delivered {
				return ErrNotAllowed
			}
			if created, err = insert(ctx, tx, shopID, orderID, in.ProductID, vendorID, userID, rv); err != nil {
				return err
			}
			if created {
				return addRating(ctx, tx, shopID, in.ProductID, rv.Rating, 1)
			}
		}
		return errors.New("review: insert conflict kintu row nai")
	})
	return rv, created, err
}

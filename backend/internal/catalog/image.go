package catalog

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"vendrix/backend/internal/httpx"
)

const (
	maxUpload      = 10 << 20 // 2.2
	maxSide        = 4000     // decompression bomb (2.2)
	maxImages      = 10       // product e (11.7 item 9)
	maxScans       = 100      // JPEG SOS marker; sadharon progressive ~10 (2.2)
	uploadDeadline = 2 * time.Minute
)

// picture: re-encode kora chobi (ar product chobir alt).
type picture struct {
	body          []byte
	ext           string
	width, height int
	alt           Text
}

// UploadImage: POST /api/admin/products/{id}/images multipart (file, alt_bn, alt_en) → 201 row. Kram (11.7
// item 9): product/shima check → semaphore → MaxBytesReader e body → JPEG/PNG decode + re-encode (EXIF jay) → Put →
// DB (product lock, abar check) → DB fail e object muche.
func (h *Handlers) UploadImage(w http.ResponseWriter, r *http.Request) {
	longUpload(w)
	id, ok := pathID(r)
	if !ok {
		h.writeErr(w, r, errNotFound)
		return
	}
	st, _ := httpx.StaffFrom(r.Context())
	// age-i 404/max, jate 10 MB pora ba decode na hoy
	if err := imageRoom(r.Context(), h.db, st.ShopID, id, vendorScope(st), nil); err != nil {
		h.writeErr(w, r, err)
		return
	}
	h.withImage(w, r, true, func(p picture) {
		altJSON, _ := json.Marshal(p.alt)
		h.putImage(w, r, fmt.Sprintf("shops/%d/products/%d", st.ShopID, id), p, "image.create",
			func(tx *sql.Tx, st httpx.Staff, key string) (int64, json.RawMessage, json.RawMessage, error) {
				var next int
				if err := imageRoom(r.Context(), tx, st.ShopID, id, vendorScope(st), &next); err != nil {
					return 0, nil, nil, err
				}
				return insertImage(r.Context(), tx, st.ShopID, id, key, string(altJSON), p.width, p.height, next)
			})
	})
}

// Upload: POST /api/admin/uploads multipart (shudhu file) → 201 {storage_key}: logo, favicon, banner, OG,
// category chobi (7.7, 11.8 item 7). Row nai, shudhu object ar audit; purono object muche na.
func (h *Handlers) Upload(w http.ResponseWriter, r *http.Request) {
	longUpload(w)
	st, _ := httpx.StaffFrom(r.Context())
	h.withImage(w, r, false, func(p picture) {
		h.putImage(w, r, fmt.Sprintf("shops/%d/uploads", st.ShopID), p, "upload.create",
			func(_ *sql.Tx, _ httpx.Staff, key string) (int64, json.RawMessage, json.RawMessage, error) {
				after, err := json.Marshal(map[string]string{"storage_key": key})
				return 0, nil, after, err
			})
	})
}

// longUpload: server er WriteTimeout header porar shomoy-i boshe, tai read ar write duitai barai (2.2).
func longUpload(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(uploadDeadline))
	_ = rc.SetWriteDeadline(time.Now().Add(uploadDeadline))
}

// withImage: duita upload route er ek-i semaphore → MaxBytesReader (10 MB) → multipart → re-encode → save.
// Slot save shesh porjonto thake.
func (h *Handlers) withImage(w http.ResponseWriter, r *http.Request, alts bool, save func(picture)) {
	// slot body porar age (memory e max 2 ta 10 MB body + decode); defer: panic holeo ferot
	select {
	case h.sem <- struct{}{}:
	case <-r.Context().Done():
		return
	}
	defer func() { <-h.sem }()
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	file, alt, err := readImageForm(r, alts)
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		httpx.WriteError(w, r, http.StatusRequestEntityTooLarge, httpx.ErrorBody{Code: "validation_failed"})
		return
	case err != nil:
		h.writeErr(w, r, err)
		return
	}
	p := picture{alt: alt}
	if p.body, p.ext, p.width, p.height, err = reencodeImage(file); err != nil {
		h.writeErr(w, r, err)
		return
	}
	save(p)
}

// putImage: object dir/{random}.{ext} e Put, tarpor row ar audit ek tx e; tx fail hole object muche. row er
// after-i 201 body.
func (h *Handlers) putImage(w http.ResponseWriter, r *http.Request, dir string, p picture, action string,
	row func(tx *sql.Tx, st httpx.Staff, key string) (int64, json.RawMessage, json.RawMessage, error)) {
	key := fmt.Sprintf("%s/%s.%s", dir, rand.Text(), p.ext)
	ctype := map[string]string{"jpg": "image/jpeg", "png": "image/png"}[p.ext]
	if err := h.store.Put(r.Context(), key, p.body, ctype); err != nil {
		h.fail(w, r, err)
		return
	}
	after, err := h.audited(r, action, func(tx *sql.Tx, st httpx.Staff) (int64, json.RawMessage, json.RawMessage, error) {
		return row(tx, st, key)
	})
	if err != nil {
		// client chole geleo object muchte hobe
		if derr := h.store.Delete(context.WithoutCancel(r.Context()), key); derr != nil {
			h.log.ErrorContext(r.Context(), "image cleanup", "key", key, "err", derr)
		}
		h.writeErr(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write(after)
}

// readImageForm: shudhu file (ekta), alts hole alt_bn, alt_en o; onno part 400. Multipart stream e, temp file na.
func readImageForm(r *http.Request, alts bool) ([]byte, Text, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, nil, badField("body", "invalid")
	}
	var file []byte
	alt := Text{}
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, bodyErr(err)
		}
		switch name := p.FormName(); {
		case name == "file":
			if file != nil {
				return nil, nil, badField("body", "invalid")
			}
			if file, err = io.ReadAll(p); err != nil {
				return nil, nil, bodyErr(err)
			}
		case alts && (name == "alt_bn" || name == "alt_en"):
			b, err := io.ReadAll(io.LimitReader(p, 4096))
			if err != nil {
				return nil, nil, bodyErr(err)
			}
			s := strings.TrimSpace(string(b))
			if !utf8.ValidString(s) || utf8.RuneCountInString(s) > 200 {
				return nil, nil, badField(name, "invalid")
			}
			if s != "" {
				alt[strings.TrimPrefix(name, "alt_")] = s
			}
		default:
			return nil, nil, badField("body", "invalid")
		}
	}
	if file == nil {
		return nil, nil, badField("file", "required")
	}
	return file, alt, nil
}

// bodyErr: MaxBytesError (413) hubohu, baki multipart bhul 400.
func bodyErr(err error) error {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return err
	}
	return badField("body", "invalid")
}

// reencodeImage: test e panic dekhate bodlay.
var reencodeImage = reencode

// reencode (2.2): DecodeConfig e format ar maap (pixel decode er age), tarpor decode + encode; EXIF/GPS
// metadata notun file e jay na. SVG/WebP/PDF/onno → unsupported. maxScans decode er age, karon image.Decode
// context mane na; bytes gona asol SOS er cheye beshi hote pare (APP segment), kom na.
func reencode(b []byte) (out []byte, ext string, w, h int, err error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width < 1 || cfg.Height < 1 {
		return nil, "", 0, 0, badField("file", "unsupported")
	}
	if cfg.Width > maxSide || cfg.Height > maxSide {
		return nil, "", 0, 0, badField("file", "too_large")
	}
	if format == "jpeg" && bytes.Count(b, []byte{0xFF, 0xDA}) > maxScans {
		return nil, "", 0, 0, badField("file", "unsupported")
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, "", 0, 0, badField("file", "unsupported")
	}
	var buf bytes.Buffer
	if format == "jpeg" {
		ext, err = "jpg", jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85})
	} else {
		ext, err = "png", png.Encode(&buf, img)
	}
	return buf.Bytes(), ext, img.Bounds().Dx(), img.Bounds().Dy(), err
}

// OrderImages: PATCH /api/admin/products/{id}/images/order {ids}: product er shob chobi er id, notun kram e.
func (h *Handlers) OrderImages(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.writeErr(w, r, errNotFound)
		return
	}
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if !decode(w, r, &in) {
		return
	}
	h.write(w, r, http.StatusOK, "product.images_order", func(tx *sql.Tx, st httpx.Staff) (int64, json.RawMessage, json.RawMessage, error) {
		if _, _, err := lockProduct(r.Context(), tx, st.ShopID, id, vendorScope(st)); err != nil {
			return 0, nil, nil, err
		}
		if err := orderImages(r.Context(), tx, st.ShopID, id, in.IDs); err != nil {
			return 0, nil, nil, err
		}
		after, _ := json.Marshal(map[string][]int64{"ids": in.IDs})
		return id, nil, after, nil
	})
}

// DeleteImage: DELETE /api/admin/images/{id} → 204. Row age (commit), tarpor object; object fail hole shudhu log.
func (h *Handlers) DeleteImage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		h.writeErr(w, r, errNotFound)
		return
	}
	var key string
	_, err := h.audited(r, "image.delete", func(tx *sql.Tx, st httpx.Staff) (int64, json.RawMessage, json.RawMessage, error) {
		k, before, err := deleteImage(r.Context(), tx, st.ShopID, id, vendorScope(st))
		key = k
		return id, before, nil, err
	})
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	if err := h.store.Delete(context.WithoutCancel(r.Context()), key); err != nil {
		h.log.ErrorContext(r.Context(), "image object delete", "key", key, "err", err)
	}
	w.WriteHeader(http.StatusNoContent)
}

// lockProduct: product shop/vendor scope e lock (FOR UPDATE; tx chhara autocommit e sathe sathe chhare), na
// hole sql.ErrNoRows (404); chobi koyta ar notun chobi er sort_order.
func lockProduct(ctx context.Context, q querier, shopID, productID int64, vendor any) (n, next int, err error) {
	err = q.QueryRowContext(ctx, `SELECT
		  (SELECT count(*) FROM product_images i WHERE i.shop_id = p.shop_id AND i.product_id = p.id),
		  (SELECT coalesce(max(sort_order) + 1, 0) FROM product_images i WHERE i.shop_id = p.shop_id AND i.product_id = p.id)
		FROM products p WHERE p.shop_id = $1 AND p.id = $2 AND ($3::bigint IS NULL OR p.vendor_id = $3) FOR UPDATE`,
		shopID, productID, vendor).Scan(&n, &next)
	return n, next, err
}

// imageRoom: lockProduct + 10 ta thakle 400 images=max; next != nil hole notun sort_order.
func imageRoom(ctx context.Context, q querier, shopID, productID int64, vendor any, next *int) error {
	n, nx, err := lockProduct(ctx, q, shopID, productID, vendor)
	if err == nil && n >= maxImages {
		err = badField("images", "max")
	}
	if next != nil {
		*next = nx
	}
	return err
}

func insertImage(ctx context.Context, tx *sql.Tx, shopID, productID int64, key, alt string, w, h, sort int) (int64, json.RawMessage, json.RawMessage, error) {
	var id int64
	var row json.RawMessage
	err := tx.QueryRowContext(ctx, `INSERT INTO product_images (shop_id, product_id, storage_key, alt, width, height, sort_order)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7) RETURNING id, to_jsonb(product_images.*) - 'shop_id'`,
		shopID, productID, key, alt, w, h, sort).Scan(&id, &row)
	return id, nil, row, err
}

// orderImages: ids = product er shob chobi (duplicate/baki/onno na), sort_order = index. Product age lock.
func orderImages(ctx context.Context, tx *sql.Tx, shopID, productID int64, ids []int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM product_images WHERE shop_id = $1 AND product_id = $2`, shopID, productID)
	if err != nil {
		return err
	}
	have := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		have[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if !have[id] || seen[id] {
			return badField("ids", "invalid")
		}
		seen[id] = true
	}
	if len(ids) == 0 || len(seen) != len(have) {
		return badField("ids", "invalid")
	}
	for i, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE product_images SET sort_order = $3 WHERE shop_id = $1 AND id = $2`, shopID, id, i); err != nil {
			return err
		}
	}
	return nil
}

// deleteImage: vendor scope product theke; nai → sql.ErrNoRows (404).
func deleteImage(ctx context.Context, tx *sql.Tx, shopID, id int64, vendor any) (string, json.RawMessage, error) {
	var key string
	var before json.RawMessage
	err := tx.QueryRowContext(ctx, `DELETE FROM product_images i USING products p
		WHERE i.shop_id = $1 AND i.id = $2 AND p.shop_id = i.shop_id AND p.id = i.product_id AND ($3::bigint IS NULL OR p.vendor_id = $3)
		RETURNING i.storage_key, to_jsonb(i.*) - 'shop_id'`, shopID, id, vendor).Scan(&key, &before)
	return key, before, err
}

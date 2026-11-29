package storage

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Store: object rakha ar muche fela. Key "/" diye, ".." ba khali ongsho na.
type Store interface {
	Put(ctx context.Context, key string, body []byte, contentType string) error
	Delete(ctx context.Context, key string) error
}

var errKey = errors.New("storage: bhul key")

// validKey: relative, clean, shudhu "/" separator; dir er baire jawa ba ajob path na.
func validKey(k string) bool {
	return k != "" && !strings.HasPrefix(k, "/") && !strings.ContainsAny(k, "\\\x00") && path.Clean(k) == k &&
		k != "." && k != ".." && !strings.HasPrefix(k, "../")
}

var imageKeyRE = regexp.MustCompile(`^[A-Za-z0-9._/-]*\.(jpg|jpeg|png)$`)

// ShopImageKey (9.2 item 6): client er deya image key: onno shop er object dekhano jabe na (Rule 3); SVG, WebP na (2.2).
func ShopImageKey(shopID int64, key string) bool {
	rest, ok := strings.CutPrefix(key, "shops/"+strconv.FormatInt(shopID, 10)+"/")
	return ok && len(key) <= 200 && !strings.Contains(key, "..") && imageKeyRE.MatchString(rest)
}

// Local: UPLOAD_DIR e file (local e Caddy img.localhost serve kore). os.Root dir er baire jete dey na.
type Local struct{ Dir string }

func (l Local) root() (*os.Root, error) {
	if err := os.MkdirAll(l.Dir, 0o750); err != nil {
		return nil, err
	}
	return os.OpenRoot(l.Dir)
}

func (l Local) Put(_ context.Context, key string, body []byte, _ string) error {
	if !validKey(key) {
		return errKey
	}
	r, err := l.root()
	if err != nil {
		return err
	}
	defer r.Close()
	if err := r.MkdirAll(path.Dir(key), 0o750); err != nil {
		return err
	}
	return r.WriteFile(key, body, 0o640)
}

// Delete: nai holeo ok (R2 er moto).
func (l Local) Delete(_ context.Context, key string) error {
	if !validKey(key) {
		return errKey
	}
	r, err := l.root()
	if err != nil {
		return err
	}
	defer r.Close()
	if err := r.Remove(key); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

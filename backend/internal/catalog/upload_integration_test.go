package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"vendrix/backend/internal/httpx"
)

// post: POST /api/admin/uploads, st er session e.
func (f *fixture) post(t *testing.T, st httpx.Staff, body *bytes.Buffer, ctype string, want int) map[string]any {
	t.Helper()
	r := httptest.NewRequest("POST", "/api/admin/uploads", body)
	r.Header.Set("Content-Type", ctype)
	if st.ID != 0 {
		r = r.WithContext(httpx.WithStaff(r.Context(), st))
	}
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, r)
	if rec.Code != want {
		t.Fatalf("uploads: %d %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func (f *fixture) uploadFile(t *testing.T, st httpx.Staff, file []byte, want int, fields ...string) map[string]any {
	t.Helper()
	body, ctype := form(file, fields...)
	return f.post(t, st, body, ctype, want)
}

// TestUploadIntegration (7.7, 11.8 item 7, 2.2, 12.2 item 8): 201 shudhu {storage_key}, key session er shop er
// uploads/ e (tenant, Rule 3), re-encode (EXIF nai), onno ba duibar part 400, 10 MB+ 413, shudhu owner/admin,
// audit upload.create, Put ba audit fail e object thake na.
func TestUploadIntegration(t *testing.T) {
	f := newFixture(t)
	a, b := f.owner(t, "a"), f.owner(t, "b")
	keyRE := func(st httpx.Staff, ext string) *regexp.Regexp {
		return regexp.MustCompile(`^shops/` + s64(st.ShopID) + `/uploads/[A-Z2-7]{26}\.` + ext + `$`)
	}

	out := f.uploadFile(t, a, jpegWithExif(t), 201)
	key, _ := out["storage_key"].(string)
	if len(out) != 1 || !keyRE(a, "jpg").MatchString(key) {
		t.Fatalf("jpeg: %v", out)
	}
	stored, err := os.ReadFile(filepath.Join(f.store.Dir, key))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored, []byte("Exif")) || bytes.Contains(stored, []byte("GPS")) {
		t.Error("EXIF thheke geche")
	}
	if _, format, err := image.DecodeConfig(bytes.NewReader(stored)); err != nil || format != "jpeg" {
		t.Errorf("stored jpeg: %s %v", format, err)
	}
	// admin role, onno shop: key tar nijer shop er
	admin := a
	admin.Role = "admin"
	if k, _ := f.uploadFile(t, admin, pngBytes(t, 2, 2), 201)["storage_key"].(string); !keyRE(a, "png").MatchString(k) {
		t.Errorf("admin png: %s", k)
	}
	if k, _ := f.uploadFile(t, b, pngBytes(t, 2, 2), 201)["storage_key"].(string); !keyRE(b, "png").MatchString(k) {
		t.Errorf("shop b: %s", k)
	}
	// ei key category te boshe; onno shop er category te na
	cat := f.admin(t, a, "POST", "/api/admin/categories", `{"slug":"chal","name":{"bn":"চাল"},"image_key":"`+key+`"}`, 201)
	if cat["image_key"] != key {
		t.Errorf("category: %v", cat)
	}
	f.admin(t, b, "POST", "/api/admin/categories", `{"slug":"chal","name":{"bn":"চাল"},"image_key":"`+key+`"}`, 400)

	const n = 3
	if f.files(t) != n {
		t.Fatalf("files: %d", f.files(t))
	}
	for name, c := range map[string]struct {
		file   []byte
		fields []string
		want   string
	}{
		"svg":        {[]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), nil, "validation_failed file=unsupported"},
		"pdf":        {[]byte("%PDF-1.4\n"), nil, "validation_failed file=unsupported"},
		"wide":       {pngBytes(t, 4001, 1), nil, "validation_failed file=too_large"},
		"scans":      {scanJPEG(101), nil, "validation_failed file=unsupported"},
		"no file":    {nil, nil, "validation_failed file=required"},
		"alt part":   {pngBytes(t, 2, 2), []string{"alt_bn", "x"}, "validation_failed body=invalid"},
		"extra part": {pngBytes(t, 2, 2), []string{"shop_id", s64(b.ShopID)}, "validation_failed body=invalid"},
	} {
		if got := errCode(f.uploadFile(t, a, c.file, 400, c.fields...)); got != c.want {
			t.Errorf("%s: %s, chai %s", name, got, c.want)
		}
	}
	var two bytes.Buffer
	mw := multipart.NewWriter(&two)
	for range 2 {
		fw, _ := mw.CreateFormFile("file", "x.png")
		_, _ = fw.Write(pngBytes(t, 2, 2))
	}
	_ = mw.Close()
	if got := errCode(f.post(t, a, &two, mw.FormDataContentType(), 400)); got != "validation_failed body=invalid" {
		t.Errorf("duita file: %s", got)
	}
	if got := errCode(f.post(t, a, bytes.NewBufferString(`{}`), "application/json", 400)); got != "validation_failed body=invalid" {
		t.Errorf("multipart na: %s", got)
	}
	big := append(pngBytes(t, 2, 2), make([]byte, 10<<20)...)
	if got := errCode(f.uploadFile(t, a, big, 413)); got != "validation_failed" {
		t.Errorf("10 MB+: %s", got)
	}
	// role (11.2): shudhu owner/admin
	f.uploadFile(t, httpx.Staff{}, pngBytes(t, 2, 2), 401)
	for _, role := range []string{"staff", "vendor_owner", "vendor_staff"} {
		st := a
		st.Role = role
		f.uploadFile(t, st, pngBytes(t, 2, 2), 403)
	}
	// store down: 500, audit nai
	f.store.failPut = true
	f.uploadFile(t, a, pngBytes(t, 2, 2), 500)
	f.store.failPut = false
	// audit fail: object muche
	f.exec(t, `CREATE FUNCTION fail_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'boom'; END $$`)
	f.exec(t, `CREATE TRIGGER fail_audit BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION fail_audit()`)
	f.uploadFile(t, a, pngBytes(t, 2, 2), 500)
	f.exec(t, `DROP TRIGGER fail_audit ON audit_logs`)
	if f.files(t) != n {
		t.Errorf("bhul upload e file roye geche: %d", f.files(t))
	}

	// audit: protiti safol upload e ekta, nijer shop e; entity_id nai, after shudhu storage_key
	if got := f.id(t, `SELECT count(*) FROM audit_logs WHERE shop_id = $1 AND action = 'upload.create'`, a.ShopID); got != 2 {
		t.Errorf("audit a: %d", got)
	}
	if got := f.id(t, `SELECT count(*) FROM audit_logs WHERE shop_id = $1 AND staff_id = $2 AND action = 'upload.create'
		AND entity_type = 'upload' AND entity_id IS NULL AND before IS NULL AND after = jsonb_build_object('storage_key', $3::text)`,
		a.ShopID, a.ID, key); got != 1 {
		t.Errorf("audit row: %d", got)
	}
}

// TestUploadSemaphore (11.8 item 7): /uploads product chobir ek-i semaphore e; slot khali na thakle body-o porena.
func TestUploadSemaphore(t *testing.T) {
	f := newFixture(t)
	a := f.owner(t, "a")
	f.h.sem <- struct{}{}
	f.h.sem <- struct{}{}
	body, ctype := form(pngBytes(t, 2, 2))
	cr := &countReader{r: body}
	r := httptest.NewRequest("POST", "/api/admin/uploads", cr)
	r.Header.Set("Content-Type", ctype)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		f.srv.ServeHTTP(rec, r.WithContext(httpx.WithStaff(context.Background(), a)))
		close(done)
	}()
	select {
	case <-done:
		t.Fatalf("slot chhara shesh: %d", rec.Code)
	case <-time.After(300 * time.Millisecond):
	}
	if cr.n.Load() != 0 {
		t.Error("slot er age body pora hoyeche")
	}
	<-f.h.sem
	select {
	case <-done:
		if rec.Code != 201 {
			t.Errorf("slot er por: %d %s", rec.Code, rec.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("slot khali holeo atke ache")
	}
	<-f.h.sem
	if len(f.h.sem) != 0 {
		t.Errorf("slot atke: %d", len(f.h.sem))
	}
}

// TestUploadDeadline (14.2 test 29): /uploads o server timeout er beshi shomoy newa upload er response dey.
func TestUploadDeadline(t *testing.T) {
	f := newFixture(t)
	f.slowUpload(t, f.owner(t, "a"), "/api/admin/uploads")
}

// TestCategoryImageKeyIntegration (9.2 item 6, Rule 3): category image_key shudhu shops/{ei shop}/ er jpg/png;
// POST e ar bodlale PATCH e check (ager rakha man hubohu pathale chole).
func TestCategoryImageKeyIntegration(t *testing.T) {
	f := newFixture(t)
	a, b := f.owner(t, "a"), f.owner(t, "b")
	own := "shops/" + s64(a.ShopID) + "/"
	bad := []string{"", "k.jpg", "https://evil.example/x.jpg", "shops/" + s64(b.ShopID) + "/uploads/x.jpg",
		"shops/" + s64(a.ShopID) + "0/x.jpg", own + "../" + s64(b.ShopID) + "/x.jpg", own + "x.svg", own + "x",
		own + "x y.jpg", own + strings.Repeat("a", 200) + ".jpg"}
	for _, k := range bad {
		body, _ := json.Marshal(map[string]any{"slug": "x", "name": map[string]string{"bn": "x"}, "image_key": k})
		if got := errCode(f.admin(t, a, "POST", "/api/admin/categories", string(body), 400)); got != "validation_failed image_key=invalid" {
			t.Errorf("POST %q: %s", k, got)
		}
	}
	if n := f.id(t, `SELECT count(*) FROM categories WHERE shop_id = $1`, a.ShopID); n != 0 {
		t.Fatalf("bhul key te row: %d", n)
	}
	id := idOf(f.admin(t, a, "POST", "/api/admin/categories", `{"slug":"chal","name":{"bn":"চাল"},"image_key":null}`, 201))
	url := "/api/admin/categories/" + id
	f.admin(t, a, "PATCH", url, `{"image_key":"`+own+`uploads/x.jpeg"}`, 200)
	for _, k := range bad {
		body, _ := json.Marshal(map[string]any{"image_key": k, "sort_order": 7})
		if got := errCode(f.admin(t, a, "PATCH", url, string(body), 400)); got != "validation_failed image_key=invalid" {
			t.Errorf("PATCH %q: %s", k, got)
		}
	}
	if n := f.id(t, `SELECT count(*) FROM categories WHERE id = $1::bigint AND image_key = $2 AND sort_order = 0`, id, own+"uploads/x.jpeg"); n != 1 {
		t.Error("bhul PATCH e row bodleche")
	}
	// age rakha (niyom er ager) man: na bodlale baki field bodlano jay, muche felao jay
	f.exec(t, `UPDATE categories SET image_key = 'k.jpg' WHERE id = $1::bigint`, id)
	f.admin(t, a, "PATCH", url, `{"image_key":"k.jpg","sort_order":2}`, 200)
	f.admin(t, a, "PATCH", url, `{"sort_order":3}`, 200)
	if up := f.admin(t, a, "PATCH", url, `{"image_key":null}`, 200); up["image_key"] != nil {
		t.Errorf("null: %v", up)
	}
	// onno shop er category: bhul key holeo 404
	f.admin(t, b, "PATCH", url, `{"image_key":"k.jpg"}`, 404)
}

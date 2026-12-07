package shop

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"vendrix/backend/internal/auth"
	"vendrix/backend/internal/dbtest"
)

var testKey = []byte("0123456789abcdef0123456789abcdef")

// TestSealOpen (2.2, 12.2): AES-GCM; AAD (shop_id:provider:key_version) ba key bhul hole decrypt hoy na.
func TestSealOpen(t *testing.T) {
	ct, nonce, err := auth.Seal(testKey, aad(1, "sms", 1), []byte(`{"token":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ct, []byte("token")) {
		t.Error("ciphertext e plain text")
	}
	if got, err := auth.Open(testKey, aad(1, "sms", 1), ct, nonce); err != nil || string(got) != `{"token":"x"}` {
		t.Errorf("open: %q %v", got, err)
	}
	for name, a := range map[string]string{"onno shop": aad(2, "sms", 1), "onno provider": aad(1, "sslcommerz", 1), "onno version": aad(1, "sms", 2)} {
		if _, err := auth.Open(testKey, a, ct, nonce); err == nil {
			t.Errorf("%s er AAD e decrypt hoyeche", name)
		}
	}
	if _, err := auth.Open([]byte("fedcba9876543210fedcba9876543210"), aad(1, "sms", 1), ct, nonce); err == nil {
		t.Error("onno key e decrypt hoyeche")
	}
	if _, _, err := auth.Seal([]byte("short"), "a", nil); err == nil {
		t.Error("16/24/32 byte chhara key")
	}
}

// TestSetCredentialIntegration (3.8): slug diye shop, JSON object chhara na, upsert, row decrypt hoy.
func TestSetCredentialIntegration(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	var shopID int64
	if err := d.QueryRow(`INSERT INTO shops (slug, name, order_prefix) VALUES ('sobujbazar', '{"en":"Sobuj"}', 'SB') RETURNING id`).Scan(&shopID); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`{"token":"a"}`, `{"token":"b"}`} {
		if err := SetCredential(ctx, d, testKey, "sobujbazar", "sms", []byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	var ct, nonce []byte
	var version int
	if err := d.QueryRow(`SELECT secret_enc, nonce, key_version FROM shop_credentials WHERE shop_id = $1 AND provider = 'sms'`, shopID).
		Scan(&ct, &nonce, &version); err != nil {
		t.Fatal(err)
	}
	if got, err := auth.Open(testKey, aad(shopID, "sms", version), ct, nonce); err != nil || string(got) != `{"token":"b"}` {
		t.Errorf("upsert er por: %q %v", got, err)
	}

	cases := map[string]struct{ slug, provider, secret, want string }{
		"ochena shop":     {"nai", "sms", `{}`, "shop"},
		"ochena provider": {"sobujbazar", "fax", `{}`, "provider"},
		"JSON na":         {"sobujbazar", "sms", `token=x`, "JSON"},
		"object na":       {"sobujbazar", "sms", `"x"`, "JSON"},
		"khali":           {"sobujbazar", "sms", ``, "JSON"},
		// 8.9 v1.66: sslcommerz er tin field, sandbox boolean (fail closed)
		"store_id nai":     {"sobujbazar", "sslcommerz", `{"store_passwd":"p","sandbox":true}`, "store_id"},
		"store_passwd nai": {"sobujbazar", "sslcommerz", `{"store_id":"s","sandbox":true}`, "store_passwd"},
		"sandbox nai":      {"sobujbazar", "sslcommerz", `{"store_id":"s","store_passwd":"p"}`, "sandbox"},
		"sandbox string":   {"sobujbazar", "sslcommerz", `{"store_id":"s","store_passwd":"p","sandbox":"true"}`, "sandbox"},
		"sandbox null":     {"sobujbazar", "sslcommerz", `{"store_id":"s","store_passwd":"p","sandbox":null}`, "sandbox"},
		"khali store_id":   {"sobujbazar", "sslcommerz", `{"store_id":" ","store_passwd":"p","sandbox":true}`, "store_id"},
	}
	for name, c := range cases {
		err := SetCredential(ctx, d, testKey, c.slug, c.provider, []byte(c.secret))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestCredentialReadIntegration (11.8 item 9, 2.2): porar ek-i helper (M10, M12): shop ar provider er row, AAD
// row er key_version diye; row na thakle ErrNoCredential; onno row er ciphertext, bhul key ba version e error,
// error e secret na.
func TestCredentialReadIntegration(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	ids := map[string]int64{}
	for _, slug := range []string{"a", "b"} {
		var id int64
		if err := d.QueryRow(`INSERT INTO shops (slug, name, order_prefix) VALUES ($1, '{"en":"x"}', upper($1 || $1)) RETURNING id`, slug).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[slug] = id
	}
	const secret = `{"token":"read-marker"}`
	if err := SetCredential(ctx, d, testKey, "a", "sms", []byte(secret)); err != nil {
		t.Fatal(err)
	}
	read := func(shopID int64, provider string) (string, error) {
		got, err := Credential(ctx, d, testKey, shopID, provider)
		return string(got), err
	}
	if got, err := read(ids["a"], "sms"); err != nil || got != secret {
		t.Errorf("read: %q %v", got, err)
	}
	for name, c := range map[string]struct {
		shop     int64
		provider string
	}{"onno provider": {ids["a"], "sslcommerz"}, "onno shop": {ids["b"], "sms"}} {
		if got, err := read(c.shop, c.provider); !errors.Is(err, ErrNoCredential) || got != "" {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	broken := func(name string, shopID int64, key []byte) {
		t.Helper()
		got, err := Credential(ctx, d, key, shopID, "sms")
		if err == nil || errors.Is(err, ErrNoCredential) || got != nil || strings.Contains(err.Error(), "read-marker") {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	broken("bhul key", ids["a"], []byte("fedcba9876543210fedcba9876543210"))
	if _, err := d.Exec(`INSERT INTO shop_credentials (shop_id, provider, secret_enc, nonce, key_version)
		SELECT $1, provider, secret_enc, nonce, key_version FROM shop_credentials WHERE shop_id = $2`, ids["b"], ids["a"]); err != nil {
		t.Fatal(err)
	}
	broken("a er ciphertext b er row e", ids["b"], testKey)
	if _, err := d.Exec(`UPDATE shop_credentials SET key_version = 2 WHERE shop_id = $1`, ids["a"]); err != nil {
		t.Fatal(err)
	}
	broken("version bodla, ciphertext purono", ids["a"], testKey)
	// rotation er por er row: version 2 er AAD e seal kora; helper const na, row er version ney
	ct, nonce, err := auth.Seal(testKey, aad(ids["a"], "sms", 2), []byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`UPDATE shop_credentials SET secret_enc = $2, nonce = $3 WHERE shop_id = $1`, ids["a"], ct, nonce); err != nil {
		t.Fatal(err)
	}
	if got, err := read(ids["a"], "sms"); err != nil || got != secret {
		t.Errorf("version 2: %q %v", got, err)
	}
}

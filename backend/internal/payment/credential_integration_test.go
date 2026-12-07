package payment

import (
	"context"
	"errors"
	"strings"
	"testing"

	"vendrix/backend/internal/dbtest"
	"vendrix/backend/internal/shop"
)

// TestCredentialIntegration (8.9 "Credential"): shop er row theke; production e sandbox na; nosto shape e fail closed.
func TestCredentialIntegration(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	key := []byte("0123456789abcdef0123456789abcdef")
	var shopID int64
	if err := d.QueryRow(`INSERT INTO shops (slug, name, order_prefix) VALUES ('a', '{"en":"x"}', 'AA') RETURNING id`).Scan(&shopID); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCredential(ctx, d, key, shopID, "local"); !errors.Is(err, shop.ErrNoCredential) {
		t.Errorf("set chhara: %v", err)
	}
	set := func(sandbox string) {
		t.Helper()
		if err := shop.SetCredential(ctx, d, key, "a", "sslcommerz",
			[]byte(`{"store_id":"s","store_passwd":"pw-marker","sandbox":`+sandbox+`}`)); err != nil {
			t.Fatal(err)
		}
	}
	set("true")
	for _, env := range []string{"local", "staging"} {
		c, err := LoadCredential(ctx, d, key, shopID, env)
		if err != nil || c != (shop.SSLCommerz{StoreID: "s", StorePasswd: "pw-marker", Sandbox: true}) {
			t.Errorf("%s: %v %v", env, c.Sandbox, err)
		}
	}
	if c, err := LoadCredential(ctx, d, key, shopID, "production"); err == nil || c.StorePasswd != "" || strings.Contains(err.Error(), "pw-marker") {
		t.Errorf("production e sandbox: %v", err)
	}
	set("false")
	if c, err := LoadCredential(ctx, d, key, shopID, "production"); err != nil || c.Sandbox {
		t.Errorf("production live: %v", err)
	}
}

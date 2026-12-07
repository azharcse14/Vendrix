// Package shop: shop er data: X-Shop-Host theke shop chena (3.2, Resolver), shop_credentials (SMS, payment,
// courier er secret) AES-GCM e encrypt kore save (2.2, 12.2; API theke kokhono ferot na).
//
// Feature doc: docs/features/shop.md, docs/features/credentials.md, docs/features/store-settings.md
package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"vendrix/backend/internal/audit"
	"vendrix/backend/internal/auth"
	"vendrix/backend/internal/db"
	"vendrix/backend/internal/jobs"
)

// ponytail: ekta CREDENTIALS_KEY, tai version shob shomoy 1; rotation (13.5) e purono ar notun key duitai lagbe.
const keyVersion = 1

// MaxSecret: secret JSON er shima (CLI ar admin API).
const MaxSecret = 64 << 10

// providers: shop_credentials er CHECK er list; admin API ochena ta DB er age 404 dey.
var providers = []string{"sslcommerz", "bkash", "nagad", "sms", "steadfast", "pathao", "redx"}

// ErrNoCredential: shop e oi provider set kora hoyni.
var ErrNoCredential = errors.New("credential set kora nai")

// aad (2.2): ek shop ba provider er ciphertext onno row e copy korle decrypt hoy na.
func aad(shopID int64, provider string, version int) string {
	return fmt.Sprintf("%d:%s:%d", shopID, provider, version)
}

// secretObject: secret JSON object hole tar map, na hole nil.
func secretObject(secret []byte) map[string]any {
	var obj map[string]any
	if json.Unmarshal(secret, &obj) != nil {
		return nil
	}
	return obj
}

// SSLCommerz (8.9): sslcommerz secret er akar. Log ba error e dibe na.
type SSLCommerz struct {
	StoreID     string
	StorePasswd string
	Sandbox     bool
}

var errSSLCommerzShape = errors.New(`sslcommerz: {"store_id":"...","store_passwd":"...","sandbox":true ba false} dao`)

// ParseSSLCommerz: tin field-i lagbe; sandbox na thakle ba boolean na hole error, karon default dhore nile
// bhul host e asol ba test credential jeto.
func ParseSSLCommerz(secret []byte) (SSLCommerz, error) {
	var in struct {
		StoreID     string `json:"store_id"`
		StorePasswd string `json:"store_passwd"`
		Sandbox     *bool  `json:"sandbox"`
	}
	if json.Unmarshal(secret, &in) != nil || strings.TrimSpace(in.StoreID) == "" || strings.TrimSpace(in.StorePasswd) == "" || in.Sandbox == nil {
		return SSLCommerz{}, errSSLCommerzShape
	}
	return SSLCommerz{StoreID: in.StoreID, StorePasswd: in.StorePasswd, Sandbox: *in.Sandbox}, nil
}

// checkSecret: provider er nijer akar, jodi thake (save er shomoy; CLI ar admin API).
func checkSecret(provider string, secret []byte) error {
	if provider != "sslcommerz" {
		return nil
	}
	_, err := ParseSSLCommerz(secret)
	return err
}

// SetCredential (3.8, `shop-api credentials set`): secret JSON object, slug er shop e provider er row upsert.
// Error e secret thake na.
func SetCredential(ctx context.Context, d *sql.DB, key []byte, slug, provider string, secret []byte) error {
	if secretObject(secret) == nil {
		return errors.New("secret JSON object dao (jemon {\"api_key\":\"...\"})")
	}
	if err := checkSecret(provider, secret); err != nil {
		return err
	}
	shopID, err := shopIDBySlug(ctx, d, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("shop %q nai", slug)
	}
	if err != nil {
		return err
	}
	if err := saveCredential(ctx, d, key, shopID, provider, secret); err != nil {
		return fmt.Errorf("provider %q: %w", provider, err)
	}
	return nil
}

// saveCredential: encrypt kore upsert (CLI ar admin API).
func saveCredential(ctx context.Context, e jobs.Execer, key []byte, shopID int64, provider string, secret []byte) error {
	ct, nonce, err := auth.Seal(key, aad(shopID, provider, keyVersion), secret)
	if err != nil {
		return err
	}
	return upsertCredential(ctx, e, shopID, provider, ct, nonce, keyVersion)
}

// setCredential (11.8 item 9, admin PUT): upsert, audit ar alert.security ek tx e. audit ar job e shudhu provider;
// dedupe_key nai (v1.59), na hole ekoi diner porer bodol er alert chapa porto.
func setCredential(ctx context.Context, d *sql.DB, key []byte, by audit.Entry, provider string, secret []byte) error {
	after, err := json.Marshal(map[string]string{"provider": provider})
	if err != nil {
		return err
	}
	by.Action, by.EntityType, by.NoEntity, by.After = "credential.set", "credential", true, after
	return db.InTx(ctx, d, func(tx *sql.Tx) error {
		if err := saveCredential(ctx, tx, key, by.ShopID, provider, secret); err != nil {
			return err
		}
		if err := audit.Log(ctx, tx, by); err != nil {
			return err
		}
		return jobs.Enqueue(ctx, tx, jobs.New{ShopID: by.ShopID, Kind: "alert.security",
			Payload: map[string]any{"provider": provider, "staff_id": by.StaffID}})
	})
}

// Credential: shop er provider er plain secret; porar ek-i rasta (M10 SSLCommerz, M12 SMS). AAD row er
// key_version diye, const diye na: rotation er por purono row o porte hobe. Ferot ta log korbe na.
func Credential(ctx context.Context, d *sql.DB, key []byte, shopID int64, provider string) ([]byte, error) {
	ct, nonce, version, err := credentialRow(ctx, d, shopID, provider)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoCredential
	}
	if err != nil {
		return nil, err
	}
	secret, err := auth.Open(key, aad(shopID, provider, version), ct, nonce)
	if err != nil {
		return nil, fmt.Errorf("credential decrypt (shop %d, %s, key_version %d): %w", shopID, provider, version, err)
	}
	return secret, nil
}

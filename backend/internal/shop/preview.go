package shop

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"vendrix/backend/internal/audit"
	"vendrix/backend/internal/db"
	"vendrix/backend/internal/httpx"
)

// Draft preview (7.7, 11.8 item 3): stateless token; DB te kichu na, tai verify e shop ar staff abar dekha hoy.

const previewTTL = 30 * time.Minute

type previewToken struct {
	ShopID  int64 `json:"shop_id"`
	StaffID int64 `json:"staff_id"`
	Exp     int64 `json:"exp"`
}

// previewMAC: "preview:" prefix, jate secret onno kaje reuse holeo token mile na.
func previewMAC(secret, payload string) []byte {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte("preview:" + payload))
	return m.Sum(nil)
}

// signPreview: base64url(json) + "." + base64url(HMAC).
func signPreview(secret string, t previewToken) string {
	b, _ := json.Marshal(t)
	p := base64.RawURLEncoding.EncodeToString(b)
	return p + "." + base64.RawURLEncoding.EncodeToString(previewMAC(secret, p))
}

// verifyPreview: signature (hmac.Equal, JSON porar age) ar exp. Shop ar staff er mil caller e.
func verifyPreview(secret, tok string, now time.Time) (t previewToken, ok bool) {
	p, s, _ := strings.Cut(tok, ".")
	sig, err := base64.RawURLEncoding.DecodeString(s) // "." thakle decode fail
	if err != nil || !hmac.Equal(sig, previewMAC(secret, p)) {
		return t, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(p)
	if err != nil || json.Unmarshal(raw, &t) != nil || now.Unix() >= t.Exp {
		return previewToken{}, false
	}
	return t, true
}

type previewLink struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// issuePreview: shop er primary domain er link; ke banalo audit e (token ba data na, token-i draft khole).
func issuePreview(ctx context.Context, d *sql.DB, secret string, by audit.Entry, now time.Time) (previewLink, error) {
	domain, err := primaryDomain(ctx, d, by.ShopID)
	if err != nil {
		return previewLink{}, err
	}
	by.Action, by.EntityType, by.EntityID = "settings.preview", "settings", by.ShopID
	if err := db.InTx(ctx, d, func(tx *sql.Tx) error { return audit.Log(ctx, tx, by) }); err != nil {
		return previewLink{}, err
	}
	exp := now.Add(previewTTL).UTC().Truncate(time.Second)
	tok := signPreview(secret, previewToken{ShopID: by.ShopID, StaffID: by.StaffID, Exp: exp.Unix()})
	return previewLink{URL: "https://" + domain + "/_/preview?token=" + tok, ExpiresAt: exp}, nil
}

// previewSettings: draft er public ongsho. Token bhul, meyad shesh, onno shop er, ba staff ar active owner/admin
// na: shob sql.ErrNoRows (404, kon ta bola na).
func previewSettings(ctx context.Context, d *sql.DB, secret string, shopID int64, tok string, now time.Time) (map[string]any, error) {
	t, ok := verifyPreview(secret, tok, now)
	if !ok || t.ShopID != shopID {
		return nil, sql.ErrNoRows
	}
	draft, err := draftForStaff(ctx, d, shopID, t.StaffID)
	if err != nil {
		return nil, err
	}
	return PublicSettings(draft)
}

// PreviewToken: POST /api/admin/settings/preview-token → {url, expires_at}.
func (h *Handlers) PreviewToken(w http.ResponseWriter, r *http.Request) {
	res, err := issuePreview(r.Context(), h.db, h.previewSecret, by(r), time.Now())
	h.reply(w, r, res, err)
}

// Preview: GET /api/settings/preview?token= (public; shop X-Shop-Host theke). Token log e na.
func (h *Handlers) Preview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store") // 404 o cache hobe na
	s, _ := httpx.ShopFrom(r.Context())
	pub, err := previewSettings(r.Context(), h.db, h.previewSecret, s.ID, r.URL.Query().Get("token"), time.Now())
	h.reply(w, r, pub, err)
}

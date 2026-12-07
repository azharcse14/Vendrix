package payment

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"vendrix/backend/internal/shop"
)

// MinAmount, MaxAmount: gateway er shima poisha e (10.00 – 500000.00 BDT; sandbox e jachai baki).
const (
	MinAmount int64 = 10_00
	MaxAmount int64 = 500_000_00
)

const (
	sandboxHost = "sandbox.sslcommerz.com"
	liveHost    = "securepay.sslcommerz.com"
)

// gatewayHosts (8.9): customer ke shudhu ei host e pathano jay; notun host age design e.
var gatewayHosts = []string{sandboxHost, liveHost}

// Amount: poisha → "204.00" (float chhara, Rule 2). Poisha rin hoy na.
func Amount(poisha int64) string { return fmt.Sprintf("%d.%02d", poisha/100, poisha%100) }

// ParseAmount: taka string → poisha; poisha er niche kichu thakle (0 chhara) ba onno akar hole false.
func ParseAmount(s string) (int64, bool) {
	whole, frac, dot := strings.Cut(s, ".")
	if dot && frac == "" {
		return 0, false
	}
	for len(frac) > 2 && frac[len(frac)-1] == '0' {
		frac = frac[:len(frac)-1]
	}
	if whole == "" || len(frac) > 2 {
		return 0, false
	}
	// ParseUint: sign, space, exponent ney na; bit 63 e int64 overflow o dhore
	n, err := strconv.ParseUint(whole+(frac + "00")[:2], 10, 63)
	return int64(n), err == nil
}

// LoadCredential (8.9 "Credential"): shop er sslcommerz secret. Production e sandbox store na: test card e
// free maal chole jeto.
func LoadCredential(ctx context.Context, d *sql.DB, key []byte, shopID int64, env string) (shop.SSLCommerz, error) {
	secret, err := shop.Credential(ctx, d, key, shopID, "sslcommerz")
	if err != nil {
		return shop.SSLCommerz{}, err
	}
	c, err := shop.ParseSSLCommerz(secret)
	if err != nil {
		return shop.SSLCommerz{}, fmt.Errorf("shop %d: %w", shopID, err)
	}
	if c.Sandbox && env == "production" {
		return shop.SSLCommerz{}, fmt.Errorf("shop %d: production e sandbox sslcommerz credential cholbe na", shopID)
	}
	return c, nil
}

// Client: SSLCommerz er server-to-server call. Call er shomoy kono tx ba row lock khola rakhbe na (8.9).
type Client struct {
	HTTP      *http.Client
	publicURL string // API_PUBLIC_URL: return ar IPN er base
}

// NewClient: timeout 10 second. Redirect follow na: 307 e store_passwd shoho body onno host e jeto.
func NewClient(publicURL string) *Client {
	return &Client{publicURL: publicURL, HTTP: &http.Client{Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// SessionRequest: order theke; baki mandatory field fixed (8.9).
type SessionRequest struct {
	TranID                            string
	Amount                            int64 // poisha
	Name, Email, Phone, Address, City string
	ProductName                       string // item er naam jora; ekhane 255 e kata
}

// Session: customer ke pathanor GatewayPageURL. Error hole payment_url null (8.9 "Shuru" step 3).
func (c *Client) Session(ctx context.Context, cred shop.SSLCommerz, in SessionRequest) (string, error) {
	product := []rune(in.ProductName)
	product = product[:min(len(product), 255)]
	ret := c.publicURL + "/api/payments/sslcommerz/"
	form := url.Values{
		"store_id": {cred.StoreID}, "store_passwd": {cred.StorePasswd},
		"total_amount": {Amount(in.Amount)}, "currency": {"BDT"}, "tran_id": {in.TranID},
		"success_url": {ret + "return/success"}, "fail_url": {ret + "return/fail"}, "cancel_url": {ret + "return/cancel"},
		"ipn_url":  {ret + "ipn"},
		"cus_name": {in.Name}, "cus_email": {in.Email}, "cus_phone": {in.Phone},
		"cus_add1": {in.Address}, "cus_city": {in.City}, "cus_postcode": {"1000"}, "cus_country": {"Bangladesh"},
		"shipping_method": {"NO"}, "product_name": {string(product)},
		"product_category": {"general"}, "product_profile": {"general"},
	}
	var res struct {
		Status         string `json:"status"`
		FailedReason   string `json:"failedreason"`
		GatewayPageURL string `json:"GatewayPageURL"`
	}
	if err := c.call(ctx, cred, http.MethodPost, "/gwprocess/v4/api.php", form, &res); err != nil {
		return "", fmt.Errorf("sslcommerz session: %w", err)
	}
	if res.Status != "SUCCESS" {
		reason := strings.ReplaceAll(res.FailedReason, cred.StorePasswd, "***")
		return "", fmt.Errorf("sslcommerz session: status %q: %.200q", res.Status, reason)
	}
	u, err := url.Parse(res.GatewayPageURL)
	if err != nil || u.Scheme != "https" || u.User != nil || !slices.Contains(gatewayHosts, u.Host) {
		return "", errors.New("sslcommerz session: GatewayPageURL er host list e nai")
	}
	return res.GatewayPageURL, nil
}

// text: gateway ekoi field kokhono string, kokhono shonkhya dey; literal ta-i rakhi (float na).
type text string

func (t *text) UnmarshalJSON(b []byte) error {
	if b[0] == '"' {
		return json.Unmarshal(b, (*string)(t))
	}
	if string(b) != "null" {
		*t = text(b)
	}
	return nil
}

// Transaction: Validation ar Transaction Query er uttor. Field list-i payments.raw er whitelist (8.9 step 5):
// card number, phone, email decode-i hoy na. Notun field dile PII kina dekho.
type Transaction struct {
	Status         text `json:"status"`
	TranID         text `json:"tran_id"`
	ValID          text `json:"val_id"`
	BankTranID     text `json:"bank_tran_id"`
	Amount         text `json:"amount"`
	StoreAmount    text `json:"store_amount"`
	Currency       text `json:"currency"`
	CurrencyType   text `json:"currency_type"`
	CurrencyAmount text `json:"currency_amount"`
	RiskLevel      text `json:"risk_level"`
	RiskTitle      text `json:"risk_title"`
	CardType       text `json:"card_type"`
	TranDate       text `json:"tran_date"`
}

// Validate: Order Validation API. Error mane uttor pawa jayni (payment failed na); INVALID ityadi Status e.
func (c *Client) Validate(ctx context.Context, cred shop.SSLCommerz, valID string) (Transaction, error) {
	var res Transaction
	err := c.call(ctx, cred, http.MethodGet, "/validator/api/validationserverAPI.php", url.Values{"val_id": {valID}}, &res)
	if err == nil && res.Status == "" {
		err = errors.New("uttor e status nai")
	}
	if err != nil {
		return Transaction{}, fmt.Errorf("sslcommerz validation: %w", err)
	}
	return res, nil
}

// Query: Transaction Query API, ek tran_id er shob cheshta (reconcile).
func (c *Client) Query(ctx context.Context, cred shop.SSLCommerz, tranID string) ([]Transaction, error) {
	var res struct {
		APIConnect string        `json:"APIConnect"`
		Element    []Transaction `json:"element"`
	}
	err := c.call(ctx, cred, http.MethodGet, "/validator/api/merchantTransIDvalidationAPI.php", url.Values{"tran_id": {tranID}}, &res)
	if err == nil && res.APIConnect != "DONE" {
		err = errors.New("uttor e APIConnect DONE nai")
	}
	if err != nil {
		return nil, fmt.Errorf("sslcommerz query: %w", err)
	}
	return res.Element, nil
}

// call: POST e form body; GET e query te credential (gateway er niyom), tai url.Error khule URL fele di.
func (c *Client) call(ctx context.Context, cred shop.SSLCommerz, method, path string, params url.Values, out any) error {
	host := liveHost
	if cred.Sandbox {
		host = sandboxHost
	}
	target, body := "https://"+host+path, io.Reader(nil)
	if method == http.MethodPost {
		body = strings.NewReader(params.Encode())
	} else {
		params.Set("store_id", cred.StoreID)
		params.Set("store_passwd", cred.StorePasswd)
		params.Set("format", "json")
		target += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return errors.New("request banano gelo na")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	// APIConnect FAILED/INACTIVE: credential bondho; Validation e INVALID_TRANSACTION er theke alada
	var conn struct {
		APIConnect string `json:"APIConnect"`
	}
	if err := json.Unmarshal(b, &conn); err != nil {
		return errors.New("uttor JSON na")
	}
	if conn.APIConnect != "" && conn.APIConnect != "DONE" {
		return fmt.Errorf("APIConnect %.40q", conn.APIConnect)
	}
	if err := json.Unmarshal(b, out); err != nil {
		return errors.New("uttor er akar mile na")
	}
	return nil
}

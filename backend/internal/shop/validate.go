package shop

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"vendrix/backend/internal/phone"
	"vendrix/backend/internal/storage"
)

// Settings document (9.2). Required block value, optional block pointer: purono data te na thaka key save e
// banano hoy na. omitzero: nil bad, faka {} ar [] thake.
type document struct {
	Branding     brandingBlock        `json:"branding"`
	Theme        themeBlock           `json:"theme"`
	Locales      localesBlock         `json:"locales"`
	Features     []string             `json:"features,omitzero"`
	Checkout     checkoutBlock        `json:"checkout"`
	Inventory    inventoryBlock       `json:"inventory"`
	Marketplace  marketplaceBlock     `json:"marketplace"`
	Homepage     *homepageBlock       `json:"homepage,omitempty"`
	SEO          *seoBlock            `json:"seo,omitempty"`
	Integrations *integrationsBlock   `json:"integrations,omitempty"`
	Policies     map[string]localized `json:"policies,omitzero"`
}

// localized: shudhu "bn", "en".
type localized map[string]string

type brandingBlock struct {
	Name       localized    `json:"name"`
	Tagline    localized    `json:"tagline,omitzero"`
	LogoKey    *string      `json:"logo_key,omitempty"`
	FaviconKey *string      `json:"favicon_key,omitempty"`
	Phone      *string      `json:"phone,omitempty"`
	WhatsApp   *string      `json:"whatsapp,omitempty"`
	Email      *string      `json:"email,omitempty"`
	Address    localized    `json:"address,omitzero"`
	Social     *socialLinks `json:"social,omitempty"`
	DBIDNumber *string      `json:"dbid_number,omitempty"`
	BFSANumber *string      `json:"bfsa_number,omitempty"`
}

type socialLinks struct {
	Facebook  *string `json:"facebook,omitempty"`
	Instagram *string `json:"instagram,omitempty"`
}

type themeBlock struct {
	Preset string            `json:"preset"`
	Colors map[string]string `json:"colors"`
	Fonts  struct {
		Heading string `json:"heading"`
		Body    string `json:"body"`
	} `json:"fonts"`
	Radius *int `json:"radius"`
}

type localesBlock struct {
	Enabled      []string `json:"enabled"`
	Default      string   `json:"default"`
	BanglaDigits *bool    `json:"bangla_digits,omitempty"`
}

type checkoutBlock struct {
	PaymentMethods  []string `json:"payment_methods"`
	OTPMode         string   `json:"otp_mode"`
	CODConfirmation string   `json:"cod_confirmation"`
	AutoCancelHours *int     `json:"auto_cancel_unconfirmed_hours"`
	Risk            struct {
		CODAmountOver      *int64 `json:"cod_amount_over"`
		NewPhoneAmountOver *int64 `json:"new_phone_amount_over"`
		MaxOrdersPerHour   *int   `json:"max_orders_per_hour"`
	} `json:"risk"`
	SMSDailyCap      *int `json:"sms_daily_cap"`
	ReturnWindowDays *int `json:"return_window_days"`
}

type inventoryBlock struct {
	ExpiryAlertDays *int `json:"expiry_alert_days"`
}

type marketplaceBlock struct {
	DeliveryChargeMode   string `json:"delivery_charge_mode"`
	DefaultCommissionBps *int   `json:"default_commission_bps"`
	ShowVendorName       *bool  `json:"show_vendor_name,omitempty"`
}

type homepageBlock struct {
	Announcement          localized     `json:"announcement,omitzero"`
	Banners               []bannerBlock `json:"banners,omitzero"`
	FeaturedCategorySlugs []string      `json:"featured_category_slugs,omitzero"`
	FeaturedProductSlugs  []string      `json:"featured_product_slugs,omitzero"`
}

type bannerBlock struct {
	ImageKey string    `json:"image_key"`
	Alt      localized `json:"alt,omitzero"`
	Link     *string   `json:"link,omitempty"`
}

type seoBlock struct {
	Title       localized `json:"title,omitzero"`
	Description localized `json:"description,omitzero"`
	OGImageKey  *string   `json:"og_image_key,omitempty"`
	Noindex     *bool     `json:"noindex,omitempty"`
}

type integrationsBlock struct {
	FacebookPixelID *string `json:"facebook_pixel_id,omitempty"`
	GA4ID           *string `json:"ga4_id,omitempty"`
}

var (
	// fontNames (9.6).
	fontNames = []string{"Hind Siliguri", "Baloo Da 2", "Tiro Bangla", "Noto Sans Bengali", "Noto Serif Bengali", "Anek Bangla"}
	// featureKeys: 5.3 er MVP module.
	featureKeys = []string{"unit_pricing", "variable_weight", "batch_expiry", "certification"}
	colorRE     = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

// paymentMethodsOK (9.2 v1.66): cod, sslcommerz er khali na, duplicate chhara list.
func paymentMethodsOK(m []string) bool {
	for i, p := range m {
		if p != "cod" && p != "sslcommerz" || slices.Contains(m[:i], p) {
			return false
		}
	}
	return len(m) > 0
}

// ValidateSettings (9.2 v1.54, 11.8): shopID er draft ba history data strict vabe pore. Thik hole save er JSON
// (typed struct theke, raw body na: Go key er case dhore na, DB reader dhore; phone normalize, "" → bad); na hole
// nil ar fields (dotted path → required, invalid, too_long, too_many, out_of_range, invalid_phone).
func ValidateSettings(shopID int64, raw []byte) ([]byte, map[string]string) {
	var d document
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	err := dec.Decode(&d)
	if err == nil {
		if _, e := dec.Token(); e != io.EOF {
			err = errors.New("trailing data")
		}
	}
	if err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) && te.Field != "" {
			return nil, map[string]string{te.Field: "invalid"}
		}
		return nil, map[string]string{"draft": "invalid"}
	}
	v := &validator{shopID: shopID, bad: map[string]string{}}
	v.document(&d)
	if len(v.bad) > 0 {
		return nil, v.bad
	}
	out, err := json.Marshal(d)
	if err != nil {
		return nil, map[string]string{"draft": "invalid"}
	}
	return out, nil
}

type validator struct {
	shopID int64
	bad    map[string]string
}

// add: ek path er prothom bhul-i thake.
func (v *validator) add(path, code string) {
	if _, ok := v.bad[path]; !ok {
		v.bad[path] = code
	}
}

func (v *validator) document(d *document) {
	b := &d.Branding
	if strings.TrimSpace(b.Name["bn"]) == "" {
		v.add("branding.name.bn", "required")
	}
	v.localized("branding.name", b.Name, 100, false)
	v.localized("branding.tagline", b.Tagline, 200, false)
	v.localized("branding.address", b.Address, 500, true)
	v.imageKey("branding.logo_key", &b.LogoKey)
	v.imageKey("branding.favicon_key", &b.FaviconKey)
	v.phone("branding.phone", &b.Phone)
	v.phone("branding.whatsapp", &b.WhatsApp)
	if e := optional(&b.Email); e != nil {
		if v.text("branding.email", *e, 254, false) {
			if a, err := mail.ParseAddress(*e); err != nil || a.Address != *e {
				v.add("branding.email", "invalid")
			}
		}
	}
	if s := b.Social; s != nil {
		v.link("branding.social.facebook", &s.Facebook, false)
		v.link("branding.social.instagram", &s.Instagram, false)
	}
	v.optionalText("branding.dbid_number", &b.DBIDNumber, 50)
	v.optionalText("branding.bfsa_number", &b.BFSANumber, 50)

	t := &d.Theme
	_, known := presets[t.Preset]
	v.enum("theme.preset", t.Preset, known)
	keys := presets["organic"].colors // 5 key shob preset e ek
	for k := range keys {
		c := t.Colors[k]
		v.enum("theme.colors."+k, c, colorRE.MatchString(c))
	}
	for k := range t.Colors {
		if _, ok := keys[k]; !ok {
			v.add("theme.colors."+k, "invalid")
		}
	}
	v.enum("theme.fonts.heading", t.Fonts.Heading, slices.Contains(fontNames, t.Fonts.Heading))
	v.enum("theme.fonts.body", t.Fonts.Body, slices.Contains(fontNames, t.Fonts.Body))
	between(v, "theme.radius", t.Radius, 0, 24)

	l := d.Locales
	switch {
	case l.Enabled == nil:
		v.add("locales.enabled", "required")
	case !slices.Contains(l.Enabled, "bn") || slices.ContainsFunc(l.Enabled, func(s string) bool { return s != "bn" && s != "en" }) ||
		len(slices.Compact(slices.Sorted(slices.Values(l.Enabled)))) != len(l.Enabled): // duplicate
		v.add("locales.enabled", "invalid")
	}
	v.enum("locales.default", l.Default, slices.Contains(l.Enabled, l.Default))

	for i, f := range d.Features {
		if !slices.Contains(featureKeys, f) || slices.Contains(d.Features[:i], f) {
			v.add("features."+strconv.Itoa(i), "invalid")
		}
	}

	c := &d.Checkout
	switch {
	case c.PaymentMethods == nil:
		v.add("checkout.payment_methods", "required")
	case !paymentMethodsOK(c.PaymentMethods): // sslcommerz er credential goLive e (9.2)
		v.add("checkout.payment_methods", "invalid")
	}
	v.enum("checkout.otp_mode", c.OTPMode, slices.Contains([]string{"never", "risky", "all_cod", "all"}, c.OTPMode))
	v.enum("checkout.cod_confirmation", c.CODConfirmation, slices.Contains([]string{"none", "risky", "all"}, c.CODConfirmation))
	between(v, "checkout.auto_cancel_unconfirmed_hours", c.AutoCancelHours, 1, 168)
	between(v, "checkout.risk.cod_amount_over", c.Risk.CODAmountOver, 0, 1<<63-1)
	between(v, "checkout.risk.new_phone_amount_over", c.Risk.NewPhoneAmountOver, 0, 1<<63-1)
	between(v, "checkout.risk.max_orders_per_hour", c.Risk.MaxOrdersPerHour, 1, 100)
	between(v, "checkout.sms_daily_cap", c.SMSDailyCap, 10, 10000) // 0 hole shob OTP bondho
	between(v, "checkout.return_window_days", c.ReturnWindowDays, 0, 30)

	between(v, "inventory.expiry_alert_days", d.Inventory.ExpiryAlertDays, 0, 365)

	m := d.Marketplace
	v.enum("marketplace.delivery_charge_mode", m.DeliveryChargeMode,
		m.DeliveryChargeMode == "per_order" || m.DeliveryChargeMode == "per_vendor")
	between(v, "marketplace.default_commission_bps", m.DefaultCommissionBps, 0, 10000)

	if h := d.Homepage; h != nil {
		v.localized("homepage.announcement", h.Announcement, 200, false)
		if len(h.Banners) > 10 {
			v.add("homepage.banners", "too_many")
		}
		for i := range h.Banners {
			bn, path := &h.Banners[i], "homepage.banners."+strconv.Itoa(i)
			if bn.ImageKey == "" {
				v.add(path+".image_key", "required")
			} else {
				v.key(path+".image_key", bn.ImageKey)
			}
			v.localized(path+".alt", bn.Alt, 200, false)
			v.link(path+".link", &bn.Link, true)
		}
		v.slugs("homepage.featured_category_slugs", h.FeaturedCategorySlugs)
		v.slugs("homepage.featured_product_slugs", h.FeaturedProductSlugs)
	}
	if s := d.SEO; s != nil {
		v.localized("seo.title", s.Title, 200, false)
		v.localized("seo.description", s.Description, 500, true)
		v.imageKey("seo.og_image_key", &s.OGImageKey)
	}
	if in := d.Integrations; in != nil { // Phase 2
		if optional(&in.FacebookPixelID) != nil {
			v.add("integrations.facebook_pixel_id", "invalid")
		}
		if optional(&in.GA4ID) != nil {
			v.add("integrations.ga4_id", "invalid")
		}
	}
	for kind, p := range d.Policies {
		if !slices.Contains(PolicyKinds, kind) {
			v.add("policies."+kind, "invalid")
		}
		v.localized("policies."+kind, p, 20000, true)
	}
}

// optional: "" → nil.
func optional(s **string) *string {
	if *s != nil && **s == "" {
		*s = nil
	}
	return *s
}

// text: dairgho (rune) ar control character; multiline hole \n, \r, \t chole.
func (v *validator) text(path, s string, max int, multiline bool) bool {
	switch {
	case utf8.RuneCountInString(s) > max:
		v.add(path, "too_long")
	case strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) && !(multiline && strings.ContainsRune("\n\r\t", r))
	}):
		v.add(path, "invalid")
	default:
		return true
	}
	return false
}

func (v *validator) optionalText(path string, s **string, max int) {
	if p := optional(s); p != nil {
		v.text(path, *p, max, false)
	}
}

func (v *validator) localized(path string, m localized, max int, multiline bool) {
	for locale, s := range m {
		if locale != "bn" && locale != "en" {
			v.add(path+"."+locale, "invalid")
			continue
		}
		v.text(path+"."+locale, s, max, multiline)
	}
}

func (v *validator) enum(path, s string, ok bool) {
	switch {
	case s == "":
		v.add(path, "required")
	case !ok:
		v.add(path, "invalid")
	}
}

func between[T int | int64](v *validator, path string, n *T, min, max T) {
	switch {
	case n == nil:
		v.add(path, "required")
	case *n < min || *n > max:
		v.add(path, "out_of_range")
	}
}

func (v *validator) phone(path string, s **string) {
	if p := optional(s); p != nil {
		n, err := phone.Normalize(*p)
		if err != nil {
			v.add(path, "invalid_phone")
			return
		}
		*s = &n
	}
}

func (v *validator) imageKey(path string, s **string) {
	if p := optional(s); p != nil {
		v.key(path, *p)
	}
}

func (v *validator) key(path, key string) {
	if !storage.ShopImageKey(v.shopID, key) {
		v.add(path, "invalid")
	}
}

// link (9.2 v1.5, 12.2): `https://` + host; relative hole `/...` o. `//`, `\`, control character na: browser
// `/\evil.com` ke `//evil.com` dhore. Website er `safeLink` render e abar dekhe.
func (v *validator) link(path string, s **string, relative bool) {
	p := optional(s)
	if p == nil || !v.text(path, *p, 500, false) {
		return
	}
	l := *p
	u, err := url.Parse(l)
	ok := err == nil && !strings.Contains(l, `\`)
	if ok && !strings.HasPrefix(l, "https://") {
		ok = relative && strings.HasPrefix(l, "/") && !strings.HasPrefix(l, "//") && u.Host == ""
	} else if ok {
		ok = u.Hostname() != ""
	}
	if !ok {
		v.add(path, "invalid")
	}
}

// slugs: shudhu format (7.7); category ba product ache kina dekhe na.
func (v *validator) slugs(path string, slugs []string) {
	if len(slugs) > 12 {
		v.add(path, "too_many")
	}
	for i, s := range slugs {
		if len(s) > 80 || !slugRE.MatchString(s) || slices.Contains(slugs[:i], s) {
			v.add(path+"."+strconv.Itoa(i), "invalid")
		}
	}
}

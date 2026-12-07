// Package notify: customer ke SMS (8.17 er sms.send job). APP_ENV=local e SMS na pathiye log e (8.2 step 4);
// onno env e log mode hoy-i na, tai production e OTP log e jay na. Provider (shop_credentials) M12 er age (16.1).
//
// Feature doc: docs/features/jobs.md (admin override er niyom: docs/features/store-settings.md)
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"vendrix/backend/internal/alert"
	"vendrix/backend/internal/jobs"
	"vendrix/backend/internal/phone"
)

// SMS: ek shop er hoye ek phone e lekha pathay. Provider bodlano shohoj rakhte interface (16.1).
type SMS interface {
	Send(ctx context.Context, shopID int64, phone, text string) error
}

// ErrNoProvider: local chhara env e SMS provider ekhono nai; sms.send job retry kore, shesh e failed ar alert.
var ErrNoProvider = errors.New("SMS provider nai (M4)")

// NewSMS: env onujayi sender.
func NewSMS(env string, log *slog.Logger) SMS {
	if env == "local" {
		return logSMS{log}
	}
	return noProvider{}
}

type logSMS struct{ log *slog.Logger }

func (l logSMS) Send(_ context.Context, shopID int64, to, text string) error {
	l.log.Info("sms (local, pathano hoyni)", "shop_id", shopID, "phone", phone.Mask(to), "text", text)
	return nil
}

type noProvider struct{}

func (noProvider) Send(context.Context, int64, string, string) error { return ErrNoProvider }

// OTP: OTPSource er result. Locale customer er users.locale (user na thakle khali, tai bn); Override shop er
// translations e sms.otp, locale → lekha (8.16).
type OTP struct {
	Phone, Code, Locale string
	Override            map[string]string
}

// OTPSource (8.2 step 4, v1.19): OTP job er payload ({otp_id, nonce, ct}) theke phone, code, locale ar
// override; auth dey (key, otp_codes ar users notify jane na).
type OTPSource func(ctx context.Context, shopID, otpID int64, nonce, ct []byte) (OTP, error)

// SendSMSJob: sms.send job er handler; payload {"phone": E.164, "text": ...}, ba OTP hole {otp_id, nonce, ct}.
// Done hole worker payload {} kore (8.17).
func SendSMSJob(s SMS, otp OTPSource) jobs.Handler {
	return func(ctx context.Context, j jobs.Job) error {
		var p struct {
			Phone string `json:"phone"`
			Text  string `json:"text"`
			OTPID int64  `json:"otp_id"`
			Nonce []byte `json:"nonce"`
			CT    []byte `json:"ct"`
		}
		if err := json.Unmarshal(j.Payload, &p); err != nil {
			return fmt.Errorf("sms.send payload: %w", err)
		}
		if p.OTPID != 0 {
			if otp == nil {
				return errors.New("sms.send: OTP payload, kintu OTPSource nai")
			}
			o, err := otp(ctx, j.ShopID, p.OTPID, p.Nonce, p.CT)
			if err != nil {
				return fmt.Errorf("sms.send otp %d: %w", p.OTPID, err)
			}
			p.Phone, p.Text = o.Phone, OTPText(o.Locale, o.Override, o.Code)
		}
		if p.Phone == "" || p.Text == "" {
			return errors.New("sms.send payload e phone ba text nai")
		}
		return s.Send(ctx, j.ShopID, p.Phone, p.Text)
	}
}

// otpDefault (8.16 v1.19): sms.otp er default; bn UCS-2 te ek SMS (≤ 70 unit), en GSM-7 e (≤ 160).
// TestOTPTemplateLength dhore.
var otpDefault = map[string]string{
	"bn": "আপনার কোড {code}। ৫ মিনিট চলবে, কাউকে বলবেন না।",
	"en": "Your code is {code}. Valid for 5 minutes. Do not share it.",
}

// OTPText: 9.8 er kram override[locale] → default[locale] → override[bn] → default[bn]; {code} chhara
// lekha bad, karon code chhara OTP SMS kaje lage na.
func OTPText(locale string, override map[string]string, code string) string {
	for _, t := range []string{override[locale], otpDefault[locale], override["bn"], otpDefault["bn"]} {
		if strings.Contains(t, "{code}") {
			return strings.ReplaceAll(t, "{code}", code)
		}
	}
	return strings.ReplaceAll(otpDefault["bn"], "{code}", code)
}

// orderDefault (8.16, 8.19 item 7): order SMS er default; bn ≤ 134 unit (2 part), en ≤ 160.
// TestOrderSMSTemplateLength dhore.
var orderDefault = map[string]map[string]string{
	"sms.order_placed": {
		"bn": "{shop}: অর্ডার {number} পেয়েছি। দেখুন {link}",
		"en": "{shop}: Order {number} received. View: {link}",
	},
	"sms.order_confirm": {
		"bn": "{shop}: অর্ডার {number} কনফার্ম করুন: {link}",
		"en": "{shop}: Please confirm order {number}: {link}",
	},
	"sms.cancelled": {
		"bn": "{shop}: অর্ডার {number} বাতিল হয়েছে।",
		"en": "{shop}: Order {number} has been cancelled.",
	},
	"sms.shipped": {
		"bn": "{shop}: {number} পাঠানো হয়েছে{tracking}। {link}",
		"en": "{shop}: Order {number} has shipped{tracking}. Track: {link}",
	},
	"sms.delivered": { // bn e "অর্ডার" na: review link lomba, 2 part e dhore na
		"bn": "{shop}: {number} ডেলিভারি হয়েছে। রিভিউ দিন {link}",
		"en": "{shop}: Order {number} delivered. Review: {link}",
	},
	"sms.total_changed": {
		"bn": "{shop}: ওজন অনুযায়ী অর্ডার {number} এর মোট দাম {total}।",
		"en": "{shop}: Order {number} final total after weighing: {total}.",
	},
	"sms.paid": {
		"bn": "{shop}: অর্ডার {number} এর পেমেন্ট পেয়েছি {total}।",
		"en": "{shop}: Payment received for order {number}: {total}.",
	},
	"sms.refund": {
		"bn": "{shop}: অর্ডার {number} এর {total} ফেরত দেওয়া হয়েছে।",
		"en": "{shop}: Refund of {total} sent for order {number}.",
	},
}

// OrderText: OTPText er kram (9.8); {number} ar (link thakle) {link} chhara lekha bad, karon oi SMS kaje lage na.
func OrderText(key, locale string, override map[string]string, shop, number, link string) string {
	return orderText(key, locale, override, "{shop}", shop, "{number}", number, "{link}", link)
}

// TotalText (8.16 v1.42): sms.total_changed.
func TotalText(locale string, override map[string]string, shop, number string, total int64) string {
	return AmountText("sms.total_changed", locale, override, shop, number, total)
}

// AmountText (8.16): {shop} {number} {total} er SMS; {number} ar {total} chhara lekha bad.
func AmountText(key, locale string, override map[string]string, shop, number string, amount int64) string {
	return orderText(key, locale, override, "{shop}", shop, "{number}", number, "{total}", taka(amount, locale))
}

// ShippedText (8.16, 11.7 item 5): sms.shipped; tracking thakle " (code)". Tracking diye fitsSMS er shima chhariye
// gele tracking chhara (SMS 2 part er beshi na; link e order page).
func ShippedText(locale string, override map[string]string, shop, number, link, tracking string) string {
	if tracking != "" {
		t := orderText("sms.shipped", locale, override, "{shop}", shop, "{number}", number, "{link}", link, "{tracking}", " ("+tracking+")")
		if fitsSMS(t) {
			return t
		}
	}
	return orderText("sms.shipped", locale, override, "{shop}", shop, "{number}", number, "{link}", link, "{tracking}", "")
}

// fitsSMS (8.16): puro printable ASCII (backtick chhara) hole GSM-7 e ≤ 160 unit, jekhane extension character 2
// unit; na hole UCS-2, ≤ 134 UTF-16 unit. ponytail: GSM-7 er non-ASCII (é, £) ar newline UCS-2 dhora (kora dike).
func fitsSMS(t string) bool {
	n := 0
	for _, r := range t {
		if r < 0x20 || r > 0x7e || r == '`' {
			return len(utf16.Encode([]rune(t))) <= 134
		}
		n++
		if strings.ContainsRune(`[]\^|~{}`, r) {
			n++
		}
	}
	return n <= 160
}

// orderText: kv = placeholder, value jora ({shop} prothom); {shop} chhara khali na emon protiti placeholder lekha te lagbe.
func orderText(key, locale string, override map[string]string, kv ...string) string {
	def := orderDefault[key]
	r := strings.NewReplacer(kv...)
	for _, t := range []string{override[locale], def[locale], override["bn"]} {
		ok := t != ""
		for i := 2; i < len(kv); i += 2 {
			ok = ok && (kv[i+1] == "" || strings.Contains(t, kv[i]))
		}
		if ok {
			return r.Replace(t)
		}
	}
	return r.Replace(def["bn"])
}

// smsRequired (8.16 v1.54): admin je sms.* key override korte pare ar tar lagbei placeholder. {shop} otp chhara
// ichchha; onno {...} chole na. Notun key (orderDefault) ekhaneo jog koro.
var smsRequired = map[string][]string{
	"sms.otp":           {"{code}"},
	"sms.order_placed":  {"{number}", "{link}"},
	"sms.order_confirm": {"{number}", "{link}"},
	"sms.cancelled":     {"{number}"},
	"sms.shipped":       {"{number}", "{link}", "{tracking}"},
	"sms.total_changed": {"{number}", "{total}"},
	"sms.paid":          {"{number}", "{total}"},
	"sms.refund":        {"{number}", "{total}"},
	"sms.delivered":     {"{number}", "{link}"},
}

var placeholderRE = regexp.MustCompile(`\{[^{}]*\}`)

// SMSDefaults: editable sms.* key → Go default (locale "bn" ba "en").
func SMSDefaults(locale string) map[string]string {
	out := map[string]string{"sms.otp": otpDefault[locale]}
	for key, t := range orderDefault {
		out[key] = t[locale]
	}
	return out
}

// CheckSMS (8.16 v1.54): sms.* override er bhul ("missing_placeholder", "invalid", "too_long"), thik hole "".
// key SMSDefaults er, shop = locale e shop er naam. Namuna man (13 number, 60 link, " (12)" tracking, lakh total)
// boshiye (sms.delivered er link "/review" shoho 67, v1.71): otp ≤ 70 UTF-16 unit, baki fitsSMS, karon beshi hole SMS er khoroch bare.
func CheckSMS(key, locale, value, shop string) string {
	required := smsRequired[key]
	for _, p := range required {
		if !strings.Contains(value, p) {
			return "missing_placeholder"
		}
	}
	for _, p := range placeholderRE.FindAllString(value, -1) {
		if !slices.Contains(required, p) && (p != "{shop}" || key == "sms.otp") {
			return "invalid"
		}
	}
	link := "https://" + strings.Repeat("x", 52)
	if key == "sms.delivered" {
		link += "/review"
	}
	t := strings.NewReplacer("{shop}", shop, "{code}", "123456", "{number}", "SBORG-1000001",
		"{link}", link, "{tracking}", " (123456789012)",
		"{total}", taka(12345650, locale)).Replace(value)
	if key == "sms.otp" && len(utf16.Encode([]rune(t))) > 70 || !fitsSMS(t) {
		return "too_long"
	}
	return ""
}

// taka (8.16 v1.42): poisha → "৳1,23,456.50" (en e "Tk ", GSM-7 e ৳ nai); lakh-style comma, poisha 0 hole doshomik na.
func taka(poisha int64, locale string) string {
	d := strconv.FormatInt(poisha/100, 10)
	out := d[max(len(d)-3, 0):]
	for d = d[:max(len(d)-3, 0)]; d != ""; d = d[:max(len(d)-2, 0)] {
		out = d[max(len(d)-2, 0):] + "," + out
	}
	if p := poisha % 100; p != 0 {
		out += fmt.Sprintf(".%02d", p)
	}
	if locale == "en" {
		return "Tk " + out
	}
	return "৳" + out
}

// SecurityAlertJob (8.17 alert.security, Q9): slog.Warn (payload e phone mask) ar webhook. Webhook e shudhu ei
// field gulo: phone (mask-o) ba notun field nije theke bairer service e jay na (12.2). event chhara payload
// credential bodol er (11.8 item 9).
func SecurityAlertJob(log *slog.Logger, hook *alert.Webhook) jobs.Handler {
	return func(ctx context.Context, j jobs.Job) error {
		log.WarnContext(ctx, "security alert", "job_id", j.ID, "shop_id", j.ShopID, "payload", string(j.Payload))
		var p struct {
			Event     string `json:"event"`
			Provider  string `json:"provider"`
			StaffID   int64  `json:"staff_id"`
			ByStaffID int64  `json:"by_staff_id"`
			Count     int64  `json:"count"`
			Cap       int64  `json:"cap"`
		}
		if err := json.Unmarshal(j.Payload, &p); err != nil {
			return fmt.Errorf("alert.security payload: %w", err)
		}
		if p.Event == "" {
			p.Event = "credential_changed"
		}
		text := fmt.Sprintf("security: %s (shop %d)", p.Event, j.ShopID)
		for _, f := range []struct {
			name string
			v    int64
		}{{"staff_id", p.StaffID}, {"by_staff_id", p.ByStaffID}, {"count", p.Count}, {"cap", p.Cap}} {
			if f.v != 0 {
				text += fmt.Sprintf(" %s=%d", f.name, f.v)
			}
		}
		if p.Provider != "" {
			text += " provider=" + p.Provider
		}
		return hook.Send(ctx, text)
	}
}

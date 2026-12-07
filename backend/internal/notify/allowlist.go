package notify

import (
	"context"
	"log/slog"
	"slices"

	"vendrix/backend/internal/phone"
)

type allowSMS struct {
	next  SMS
	allow []string
	log   *slog.Logger
}

// Allowlist (13.1, 13.5 SMS_ALLOWLIST): staging e asol customer er number e SMS jate na jay, tai shudhu list er
// number e next; baki skip (job done, retry na). Khali list e kichu jay na. Onno env e next-i.
func Allowlist(next SMS, env string, allow []string, log *slog.Logger) SMS {
	if env != "staging" {
		return next
	}
	return allowSMS{next, allow, log}
}

func (a allowSMS) Send(ctx context.Context, shopID int64, to, text string) error {
	if !slices.Contains(a.allow, to) {
		a.log.Info("sms skip: SMS_ALLOWLIST e nai", "shop_id", shopID, "phone", phone.Mask(to))
		return nil
	}
	return a.next.Send(ctx, shopID, to, text)
}

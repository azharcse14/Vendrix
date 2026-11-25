# Store settings

Design: 9.2, 9.3, 11.8 · Milestone: M8 · Code: `backend/internal/shop`

## Ki kore

Admin er pathano settings document jachai ar theme er kom contrast er warning (M8 step 1). Ekhono kono route ei duita dake na; draft/publish API step 2 e.

## Kivabe kaj kore

1. `ValidateSettings(shopID, raw)` (`validate.go`): typed `document` e strict decode (ochena key, object chhara JSON, pore ar kichu → fail).
2. Protiti field er niyom; phone `phone.Normalize`, optional string `""` → bad.
3. Thik hole struct abar marshal kora JSON (raw body na); na hole `nil` ar `fields` (dotted path → `required`, `invalid`, `too_long`, `too_many`, `out_of_range`, `invalid_phone`). Decode er bhul e type error er field, na hole `draft`.
4. `ContrastWarnings(colors)` (`contrast.go`): 5 rong theke `surface`, `on-primary`, `on-accent`; 6 jora 4.5 er niche hole `theme.low_contrast`. Save atkay na.

## Code er map

Ei kram e poro:

| File → function | Ki kore |
|---|---|
| `backend/internal/shop/validate.go` → `ValidateSettings`, `document`, `validator` | 9.2 er niyom ar normalize |
| `backend/internal/shop/contrast.go` → `ContrastWarnings`, `contrastRatio`, `mixColor` | 9.3 er contrast (shared Dart er sathe ek, [theme.md](theme.md)) |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| Strict decode; block, enum, range, dairgho, control character, image key `shops/{ei shop}/`, phone normalize, `""` → bad, na thaka optional block banano hoy na; 3 preset er default ar `policies` chhara purono shape pass; `order.Settings` e porano jay (9.2 v1.54) | `ValidateSettings` | `TestSettingsValidate` |
| Banner link `/...` ba `https://`, social shudhu `https://`; `//`, `\`, control character, `javascript:` na (9.2 v1.5, 14.2 test 37) | `validator.link` | `TestSettingsLinkValidation` |
| 6 jora, ratio ar mix shared Dart er sathe ek (9.3) | `ContrastWarnings` | `TestContrastWarnings` |

## Data

`shop_settings.draft`, `published` (9.2); ei step e kono SQL nai.

## Bhul hole ki hoy

- Ekadhik bhul field ek shathe ferot; ek path e prothom code.
- `checkout.payment_methods` e `sslcommerz` M10 porjonto `invalid` (9.2 er udahoron e thakleo).
- `shop create` naam er dairgho dekhe na; 100 er beshi hole admin ke draft save e naam choto korte hobe.

## Bodlanor age mone rakho

- Notun setting: `document` e field na dile save `400`; M10 (`sslcommerz`), M11 (`faq`) validator barabe. Purono history jeno pass kore, na hole rollback bhange.
- `checkout`, `inventory` er key er type `order.Settings`, `smsCap`, dashboard pore.
- Contrast formula bodlale `tokens.dart` ar duita test er vector eksathe. Font list 9.6, feature key 5.3.

## Proshno-uttor

- **Raw body keno save hoy na?** Go key er case dhore na (`OTP_Mode`), DB er `->>` dhore.

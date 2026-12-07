# Store settings

Design: 3.5, 7.2, 7.7, 8.16, 9.2, 9.3, 9.8, 11.8, 13.5 · Milestone: M8 · Code: `backend/internal/shop`

## Ki kore

Owner/admin settings er draft save kore (theme er kom contrast e warning shoho), publish korle website e jay, history dekhe, purono version e ferot jay, publish er age draft er preview link banay, ar UI ar SMS er lekha override kore (M8 step 1-5). Logo, banner, OG er chobi `POST /api/admin/uploads` diye tole (step 6, [media.md](media.md)), draft e `storage_key` boshay. Owner er SMS, payment, courier secret er API (step 7) alada doc e: [credentials.md](credentials.md). Admin screen er kaj cholche (step 10-15). Website preview link khule draft dekhay (step 8, niche ar [website.md](website.md)). Admin er Dart model ar repository `packages/shared` e ([api-client.md](api-client.md)).

## Kivabe kaj kore

1. `ValidateSettings(shopID, raw)` (`validate.go`): typed `document` e strict decode (ochena key, object chhara JSON, pore ar kichu → fail).
2. Protiti field er niyom; phone `phone.Normalize`, optional string `""` → bad.
3. Thik hole struct abar marshal kora JSON (raw body na); na hole `nil` ar `fields` (dotted path → `required`, `invalid`, `too_long`, `too_many`, `out_of_range`, `invalid_phone`). Decode er bhul e type error er field, na hole `draft`.
4. `ContrastWarnings(colors)` (`contrast.go`): 5 rong theke `surface`, `on-primary`, `on-accent`; 6 jora 4.5 er niche hole `theme.low_contrast`. Save atkay na.

Admin API (7.7; `admin.go` → `service.go` → `store.go`). Session → `RequireRole("owner","admin")`; shop shudhu session theke. Response `no-store`.

| Request | Kaj |
|---|---|
| `GET /api/admin/settings` | `{draft, published, version, updated_at}`; `updated_at` opaque string |
| `PUT /api/admin/settings/draft {draft, updated_at}` | `saveDraft`: validate, normalize kora draft save, `{draft, updated_at, warnings}`; `published` ar `version` bodlay na |
| `POST /api/admin/settings/publish {updated_at}` | `publish` → `goLive` (source = draft) → `{version, updated_at}` |
| `GET /api/admin/settings/history` | `{items: [{version, created_at, staff_name}]}`, notun age, shesh 50 |
| `POST /api/admin/settings/rollback {version, updated_at}` | `rollback` → `goLive` (source = oi history row er data) |
| `POST /api/admin/settings/preview-token` | `issuePreview`: audit, `{url, expires_at}`; `url` = `https://<primary domain>/_/preview?token=`, 30 minute |

Preview (`preview.go`). Token `base64url({shop_id, staff_id, exp}) . base64url(HMAC-SHA256(PREVIEW_SECRET, "preview:" + payload))`; DB te rakha hoy na. Public `GET /api/settings/preview?token=` (`ShopFromHost` → rate limit → `Preview`): `verifyPreview` (signature, `exp`) → token er shop = host er shop → `draftForStaff` (staff ekhono active owner/admin) → draft er `PublicSettings` (`GET /api/settings` er whitelist), `no-store`.

Website er dik: `/_/preview?token=` cookie `preview` (30 minute) boshay; cookie thakle Jaspr server protiti page e upor er API theke draft ane (settings cache chhara) ar banner, `noindex` shoho dekhay; `?off=1` e bondho, API `404` e published. Bistarito [website.md](website.md) item 14.

Translation (`GET /api/translations` er admin dik; owner/admin, `no-store`):

| Request | Kaj |
|---|---|
| `GET /api/admin/translations?locale=bn\|en` | `{overrides, sms_defaults}`; `sms_defaults` = editable `sms.*` er Go default (`notify.SMSDefaults`) |
| `PUT /api/admin/translations/{locale}/{key} {value}` | `setTranslation` → `204` |
| `DELETE /api/admin/translations/{locale}/{key}` | `deleteTranslation`, default e ferot → `204` |

`translationTarget`: locale bn/en; key `bhag.jinish` (`translationKeyRE`, max 100), `admin.*` na, `sms.*` shudhu Go er jana key (`notify.SMSDefaults`); baki UI key Go jachai kore na (9.8). Value trim, 1–1000 rune, newline chhara control character na. `writeTranslation`: ek tx e `shop_settings` row `FOR UPDATE` → `sms.*` hole `notify.CheckSMS` (shop er naam ar namuna man boshiye) → upsert ba delete → `version + 1` (`updated_at` na) → audit. Website notun `version` dekhe lekha ane; publish lage na.

Settings er protiti write `writeTx`: ek tx e `shop_settings` row `FOR UPDATE` → `updated_at` string milano (na mille `409`) → kaj → audit. `goLive`: source abar validate → ager `published` (tar version shoho) `settings_history` te → `published` = `draft` = data, `version + 1` → `shops.name` = `branding.name` → `batch_expiry` off theke on hole `inventory.Reconcile` ([inventory.md](inventory.md)), komano poriman audit er `after.batch_reduced` e. Website `GET /api/settings/version` e notun version dekhe notun settings ane ([website.md](website.md)).

## Code er map

Ei kram e poro:

| File → function | Ki kore |
|---|---|
| `backend/internal/shop/admin.go` → `AdminRoutes`, `AdminSettings`, `SaveDraft`, `Publish`, `History`, `Rollback`, `AdminTranslations`, `SetTranslation`, `DeleteTranslation`, `reply`, `noContent` | Route, role, JSON, error code |
| `backend/internal/shop/service.go` → `writeTx`, `saveDraft`, `publish`, `rollback`, `goLive`, `stamp` | Lock, conflict, publish/rollback er niyom, audit |
| `backend/internal/shop/service.go` → `translationTarget`, `setTranslation`, `deleteTranslation`, `writeTranslation` | Translation er niyom, version, audit; SQL `store.go` er `translation`, `upsertTranslation`, `removeTranslation`, `bumpVersion`, `shopName` |
| `backend/internal/notify/notify.go` → `SMSDefaults`, `CheckSMS`, `smsRequired` | `sms.*` er editable key, default, placeholder ar dairgho |
| `backend/internal/shop/store.go` → `lockSettings`, `updateDraft`, `updatePublished`, `insertHistory`, `historyData`, `history`, `changedBlocks` | SQL |
| `backend/internal/shop/validate.go` → `ValidateSettings`, `document`, `validator` | 9.2 er niyom ar normalize; image key `storage.ShopImageKey` ([media.md](media.md)) |
| `backend/internal/shop/contrast.go` → `ContrastWarnings`, `contrastRatio`, `mixColor` | 9.3 er contrast (shared Dart er sathe ek, [theme.md](theme.md)) |
| `backend/internal/shop/preview.go` → `PreviewToken`, `Preview`, `issuePreview`, `previewSettings`, `signPreview`, `verifyPreview` | Preview token ar draft; SQL `store.go` er `primaryDomain`, `draftForStaff` |
| `website/lib/services/preview.dart` → `previewEntry`, `previewDraft` | Website er `/_/preview`, cookie ar draft ana |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| Strict decode; block, enum, range, dairgho, control character, image key `shops/{ei shop}/`, phone normalize, `""` → bad, na thaka optional block banano hoy na; 3 preset er default ar `policies` chhara purono shape pass; `order.Settings` e porano jay (9.2 v1.54) | `ValidateSettings` | `TestSettingsValidate` |
| Banner link `/...` ba `https://`, social shudhu `https://`; `//`, `\`, control character, `javascript:` na (9.2 v1.5, 14.2 test 37) | `validator.link` | `TestSettingsLinkValidation` |
| 6 jora, ratio ar mix shared Dart er sathe ek (9.3) | `ContrastWarnings` | `TestContrastWarnings` |
| Draft: normalize kore save, warning, `published`/`version` bodlay na; purono ba na dewa `updated_at` `409`; bhul draft, link, onno shop er image key `400` ar kichu bodlay na; ek shathe 8 save e ekta (7.7, 11.8 item 1, 14.2 test 37) | `saveDraft`, `writeTx` | `TestSettingsDraftIntegration` |
| Publish: `version + 1`, ager published history te, `shops.name`, na bodlano draft o; bhul draft `400`; ek shathe duita te ekta (3.5, 11.8 item 2) | `publish`, `goLive` | `TestSettingsPublishIntegration` |
| Rollback: history data `published` ar `draft` e; `409`, ochena ba onno shop er version `404`, ajker validator e fail `400`; history shesh 50, `staff_name` null hote pare (7.7, 11.8 item 2) | `rollback`, `history` | `TestSettingsRollbackIntegration` |
| `batch_expiry` off → on: oi tx e batch reconcile, audit `batch_reduced` (11.8 item 5) | `goLive` | `TestSettingsBatchReconcileIntegration`, `TestSettingsReconcilePackRaceIntegration` |
| Audit: shudhu `version` ar bodlano block, document na (11.8 item 2, v1.55) | `writeTx`, `changedBlocks` | `TestSettingsDraftIntegration`, `TestSettingsPublishIntegration`, `TestSettingsRollbackIntegration` |
| Admin sudhu session er shop er draft, history, version, translation dekhe ar bodlay (Rule 3) | `AdminRoutes` | `TestSettingsIsolationIntegration` |
| Shudhu owner/admin (11.2) | `AdminRoutes` | `TestAdminRouteRoles` |
| Translation list, set, delete: value trim; protiti bodle `version + 1`, `updated_at` na (publish e conflict na); na thaka row delete e kichu na; bhul locale, key (`admin.*`, ochena `sms.*`), value `400` ar kichu bodlay na (7.7, 11.8 item 1, 8) | `setTranslation`, `deleteTranslation`, `writeTranslation` | `TestAdminTranslationIntegration` |
| `sms.*` override: required placeholder (`missing_placeholder`), onno `{...}` `invalid`, namuna man boshiye `otp` ≤ 70, baki ≤ 134 UTF-16 ba printable ASCII ≤ 160 GSM-7 unit (extension character 2, backtick UCS-2); Go er default pass kore (8.16 v1.54, v1.60); namuna link 60, `sms.delivered` e 67 (v1.71) | `notify.CheckSMS` | `TestCheckSMS`, `TestAdminTranslationIntegration` |
| Translation audit: `entity_type` `translation`, `entity_id` NULL, `before`/`after` `{locale, key, value}` (11.8 item 8, v1.57) | `writeTranslation` | `TestAdminTranslationIntegration` |
| Preview link: primary domain, 30 minute, `no-store`, audit `settings.preview` data chhara (7.7, 11.8 item 3) | `issuePreview` | `TestPreviewTokenIntegration` |
| Preview: shudhu public whitelist, `no-store`; signature, expiry, token er shop != host er shop, staff inactive ba owner/admin na: ekoi `404`; token log e na (7.2, 11.8 item 3, 12.2) | `previewSettings`, `Preview` | `TestPreviewTokenIntegration` |
| Website preview: cookie, banner, `noindex`, draft settings cache e na, `404` e cookie muche (10.3, 11.8 item 3, 14.2 test 24) | `previewEntry`, `previewDraft`, `resolvePage` | `website/test/server/cache_control_test.dart` → `group('Preview flow (10.3, 11.8 item 3, 14.2 test 24)')` |
| `PREVIEW_SECRET` lagbe (32+), `local` chhara `local-only` value na (13.5) | `config.Load` ([server.md](server.md)) | `TestLoadRejects`, `TestRejectExampleSecrets` |

## Data

`shop_settings` (`draft`, `published`, `version`, `updated_by`, `updated_at`); `settings_history` (`version` = bodle jaoa published er, `data`, `created_by`/`created_at` = ke ar kokhon bodlalo; `shop_app` UPDATE korte pare na); `shops.name`; `audit_logs` (`settings.draft|publish|rollback`, `entity_type` `settings`, `entity_id` shop id, `after.changed`, `after.batch_reduced` `[{variant_id, qty}]` shudhu komle; `settings.preview` e `before`/`after` nai; `translation.set|delete`, upore); `translations` (`shop_id`, `locale`, `key`, `value`); `shop_domains` (primary), `staff` (`is_active`, `role`); `inventory_batches.quantity_remaining` (reconcile); `001_init.sql`.

## Bhul hole ki hoy

- Rollback e `400 fields`: purono version er bhul, tai admin ekhonkar draft er field e dekhay na (shudhu `error.validation_failed`); history row er tarikh = je version bodle gelo tar bodlanor shomoy.
- `409 settings_conflict`: onno keu majhe save, publish ba rollback koreche (ba `updated_at` pathano hoyni); abar `GET`.
- `404 not_found`: history te oi version nai (ekhon er version o history te thake na). Preview e je kono fail o eta, karon bola hoy na: link purono (30 minute), onno shop er domain, staff deactivate ba role bodol, ba `PREVIEW_SECRET` bodlano. Admin notun link nebe.
- Translation e `400 fields.locale|key|value`; `value`: `required`, `too_long`, `invalid`, `missing_placeholder`.
- Body 1 MB er beshi `413`; JSON bhul ba ochena body field `400 fields.body`.
- Ekadhik bhul field ek shathe ferot; ek path e prothom code.
- `checkout.payment_methods`: `cod`, `sslcommerz` er khali na, duplicate chhara list. `sslcommerz` thakle publish ar rollback e shop er credential row lagbe, na hole `400` `fields.checkout.payment_methods` (draft save chole; `goLive`, `TestSettingsOnlinePaymentIntegration`; [payment.md](payment.md)).
- `shop create` naam er dairgho dekhe na; 100 er beshi hole admin ke draft save e naam choto korte hobe.

## Bodlanor age mone rakho

- `shop_settings` e notun write hole `updated_at` bodlabe kina bhabo: translation save `version` barae, `updated_at` na (11.8 item 1). Tai history er `version` e faak thake.
- Notun `sms.*` template: `notify` er `orderDefault` ar `smsRequired` duitay (`TestCheckSMS` key list dhore). Namuna man (`CheckSMS`) choto korle asol SMS shimar beshi hote pare.
- SMS er dairgho shudhu save er shomoy dekha hoy: pore shop er naam boro hole purono override beshi part er SMS hote pare.
- UI key er placeholder server dekhe na; admin screen warning dibe (step 14).
- `updated_at` `clock_timestamp()`; `now()` dile lock e opekkha kora tx purono man likhte pare.
- Notun setting: `document` e field na dile save `400`; `policies` er kind `PolicyKinds` (`faq` shoho). Purono history jeno pass kore, na hole rollback bhange.
- `batch_expiry` on korar notun path `goLive` diye-i; `published` sorasori likhle reconcile bad pore.
- `checkout`, `inventory` er key er type `order.Settings`, `smsCap`, dashboard pore.
- Preview token query te thake: notun log, proxy ba error e URL query likhbe na (Caddy `token` muche, 13.3; `httpx.Log` shudhu route pattern; website `preview:` log e exception er lekha na). Link ta jar kache, meyad porjonto draft dekhte pare; ager link revoke korar upay staff deactivate ba secret bodlano.
- Preview er response `publicKeys` diye chate; draft e notun private key jog korle whitelist e dio na.
- Contrast formula bodlale `tokens.dart` ar duita test er vector eksathe. Font list 9.6, feature key 5.3.

## Proshno-uttor

- **`batch_expiry` on korle batch er sonkha komlo keno?** Off thaka obosthay bikri batch komayni; na komale expire job asol stock theke bad dito. Koto komlo audit log e.
- **Logout korle preview link cholbe?** Haan, meyad porjonto; token session e bandha na, shudhu staff active owner/admin kina dekha hoy (11.8 item 3).
- **Raw body keno save hoy na?** Go key er case dhore na (`OTP_Mode`), DB er `->>` dhore.
- **Rollback korle translation o ferot jay?** Na; translation live, history te nai. Purono lekha audit log e.
- **Rollback er por `null` key nai keno?** Rollback ar publish o normalize kora JSON likhe; na thaka key ar `null` ek.
- **Audit e document nai keno?** Boro (policy); purono published history te ache, draft er majher man rakha hoy na.

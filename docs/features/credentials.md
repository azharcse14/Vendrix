# Shop er credential

Design: 2.2, 3.8, 7.7, 8.17, 11.8 item 9, 12.2, 13.5 · Milestone: M0, M8 · Code: `backend/internal/shop`, `backend/cmd/api`

## Ki kore

Shop er SMS, payment ar courier er secret (API key, password) database er `shop_credentials` e encrypt kore rakhe. Set korar duita rasta: CLI `shop-api credentials set --shop <slug> --provider <provider>` (secret JSON stdin theke), ar admin API `PUT /api/admin/credentials/{provider}` (shudhu owner; screen admin er `/settings/credentials`). API theke secret kokhono ferot jay na; admin shudhu dekhe kon provider set ache ar kokhon bodlalo.

## Kivabe kaj kore

CLI:

1. `run` → `runCredentials` (`cmd/api/main.go`): `set`, `--shop`, `--provider` check; tarpor `config.Load(lookup, config.Credentials)` (`DATABASE_URL`, `CREDENTIALS_KEY` base64 e 32 byte).
2. Stdin theke secret (`MaxSecret`, 64 KB). Stdin, karon argument shell history ar process list e dekha jay.
3. `shop.SetCredential`: secret JSON object kina, `checkSecret` (`sslcommerz` er akar), slug theke `shops.id`, `saveCredential`. Provider er list database er CHECK e.
4. Log e shudhu shop ar provider; secret kothao na. CLI audit ba alert lekhe na.

Admin API (`AdminSession` → `RequireRole("owner")`, shop shudhu session theke):

| Request | Kaj |
|---|---|
| `GET /api/admin/credentials` | `{items: [{provider, updated_at}]}`, provider er kram e, `no-store`; secret column pora-i hoy na |
| `PUT /api/admin/credentials/{provider}` | body-i secret JSON object → `204` |

`PUT` er kram: `PutCredential` age provider (`providers` list, CHECK er eki sat ta), tarpor body (`http.MaxBytesReader`, 64 KB), tarpor object kina (khali ba `{}` na) ar `checkSecret`. `sslcommerz` er akar (8.9): `{"store_id": "...", "store_passwd": "...", "sandbox": true}`; `ParseSSLCommerz`: duita string faka na, `sandbox` boolean-i lagbe; onno provider e akar check nai. `setCredential`: ek tx e `saveCredential` → audit `credential.set` (`entity_type` `credential`, `entity_id` NULL, `after {provider}`) → `alert.security` job (`{provider, staff_id}`, `dedupe_key` nai). Ekta fail korle tinta-i rollback.

Encrypt (`saveCredential`): `auth.Seal` (AES-GCM, random nonce, AAD = `shop_id:provider:key_version`), `(shop_id, provider)` e upsert.

Admin screen (`/settings/credentials`, owner chhara tab ar route nai): provider dropdown (`credentialProviders`; backend er `providers` er copy, test Go file pore hubohu milay) ar JSON textarea; niche set kora provider ar `updated_at`. JSON object na ba khali hole pathay na (lekha thake). Set kora provider e abar dile age confirm (purono secret ferot ase na; "na" hole lekha thake). Pathanor shathe shathe textarea muche (fail holeo) ar notun `TextField` state (Ctrl/Cmd+Z e secret ferot ashe na), secret cubit state ba log e jay na, autocorrect/suggestion/spellcheck bondho. `413`, `400 fields.secret`, `404` er lekha button er upore.

Pora: `shop.Credential(ctx, db, key, shopID, provider)` → plain secret. Shob consumer (M10 SSLCommerz, M12 SMS) eta diye-i; AAD row er `key_version` diye. `notify` `shop` import korte pare na (cycle), tai SMS er jonno `cmd/api` theke func hishebe dite hobe (`auth.SMSCode` er moto).

Udahoron (local): `cd backend && set -a && . ./.env && set +a && echo '{"api_key":"..."}' | go run ./cmd/api credentials set --shop sobujbazar --provider sms`.

SSLCommerz sandbox (local; [payment.md](payment.md)). Secret file user nije banay, repo er baire: `~/sslcommerz.json` = `{"store_id": "<sandbox store id>", "store_passwd": "<sandbox password>", "sandbox": true}`.

```bash
cd backend && set -a && . ./.env && set +a
go run ./cmd/api credentials set --shop sobujbazar --provider sslcommerz < ~/sslcommerz.json && rm ~/sslcommerz.json
cd .. && make dev-seed   # credential thakle payment_methods e sslcommerz jog kore (draft ar published)
```

Tarpor `make run`, `make web`, `make https`. Local er shima: `API_PUBLIC_URL` default `http://127.0.0.1:8080`, tai IPN ashe na (`payment.reconcile` dhore); gateway theke ferar redirect `https://sobujbazar.localhost/...` e jay (port chhara), address bar e `:8443` jog koro. Public URL shoho (IPN) er jonno [infra/README.md](../../infra/README.md) "SSLCommerz".

## Code er map

Ei kram e poro:

| File → function | Ki kore |
|---|---|
| `backend/cmd/api/main.go` → `runCredentials` | CLI |
| `backend/internal/config/config.go` → `Load` (`Serve`, `Credentials`) | `CREDENTIALS_KEY` check |
| `backend/internal/shop/admin.go` → `AdminRoutes`, `Credentials`, `PutCredential`, `bodyOK` | Route, owner role, body ar provider check |
| `backend/internal/shop/credentials.go` → `SetCredential`, `setCredential`, `saveCredential`, `Credential`, `secretObject`, `aad` | Encrypt, save, audit, alert, pora |
| `backend/internal/shop/store.go` → `shopIDBySlug`, `upsertCredential`, `credentialRow`, `credentialList` | SQL |
| `backend/internal/auth/seal.go` → `Seal`, `Open` | AES-GCM (staff TOTP secret o eta use kore) |
| `admin/lib/features/settings/` → `CredentialsCubit`, `credentialProviders`, `CredentialsPage` | Owner er screen |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| AES-GCM, AAD = `shop_id:provider:key_version`; onno row, provider, version ba key e decrypt na (2.2) | `auth.Seal`, `auth.Open`, `aad` | `TestSealOpen` |
| CLI: slug er shop, JSON object, upsert, provider CHECK (3.8) | `SetCredential` | `TestSetCredentialIntegration` |
| `CREDENTIALS_KEY` base64 e 32 byte, `serve` ar CLI duitay; error e key na; `local` chhara `local-only` value na (13.5, 12.2) | `config.Load` | `TestLoadCredentials`, `TestLoadServe`, `TestLoadRejects`, `TestRejectExampleSecrets` |
| CLI er argument (3.8) | `runCredentials` | `TestRun` |
| `PUT` `204` ar upsert, `GET` shudhu `provider`, `updated_at`; ochena provider `404`, 64 KB er beshi `413`, object na ba khali `400 fields.secret` (7.7, 11.8 item 9) | `PutCredential`, `credentialList` | `TestAdminCredentialIntegration` |
| Audit `credential.set` ar `alert.security {provider, staff_id}` ek tx e, protiti `PUT` e (11.8 item 9, v1.59) | `setCredential` | `TestAdminCredentialIntegration` |
| Secret log, audit, job, response ba database e plain na (11.8 item 9, 12.2) | `PutCredential`, `setCredential` | `TestAdminCredentialIntegration` |
| Shudhu owner (11.2) | `AdminRoutes` | `TestAdminRouteRoles`, `TestAdminCredentialIntegration` |
| Owner shudhu nijer shop er row dekhe ar bodlay (Rule 3) | `AdminRoutes`, `credentialList`, `upsertCredential` | `TestSettingsIsolationIntegration` |
| `sslcommerz`: `store_id`, `store_passwd`, boolean `sandbox` na thakle save na, CLI ar API duitay (8.9) | `ParseSSLCommerz`, `checkSecret` | `TestSetCredentialIntegration`, `TestAdminCredentialIntegration` |
| Porar ek-i helper: row er `key_version`, na thakle `ErrNoCredential`, onno row er ciphertext e error (2.2, 11.8 item 9) | `Credential` | `TestCredentialReadIntegration` |
| Screen: write-only, pathanor por muche, object na hole pathay na, `413`/`400`/`404`; tab shudhu owner (11.2, 11.8 item 9) | `CredentialsPage`, `CredentialsCubit`, `SettingsShell` | `admin/test/features/settings/credentials_test.dart` → `submit: object body PUT, lekha muche, list abar`, `JSON object na ba khali: pathay na, lekha thake`, `$name: bhul dekhay, secret tobu muche`, `submit er por Ctrl+Z e secret ferot ase na`, `set kora provider e overwrite: confirm, na bolle PUT nai`, `credential tab: $role`, `provider er list backend er providers er hubohu` |

## Data

`shop_credentials` (`001_init.sql`): `(shop_id, provider)` primary key, `secret_enc`, `nonce`, `key_version`, `updated_at`. `shop_app` er SELECT, INSERT, UPDATE onumoti. Admin `PUT` e `audit_logs` ar `jobs` e o row.

## Bhul hole ki hoy

- CLI: ochena slug `shop "<slug>" nai`; ochena provider database CHECK er error (`provider "<p>": ...`); JSON object na `secret JSON object dao`; 64 KB er beshi error.
- API: `403 forbidden` (owner chhara), `404 not_found` (ochena provider), `413`, `400 fields.secret: invalid`, body pora na gele `400 fields.body`.
- `CREDENTIALS_KEY` nai ba 32 byte na: `serve` ar `credentials set` start e error, key er value error e thake na.
- Pora: set na thakle `ErrNoCredential`; bhul key ba nosto row e decrypt error (shop, provider, version shoho, secret chhara).

## Bodlanor age mone rakho

- `key_version` ekhon shob shomoy 1 (`keyVersion`). Key rotation (13.5) korte ekadhik key (version → key) lagbe; tokhon config, `saveCredential`, `Credential` ar re-encrypt er kaj.
- Notun provider: `001` er CHECK (notun migration), `providers` ar admin er `credentialProviders`, tinta-i.
- `Credential` er ferot value, ba JSON parse er error, log korbe na (error e body er ongsho thakte pare).
- Owner step-up (abar TOTP) nai; M12 e live payment er age (16.1). Totodin audit ar alert-i bhorosha, ar alert M12 porjonto shudhu WARN log.
- Delete API nai; bodlate notun secret `PUT`.
- Terminal e secret type korle screen e dekha jay; file theke dao (`< secret.json`), tarpor file muche dao.

## Proshno-uttor

- **Key harale?** Purono shob credential decrypt hobe na; notun key diye shob provider er secret abar set korte hobe.
- **Alert e `dedupe_key` nai keno?** Ekoi diner porer bodol (hoyto churi kora session er) chapa porto; owner er `PUT` kom.

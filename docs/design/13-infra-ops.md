> ESD design er ongsho · [Suchipotro ar version](README.md) · Shob kaj e age: Section 1.4 ([01-overview.md](01-overview.md))

## 13. Infrastructure, deployment ar operations

### 13.1 Environment

| Environment | Domain | Database | Payment | SMS |
|---|---|---|---|---|
| Local | `localhost` | Docker Compose e Postgres | SSLCommerz sandbox | Log e (pathay na) |
| Staging | `staging.tomarshop.com`, `api.staging...`, `admin.staging...` | Alada | Sandbox | Shudhu team er number |
| Production | `tomarshop.com`, `api.tomarshop.com`, `admin.tomarshop.com` | Asol | Live | Asol |

v1.27: local e o https, production er moto ekoi cookie naam (`__Host-sid`, `__Host-asid`; code e env onujayi naam bodlay na). `__Host-` cookie Chromium shudhu https e rakhe (`http://*.localhost` e `InvalidPrefix`), tai browser e login dekhte `make web` er pashe `make https`: Caddy (`infra/caddy/Caddyfile.local`, `tls internal`) `https://sobujbazar.localhost:8443` → `127.0.0.1:8081`, shudhu loopback e; onno shop host `LOCAL_SHOP_HOSTS`. Header production er moto (13.3): `X-Forwarded-Proto: https`, `X-Real-IP`, client er `X-Client-IP`/`X-Internal-Auth` muche. Browser warning na chaile developer ekbar `caddy trust` (Caddy er local root CA system trust e; sudo/keychain lagte pare). M7 e admin (`admin.localhost`) ekoi file e block. curl/test e http cholbe (cookie header nije dile).

### 13.2 Server

MVP er jonno ekta VPS jothesto (shuru te 2 vCPU, 4 GB RAM, SSD), tate Go API, Jaspr server, PostgreSQL ar Caddy. **Region thik korar age** data protection law er localization niyom (12.1) lawyer er sathe confirm koro: Bangladesh er bhetore hosting lagbe, naki Singapore/Mumbai er moto kache-r region cholbe. Order barle database alada server ba managed Postgres e.

### 13.3 Caddy

v1.8: file `infra/caddy/Caddyfile`. Local er https (v1.27): `infra/caddy/Caddyfile.local` (13.1).

v1.54: asol config oi file-i (age ekhane copy chhilo, file er sathe mil thakto na); proman `scripts/caddy-test.sh`, env 13.5. Niyom:

1. Cloudflare er range e `trusted_proxies` ar `client_ip_headers CF-Connecting-IP`; env na thakle config fail.
2. `www` → apex `301`; shob site e Cloudflare origin certificate, `Strict-Transport-Security` (`includeSubDomains`/preload chhara) ar `X-Content-Type-Options: nosniff`.
3. Shop domain → Jaspr `127.0.0.1:8081` (shop er nijer domain holeo ekoi), API domain → Go `127.0.0.1:8080`; upstream e `X-Real-IP {client_ip}`, client er `X-Client-IP`/`X-Internal-Auth` muche.
4. Admin: static `/srv/admin` (SPA fallback `index.html`), `index.html` ar JS e (deep link shoho) `Cache-Control: no-cache`, `Referrer-Policy: strict-origin-when-cross-origin` ar CSP.

v1.41 (M7, 11.7 item 8, 10): admin CSP e `'wasm-unsafe-eval'` (CanvasKit wasm compile; `unsafe-eval` na), CanvasKit ar font nijer server theke (`--no-web-resources-cdn`); `img-src` e chobir domain (R2 public URL), M12 e asol domain diye milao. Print link er token query string e, tai shop domain er access log e `/print*` ar `/api/print*` er query string bad (Caddy `log` e `uri` er query filter, ba ei path e log na); M7a te local Caddy te, M12 e production e.

v1.51 (M7b security review, L4): khoja `q` te customer er phone/naam thake (admin `/api/admin/orders`, `/customers`; 12.2 Data 5), tai Caddy `log` er query filter e `token` er sathe `q` o delete (global error log ar access log, duita Caddy file e).

Cloudflare proxy on, SSL mode "Full (strict)", Caddy te Cloudflare origin certificate. Server er firewall e 80/443 shudhu Cloudflare er IP range theke (ba Authenticated Origin Pulls), na hole Cloudflare er WAF ar DDoS shurokkha edano jay. Cloudflare er range Caddy (`trusted_proxies`, `client_ip_headers`) ar `infra/server/firewall.sh` (v1.62: ufw, ekoi `CF_IP_RANGES`) dekhe; Jaspr ar Go API shudhu loopback theke asha `X-Real-IP` mane (3.2).

v1.62 (D4): SSH shob IP theke khola kintu `ufw limit`, password login bondho (`firewall.sh` admin er SSH key na pele kichu bodlay na).

**Multi-tenant (Phase 3)**: shop er nijer domain er jonno duita upay: Cloudflare for SaaS (custom hostname), ba Caddy on-demand TLS jar `ask` endpoint shudhu `shop_domains.verified_at` thaka domain allow kore. Domain verify (DNS TXT record) na hoya porjonto certificate na, na hole keu je kono domain point kore certificate banate parbe.

### 13.4 Service (systemd)

v1.8: file `infra/systemd/`. v1.62: file-i asol (age ekhane `shop-api.service` er copy chhilo, file er sathe mil thakto na); proman `scripts/ops-test.sh server`.

1. `shop-api` ar `shop-web`: `User=shop`, `EnvironmentFile=/etc/shop/{api,web}.env`; `Restart=always`, `RestartSec=2` (DB restart e druto crash loop na), `StartLimitIntervalSec=0` (barbar fail holeo restart chere dey na); `SIGTERM`, `TimeoutStopSec=30` (graceful shutdown 25 second).
2. Hardening duitatei ek: `NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome`, private `/tmp` ar device, capability faka, `ProtectProc=invisible`, `SystemCallFilter=@system-service` (`@privileged`, `@resources` bad), `MemoryDenyWriteExecute`, `UMask=0077`.
3. Memory (D5): API `MemoryMax=1G`, `GOMEMLIMIT=800MiB`; web `MemoryMax=768M`; server e 2 GB swap (`setup.sh`; container e na). Asol server e mepe bodlao.
4. Release (D2): `/srv/releases/<sha>`, symlink `/srv/current`; `/srv/{api,web,admin}` tar bhetore. API `ExecStart=/srv/api/shop-api`. Web `ExecStart` symlink resolve kore `/srv/web/app` chalay: Jaspr 0.23.5 symlink path e pasher `web/` folder pay na.
5. `shop-backup.service` (`User=postgres`, oneshot) ar `shop-backup.timer`: protirat 2 ta Asia/Dhaka, `Persistent=true` (13.7).
6. Jana shima: API ar web ek-i user `shop` (A11 review e dekha).

### 13.5 Config (env)

| Variable | Ki |
|---|---|
| `APP_ENV` | `local`, `staging`, `production`. Migration runner transaction e `set_config('app.env', $1, true)` diye dey (6.1, v1.6; v1.7: `local` chhara, khali holeo, `shop_app` na thakle `001` fail); `local` chhara OTP log mode chalu thakle server start hobe na (8.2) |
| `ADDR` | `127.0.0.1:8080` (v1.5: shudhu loopback, Caddy theke; Jaspr o `127.0.0.1:8081`). `:8080` dile firewall bhul hole API Cloudflare ar Caddy chhara-i khola thake |
| `DATABASE_URL` | Postgres connection, `shop_app` role (DDL nai, 6.1) |
| `MIGRATE_DATABASE_URL` | Table er malik role, shudhu `shop-api migrate` e |
| `OTP_SECRET` | OTP HMAC er secret (32 byte random). v1.19: OTP SMS job payload er AES-GCM key o eta theke `crypto/hkdf` (8.2) |
| `CREDENTIALS_KEY` | AES-GCM key (32 byte, base64). Rotation: notun key notun version e, purono row `key_version` dekhe pore re-encrypt. v1.54: M8 theke API server (`serve`) eo lagbe (credential `PUT`, 11.8) |
| `API_PUBLIC_URL` | v1.66: API er public origin (SSLCommerz er `success_url`, `ipn_url`; 8.9). Local default `http://127.0.0.1:8080`; `local` chhara lagbei ar `https`, path chhara |
| `ADMIN_ORIGINS` | Admin panel er origin, comma diye (CrossOriginProtection ar CORS), jemon `https://admin.tomarshop.com` |
| `PREVIEW_SECRET`, `PRINT_SECRET` | Signed preview/print link. v1.54: `PREVIEW_SECRET` API server e lagbe; `local` chhara `local-only` value hole start hoy na (11.8) |
| `TURNSTILE_SECRET` | Cloudflare Turnstile. v1.19: local e Cloudflare er test secret (`1x0000000000000000000000000000000AA` shob shomoy pass; fail test e `2x0000000000000000000000000000000AA`), `env.example` e. v1.20: `APP_ENV` local chhara Cloudflare er test secret (`1x`/`2x`/`3x0000000000000000000000000000000AA`) dile config error, API start hoy na (`local-only` er moto; test secret production e Turnstile bondho kore dito). v1.22: test secret e siteverify er `hostname` check bad (10.11) |
| `TURNSTILE_SITE_KEY` | v1.19, website (Jaspr): platform er Turnstile widget er site key (10.11); local e test key `1x00000000000000000000AA` |
| `R2_ACCOUNT_ID`, `R2_BUCKET`, `R2_PUBLIC_BASE_URL`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY` | File storage (platform er, Rule 15) |
| `STORAGE`, `UPLOAD_DIR` | v1.41: `r2` (default) ba `local`; `local` shudhu `APP_ENV=local` e (onno env e config error), `UPLOAD_DIR` default `backend/.data/uploads` (gitignore; 11.7 item 9) |
| `CF_IP_RANGES` | Cloudflare er IP range (space diye), Caddy er `trusted_proxies` ar v1.62 e `firewall.sh` er (13.3). Go API ar Jaspr eta dekhe na, shudhu loopback theke asha `X-Real-IP` mane (3.2) |
| `SHOP_DOMAIN`, `API_DOMAIN`, `ADMIN_DOMAIN` | v1.54, shudhu Caddy: shop er apex, API ar admin domain; lagbei |
| `IMAGE_DOMAIN` | v1.54, shudhu Caddy: chobir public domain (admin CSP `img-src`); khali hole config fail |
| `HSTS_MAX_AGE` | v1.54, Caddy: second; default 300 (staging), production e `31536000` |
| `ORIGIN_CERT`, `ORIGIN_KEY` | v1.54, Caddy: origin certificate ar key er path; default `/etc/caddy/origin.pem`, `origin.key` |
| `JASPR_INTERNAL_SECRET` | Jaspr → API er `X-Internal-Auth` (API ar website duitatei) |
| `CONFIRM_SECRET` | v1.4: COD confirm token er HMAC (32 byte random, 8.10). v1.7: rotate korleo ager pathano link kaj kore (hash diye lookup); bhange pending order er SMS resend, tai rotation e pending COD order er `confirm_token_hash` abar likho (8.10 step 5) |
| `TOTP_KEY` | v1.5: staff TOTP secret er AES-GCM key (32 byte, base64), AAD = `shop_id:staff_id:key_version` (8.3). Rotation: notun key notun version e (`staff.totp_key_version`), purono row pore re-encrypt |
| `RECOVERY_SECRET` | v1.5: staff recovery code er HMAC (32 byte random, 8.3). Rotate korle shob staff ke notun code dite hobe |
| `ALERT_WEBHOOK_URL` | Admin alert er ek-i rasta (v1.62, M12 Q4: JSON `{"text": ...}`; `ALERT_EMAIL`/SMTP bad, uptime monitor nijer email dey). v1.72: ichchha; dile `https` (http shudhu local loopback). `shop-backup` eo eta lage, `backup.env` theke |
| `SMS_ALLOWLIST` | v1.62 (M12 Q8), staging: shudhu ei number e SMS, baki skip + log; staging e khali hole kichu jay na. `APP_ENV=production` e set thakle config error. v1.72: comma diye number (8.1 er je kono format; bhul hole config error); local e SMS log e-i, list dekha hoy na |
| `IMAGE_BASE_URL`, `IMAGE_RESIZE` | v1.13, website (Jaspr): chobir base URL ar `cloudflare` ba `none` (local) (10.10) |
| Website: `API_BASE_URL` | Jaspr server, `http://127.0.0.1:8080` (Cloudflare diye na). Shop ashe `Host` theke; local e `localhost` ke `shop_domains` e ekta row hishebe rakho |

v1.62: server e env file `/etc/shop/` e (`setup.sh` faka file ar permission banay, man muche na; secret repo te na, protiti environment e alada):

| File (malik, mode) | Ke pore, ki thake |
|---|---|
| `api.env` (`root:root` 600) | `shop-api`: upore-r API er variable |
| `web.env` (600) | `shop-web`: `API_BASE_URL`, `JASPR_INTERNAL_SECRET`, `IMAGE_BASE_URL`, `IMAGE_RESIZE`, `TURNSTILE_SITE_KEY` |
| `migrate.env` (600) | Shudhu deploy er migrate ar `APP_ENV` porikkha: `APP_ENV`, `MIGRATE_DATABASE_URL` (`shop_owner`, URL er sheshe `&lock_timeout=5s` jate DDL live traffic na atkay) |
| `deploy.env` (600) | `shop-deploy`: `CF_ZONE_ID`, `CF_API_TOKEN` (shudhu Cache Purge onumoti); `CF_API_BASE` shudhu test e. Production e prothom duita na thakle deploy shuru tei fail (D3) |
| `caddy.env` (600) | Caddy ar `firewall.sh`: `CF_IP_RANGES`, domain, `HSTS_MAX_AGE`, certificate path; `shop-deploy` `SHOP_DOMAIN` (health check er `Host`) |
| `backup.env` (`root:postgres` 640) | Backup ar restore (13.7); udahoron `infra/backup/backup.env.example`: `WALG_LIBSODIUM_KEY` (+ `_TRANSFORM`), `WALG_S3_PREFIX`, `AWS_*`, `AGE_RECIPIENT`, `DUMP_DEST`, `RCLONE_CONFIG_BACKUP_*`, `IMAGES_SOURCE`, `IMAGES_DEST`, `RCLONE_CONFIG_IMAGES_*`, `ALERT_WEBHOOK_URL` (backup fail) |

GitHub e (`deploy.yml`, protiti environment e alada): secret `DEPLOY_HOST`, `DEPLOY_SSH_KEY`, `DEPLOY_KNOWN_HOSTS`; variable `API_BASE_URL`, `SHOP_URL` (lagbei), `SHOP_SLUG`, `IMAGE_BASE_URL` (admin build); repository variable `DEPLOY_ENABLED`, `DEPLOY_PRODUCTION_ENABLED`. Setting er list `infra/README.md`.

v1.9: `backend/env.example` er secret e `local-only` thake; `APP_ENV` local na hole config ei value nile start hoy na (copy kora example secret production e na). Shop-specific secret (SSLCommerz, SMS, courier) database er `shop_credentials` e, env e na. Database banao: `createdb -E UTF8 --locale=C.UTF-8 -T template0 -O shop_owner shop`. CI ar local e-o `shop_app` role banao (`CREATE ROLE shop_app LOGIN`), na hole `001_init_test` er privilege test kichu dekhe na. v1.8: local e `make db-up` (`infra/docker-compose.yml`; `infra/postgres/init.sql` `shop_owner`, `shop_app` ar `shop` database banay), tarpor `cp backend/env.example backend/.env`, `make migrate`, `make run`.

### 13.6 Deploy (GitHub Actions)

1. Protiti push (v1.8: `.github/workflows/ci.yml`; `GOTOOLCHAIN=go1.27.4`, v1.5: tai CI ar local e ekoi Go): Go `vet` + `test` (docsync shoho) + `govulncheck` (Postgres service container, `C.UTF-8`, `shop_app` role), `make check` (`tests/001_init_test.sql` shoho, `scripts/db-test.sh`), router build test, Dart `analyze` + `test` (shared, website, admin).
2. v1.62 (`.github/workflows/deploy.yml` onujayi): `main` er push e `ci` success hole (`workflow_run`; fork ba PR na, `DEPLOY_ENABLED` na thakle shob job skip) staging: Go `CGO_ENABLED=0 GOOS=linux go build`, Tailwind + `jaspr build`, `flutter build web --release` (admin er URL compile e bose, tai protiti environment nije build kore), ek tarball (`api`, `web`, `admin`).
3. D1: SSH `deploy` user e (`restrict` key, pinned `known_hosts`), sudo shudhu `/usr/local/sbin/shop-deploy <git sha>`, tarball stdin e. Tarball e shudhu file ar folder; unit, Caddyfile ar root script shudhu `setup.sh` bosay. `shop-deploy` er kram (D2, D3): release folder → `shop-api migrate` (notun binary, switch er age, `DynamicUser` + `migrate.env`) → `/srv/current` switch → restart → health (API `/healthz` ar website home, porpor 3 bar, 30 second) → fail hole ager release e ferot (migrate chole na) → Cloudflare cache purge. Exit `1` fail; `3` deploy hoyeche kintu purge hoy ni (rollback na, job laal). Hate rollback `shop-deploy --rollback <sha>`. Shesh 5 release.
4. Deploy er por workflow er smoke: API `/healthz` ar shop er home (`curl`; fail hole job laal, rollback na). Staging e submit wala checkout test na (M12 Q7): `APP_ENV` local chhara Turnstile er test secret config e nishiddho (v1.20, 13.5) ar staging e tar kono byatikrom nai; puro Playwright E2E CI er local stack e (M12 A8; ekhono nai).
5. Production job staging er por, ekoi step; chole shudhu `DEPLOY_PRODUCTION_ENABLED` hole, ar hate approve ashe `production` environment er required reviewer theke (reviewer boshanor por-i variable ta `true`; private repo te Free/Pro/Team plan e reviewer nai: `docs/STATUS.md` er proshno). v1.7: production er por `deployed` job oi migration file er `sha256sum` line `backend/migrations/DEPLOYED` e jog kore PR khole (`bot/deployed`, merge manush kore); tarpor Claude Code hook ar CI hash check oi file pahara dey. Asol pahara runner er checksum (6.1): applied file er ek byte bodlaleo `migrate` fail.
6. Migration shob shomoy samner dike compatible (column jog age, purono column bad pore-r deploy e).

### 13.7 Backup

v1.62: file `infra/backup/`; proman `scripts/ops-test.sh backup` (local storage; asol R2 e baki).

1. WAL archiving wal-g diye (M12 Q2; libsodium symmetric key) alada private R2 bucket e, `archive_timeout` 300 second (RPO ≤ 5 minute), ar protirat 2 ta (Asia/Dhaka) base backup, `pg_dump` → `age` (server e shudhu public key). v1.5: oi bucket e R2 er bucket lock (retention rule, 35 din), tai VPS hack hole-o tar token diye backup muche ba overwrite kora jay na (`WALG_PREVENT_WAL_OVERWRITE`).
2. Duita key offline e: `WALG_LIBSODIUM_KEY` er copy ar `age` private key (server e kokhono na). Ekta harale oi backup khola jay na; restore er proman shudhu offline copy diye.
3. Rakha (D6): dump er notun 30 tarikh ar 36 diner notun shob (lock er bhitore muchha jay na), monthly 12; base backup `wal-g delete before FIND_FULL` 37 din. Notun dump ba base backup fail hole oi dhoroner purono muche na.
4. WAL archive chalu hoy (D7) shudhu `backup.env` puro ar storage pora gele; prothom bar prefix khali howa lagbe (restore machine ba notun cluster purono backup er upor likhte pare na); chalu archive `setup.sh` nije bondho kore na.
5. **Mashe ekbar alada machine e (staging) restore kore dekho** (`shop-restore`). Restore na korle backup kaj kore kina jana jay na.
6. Chobi: R2 te object versioning nai dhore (M12 Q3; dashboard e jachai) protirat backup bucket e `rclone copy --ignore-existing`.
7. Backup fail hole service fail, journal ar webhook alert (v1.72: `backup.env` er `ALERT_WEBHOOK_URL`). `backup.verify` job mashe restore test mone koray (8.17).

### 13.8 Monitoring

1. Uptime monitor protiti minute e `/healthz` (API) ar home page (website).
2. `log/slog` JSON log, protiti request e `request_id`, latency, status. Personal data na.
3. 5xx barle, job `failed_at`, payment validation fail, 30 minute er beshi purono `initiated` payment, IPN na asha, SMS daily cap er 80% hole admin alert (v1.62: webhook, `ALERT_WEBHOOK_URL`).
4. Disk, CPU, memory alert (VPS provider er tool).
5. Dashboard e business number: ajker order, conversion, COD refuse rate.

### 13.9 Shomossha hole (runbook)

| Shomossha | Ki korbe |
|---|---|
| SSLCommerz down | Settings e `payment_methods` theke `sslcommerz` shoriye publish (1 minute e checkout e lukabe) |
| SMS gateway down | OTP mode `never` kore dao, COD confirmation staff phone e |
| Deploy er por error | Ager binary te rollback, migration samner-compatible bole database thik thake |
| Disk bhore geche | Log rotate, purono backup local theke muche fela |
| Bhul theme publish | Settings history theke rollback |
| Fake order er dhel | OTP mode `all_cod`, phone block, Cloudflare e IP block |
| IPN ashche na | Cloudflare WAF ar firewall log, Bot Fight Mode off kina (skip kora jay na, 8.9), SSLCommerz panel e IPN URL, reconcile job chalu kina (8.9) |
| SMS er khoroch hothat bare | Turnstile chalu kina, daily cap, OTP mode `risky` ba `never` |

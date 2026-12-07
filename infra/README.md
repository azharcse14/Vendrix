# infra

| File | Ki | Design |
|---|---|---|
| `docker-compose.yml` | Local Postgres 16 (C.UTF-8): `make db-up`, `make db-down` | 13.1 |
| `postgres/init.sql` | Local er `shop_owner` (migration), `shop_app` (API) role ar `shop` database; duibar chalaleo kichu bhange na | 6.1, 13.5 |
| `caddy/Caddyfile` | Production/staging er reverse proxy: Cloudflare range, `X-Real-IP`, client er `X-Client-IP`/`X-Internal-Auth` muche fela, www redirect, HSTS, `nosniff`, admin static. Env niche; proman `bash scripts/caddy-test.sh` (`caddy`, `openssl`, `curl`; shudhu loopback, port 18440–18444; CI te o) | 3.2, 13.3 |
| `caddy/Caddyfile.local` | Local https (`make https`): `tls internal`, `https://sobujbazar.localhost:8443` → `make web` (8081), production er moto header; `__Host-` cookie browser e thake. Ekbar `caddy trust` (nije chalao) browser warning er jonno; M7 e `admin.localhost` | 13.1, 13.3 |
| `systemd/shop-api.service`, `systemd/shop-web.service` | API ar Jaspr er service: hardening, `MemoryMax`, restart. Web er `ExecStart` symlink resolve kore (jaspr executable er path symlink hole `web/` pay na) | 13.4 |
| `server/setup.sh` | Notun Ubuntu 24.04: package, user (`shop`, `deploy`), `/srv`, `/etc/shop/*.env` (permission), Postgres role ar `shop` database, journald shima, swap, service, Caddy, script, WAL archive ar backup timer. Abar chalano nirapod | 13.2–13.7 |
| `server/firewall.sh` | ufw: 80/443 shudhu `CF_IP_RANGES`, SSH `limit`; SSH password bondho (admin er key na thakle fail). `--check`: shudhu range jachai | 13.3 |
| `server/deploy.sh` | server e `shop-deploy <git sha>` (stdin e tarball), `shop-deploy --rollback <git sha>` | 13.6 |
| `backup/wal-g.sh`, `backup.sh`, `restore.sh`, `backup.env.example` | server e `shop-wal-g`, `shop-backup`, `shop-restore`; config `/etc/shop/backup.env` | 13.7 |
| `systemd/shop-backup.service`, `.timer` | Protirat 2 ta (Asia/Dhaka) | 13.7 |

Server er script er proman: `bash scripts/ops-test.sh` (OrbStack er duita Ubuntu 24.04 machine banay ar muche; R2 er jaygay local folder, Cloudflare er jaygay fake API; lage `orb`, `go`, Dart, internet; 15–20 minute). Ek ekta dhap script er mathay. CI te shudhu `ops-test.sh local` (syntax, firewall er range, backup er retention); machine wala dhap `infra/` bodlale hate.

Local: `make db-up`, `cp backend/env.example backend/.env`, `make migrate`, `make run`; website `make web`, browser e login er jonno alada terminal e `make https` (`brew install caddy`, ekbar `caddy trust`) ar `https://sobujbazar.localhost:8443`. Integration test er `TEST_DATABASE_URL`: `postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable` (shudhu local; host port 5433, karon 5432 e onno project er Postgres thakte pare).

Caddy er env (production/staging; Caddy er service e dao, file er mathay-o lekha):

| Env | Man |
|---|---|
| `CF_IP_RANGES` | Cloudflare er IPv4/IPv6 range, space diye. Lagbei; khali rakhle shob customer Cloudflare er IP te dekhay |
| `SHOP_DOMAIN`, `API_DOMAIN`, `ADMIN_DOMAIN` | Jemon `tomarshop.com`, `api.tomarshop.com`, `admin.tomarshop.com`. Lagbei |
| `IMAGE_DOMAIN` | Chobir (R2 public) domain, admin er CSP e. Lagbei |
| `HSTS_MAX_AGE` | Second. Na dile 300 (staging); production e `31536000` |
| `ORIGIN_CERT`, `ORIGIN_KEY` | Cloudflare origin certificate; na dile `/etc/caddy/origin.pem`, `origin.key` |

Server e: env file `/etc/shop/` e (secret repo te na), firewall e 80/443 shudhu Cloudflare er range, API ar Jaspr shudhu `127.0.0.1` e (13.2–13.5).

## Server bosano (staging, tarpor production alada)

1. `infra/` folder server e nao (`scp -r infra root@server:`), tarpor `sudo bash infra/server/setup.sh`. Baki ki, sheta output er `baki:` line e.
2. Role er password: `sudo -u postgres psql -c '\password shop_app'` ar `shop_owner`.
3. Env (man 13.5 e; secret protiti environment e notun, `openssl rand -base64 32`):

| File | Ki |
|---|---|
| `api.env` | `shop-api` er shob (`APP_ENV`, `DATABASE_URL` `shop_app`, secret, `R2_*`, `ALERT_WEBHOOK_URL`, `API_PUBLIC_URL=https://<API_DOMAIN>`: na thakle start hoy na; staging e `SMS_ALLOWLIST` team er number, production e eta dile start hoy na) |
| `web.env` | `API_BASE_URL=http://127.0.0.1:8080`, `JASPR_INTERNAL_SECRET`, `IMAGE_BASE_URL`, `IMAGE_RESIZE`, `TURNSTILE_SITE_KEY` |
| `migrate.env` | `APP_ENV`, `MIGRATE_DATABASE_URL` (`shop_owner`, sheshe `&lock_timeout=5s`) |
| `deploy.env` | `CF_ZONE_ID`, `CF_API_TOKEN` (shudhu Cache Purge); production e na thakle deploy hoy na |
| `caddy.env` | upore-r table |
| `backup.env` | `backup/backup.env.example` (`ALERT_WEBHOOK_URL` o: backup fail e alert) |

4. Cloudflare origin certificate `/etc/caddy/origin.pem`, `origin.key`; abar `setup.sh`.
5. Nijer SSH key diye login hoy dekhe `sudo bash infra/server/firewall.sh`; ager session khola rekhe notun session e login porikkha. Cloudflare range bodlale `caddy.env` bodle `setup.sh` ar `firewall.sh` dui-i.
6. CI er key: `/home/deploy/.ssh/authorized_keys` e `restrict ssh-ed25519 ...` (folder 700, file 600, malik `deploy`).

`infra/` er unit, Caddyfile ba script bodlale server e abar `setup.sh`: deploy er tarball shudhu binary ar static file bodlay.

## Cloudflare checklist (staging ar production er zone e, 13.3)

- [ ] DNS: shop apex, `www`, API ar admin er record server er IP te, **proxied**. `DEPLOY_HOST` er naam thakle sheta DNS only.
- [ ] SSL/TLS mode **Full (strict)**; Origin Server theke origin certificate (shob hostname shoho; `*.<domain>` ek dhap-i dhore, tai `api.staging.<domain>` alada likhte hoy) → `/etc/caddy/origin.pem`, `origin.key`.
- [ ] `caddy.env` er `CF_IP_RANGES` = [cloudflare.com/ips](https://www.cloudflare.com/ips/) er IPv4 ar IPv6; tarpor `setup.sh` ar `firewall.sh`.
- [ ] Cache Rules: **Bypass cache** jokhon `(http.cookie contains "__Host-sid") or (http.cookie contains "__Host-cart") or (http.cookie contains "preview=")` (10.3). "Cache Everything" er kono rule thakle bypass ta tar niche (porer rule jite). Browser Cache TTL **Respect Existing Headers**.
- [ ] Rocket Loader, Email Address Obfuscation, Web Analytics er auto script **off** (CSP bairer ba inline script atkay).
- [ ] **Bot Fight Mode off** ar IPN er WAF skip rule (niche "SSLCommerz").
- [ ] Chobi: R2 bucket e public domain (`IMAGE_DOMAIN`), oi zone e Image Transformations on (`IMAGE_RESIZE=cloudflare`). Backup er bucket alada, private (niche "Backup ar restore").
- [ ] Turnstile: asol widget, shop er hostname jog; site key `web.env`, secret `api.env`.
- [ ] API token shudhu **Cache Purge** (ei zone) → `deploy.env`.
- [ ] Jachai (`curl -sI`): `www` → apex `301`; `https://<shop>/cart` e `private, no-store` ar `cf-cache-status` `HIT` na; `-H 'Cookie: __Host-sid=x'` diye home eo `HIT` na; `strict-transport-security` ache; server er IP te shorasori request atke (`curl -k --max-time 5 https://<IP>`).

## SSLCommerz ar Cloudflare (online payment chalu, design 8.9)

Staging e sandbox store, production e live store (`APP_ENV=production` e `sandbox: true` credential chole na). Protiti environment e ei kram:

1. `api.env` e `API_PUBLIC_URL=https://<API_DOMAIN>`. API theke `sandbox.sslcommerz.com` / `securepay.sslcommerz.com` e outbound https lage (`firewall.sh` outgoing atkay na).
2. SSLCommerz merchant panel er IPN setting e URL: `https://<API_DOMAIN>/api/payments/sslcommerz/ipn` (session o ekoi `ipn_url` pathay).
3. Cloudflare → Security → WAF → Custom rules: notun rule, shobar upore, action **Skip**, expression:

   ```
   (http.host eq "<API_DOMAIN>" and http.request.method eq "POST" and http.request.uri.path eq "/api/payments/sslcommerz/ipn")
   ```

   Skip e: baki custom rule, rate limiting, managed rules, Super Bot Fight Mode, Browser Integrity Check, Security Level. Shudhu IPN path; onno path jog koro na (API er nijer limit minute e 120 thake).
4. Bot: free plan e **Bot Fight Mode off** (WAF skip rule ba Page Rule e eta skip hoy na, puro domain e chole). Pro te Super Bot Fight Mode chalu rakha jay (upore-r rule skip kore). Bot Fight Mode rakhtei hole SSLCommerz er kach theke IPN IP niye IP Access Rules e Allow.
5. Shop er credential (`store_id`, `store_passwd`, `sandbox`): admin `/settings/credentials` ba CLI ([credentials.md](../docs/features/credentials.md)). Tarpor settings er `checkout.payment_methods` e `sslcommerz` publish (credential na thakle `400`).
6. Jachai: baire theke `curl -i -X POST -d tran_id=nai https://<API_DOMAIN>/api/payments/sslcommerz/ipn` → API er `404` (Cloudflare er challenge/`403` na). Eta SSLCommerz er IP theke ashar proman na: ekta payment kore Cloudflare → Security → Events e block nai ar order `paid` dekho. IPN na ashle design 13.9.

## Deploy ar rollback

Tarball e `api/shop-api`, `web/app` (pashe `web/web/`), `admin/index.html`; link thakle bad. Server er architecture er binary.

```bash
tar -czf release.tar.gz -C dist api web admin
ssh deploy@server sudo /usr/local/sbin/shop-deploy "$GIT_SHA" < release.tar.gz
ssh deploy@server sudo /usr/local/sbin/shop-deploy --rollback "$GIT_SHA"
```

Kram: release `/srv/releases/<sha>` → `migrate` (notun binary, `migrate.env`) → `/srv/current` symlink → restart → `/healthz` ar website home → fail hole ager release → Cloudflare purge. Shesh 5 ta release thake. Exit `0` ok; `1` fail (bodlay nai ba ferot); `3` deploy hoyeche kintu purge hoy ni: Cloudflare dashboard e purge koro ba ekoi sha abar chalao. `--rollback` migrate chalay na.

## CI deploy (GitHub Actions)

`.github/workflows/deploy.yml`: `main` er push e `ci` success → `build` → staging (`shop-deploy`, `/healthz` ar home er smoke) → hate approve → production → `backend/migrations/DEPLOYED` er PR (`bot/deployed`, merge manush). Runner x64, tai server o amd64.

Third-party code (Go module, pub package, build hook) shudhu `build` job e chole: tar environment ar secret nai, tarball artifact hishebe dey. SSH key wala `staging`/`production` job checkout ba build kore na, shudhu artifact namiye `ssh` ar smoke. Check: `ruby .github/deploy-test.rb` (CI te). `jaspr_cli` ar tar dependency `.github/jaspr_cli/pubspec.lock` e lock; version bodlale `.github/jaspr_cli/pubspec.yaml` e `dart pub get`, lock commit, `scripts/web.sh` ar `website/README.md` er version o.

Bosanor kram (`DEPLOY_ENABLED` shobar sheshe):

1. Settings → Environments: `staging` ar `production`; duitatei deployment branch shudhu `main`; `production` e required reviewer (nije). Private repo te Free/Pro/Team plan e required reviewer nai (Free te environment secret-o nai): tokhon `DEPLOY_PRODUCTION_ENABLED` bosio na.
2. Protiti environment e secret (repo secret hishebe na; man alada):

| Naam | Dhoron | Man |
|---|---|---|
| `DEPLOY_HOST` | secret | server er IP ba DNS only naam (Cloudflare proxy diye SSH jay na) |
| `DEPLOY_SSH_KEY` | secret | CI er private key (passphrase chhara); public ta `authorized_keys` e (upore 6) |
| `DEPLOY_KNOWN_HOSTS` | secret | `ssh-keyscan -t ed25519 <DEPLOY_HOST>` er line; server er `/etc/ssh/ssh_host_ed25519_key.pub` er sathe milao |

3. Settings → Secrets and variables → Actions → Variables (repository, environment e na: `build` job er environment nai; shobgulo public URL). `STAGING_` ar `PRODUCTION_` prefix e ek set kore:

| Naam | Man |
|---|---|
| `STAGING_API_BASE_URL`, `PRODUCTION_API_BASE_URL` | `https://api.<domain>` (sheshe `/` chhara); lagbei |
| `STAGING_SHOP_URL`, `PRODUCTION_SHOP_URL` | `https://<shop domain>` (smoke); lagbei |
| `STAGING_SHOP_SLUG`, `PRODUCTION_SHOP_SLUG` | admin login e age theke bosha slug; khali cholbe |
| `STAGING_IMAGE_BASE_URL`, `PRODUCTION_IMAGE_BASE_URL` | chobir public URL; khali hole admin e thumbnail nai |

4. Settings → Actions → General: "Allow GitHub Actions to create and approve pull requests" (`DEPLOYED` er PR).
5. Repository variable `DEPLOY_ENABLED` = `true`; reviewer boshanor por `DEPLOY_PRODUCTION_ENABLED` = `true` (production er tarball tokhon theke `build` e hoy).

Jene rakho:

- Production approval er apekkhay thaka run porer deploy atke rakhe: approve ba reject koro.
- Smoke laal kintu deploy hoyeche: shop na thakle home `404` (`shop create`), ba Cloudflare runner ke atkache.
- Production job fail (exit `3` shoho) hole `DEPLOYED` er PR hoy na: failed job abar chalao.
- `release` artifact 30 din thake. `DEPLOY_PRODUCTION_ENABLED` bosanor ager run e production er tarball nai: puro run abar chalao.
- `DEPLOYED` PR merge o `main` er push, tai abar deploy cholbe. Bot er PR e `ci` nije chole na.
- Deploy hoy shudhu `main` er tip: purono `ci` ba deploy run abar chalale `head_sha main er tip` dhap e fail. Production approval er age `main` e notun commit ashle (docs ba `DEPLOYED` PR merge o) purono run fail hoy: notun run er ta approve koro (tar `ci` fail hole age `main` thik koro). Ichchha kore ferot: server e `shop-deploy --rollback <sha>`.

## Shomossha hole

Runbook: [design 13.9](../docs/design/13-infra-ops.md) (SSLCommerz/SMS down, deploy er por error, disk, theme, fake order, IPN, SMS khoroch). Alert er text er mane: [ops.md](../docs/features/ops.md). Log: `journalctl -u shop-api -u shop-web -u caddy -u shop-backup`.

## Backup ar restore

- Key: `WALG_LIBSODIUM_KEY` (server ar offline copy) ar `age-keygen` er private key (shudhu offline). Duitar ekta harale oi backup khola jay na.
- R2: alada private bucket, bucket lock 35 din, chobi bucket er shudhu read token. `backup.env` diye `setup.sh` WAL archive (RPO 5 minute) ar timer chalu kore; hate ekbar `systemctl start shop-backup` ar `journalctl -u shop-backup`.
- Rakha hoy: dump 30 din er jaygay lock er karone 36 din, monthly 12; base backup 37 din (PITR); chobi shudhu jog hoy.
- Restore (alada machine, mashe ekbar, 13.7): `setup.sh` (`backup.env` khali), tarpor `backup.env` e storage (shudhu read token) ar offline key:

```bash
sudo shop-restore list
sudo shop-restore pitr --replace --time "2026-11-29 14:00:00+06"   # --time na dile shesh porjonto
sudo shop-restore dump daily/shop-YYYY-MM-DD-HHMM.dump.age /root/age.key shop_copy
```

`pitr` ager data `main.old-...` e rakhe (jachai er por hate muchho) ar `conf.d/zz-shop-restore.conf` e archive bondho rakhe. Restore kora server asol hole: oi file muche, `WALG_S3_PREFIX` notun dao (ager prefix e likhte `setup.sh` dey na), `setup.sh`.

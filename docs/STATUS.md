# Vendrix: ekhon kothay

<!-- Claude Code: protiti session er shuru te ei file poro (SessionStart hook "Ekhon", "Porer kaj" ar
"User er kache proshno" dekhay), ar code bodlale kaj shesh er age update koro (Stop hook dekhe).
Format: "Ekhon" 3-6 line. "Porer kaj" numbered, protiti item eto spashto je notun session ekhan theke
shuru korte pare (file, command, milestone file er step). "User er kache proshno" e shudhu uttor baki
proshno, kon milestone er age lagbe shoho; uttor pele 16.1 ba design e likhe ekhan theke muche dao.
"Milestone" table e obostha: baki, cholche, shesh (tarikh). "Session log" e notun line upore, shesh 15 ta
(purono gulo git e). Tarikh Asia/Dhaka. Heading bodlabe na (docsync dekhe). -->

## Ekhon

- **M8 (Store settings) cholche**: step 0 (design v1.54) ar step 1 (settings validation, contrast) shesh 25 November 2026; step 2 (settings API: draft, publish, history, rollback, design v1.55; [store-settings](features/store-settings.md)), step 3 (batch reconcile, v1.56), step 4 (preview token, `PREVIEW_SECRET`) step 5 (translation API, v1.57), step 6 (`POST /api/admin/uploads`, category `image_key` check, v1.58; [media](features/media.md)) ar step 7 (credential API, `serve` e `CREDENTIALS_KEY`, v1.59; [credentials](features/credentials.md); security review chole nai, step 17) ar step 9 (shared Dart: settings document model, settings/translation/credential/upload repository, `themePresets`; [api-client](features/api-client.md)) 29 November 2026; step 8 (website preview, `401969a`) ar step 10 (admin settings kaatamo, branding, bhasha, `39fa0fa`) 29 November 2026; step 11–19 baki. Plan er upore advisor er bodol [M8](milestones/M8.md) "Step 0" e. **M12 A1 (production Caddy) shesh, local proman** (`3733afe`, `scripts/caddy-test.sh`). Jana baki: `caddy-test.sh` CI te nai; shop access log e path er `/order/{token}` er token jete pare (anuman, A11 review e dekha).
- **M7b (Flutter admin) cholche, Safari blocked**: step 1, 2, 4, 6, 8, 9 shesh (design v1.49–v1.52); `make check` green 25 November 2026 (HEAD `51ae951`, shudhu jana Mac `TestSearchRankingIntegration`), review high 0; Report [M7b](milestones/M7b.md#report). Safari step 3, 5, 7 blocked (Mac screen locked), tai step 10 tick na.
- **25 November 2026, MVP**: user "kono permission na, decision advisor agent e, MVP ajke" bolechen. M8–M12 plan approve (advisor agent), decision [16.1](design/16-open-decisions.md) e (v1.53; `*` gulo user er review). **MVP ajke shesh hobe na** (advisor er andaj: ~72 step, 12–36 agent-ghonta baki); user er screen, server, account chhara kono notun milestone "shesh" hobe na.
- **M7a (Admin backend ar print) shesh** (17 November 2026, design v1.41–v1.48; step 15 Safari proman o shesh `31f46ab`): admin role matrix, order admin, inventory (batch, adjust, `inventory.expire`), pack FIFO/ojon/+10%/undo, order edit, shipment/deliver/return, pick list + HMAC print link + website `/print/{kind}`, chobi upload (local + R2), zone/coupon/customer + block, staff/audit/dashboard, shared admin model/repository; `make check` green (Mac `TestSearchRankingIntegration` chhara), review high 0; report [M7a](milestones/M7a.md#report). Porer milestone [M7b](milestones/M7b.md) (Flutter admin). **MU (Website UI pass) shesh** (16 November 2026, v1.38–v1.39): report [MU](milestones/MU.md#report). **M6 (Checkout (COD)) shesh** (16 November 2026, v1.32–v1.36): report [M6](milestones/M6.md#report).
- **M0 shesh** (12 November 2026): CI green (run 43151580056), toolchain go1.27.4 (v1.15). **M3 (Website catalog) shesh** (15 November 2026): Lighthouse 16.1 (a) (v1.18); report [M3](milestones/M3.md). Mac e `make check` er `TestSearchRankingIntegration` macOS `C.UTF-8` er karone fail (Linux e green; M3 Report). **M4 (Login) shesh** (15 November 2026, design v1.19–v1.27): customer OTP login + session, `/api/me`, staff login + TOTP/recovery + setup, admin session, `staff reset-2fa` CLI, website `/login` + `/account`, local https (`make https`); report [M4](milestones/M4.md). **M5 (Cart ar wishlist) shesh** (15 November 2026, design v1.28–v1.31): Cart API (guest key, `OptionalCustomer`, normalize, `GET /api/cart/count`), login e merge, wishlist API, `cart.cleanup`, shared `Cart`/repository, website BFF cart/wishlist, `/cart`, `/account/wishlist`, `@client AddToCart`/`WishlistButton`, Cart badge; report [M5](milestones/M5.md).
- Repo setup shesh (design v1.8): design, feature doc, Claude Code (hook, skill, agent, rule), CI, infra, ar M0 er shuru code: config, `httpx`, migration runner (checksum shoho), server, `/healthz`. Go test ar `go test -race` green; database constraint test 85/85 (Postgres 16, C.UTF-8). M1 shesh (v1.11). **M2 shesh** (v1.12): `packages/shared` (format, phone, theme token/CSS variable, translator, model, `ApiClient`), CI Dart job; report [M2](milestones/M2.md). Local Postgres host port **5433**; local API `ADDR=127.0.0.1:8090` (8080 e onno project er `hb-api`). `make check` e `psql` lage: `brew install libpq`; PATH e `/opt/homebrew/opt/libpq/bin` (keg-only).

## Porer kaj

29 November 2026: parallel agent cholche: M8 step 12, 13, 14, 15 (`admin/`), backend (`/api/admin/me`, M12 step 0 design), website product share link, security ar design review. Step 1–11 shesh. Shesh hole: report onujayi tick, `make quick-check`, STATUS. Tick ar STATUS main session lekhe. Browser e kichu na (user). Session bhangle age `git status`/`git log` dekhe adhkhechra kaj milao.

M12 infra lane: A2, A3, A4 shesh (local proman). M12 step 0 design e tulte hobe (design writer faka hole): 13.4 (web `ExecStart`, hardening, memory), 13.5 (`migrate.env`, `deploy.env`, `backup.env`), 13.6, 13.7, M12.md er D1–D7 er 16.1 row, README version; A11 e dekha: API ar web ek-i user `shop` (website theke API secret porar jhuki, anuman); backup fail e alert nai (A5/A6).

1. **M8 step 11–19** ([M8](milestones/M8.md) step 11 theke, protiti notun agent e): admin 11 theme editor (cholche), 12 history/checkout/feature, 13 homepage/policy/category chobi, 14 translation editor, 15 credential + shop theme (`/api/admin/me`, backend bodol); tarpor advisor agent e baki decision (publish confirm, leave confirm, preview e print page ar draft `5xx`), 16 feature doc, 17 `make check` + `design-reviewer` + `security-reviewer` (website preview ar admin shoho), 19 report; 18 browser blocked. Infra lane `infra/`, `scripts/` shudhu ([M12](milestones/M12.md); commit `git commit -- <path>`).
2. **M9** ([M9](milestones/M9.md)) → **M10** ([M10](milestones/M10.md)) → **M11** ([M11](milestones/M11.md)) → **M12** baki ([M12](milestones/M12.md)). Main e ana ei kram e; backend parallel (worktree) shudhu user merge korle, na hole serial. Design step serial (`README.md`, 16.1 e ek shomoy ek writer); admin kaj serial; ek shomoy ekta `make check`/`-race`. Porer milestone er age: test, `make check`, reviewer high 0 (16.1 v1.53).
3. **M7b Safari proman (step 3, 5, 7)** **(blocked: user 29 November e browser run bondho korechen; abar bolar age chalabe na, onno milestone er browser step-o)**. Chalu korle alada agent e. Duibar atkeche: Mac er screen lock chhilo (page hidden thakle Flutter kichu ake na); abar chalate screen unlock ar `caffeinate -d`; script nei, notun likhte hobe. [M7b](milestones/M7b.md) step 3 (owner login → setup → dashboard; website COD order → order list → confirm → pick list → print → pack (+10%+1g → note) → undo → pack → shipment → delivered; 360/1280, bn/en; network e bairer domain nai (font `fonts.gstatic.com` dekho); cookie flag), step 5 (staff role menu, chobi, batch, wastage, reset), step 7 (zone, coupon, block, audit); Progress er safaridriver kram (scratch stack, `acceptInsecureCerts`, semantics); script er bodol step 9 er note e. Shesh hole step 10 tick, M7b shesh.
4. **MU follow-up** ([MU Report](milestones/MU.md#report) "Baki"): order page e status timeline: `GET /api/orders/{token}` (`order.View`) e `history` nai; `design-change` (7.5, 8.19 item 6), `backend/internal/order/view.go` + test, shared `Order.fromJson` (`OrderEvent`), `website/lib/pages/order.dart` e `/track` er timeline (M8 er backend step er fake). User er: draft lekha review, Android Chrome ar Facebook in-app browser, asol logo/chobi (M12 er age).
5. **Test follow-up** (`fix` skill, `TestLoginIPLimit` er moto fake clock, `249454e`): `cmd/api` `TestAdminMFAIPLimit` (1 minute window, flake er jhuki beshi; limiter `newHandler` er vitor, clock pathate hobe), `cmd/api` `TestOTPSendIPLimit` ar `order` `TestCheckoutOTPIPLimitIntegration` (1 ghonta window).

## User er kache proshno

Shudhu apni parben (proshno na, kaj):

- **M7b–M9 er browser proman**: 29 November e apni bondho korechen; chalu korte bolben, tarpor Mac screen unlock.
- **Checkout er notun lekha review** (Claude er draft, `checkout.invalid.*`; `/api/translations` diye bodlano jay): [MU](milestones/MU.md) "29 November follow-up".
- **`backend/.env` er line** (`backend/env.example`): ekhon `CONFIRM_SECRET`, `PRINT_SECRET`, `STORAGE=local`, `UPLOAD_DIR=.data/uploads`; `PREVIEW_SECRET` (M8 step 4) ar `CREDENTIALS_KEY` (M8 step 7) ekhon lagbei; na thakle `make run` start hoy na.
- **`.claude/settings.json`** e `"GOTOOLCHAIN": "go1.27.4"` (na hole Claude Code er Go 1.27.3, GO-2026-6859).
- **Push ar CI**: `origin/main` = `3715b70` (29 November e dekha); CI green kina dekha (`gh` e login nai); porer commit gulo `git push origin main`; worktree branch hole merge; worktree path e `scripts/hooks/guard-files.sh` er `backend/migrations/*`, `.claude/*` pattern na-o milte pare (hook shudhu apni bodlan).
- **GitHub deploy er age (M12 A3)**: repo private ar plan Enterprise na hole GitHub e required reviewer (Free te environment secret-o) nai (agent GitHub docs dekhe bolche). (a) repo public ba Enterprise: ekhon er `deploy.yml` thik; (b) private: production hate `workflow_dispatch` diye (13.6 ar workflow bodol). Visibility/plan bolun; private hole Claude (b) suparish kore. Setting er list `infra/README.md` "CI deploy".
- **M10 proman er age**: SSLCommerz sandbox store (`credentials set`, secret chat/repo te na); IPN er jonno public https URL, Facebook app wala phone.
- **M12 er age**: domain, VPS (staging, production), Cloudflare, R2 (chobi, backup), SMS provider (masking approval e shomoy lage; chhara production e OTP nai), server region.
- **Legal ar shop er data** (launch er age): DBID, BFSA registration, Bangla policy lekha (terms, privacy, refund, return, delivery), contact, FAQ; lawyer (order PII, delete, perishable, region); accountant (VAT/BIN); courier er COD statement er namuna.

Review korun (Claude decide, advisor agent; ulte dite paren):

- **`*` taka, legal, khoroch** ([16.1](design/16-open-decisions.md) er `*` row; M8 Q9, M10 Q3/Q9–Q11/Q14, M11 Q3/Q5/Q8/Q11–Q13, M12 Q2/Q4/Q9/Q11).
- **Confirm**: rider picker, same-day cutoff, harvest/expiry customer ke dekhano Phase 2 e (Section 5 er MVP row bodlabe, M11 step 0); user-nirbhor proof "blocked" rekhe porer milestone (`AGENTS.md` er byatikrom).
- Baki purono ar notun Claude decision: [16.1](design/16-open-decisions.md).

Khola, MVP block kore na (16.1): MV er age vendor_owner er prepaid cancel ar vendor `active` na hole catalog; public launch er age IP rate limit ar CGNAT.

## Milestone

| # | Naam | Obostha | Plan |
|---|---|---|---|
| M0 | Project setup | shesh (12 November 2026) | [M0](milestones/M0.md) |
| M1 | Shop, vendor, settings, catalog API | shesh (10 November 2026) | [M1](milestones/M1.md) |
| M2 | Shared Dart package | shesh (10 November 2026) | [M2](milestones/M2.md) |
| M3 | Website catalog | shesh (15 November 2026) | [M3](milestones/M3.md) |
| M4 | Login | shesh (15 November 2026) | [M4](milestones/M4.md) |
| M5 | Cart ar wishlist | shesh (15 November 2026) | [M5](milestones/M5.md) |
| M6 | Checkout (COD) | shesh (16 November 2026) | [M6](milestones/M6.md) |
| MU | Website UI pass | shesh (16 November 2026) | [MU](milestones/MU.md) |
| M7a | Admin backend ar print | shesh (17 November 2026) | [M7a](milestones/M7a.md) |
| M7b | Flutter admin | cholche (step 9 shesh 25 November 2026; Safari step 3, 5, 7 blocked) | [M7b](milestones/M7b.md) |
| M8 | Store settings | cholche (step 1–7, 9 shesh 29 November 2026) | [M8](milestones/M8.md) |
| M9 | Review | baki (plan approve 25 November 2026) | [M9](milestones/M9.md) |
| M10 | SSLCommerz | baki (plan approve 25 November 2026) | [M10](milestones/M10.md) |
| M11 | Taka, support, compliance | baki (plan approve 25 November 2026) | [M11](milestones/M11.md) |
| M12 | Ops ar launch | cholche (A1 shesh 25 November 2026, local) | [M12](milestones/M12.md) |
| MV | Marketplace (Phase 3) | baki | |
| MT | Multi-tenant (Phase 3) | baki | |

## Session log

- 29 November 2026 (19:2x): M8 step 11 shesh (theme editor, test `59b2079` `c2d6d8d`, code `66f36fa`; admin 311 pass, quick-check green); order timeline `0cbb317` ar IP limit test er ghori `fcfab0c` commit (agent report baki). Cholche: M8 step 12–15, `/api/admin/me` + M12 step 0, product share link, security ar design review (user: shuru hoya kaj shesh korte hobe, notun na).
- 29 November 2026: M8 security fix commit `7ab56bc` (JPEG SOS shima, `features`/`locales` duplicate, GSM-7 unit; test `5ab098c`, design `58f815f` v1.60); agent er report: `make quick-check` (DB shoho) exit 0. L2, L3b, L4b 16.1 e.
- 29 November 2026: parallel agent: M8 step 8 (website `/_/preview`; test `5f82bea` `5630f9e`, code `401969a`; website 273 pass), step 10 (admin settings; test `26e52f5`, code `39fa0fa`; admin 291 pass), M12 A3 `deploy.yml` (`0382e0c`, local proman, GitHub run hoyni), M8 backend security review (high/medium 0, low 4; fix cholche). Classifier subagent er duita command atkeche; website agent ek-i bodol Edit diye koreche (`5630f9e`, user ke janano).
- 29 November 2026: M8 step 9 shesh: shared Dart (`SettingsDocument` ochena key rakhe, `AdminSettings`, settings/translation/credential/upload repository, `themePresets`, `themeFonts`; test `8043774` age fail, code `4d3e6a0`; shared 180, website 264, admin 258 pass, quick-check green). Notun `error.*` key ar design decision nai. Porer step 8.
- 29 November 2026: M12 A2, A4 (local proman), A3 er `deploy.sh`: `41b9232`, `7a8ac0b`, `75fffd9`, doc `24509f3`; `scripts/ops-test.sh` OrbStack Ubuntu 24.04 e 234 ok (agent er report); asol server proman blocked (M12.md).
- 29 November 2026: M8 step 7 shesh: credential API (`GET /api/admin/credentials`, `PUT /api/admin/credentials/{provider}`, porar helper `shop.Credential`, `serve` e `CREDENTIALS_KEY`); design `c82ce54` (v1.59 audit, alert, `{}`; advisor), test `a7f2da9` (age fail); quick-check (DB shoho) green, credential/settings test `-race -count=3` pass. Porer step 9.
- 29 November 2026: M8 step 6 shesh: `POST /api/admin/uploads` (product chobir ek-i semaphore ar re-encode), category `image_key` shop prefix check; design `e2dcb1d` (v1.58 upload audit er entity, advisor), test `b9973f9` (age fail), code `ca5d0f3`; quick-check (DB shoho) green, upload test `-race -count=3` pass. Porer step 7.
- 29 November 2026: M8 step 5 shesh: admin translation API (`GET`/`PUT`/`DELETE /api/admin/translations`, `sms.*` placeholder ar unit shima), design `7baafd2` (v1.57 audit er akar, advisor), test `1be72e2` (age fail), code `019f47b`; quick-check (DB shoho) green, translation test `-race -count=3` pass. Porer step 6.
- 29 November 2026: M8 step 4 shesh: settings preview token (`POST /api/admin/settings/preview-token`, `GET /api/settings/preview`, `PREVIEW_SECRET`; test `72a9259` age fail, code `26e92c7`); quick-check (DB shoho) green, shop `-race -count=3` pass. Porer step 5.
- 29 November 2026: M8 step 3 shesh: `batch_expiry` off → on (publish, rollback) e batch reconcile ar pack er lock age (design `31b418d` v1.56, advisor; test `cb8855c` age fail; code `ef53f95`); quick-check (DB shoho) green, `order` er pack/settings test `-race -count=3` pass. Porer step 4.
- 29 November 2026: fix 11.3: admin list cubit e kaj cholar majhe load `busy` muche anurodh duibar jete parto; `LatestLoad` (test `5dac8e7`, fix `af36f53`; `flutter test` 258/258, analyze 0).
- 29 November 2026: admin staff, batch, movement list e paging (test `497de75`, code `a47fc38`; `flutter test` 239/239, analyze 0; inventory list e age thekei chhilo).
- 29 November 2026: checkout er per-field error lekha (test `fac81e6`, code `f1c2717` `9572895`; website 264, shared 159 pass; browser e dekha hoyni); order timeline API bodol er opekkhay.
- 29 November 2026: `TestLoginIPLimit` flake bondho (`249454e`): fixed window er shimay fail kore dekhano, test e fake clock; `auth`/`httpx` `-race` ok.
- 29 November 2026: M8 step 2 shesh: settings API (`GET /api/admin/settings`, draft, publish, history, rollback), design `c15e014` (v1.55 audit er akar, advisor), test `2bb7852` (age fail) ar `732ae63`, code `edbed38`; quick-check (DB shoho) green, shop `-race -count=3` pass. Porer step 3.

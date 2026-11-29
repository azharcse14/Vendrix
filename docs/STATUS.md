# Vendrix: ekhon kothay

<!-- Claude Code: protiti session er shuru te ei file poro (SessionStart hook "Ekhon", "Porer kaj" ar
"User er kache proshno" dekhay), ar code bodlale kaj shesh er age update koro (Stop hook dekhe).
Format: "Ekhon" 3-6 line. "Porer kaj" numbered, protiti item eto spashto je notun session ekhan theke
shuru korte pare (file, command, milestone file er step). "User er kache proshno" e shudhu uttor baki
proshno, kon milestone er age lagbe shoho; uttor pele 16.1 ba design e likhe ekhan theke muche dao.
"Milestone" table e obostha: baki, cholche, shesh (tarikh). "Session log" e notun line upore, shesh 15 ta
(purono gulo git e). Tarikh Asia/Dhaka. Heading bodlabe na (docsync dekhe). -->

## Ekhon

- **M8 (Store settings) cholche**: step 0 (design v1.54) ar step 1 (settings validation, contrast) shesh 25 November 2026; step 2 (settings API: draft, publish, history, rollback, design v1.55; [store-settings](features/store-settings.md)) 29 November 2026. Plan er upore advisor er bodol [M8](milestones/M8.md) "Step 0" e. **M12 A1 (production Caddy) shesh, local proman** (`3733afe`, `scripts/caddy-test.sh`). Jana baki: `caddy-test.sh` CI te nai; shop access log e path er `/order/{token}` er token jete pare (anuman, A11 review e dekha).
- **M7b (Flutter admin) cholche, Safari blocked**: step 1, 2, 4, 6, 8, 9 shesh (design v1.49–v1.52); `make check` green 25 November 2026 (HEAD `51ae951`, shudhu jana Mac `TestSearchRankingIntegration`), review high 0; Report [M7b](milestones/M7b.md#report). Safari step 3, 5, 7 blocked (Mac screen locked), tai step 10 tick na.
- **25 November 2026, MVP**: user "kono permission na, decision advisor agent e, MVP ajke" bolechen. M8–M12 plan approve (advisor agent), decision [16.1](design/16-open-decisions.md) e (v1.53; `*` gulo user er review). **MVP ajke shesh hobe na** (advisor er andaj: ~72 step, 12–36 agent-ghonta baki); user er screen, server, account chhara kono notun milestone "shesh" hobe na.
- **M7a (Admin backend ar print) shesh** (17 November 2026, design v1.41–v1.48; step 15 Safari proman o shesh `31f46ab`): admin role matrix, order admin, inventory (batch, adjust, `inventory.expire`), pack FIFO/ojon/+10%/undo, order edit, shipment/deliver/return, pick list + HMAC print link + website `/print/{kind}`, chobi upload (local + R2), zone/coupon/customer + block, staff/audit/dashboard, shared admin model/repository; `make check` green (Mac `TestSearchRankingIntegration` chhara), review high 0; report [M7a](milestones/M7a.md#report). Porer milestone [M7b](milestones/M7b.md) (Flutter admin). **MU (Website UI pass) shesh** (16 November 2026, v1.38–v1.39): report [MU](milestones/MU.md#report). **M6 (Checkout (COD)) shesh** (16 November 2026, v1.32–v1.36): report [M6](milestones/M6.md#report).
- **M0 shesh** (12 November 2026): CI green (run 43151580056), toolchain go1.27.4 (v1.15). **M3 (Website catalog) shesh** (15 November 2026): Lighthouse 16.1 (a) (v1.18); report [M3](milestones/M3.md). Mac e `make check` er `TestSearchRankingIntegration` macOS `C.UTF-8` er karone fail (Linux e green; M3 Report). **M4 (Login) shesh** (15 November 2026, design v1.19–v1.27): customer OTP login + session, `/api/me`, staff login + TOTP/recovery + setup, admin session, `staff reset-2fa` CLI, website `/login` + `/account`, local https (`make https`); report [M4](milestones/M4.md). **M5 (Cart ar wishlist) shesh** (15 November 2026, design v1.28–v1.31): Cart API (guest key, `OptionalCustomer`, normalize, `GET /api/cart/count`), login e merge, wishlist API, `cart.cleanup`, shared `Cart`/repository, website BFF cart/wishlist, `/cart`, `/account/wishlist`, `@client AddToCart`/`WishlistButton`, Cart badge; report [M5](milestones/M5.md).
- Repo setup shesh (design v1.8): design, feature doc, Claude Code (hook, skill, agent, rule), CI, infra, ar M0 er shuru code: config, `httpx`, migration runner (checksum shoho), server, `/healthz`. Go test ar `go test -race` green; database constraint test 85/85 (Postgres 16, C.UTF-8). M1 shesh (v1.11). **M2 shesh** (v1.12): `packages/shared` (format, phone, theme token/CSS variable, translator, model, `ApiClient`), CI Dart job; report [M2](milestones/M2.md). Local Postgres host port **5433**; local API `ADDR=127.0.0.1:8090` (8080 e onno project er `hb-api`). `make check` e `psql` lage: `brew install libpq`; PATH e `/opt/homebrew/opt/libpq/bin` (keg-only).

## Porer kaj

29 November 2026: parallel agent cholche (M8 step 2; M12 A2/A4/A3; item 4 er website kaj; item 5). User browser e kichu chalate baron korechen (Safari agent bondho kora). Notun session e age `git status`/`git log` dekhe adhkhechra kaj milao.

1. **M8 step 3** ([M8](milestones/M8.md); batch reconcile, Q5, 11.8 item 5): publish/rollback e `batch_expiry` off → on hole `sum(batch remaining)` ke `stock + open qty` porjonto namano (variant → batch lock, 11.7 item 2): age integration test, tarpor `backend/internal/shop/service.go` → `goLive` er oi tx e (code `internal/inventory` e rakhle `shop` import cycle dekho), komano poriman `settings.*` audit er `after` e; doc `inventory.md`, `store-settings.md`. Tarpor step 4–7, 9, 8, admin 10–16, review. Pashe infra lane (`infra/`, `scripts/` shudhu): [M12](milestones/M12.md) A2, A4, A3 (commit `git commit -- <path>`).
2. **M9** ([M9](milestones/M9.md)) → **M10** ([M10](milestones/M10.md)) → **M11** ([M11](milestones/M11.md)) → **M12** baki ([M12](milestones/M12.md)). Main e ana ei kram e; backend parallel (worktree) shudhu user merge korle, na hole serial. Design step serial (`README.md`, 16.1 e ek shomoy ek writer); admin kaj serial; ek shomoy ekta `make check`/`-race`. Porer milestone er age: test, `make check`, reviewer high 0 (16.1 v1.53).
3. **M7b Safari proman (step 3, 5, 7)** **(blocked: user 29 November e browser run bondho korechen; abar bolar age chalabe na, onno milestone er browser step-o)**. Chalu korle alada agent e. Duibar atkeche: Mac er screen lock chhilo (page hidden thakle Flutter kichu ake na); abar chalate screen unlock ar `caffeinate -d`; script nei, notun likhte hobe. [M7b](milestones/M7b.md) step 3 (owner login → setup → dashboard; website COD order → order list → confirm → pick list → print → pack (+10%+1g → note) → undo → pack → shipment → delivered; 360/1280, bn/en; network e bairer domain nai (font `fonts.gstatic.com` dekho); cookie flag), step 5 (staff role menu, chobi, batch, wastage, reset), step 7 (zone, coupon, block, audit); Progress er safaridriver kram (scratch stack, `acceptInsecureCerts`, semantics); script er bodol step 9 er note e. Shesh hole step 10 tick, M7b shesh.
4. **MU follow-up** ([MU Report](milestones/MU.md#report) "Baki"): shop owner Claude er draft lekha review (`/api/translations` override); checkout field er nijer bhul lekha; order page e status timeline (API order history dile); Android Chrome ar Facebook in-app browser check (user er device); asol logo ar chobi M12 er age.
5. **Test follow-up** (`fix` skill): `TestLoginIPLimit` e fake clock ([M7b](milestones/M7b.md) step 9; andaj: limiter er ghori-bhittik window er shima).

## User er kache proshno

Shudhu apni parben (proshno na, kaj):

- **M7b–M9 er browser proman**: 29 November e apni bondho korechen; chalu korte bolben, tarpor Mac screen unlock.
- **`backend/.env` er line** (`backend/env.example`): ekhon `CONFIRM_SECRET`, `PRINT_SECRET`, `STORAGE=local`, `UPLOAD_DIR=.data/uploads`; M8 theke `PREVIEW_SECRET`, `CREDENTIALS_KEY` (na thakle `make run` start na-o hote pare).
- **`.claude/settings.json`** e `"GOTOOLCHAIN": "go1.27.4"` (na hole Claude Code er Go 1.27.3, GO-2026-6859).
- **Push ar CI**: `origin/main` = `3715b70` (29 November e dekha); CI green kina dekha (`gh` e login nai); porer commit gulo `git push origin main`; worktree branch hole merge; worktree path e `scripts/hooks/guard-files.sh` er `backend/migrations/*`, `.claude/*` pattern na-o milte pare (hook shudhu apni bodlan).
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
| M8 | Store settings | cholche (step 2 shesh 29 November 2026) | [M8](milestones/M8.md) |
| M9 | Review | baki (plan approve 25 November 2026) | [M9](milestones/M9.md) |
| M10 | SSLCommerz | baki (plan approve 25 November 2026) | [M10](milestones/M10.md) |
| M11 | Taka, support, compliance | baki (plan approve 25 November 2026) | [M11](milestones/M11.md) |
| M12 | Ops ar launch | cholche (A1 shesh 25 November 2026, local) | [M12](milestones/M12.md) |
| MV | Marketplace (Phase 3) | baki | |
| MT | Multi-tenant (Phase 3) | baki | |

## Session log

- 29 November 2026: M8 step 2 shesh: settings API (`GET /api/admin/settings`, draft, publish, history, rollback), design `c15e014` (v1.55 audit er akar, advisor), test `2bb7852` (age fail) ar `732ae63`, code `edbed38`; quick-check (DB shoho) green, shop `-race -count=3` pass. Porer step 3.
- 29 November 2026: website print fix (9.8, `fix` skill): pick list er tarikh shop er digit e; test `6d207b7`, fix `3eb8044`; website `dart test` 262/262, analyze 0, quick-check green (agent er report).
- 25 November 2026: M8 step 1 shesh: `shop.ValidateSettings`, `shop.ContrastWarnings` (test age `b826275`), [store-settings](features/store-settings.md) shuru. Porer step 2.
- 25 November 2026: M8 step 0 shesh (design v1.54: 7.7 shape, 9.2 validation, 8.16 `sms.*`, 11.8, 16.1; M12 A1 er 13.3/13.5 milano); advisor er bodol M8.md "Step 0" e; code bodol nai. Porer M8 step 1.
- 25 November 2026: M12 A1 (infra lane) shesh, local proman: `3733afe` (production Caddy domain/cert env, HSTS, `nosniff`, admin `no-cache`, `scripts/caddy-test.sh` shob ok); baki: CI te `caddy-test.sh` nai, 13.3/13.5 doc milano, server proman user er. Usage limit e (resets 20:30) M8 step 0 theme chhilo, abar cholche (uncommitted design 05, 11, 13).
- 25 November 2026: M7b step 9 shesh (`make check` HEAD `51ae951` green, jana Mac fail chhara), Report lekha; Safari step 3, 5, 7 blocked (screen locked), M7b cholche. Porer M8 design step 0.
- 25 November 2026: M8–M12 plan approve (advisor agent): plan e bodol ar Decision, 16.1 decision row, design v1.53 (shudhu 16.1; onno section milestone er design step e), STATUS er porer kaj ar proshno; M7b.md e `TestLoginIPLimit` follow-up. Code bodol na.
- 25 November 2026: M7b step 9 finding fix (security M1, L1–L4: `d73ccde` `96716d6` `0f3272b` `ec58874` `205ae57`; design M1–M5, M7, L1–L5, L7–L14, L16, L17 ar choto defer item: `ad78332`..`be4fc14`; M6, L6, L15, expiry list advisor er decision e defer, design v1.51–v1.52, 16.1); proman ar baki [M7b](milestones/M7b.md) step 9; step 9 tick `make check` green hole.
- 25 November 2026: fix 11.3 (admin logout `500`/network e login page dekhato, server session chalu): test + fix `Authenticated.error`, `AppShell` snackbar `admin.logout_failed`, doc `admin-app.md`; `flutter test` 181/181, analyze 0, quick-check green.
- 17 November 2026: M7b step 6 shesh: test `59fd805` (admin `test/features/{zones,coupons,customers,audit}/`, order detail e edit/return dialog, `canEdit`/`canReturn`, menu e 4 route staff e nai; age fail), test `f446644` (`web_shell_test`: admin tab title; age fail), code `a8847b3` (coupon form/lock/active, zone form, customer list/block list/detail block, audit filter/JSON, `edit_dialogs.dart`, `OrderDetailCubit` `errorKey` (staff `403` er karon), router 5 route, rail scroll, `web/index.html` "Vendrix Admin"; doc `admin-app.md`); `flutter test` 177/177, analyze 0, web build thik, quick-check green; decision (advisor, `same_city` default false) M7b.md e. Porer step 8.
- 17 November 2026: M7b step 4 shesh: test `c313ba8` (shared `Catalog admin` model, `AdminCatalogRepository` product/variant/category, `parseTaka`; admin `test/features/{products,categories,inventory,staff}/`, menu `staff` role; age fail), code `bfd9b86` (shared `AdminCategory`/`AdminProduct`/`AdminVariant`, CRUD, `parseTaka`; admin product list/form/variant/chobi (`Browser.pickFile` `package:web`), category tree, inventory list/stock (batch, komano, movement), staff (temp password ekbar), `common.dart`, router/menu, `admin.*`; doc `admin-app.md`, `api-client.md`, `l10n.md`); `flutter test` 138/138, shared `dart test` 157, analyze 0, web build thik, quick-check green; decision (advisor) M7b.md e. Safari step 3/5/7 user bolle. Porer step 6.
- 17 November 2026: M7b step 2 shesh: design `b0957e8` (v1.50: `GET /fulfillments` row e active `shipment`; 16.1 rider picker ar packing batch pore), test `a769085` (admin order list bloc/page, `order_actions`, detail, packing, shipment, dashboard, `session_test`; Go `TestShipmentIntegration` e row shipment; shared `FulfillmentRow.shipment`; age fail), code `d0339cd` (`AppShell` menu, `DashboardCubit`, `OrderListBloc`, `OrderDetailCubit`, `PickListCubit`/`PackCubit`, `ShipmentsCubit`, `SessionClient`, `Browser.openTab`, `admin.*`; Go `listFulfillments`; doc `admin-app.md`, `fulfillment.md`, `api-client.md`); `flutter test` 111/111, analyze 0, web build thik, quick-check green; decision (advisor) M7b.md e; order edit/return dialog step 6 e. Safari step 3/5/7 user bolle. Porer step 4.
- 17 November 2026: M7b step 1 shesh: test `98d883d` (`admin/test/core/permissions_test.dart`, `router_test.dart`, `features/auth/auth_bloc_test.dart`; age fail), design `59413bb` (v1.49: Latin Noto Sans, shop slug field, admin `bn.dart`, `QUICK_PARTS` flutter; 16.1 Flutter 3.47.9), code `d492135` (`flutter create`, di, router, `AuthBloc`, `canOpen`, theme/l10n, font, semantics, page, `scripts/admin.sh`/`make admin`, Caddy `admin.localhost` CSP, CI Flutter job, `admin-app.md`); `flutter test` 57/57, analyze 0, build `--no-web-resources-cdn` thik, quick-check green; decision (advisor) M7b.md e. Porer step 2.
- 17 November 2026: M7a shesh (step 18): `docs/milestones/M7a.md` e Report (ki banano, acceptance, `make check`, design v1.41–v1.48, review, step 15 er bug, Claude er decision, baki: Safari proman user bolle, deferred low, Mac Dart SDK, `.env` line, push); STATUS: M7a shesh, porer kaj M7b step 1 (Flutter 3.47.9 vs Homebrew 3.50 proshno). quick-check green. Porer kaj M7b step 1.
- 17 November 2026: M7a step 17 shesh: `make check` duibar green (shudhu jana Mac `TestSearchRankingIntegration`; `db-test` 85/85, `-race` shob package). Review: security high 0/medium 0/low 7, design high 0/medium 2/low 4. Thik: test `421d229`/fix `021a623` (vendor role staff role bodol `400`, staff naam control/bidi `400`, year 0 date `400` `httpx.ValidDate`, setup e `last_login_at`), test `00ed2c5`/fix `3b41a8a` (vendor `q` shudhu recipient phone, vendor rider scope, track history shudhu status bodol), `98923ac` (production Caddyfile e print token log filter, 80mm column fank), design `28b752a` (v1.48: track `tracking` Phase 2, 16.1 vendor prepaid cancel khola, staff `adjust`); baki low karon shoho M7a.md e; acceptance ☑ (Safari ongsho chhara). Porer step 18.

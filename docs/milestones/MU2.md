# MU2: Website visual redesign ar motion

User (7 December 2026): "design gulo modern ecommerce er moto koro"; por "current design dekhte ekdom basic. animation possible hoile add korte paro".
Design: Section 9.3, 9.5, 9.6, 10.5, 10.7; shathe 1.4 (Rule 1, Rule 4). Ager UI pass: [MU.md](MU.md).
Branch: main

**Obostha: code shesh (7 December 2026), chokhe dekha baki.**

## Scope
- `website/` er CSS ar component: header, footer, home, product card, category/search, product, cart, checkout, order/account, empty/error state.
- Motion: CSS transition ar keyframes, shudhu `transform`/`opacity`.
- Baire: API, BFF, notun route, notun dependency, web font, bairer asset, notun `@client`, carousel, dark mode, PWA.

## Decision (Claude; user bodlate paren)
1. **Animation allowed** (user er 7 December er kotha). Eta 9.3 er "motion shudhu 150ms transition, transform ≤ 2px" ar 10.5 item 6 er "animation na" ke bodlay. Design v1.68 (`a5b9433`).
2. Motion shob `@media (prefers-reduced-motion: no-preference)` er bhetore. JS na thakle ba browser na bujhle content puro dekha jay.
3. Scroll reveal shudhu CSS `animation-timeline: view()` (`@supports`); LCP card e reveal na; LCP lekha/chobi te opacity animation na (hero shudhu `transform`).
4. Phone e header er brand sari scroll e chole jay, search sari sticky (CSS only); `md` theke puro header sticky.
5. Banner na thakle hero `primary` pichone `on-primary` lekha (admin contrast warning er jora), shajano gol `accent`.
6. Skeleton na: page SSR e ashe, loading obostha nai.
7. Wireframe (10.5) er column ar bottom nav/sticky bar ager moto.
8. JS: shudhu `AddToCart` e badge bump ar button `aria-busy` (koyek shoto byte); MU er "+0" MU2 te "≤ +0.5 KB". CSS budget ager moto (gzip ≤ 7 KB).

## Acceptance
- [x] `dart analyze` 0, website `dart test` 276, `jaspr build` green.
- [x] `styles.css` minify 21,833 → 25,315 B, gzip -9 5,251 → 6,034 B (shima 30 KB / 7 KB; baki ~1.1 KB).
- [x] `main.client.dart.js` 176,184 B → 176,184 B (gzip 54,091 → 54,092); deferred part 125,421 → 125,670 B (+249, `AddToCart`).
- [x] Motion guard ar LCP reveal: `website/test/styles_test.dart`, `catalog_pages_test.dart` "LCP card e scroll reveal na".
- [x] `make quick-check` green (7 December).
- [ ] Browser e dekha.

Commit: `df339d1` test, `43008df` header/home/card/listing, `945d294` test, `44cb740` product, `fa75feb` cart/checkout/account, `a5b9433` design.
`43008df` e ekta purono test (hero tagline `mx-auto`) fail chhilo; `945d294` e karon shoho bodlano.

## Chokhe dekhte hobe
1. 360px e header: scroll e brand sari uthe search sari thake; listing er Filter bar tar thik niche.
2. Hero er contrast ar gol (3 preset), category tile, product card er hover/press.
3. Scroll reveal Android Chrome ar Facebook in-app browser e (na janle shudhu animation nai).
4. Product page: sticky bar, add korle button pulse, status ar badge bump.
5. Checkout/cart er sticky summary header er niche dhake na; Lighthouse LCP/CLS abar.

**Visual proman nai**: user er niyome kono browser (headless o) chalano hoy ni. Layout, rong, animation, 360px, Lighthouse, Android Chrome ar Facebook in-app browser shob chokhe dekha baki.

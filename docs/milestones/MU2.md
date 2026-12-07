# MU2: Website visual redesign ar motion

User (7 December 2026): "design gulo modern ecommerce er moto koro"; por "current design dekhte ekdom basic. animation possible hoile add korte paro".
Design: Section 9.3, 9.5, 9.6, 10.5, 10.7; shathe 1.4 (Rule 1, Rule 4). Ager UI pass: [MU.md](MU.md).
Branch: main

**Obostha: cholche.**

## Scope
- `website/` er CSS ar component: header, footer, home, product card, category/search, product, cart, checkout, order/account, empty/error state.
- Motion: CSS transition ar keyframes, shudhu `transform`/`opacity`.
- Baire: API, BFF, notun route, notun dependency, web font, bairer asset, notun `@client`, carousel, dark mode, PWA.

## Decision (Claude; user bodlate paren)
1. **Animation allowed** (user er 7 December er kotha). Eta 9.3 er "motion shudhu 150ms transition, transform ≤ 2px" ar 10.5 item 6 er "animation na" ke bodlay. `docs/design` e M11 design commit howar por likha hobe (ek shomoye duijon na).
2. Motion shob `@media (prefers-reduced-motion: no-preference)` er bhetore. JS na thakle ba browser na bujhle content puro dekha jay.
3. Scroll reveal shudhu CSS `animation-timeline: view()` (`@supports`); LCP card e reveal na; LCP lekha/chobi te opacity animation na (hero shudhu `transform`).
4. Phone e header er brand sari scroll e chole jay, search sari sticky (CSS only); `md` theke puro header sticky.
5. Banner na thakle hero `primary` pichone `on-primary` lekha (admin contrast warning er jora), shajano gol `accent`.
6. Skeleton na: page SSR e ashe, loading obostha nai.
7. Wireframe (10.5) er column ar bottom nav/sticky bar ager moto.
8. JS: shudhu `AddToCart` e badge bump ar button `aria-busy` (koyek shoto byte); MU er "+0" MU2 te "≤ +0.5 KB". CSS budget ager moto (gzip ≤ 7 KB).

## Acceptance
- [ ] `dart analyze`, `dart test`, `jaspr build`, `make quick-check` green.
- [ ] `styles.css` ≤ 30 KB, gzip ≤ 7 KB; JS bodol upore shima te.
- [ ] Motion guard ar LCP reveal er test.

**Visual proman nai**: user er niyome kono browser (headless o) chalano hoy ni. Layout, rong, animation, 360px, Lighthouse, Android Chrome ar Facebook in-app browser shob chokhe dekha baki.

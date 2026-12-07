# Address book

Design: 7.3, 11.10 item 6, 8.19 item 10, 12.2 · Milestone: M11 · Code: `backend/internal/customer/address.go`, `website/lib/pages/addresses.dart`

## Ki kore

Login kora customer nijer delivery thikana (max 10) rakhe, bodlay, muche, ekta default thake. Website e `/account/addresses` page ar checkout e `select`.

## Kivabe kaj kore

1. Router: `public` (`ShopFromHost`, rate limit) → `RequireCustomer` → `AddressRoutes`. Guest ba staff session `401`.
2. `GET /api/me/addresses` → `{items}`: default age, tarpor notun. Item `{id, label, recipient_name, recipient_phone, district, area, address_line, is_default}`; label na thakle `null`.
3. `POST` (`id` chhara shob field; `label`, `is_default` optional) → `201` item.
4. `PATCH /{id}`: shudhu deya field → `200` item; `label: ""` muche. `DELETE /{id}` → `204`.
5. Protiti write `addressTx`: ek tx, age `users` row `FOR UPDATE` (`lockUser`), tai limit ar default parallel request e bhange na.
6. Shob response `Cache-Control: no-store`.
7. Page `/account/addresses` (`/en` shoho, 10.16 item 1): login chhara ba `401` → `/login?next=`; `noindex`. List API er kram e (default badge), protitir `?edit={id}` link ar delete button; niche add form, `?edit` e oi row er form (ochena id → add). District zone er `select` (saved district zone e na thakle-o option e), area `input` + `datalist`; 10 ta hole add form er bodole lekha. JS nai.
8. BFF: `POST /_/account/addresses` → `POST`, `.../{id}` → `PATCH`, `.../{id}/delete` → `DELETE`; checkbox `is_default=on` → `true` (`BffRoute.bools`); `303` page e, bhul hole `?error=<code>` (`edit` thake).
9. Checkout (10.16 item 2): login customer er thikana `select` e, default bachai; bachle form bhore, order API bodlay na ([website-pages.md](website-pages.md) item 10–11).

## Code er map

| File → function | Ki kore |
|---|---|
| `backend/internal/customer/address.go` → `AddressRoutes`, `Addresses`, `AddAddress`, `EditAddress`, `DeleteAddress` | HTTP |
| `website/lib/pages/addresses.dart` → `AddressesPage` | Page |
| `website/lib/services/bff.dart` → address er tin route, `BffRoute.bools` | Form forward |
| `packages/shared/lib/models/user.dart` → `Address`; `AccountRepository.addresses` | Model |
| `address.go` → `addressIn.clean`, `decodeAddress` | Trim, seema, phone normalize |
| `address.go` → `addressTx`, `lockUser`, `listAddresses`, `insertAddress`, `updateAddress`, `deleteAddress`, `clearDefault` | Tx ar SQL |

## Niyom ar tar test

| Niyom (design section) | Code e kothay | Test |
|---|---|---|
| Shudhu nijer shop ar user er row; onno er id `404` (Rule 3, 16) | protiti query `shop_id`, `user_id` | `TestAddressIntegration` |
| Customer session chhara `401` (3.2, 14.2 test 19) | `cmd/api/router.go` | `TestSessionRouteKind` |
| Naam 1–100, district/area 1–100, line 5–500, label max 40, phone 8.1 (8.19 item 10, Rule 6) | `addressIn.clean` | `TestAddressIntegration` |
| Max 10, `400 fields.address: too_many` (11.10 item 6) | `AddAddress`, `maxAddresses` | `TestAddressIntegration` |
| Prothom ta default; default muchle shobcheye notun ta; `is_default: false` e kichu na (11.10 item 6) | `AddAddress`, `updateAddress`, `deleteAddress` | `TestAddressIntegration` |
| Page: login chay, list, edit, add, 10 er por form na (10.16 item 1) | `AddressesPage` | `website/test/pages/addresses_test.dart` → `group('Address page (10.16 item 1)')` |
| Form add/edit/delete BFF diye, `303` | `bffRoutes` | `website/test/bff/bff_auth_test.dart` → `address form (10.16 item 1)` |

## Data

`addresses` (`001`): `addresses_one_default` ek user er ek default, `phone_bd` domain. Notun migration nai.

## Bhul hole ki hoy

- Bhul field `400 validation_failed` + `fields` (`invalid`, phone e `invalid_phone`); ochena field ba bhanga JSON `fields.body`.
- Zone ekhane dekha hoy na: je area te delivery nai sheta checkout e `409 area_not_served`.
- Anonymize hoya user (11.10 item 5) er write `404`.

## Bodlanor age mone rakho

- Order er thikana nijer snapshot (Rule 8); address bodlale ba muchle purono order bodlay na.
- Privacy export ar delete (M11 step 11, 12) `addresses` pore ar muche.
- Shima bodlale checkout er form (8.19 item 10) er sathe milao.

## Proshno-uttor

Nai.

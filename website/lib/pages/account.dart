import 'package:jaspr/dom.dart';
import 'package:jaspr/server.dart';
import 'package:shared/shared.dart';

import '../components/icon.dart';
import '../components/site.dart';
import '../seo/meta.dart';
import '../services/bff.dart';
import 'cart.dart';
import 'status.dart';

/// `/account` (10.1, 10.11 item 5): `__Host-sid` diye SSR e `GET /api/me`; naam, email ar SMS er bhasha (JS chhara form
/// `/_/account` e), logout. Session na thakle ba expire hole `303 /login?next=`. Cookie thake, tai `cacheControl`
/// `private, no-store` dey (10.3).
class AccountPage extends AsyncStatelessComponent {
  /// URL query (BFF er `error`).
  final Map<String, String> query;

  /// AccountPage.
  const AccountPage(this.query, {super.key});

  @override
  Future<Component> build(BuildContext context) async {
    final site = Site.of(context);
    Component login() => toLogin(context, site.href('/account'));

    final token = validSid(requestCookies(context));
    if (token == null) return login();
    final api = site.catalog.api;
    final User me;
    try {
      me = await AccountRepository(
        ApiClient(api.baseUrl, api.client, locale: api.locale, headers: api.headers, token: token),
      ).me();
    } on ApiError catch (e) {
      if (e.status == 401) return login();
      return pageError(context, e);
    }
    final error = query['error'];
    return div(classes: 'mx-auto max-w-sm space-y-6 px-4 py-8', [
      SeoHead(title: site.t('account.title'), noindex: true),
      div(classes: 'flex items-center gap-4', [
        span(classes: 'flex size-14 shrink-0 items-center justify-center rounded-full bg-primary text-on-primary', [
          const Icon(Icons.account, classes: 'size-7 shrink-0'),
        ]),
        div([
          h1(classes: 'text-2xl', [.text(site.t('account.title'))]),
          p(classes: 'text-muted', [
            .text(site.t('account.phone', {'phone': me.phone})),
          ]),
        ]),
      ]),
      if (error != null) p(classes: 'notice notice-danger', attributes: {'role': 'alert'}, [.text(site.error(error))]),
      // Menu card list: icon + lekha + chevron, puro sari link (44px+).
      ul(classes: 'card divide-y divide-line p-0', [
        for (final (path, icon, key) in const [
          ('/account/orders', Icons.truck, 'account.orders'),
          ('/account/addresses', Icons.home, 'address.title'),
          ('/account/wishlist', Icons.heart, 'wishlist.title'),
          ('/account/privacy', Icons.certified, 'privacy.title'),
        ])
          li([
            a(href: site.href(path), classes: 'flex min-h-12 items-center gap-3 px-4 hover:bg-tint', [
              Icon(icon, classes: 'size-5 shrink-0 text-primary'),
              span(classes: 'flex-1', [.text(site.t(key))]),
              const Icon(Icons.chevronRight, classes: 'size-5 shrink-0 text-muted'),
            ]),
          ]),
      ]),
      form(action: '/_/account', method: FormMethod.post, classes: 'card space-y-4', [
        label(classes: 'block space-y-1', [
          span(classes: 'text-sm', [.text(site.t('account.name'))]),
          input(
            type: InputType.text,
            name: 'name',
            value: me.name ?? '',
            classes: 'input',
            attributes: {'autocomplete': 'name', 'maxlength': '100'},
          ),
        ]),
        label(classes: 'block space-y-1', [
          span(classes: 'text-sm', [.text(site.t('account.email'))]),
          input(
            type: InputType.email,
            name: 'email',
            value: me.email ?? '',
            classes: 'input',
            attributes: {'autocomplete': 'email', 'maxlength': '254'},
          ),
        ]),
        label(classes: 'block space-y-1', [
          span(classes: 'text-sm', [.text(site.t('account.locale'))]),
          select(name: 'locale', classes: 'input', [
            for (final l in const ['bn', 'en'])
              option(value: l, selected: l == me.locale, [.text(site.t('account.locale.$l'))]),
          ]),
        ]),
        button(type: ButtonType.submit, classes: 'btn btn-primary w-full', [
          .text(site.t('account.save')),
        ]),
      ]),
      form(action: '/_/auth/logout', method: FormMethod.post, [
        button(type: ButtonType.submit, classes: 'btn btn-secondary w-full', [
          .text(site.t('account.logout')),
        ]),
      ]),
    ]);
  }
}

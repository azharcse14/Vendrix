import 'package:jaspr/dom.dart';
import 'package:jaspr/server.dart';
import 'package:shared/shared.dart';

import '../components/site.dart';
import '../seo/meta.dart';
import 'cart.dart';
import 'status.dart';

// Go er download er shima (11.10 item 4); ekhane shudhu link dekhano, asol check Go te.
const _downloadFor = Duration(days: 7);

/// `/account/privacy` (10.16 item 3): login chay; export ar delete request er JS chhara form, protitir obostha, `done`
/// export er download link. Delete `done` hole session revoke, tai `401` → `/login`.
class PrivacyPage extends AsyncStatelessComponent {
  /// URL query (BFF er `error`).
  final Map<String, String> query;

  /// PrivacyPage.
  const PrivacyPage(this.query, {super.key});

  @override
  Future<Component> build(BuildContext context) async {
    final site = Site.of(context);
    Component login() => toLogin(context, site.href('/account/privacy'));

    final api = personalApi(context);
    if (api == null || api.token == null) return login();
    final List<PrivacyRequest> items;
    try {
      items = await AccountRepository(api).privacyRequests();
    } on ApiError catch (e) {
      if (e.status == 401) return login();
      return pageError(context, e);
    }
    final error = query['error'];
    final since = DateTime.now().subtract(_downloadFor);
    final canDownload = items.any(
      (r) => r.kind == 'export' && r.status == 'done' && (r.doneAt?.isAfter(since) ?? false),
    );

    Component request(String kind, {bool confirm = false}) => form(
      id: 'privacy-$kind',
      action: '/_/account/privacy-requests',
      method: FormMethod.post,
      classes: 'card space-y-3',
      [
        p(classes: 'text-muted', [.text(site.t('privacy.${kind}_hint'))]),
        input(type: InputType.hidden, name: 'kind', value: kind),
        // `name` nai: browser `required` dhore, kintu Go te jay na (ochena field e `400`).
        if (confirm)
          label(classes: 'flex min-h-11 items-center gap-2', [
            input(type: InputType.checkbox, classes: 'size-5 shrink-0', attributes: {'required': ''}),
            span([.text(site.t('privacy.confirm'))]),
          ]),
        button(type: ButtonType.submit, classes: 'btn btn-secondary w-full', [.text(site.t('privacy.$kind'))]),
      ],
    );

    return div(classes: 'mx-auto max-w-screen-sm space-y-4 px-4 py-6', [
      SeoHead(title: site.t('privacy.title'), noindex: true),
      h1([.text(site.t('privacy.title'))]),
      if (error != null) p(classes: 'notice notice-danger', attributes: {'role': 'alert'}, [.text(site.error(error))]),
      if (canDownload)
        // `site.href` na: BFF er path e `/en` nai, bhasha `?lang=` e.
        a(href: '/_/account/export${site.locale == 'en' ? '?lang=en' : ''}', classes: 'btn btn-primary w-full', [
          .text(site.t('privacy.download')),
        ]),
      if (items.isNotEmpty) ...[
        h2(classes: 'text-xl', [.text(site.t('privacy.requests'))]),
        ul(id: 'privacy-requests', classes: 'card divide-y divide-line p-0', [
          for (final r in items)
            li(classes: 'flex items-center justify-between gap-3 px-4 py-3', [
              div([
                p([.text(site.t('privacy.${r.kind}'))]),
                p(classes: 'text-sm text-muted', [.text(site.date(r.createdAt))]),
              ]),
              span(classes: 'badge', [.text(site.t('privacy.status.${r.status}'))]),
            ]),
        ]),
      ],
      request('export'),
      request('delete', confirm: true),
    ]);
  }
}

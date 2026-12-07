import 'package:jaspr/dom.dart';
import 'package:jaspr/server.dart';

import '../components/site.dart';
import '../seo/meta.dart';

/// `/contact` (10.16 item 6): settings er `branding`; khali ta lukano.
class ContactPage extends StatelessComponent {
  /// ContactPage.
  const ContactPage({super.key});

  @override
  Component build(BuildContext context) {
    final site = Site.of(context);
    final s = site.settings;
    Component row(String key, Component value) => div([
      p(classes: 'text-sm text-muted', [.text(site.t(key))]),
      value,
    ]);
    Component link(String key, String href, String text) =>
        row(key, a(href: href, classes: 'flex min-h-11 items-center break-all underline', [.text(text)]));
    final address = s.address.of(site.locale);
    final rows = [
      if (s.phone case final v?) link('contact.phone', 'tel:$v', v),
      // wa.me te `+` chhara shudhu digit.
      if (s.whatsapp case final v?) link('contact.whatsapp', 'https://wa.me/${v.replaceAll(RegExp(r'\D'), '')}', v),
      if (s.email case final v?) link('contact.email', 'mailto:$v', v),
      if (address.trim().isNotEmpty) row('contact.address', p(classes: 'whitespace-pre-line', [.text(address)])),
    ];
    return div(classes: 'mx-auto max-w-screen-sm space-y-4 px-4 py-8', [
      SeoHead(title: site.t('contact.title')),
      h1([.text(site.t('contact.title'))]),
      if (rows.isNotEmpty) div(id: 'contact', classes: 'card space-y-3', rows),
      a(href: site.href('/complaint'), classes: 'btn btn-secondary w-full', [.text(site.t('complaint.title'))]),
    ]);
  }
}

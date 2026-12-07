import 'package:jaspr/dom.dart';
import 'package:jaspr/server.dart';

import '../components/plain_text.dart';
import '../components/site.dart';
import '../seo/meta.dart';
import 'status.dart';

/// `/faq` (10.16 item 6): `GET /api/policies/faq` er plain text; khali hole "ekhono lekha nai" (9.2).
class FaqPage extends AsyncStatelessComponent {
  /// FaqPage.
  const FaqPage({super.key});

  @override
  Future<Component> build(BuildContext context) async {
    final site = Site.of(context);
    final String body;
    try {
      body = (await site.catalog.policy('faq')).trim();
    } catch (e) {
      return pageError(context, e);
    }
    return article(classes: 'mx-auto max-w-screen-md space-y-3 px-4 py-8', [
      SeoHead(title: site.t('faq.title'), description: body.isEmpty ? null : body),
      h1(classes: 'mb-4', [.text(site.t('faq.title'))]),
      if (body.isEmpty) p(classes: 'text-muted', [.text(site.t('faq.empty'))]) else ...plainText(body),
    ]);
  }
}

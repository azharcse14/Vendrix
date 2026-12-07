import 'package:jaspr/dom.dart';
import 'package:jaspr/server.dart';

import '../components/site.dart';
import '../seo/meta.dart';
import '../services/locale.dart';
import '../services/print.dart';
import 'order.dart';
import 'print.dart';
import 'status.dart';

/// `/invoice/{token}` (10.16 item 4, 11.10 item 7): customer er A4 invoice, mask kora data. Print button na (browser er
/// menu), JS ar chrome na (`isPaperPage`); token page er header middleware e. Bhasha order er `locale`.
class InvoicePage extends AsyncStatelessComponent {
  /// `public_token` (Rule 11).
  final String token;

  /// InvoicePage.
  const InvoicePage(this.token, {super.key});

  @override
  Future<Component> build(BuildContext context) async {
    final site = Site.of(context);
    if (badToken(context, token) case final bad?) return bad;
    final ({Invoice invoice, String locale}) data;
    try {
      data = await loadOrderInvoice(site.catalog.api, token);
    } catch (e) {
      return pageError(context, e);
    }
    // Order er bhashar URL e pathano, jate `<html lang>` ar lekha mile; shop e `en` bondho hole Bangla-i thake.
    final want = data.locale == 'en' && site.hasEnglish ? 'en' : 'bn';
    if (want != site.locale) {
      context.setHeader('location', localePath(want, '/invoice/$token'));
      context.setStatusCode(303);
      return const Component.empty();
    }
    final title = site.t('print.invoice');
    return div(classes: 'paper-a4', [
      SeoHead(title: title, noindex: true),
      pageSize(),
      div(classes: 'notice mb-4 max-w-none flex-wrap items-center justify-between gap-2 print:hidden', [
        span([.text(site.t('invoice.hint'))]),
        a(href: site.href('/order/$token'), classes: 'inline-flex min-h-11 items-center underline', [
          .text(site.t('order.done.view')),
        ]),
      ]),
      invoiceSheet(site, title, data.invoice),
    ]);
  }
}

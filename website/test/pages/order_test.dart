import 'dart:convert';

import 'package:html/dom.dart' as dom;
import 'package:html/parser.dart' show parse;
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:jaspr/server.dart';
import 'package:shared/shared.dart';
import 'package:shelf/shelf.dart' show Pipeline;
import 'package:test/test.dart';
import 'package:website/main.server.options.dart';
import 'package:website/services/cache_control.dart';
import 'package:website/services/config.dart';
import 'package:website/services/render.dart';
import 'package:website/services/security_headers.dart';
import 'package:website/services/settings_cache.dart';

void main() {
  setUpAll(() => Jaspr.initializeApp(options: defaultServerOptions));

  final cfg = Config.fromEnv({
    'API_BASE_URL': 'http://api.test',
    'JASPR_INTERNAL_SECRET': 's',
    'IMAGE_BASE_URL': 'https://img.test',
    'IMAGE_RESIZE': 'none',
    'TURNSTILE_SITE_KEY': '1x00000000000000000000AA',
  });
  const t = Translator('bn');
  const tok = 'QWERTYUIOPASDFGHJKLZXCVBNM';
  const json = {'content-type': 'application/json; charset=utf-8'};

  Map<String, dynamic> summary(String status) => {
    'order_number': 'VX-100001',
    'display_status': status,
    'placed_at': '2026-11-16T04:00:00Z',
    'customer_name': 'রহিম',
    'phone_masked': '+88017****5678',
    'district': 'Dhaka',
    'area': 'Mirpur',
    'payment_method': 'cod',
    'total': 176000,
    'items': [
      {
        'name': {'bn': 'লাল চাল', 'en': 'Red rice'},
        'variant_label': {'bn': '৫ কেজি', 'en': '5 kg'},
        'quantity': 2,
        'line_total': 170000,
      },
    ],
  };
  var status = 'pending';
  var canCancel = true;
  var canReview = false;
  var method = 'cod';
  var payStatus = 'unpaid';
  var canPay = false;
  var orders = <Map<String, dynamic>>[];
  late List<http.Request> seen;
  final api = MockClient((r) async {
    seen.add(r);
    final auth = r.headers['Authorization'];
    if (auth != null && auth != 'Bearer GOOD') {
      return http.Response('{"error":{"code":"session_expired","message":""}}', 401, headers: json);
    }
    final Object? body = switch (r.url.path) {
      '/api/orders/$tok' => {
        ...summary(status),
        'payment_method': method,
        'payment_status': payStatus,
        'can_pay': canPay,
        'recipient_name': 'করিম',
        'recipient_phone_masked': '+88018****1111',
        'subtotal': 170000,
        'discount': 0,
        'delivery_charge': 6000,
        'delivery_deadline': '2026-11-21T04:00:00Z',
        'can_cancel': canCancel,
        'can_review': canReview,
        'history': [
          {'status': 'pending', 'at': '2026-11-16T04:00:00Z'},
          {'status': 'confirmed', 'at': '2026-11-16T05:00:00Z'},
        ],
      },
      '/api/confirm/$tok' => summary(status),
      '/api/me' => {'phone': '01712345678', 'name': null, 'email': null, 'locale': 'bn'},
      '/api/me/orders' => {
        'items': orders,
        'page': int.parse(r.url.queryParameters['page'] ?? '1'),
        'limit': 20,
        'total': orders.isEmpty ? 0 : 21,
      },
      _ => null,
    };
    if (body == null) return http.Response('{"error":{"code":"not_found","message":""}}', 404, headers: json);
    return http.Response(jsonEncode(body), 200, headers: json);
  });

  Future<ShopSettings> shop(String _) async => const ShopSettings(
    PublicSettings({
      'locales': {
        'enabled': ['bn', 'en'],
      },
    }),
    1,
    {},
  );

  // Asol pipeline er header middleware shoho (token page er header).
  Future<(Response, String, dom.Document)> page(String path, {String? cookie}) async {
    seen = [];
    final handler = const Pipeline()
        .addMiddleware(securityHeaders(Uri.parse('https://img.test')))
        .addMiddleware(cacheControl())
        .addHandler(serveApp((r, render) => renderPage(r, render, shop, cfg: cfg, client: api, log: (_) {})));
    final res = await handler(
      Request('GET', Uri.parse('http://shop.test$path'), headers: {'host': 'shop.test', 'cookie': ?cookie}),
    );
    final html = await res.readAsString();
    return (res, html, parse(html));
  }

  setUp(() {
    status = 'pending';
    canCancel = true;
    canReview = false;
    method = 'cod';
    payStatus = 'unpaid';
    canPay = false;
    orders = [
      {
        'order_number': 'VX-100002',
        'public_token': 'TOKEN2TOKEN2TOKEN2TOKEN2TO',
        'display_status': 'confirmed',
        'total': 50000,
        'placed_at': '2026-11-15T04:00:00Z',
      },
    ];
  });

  // Status lekha nijer element e (badge; rong only na, 10.5 v1.38).
  bool ownText(dom.Element root, String text) =>
      root.querySelectorAll('*').any((e) => e.children.isEmpty && e.text.trim() == text);
  List<String> headings(dom.Document doc) =>
      doc.querySelectorAll('main h1, main h2, main h3').map((e) => e.localName!).toList();

  void tokenHeaders(Response res, String html, dom.Document doc, String path) {
    expect(res.headers['referrer-policy'], 'no-referrer', reason: path);
    expect(res.headers['x-robots-tag'], 'noindex', reason: path);
    expect(res.headers['cache-control'], 'private, no-store', reason: path);
    expect(doc.querySelector('meta[name="robots"]')!.attributes['content'], 'noindex', reason: path);
    // Third-party script na (10.1 v1.5): shudhu nijer path er script.
    for (final s in doc.querySelectorAll('script[src]')) {
      expect(s.attributes['src'], startsWith('/'), reason: path);
    }
    expect(res.headers['content-security-policy'], isNot(contains('challenges.cloudflare.com')), reason: path);
  }

  group('Order page /order/{token} (10.1, 10.13 item 4, 8.19 item 6)', () {
    test('mask kora data, status, item, taka; can_cancel e cancel form; token header', () async {
      final (res, html, doc) = await page('/order/$tok');
      expect(res.statusCode, 200);
      tokenHeaders(res, html, doc, '/order/$tok');
      expect(seen.where((r) => r.url.path == '/api/orders/$tok'), hasLength(1));
      final text = doc.body!.text;
      expect(doc.querySelector('h1')!.text, t.t('order.title', {'number': 'VX-100001'}));
      expect(text, contains(t.t('order.status.pending')));
      expect(text, contains('+88017****5678'));
      expect(text, contains('+88018****1111'));
      expect(text, contains('করিম'));
      expect(text, contains('Mirpur'));
      expect(text, contains('লাল চাল'));
      expect(text, contains('৫ কেজি'));
      expect(text, contains('৳১,৭৬০')); // total API er (Rule 1)
      expect(text, contains('৳৬০')); // delivery
      expect(text, contains(t.t('order.payment.cod')));
      final cancel = doc.querySelector('form[action="/_/orders/$tok/cancel"]')!;
      expect(cancel.attributes['method'], 'post');
      expect(cancel.querySelector('input[name="reason"]')!.attributes['maxlength'], '200');
      expect(cancel.querySelector('button[type="submit"]')!.text, t.t('order.cancel'));
    });

    test('heading order h1 → h2, status badge lekha, cancel reason <details> e (10.5 v1.38)', () async {
      final (_, _, doc) = await page('/order/$tok');
      expect(headings(doc), ['h1', 'h2', 'h2']); // itihash, item
      expect(ownText(doc.querySelector('main')!, t.t('order.status.pending')), isTrue);
      final cancel = doc.querySelector('form[action="/_/orders/$tok/cancel"]')!;
      expect(cancel.querySelector('details summary')!.text.trim(), t.t('order.cancel_reason'));
      expect(cancel.querySelector('details input[name="reason"]'), isNotNull);
      // Submit details er baire: reason na khulei cancel hoy.
      expect(cancel.querySelector('details button'), isNull);
    });

    test('status timeline: history er protiti ghotona ol e, tarikh shoho, shesh step current (v1.61)', () async {
      final (_, _, doc) = await page('/order/$tok');
      expect(doc.querySelectorAll('main h2').first.text.trim(), t.t('track.history'));
      final steps = doc.querySelectorAll('main ol > li');
      expect(steps, hasLength(2));
      expect(steps[0].text, contains(t.t('order.status.pending')));
      expect(steps[1].text, contains(t.t('order.status.confirmed')));
      expect(steps[1].text, contains('১৬')); // tarikh shop er digit e
      expect(steps.map((e) => e.attributes['aria-current']), [null, 'step']);
    });

    test('English: /en/order e cancel form ?lang=en (no-referrer e Referer nai, 10.13 item 7)', () async {
      final (_, _, doc) = await page('/en/order/$tok');
      expect(doc.querySelector('form[action="/_/orders/$tok/cancel?lang=en"]'), isNotNull);
      expect(doc.body!.text, contains('Red rice'));
    });

    test('can_review hole review page er link (/en shoho), na hole na (10.14 item 2)', () async {
      var (_, _, doc) = await page('/order/$tok');
      expect(doc.querySelector('a[href="/order/$tok/review"]'), isNull);
      canReview = true;
      (_, _, doc) = await page('/order/$tok');
      expect(doc.querySelector('a[href="/order/$tok/review"]')!.text, t.t('review.title'));
      (_, _, doc) = await page('/en/order/$tok');
      expect(doc.querySelector('a[href="/en/order/$tok/review"]'), isNotNull);
    });

    test('invoice er link (/en shoho), cancelled e na (10.16 item 4)', () async {
      var (_, _, doc) = await page('/order/$tok');
      expect(doc.querySelector('a[href="/invoice/$tok"]')!.text, t.t('order.invoice'));
      (_, _, doc) = await page('/en/order/$tok');
      expect(doc.querySelector('a[href="/en/invoice/$tok"]'), isNotNull);
      status = 'cancelled';
      (_, _, doc) = await page('/order/$tok');
      expect(doc.querySelector('a[href="/invoice/$tok"]'), isNull);
    });

    test('can_cancel false: cancel form na; cancelled e lekha', () async {
      canCancel = false;
      status = 'cancelled';
      final (_, _, doc) = await page('/order/$tok');
      expect(doc.querySelector('form[action^="/_/orders/"]'), isNull);
      expect(doc.body!.text, contains(t.t('order.cancelled')));
    });

    test('BFF er ?error=<code> lekha', () async {
      final (_, _, doc) = await page('/order/$tok?error=invalid_transition');
      expect(doc.querySelector('[role="alert"]')!.text, t.t('error.invalid_transition'));
    });

    test('token nai (404) ba bhul okkhor: 404 page, bhul okkhor e API call na', () async {
      final (res, _, _) = await page('/order/NOTATOKENNOTATOKENNOTATOKE');
      expect(res.statusCode, 404);
      final (bad, _, _) = await page('/order/a.b');
      expect(bad.statusCode, 404);
      expect(seen.where((r) => r.url.path.startsWith('/api/orders')), isEmpty);
    });
  });

  group('Done page /order/{token}/done (10.6)', () {
    test('number, pending e confirm SMS er kotha, confirm button na, account er kotha, order link', () async {
      final (res, html, doc) = await page('/order/$tok/done');
      expect(res.statusCode, 200);
      tokenHeaders(res, html, doc, '/order/$tok/done');
      final text = doc.body!.text;
      expect(doc.querySelector('h1')!.text, t.t('order.done.title'));
      expect(text, contains(t.t('track.number')));
      // Number nijer element e boro kore (10.5 v1.38, plan 5).
      expect(ownText(doc.querySelector('main')!, 'VX-100001'), isTrue);
      expect(headings(doc), ['h1']);
      expect(text, contains(t.t('order.done.confirm_sms')));
      expect(text, contains(t.t('order.done.signup')));
      expect(doc.querySelector('main form'), isNull); // Layout er search form chhara
      expect(doc.querySelector('main a[href="/order/$tok"]')!.text.trim(), t.t('order.done.view'));
      // Porer kaj: kenakata chaliye jawa (home).
      expect(doc.querySelector('main a[href="/"]')!.text.trim(), t.t('page.home_link'));
    });

    test('confirmed: confirm SMS er kotha na, shudhu SMS update', () async {
      status = 'confirmed';
      final (_, _, doc) = await page('/order/$tok/done');
      expect(doc.body!.text, isNot(contains(t.t('order.done.confirm_sms'))));
      expect(doc.body!.text, contains(t.t('order.done.sms')));
    });
  });

  group('Online payment: order ar done page (10.15 item 2, 4)', () {
    setUp(() {
      method = 'sslcommerz';
      payStatus = 'pending';
      canPay = true;
    });

    dom.Element? payForm(dom.Document doc) => doc.querySelector('main form[action^="/_/orders/$tok/pay"]');

    test('unpaid: obostha, baki lekha, JS chhara pay button; CSP form-action e gateway; token header', () async {
      for (final path in ['/order/$tok', '/order/$tok/done']) {
        final (res, html, doc) = await page(path);
        tokenHeaders(res, html, doc, path);
        expect(doc.body!.text, contains(t.t('print.payment_status.pending')), reason: path);
        expect(doc.body!.text, contains(t.t('order.pay.due')), reason: path);
        // Online pending mane COD confirm SMS na.
        expect(doc.body!.text, isNot(contains(t.t('order.done.confirm_sms'))), reason: path);
        expect(payForm(doc)!.attributes['method'], 'post', reason: path);
        expect(payForm(doc)!.querySelector('button[type="submit"]')!.text, t.t('order.pay.button'), reason: path);
        expect(
          res.headers['content-security-policy'],
          contains("form-action 'self' https://sandbox.sslcommerz.com https://securepay.sslcommerz.com;"),
          reason: path,
        );
      }
      final (_, _, doc) = await page('/en/order/$tok/done');
      expect(doc.querySelector('form[action="/_/orders/$tok/pay?lang=en"]'), isNotNull);
    });

    test('?payment= shudhu lekha bachai; success eo pending thakle "check hocche" ar abar dekho link', () async {
      for (final (query, key) in [('fail', 'order.pay.failed'), ('cancel', 'order.pay.cancelled')]) {
        final (_, _, doc) = await page('/order/$tok/done?payment=$query');
        expect(doc.body!.text, contains(t.t(key)));
        expect(payForm(doc), isNotNull);
      }
      final (_, _, doc) = await page('/order/$tok/done?payment=success');
      expect(doc.body!.text, contains(t.t('order.pay.checking')));
      expect(doc.body!.text, isNot(contains(t.t('print.payment_status.paid'))));
      final again = doc.querySelector('main a[href="/order/$tok/done?payment=success"]')!;
      expect(again.text.trim(), t.t('order.pay.check_again'));
    });

    test('paid shudhu API theke: query fail holeo paid, button na', () async {
      payStatus = 'paid';
      canPay = false;
      final (_, _, doc) = await page('/order/$tok/done?payment=fail');
      expect(doc.body!.text, contains(t.t('print.payment_status.paid')));
      expect(doc.body!.text, isNot(contains(t.t('order.pay.failed'))));
      expect(doc.body!.text, contains(t.t('order.done.sms')));
      expect(payForm(doc), isNull);
    });

    test('cancelled: taka na dile karon, dile ferot er kotha; button na', () async {
      status = 'cancelled';
      canPay = false;
      for (final path in ['/order/$tok', '/order/$tok/done?payment=success']) {
        payStatus = 'pending';
        var (_, _, doc) = await page(path);
        expect(doc.body!.text, contains(t.t('order.pay.not_completed')), reason: path);
        expect(doc.body!.text, isNot(contains(t.t('order.pay.checking'))), reason: path);
        expect(payForm(doc), isNull, reason: path);
        payStatus = 'paid';
        (_, _, doc) = await page(path);
        expect(doc.body!.text, contains(t.t('order.pay.refund')), reason: path);
      }
    });

    test('COD: payment er obostha, button, gateway CSP kichu na', () async {
      method = 'cod';
      payStatus = 'unpaid';
      canPay = false;
      final (_, _, doc) = await page('/order/$tok');
      expect(doc.body!.text, isNot(contains(t.t('print.payment_status'))));
      expect(payForm(doc), isNull);
    });
  });

  group('COD confirm /confirm/{token} (8.10, 10.1)', () {
    test('pending: summary (mask) ar confirm form; token header', () async {
      final (res, html, doc) = await page('/confirm/$tok');
      expect(res.statusCode, 200);
      tokenHeaders(res, html, doc, '/confirm/$tok');
      expect(seen.where((r) => r.url.path == '/api/confirm/$tok'), hasLength(1));
      expect(doc.querySelector('h1')!.text, t.t('confirm.title'));
      expect(doc.body!.text, contains('+88017****5678'));
      expect(doc.body!.text, contains('VX-100001'));
      final form = doc.querySelector('form[action="/_/confirm/$tok"]')!;
      expect(form.attributes['method'], 'post');
      expect(form.querySelector('button[type="submit"]')!.text, t.t('confirm.submit'));
    });

    test('confirm hoye gele: done lekha, form na', () async {
      status = 'confirmed';
      final (_, _, doc) = await page('/confirm/$tok');
      expect(doc.body!.text, contains(t.t('confirm.done')));
      expect(doc.querySelector('form[action^="/_/confirm/"]'), isNull);
      expect(ownText(doc.querySelector('main')!, t.t('order.status.confirmed')), isTrue);
    });

    test('ochena token 404', () async {
      final (res, _, _) = await page('/confirm/NOTATOKENNOTATOKENNOTATOKE');
      expect(res.statusCode, 404);
    });
  });

  group('/account/orders (10.13 item 5)', () {
    test('login chhara 303 /login?next=, API call na', () async {
      final (res, _, _) = await page('/account/orders');
      expect(res.statusCode, 303);
      expect(res.headers['location'], '/login?next=%2Faccount%2Forders');
      expect(seen, isEmpty);
    });

    test('login: Bearer diye /api/me/orders, card e order link, status, total; porer page link', () async {
      final (res, _, doc) = await page('/account/orders', cookie: '__Host-sid=GOOD');
      expect(res.statusCode, 200);
      expect(seen.singleWhere((r) => r.url.path == '/api/me/orders').headers['Authorization'], 'Bearer GOOD');
      expect(doc.querySelector('h1')!.text, t.t('account.orders'));
      expect(doc.querySelector('a[href="/order/TOKEN2TOKEN2TOKEN2TOKEN2TO"]')!.text, contains('VX-100002'));
      expect(doc.body!.text, contains(t.t('order.status.confirmed')));
      expect(doc.body!.text, contains('৳৫০০'));
      expect(doc.querySelector('a[href="/account/orders?page=2"]'), isNotNull);
      expect(doc.querySelector('meta[name="robots"]')!.attributes['content'], 'noindex');
      // Card: number link, status badge lekha, tarikh, total ek li te.
      final card = doc.querySelector('main li')!;
      expect(card.querySelector('a[href="/order/TOKEN2TOKEN2TOKEN2TOKEN2TO"]'), isNotNull);
      expect(ownText(card, t.t('order.status.confirmed')), isTrue);
      expect(card.text, contains('৳৫০০'));
    });

    test('khali: empty state lekha ar home link, list na', () async {
      orders = [];
      final (_, _, doc) = await page('/account/orders', cookie: '__Host-sid=GOOD');
      expect(doc.querySelector('main')!.text, contains(t.t('account.orders.empty')));
      expect(doc.querySelector('main a[href="/"]')!.text.trim(), t.t('page.home_link'));
      expect(doc.querySelector('main ul'), isNull);
    });

    test('?page=2 API te jay; session expire e 303', () async {
      await page('/account/orders?page=2', cookie: '__Host-sid=GOOD');
      expect(seen.singleWhere((r) => r.url.path == '/api/me/orders').url.queryParameters['page'], '2');
      final (res, _, _) = await page('/account/orders', cookie: '__Host-sid=OLD');
      expect(res.statusCode, 303);
    });

    test('/account e orders link', () async {
      final (_, _, doc) = await page('/account', cookie: '__Host-sid=GOOD');
      expect(doc.querySelector('main a[href="/account/orders"]')!.text, t.t('account.orders'));
    });
  });
}

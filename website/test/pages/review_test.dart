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

  Map<String, dynamic> item(int id, String name, {bool canReview = true, Map<String, dynamic>? review}) => {
    'product_id': id,
    'name': {'bn': name, 'en': 'Item $id'},
    'can_review': canReview,
    'review': review,
  };
  Map<String, dynamic> mine(String comment, {bool editable = true}) => {
    'rating': 4,
    'comment': comment,
    'reviewer_name': 'রহিম <b>',
    'is_editable': editable,
  };
  var items = <Map<String, dynamic>>[];
  final api = MockClient((r) async {
    if (r.url.path != '/api/orders/$tok/reviews') {
      return http.Response('{"error":{"code":"not_found","message":""}}', 404, headers: json);
    }
    return http.Response(jsonEncode({'items': items}), 200, headers: json);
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
  Future<(Response, dom.Document)> page(String path) async {
    final handler = const Pipeline()
        .addMiddleware(securityHeaders(Uri.parse('https://img.test')))
        .addMiddleware(cacheControl())
        .addHandler(serveApp((r, render) => renderPage(r, render, shop, cfg: cfg, client: api, log: (_) {})));
    final res = await handler(Request('GET', Uri.parse('http://shop.test$path'), headers: {'host': 'shop.test'}));
    return (res, parse(await res.readAsString()));
  }

  setUp(
    () => items = [
      item(1, 'লাল চাল'),
      item(2, 'মধু', review: mine('ভালো <script>x</script>\nআবার নেব')),
      item(3, 'ঘি', canReview: false, review: mine('পুরনো <i>মত</i>', editable: false)),
    ],
  );

  group('Review page /order/{token}/review (10.14)', () {
    test('review dewa jay emon protiti product er JS chhara form; native radio + label', () async {
      final (res, doc) = await page('/order/$tok/review');
      expect(res.statusCode, 200);
      expect(doc.querySelector('h1')!.text, t.t('review.title'));
      final forms = doc.querySelectorAll('main form');
      expect(forms, hasLength(2));
      for (final f in forms) {
        expect(f.attributes['action'], '/_/review/$tok');
        expect(f.attributes['method'], 'post');
        expect(f.querySelector('input[type="hidden"][name="order_token"]')!.attributes['value'], tok);
        final radios = f.querySelectorAll('fieldset label input[type="radio"][name="rating"][required]');
        expect(radios.map((e) => e.attributes['value']), ['1', '2', '3', '4', '5']);
        expect(f.querySelector('fieldset legend')!.text, t.t('review.rating'));
        expect(f.querySelectorAll('fieldset label')[1].text, contains('২ তারা'));
        final name = f.querySelector('label input[name="reviewer_name"]')!;
        expect(name.attributes['maxlength'], '50');
        expect(name.attributes.containsKey('required'), isTrue);
        expect(f.querySelector('label textarea[name="comment"]')!.attributes['maxlength'], '1000');
        expect(f.querySelector('button[type="submit"]'), isNotNull);
      }
      expect(forms[0].querySelector('input[name="product_id"]')!.attributes['value'], '1');
      expect(forms[0].parent!.text, contains('লাল চাল'));
    });

    test('notun form khali (naam order theke bhora na); ager review bhora', () async {
      final (_, doc) = await page('/order/$tok/review');
      final [fresh, edit] = doc.querySelectorAll('main form');
      expect(fresh.querySelector('input[name="reviewer_name"]')!.attributes['value'], anyOf(isNull, ''));
      expect(fresh.querySelector('input[checked]'), isNull);
      expect(fresh.querySelector('textarea')!.text, '');
      expect(fresh.querySelector('button')!.text, t.t('review.submit'));
      expect(edit.querySelector('input[name="reviewer_name"]')!.attributes['value'], 'রহিম <b>');
      expect(edit.querySelector('input[checked]')!.attributes['value'], '4');
      expect(edit.querySelector('textarea')!.text, 'ভালো <script>x</script>\nআবার নেব');
      expect(edit.querySelector('button')!.text, t.t('review.update'));
    });

    test('edit bondho: shudhu lekha, form na; comment escape', () async {
      items = [items[2]];
      final (_, doc) = await page('/order/$tok/review');
      expect(doc.querySelector('main form'), isNull);
      final main = doc.querySelector('main')!;
      expect(main.text, contains('ঘি'));
      expect(main.text, contains('৪ তারা'));
      expect(main.text, contains('পুরনো <i>মত</i>'));
      expect(main.text, contains(t.t('review.locked')));
      expect(main.querySelector('i'), isNull);
    });

    test('item nai (delivered na): empty state, order page e link', () async {
      items = [];
      final (res, doc) = await page('/order/$tok/review');
      expect(res.statusCode, 200);
      expect(doc.querySelector('main form'), isNull);
      expect(doc.querySelector('main')!.text, contains(t.t('review.empty')));
      expect(doc.querySelector('main a[href="/order/$tok"]'), isNotNull);
    });

    test('bhul token 404', () async {
      for (final p in ['/order/NOPE/review', '/order/a.b/review']) {
        expect((await page(p)).$1.statusCode, 404, reason: p);
      }
    });

    test('token header, noindex, bairer script na (14.2 test 38)', () async {
      for (final p in ['/order/$tok/review', '/en/order/$tok/review']) {
        final (res, doc) = await page(p);
        expect(res.headers['referrer-policy'], 'no-referrer', reason: p);
        expect(res.headers['x-robots-tag'], 'noindex', reason: p);
        expect(res.headers['cache-control'], 'private, no-store', reason: p);
        expect(doc.querySelector('meta[name="robots"]')!.attributes['content'], 'noindex', reason: p);
        for (final s in doc.querySelectorAll('script[src]')) {
          expect(s.attributes['src'], startsWith('/'), reason: p);
        }
      }
    });

    test('?error= er lekha role=alert e; ochena code internal', () async {
      var (_, doc) = await page('/order/$tok/review?error=review_locked');
      expect(doc.querySelector('main [role="alert"]')!.text, t.t('error.review_locked'));
      (_, doc) = await page('/order/$tok/review?error=%3Cscript%3E');
      expect(doc.querySelector('main [role="alert"]')!.text, t.t('error.internal'));
    });

    test('/en: ingreji lekha ar naam, form ?lang=en', () async {
      final (_, doc) = await page('/en/order/$tok/review');
      expect(doc.querySelector('h1')!.text, const Translator('en').t('review.title'));
      expect(doc.querySelector('main')!.text, contains('Item 1'));
      expect(doc.querySelectorAll('form[action="/_/review/$tok?lang=en"]'), hasLength(2));
    });
  });
}

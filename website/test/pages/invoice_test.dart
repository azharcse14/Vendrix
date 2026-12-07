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
  const bn = Translator('bn'), en = Translator('en');
  const json = {'content-type': 'application/json; charset=utf-8'};
  var orderLocale = 'bn';
  var english = true;
  final calls = <String>[];
  final api = MockClient((r) async {
    calls.add(r.url.path);
    if (r.url.path != '/api/orders/TOK/invoice') {
      return http.Response('{"error":{"code":"not_found","message":""}}', 404, headers: json);
    }
    return http.Response(
      jsonEncode({
        'order_number': 'VX-100001',
        'locale': orderLocale,
        'placed_at': '2026-11-16T04:00:00Z',
        'customer_name': 'রহিম',
        'customer_phone': '+88017****5678',
        'recipient_name': 'করিম',
        'recipient_phone': '+88018****5678',
        'district': 'Dhaka',
        'area': 'Mirpur',
        'address': '',
        'payment_method': 'cod',
        'payment_status': 'unpaid',
        'subtotal': 170000,
        'discount': 5000,
        'delivery_charge': 6000,
        'total': 171000,
        'items': [
          {
            'product_name': {'bn': 'লাল চাল', 'en': 'Red rice'},
            'variant_label': {'bn': '৫ কেজি', 'en': '5 kg'},
            'sku': 'R8',
            'quantity': 2,
            'variable_weight': false,
            'ordered_weight_g': null,
            'packed_weight_g': null,
            'unit_price': 85000,
            'line_total': 170000,
          },
        ],
      }),
      200,
      headers: json,
    );
  });

  Future<ShopSettings> shop(String _) async => ShopSettings(
    PublicSettings({
      'branding': {
        'name': {'bn': 'সবুজ বাজার', 'en': 'Sobuj Bazar'},
      },
      'locales': {
        'enabled': english ? ['bn', 'en'] : ['bn'],
      },
    }),
    1,
    const {},
  );

  Future<(Response, String, dom.Document)> page(String path) async {
    final handler = const Pipeline()
        .addMiddleware(securityHeaders(Uri.parse('https://img.test')))
        .addMiddleware(cacheControl())
        .addHandler(serveApp((r, render) => renderPage(r, render, shop, cfg: cfg, client: api, log: (_) {})));
    final res = await handler(Request('GET', Uri.parse('http://shop.test$path'), headers: {'host': 'shop.test'}));
    final html = await res.readAsString();
    return (res, html, parse(html));
  }

  group('Invoice /invoice/{token} (10.16 item 4, 11.10 item 7)', () {
    setUp(() {
      orderLocale = 'bn';
      english = true;
      calls.clear();
    });

    test('mask kora data, taka API er; token page header, script na (14.2 test 38), chrome na, A4', () async {
      final (res, html, doc) = await page('/invoice/TOK');
      expect(res.statusCode, 200);
      expect(res.headers['cache-control'], 'private, no-store');
      expect(res.headers['referrer-policy'], 'no-referrer');
      expect(res.headers['x-robots-tag'], 'noindex');
      expect(doc.querySelector('meta[name="robots"]')!.attributes['content'], 'noindex');
      expect(doc.querySelectorAll('script'), isEmpty);
      expect(doc.querySelector('body > header, footer, nav, button'), isNull);
      expect(doc.querySelector('style[data-print]')!.text, contains('size:A4'));
      final text = doc.body!.text;
      for (final s in [
        bn.t('print.invoice'),
        'VX-100001',
        'সবুজ বাজার',
        'রহিম, +88017****5678',
        'করিম, +88018****5678',
        'Mirpur, Dhaka',
        'লাল চাল (৫ কেজি)',
        formatTaka(85000, 'bn'),
        formatTaka(170000, 'bn'),
        formatTaka(-5000, 'bn'),
        formatTaka(6000, 'bn'),
        formatTaka(171000, 'bn'),
      ]) {
        expect(text, contains(s));
      }
      expect(text, isNot(contains(', Mirpur, Dhaka')));
      // Screen e hint ar order e ferot link, print e na.
      final screen = doc.querySelector('.print\\:hidden')!;
      expect(screen.text, contains(bn.t('invoice.hint')));
      expect(screen.querySelector('a')!.attributes['href'], '/order/TOK');
    });

    test('bhasha order er locale, URL er na', () async {
      orderLocale = 'en';
      var (res, _, doc) = await page('/invoice/TOK');
      expect(res.statusCode, 303);
      expect(res.headers['location'], '/en/invoice/TOK');
      (res, _, doc) = await page('/en/invoice/TOK');
      expect(res.statusCode, 200);
      expect(doc.documentElement!.attributes['lang'], 'en');
      expect(doc.querySelector('h1')!.text, en.t('print.invoice'));
      orderLocale = 'bn';
      (res, _, _) = await page('/en/invoice/TOK');
      expect(res.statusCode, 303);
      expect(res.headers['location'], '/invoice/TOK');
      // shop e en bondho: en order o Bangla te, redirect na
      orderLocale = 'en';
      english = false;
      (res, _, doc) = await page('/invoice/TOK');
      expect(res.statusCode, 200);
      expect(doc.querySelector('h1')!.text, bn.t('print.invoice'));
    });

    test('ochena token 404; bhul okkhor e API call na', () async {
      var (res, _, _) = await page('/invoice/NOPE');
      expect(res.statusCode, 404);
      calls.clear();
      (res, _, _) = await page('/invoice/a.b');
      expect(res.statusCode, 404);
      expect(calls, isNot(contains(startsWith('/api/orders/'))));
    });
  });
}

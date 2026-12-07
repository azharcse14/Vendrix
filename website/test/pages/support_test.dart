import 'dart:convert';

import 'package:html/parser.dart' show parse;
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:jaspr/server.dart';
import 'package:shared/shared.dart';
import 'package:test/test.dart';
import 'package:website/main.server.options.dart';
import 'package:website/services/config.dart';
import 'package:website/services/render.dart';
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
  const json = {'content-type': 'application/json; charset=utf-8'};

  late String faq;
  final api = MockClient((r) async {
    if (r.url.path == '/api/policies/faq') {
      return http.Response(jsonEncode({'kind': 'faq', 'body': faq}), 200, headers: json);
    }
    return http.Response('{"error":{"code":"not_found","message":""}}', 404, headers: json);
  });
  late Map<String, Object?> branding;
  Future<ShopSettings> shop(String _) async => ShopSettings(
    PublicSettings({
      'branding': branding,
      'locales': {
        'enabled': ['bn', 'en'],
      },
    }),
    1,
    const {},
  );

  Future<(Response, String)> get(String path) async {
    final handler = serveApp((r, render) => renderPage(r, render, shop, cfg: cfg, client: api, log: (_) {}));
    final res = await handler(Request('GET', Uri.parse('http://shop.test$path'), headers: {'host': 'shop.test'}));
    return (res, await res.readAsString());
  }

  setUp(() {
    faq = 'প্রশ্ন <b>এক</b>\nউত্তর\n\nপ্রশ্ন দুই';
    branding = {
      'phone': '+8801711000000',
      'whatsapp': '+8801811000000',
      'email': 'hi@shop.test',
      'address': {'bn': 'বাড়ি ১ <i>', 'en': 'House 1'},
    };
  });

  group('Complaint page (10.16 item 5)', () {
    test('form: BFF action, Go er shima (required, maxlength), honeypot, Turnstile; bn ar en', () async {
      for (final (locale, prefix) in [('bn', ''), ('en', '/en')]) {
        final (res, body) = await get('$prefix/complaint');
        expect(res.statusCode, 200);
        final doc = parse(body);
        final t = Translator(locale);
        expect(doc.querySelector('h1')!.text, t.t('complaint.title'));
        final form = doc.querySelector('form#complaint')!;
        expect(form.attributes['action'], '/_/complaint');
        expect(form.attributes['method'], 'post');
        Map<String, String> attrs(String name) =>
            form.querySelector('[name="$name"]')!.attributes.cast<String, String>();
        for (final (name, max) in [('name', '100'), ('message', '2000'), ('order_number', '20')]) {
          expect(attrs(name)['maxlength'], max, reason: name);
        }
        for (final name in ['name', 'phone', 'message']) {
          expect(attrs(name).containsKey('required'), isTrue, reason: name);
        }
        expect(attrs('order_number').containsKey('required'), isFalse);
        expect(attrs('website')['tabindex'], '-1');
        final widget = form.querySelector('.cf-turnstile')!.attributes;
        expect(widget['data-response-field-name'], 'turnstile_token');
        expect(widget['data-sitekey'], cfg.turnstileSiteKey);
        // Go ochena field e 400, tai ei form e ei kotai (hidden o na).
        expect(
          {for (final e in form.querySelectorAll('[name]')) e.attributes['name']},
          {'name', 'phone', 'message', 'order_number', 'website'},
        );
        expect(doc.querySelector('#complaint-done')!.attributes.containsKey('hidden'), isTrue);
        expect(doc.querySelector('#complaint-error')!.attributes.containsKey('hidden'), isTrue);
        for (final code in ['validation_failed', 'invalid_phone', 'turnstile_failed', 'rate_limited']) {
          expect(doc.querySelector('[data-error="$code"]')!.text, t.t('error.$code'), reason: code);
        }
      }
    });

    test('JS chhara redirect: ?sent=1 e dhonnobad (form na), ?error= e lekha', () async {
      var doc = parse((await get('/complaint?sent=1')).$2);
      expect(doc.querySelector('#complaint-done')!.attributes.containsKey('hidden'), isFalse);
      expect(doc.querySelector('form#complaint'), isNull);
      doc = parse((await get('/complaint?error=rate_limited')).$2);
      expect(doc.querySelector('#complaint-error')!.text, const Translator('bn').t('error.rate_limited'));
    });
  });

  group('Contact ar FAQ (10.16 item 6)', () {
    test('contact: phone, WhatsApp, email, thikana (bhasha onujayi, escape)', () async {
      final doc = parse((await get('/contact')).$2);
      final box = doc.querySelector('#contact')!;
      expect(box.querySelector('a[href="tel:+8801711000000"]'), isNotNull);
      expect(box.querySelector('a[href="https://wa.me/8801811000000"]'), isNotNull);
      expect(box.querySelector('a[href="mailto:hi@shop.test"]'), isNotNull);
      expect(box.text, contains('বাড়ি ১ <i>'));
      expect(box.querySelector('i'), isNull);
      expect(parse((await get('/en/contact')).$2).querySelector('#contact')!.text, contains('House 1'));
    });

    test('contact: khali field lukano; kichu na thakle-o complaint er link', () async {
      branding = {'phone': '+8801711000000'};
      var doc = parse((await get('/contact')).$2);
      expect(doc.querySelectorAll('#contact a').map((a) => a.attributes['href']), ['tel:+8801711000000']);
      branding = {};
      doc = parse((await get('/contact')).$2);
      expect(doc.querySelector('#contact'), isNull);
      expect(doc.querySelector('main a[href="/complaint"]'), isNotNull);
    });

    test('faq: plain text escape; khali hole "ekhono lekha nai"', () async {
      var doc = parse((await get('/faq')).$2);
      expect(doc.querySelectorAll('article p').map((e) => e.text), ['প্রশ্ন <b>এক</b>উত্তর', 'প্রশ্ন দুই']);
      expect(doc.querySelector('article b'), isNull);
      faq = '';
      final (res, body) = await get('/en/faq');
      expect(res.statusCode, 200);
      doc = parse(body);
      expect(doc.querySelector('article')!.text, contains(const Translator('en').t('faq.empty')));
    });

    test('footer e tinta link (bn, en)', () async {
      for (final prefix in ['', '/en']) {
        final footer = parse((await get('$prefix/contact')).$2).querySelector('footer')!;
        for (final p in ['/contact', '/faq', '/complaint']) {
          expect(footer.querySelector('a[href="$prefix$p"]'), isNotNull, reason: '$prefix$p');
        }
      }
    });
  });
}

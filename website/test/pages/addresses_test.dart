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
  const t = Translator('bn');
  const json = {'content-type': 'application/json; charset=utf-8'};

  Map<String, Object?> address(int id, {String? label, bool isDefault = false, String district = 'Dhaka'}) => {
    'id': id,
    'label': label,
    'recipient_name': 'করিম $id',
    'recipient_phone': '+8801812345678',
    'district': district,
    'area': 'Mirpur',
    'address_line': 'বাড়ি $id, <b>রোড</b>',
    'is_default': isDefault,
  };
  final zones = [
    {
      'district': 'Dhaka',
      'areas': [
        {'area': 'Mirpur', 'name': 'মিরপুর', 'days': 5},
      ],
      'district_wide': true,
      'district_wide_days': 10,
    },
  ];

  late List<http.Request> seen;
  late List<Map<String, Object?>> items;
  final api = MockClient((r) async {
    seen.add(r);
    if (r.headers['Authorization'] case final auth? when auth != 'Bearer GOOD') {
      return http.Response('{"error":{"code":"session_expired","message":""}}', 401, headers: json);
    }
    final body = switch (r.url.path) {
      '/api/me/addresses' => {'items': items},
      '/api/delivery-zones' => zones,
      '/api/cart/count' => {'count': 0},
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

  Future<(Response, String)> get(String path, {String? cookie = '__Host-sid=GOOD'}) async {
    seen = [];
    final handler = serveApp((r, render) => renderPage(r, render, shop, cfg: cfg, client: api, log: (_) {}));
    final res = await handler(
      Request('GET', Uri.parse('http://shop.test$path'), headers: {'host': 'shop.test', 'cookie': ?cookie}),
    );
    return (res, await res.readAsString());
  }

  setUp(() => items = [address(2, label: 'অফিস', isDefault: true), address(1, district: 'Sylhet')]);

  group('Address page (10.16 item 1)', () {
    test('login chhara ba expire → 303 /login?next=', () async {
      final (res, _) = await get('/account/addresses', cookie: null);
      expect(res.statusCode, 303);
      expect(res.headers['location'], '/login?next=%2Faccount%2Faddresses');
      expect(seen, isEmpty);
      final (old, _) = await get('/en/account/addresses', cookie: '__Host-sid=OLD');
      expect(old.headers['location'], '/en/login?next=%2Fen%2Faccount%2Faddresses');
    });

    test('list API er kram e, default badge, edit link ar delete form; add form; noindex', () async {
      final (res, html) = await get('/account/addresses');
      final doc = parse(html);
      expect(res.statusCode, 200);
      expect(seen.singleWhere((r) => r.url.path == '/api/me/addresses').headers['Authorization'], 'Bearer GOOD');
      expect(doc.querySelector('meta[name="robots"]')!.attributes['content'], 'noindex');
      final cards = doc.querySelectorAll('#addresses > li');
      expect(cards, hasLength(2));
      expect(cards.first.text, allOf(contains('অফিস'), contains('করিম 2'), contains('+8801812345678')));
      // User er lekha escape hoy.
      expect(cards.first.text, contains('বাড়ি 2, <b>রোড</b>'));
      expect(cards.first.querySelector('b'), isNull);
      expect(cards.first.querySelector('.badge')!.text, t.t('address.default'));
      expect(cards.last.querySelector('.badge'), isNull);
      expect(cards.first.querySelector('a[href="/account/addresses?edit=2"]'), isNotNull);
      expect(cards.first.querySelector('form[method="post"][action="/_/account/addresses/2/delete"]'), isNotNull);

      final form = doc.querySelector('form#address-form')!;
      expect(form.attributes['action'], '/_/account/addresses');
      expect(form.attributes['method'], 'post');
      for (final n in ['label', 'recipient_name', 'recipient_phone', 'area', 'address_line']) {
        final field = form.querySelector('[name="$n"]')!;
        expect(field.parent!.localName, 'label', reason: n);
        expect(field.classes, contains('input'), reason: n);
      }
      expect(form.querySelector('input[name="recipient_phone"]')!.attributes['type'], 'tel');
      expect(
        [for (final o in form.querySelectorAll('select[name="district"] option')) o.attributes['value']],
        ['Dhaka'],
      );
      expect(
        [for (final o in form.querySelectorAll('datalist option')) o.attributes['value']],
        ['Mirpur'],
      );
      expect(form.querySelector('input[name="is_default"]')!.attributes['type'], 'checkbox');
    });

    test('?edit={id}: oi row er form, PATCH path; served na emon district option e thake', () async {
      final doc = parse((await get('/account/addresses?edit=1')).$2);
      final form = doc.querySelector('form#address-form')!;
      expect(form.attributes['action'], '/_/account/addresses/1');
      expect(form.querySelector('input[name="recipient_name"]')!.attributes['value'], 'করিম 1');
      expect(form.querySelector('[name="address_line"]')!.text, 'বাড়ি 1, <b>রোড</b>');
      expect(
        form.querySelector('select[name="district"] option[value="Sylhet"]')!.attributes,
        contains('selected'),
      );
      expect(doc.querySelector('a[href="/account/addresses"]'), isNotNull);
      // Onno er ba bhul id: add form.
      final other = parse((await get('/account/addresses?edit=99')).$2);
      expect(other.querySelector('form#address-form')!.attributes['action'], '/_/account/addresses');
    });

    test('khali list, 10 ta hole add form na, ?error= lekha', () async {
      items = [];
      var doc = parse((await get('/account/addresses?error=validation_failed')).$2);
      expect(doc.body!.text, contains(t.t('address.empty')));
      expect(doc.querySelector('[role="alert"]')!.text, t.t('error.validation_failed'));
      items = [for (var i = 1; i <= 10; i++) address(i)];
      doc = parse((await get('/account/addresses')).$2);
      expect(doc.querySelector('form#address-form'), isNull);
      expect(doc.body!.text, contains(t.t('address.full', {'max': '১০'})));
      expect(parse((await get('/account/addresses?edit=3')).$2).querySelector('form#address-form'), isNotNull);
    });
  });
}

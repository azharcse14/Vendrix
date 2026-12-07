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

  Map<String, Object?> request(String kind, String status, {Duration? done}) => {
    'kind': kind,
    'status': status,
    'created_at': DateTime.now().toUtc().subtract(const Duration(days: 20)).toIso8601String(),
    'done_at': done == null ? null : DateTime.now().toUtc().subtract(done).toIso8601String(),
  };

  late List<http.Request> seen;
  var items = <Map<String, Object?>>[];
  final api = MockClient((r) async {
    seen.add(r);
    if (r.headers['Authorization'] case final auth? when auth != 'Bearer GOOD') {
      return http.Response('{"error":{"code":"session_expired","message":""}}', 401, headers: json);
    }
    final body = switch (r.url.path) {
      '/api/me/privacy-requests' => {'items': items},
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

  setUp(() => items = []);

  group('Privacy page (10.16 item 3)', () {
    test('login chhara, ba delete er por revoke hoya session → 303 /login?next=', () async {
      final (res, _) = await get('/account/privacy', cookie: null);
      expect(res.statusCode, 303);
      expect(res.headers['location'], '/login?next=%2Faccount%2Fprivacy');
      expect(seen, isEmpty);
      final (old, _) = await get('/en/account/privacy', cookie: '__Host-sid=OLD');
      expect(old.headers['location'], '/en/login?next=%2Fen%2Faccount%2Fprivacy');
      expect(old.headers['set-cookie'], contains('Max-Age=0'));
    });

    test('duita JS chhara form; Go te shudhu kind, delete e naam chhara required checkbox; noindex', () async {
      final (res, html) = await get('/account/privacy');
      final doc = parse(html);
      expect(res.statusCode, 200);
      expect(doc.querySelector('meta[name="robots"]')!.attributes['content'], 'noindex');
      for (final kind in ['export', 'delete']) {
        final form = doc.querySelector('form#privacy-$kind')!;
        expect(form.attributes['action'], '/_/account/privacy-requests');
        expect(form.attributes['method'], 'post');
        // Go ochena field e `400`, tai naam wala field shudhu `kind`.
        expect([for (final f in form.querySelectorAll('[name]')) f.attributes['name']], ['kind']);
        expect(form.querySelector('[name="kind"]')!.attributes['value'], kind);
      }
      final confirm = doc.querySelector('#privacy-delete input[type="checkbox"]')!;
      expect(confirm.attributes, contains('required'));
      expect(confirm.parent!.localName, 'label');
      expect(doc.querySelector('#privacy-export input[type="checkbox"]'), isNull);
      expect(doc.querySelector('#privacy-requests'), isNull);
      expect(doc.querySelector('a[href^="/_/account/export"]'), isNull);
    });

    test('protiti request er dhoron ar obostha; ?error= lekha', () async {
      items = [request('delete', 'pending'), request('export', 'rejected', done: const Duration(days: 1))];
      final doc = parse((await get('/account/privacy?error=rate_limited')).$2);
      final rows = doc.querySelectorAll('#privacy-requests > li');
      expect(rows, hasLength(2));
      expect(rows.first.text, allOf(contains(t.t('privacy.delete')), contains(t.t('privacy.status.pending'))));
      expect(rows.last.text, allOf(contains(t.t('privacy.export')), contains(t.t('privacy.status.rejected'))));
      expect(doc.querySelector('a[href^="/_/account/export"]'), isNull);
      expect(doc.querySelector('[role="alert"]')!.text, t.t('error.rate_limited'));
    });

    test('download link shudhu done export er 7 din e; /en e ?lang=en', () async {
      items = [request('export', 'done', done: const Duration(days: 6))];
      expect(
        parse((await get('/account/privacy')).$2).querySelector('a[href="/_/account/export"]'),
        isNotNull,
      );
      expect(
        parse((await get('/en/account/privacy')).$2).querySelector('a[href="/_/account/export?lang=en"]'),
        isNotNull,
      );
      for (final old in [
        request('export', 'done', done: const Duration(days: 8)),
        request('delete', 'done', done: const Duration(days: 1)),
      ]) {
        items = [old];
        expect(parse((await get('/account/privacy')).$2).querySelector('a[href^="/_/account/export"]'), isNull);
      }
    });
  });
}

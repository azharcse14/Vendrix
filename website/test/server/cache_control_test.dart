import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:jaspr/server.dart';
import 'package:shared/shared.dart';
import 'package:shelf/shelf.dart' show Pipeline;
import 'package:test/test.dart';
import 'package:website/main.server.options.dart';
import 'package:website/services/bff.dart';
import 'package:website/services/cache_control.dart';
import 'package:website/services/config.dart';
import 'package:website/services/render.dart';
import 'package:website/services/security_headers.dart';
import 'package:website/services/settings_cache.dart';

void main() {
  previewFlow();

  Future<String?> run(String path, {String? cookie, Response? response}) async {
    final handler = cacheControl()((_) => response ?? Response.ok('<html>'));
    final res = await handler(
      Request('GET', Uri.parse('http://shop.example.com$path'), headers: {'cookie': ?cookie}),
    );
    return res.headers['cache-control'];
  }

  group('Cache-Control (10.3, 14.2 test 24)', () {
    test('cookie chhara public page: public, max-age=60', () async {
      expect(await run('/p/lal-chal'), 'public, max-age=60');
      expect(await run('/en/c/chal', cookie: 'lang=en; wl=1,2'), 'public, max-age=60');
    });

    for (final cookie in ['__Host-sid=abc', 'lang=bn; __Host-cart=k1', 'preview=tok']) {
      test('$cookie → private, no-store', () async {
        expect(await run('/p/lal-chal', cookie: cookie), 'private, no-store');
      });
    }

    test('cookie thakle page er nijer header o bodle private, no-store', () async {
      final res = Response.ok('', headers: {'cache-control': 'public, max-age=60'});
      expect(await run('/', cookie: '__Host-sid=abc', response: res), 'private, no-store');
    });

    test('naam er ongsho mile na: x__Host-sid public', () async {
      expect(await run('/', cookie: 'x__Host-sid=abc; previewer=1'), 'public, max-age=60');
    });

    test('BFF /_/... no-store', () async {
      expect(await run('/_/auth/otp/send'), 'no-store');
    });

    test('BFF e session cookie ba Set-Cookie (verify, logout) → private, no-store', () async {
      expect(await run('/_/account', cookie: '__Host-sid=abc'), 'private, no-store');
      final res = Response.ok('', headers: {'set-cookie': '__Host-sid=x'});
      expect(await run('/_/auth/otp/verify', response: res), 'private, no-store');
    });

    test('cart ar wishlist (10.12): cart cookie ba notun __Host-cart, login er wishlist → private, no-store', () async {
      expect(await run('/cart', cookie: '__Host-cart=k1'), 'private, no-store');
      expect(await run('/en/cart', cookie: '__Host-sid=abc'), 'private, no-store');
      expect(await run('/account/wishlist', cookie: '__Host-sid=abc'), 'private, no-store');
      expect(await run('/account/addresses', cookie: '__Host-sid=abc'), 'private, no-store');
      expect(await run('/en/account/addresses', cookie: '__Host-sid=abc'), 'private, no-store');
      expect(await run('/account/privacy', cookie: '__Host-sid=abc'), 'private, no-store');
      expect(await run('/en/account/privacy', cookie: '__Host-sid=abc'), 'private, no-store');
      expect(await run('/_/account/export', cookie: '__Host-sid=abc'), 'private, no-store');
      final res = Response.ok('', headers: {'set-cookie': '__Host-cart=k1'});
      expect(await run('/_/cart/items', response: res), 'private, no-store');
      expect(await run('/_/wishlist/5', cookie: '__Host-sid=abc'), 'private, no-store');
    });

    test('cookie chhara /cart, /checkout (v1.36): private, no-store (browser e khali cart thake na)', () async {
      for (final p in ['/cart', '/en/cart', '/checkout', '/en/checkout']) {
        expect(await run(p), 'private, no-store', reason: p);
      }
      expect(await run('/cartoon'), 'public, max-age=60');
    });

    test('shudhu wl (guest wishlist, JS e) page public thake (10.12 item 3)', () async {
      expect(await run('/p/lal-chal', cookie: 'wl=3,5'), 'public, max-age=60');
    });

    test('token page (10.1): cookie chhara-o private, no-store, page er nijer header bodle', () async {
      const tok = 'QWERTYUIOPASDFGHJKLZXCVBNM';
      for (final p in [
        '/order/$tok',
        '/order/$tok/done',
        '/order/$tok/review',
        '/en/order/$tok/review',
        '/en/order/$tok',
        '/confirm/$tok',
        '/en/confirm/$tok',
      ]) {
        expect(await run(p), 'private, no-store', reason: p);
        final res = Response.ok('', headers: {'cache-control': 'public, max-age=60'});
        expect(await run(p, response: res), 'private, no-store', reason: p);
      }
      expect(await run('/orders-guide'), 'public, max-age=60');
      // `/track` (10.13 item 6): uttor e order er status; GET ar POST duitai.
      for (final p in ['/track', '/en/track']) {
        expect(await run(p), 'private, no-store', reason: p);
      }
      expect(await run('/tracking'), 'public, max-age=60');
    });

    test('page nije dile (503 error page) thake', () async {
      final res = Response(503, headers: {'cache-control': 'no-store'});
      expect(await run('/', response: res), 'no-store');
    });

    test('2xx na hole (404) no-store', () async {
      expect(await run('/nai', response: Response.notFound('')), 'no-store');
    });

    test('Set-Cookie thakle private, no-store', () async {
      final res = Response.ok('', headers: {'set-cookie': 'lang=en'});
      expect(await run('/', response: res), 'private, no-store');
    });
  });
}

// `main.server.dart` er pipeline, fake Go API diye: published ar draft er dokaner naam alada.
void previewFlow() {
  const token = 'eyJzaG9wX2lkIjoxfQ.c2ln-X_1';
  const published = 'Published Dokan', draft = 'Draft Dokan';
  const off = 'href="/_/preview?off=1"';
  const cleared = 'preview=; HttpOnly; Secure; SameSite=Lax; Path=/; Max-Age=0';
  final cfg = Config.fromEnv({
    'API_BASE_URL': 'http://api.test',
    'JASPR_INTERNAL_SECRET': 's',
    'IMAGE_BASE_URL': 'https://img.test',
    'IMAGE_RESIZE': 'none',
    'TURNSTILE_SITE_KEY': '1x00000000000000000000AA',
  });

  late List<http.Request> calls;
  late List<String> logs;
  late http.Response Function(http.Request r) previewApi;
  late SettingsCache cache;
  late Handler site;

  http.Response ok(Object body) =>
      http.Response(jsonEncode(body), 200, headers: {'content-type': 'application/json; charset=utf-8'});
  Map<String, Object> settings(String name) => {
    'branding': {
      'name': {'bn': name},
    },
  };

  setUpAll(() => Jaspr.initializeApp(options: defaultServerOptions));
  setUp(() {
    calls = [];
    logs = [];
    previewApi = (_) => ok(settings(draft));
    final api = MockClient((r) async {
      calls.add(r);
      return switch (r.url.path) {
        '/api/settings' => ok(settings(published)),
        '/api/settings/version' => ok({'version': 3}),
        '/api/translations' => ok({'policy.nav': 'LIVE-NITI'}),
        '/api/settings/preview' => previewApi(r),
        '/api/policies/terms' => ok({'kind': 'terms', 'body': 'x'}),
        _ => http.Response('', 500),
      };
    });
    cache = SettingsCache(
      (host) => SettingsRepository(ApiClient(cfg.apiBaseUrl, api, headers: {'X-Shop-Host': host})),
      log: (e) => logs.add('$e'),
    );
    site = const Pipeline()
        .addMiddleware(securityHeaders(cfg.imageBaseUrl))
        .addMiddleware(cacheControl())
        .addMiddleware(bff(cfg, api, bffRoutes))
        .addHandler(
          serveApp((r, render) => renderPage(r, render, cache.get, cfg: cfg, client: api, log: (e) => logs.add('$e'))),
        );
  });

  Future<Response> get(String path, {String? cookie}) async => site(
    Request(
      'GET',
      Uri.parse('http://shop.test$path'),
      headers: {'host': 'shop.test', 'x-real-ip': '203.0.113.9', 'cookie': ?cookie},
    ),
  );
  List<http.Request> previewCalls() => calls.where((r) => r.url.path == '/api/settings/preview').toList();

  void expectPrivate(Response res) {
    expect(res.headers['cache-control'], 'private, no-store');
    expect(res.headers['referrer-policy'], 'no-referrer');
    expect(res.headers['x-robots-tag'], 'noindex');
  }

  group('Preview flow (10.3, 11.8 item 3, 14.2 test 24)', () {
    test('/_/preview?token=: cookie 30 minute, 303 /, private no-store, no-referrer; API call na', () async {
      final res = await get('/_/preview?token=$token');
      expect(res.statusCode, 303);
      expect(res.headers['location'], '/');
      expect(res.headers['set-cookie'], 'preview=$token; HttpOnly; Secure; SameSite=Lax; Path=/; Max-Age=1800');
      expectPrivate(res);
      expect(calls, isEmpty);
      // 512 porjonto.
      final long = '${'a' * 255}.${'b' * 256}';
      expect((await get('/_/preview?token=$long')).headers['set-cookie'], startsWith('preview=$long;'));
    });

    test('bhul format er token: cookie boshe na, 303 /', () async {
      for (final q in [
        '',
        '?token=',
        '?token=abc',
        '?token=a.b.c',
        '?token=a.',
        '?token=a%20b.c',
        '?token=a.b%3BPath%3D%2F',
        '?token=a.b%0Ac',
        '?token=${'a' * 256}.${'b' * 256}',
      ]) {
        final res = await get('/_/preview$q');
        expect(res.statusCode, 303, reason: q);
        expect(res.headers['location'], '/', reason: q);
        expect(res.headers.containsKey('set-cookie'), isFalse, reason: q);
        expect(res.headers['referrer-policy'], 'no-referrer', reason: q);
        expect(res.headers['cache-control'], contains('no-store'), reason: q);
      }
      // Bhul UTF-8: shelf `Request` banatei dey na (server e `400`), tai handler e pouchay na, cookie boshe na.
      await expectLater(get('/_/preview?token=%FF.b'), throwsArgumentError);
      expect(calls, isEmpty);
    });

    test('?off=1: cookie muche, 303 /', () async {
      for (final q in ['?off=1', '?off=1&token=$token']) {
        final res = await get('/_/preview$q', cookie: 'preview=$token');
        expect(res.statusCode, 303);
        expect(res.headers['location'], '/');
        expect(res.headers['set-cookie'], cleared);
        expectPrivate(res);
      }
      expect(calls, isEmpty);
    });

    test('preview page: draft, banner ar off link, private no-store, noindex; translation published', () async {
      final res = await get('/policy/terms', cookie: 'lang=bn; preview=$token');
      expect(res.statusCode, 200);
      expectPrivate(res);
      expect(res.headers.containsKey('set-cookie'), isFalse);
      final html = await res.readAsString();
      expect(html, contains(draft));
      expect(html, isNot(contains(published)));
      expect(html, contains(off));
      expect(html, contains(Translator('bn').t('preview.banner')));
      expect(html, contains(Translator('bn').t('preview.off')));
      expect(html, contains('LIVE-NITI'));
      final call = previewCalls().single;
      expect(call.url.queryParameters, {'token': token});
      expect(call.headers['X-Shop-Host'], 'shop.test');
      expect(call.headers['X-Client-IP'], '203.0.113.9'); // API er rate limit customer IP te
    });

    test('draft SettingsCache e dhoke na: pore cookie chhara published, public page, banner na', () async {
      await get('/policy/terms', cookie: 'preview=$token');
      expect((await cache.get('shop.test')).settings.name.of('bn'), published);
      final res = await get('/policy/terms');
      expect(res.headers['cache-control'], 'public, max-age=60');
      expect(res.headers.containsKey('x-robots-tag'), isFalse);
      final html = await res.readAsString();
      expect(html, contains(published));
      expect(html, isNot(contains(draft)));
      expect(html, isNot(contains(off)));
      // Cache age bhora thakleo preview draft e, ar protibar API theke.
      expect(await (await get('/policy/terms', cookie: 'preview=$token')).readAsString(), contains(draft));
      expect(previewCalls(), hasLength(2));
    });

    test('API 404: published, banner na, cookie muche', () async {
      previewApi = (_) => http.Response('{"error":{"code":"not_found","message":"x"}}', 404);
      final res = await get('/policy/terms', cookie: 'preview=$token');
      expect(res.statusCode, 200);
      expect(res.headers['set-cookie'], cleared);
      expect(res.headers['cache-control'], 'private, no-store');
      final html = await res.readAsString();
      expect(html, contains(published));
      expect(html, isNot(contains(off)));
    });

    test('cookie te bhul format: API te jay na, published, cookie muche', () async {
      for (final bad in ['', 'abc', 'a.b.c', 'a b.c', '${'a' * 256}.${'b' * 256}']) {
        final res = await get('/policy/terms', cookie: 'preview=$bad');
        expect(res.headers['set-cookie'], cleared, reason: bad);
        expect(await res.readAsString(), contains(published), reason: bad);
      }
      expect(previewCalls(), isEmpty);
    });

    test('API 500, network ba bhanga uttor: published, banner na, cookie thake, log e token nai', () async {
      for (final fail in <http.Response Function(http.Request)>[
        (_) => http.Response('', 500),
        (r) => throw http.ClientException('down', r.url),
        (_) => ok([1]),
        (r) => throw StateError('${r.url}'),
      ]) {
        logs.clear();
        previewApi = fail;
        final res = await get('/policy/terms', cookie: 'preview=$token');
        expect(res.statusCode, 200);
        expect(res.headers.containsKey('set-cookie'), isFalse);
        final html = await res.readAsString();
        expect(html, contains(published));
        expect(html, isNot(contains(off)));
        expect(logs.where((l) => l.startsWith('preview: ')), hasLength(1));
        expect(logs.join(), isNot(contains(token)));
      }
    });

    test('print page e preview na: kagoj published, API call na', () async {
      await get('/print/packing-slip?token=x', cookie: 'preview=$token');
      expect(previewCalls(), isEmpty);
    });
  });
}

import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shelf/shelf.dart';
import 'package:test/test.dart';
import 'package:website/services/bff.dart';
import 'package:website/services/config.dart';

void main() {
  final cfg = Config.fromEnv({
    'API_BASE_URL': 'http://127.0.0.1:8090',
    'JASPR_INTERNAL_SECRET': 's3cret',
    'IMAGE_BASE_URL': 'https://img.example.com',
    'IMAGE_RESIZE': 'none',
    'TURNSTILE_SITE_KEY': '1x00000000000000000000AA',
  });
  const key = 'AAAABBBBCCCCDDDDEEEEFFFF22';
  const token = 'QWERTYUIOPASDFGHJKLZXCVBNM';
  const idem = 'abcdefghijklmnopqrstuvwxyz';

  late List<http.Request> seen;
  late http.Response apiResponse;

  Future<Response> send(
    String method,
    String path, {
    String? cookie,
    String origin = 'https://shop.example.com',
    Map<String, String> headers = const {},
    String body = '',
  }) async {
    seen = [];
    final client = MockClient((req) async {
      seen.add(req);
      return apiResponse;
    });
    return bff(cfg, client, bffRoutes)((_) => Response.ok('page'))(
      Request(
        method,
        Uri.parse('http://shop.example.com$path'),
        headers: {
          'host': 'shop.example.com',
          'x-forwarded-proto': 'https',
          'x-real-ip': '203.0.113.9',
          'origin': origin,
          'cookie': ?cookie,
          ...headers,
        },
        body: body,
      ),
    );
  }

  setUp(() => apiResponse = http.Response('{"ok":true}', 200, headers: {'content-type': 'application/json'}));

  group('BFF checkout ar order (10.9, 10.13)', () {
    for (final (path, api) in [
      ('/_/checkout/quote', '/api/checkout/quote'),
      ('/_/checkout', '/api/orders'),
      ('/_/orders/$token/cancel', '/api/orders/$token/cancel'),
      ('/_/confirm/$token', '/api/confirm/$token'),
    ]) {
      test('POST $path → $api: body hubohu, no-store', () async {
        const body = '{"district":"Dhaka","area":"Mirpur"}';
        final res = await send('POST', path, body: body);
        final r = seen.single;
        expect(r.method, 'POST');
        expect(r.url.toString(), 'http://127.0.0.1:8090$api');
        expect(r.body, body);
        expect(r.headers['X-Shop-Host'], 'shop.example.com');
        expect(r.headers['X-Internal-Auth'], 's3cret');
        expect(r.headers['X-Client-IP'], '203.0.113.9');
        expect(res.statusCode, 200);
        expect(await res.readAsString(), '{"ok":true}');
        expect(res.headers['cache-control'], 'no-store');
      });
    }

    test('guest: __Host-cart → X-Cart-Key, Bearer na', () async {
      await send('POST', '/_/checkout/quote', cookie: '__Host-cart=$key', body: '{}');
      expect(seen.single.headers['X-Cart-Key'], key);
      expect(seen.single.headers.containsKey('Authorization'), isFalse);
    });

    test('login: __Host-sid → Bearer, X-Cart-Key na', () async {
      final res = await send('POST', '/_/checkout', cookie: '__Host-sid=TOK2ABC; __Host-cart=$key', body: '{}');
      expect(seen.single.headers['Authorization'], 'Bearer TOK2ABC');
      expect(seen.single.headers.containsKey('X-Cart-Key'), isFalse);
      expect(res.headers['cache-control'], 'no-store');
    });

    test('Idempotency-Key header Go te forward', () async {
      await send('POST', '/_/checkout', headers: {'idempotency-key': idem}, body: '{}');
      expect(seen.single.headers['Idempotency-Key'], idem);
    });

    for (final (status, err) in [
      (409, '{"error":{"code":"otp_required","message":"","details":{"phone_masked":"+88017****5678"}}}'),
      (409, '{"error":{"code":"price_changed","message":"","details":{"total":42000,"subtotal":40000}}}'),
      (422, '{"error":{"code":"idempotency_key_reused","message":""}}'),
      (404, '{"error":{"code":"not_found","message":""}}'),
    ]) {
      test('Go er $status hubohu ferot: $err', () async {
        apiResponse = http.Response(err, status, headers: {'content-type': 'application/json'});
        final res = await send('POST', '/_/checkout', body: '{}');
        expect(res.statusCode, status);
        expect(await res.readAsString(), err);
        expect(res.headers['content-type'], 'application/json');
        expect(res.headers['cache-control'], 'no-store');
      });
    }

    test('429 e Retry-After ferot', () async {
      apiResponse = http.Response(
        '{"error":{"code":"rate_limited","message":""}}',
        429,
        headers: {'retry-after': '60'},
      );
      final res = await send('POST', '/_/checkout', body: '{}');
      expect(res.statusCode, 429);
      expect(res.headers['retry-after'], '60');
    });

    test('onno Origin e 403, Go te jay na', () async {
      for (final path in ['/_/checkout', '/_/checkout/quote', '/_/orders/$token/cancel', '/_/confirm/$token']) {
        final res = await send('POST', path, origin: 'https://evil.example', body: '{}');
        expect(res.statusCode, 403, reason: path);
        expect(seen, isEmpty, reason: path);
      }
    });

    test('token e bhul okkhor (path traversal) ba GET e route nai (404)', () async {
      for (final (m, p) in [
        ('POST', '/_/orders/a.b/cancel'),
        ('POST', '/_/orders/%2E%2E/cancel'),
        ('POST', '/_/confirm/'),
        ('GET', '/_/checkout'),
        ('GET', '/_/confirm/$token'),
        // Page SSR e Go theke ney (10.9 e GET route nai).
        ('GET', '/_/me/orders'),
        ('GET', '/_/delivery-zones'),
        // `/track` nijer page e SSR POST (10.13 item 6).
        ('POST', '/_/track'),
      ]) {
        final res = await send(m, p);
        expect(res.statusCode, 404, reason: '$m $p');
        expect(seen, isEmpty, reason: '$m $p');
      }
    });

    // Token page `no-referrer` (10.13 item 7): Referer nai, Origin `null`; `303` token er page e, bhasha `?lang=`.
    for (final (path, page) in [
      ('/_/orders/$token/cancel', '/order/$token'),
      ('/_/confirm/$token', '/confirm/$token'),
    ]) {
      test('JS chhara form $path: Referer chhara 303 $page, error e ?error=', () async {
        Future<Response> form(String q) => send(
          'POST',
          '$path$q',
          origin: 'null',
          headers: {'content-type': 'application/x-www-form-urlencoded', 'sec-fetch-site': 'same-origin'},
          body: 'reason=',
        );
        var res = await form('');
        expect(res.statusCode, 303);
        expect(res.headers['location'], page);
        expect(seen.single.headers['Accept-Language'], 'bn');
        res = await form('?lang=en');
        expect(res.headers['location'], '/en$page');
        expect(seen.single.headers['Accept-Language'], 'en');
        apiResponse = http.Response('{"error":{"code":"invalid_transition","message":""}}', 409);
        res = await form('');
        expect(res.headers['location'], '$page?error=invalid_transition');
      });
    }
  });

  group('BFF pay (10.15 item 3)', () {
    const form = {'content-type': 'application/x-www-form-urlencoded', 'sec-fetch-site': 'same-origin'};
    const gateway = 'https://sandbox.sslcommerz.com/gwprocess/v4/gw.php?Q=PAY&SESSIONKEY=abc';

    Future<Response> pay(String? url, {String query = ''}) {
      apiResponse = http.Response(jsonEncode({'payment_url': url}), 200, headers: {'content-type': 'application/json'});
      return send('POST', '/_/orders/$token/pay$query', origin: 'null', headers: form);
    }

    test('form → /api/orders/{token}/pay, gateway te 303', () async {
      final res = await pay(gateway);
      expect(seen.single.url.path, '/api/orders/$token/pay');
      expect(res.statusCode, 303);
      expect(res.headers['location'], gateway);
      expect(res.headers['cache-control'], 'no-store');
    });

    test('null ba list er baire host: done page e ?payment=fail (/en shoho)', () async {
      for (final url in [
        null,
        'https://evil.example.com/pay',
        'http://sandbox.sslcommerz.com/pay',
        'https://sandbox.sslcommerz.com.evil.com/pay',
        'https://sandbox.sslcommerz.com@evil.com/pay',
        r'https://sandbox.sslcommerz.com\@evil.com/pay',
        '//evil.com',
      ]) {
        expect((await pay(url)).headers['location'], '/order/$token/done?payment=fail', reason: '$url');
      }
      expect((await pay(null, query: '?lang=en')).headers['location'], '/en/order/$token/done?payment=fail');
    });

    test('409 hole order page e ?error=', () async {
      apiResponse = http.Response('{"error":{"code":"invalid_transition","message":""}}', 409);
      final res = await send('POST', '/_/orders/$token/pay', origin: 'null', headers: form);
      expect(res.headers['location'], '/order/$token?error=invalid_transition');
    });

    test('onno site er form 403, Go te jay na', () async {
      final res = await send('POST', '/_/orders/$token/pay', origin: 'https://evil.com', headers: form);
      expect(res.statusCode, 403);
      expect(seen, isEmpty);
    });
  });
}

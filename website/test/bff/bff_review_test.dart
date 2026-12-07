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
  const token = 'QWERTYUIOPASDFGHJKLZXCVBNM';
  const form =
      'order_token=$token&product_id=7&rating=5&reviewer_name=%E0%A6%B0%E0%A6%B9%E0%A6%BF%E0%A6%AE&comment=a%0D%0Ab';

  late List<http.Request> seen;
  var status = 201;

  // Token page `no-referrer`: Referer nai, Origin `null` (10.13 item 7).
  Future<Response> send(String path, {String origin = 'null', String body = form, String method = 'POST'}) {
    seen = [];
    final client = MockClient((req) async {
      seen.add(req);
      final out = status < 300 ? '{}' : '{"error":{"code":"review_locked","message":""}}';
      return http.Response(out, status, headers: {'content-type': 'application/json'});
    });
    return Future.value(
      bff(cfg, client, bffRoutes)((_) => Response.ok('page'))(
        Request(
          method,
          Uri.parse('http://shop.example.com$path'),
          headers: {
            'host': 'shop.example.com',
            'x-forwarded-proto': 'https',
            'origin': origin,
            'sec-fetch-site': 'same-origin',
            'content-type': 'application/x-www-form-urlencoded',
          },
          body: body,
        ),
      ),
    );
  }

  setUp(() => status = 201);

  group('BFF review (10.9, 10.14 item 3)', () {
    test('/_/review/{token} → POST /api/reviews: product_id ar rating int, 303 review page e', () async {
      for (final code in [201, 200]) {
        status = code;
        final res = await send('/_/review/$token');
        final r = seen.single;
        expect(r.method, 'POST');
        expect(r.url.toString(), 'http://127.0.0.1:8090/api/reviews');
        expect(jsonDecode(r.body), {
          'order_token': token,
          'product_id': 7,
          'rating': 5,
          'reviewer_name': 'রহিম',
          'comment': 'a\r\nb',
        });
        expect(res.statusCode, 303);
        expect(res.headers['location'], '/order/$token/review');
        expect(res.headers['cache-control'], 'no-store');
      }
    });

    test('bhul hole ?error=<code>, ?lang=en e /en page', () async {
      status = 409;
      expect((await send('/_/review/$token')).headers['location'], '/order/$token/review?error=review_locked');
      expect(
        (await send('/_/review/$token?lang=en')).headers['location'],
        '/en/order/$token/review?error=review_locked',
      );
      expect(seen.single.headers['Accept-Language'], 'en');
    });

    test('onno Origin e 403; bhul token ba GET e 404, Go te jay na', () async {
      expect((await send('/_/review/$token', origin: 'https://evil.example')).statusCode, 403);
      expect(seen, isEmpty);
      for (final (m, p) in [('POST', '/_/review/a.b'), ('POST', '/_/review/'), ('GET', '/_/review/$token')]) {
        expect((await send(p, method: m)).statusCode, 404, reason: '$m $p');
        expect(seen, isEmpty, reason: '$m $p');
      }
    });
  });
}

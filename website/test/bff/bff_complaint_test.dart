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

  late List<http.Request> seen;
  var status = 201;

  Future<Response> send(String body, {String type = 'application/json', String origin = 'https://shop.example.com'}) {
    seen = [];
    final client = MockClient((req) async {
      seen.add(req);
      final out = status < 300 ? '{"received":true}' : '{"error":{"code":"rate_limited","message":""}}';
      return http.Response(
        out,
        status,
        headers: {'content-type': 'application/json', if (status == 429) 'retry-after': '60'},
      );
    });
    return Future.value(
      bff(cfg, client, bffRoutes)((_) => Response.ok('page'))(
        Request(
          'POST',
          Uri.parse('http://shop.example.com/_/complaint'),
          headers: {
            'host': 'shop.example.com',
            'x-forwarded-proto': 'https',
            'x-real-ip': '203.0.113.9',
            'origin': origin,
            'referer': 'https://shop.example.com/en/complaint',
            'content-type': type,
          },
          body: body,
        ),
      ),
    );
  }

  setUp(() => status = 201);

  group('BFF complaint (10.9, 10.16 item 5)', () {
    test('JSON hubohu → POST /api/complaints, shop ar client IP shoho; 201 ferot', () async {
      const body =
          '{"name":"রহিম","phone":"01712345678","message":"x","order_number":"","turnstile_token":"t","website":""}';
      final res = await send(body);
      final r = seen.single;
      expect(r.method, 'POST');
      expect(r.url.toString(), 'http://127.0.0.1:8090/api/complaints');
      expect(r.body, body);
      expect(r.headers['X-Shop-Host'], 'shop.example.com');
      expect(r.headers['X-Client-IP'], '203.0.113.9');
      expect(r.headers['X-Internal-Auth'], 's3cret');
      expect(res.statusCode, 201);
      expect(jsonDecode(await res.readAsString()), {'received': true});
      expect(res.headers['cache-control'], 'no-store');
    });

    test('429 er Retry-After forward; onno Origin e 403', () async {
      status = 429;
      final res = await send('{}');
      expect(res.statusCode, 429);
      expect(res.headers['retry-after'], '60');
      expect((await send('{}', origin: 'https://evil.example')).statusCode, 403);
      expect(seen, isEmpty);
    });

    test('JS chhara form: JSON hoye jay; 303 ?sent=1 ba ?error=', () async {
      const form = 'name=a&phone=01712345678&message=m&order_number=&website=&turnstile_token=t';
      var res = await send(form, type: 'application/x-www-form-urlencoded');
      expect((jsonDecode(seen.single.body) as Map).keys, hasLength(6));
      expect(res.statusCode, 303);
      expect(res.headers['location'], '/en/complaint?sent=1');
      status = 429;
      res = await send(form, type: 'application/x-www-form-urlencoded');
      expect(res.headers['location'], '/en/complaint?error=rate_limited');
    });
  });
}

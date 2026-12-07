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
  late http.Response answer;

  Future<Response> send(String method, String path, {String? body, String? referer}) {
    seen = [];
    final client = MockClient((req) async {
      seen.add(req);
      return answer;
    });
    return Future.value(
      bff(cfg, client, bffRoutes)((_) => Response.ok('page'))(
        Request(
          method,
          Uri.parse('http://shop.example.com$path'),
          headers: {
            'host': 'shop.example.com',
            'x-forwarded-proto': 'https',
            'cookie': '__Host-sid=GOOD',
            'referer': ?referer,
            if (method == 'POST') 'origin': 'https://shop.example.com',
            if (body != null) 'content-type': 'application/x-www-form-urlencoded',
          },
          body: body,
        ),
      ),
    );
  }

  http.Response error(int status, String code) => http.Response(
    '{"error":{"code":"$code","message":""}}',
    status,
    headers: {'content-type': 'application/json'},
  );

  group('BFF privacy (10.9, 10.16 item 3)', () {
    test('form → POST /api/me/privacy-requests shudhu kind; 201/200 e page e 303', () async {
      for (final status in [201, 200]) {
        answer = http.Response('{}', status);
        final res = await send(
          'POST',
          '/_/account/privacy-requests',
          body: 'kind=delete',
          referer: 'https://shop.example.com/en/account/privacy',
        );
        expect(res.statusCode, 303);
        expect(res.headers['location'], '/en/account/privacy');
        expect(seen.single.url.path, '/api/me/privacy-requests');
        expect(seen.single.body, '{"kind":"delete"}');
        expect(seen.single.headers['Authorization'], 'Bearer GOOD');
      }
    });

    test('export: body ar Content-Disposition hubohu, private no-store', () async {
      answer = http.Response(
        '{"profile":{}}',
        200,
        headers: {
          'content-type': 'application/json; charset=utf-8',
          'content-disposition': 'attachment; filename="my-data.json"',
        },
      );
      final res = await send('GET', '/_/account/export');
      expect(seen.single.method, 'GET');
      expect(seen.single.url.path, '/api/me/export');
      expect(seen.single.headers['Authorization'], 'Bearer GOOD');
      expect(res.statusCode, 200);
      expect(res.headers['content-disposition'], 'attachment; filename="my-data.json"');
      expect(res.headers['content-type'], 'application/json; charset=utf-8');
      expect(res.headers['cache-control'], 'no-store');
      expect(await res.readAsString(), '{"profile":{}}');
    });

    test('download link er bhul: JSON na dekhiye page e; 401 → /login ar cookie muche', () async {
      answer = error(404, 'not_found');
      final gone = await send('GET', '/_/account/export?lang=en');
      expect(gone.statusCode, 303);
      expect(gone.headers['location'], '/en/account/privacy?error=not_found');
      answer = error(401, 'session_expired');
      final out = await send('GET', '/_/account/export');
      expect(out.statusCode, 303);
      expect(out.headers['location'], '/login?next=%2Faccount%2Fprivacy');
      expect(out.headers['set-cookie'], contains('__Host-sid=;'));
      expect(out.headers['cache-control'], 'private, no-store');
    });
  });
}

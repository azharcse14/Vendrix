import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared/shared.dart';
import 'package:test/test.dart';

void main() {
  test('isGatewayUrl: shudhu https ar gateway host exact (8.9, 10.15)', () {
    expect(
      isGatewayUrl('https://sandbox.sslcommerz.com/gwprocess/v4/gw.php?Q=PAY'),
      isTrue,
    );
    expect(isGatewayUrl('https://securepay.sslcommerz.com/x'), isTrue);
    for (final url in [
      'http://sandbox.sslcommerz.com/x',
      'https://sslcommerz.com/x',
      'https://sandbox.sslcommerz.com.evil.com/x',
      'https://sandbox.sslcommerz.com@evil.com/x',
      r'https://sandbox.sslcommerz.com\@evil.com/x',
      'https://evil.com/https://sandbox.sslcommerz.com/',
      '//sandbox.sslcommerz.com/x',
      '',
    ]) {
      expect(isGatewayUrl(url), isFalse, reason: url);
    }
  });

  test('OrderRepository.pay: POST /pay, payment_url (null o)', () async {
    final seen = <String>[];
    var body = '{"payment_url":"https://sandbox.sslcommerz.com/x"}';
    final repo = OrderRepository(
      ApiClient(
        Uri.parse('http://api.test'),
        MockClient((r) async {
          seen.add('${r.method} ${r.url.path}');
          return http.Response(body, 200);
        }),
      ),
    );
    expect(await repo.pay('TOK'), 'https://sandbox.sslcommerz.com/x');
    expect(seen, ['POST /api/orders/TOK/pay']);
    body = '{"payment_url":null}';
    expect(await repo.pay('TOK'), isNull);
  });
}

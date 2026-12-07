import 'dart:io';

import 'package:shared/shared.dart';
import 'package:test/test.dart';
import 'package:website/components/checkout_form.dart';

void main() {
  group('@client shudhu 10.2 er list', () {
    test(
      'lib/ e @client thaka file shudhu filter sheet, login form (v1.19), variant picker, add to cart ar wishlist '
      'button (v1.28), checkout form (v1.32), complaint form (10.16 item 5)',
      () {
        final files = [
          for (final f in Directory('lib').listSync(recursive: true).whereType<File>())
            if (f.path.endsWith('.dart') && RegExp(r'^@client\b', multiLine: true).hasMatch(f.readAsStringSync()))
              f.path.replaceAll(r'\', '/'),
        ]..sort();
        expect(files, [
          'lib/components/add_to_cart.dart',
          'lib/components/checkout_form.dart',
          'lib/components/complaint_form.dart',
          'lib/components/filter_sheet.dart',
          'lib/components/login_form.dart',
          'lib/components/variant_picker.dart',
          'lib/components/wishlist_button.dart',
        ]);
      },
    );
  });

  group('CheckoutForm (10.13 item 1)', () {
    test('201 er por: payment_url gateway host e hole shekhane, na hole done page (10.15 item 1)', () {
      const url = 'https://securepay.sslcommerz.com/gw?x=1';
      String? go(Object? paymentUrl, [Object? token = 'TOK']) =>
          afterOrder({'public_token': token, 'payment_url': paymentUrl}, '/en/order/');
      expect(go(url), url);
      expect(go(null), '/en/order/TOK/done');
      expect(go('https://evil.com/pay'), '/en/order/TOK/done');
      expect(go('javascript:alert(1)'), '/en/order/TOK/done');
      expect(go(null, '../x'), isNull);
      expect(afterOrder('x', '/order/'), isNull);
    });

    test('formatTakaDigits (client, intl chhara) server er formatTaka er hubohu', () {
      for (final p in [0, 5, 100, 6000, 18050, 170000, 12500000, 123456789, -18000]) {
        expect(formatTakaDigits(p, '০১২৩৪৫৬৭৮৯'), formatTaka(p, 'bn'), reason: '$p');
        expect(formatTakaDigits(p, '0123456789'), formatTaka(p, 'en_IN'), reason: '$p');
      }
    });

    test('Idempotency-Key: 128 bit base32 (26 okkhor, Go er ^[A-Za-z0-9_-]{16,64}\$), protibar notun', () {
      final keys = {for (var i = 0; i < 50; i++) newIdempotencyKey()};
      expect(keys, hasLength(50));
      for (final k in keys) {
        expect(k, matches(RegExp(r'^[A-Z2-7]{26}$')));
      }
    });

    test('IdempotencyKeys: ekoi body te ekoi key (retry, OTP), body bodlale notun key (8.6 step 1)', () {
      final keys = IdempotencyKeys();
      final a = {'note': 'x', 'expected_total': 100};
      final k1 = keys.keyFor(a);
      expect(keys.keyFor({'note': 'x', 'expected_total': 100}), k1);
      final k2 = keys.keyFor({'note': 'x', 'expected_total': 200});
      expect(k2, isNot(k1));
      expect(keys.keyFor({'note': 'y', 'expected_total': 200}), isNot(k2));
    });

    test('checkoutField: quote er `fields` key form er field er naam e, order er dotted key hubohu (10.13 item 3)', () {
      expect(
        [
          for (final k in const ['phone', 'district', 'area', 'coupon_code']) checkoutField(k),
        ],
        ['customer.phone', 'address.district', 'address.area', 'coupon_code'],
      );
      for (final k in const ['customer.phone', 'recipient.name', 'address.area', 'address.line', 'consent']) {
        expect(checkoutField(k), k);
      }
    });

    test('otpCodeOk: shudhu 6 ASCII digit (8.2); khali code e submit hole Go Turnstile chay (turnstile_failed)', () {
      expect(otpCodeOk('123456'), isTrue);
      expect(otpCodeOk('012345'), isTrue);
      for (final c in ['', '12345', '1234567', '12 456', 'abcdef', '১২৩৪৫৬']) {
        expect(otpCodeOk(c), isFalse, reason: c);
      }
    });
  });
}

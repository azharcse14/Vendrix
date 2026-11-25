import 'package:intl/intl.dart';
import 'package:shared/shared.dart';
import 'package:test/test.dart';

void main() {
  group('formatTaka (9.8, v1.12)', () {
    test('bn: Bangla digit, lakh comma, ৳ samne', () {
      expect(formatTaka(12500000, 'bn'), '৳১,২৫,০০০');
      expect(formatTaka(18050, 'bn'), '৳১৮০.৫০');
      expect(formatTaka(18000, 'bn'), '৳১৮০');
      expect(formatTaka(1, 'bn'), '৳০.০১');
      expect(formatTaka(0, 'bn'), '৳০');
      expect(formatTaka(100000000000, 'bn'), '৳১,০০,০০,০০,০০০');
    });
    test('en_IN: English digit, lakh comma', () {
      expect(formatTaka(12500000, 'en_IN'), '৳1,25,000');
      expect(formatTaka(18050, 'en_IN'), '৳180.50');
    });
    test('khub boro amount e poisha thik (double round na)', () {
      expect(formatTaka(900719925474099, 'en_IN'), '৳90,07,19,92,54,740.99');
    });
    test('NumberFormat.currency er output na (regression guard)', () {
      final cur = NumberFormat.currency(locale: 'bn', symbol: '৳').format(180);
      expect(formatTaka(18000, 'bn'), isNot(cur));
    });
    test('minus: chinho ৳ er age', () {
      expect(formatTaka(-18000, 'bn'), '-৳১৮০');
      expect(formatTaka(-18050, 'en_IN'), '-৳180.50');
    });
    test(
      'intl er currency pattern na (৳ pichone ba sobshomoy doshomik na)',
      () {
        for (final s in [formatTaka(18000, 'bn'), formatTaka(18000, 'en_IN')]) {
          expect(s.startsWith('৳'), isTrue, reason: s);
          expect(s.contains('.'), isFalse, reason: s);
        }
      },
    );
  });

  group('numberLocale (9.8, v1.12)', () {
    test('Bangla digit shudhu bn UI ar bangla_digits on', () {
      expect(numberLocale('bn', banglaDigits: true), 'bn');
      expect(numberLocale('bn', banglaDigits: false), 'en_IN');
      expect(numberLocale('en', banglaDigits: true), 'en_IN');
      expect(numberLocale('en', banglaDigits: false), 'en_IN');
    });
  });

  group('formatCount (9.8)', () {
    test('locale er digit ar lakh comma', () {
      expect(formatCount(125000, 'bn'), '১,২৫,০০০');
      expect(formatCount(3, 'bn'), '৩');
      expect(formatCount(125000, 'en_IN'), '1,25,000');
    });
  });

  group('formatRating (9.8)', () {
    test('ek doshomik, locale er digit', () {
      expect(formatRating(4.5, 'bn'), '৪.৫');
      expect(formatRating(4, 'en_IN'), '4.0');
      expect(formatRating(4.666, 'en_IN'), '4.7');
    });
  });
  group('discountPercent (10.5 v1.38 item 2, Rule 1: shudhu display)', () {
    test('round((old - new) / old * 100), int diye', () {
      expect(discountPercent(18000, 20000), 10);
      expect(discountPercent(20000, 30000), 33); // 33.33
      expect(discountPercent(17500, 20000), 13); // 12.5 → upore
      expect(discountPercent(1, 900719925474099), 100);
    });
    test('5% er kom hole null; thik 5% e dekhay', () {
      expect(discountPercent(19000, 20000), 5);
      expect(discountPercent(19100, 20000), isNull); // 4.5%
    });
    test('compare_at nai, soman ba kom hole null', () {
      expect(discountPercent(18000, null), isNull);
      expect(discountPercent(18000, 18000), isNull);
      expect(discountPercent(18000, 10000), isNull);
      expect(discountPercent(18000, 0), isNull);
    });
  });
  group('parseTaka (admin form er input, double na)', () {
    test('taka → poisha int', () {
      expect(parseTaka('120'), 12000);
      expect(parseTaka(' 120.5 '), 12050);
      expect(parseTaka('120.05'), 12005);
      expect(parseTaka('0'), 0);
      expect(parseTaka('.5'), 50);
      expect(parseTaka('১২০.৫০'), 12050);
      expect(parseTaka('1,25,000'), 12500000);
    });
    test('khali, negative, 2 er beshi doshomik, bhul lekha → null', () {
      for (final s in [
        '',
        ' ',
        '-5',
        '1.234',
        'abc',
        '1.2.3',
        '.',
        '1e3',
        '99999999999999999',
      ]) {
        expect(parseTaka(s), isNull, reason: s);
      }
    });
  });
  test('parseCount: Bangla ar English digit, baki null (admin qty/gram)', () {
    expect(parseCount(' ১২০০ '), 1200);
    expect(parseCount('42'), 42);
    expect(parseCount('-১'), -1);
    for (final bad in ['', '১২.৫', 'x', '1,000']) {
      expect(parseCount(bad), isNull, reason: bad);
    }
  });
}

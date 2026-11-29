import 'package:shared/shared.dart';
import 'package:test/test.dart';

// Shape Go er `GET /api/admin/settings` er moto (7.7 v1.54, 9.2); `faq`, `future` er moto key model e nai.
void main() {
  Map<String, dynamic> draft() => {
    'branding': {
      'name': {'bn': 'সবুজ বাজার'},
      'social': null,
      'future': 'রাখো',
    },
    'theme': {'preset': 'organic', 'colors': organicColors, 'radius': 14},
    'checkout': {'otp_mode': 'risky', 'sms_daily_cap': 500},
    'homepage': {
      'banners': [
        {'image_key': 'shops/1/a.jpg', 'extra': 1},
      ],
    },
    'faq': [
      {'q': 'x'},
    ],
  };

  group('AdminSettings (7.7 v1.54)', () {
    test('draft, published, version, opaque updated_at', () {
      final s = AdminSettings.fromJson({
        'draft': draft(),
        'published': {'branding': <String, dynamic>{}},
        'version': 3,
        'updated_at': '2026-11-29T10:00:00.123456Z',
      });
      expect(s.version, 3);
      expect(s.updatedAt, '2026-11-29T10:00:00.123456Z');
      expect(s.draft.raw, draft());
      expect(s.published.name.of('bn'), '');
    });
    test('bhul shape FormatException', () {
      expect(
        () => AdminSettings.fromJson({
          'draft': null,
          'published': <String, dynamic>{},
          'version': 1,
          'updated_at': 'x',
        }),
        throwsFormatException,
      );
    });
  });

  group('SettingsDocument: ochena key harae na (9.2)', () {
    test('public getter ar value(path)', () {
      final d = SettingsDocument(draft());
      expect(d.name.of('bn'), 'সবুজ বাজার');
      expect(d.colors, organicColors);
      expect(d.value('checkout.otp_mode'), 'risky');
      expect(d.value('seo.title'), isNull);
      expect(d.value('branding.social.facebook'), isNull);
    });
    test('withValue shudhu oi path bodlay; baki ar asol document thik', () {
      final d = SettingsDocument(draft());
      final e = d
          .withValue('branding.phone', '+8801712345678')
          .withValue('checkout.sms_daily_cap', 100)
          .withValue('theme.colors.primary', '#000000');
      final want = draft();
      (want['branding'] as Map<String, dynamic>)['phone'] = '+8801712345678';
      (want['checkout'] as Map<String, dynamic>)['sms_daily_cap'] = 100;
      (want['theme'] as Map<String, dynamic>)['colors'] = {
        ...organicColors,
        'primary': '#000000',
      };
      expect(e.raw, want);
      expect(d.raw, draft());
      expect(organicColors['primary'], '#1F5A32');
    });
    test('na thaka ba null block banay; null man key te thake', () {
      final d = SettingsDocument(draft())
          .withValue('branding.social.facebook', 'https://facebook.com/x')
          .withValue('seo.noindex', true)
          .withValue('branding.name', null);
      expect(d.value('branding.social.facebook'), 'https://facebook.com/x');
      expect(d.value('seo'), {'noindex': true});
      expect(d.value('branding') as Map, containsPair('name', null));
      expect(d.value('branding.future'), 'রাখো');
    });
    test('list ba scalar er vitor path ArgumentError (data muche na)', () {
      final d = SettingsDocument(draft());
      expect(
        () => d.withValue('homepage.banners.0.link', '/x'),
        throwsArgumentError,
      );
      expect(() => d.withValue('checkout.otp_mode.x', 1), throwsArgumentError);
    });
  });
}

import 'package:admin/features/settings/pages/policies_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import '../../helpers.dart';
import 'settings_fixture.dart';
import 'settings_test.dart' show byKey, pump, sent, tap, type;

const _put = 'PUT /api/admin/settings/draft';
const _required = 'এটি দিতে হবে';
const _tooLong = 'বেশি লম্বা';

Finder errorIn(String path, String text) =>
    find.descendant(of: byKey('settings.$path'), matching: find.text(text));

void main() {
  testWidgets('paanch policy ar FAQ, bn ar en; draft e jay', (tester) async {
    final api = await pump(
      tester,
      page: const PoliciesPage(),
      extra: {
        _put: [json(200, saved(settingsDraft(), 'u2'))],
      },
    );
    for (final kind in [
      'terms',
      'return',
      'refund',
      'delivery',
      'privacy',
      'faq',
    ]) {
      expect(byKey('settings.policies.$kind.bn'), findsOneWidget);
      expect(byKey('settings.policies.$kind.en'), findsOneWidget);
    }
    await type(tester, 'policies.terms.bn', 'শর্ত\nদ্বিতীয় লাইন');
    await type(tester, 'policies.privacy.en', 'Privacy');
    await type(tester, 'policies.faq.bn', 'প্রশ্ন');
    await tap(tester, 'settings.save');
    expect(sent(api)['policies'], {
      'terms': {'bn': 'শর্ত\nদ্বিতীয় লাইন'},
      'privacy': {'en': 'Privacy'},
      'faq': {'bn': 'প্রশ্ন'},
    });
  });

  testWidgets('bn lagbe; en na dileo chole', (tester) async {
    await pump(tester, page: const PoliciesPage());
    expect(errorIn('policies.terms.bn', _required), findsOneWidget);
    expect(errorIn('policies.terms.en', _required), findsNothing);
    // FAQ na likhle /faq e "ekhono lekha nai" (9.2), tai badhyotamulok na.
    expect(errorIn('policies.faq.bn', _required), findsNothing);
    await type(tester, 'policies.terms.bn', 'শর্ত');
    expect(errorIn('policies.terms.bn', _required), findsNothing);
  });

  testWidgets('20,000 rune porjonto; UTF-16 unit na, rune gone', (
    tester,
  ) async {
    await pump(tester, page: const PoliciesPage());
    await type(tester, 'policies.terms.en', '😀' * 20000);
    expect(errorIn('policies.terms.en', _tooLong), findsNothing);
    await type(tester, 'policies.terms.en', 'a' * 20001);
    expect(errorIn('policies.terms.en', _tooLong), findsOneWidget);
  });

  testWidgets('server er field error', (tester) async {
    await pump(
      tester,
      page: const PoliciesPage(),
      extra: {
        _put: [
          err(400, 'validation_failed', {'policies.terms.en': 'invalid'}),
        ],
      },
    );
    await type(tester, 'policies.terms.en', 'x');
    await tap(tester, 'settings.save');
    expect(errorIn('policies.terms.en', 'সঠিক নয়'), findsOneWidget);
  });

  testWidgets('360px: overflow nai', (tester) async {
    await pump(tester, page: const PoliciesPage(), size: const Size(360, 800));
    expect(tester.takeException(), isNull);
  });
}

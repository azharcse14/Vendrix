import 'package:admin/features/settings/bloc/translations_cubit.dart';
import 'package:admin/features/settings/pages/translations_page.dart';
import 'package:admin/features/settings/widgets/settings_shell.dart';
import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:shared/shared.dart';

import '../../helpers.dart';

const _get = 'GET /api/admin/translations';
const _cart = 'cart.add';
const _putCart = 'PUT /api/admin/translations/bn/$_cart';
const _delCart = 'DELETE /api/admin/translations/bn/$_cart';
const _putOtp = 'PUT /api/admin/translations/bn/sms.otp';

http.Response _locale(Map<String, String> overrides, String otp) => json(200, {
  'overrides': overrides,
  'sms_defaults': {'sms.otp': otp},
});

Future<FakeApi> pump(
  WidgetTester tester, {
  Map<String, String> bn = const {},
  Map<String, List<http.Response>> routes = const {},
  Size size = const Size(1280, 900),
  String locale = 'bn',
}) async {
  final api = FakeApi({
    // cubit age bn, tarpor en ane
    _get: [_locale(bn, 'কোড {code}'), _locale({}, 'Code {code}')],
    for (final e in routes.entries) e.key: [...e.value],
  });
  await pumpPage(
    tester,
    BlocProvider(
      create: (_) =>
          TranslationsCubit(AdminTranslationRepository(api.client))..load(),
      child: const TranslationsPage(),
    ),
    size: size,
    locale: locale,
  );
  return api;
}

Finder byKey(String k) => find.byKey(Key(k));
Finder field(String locale, String key) => byKey('translation.$locale.$key');
Finder saveButton(String locale, String key) =>
    byKey('translation.save.$locale.$key');
Finder resetButton(String locale, String key) =>
    byKey('translation.reset.$locale.$key');
Finder warning(String locale, String key) =>
    byKey('translation.warning.$locale.$key');

String text(WidgetTester tester, Finder f) => tester
    .widget<EditableText>(
      find.descendant(of: f, matching: find.byType(EditableText)),
    )
    .controller
    .text;

bool enabled(WidgetTester tester, Finder f) =>
    tester.widget<ButtonStyleButton>(f).onPressed != null;

Future<void> search(WidgetTester tester, String q) async {
  await tester.enterText(byKey('translations.search'), q);
  await tester.pumpAndSettle();
}

Future<void> type(WidgetTester tester, Finder f, String v) async {
  await tester.ensureVisible(f);
  await tester.enterText(f, v);
  await tester.pumpAndSettle();
}

Future<void> tap(WidgetTester tester, Finder f) async {
  await tester.ensureVisible(f);
  await tester.pumpAndSettle();
  await tester.tap(f);
  await tester.pumpAndSettle();
}

void main() {
  final bnCart = defaultMessages['bn']![_cart]!;
  final enCart = defaultMessages['en']![_cart]!;

  test('settings tab ache', () {
    expect(settingsRoutes, contains('/settings/translations'));
  });

  testWidgets(
    'duita bhasha ane; key diye search, bn/en pashapashi ar default',
    (tester) async {
      final api = await pump(tester, bn: {_cart: 'ব্যাগে নিন'});
      expect(api.calls, ['$_get?locale=bn', '$_get?locale=en']);

      await search(tester, 'CART.ADD');
      expect(text(tester, field('bn', _cart)), 'ব্যাগে নিন');
      expect(text(tester, field('en', _cart)), enCart);
      expect(find.textContaining(bnCart), findsWidgets); // default dekha jay
      expect(field('bn', 'cart.title'), findsNothing);
      expect(
        tester.getTopLeft(field('bn', _cart)).dy,
        tester.getTopLeft(field('en', _cart)).dy,
      );
      // reset shudhu override thakle
      expect(resetButton('bn', _cart), findsOneWidget);
      expect(resetButton('en', _cart), findsNothing);
    },
  );

  testWidgets('lekha diye search: override, default ar sms default', (
    tester,
  ) async {
    await pump(tester, bn: {_cart: 'ব্যাগে নিন'});
    await search(tester, 'ব্যাগে');
    expect(field('bn', _cart), findsOneWidget);
    await search(tester, enCart.toUpperCase());
    expect(field('en', _cart), findsOneWidget);
    await search(tester, 'কোড {code}');
    expect(text(tester, field('bn', 'sms.otp')), 'কোড {code}');
    expect(text(tester, field('en', 'sms.otp')), 'Code {code}');
    await search(tester, 'zzzz-nai');
    expect(byKey('translations.empty'), findsOneWidget);
  });

  testWidgets('admin.* key dekhay na', (tester) async {
    await pump(tester);
    await search(tester, 'admin.');
    expect(byKey('translations.empty'), findsOneWidget);
  });

  testWidgets('save: PUT, tarpor reset button; search bodlaleo lekha thake', (
    tester,
  ) async {
    final api = await pump(
      tester,
      routes: {
        _putCart: [json(204, null)],
      },
    );
    await search(tester, _cart);
    expect(enabled(tester, saveButton('bn', _cart)), isFalse);

    await type(tester, field('bn', _cart), ' ব্যাগে নিন ');
    await search(tester, 'cart.title');
    await search(tester, _cart);
    expect(text(tester, field('bn', _cart)), ' ব্যাগে নিন ');

    await tap(tester, saveButton('bn', _cart));
    expect(api.bodies[_putCart], {'value': ' ব্যাগে নিন '});
    expect(text(tester, field('bn', _cart)), 'ব্যাগে নিন'); // server trim kore
    expect(enabled(tester, saveButton('bn', _cart)), isFalse);
    expect(resetButton('bn', _cart), findsOneWidget);
  });

  testWidgets('default e ferot: DELETE, field e default', (tester) async {
    final api = await pump(
      tester,
      bn: {_cart: 'ব্যাগে নিন'},
      routes: {
        _delCart: [json(204, null)],
      },
    );
    await search(tester, _cart);
    await tap(tester, resetButton('bn', _cart));
    // purono lekha ferot ase na, tai age confirm
    expect(byKey('confirm.ok'), findsOneWidget);
    expect(api.calls.contains(_delCart), isFalse);
    await tap(tester, byKey('confirm.ok'));
    expect(api.calls.last, _delCart);
    expect(text(tester, field('bn', _cart)), bnCart);
    expect(resetButton('bn', _cart), findsNothing);
  });

  testWidgets('default e ferot: confirm e "na" bolle DELETE nai', (
    tester,
  ) async {
    final api = await pump(tester, bn: {_cart: 'ব্যাগে নিন'});
    await search(tester, _cart);
    await tap(tester, resetButton('bn', _cart));
    await tester.tap(find.text('বন্ধ করুন').last);
    await tester.pumpAndSettle();
    expect(api.calls.any((c) => c.startsWith('DELETE')), isFalse);
    expect(resetButton('bn', _cart), findsOneWidget);
  });

  testWidgets('reset fail: override thake, bhul dekhay', (tester) async {
    await pump(
      tester,
      bn: {_cart: 'ব্যাগে নিন'},
      routes: {
        _delCart: [err(500, 'internal')],
      },
    );
    await search(tester, _cart);
    await tap(tester, resetButton('bn', _cart));
    await tap(tester, byKey('confirm.ok'));
    expect(text(tester, field('bn', _cart)), 'ব্যাগে নিন');
    expect(resetButton('bn', _cart), findsOneWidget);
    expect(byKey('translation.error.bn.$_cart'), findsOneWidget);
  });

  testWidgets('UI key er placeholder harale warning, save tobu hoy', (
    tester,
  ) async {
    const key = 'footer.dbid';
    await pump(tester);
    await search(tester, key);
    expect(warning('en', key), findsNothing);
    await type(tester, field('en', key), 'DBID number');
    expect(warning('en', key), findsOneWidget);
    // shop er accent (tertiary) e na: se rong background e pora na-o jete pare (9.3); danger token-i 4.5 dey
    final theme = Theme.of(tester.element(warning('en', key)));
    expect(
      tester.widget<Text>(warning('en', key)).style!.color,
      theme.colorScheme.error,
    );
    expect(find.textContaining('{number}'), findsWidgets);
    expect(enabled(tester, saveButton('en', key)), isTrue);
    await type(tester, field('en', key), 'ID {number}');
    expect(warning('en', key), findsNothing);
  });

  testWidgets('sms.* er 400: placeholder ar unit shima; lekha thake', (
    tester,
  ) async {
    await pump(
      tester,
      routes: {
        _putOtp: [
          err(400, 'validation_failed', {'value': 'missing_placeholder'}),
          err(400, 'validation_failed', {'value': 'too_long'}),
        ],
      },
    );
    await search(tester, 'sms.otp');
    await type(tester, field('bn', 'sms.otp'), 'কোড নাই');
    // sms e server atkay, tai alada warning na
    expect(warning('bn', 'sms.otp'), findsNothing);
    await tap(tester, saveButton('bn', 'sms.otp'));
    expect(find.textContaining('{...} অংশ বাদ পড়েছে'), findsOneWidget);
    expect(text(tester, field('bn', 'sms.otp')), 'কোড নাই');
    expect(resetButton('bn', 'sms.otp'), findsNothing);

    await type(tester, field('bn', 'sms.otp'), 'লম্বা {code}');
    expect(find.textContaining('{...} অংশ বাদ পড়েছে'), findsNothing);
    await tap(tester, saveButton('bn', 'sms.otp'));
    expect(find.textContaining('৭০'), findsOneWidget);
  });

  testWidgets('load fail: retry', (tester) async {
    final api = FakeApi({
      _get: [
        err(500, 'internal'),
        err(500, 'internal'),
        _locale({}, 'কোড {code}'),
        _locale({}, 'Code {code}'),
      ],
    });
    await pumpPage(
      tester,
      BlocProvider(
        create: (_) =>
            TranslationsCubit(AdminTranslationRepository(api.client))..load(),
        child: const TranslationsPage(),
      ),
    );
    await tester.tap(find.byType(OutlinedButton));
    await tester.pumpAndSettle();
    expect(byKey('translations.search'), findsOneWidget);
  });

  testWidgets('360 px, en: upor-niche, overflow nai', (tester) async {
    await pump(tester, size: const Size(360, 740), locale: 'en');
    await search(tester, _cart);
    expect(
      tester.getTopLeft(field('en', _cart)).dy,
      greaterThan(tester.getTopLeft(field('bn', _cart)).dy),
    );
    expect(tester.takeException(), isNull);
  });
}

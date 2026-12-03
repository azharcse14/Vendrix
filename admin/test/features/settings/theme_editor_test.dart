import 'package:admin/core/l10n/bn.dart' as admin_bn;
import 'package:admin/core/l10n/en.dart' as admin_en;
import 'package:admin/features/settings/bloc/settings_cubit.dart';
import 'package:admin/features/settings/pages/theme_page.dart';
import 'package:admin/features/settings/widgets/settings_shell.dart';
import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:shared/shared.dart';

import '../../helpers.dart';
import 'settings_fixture.dart';

const _put = 'PUT /api/admin/settings/draft';

// asol font test/core/theme_test.dart e; fake zone e asset load shesh hoy na
Future<void> _noFonts() async {}

Future<FakeApi> pump(
  WidgetTester tester, {
  Map<String, dynamic>? draft,
  List<http.Response> put = const [],
  Future<void> Function() fonts = _noFonts,
  Size size = const Size(1280, 900),
  String locale = 'bn',
}) async {
  final api = FakeApi({
    'GET /api/admin/settings': [json(200, settingsJson(draft: draft))],
    _put: [...put],
  });
  await pumpPage(
    tester,
    BlocProvider(
      create: (_) => SettingsCubit(api.settings, api.uploads, (_) {})..load(),
      child: ThemePage(loadFonts: fonts),
    ),
    size: size,
    locale: locale,
  );
  return api;
}

Finder byKey(String k) => find.byKey(Key(k));

Finder color(String k) => byKey('settings.theme.colors.$k');

Future<void> tap(WidgetTester tester, Finder f) async {
  await tester.ensureVisible(f);
  await tester.pumpAndSettle();
  await tester.tap(f);
  await tester.pumpAndSettle();
}

Future<void> type(WidgetTester tester, String key, String text) async {
  await tester.ensureVisible(color(key));
  await tester.enterText(color(key), text);
  await tester.pump();
}

String fieldText(WidgetTester tester, String key) => tester
    .widget<EditableText>(
      find.descendant(of: color(key), matching: find.byType(EditableText)),
    )
    .controller
    .text;

String? fieldError(WidgetTester tester, String key) => tester
    .widget<InputDecorator>(
      find.descendant(of: color(key), matching: find.byType(InputDecorator)),
    )
    .decoration
    .errorText;

/// Preview er vitorer theme.
ThemeData preview(WidgetTester tester) =>
    Theme.of(tester.element(byKey('theme.preview.button')));

String? fontOf(WidgetTester tester, String key) => tester
    .widget<RichText>(
      find.descendant(of: byKey(key), matching: find.byType(RichText)),
    )
    .text
    .style
    ?.fontFamily;

Color hex(String h) => Color(int.parse('FF${h.substring(1)}', radix: 16));

Map<String, dynamic> sentTheme(FakeApi api) =>
    ((api.bodies[_put]! as Map)['draft'] as Map)['theme']
        as Map<String, dynamic>;

final bn = Translator(
  'bn',
  defaults: {'bn': defaultMessages['bn']!, 'en': defaultMessages['en']!},
);

final warning = find.textContaining(bn.t('theme.low_contrast'));
const light = '#FFEE88'; // rule4:ok test data

void main() {
  testWidgets(
    'rong bodlalei warning ar preview (save chhara); thik rong e muche (9.3)',
    (tester) async {
      final api = await pump(tester);
      expect(warning, findsNothing);
      expect(
        preview(tester).colorScheme.primary,
        hex(organicColors['primary']!),
      );

      await type(tester, 'primary', light);
      expect(warning, findsOneWidget); // ekbar-i
      // token er naam na, field er lekha (Rule 4)
      expect(
        find.textContaining(
          '${admin_bn.messages['admin.theme.color.primary']} / '
          '${admin_bn.messages['admin.theme.color.background']}',
        ),
        findsOneWidget,
      );
      expect(find.textContaining('primary / background'), findsNothing);
      expect(preview(tester).colorScheme.primary, hex(light));
      expect(api.bodies[_put], isNull);

      await type(tester, 'primary', organicColors['primary']!);
      expect(warning, findsNothing);
    },
  );

  testWidgets(
    'chhoy jora r warning: derived token o lekha hishebe, bn/en (Rule 4)',
    (tester) async {
      final draft = settingsDraft();
      (draft['theme'] as Map)['colors'] = {
        for (final k in colorKeys) k: '#FFFFFF', // rule4:ok test data
      };
      await pump(tester, draft: draft, locale: 'en');
      final line = tester
          .widget<Text>(
            find.textContaining(defaultMessages['en']!['theme.low_contrast']!),
          )
          .data!;
      for (final t in [
        'text',
        'background',
        'surface',
        'tint',
        'primary',
        'accent',
        'on_primary',
        'on_accent',
      ]) {
        final key = 'admin.theme.color.$t';
        expect(admin_bn.messages[key], isNotNull, reason: key);
        expect(line, contains(admin_en.messages[key]), reason: key);
      }
      expect(line, isNot(contains('on-')));
    },
  );

  testWidgets('load kora draft er kharap rong e shurutei warning', (
    tester,
  ) async {
    final draft = settingsDraft();
    ((draft['theme'] as Map)['colors'] as Map)['primary'] = light;
    await pump(tester, draft: draft);
    expect(warning, findsOneWidget);
  });

  testWidgets(
    'adhkhechra hex: field e bhul, preview ar warning e ager thik rong',
    (tester) async {
      await pump(tester);
      await type(tester, 'primary', light);
      for (final bad in ['#12', '', '1F5A32', '#GGGGGG']) {
        await type(tester, 'primary', bad);
        expect(tester.takeException(), isNull, reason: bad);
        expect(
          fieldError(tester, 'primary'),
          admin_bn.messages['admin.theme.hex_invalid'],
          reason: bad,
        );
        expect(preview(tester).colorScheme.primary, hex(light), reason: bad);
        expect(warning, findsOneWidget, reason: bad);
      }
      await type(tester, 'primary', organicColors['primary']!.toLowerCase());
      expect(fieldError(tester, 'primary'), isNull);
      expect(warning, findsNothing);
    },
  );

  testWidgets('swatch field er rong dekhay', (tester) async {
    await pump(tester);
    await type(tester, 'accent', light);
    final box = tester.widget<Container>(byKey('theme.swatch.accent'));
    expect((box.decoration! as BoxDecoration).color, hex(light));
  });

  testWidgets(
    'preset: 5 rong, font, radius bhore; field notun man dekhay; abar bachle reset (9.4)',
    (tester) async {
      final p = themePresets['fashion']!;
      final done = settingsDraft();
      final api = await pump(tester, put: [json(200, saved(done, 'u2'))]);
      await tap(tester, byKey('theme.preset.fashion'));
      for (final k in colorKeys) {
        expect(fieldText(tester, k), p.colors[k], reason: k);
      }
      expect(preview(tester).colorScheme.primary, hex(p.colors['primary']!));
      expect(fontOf(tester, 'theme.preview.heading'), 'NotoSerifBengali');

      await type(tester, 'primary', light);
      await tap(tester, byKey('theme.preset.fashion'));
      expect(fieldText(tester, 'primary'), p.colors['primary']);
      expect(warning, findsNothing);

      await tap(tester, byKey('settings.save'));
      expect(sentTheme(api), {
        'preset': 'fashion',
        'colors': p.colors,
        'fonts': {'heading': p.headingFont, 'body': p.bodyFont},
        'radius': p.radius,
      });
    },
  );

  testWidgets(
    'font dropdown: 6 font, nijer font e Bangla sample; preview e heading/body (9.6, 9.7)',
    (tester) async {
      final api = await pump(
        tester,
        put: [json(200, saved(settingsDraft(), 'u2'))],
      );
      expect(fontOf(tester, 'theme.preview.heading'), 'BalooDa2');
      expect(fontOf(tester, 'theme.preview.body'), 'HindSiliguri');

      final sample = admin_bn.messages['admin.theme.font_sample']!;
      await tap(tester, byKey('settings.theme.fonts.heading'));
      for (final f in themeFonts) {
        final item = find.text('$f: $sample');
        expect(item, findsAtLeastNWidgets(1), reason: f);
        expect(
          tester.widget<Text>(item.last).style?.fontFamily,
          f.replaceAll(' ', ''),
        );
      }
      await tester.tap(find.text('Anek Bangla: $sample').last);
      await tester.pumpAndSettle();
      expect(fontOf(tester, 'theme.preview.heading'), 'AnekBangla');

      await tap(tester, byKey('settings.theme.fonts.body'));
      await tester.tap(find.text('Tiro Bangla: $sample').last);
      await tester.pumpAndSettle();
      expect(fontOf(tester, 'theme.preview.body'), 'TiroBangla');

      await tap(tester, byKey('settings.save'));
      expect(sentTheme(api)['fonts'], {
        'heading': 'Anek Bangla',
        'body': 'Tiro Bangla',
      });
    },
  );

  testWidgets('radius slider 0-24: int man, preview er card (9.2)', (
    tester,
  ) async {
    final api = await pump(
      tester,
      put: [json(200, saved(settingsDraft(), 'u2'))],
    );
    Slider slider() => tester.widget(byKey('settings.theme.radius'));
    expect((slider().min, slider().max, slider().divisions), (0, 24, 24));
    expect(slider().value, 14);
    slider().onChanged!(6);
    await tester.pump();
    await tester.pumpAndSettle();
    expect(
      preview(tester).cardTheme.shape,
      RoundedRectangleBorder(borderRadius: BorderRadius.circular(6)),
    );
    await tap(tester, byKey('settings.save'));
    expect(sentTheme(api)['radius'], 6);
  });

  testWidgets('mobile/desktop toggle; save er poreo thake (11.4)', (
    tester,
  ) async {
    await pump(tester, put: [json(200, saved(settingsDraft(), 'u2'))]);
    double width() => tester.getSize(byKey('theme.preview.page')).width;
    expect(width(), 960);
    await tap(tester, find.text(admin_bn.messages['admin.theme.mobile']!));
    expect(width(), 360);
    await type(tester, 'primary', light);
    await tap(tester, byKey('settings.save'));
    expect(width(), 360);
  });

  testWidgets('preview e dokaner naam', (tester) async {
    await pump(tester);
    expect(
      find.descendant(
        of: byKey('theme.preview.page'),
        matching: find.text('সবুজ বাজার'),
      ),
      findsOneWidget,
    );
  });

  testWidgets('theme block chhara purono draft: crash nai', (tester) async {
    await pump(tester, draft: settingsDraft()..remove('theme'));
    expect(tester.takeException(), isNull);
    expect(preview(tester).colorScheme.primary, hex(organicColors['primary']!));
    expect(fieldError(tester, 'primary'), isNull);
  });

  testWidgets('server er field bhul oi rong er niche (7.7)', (tester) async {
    await pump(
      tester,
      put: [
        err(400, 'validation_failed', {'theme.colors.tint': 'invalid'}),
      ],
    );
    await type(tester, 'tint', light);
    await tap(tester, byKey('settings.save'));
    expect(
      fieldError(tester, 'tint'),
      admin_bn.messages['admin.field.invalid'],
    );
  });

  testWidgets('font load fail hole lekha (preview e fallback font)', (
    tester,
  ) async {
    await pump(tester, fonts: () async => throw StateError('nai'));
    expect(
      find.text(admin_bn.messages['admin.theme.font_failed']!),
      findsOneWidget,
    );
    expect(tester.takeException(), isNull);
  });

  for (final w in [360.0, 1280.0]) {
    for (final l in ['bn', 'en']) {
      testWidgets('theme page ${w.toInt()}px $l: overflow nai (11.5)', (
        tester,
      ) async {
        final draft = settingsDraft();
        // shob jora kharap: toolbar er warning shobcheye lomba
        (draft['theme'] as Map)['colors'] = {
          for (final k in colorKeys) k: '#FFFFFF', // rule4:ok test data
        };
        await pump(tester, draft: draft, size: Size(w, 640), locale: l);
        expect(tester.takeException(), isNull);
        await tester.ensureVisible(byKey('theme.preview.button'));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
      });
    }
  }

  // shell er tab shoho shobcheye lomba toolbar: lekha field er naam e, tai raw key er cheye boro
  for (final l in ['bn', 'en']) {
    testWidgets(
      'settings shell 360x560 $l: chhoy warning ar 5 bhul eksathe holeo overflow nai, form thake (11.5)',
      (tester) async {
        final draft = settingsDraft();
        (draft['theme'] as Map)['colors'] = {
          for (final k in colorKeys) k: '#FFFFFF', // rule4:ok test data
        };
        final api = FakeApi({
          'GET /api/admin/settings': [json(200, settingsJson(draft: draft))],
          _put: [
            err(400, 'validation_failed', {
              'policies.terms.bn': 'too_long',
              'homepage.banners': 'too_many',
              'branding.phone': 'invalid_phone',
              'checkout.sms_daily_cap': 'out_of_range',
              'theme.preset': 'required',
            }),
          ],
        });
        await pumpPage(
          tester,
          SettingsShell(
            location: '/settings/theme',
            child: BlocProvider(
              create: (_) =>
                  SettingsCubit(api.settings, api.uploads, (_) {})..load(),
              child: const ThemePage(loadFonts: _noFonts),
            ),
          ),
          size: const Size(360, 560),
          locale: l,
        );
        expect(tester.takeException(), isNull);
        await type(tester, 'primary', '#FEFEFE'); // rule4:ok test data
        await tap(tester, byKey('settings.save'));
        expect(api.calls, contains(_put));
        expect(tester.takeException(), isNull);
        // namuna r button IgnorePointer, tai form er chip
        await tester.ensureVisible(byKey('theme.preset.organic'));
        await tester.pumpAndSettle();
        expect(byKey('theme.preset.organic').hitTestable(), findsOneWidget);
      },
    );
  }
}

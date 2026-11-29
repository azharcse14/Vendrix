import 'dart:async';

import 'package:admin/core/l10n/bn.dart' as admin_bn;
import 'package:admin/features/settings/bloc/settings_cubit.dart';
import 'package:admin/features/settings/pages/branding_page.dart';
import 'package:admin/features/settings/pages/language_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared/shared.dart';

import '../../helpers.dart';
import 'settings_fixture.dart';

const _get = 'GET /api/admin/settings';
const _put = 'PUT /api/admin/settings/draft';
const _publish = 'POST /api/admin/settings/publish';
const _token = 'POST /api/admin/settings/preview-token';
const _upload = 'POST /api/admin/uploads';

Future<FakeApi> pump(
  WidgetTester tester, {
  Widget page = const BrandingPage(),
  Map<String, List<http.Response>> extra = const {},
  void Function(Future<String>)? openTab,
  Size size = const Size(1280, 900),
  String locale = 'bn',
}) async {
  final api = FakeApi({
    _get: [json(200, settingsJson())],
    for (final e in extra.entries) e.key: [...e.value],
  });
  await pumpPage(
    tester,
    BlocProvider(
      create: (_) =>
          SettingsCubit(api.settings, api.uploads, openTab ?? openedTabs.add)
            ..load(),
      child: page,
    ),
    size: size,
    locale: locale,
  );
  return api;
}

Finder byKey(String k) => find.byKey(Key(k));

Future<void> tap(WidgetTester tester, String key) async {
  await tester.ensureVisible(byKey(key));
  await tester.pumpAndSettle();
  await tester.tap(byKey(key));
  await tester.pumpAndSettle();
}

Future<void> type(WidgetTester tester, String path, String text) async {
  await tester.enterText(byKey('settings.$path'), text);
  await tester.pump();
}

bool enabled(WidgetTester tester, String key) =>
    tester.widget<ButtonStyleButton>(byKey(key)).enabled;

Map<String, dynamic> sent(FakeApi api) =>
    (api.bodies[_put]! as Map<String, dynamic>)['draft']
        as Map<String, dynamic>;

String text(WidgetTester tester, String path) => tester
    .widget<EditableText>(
      find.descendant(
        of: byKey('settings.$path'),
        matching: find.byType(EditableText),
      ),
    )
    .controller
    .text;

final bn = Translator(
  'bn',
  defaults: {'bn': defaultMessages['bn']!, 'en': defaultMessages['en']!},
);

void main() {
  testWidgets('load er bhul: abar cheshta e draft ashe', (tester) async {
    final api = await pump(
      tester,
      extra: {
        _get: [err(500, 'internal'), json(200, settingsJson())],
      },
    );
    expect(find.text(bn.t('error.internal')), findsOneWidget);
    await tester.tap(find.byType(OutlinedButton));
    await tester.pumpAndSettle();
    expect(api.calls, [_get, _get]);
    expect(text(tester, 'branding.name.bn'), 'সবুজ বাজার');
  });

  testWidgets(
    'save: puro document, na chena key thake, updated_at hubohu; server er normalize kora man field e',
    (tester) async {
      final normalized = settingsDraft();
      (normalized['branding'] as Map)['phone'] = '+8801711000001';
      final api = await pump(
        tester,
        extra: {
          _put: [json(200, saved(normalized, 'u2'))],
          _publish: [
            json(200, {'version': 4, 'updated_at': 'u3'}),
          ],
        },
      );
      expect(enabled(tester, 'settings.save'), isFalse);
      await type(tester, 'branding.phone', ' 01711000001 ');
      expect(enabled(tester, 'settings.save'), isTrue);
      await tap(tester, 'settings.save');
      expect((api.bodies[_put]! as Map)['updated_at'], 'u1');
      expect((sent(api)['branding'] as Map)['phone'], '01711000001');
      expect(sent(api)['future_block'], {'keep': 1});
      expect((sent(api)['checkout'] as Map)['otp_mode'], 'risky');
      expect(text(tester, 'branding.phone'), '+8801711000001');
      expect(enabled(tester, 'settings.save'), isFalse);
      // porer anurodh e notun updated_at
      await tap(tester, 'settings.publish');
      await tap(tester, 'confirm.ok');
      expect(api.bodies[_publish], {'updated_at': 'u2'});
    },
  );

  testWidgets('branding ar SEO er protiti field thik path e', (tester) async {
    final api = await pump(
      tester,
      extra: {
        _put: [json(200, saved(settingsDraft(), 'u2'))],
      },
    );
    final values = {
      'branding.name.bn': 'নাম',
      'branding.name.en': 'Name',
      'branding.tagline.bn': 'ট্যাগ',
      'branding.tagline.en': 'Tag',
      'branding.phone': '01711000002',
      'branding.whatsapp': '01711000003',
      'branding.email': 'a@example.com',
      'branding.address.bn': 'ঠিকানা',
      'branding.address.en': 'Address',
      'branding.social.facebook': 'https://facebook.com/x',
      'branding.social.instagram': 'https://instagram.com/x',
      'branding.dbid_number': 'D-1',
      'branding.bfsa_number': 'B-1',
      'seo.title.bn': 'শিরোনাম',
      'seo.title.en': 'Title',
      'seo.description.bn': 'বিবরণ',
      'seo.description.en': 'Description',
    };
    for (final e in values.entries) {
      await type(tester, e.key, e.value);
    }
    await tap(tester, 'settings.seo.noindex');
    await tap(tester, 'settings.save');
    final doc = SettingsDocument(sent(api));
    for (final e in values.entries) {
      expect(doc.value(e.key), e.value, reason: e.key);
    }
    expect(doc.value('seo.noindex'), false);
  });

  testWidgets('400 fields: field er niche ar upore; lekha ar dirty thake', (
    tester,
  ) async {
    await pump(
      tester,
      extra: {
        _put: [
          err(400, 'validation_failed', {
            'branding.email': 'invalid',
            'checkout.sms_daily_cap': 'out_of_range',
          }),
        ],
      },
    );
    await type(tester, 'branding.email', 'bhul');
    await tap(tester, 'settings.save');
    expect(find.text(bn.t('error.validation_failed')), findsOneWidget);
    expect(
      tester
          .widget<InputDecorator>(
            find.descendant(
              of: byKey('settings.branding.email'),
              matching: find.byType(InputDecorator),
            ),
          )
          .decoration
          .errorText,
      'সঠিক নয়',
    );
    // ei page e nai emon field o chokhe pore: tab er naam ar karon, dotted key na (Rule 4)
    expect(
      find.textContaining(
        '${admin_bn.messages['admin.settings.tab.checkout']}: '
        '${admin_bn.messages['admin.field.out_of_range']}',
      ),
      findsOneWidget,
    );
    expect(find.textContaining('checkout.sms_daily_cap'), findsNothing);
    expect(find.textContaining('branding.email'), findsNothing);
    expect(text(tester, 'branding.email'), 'bhul');
    expect(enabled(tester, 'settings.save'), isTrue);
    expect(enabled(tester, 'settings.publish'), isFalse);
  });

  testWidgets(
    '400 fields er toolbar lekha: seo → branding, locales → language, ochena block shudhu karon; ek lekha ekbar, 5 ta',
    (tester) async {
      await pump(
        tester,
        extra: {
          _put: [
            err(400, 'validation_failed', {
              'seo.title.bn': 'too_long',
              'locales.enabled': 'required',
              'inventory.expiry_alert_days': 'out_of_range',
              'homepage.banners.0.link': 'invalid',
              'homepage.banners.1.link': 'invalid',
              'checkout.sms_daily_cap': 'out_of_range',
              'theme.radius': 'out_of_range',
            }),
          ],
        },
      );
      await type(tester, 'branding.name.en', 'x');
      await tap(tester, 'settings.save');
      String m(String k) => admin_bn.messages[k]!;
      String line(String tab, String code) =>
          '${m('admin.settings.tab.$tab')}: ${m('admin.field.$code')}';
      expect(
        find.text(
          [
            line('branding', 'too_long'),
            line('language', 'required'),
            m('admin.field.out_of_range'),
            line('homepage', 'invalid'),
            line('checkout', 'out_of_range'),
          ].join('\n'),
        ),
        findsOneWidget,
      );
    },
  );

  testWidgets('save e contrast warning dekhay (9.3)', (tester) async {
    await pump(
      tester,
      extra: {
        _put: [
          json(200, {
            ...saved(settingsDraft(), 'u2'),
            'warnings': [
              {
                'code': 'theme.low_contrast',
                'foreground': 'primary',
                'background': 'background',
                'ratio': 2.1,
              },
            ],
          }),
        ],
      },
    );
    await type(tester, 'branding.name.en', 'x');
    await tap(tester, 'settings.save');
    expect(find.textContaining(bn.t('theme.low_contrast')), findsOneWidget);
  });

  testWidgets(
    '409: save/publish/upload bondho; confirm er por reload e server er draft',
    (tester) async {
      final other = settingsDraft();
      (other['branding'] as Map)['name'] = {'bn': 'অন্যের', 'en': 'Other'};
      final api = await pump(
        tester,
        extra: {
          _get: [
            json(200, settingsJson()),
            json(200, settingsJson(draft: other, updatedAt: 'u9')),
          ],
          _put: [err(409, 'settings_conflict')],
        },
      );
      await type(tester, 'branding.name.bn', 'আমার');
      await tap(tester, 'settings.save');
      expect(find.text(bn.t('error.settings_conflict')), findsOneWidget);
      expect(enabled(tester, 'settings.save'), isFalse);
      expect(enabled(tester, 'settings.publish'), isFalse);
      expect(enabled(tester, 'upload.branding.logo_key'), isFalse);
      // lekhle conflict muche na
      await type(tester, 'branding.name.bn', 'আমার ২');
      expect(find.text(bn.t('error.settings_conflict')), findsOneWidget);

      await tap(tester, 'settings.reload');
      await tester.tap(find.text('বন্ধ করুন'));
      await tester.pumpAndSettle();
      expect(text(tester, 'branding.name.bn'), 'আমার ২');
      expect(api.calls.where((c) => c == _get), hasLength(1));

      await tap(tester, 'settings.reload');
      await tap(tester, 'confirm.ok');
      expect(text(tester, 'branding.name.bn'), 'অন্যের');
      expect(find.text(bn.t('error.settings_conflict')), findsNothing);
      expect(enabled(tester, 'settings.publish'), isTrue);
    },
  );

  testWidgets('publish: confirm er por-i POST; version er lekha', (
    tester,
  ) async {
    final api = await pump(
      tester,
      extra: {
        _publish: [
          json(200, {'version': 4, 'updated_at': 'u2'}),
        ],
      },
    );
    await tap(tester, 'settings.publish');
    await tester.tap(find.text('বন্ধ করুন'));
    await tester.pumpAndSettle();
    expect(api.calls, [_get]);
    await tap(tester, 'settings.publish');
    await tap(tester, 'confirm.ok');
    expect(api.bodies[_publish], {'updated_at': 'u1'});
    expect(find.textContaining('সংস্করণ ৪'), findsOneWidget);
  });

  testWidgets('publish 409: conflict er lekha ar reload', (tester) async {
    await pump(
      tester,
      extra: {
        _publish: [err(409, 'settings_conflict')],
      },
    );
    await tap(tester, 'settings.publish');
    await tap(tester, 'confirm.ok');
    expect(find.text(bn.t('error.settings_conflict')), findsOneWidget);
    expect(byKey('settings.reload'), findsOneWidget);
  });

  testWidgets('draft bodlale save na kora porjonto publish ar preview bondho', (
    tester,
  ) async {
    await pump(tester);
    expect(enabled(tester, 'settings.publish'), isTrue);
    expect(enabled(tester, 'settings.preview'), isTrue);
    await type(tester, 'branding.name.en', 'x');
    expect(enabled(tester, 'settings.publish'), isFalse);
    expect(enabled(tester, 'settings.preview'), isFalse);
  });

  testWidgets('preview: tap er tab e token er url', (tester) async {
    final api = await pump(
      tester,
      extra: {
        _token: [
          json(200, {
            'url': 'https://shop.test/_/preview?token=a.b',
            'expires_at': '2026-11-29T10:30:00Z',
          }),
        ],
      },
    );
    await tap(tester, 'settings.preview');
    expect(await openedTabs.single, 'https://shop.test/_/preview?token=a.b');
    expect(api.calls.last, _token);
  });

  testWidgets('preview: link er bhul page e', (tester) async {
    await pump(
      tester,
      extra: {
        _token: [err(500, 'internal')],
      },
    );
    await tap(tester, 'settings.preview');
    expect(find.text(bn.t('error.internal')), findsOneWidget);
  });

  testWidgets('preview: popup block er lekha, link er bhul sheta dhake na', (
    tester,
  ) async {
    await pump(
      tester,
      extra: {
        _token: [err(500, 'internal')],
      },
      openTab: (_) => throw const ApiError(0, 'popup_blocked'),
    );
    await tap(tester, 'settings.preview');
    expect(find.textContaining('পপ-আপ'), findsOneWidget);
  });

  for (final path in [
    'branding.logo_key',
    'branding.favicon_key',
    'seo.og_image_key',
  ]) {
    testWidgets('upload $path: key draft e, save e jay; muchle null', (
      tester,
    ) async {
      final done = settingsDraft();
      final api = await pump(
        tester,
        extra: {
          _upload: [
            json(201, {'storage_key': 'shops/1/uploads/a.png'}),
          ],
          _put: [
            json(
              200,
              saved(
                SettingsDocument(done)
                    .withValue(path, 'shops/1/uploads/a.png')
                    .raw,
                'u2',
              ),
            ),
            json(200, saved(done, 'u3')),
          ],
        },
      );
      pickedFile = (bytes: [1, 2, 3], name: 'a.png');
      await tap(tester, 'upload.$path');
      expect(api.calls.last, _upload);
      await tap(tester, 'settings.save');
      expect(SettingsDocument(sent(api)).value(path), 'shops/1/uploads/a.png');
      await tap(tester, 'upload.$path.remove');
      await tap(tester, 'settings.save');
      expect(SettingsDocument(sent(api)).value(path), isNull);
    });
  }

  testWidgets('upload: pick bondho hole POST na', (tester) async {
    final api = await pump(tester);
    pickedFile = null;
    await tap(tester, 'upload.branding.logo_key');
    expect(api.calls, [_get]);
    expect(enabled(tester, 'settings.save'), isFalse);
  });

  for (final (name, res, want) in [
    (
      'unsupported',
      err(400, 'validation_failed', {'file': 'unsupported'}),
      'শুধু JPEG বা PNG',
    ),
    ('413', err(413, 'validation_failed'), 'ফাইল বেশি বড়'),
  ]) {
    testWidgets('upload $name: oi field er niche karon, draft bodlay na', (
      tester,
    ) async {
      await pump(
        tester,
        extra: {
          _upload: [res],
        },
      );
      pickedFile = (bytes: [1], name: 'a.gif');
      await tap(tester, 'upload.branding.favicon_key');
      expect(
        find.descendant(
          of: byKey('field.branding.favicon_key'),
          matching: find.textContaining(want),
        ),
        findsOneWidget,
      );
      expect(byKey('upload.branding.favicon_key.remove'), findsNothing);
      expect(enabled(tester, 'settings.save'), isFalse);
    });
  }

  test(
    'save cholar majhe lekha harae na: dirty thake, notun updated_at',
    () async {
      final gate = Completer<void>();
      var puts = 0;
      final api = ApiClient(
        Uri.parse('https://api.test'),
        MockClient((req) async {
          if (req.method == 'GET') return json(200, settingsJson());
          puts++;
          await gate.future;
          return json(200, saved(settingsDraft(), 'u2'));
        }),
      );
      final c = SettingsCubit(
        AdminSettingsRepository(api),
        AdminUploadRepository(api),
        (_) {},
      );
      await c.load();
      c.set('branding.name.en', 'first');
      final saving = c.save();
      await c.save(); // duibar na
      await c.load(); // kaj cholar majhe reload na
      c.set('branding.name.en', 'second');
      gate.complete();
      await saving;
      final s = c.state as SettingsReady;
      expect(puts, 1);
      expect(s.draft.value('branding.name.en'), 'second');
      expect(s.updatedAt, 'u2');
      expect(s.dirty, isTrue);
      expect(s.busy, isFalse);
      await c.close();
    },
  );

  testWidgets(
    'bhasha: bn bondho kora jay na; en bondho korle default bn; digit toggle',
    (tester) async {
      final draft = settingsDraft();
      (draft['locales'] as Map)['default'] = 'en';
      final api = await pump(
        tester,
        page: const LanguagePage(),
        extra: {
          _get: [json(200, settingsJson(draft: draft))],
          _put: [json(200, saved(draft, 'u2'))],
        },
      );
      expect(
        tester.widget<SwitchListTile>(byKey('settings.locales.bn')).onChanged,
        isNull,
      );
      await tap(tester, 'settings.locales.en');
      await tap(tester, 'settings.locales.bangla_digits');
      await tap(tester, 'settings.save');
      expect(sent(api)['locales'], {
        'enabled': ['bn'],
        'default': 'bn',
        'bangla_digits': false,
      });
    },
  );

  testWidgets('bhasha: en abar chalu kore default en', (tester) async {
    final draft = settingsDraft();
    (draft['locales'] as Map)['enabled'] = ['bn'];
    final api = await pump(
      tester,
      page: const LanguagePage(),
      extra: {
        _get: [json(200, settingsJson(draft: draft))],
        _put: [json(200, saved(draft, 'u2'))],
      },
    );
    await tap(tester, 'settings.locales.en');
    await tester.tap(
      find.descendant(
        of: byKey('settings.locales.default'),
        matching: find.text('English'),
      ),
    );
    await tester.pumpAndSettle();
    await tap(tester, 'settings.save');
    expect(sent(api)['locales'], {
      'enabled': ['bn', 'en'],
      'default': 'en',
      'bangla_digits': true,
    });
  });

  for (final page in const [BrandingPage(), LanguagePage()]) {
    for (final w in [360.0, 1280.0]) {
      for (final l in ['bn', 'en']) {
        testWidgets('${page.runtimeType} ${w.toInt()}px $l: overflow nai', (
          tester,
        ) async {
          final draft = settingsDraft();
          (draft['branding'] as Map)['logo_key'] = 'shops/1/uploads/a.png';
          await pump(
            tester,
            page: page,
            size: Size(w, 640),
            locale: l,
            extra: {
              _get: [json(200, settingsJson(draft: draft))],
              _put: [
                // alada tab ar karon: toolbar e puro 5 line
                err(400, 'validation_failed', {
                  'policies.terms.bn': 'too_long',
                  'homepage.banners': 'too_many',
                  'branding.phone': 'invalid_phone',
                  'checkout.sms_daily_cap': 'out_of_range',
                  'theme.preset': 'required',
                  for (var i = 0; i < 12; i++)
                    'homepage.banners.$i.link': 'invalid',
                }),
              ],
            },
          );
          expect(tester.takeException(), isNull);
          await tap(
            tester,
            page is BrandingPage
                ? 'settings.seo.noindex'
                : 'settings.locales.bangla_digits',
          );
          await tap(tester, 'settings.save');
          expect(tester.takeException(), isNull);
        });
      }
    }
  }
}

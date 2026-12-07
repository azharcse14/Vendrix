import 'package:admin/core/widgets/error_retry.dart';
import 'package:admin/features/settings/bloc/homepage_options_cubit.dart';
import 'package:admin/features/settings/bloc/settings_cubit.dart';
import 'package:admin/features/settings/pages/homepage_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;

import '../../helpers.dart';
import 'settings_fixture.dart';
import 'settings_test.dart' show byKey, bn, sent, tap, text, type;

const _get = 'GET /api/admin/settings';
const _put = 'PUT /api/admin/settings/draft';
const _upload = 'POST /api/admin/uploads';
const _banners = 'homepage.banners';
const _cats = 'homepage.featured_category_slugs';
const _prods = 'homepage.featured_product_slugs';

Map<String, dynamic> banner(int n) => {
  'image_key': 'shops/1/b$n.jpg',
  'alt': <String, dynamic>{'bn': 'ব্যানার $n'},
  'link': '/c/$n',
  'future': n,
};

Map<String, Object?> _option(int id, String slug) => {
  'id': id,
  'parent_id': null,
  'slug': slug,
  'name': {'bn': 'নাম $slug', 'en': slug},
  'image_key': null,
  'sort_order': 0,
  'is_active': true,
};

Map<String, Object?> _product(int id, String slug) => {
  'id': id,
  'vendor_id': 1,
  'category_id': null,
  'slug': slug,
  'name': {'bn': 'নাম $slug', 'en': slug},
  'description': {'bn': ''},
  'unit': 'kg',
  'variable_weight': false,
  'search_keywords': '',
  'attributes': <String, Object>{},
  'is_active': true,
  'variants': <Object?>[],
  'images': <Object?>[],
};

Future<FakeApi> pumpHome(
  WidgetTester tester, {
  Map<String, dynamic>? homepage,
  Map<String, List<http.Response>> extra = const {},
  Size size = const Size(1280, 900),
}) async {
  final draft = settingsDraft()..['homepage'] = homepage;
  final api = FakeApi({
    _get: [json(200, settingsJson(draft: draft))],
    _put: [json(200, saved(draft, 'u2'))],
    'GET /api/admin/categories': [
      json(200, [_option(1, 'chal'), _option(2, 'modhu')]),
    ],
    'GET /api/admin/products': [
      json(200, page([_product(1, 'p1')], total: 2)),
      json(200, page([_product(2, 'p2')], page: 2, total: 2)),
    ],
    for (final e in extra.entries) e.key: [...e.value],
  });
  await pumpPage(
    tester,
    BlocProvider(
      create: (_) =>
          SettingsCubit(api.settings, api.uploads, openedTabs.add)..load(),
      child: BlocProvider(
        create: (_) => HomepageOptionsCubit(api.catalog)..load(),
        child: const HomepagePage(),
      ),
    ),
    size: size,
  );
  return api;
}

Map<String, dynamic> home(FakeApi api) =>
    sent(api)['homepage'] as Map<String, dynamic>;

void main() {
  tearDown(() => pickedFile = null);

  testWidgets('announcement, banner er alt ar link save; na chena key thake', (
    tester,
  ) async {
    final api = await pumpHome(
      tester,
      homepage: {
        'banners': [banner(1)],
      },
    );
    await type(tester, 'homepage.announcement.bn', 'ফ্রি ডেলিভারি');
    await type(tester, '$_banners.0.alt.en', 'Offer');
    await type(tester, '$_banners.0.link', '/c/notun');
    await tap(tester, 'settings.save');
    expect(home(api)['announcement'], {'bn': 'ফ্রি ডেলিভারি'});
    expect(home(api)['banners'], [
      {
        ...banner(1),
        'alt': {'bn': 'ব্যানার 1', 'en': 'Offer'},
        'link': '/c/notun',
      },
    ]);
  });

  testWidgets('banner kram ar muche fela: field notun jaygar lekha dekhay', (
    tester,
  ) async {
    final api = await pumpHome(
      tester,
      homepage: {
        'banners': [banner(1), banner(2), banner(3)],
      },
    );
    await tap(tester, 'banner.0.down');
    expect(text(tester, '$_banners.0.link'), '/c/2');
    expect(text(tester, '$_banners.1.link'), '/c/1');
    await tap(tester, 'banner.2.up');
    await tap(tester, 'banner.0.remove');
    expect(text(tester, '$_banners.0.link'), '/c/3');
    await tap(tester, 'settings.save');
    expect(home(api)['banners'], [banner(3), banner(1)]);
  });

  testWidgets(
    'banner shorle purono index er server bhul onno banner e jay na',
    (tester) async {
      await pumpHome(
        tester,
        homepage: {
          'banners': [banner(1), banner(2)],
        },
        extra: {
          _put: [
            err(400, 'validation_failed', {'$_banners.0.link': 'invalid'}),
          ],
        },
      );
      await type(tester, '$_banners.0.link', '//evil');
      await tap(tester, 'settings.save');
      expect(find.text('সঠিক নয়'), findsWidgets);
      await tap(tester, 'banner.0.down');
      expect(find.text('সঠিক নয়'), findsNothing);
    },
  );

  testWidgets('banner reorder: onno tab er field error thake', (tester) async {
    await pumpHome(
      tester,
      homepage: {
        'banners': [banner(1), banner(2)],
      },
      extra: {
        _put: [
          err(400, 'validation_failed', {
            '$_banners.0.link': 'invalid',
            'seo.title.bn': 'too_long',
          }),
        ],
      },
    );
    final c = tester.element(find.byType(HomepagePage)).read<SettingsCubit>();
    await type(tester, '$_banners.0.link', '//evil');
    await tap(tester, 'settings.save');
    await tap(tester, 'banner.0.down');
    expect((c.state as SettingsReady).error!.fields, {
      'seo.title.bn': 'too_long',
    });
  });

  testWidgets('upload er put e RangeError: busy atke na', (tester) async {
    final api = await pumpHome(
      tester,
      extra: {
        _upload: [
          json(201, {'storage_key': 'shops/1/uploads/a.jpg'}),
        ],
      },
    );
    final c = tester.element(find.byType(HomepagePage)).read<SettingsCubit>();
    await c.upload('$_banners.5.image_key', (
      bytes: [1],
      name: 'b.jpg',
    ), put: (d, key) => throw RangeError.index(5, <int>[]));
    expect((c.state as SettingsReady).busy, isFalse);
    expect(api.calls.where((x) => x.startsWith('PUT')), isEmpty);
  });

  testWidgets('banner jog ar chobi bodlano upload diye', (tester) async {
    pickedFile = (bytes: [1, 2, 3], name: 'b.jpg');
    final api = await pumpHome(
      tester,
      extra: {
        _upload: [
          json(201, {'storage_key': 'shops/1/uploads/a.jpg'}),
          json(201, {'storage_key': 'shops/1/uploads/c.jpg'}),
        ],
      },
    );
    await tap(tester, 'banner.add');
    await tap(tester, 'upload.$_banners.0.image_key');
    // banner er chobi muche na; puro banner muche
    expect(byKey('upload.$_banners.0.image_key.remove'), findsNothing);
    await tap(tester, 'settings.save');
    expect(home(api)['banners'], [
      {'image_key': 'shops/1/uploads/c.jpg'},
    ]);
  });

  testWidgets('10 ta banner e jog bondho; server er field error dekha jay', (
    tester,
  ) async {
    await pumpHome(
      tester,
      homepage: {
        'banners': [for (var i = 0; i < 10; i++) banner(i)],
      },
      extra: {
        _put: [
          err(400, 'validation_failed', {'$_banners.0.link': 'invalid'}),
        ],
      },
    );
    expect(
      tester.widget<ButtonStyleButton>(byKey('banner.add')).enabled,
      isFalse,
    );
    await type(tester, '$_banners.0.link', '//evil');
    await tap(tester, 'settings.save');
    expect(
      find.descendant(
        of: byKey('settings.$_banners.0.link'),
        matching: find.text('সঠিক নয়'),
      ),
      findsOneWidget,
    );
  });

  testWidgets('featured: shob page er product, bachai er kram, bad dewa', (
    tester,
  ) async {
    final api = await pumpHome(
      tester,
      homepage: {
        'featured_category_slugs': ['muche-gese'],
      },
    );
    await tap(tester, 'pick.$_cats.modhu');
    await tap(tester, 'pick.$_cats.chal');
    await tap(tester, 'pick.$_cats.muche-gese');
    await tap(tester, 'pick.$_prods.p2');
    await tap(tester, 'settings.save');
    expect(home(api)['featured_category_slugs'], ['modhu', 'chal']);
    expect(home(api)['featured_product_slugs'], ['p2']);
  });

  testWidgets('12 ta bachai hole baki bondho', (tester) async {
    await pumpHome(
      tester,
      homepage: {
        'featured_category_slugs': [for (var i = 0; i < 12; i++) 's$i'],
      },
    );
    FilterChip chip(String slug) => tester.widget(byKey('pick.$_cats.$slug'));
    expect(chip('chal').onSelected, isNull);
    expect(chip('s0').onSelected, isNotNull);
  });

  testWidgets('list load fail: abar cheshta', (tester) async {
    await pumpHome(
      tester,
      extra: {
        'GET /api/admin/categories': [
          err(500, 'internal'),
          json(200, [_option(1, 'chal')]),
        ],
      },
    );
    expect(find.text(bn.t('error.internal')), findsOneWidget);
    await tester.tap(
      find.descendant(
        of: find.byType(ErrorRetry),
        matching: find.byType(OutlinedButton),
      ),
    );
    await tester.pumpAndSettle();
    expect(byKey('pick.$_cats.chal'), findsOneWidget);
  });

  testWidgets('360px: overflow nai', (tester) async {
    await pumpHome(
      tester,
      homepage: {
        'banners': [banner(1)],
      },
      size: const Size(360, 800),
    );
    expect(tester.takeException(), isNull);
  });
}

import 'package:admin/app.dart';
import 'package:admin/core/auth/auth_bloc.dart';
import 'package:admin/core/l10n/locale_cubit.dart';
import 'package:admin/core/theme/theme_cubit.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:shared/shared.dart';

import '../helpers.dart';

Map<String, Object?> me({bool digits = true, Map<String, Object?>? theme}) => {
  'name': 'N',
  'email': 'n@example.com',
  'role': 'staff',
  'vendor_id': null,
  'shop': {
    'name': {'bn': 'সবুজ বাজার'},
    'theme': theme,
    'bangla_digits': digits,
  },
};

Map<String, Object?> shopThemeJson({
  String heading = 'Noto Serif Bengali',
  String body = 'Anek Bangla',
}) => {
  'colors': {...organicColors, 'primary': '#123456'},
  'fonts': {'heading': heading, 'body': body},
  'radius': 3,
};

Future<AuthBloc> login(Map<String, Object?> profile) async {
  final api = FakeApi({
    'GET /api/admin/me': [json(200, profile)],
    'POST /api/admin/auth/logout': [json(204, null)],
  });
  final auth = AuthBloc(AdminAuthRepository(api.client))..add(AuthStarted());
  await auth.stream.first;
  return auth;
}

void main() {
  test(
    'login er shop theme: rong, font, kona; font load; logout e preset',
    () async {
      final auth = await login(me(theme: shopThemeJson()));
      final loads = <List<String>>[];
      // app er moto: cubit toiri howar age-i session ache
      final cubit = ThemeCubit(
        auth: auth,
        loadFonts: (families) async => loads.add(families),
      );
      final t = cubit.state;
      expect(t.colorScheme.primary, const Color(0xFF123456));
      expect(t.textTheme.titleLarge!.fontFamily, 'NotoSerifBengali');
      expect(t.textTheme.bodyMedium!.fontFamily, 'AnekBangla');
      expect(
        t.cardTheme.shape,
        RoundedRectangleBorder(borderRadius: BorderRadius.circular(3)),
      );
      // shudhu shop er duita family (11.8 item 10)
      expect(loads, [
        ['Noto Serif Bengali', 'Anek Bangla'],
      ]);

      auth.add(LogoutRequested());
      await auth.stream.firstWhere((s) => s is Unauthenticated);
      await Future<void>.delayed(Duration.zero);
      expect(
        cubit.state.colorScheme.primary,
        ThemeCubit().state.colorScheme.primary,
      );
      expect(cubit.state.textTheme.bodyMedium!.fontFamily, 'NotoSans');
      await cubit.close();
      await auth.close();
    },
  );

  test('porer login e theme boshe; font load fail holeo theme thake', () async {
    final api = FakeApi({
      'GET /api/admin/me': [json(200, me(theme: shopThemeJson()))],
    });
    final auth = AuthBloc(AdminAuthRepository(api.client));
    final cubit = ThemeCubit(
      auth: auth,
      loadFonts: (_) async => throw FlutterError('font nai'),
    );
    expect(cubit.state.textTheme.bodyMedium!.fontFamily, 'NotoSans');
    auth.add(AuthStarted());
    await auth.stream.first;
    await Future<void>.delayed(Duration.zero);
    expect(cubit.state.colorScheme.primary, const Color(0xFF123456));
    await cubit.close();
    await auth.close();
  });

  for (final (name, theme) in <(String, Map<String, Object?>?)>[
    ('theme null', null),
    (
      'rong adhkhechra',
      {
        'colors': {'primary': '#123456'},
      },
    ),
    (
      // lekha ar pichoner rong ek: publish hoyeche, kintu admin screen pora jabe na
      'text = background',
      {
        'colors': {...organicColors, 'text': organicColors['background']},
      },
    ),
    (
      'bhul hex',
      {
        'colors': {...organicColors, 'primary': 'lal'},
      },
    ),
  ]) {
    test('$name: admin er preset, font load na', () async {
      final auth = await login(me(theme: theme));
      var loads = 0;
      final cubit = ThemeCubit(auth: auth, loadFonts: (_) async => loads++);
      expect(
        cubit.state.colorScheme.primary,
        ThemeCubit().state.colorScheme.primary,
      );
      expect(cubit.state.textTheme.bodyMedium!.fontFamily, 'NotoSans');
      expect(loads, 0);
      await cubit.close();
      await auth.close();
    });
  }

  for (final (digits, count) in [(true, '১২'), (false, '12')]) {
    testWidgets('app: shop er theme ar bangla_digits $digits', (tester) async {
      // pubspec er `fonts:` er font, tai test e asset load lage na
      final auth = await login(
        me(
          digits: digits,
          theme: shopThemeJson(
            heading: 'Noto Sans Bengali',
            body: 'Noto Sans Bengali',
          ),
        ),
      );
      late BuildContext page;
      await tester.pumpWidget(
        AdminApp(
          auth: auth,
          router: GoRouter(
            routes: [
              GoRoute(
                path: '/',
                builder: (_, _) => Builder(
                  builder: (context) {
                    page = context;
                    return Text(
                      '${context.count(12)}|${context.taka(1200)}|'
                      '${context.date(DateTime.utc(2026, 11, 17))}',
                    );
                  },
                ),
              ),
            ],
          ),
        ),
      );
      await tester.pumpAndSettle();
      final year = digits ? '২০২৬' : '2026';
      expect(find.textContaining('$count|৳$count'), findsOneWidget);
      expect(find.textContaining(year), findsOneWidget);
      expect(Theme.of(page).colorScheme.primary, const Color(0xFF123456));
    });
  }
}

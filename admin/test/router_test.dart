import 'dart:convert';

import 'package:admin/app.dart';
import 'package:admin/core/auth/auth_bloc.dart';
import 'package:admin/core/browser.dart';
import 'package:admin/core/locator.dart';
import 'package:admin/features/auth/pages/login_page.dart';
import 'package:admin/features/auth/pages/totp_page.dart';
import 'package:admin/features/dashboard/pages/dashboard_page.dart';
import 'package:admin/features/settings/pages/branding_page.dart';
import 'package:admin/features/settings/pages/language_page.dart';
import 'package:admin/features/settings/pages/theme_page.dart';
import 'package:admin/router.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared/shared.dart';

import 'features/settings/settings_fixture.dart';
import 'helpers.dart' show FakeApi, json;

StaffProfile profile(String role) => StaffProfile.fromJson({
  'name': 'N',
  'email': 'n@example.com',
  'role': role,
  'vendor_id': null,
});

void main() {
  group('authRedirect (11.3)', () {
    final owner = Authenticated(profile('owner'));
    final staff = Authenticated(profile('staff'));
    final setup = SetupRequired(SetupStep.password);
    final totp = TotpRequired('tt');
    final out = Unauthenticated();
    final lost = SessionCheckFailed(const ApiError(500, 'internal'));

    final cases = <(AuthState, String, String?)>[
      (out, '/', '/login'),
      (out, '/orders/5', '/login'),
      (out, '/login', null),
      (out, '/login/totp', '/login'),
      (out, '/login/setup', '/login'),
      (totp, '/login/totp', null),
      (totp, '/', '/login/totp'),
      (totp, '/login', '/login/totp'),
      (lost, '/', '/login/session'),
      (lost, '/login', '/login/session'),
      (lost, '/login/session', null),
      (out, '/login/session', '/login'),
      (owner, '/login/session', '/'),
      (setup, '/login/setup', null),
      (setup, '/', '/login/setup'),
      (setup, '/login', '/login/setup'),
      (owner, '/login', '/'),
      (owner, '/login/setup', '/'),
      (owner, '/', null),
      (owner, '/coupons', null),
      (staff, '/coupons', '/'), // role nai → dashboard (11.2)
      (owner, '/reviews', null),
      (staff, '/reviews', '/'),
      (staff, '/orders', null),
      (owner, '/nai', '/'),
      (owner, '/settings/language', null),
      (staff, '/settings/branding', '/'), // 11.2: store settings owner/admin
      (staff, '/settings', '/'),
    ];
    for (final (s, loc, want) in cases) {
      test('${s.runtimeType} $loc → $want', () {
        expect(authRedirect(s, loc), want);
      });
    }
  });

  testWidgets('AuthBloc bodlale router nijei redirect kore', (tester) async {
    final client = MockClient((req) async {
      final body = switch (req.url.path) {
        '/api/admin/auth/login' => {'totp_required': true, 'temp_token': 'tt'},
        '/api/admin/auth/totp' => {'setup_required': false},
        '/api/admin/me' => {
          'name': 'N',
          'email': 'n@example.com',
          'role': 'owner',
          'vendor_id': null,
        },
        _ => null,
      };
      return http.Response(jsonEncode(body ?? {}), body == null ? 404 : 200);
    });
    final api = ApiClient(Uri.parse('https://api.test'), client);
    // dashboard er cubit getIt theke (di.dart er registerServices er moto)
    getIt
      ..registerSingleton(AdminOrderRepository(api))
      ..registerSingleton(DashboardRepository(api))
      ..registerSingleton(
        Browser(openTab: (_) {}, open: (_) {}, pickFile: () async => null),
      );
    addTearDown(getIt.reset);
    final auth = AuthBloc(AdminAuthRepository(api));
    final router = buildRouter(auth);
    await tester.pumpWidget(AdminApp(auth: auth, router: router));
    await tester.pumpAndSettle();
    expect(find.byType(LoginPage), findsOneWidget);

    auth.add(LoginSubmitted('s', 'e@x.com', 'pw'));
    await tester.pumpAndSettle();
    expect(find.byType(TotpPage), findsOneWidget);

    auth.add(MfaSubmitted('123456'));
    await tester.pumpAndSettle();
    expect(find.byType(DashboardPage), findsOneWidget);
    expect(router.state.matchedLocation, '/');
  });

  testWidgets('settings: ek cubit, tab bodlale save na kora lekha thake', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1280, 900);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final api = FakeApi({
      'GET /api/admin/me': [
        json(200, {
          'name': 'N',
          'email': 'n@example.com',
          'role': 'owner',
          'vendor_id': null,
        }),
      ],
      'GET /api/admin/settings': [json(200, settingsJson())],
    });
    getIt
      ..registerSingleton(DashboardRepository(api.client))
      ..registerSingleton(api.settings)
      ..registerSingleton(api.uploads)
      ..registerSingleton(
        Browser(openTab: (_) {}, open: (_) {}, pickFile: () async => null),
      );
    addTearDown(getIt.reset);
    final auth = AuthBloc(AdminAuthRepository(api.client))..add(AuthStarted());
    await auth.stream.first;
    final router = buildRouter(auth);
    await tester.pumpWidget(AdminApp(auth: auth, router: router));
    await tester.pumpAndSettle();

    router.go('/settings');
    await tester.pumpAndSettle();
    expect(router.state.matchedLocation, '/settings/branding');
    expect(find.byType(BrandingPage), findsOneWidget);
    await tester.enterText(
      find.byKey(const Key('settings.branding.name.en')),
      'Unsaved',
    );
    await tester.pump();

    await tester.tap(find.byKey(const Key('settings.tab.language')));
    await tester.pumpAndSettle();
    expect(router.state.matchedLocation, '/settings/language');
    expect(find.byType(LanguagePage), findsOneWidget);
    await tester.tap(find.byKey(const Key('settings.tab.theme')));
    await tester.pumpAndSettle();
    expect(router.state.matchedLocation, '/settings/theme');
    expect(find.byType(ThemePage), findsOneWidget);
    await tester.tap(find.byKey(const Key('settings.tab.branding')));
    await tester.pumpAndSettle();
    expect(find.text('Unsaved'), findsOneWidget);
    expect(
      api.calls.where((c) => c == 'GET /api/admin/settings'),
      hasLength(1),
    );
  });

  testWidgets(
    'settings: translation er save na kora lekha tab bodlaleo thake',
    (tester) async {
      tester.view.physicalSize = const Size(1280, 900);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final api = FakeApi({
        'GET /api/admin/me': [
          json(200, {
            'name': 'N',
            'email': 'n@example.com',
            'role': 'owner',
            'vendor_id': null,
          }),
        ],
        'GET /api/admin/settings': [json(200, settingsJson())],
        'GET /api/admin/translations': [
          json(200, {
            'overrides': <String, String>{},
            'sms_defaults': <String, String>{},
          }),
        ],
      });
      getIt
        ..registerSingleton(DashboardRepository(api.client))
        ..registerSingleton(api.settings)
        ..registerSingleton(api.uploads)
        ..registerSingleton(AdminTranslationRepository(api.client))
        ..registerSingleton(
          Browser(openTab: (_) {}, open: (_) {}, pickFile: () async => null),
        );
      addTearDown(getIt.reset);
      final auth = AuthBloc(AdminAuthRepository(api.client))
        ..add(AuthStarted());
      await auth.stream.first;
      final router = buildRouter(auth);
      await tester.pumpWidget(AdminApp(auth: auth, router: router));
      await tester.pumpAndSettle();
      Iterable<String> loads() =>
          api.calls.where((c) => c.contains('/api/admin/translations'));

      router.go('/settings/branding');
      await tester.pumpAndSettle();
      expect(loads(), isEmpty); // tab na khulle ane na

      await tester.tap(find.byKey(const Key('settings.tab.translations')));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.byKey(const Key('translations.search')),
        'cart.add',
      );
      await tester.pumpAndSettle();
      await tester.enterText(
        find.byKey(const Key('translation.bn.cart.add')),
        'Unsaved',
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(const Key('settings.tab.branding')));
      await tester.pumpAndSettle();
      expect(find.byType(BrandingPage), findsOneWidget);
      await tester.tap(find.byKey(const Key('settings.tab.translations')));
      await tester.pumpAndSettle();
      expect(find.text('Unsaved'), findsOneWidget);
      expect(find.text('cart.add'), findsWidgets); // search o
      expect(loads(), hasLength(2)); // bn ar en, ekbar
    },
  );
}

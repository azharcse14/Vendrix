import 'dart:io';

import 'package:admin/core/l10n/en.dart' as admin_en;
import 'package:admin/features/settings/bloc/credentials_cubit.dart';
import 'package:admin/features/settings/pages/credentials_page.dart';
import 'package:admin/features/settings/widgets/settings_shell.dart';
import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:shared/shared.dart';

import '../../helpers.dart';

const _list = 'GET /api/admin/credentials';
const _put = 'PUT /api/admin/credentials/sslcommerz';
const _secret = '{"api_key":"s3cr3t"}';

final en = Translator(
  'en',
  defaults: {
    'bn': defaultMessages['bn']!,
    'en': {...defaultMessages['en']!, ...admin_en.messages},
  },
);

Map<String, Object?> items([List<String> providers = const []]) => {
  'items': [
    for (final p in providers)
      {'provider': p, 'updated_at': '2026-11-17T04:00:00Z'},
  ],
};

Future<FakeApi> pump(
  WidgetTester tester, {
  Map<String, List<http.Response>>? routes,
}) async {
  final api = FakeApi(
    routes ??
        {
          _list: [json(200, items())],
        },
  );
  await pumpPage(
    tester,
    BlocProvider(
      create: (_) =>
          CredentialsCubit(AdminCredentialRepository(api.client))..load(),
      child: const CredentialsPage(),
    ),
    locale: 'en',
  );
  return api;
}

Future<void> submit(WidgetTester tester, String secret) async {
  await tester.enterText(find.byKey(const Key('credentials.secret')), secret);
  await tester.tap(find.byKey(const Key('credentials.submit')));
  await tester.pumpAndSettle();
}

String secretText(WidgetTester tester) => tester
    .widget<EditableText>(
      find.descendant(
        of: find.byKey(const Key('credentials.secret')),
        matching: find.byType(EditableText),
      ),
    )
    .controller
    .text;

void main() {
  test('provider er list backend er providers er hubohu', () {
    // hate milate hoy na: Go er list er sathe ek-i kram
    final go = File('../backend/internal/shop/credentials.go')
        .readAsStringSync();
    final list = RegExp(r'var providers = \[\]string\{([^}]*)\}')
        .firstMatch(go)!;
    expect(credentialProviders, [
      for (final m in RegExp(r'"(\w+)"').allMatches(list[1]!)) m[1],
    ]);
  });

  testWidgets('list e provider ar updated_at', (tester) async {
    await pump(
      tester,
      routes: {
        _list: [
          json(200, items(['sms'])),
        ],
      },
    );
    expect(find.byKey(const Key('credentials.item.sms')), findsOneWidget);
    expect(
      find.descendant(
        of: find.byKey(const Key('credentials.item.sms')),
        matching: find.textContaining('2026'),
      ),
      findsOneWidget,
    );
  });

  testWidgets('kichu set na thakle lekha; load bhul hole abar cheshta', (
    tester,
  ) async {
    await pump(
      tester,
      routes: {
        _list: [err(500, 'internal'), json(200, items())],
      },
    );
    await tester.tap(find.text(en.t('admin.retry')));
    await tester.pumpAndSettle();
    expect(find.text(en.t('admin.credentials.none')), findsOneWidget);
  });

  testWidgets('submit: object body PUT, lekha muche, list abar', (
    tester,
  ) async {
    final api = await pump(
      tester,
      routes: {
        _list: [
          json(200, items()),
          json(200, items(['sslcommerz'])),
        ],
        _put: [json(204, null)],
      },
    );
    final field = tester.widget<TextField>(
      find.byKey(const Key('credentials.secret')),
    );
    // spellcheck ba suggestion e secret jabe na
    expect(field.autocorrect, isFalse);
    expect(field.enableSuggestions, isFalse);

    await submit(tester, _secret);
    expect(api.bodies[_put], {'api_key': 's3cr3t'});
    expect(secretText(tester), '');
    expect(find.textContaining('s3cr3t'), findsNothing);
    expect(find.text(en.t('admin.credentials.saved')), findsOneWidget);
    expect(
      find.byKey(const Key('credentials.item.sslcommerz')),
      findsOneWidget,
    );
  });

  testWidgets('submit er por Ctrl+Z e secret ferot ase na', (tester) async {
    await pump(
      tester,
      routes: {
        _list: [
          json(200, items()),
          json(200, items(['sslcommerz'])),
        ],
        _put: [json(204, null)],
      },
    );
    await tester.enterText(
      find.byKey(const Key('credentials.secret')),
      _secret,
    );
    // undo history throttle kore (500ms), tai asol lekhar moto shomoy dai
    await tester.pump(const Duration(seconds: 1));
    await tester.tap(find.byKey(const Key('credentials.submit')));
    await tester.pumpAndSettle(const Duration(seconds: 1));
    // Ctrl+Z er Intent; focus tap er upor nirbhor na kore sora-shori
    final editable = find.descendant(
      of: find.byKey(const Key('credentials.secret')),
      matching: find.byType(EditableText),
    );
    Actions.invoke(
      tester.element(
        find.descendant(of: editable, matching: find.byType(Scrollable)).first,
      ),
      const UndoTextIntent(SelectionChangedCause.keyboard),
    );
    await tester.pumpAndSettle();
    expect(secretText(tester), '');
  });

  testWidgets('set kora provider e overwrite: confirm, na bolle PUT nai', (
    tester,
  ) async {
    final api = await pump(
      tester,
      routes: {
        _list: [
          json(200, items(['sslcommerz'])),
          json(200, items(['sslcommerz'])),
        ],
        _put: [json(204, null)],
      },
    );
    await submit(tester, _secret);
    expect(
      find.text(en.t('admin.credentials.overwrite_confirm')),
      findsOneWidget,
    );
    await tester.tap(find.text(en.t('admin.close')).last);
    await tester.pumpAndSettle();
    expect(api.calls, [_list]);
    expect(secretText(tester), _secret);

    await tester.tap(find.byKey(const Key('credentials.submit')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('confirm.ok')));
    await tester.pumpAndSettle();
    expect(api.bodies[_put], {'api_key': 's3cr3t'});
    expect(secretText(tester), '');
  });

  testWidgets('onno provider bachai', (tester) async {
    final api = await pump(
      tester,
      routes: {
        _list: [json(200, items())],
        'PUT /api/admin/credentials/sms': [json(204, null)],
      },
    );
    await tester.tap(find.byKey(const Key('credentials.provider')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('sms').last);
    await tester.pumpAndSettle();
    await submit(tester, _secret);
    expect(api.calls, contains('PUT /api/admin/credentials/sms'));
  });

  testWidgets('JSON object na ba khali: pathay na, lekha thake', (
    tester,
  ) async {
    final api = await pump(tester);
    for (final bad in ['', 'abc', '[1]', '"x"', '{}']) {
      await submit(tester, bad);
      expect(secretText(tester), bad);
      expect(find.text(en.t('admin.credentials.not_object')), findsOneWidget);
    }
    expect(api.calls, [_list]);
  });

  for (final (name, response, key) in [
    ('413', err(413, 'validation_failed'), 'admin.credentials.too_large'),
    (
      '400',
      err(400, 'validation_failed', {'secret': 'invalid'}),
      'admin.credentials.not_object',
    ),
    ('404', err(404, 'not_found'), 'error.not_found'),
  ]) {
    testWidgets('$name: bhul dekhay, secret tobu muche', (tester) async {
      await pump(
        tester,
        routes: {
          _list: [json(200, items())],
          _put: [response],
        },
      );
      await submit(tester, _secret);
      expect(find.text(en.t(key)), findsOneWidget);
      expect(secretText(tester), '');
      expect(find.textContaining('s3cr3t'), findsNothing);
    });
  }

  // 11.5: tab shoho, shob provider ar lomba bhul phone e dhore
  for (final l in ['bn', 'en']) {
    testWidgets('credential page 360px $l: overflow nai', (tester) async {
      final api = FakeApi({
        _list: [json(200, items(credentialProviders))],
        _put: [err(413, 'validation_failed')],
      });
      await pumpPage(
        tester,
        SettingsShell(
          location: '/settings/credentials',
          child: BlocProvider(
            create: (_) =>
                CredentialsCubit(AdminCredentialRepository(api.client))..load(),
            child: const CredentialsPage(),
          ),
        ),
        size: const Size(360, 640),
        locale: l,
      );
      expect(tester.takeException(), isNull);
      // tab er niche jayga kom: lazy list e scroll kore ante hoy
      Future<void> reach(String key) async {
        await tester.scrollUntilVisible(
          find.byKey(Key(key)),
          100,
          scrollable: find
              .descendant(
                of: find.byType(ListView),
                matching: find.byType(Scrollable),
              )
              .first,
        );
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
      }

      await reach('credentials.secret');
      await tester.enterText(
        find.byKey(const Key('credentials.secret')),
        '{"api_key":"${'x' * 200}"}',
      );
      await tester.pumpAndSettle();
      await reach('credentials.submit');
      await tester.tap(find.byKey(const Key('credentials.submit')));
      await tester.pumpAndSettle();
      // sslcommerz age thekei set: overwrite confirm
      await tester.tap(find.byKey(const Key('confirm.ok')));
      await tester.pumpAndSettle();
      expect(api.calls, contains(_put));
      expect(tester.takeException(), isNull);
      await reach('credentials.item.${credentialProviders.last}');
    });
  }

  for (final (role, shown) in [('owner', true), ('admin', false)]) {
    testWidgets('credential tab: $role', (tester) async {
      await pumpPage(
        tester,
        const SettingsShell(location: '/settings/branding', child: SizedBox()),
        role: role,
      );
      expect(
        find.byKey(const Key('settings.tab.credentials')),
        shown ? findsOneWidget : findsNothing,
      );
      expect(find.byKey(const Key('settings.tab.theme')), findsOneWidget);
    });
  }
}

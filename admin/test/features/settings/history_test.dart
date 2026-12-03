import 'package:admin/core/l10n/bn.dart';
import 'package:admin/features/settings/pages/checkout_page.dart';
import 'package:admin/features/settings/pages/features_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared/shared.dart' show Translator, defaultMessages;

import '../../helpers.dart';
import 'settings_fixture.dart';
import 'settings_test.dart' show byKey, pump, sent, tap, text, type;

const _get = 'GET /api/admin/settings';
const _put = 'PUT /api/admin/settings/draft';
const _history = 'GET /api/admin/settings/history';
const _rollback = 'POST /api/admin/settings/rollback';

final _items = {
  'items': [
    {'version': 2, 'created_at': '2026-11-28T10:00:00Z', 'staff_name': 'রহিম'},
    {'version': 1, 'created_at': '2026-11-27T10:00:00Z', 'staff_name': null},
  ],
};

// admin.* lekha admin er map e, shared e na
final bn = Translator('bn', defaults: {'bn': messages, 'en': messages});

Map<String, dynamic> _draft() => settingsDraft()
  ..['features'] = ['unit_pricing', 'certification']
  ..['checkout'] = <String, dynamic>{
    'payment_methods': ['cod'],
    'otp_mode': 'risky',
    'cod_confirmation': 'risky',
    'risk': <String, dynamic>{'cod_amount_over': 500050},
  };

void main() {
  testWidgets('history list; confirm e "draft muche jabe"; na bolle call nai', (
    tester,
  ) async {
    final api = await pump(
      tester,
      extra: {
        _history: [json(200, _items)],
      },
    );
    await tester.pumpAndSettle();
    await tap(tester, 'settings.history');
    expect(find.textContaining('রহিম'), findsOneWidget);
    // row = je version bodle gelo; "bodlano hoyeche" na thakle publish korar tarikh mone hoy
    expect(
      find.textContaining(bn.t('admin.settings.replaced', {'at': ''})),
      findsNWidgets(2),
    );
    expect(byKey('history.rollback.1'), findsOneWidget);
    await tap(tester, 'history.rollback.2');
    expect(find.text(bn.t('admin.settings.rollback_confirm')), findsOneWidget);
    expect(
      bn.t('admin.settings.rollback_confirm'),
      contains('ড্রাফট মুছে যাবে'),
    );
    await tester.tap(find.text(bn.t('admin.close')).last);
    await tester.pumpAndSettle();
    expect(api.bodies[_rollback], isNull);
  });

  testWidgets('rollback {version, updated_at}, tarpor notun draft load', (
    tester,
  ) async {
    final old = settingsDraft();
    (old['branding'] as Map)['name'] = {'bn': 'পুরোনো', 'en': 'Old'};
    final api = await pump(
      tester,
      extra: {
        _get: [
          json(200, settingsJson()),
          json(200, {
            ...settingsJson(draft: old, updatedAt: 'u2'),
            'version': 4,
          }),
        ],
        _history: [json(200, _items)],
        _rollback: [
          json(200, {'version': 4, 'updated_at': 'u2'}),
        ],
      },
    );
    await tester.pumpAndSettle();
    await type(tester, 'branding.name.bn', 'save na kora');
    await tap(tester, 'settings.history');
    await tap(tester, 'history.rollback.2');
    await tap(tester, 'confirm.ok');
    expect(api.bodies[_rollback], {'version': 2, 'updated_at': 'u1'});
    expect(text(tester, 'branding.name.bn'), 'পুরোনো');
    expect(
      find.text(bn.t('admin.settings.rolled_back', {'n': '৪'})),
      findsOneWidget,
    );
  });

  testWidgets('rollback 409: reload button, lekha thake', (tester) async {
    await pump(
      tester,
      extra: {
        _history: [json(200, _items)],
        _rollback: [err(409, 'settings_conflict')],
      },
    );
    await tester.pumpAndSettle();
    await tap(tester, 'settings.history');
    await tap(tester, 'history.rollback.1');
    await tap(tester, 'confirm.ok');
    expect(byKey('settings.reload'), findsOneWidget);
  });

  testWidgets('rollback er field error ekhonkar draft e boshe na', (
    tester,
  ) async {
    await pump(
      tester,
      extra: {
        _history: [json(200, _items)],
        _rollback: [
          err(400, 'validation_failed', {'branding.name.bn': 'required'}),
        ],
      },
    );
    await tester.pumpAndSettle();
    await tap(tester, 'settings.history');
    await tap(tester, 'history.rollback.1');
    await tap(tester, 'confirm.ok');
    expect(
      find.text(defaultMessages['bn']!['error.validation_failed']!),
      findsOneWidget,
    );
    // purono version er bhul, ekhonkar draft er field na
    expect(find.text(bn.t('admin.field.required')), findsNothing);
    expect(
      find.textContaining(bn.t('admin.settings.tab.branding')),
      findsNothing,
    );
  });

  testWidgets('history load er bhul: abar cheshta', (tester) async {
    await pump(
      tester,
      extra: {
        _history: [err(500, 'internal'), json(200, _items)],
      },
    );
    await tester.pumpAndSettle();
    await tap(tester, 'settings.history');
    expect(byKey('history.rollback.1'), findsNothing);
    await tester.tap(find.text(bn.t('admin.retry')));
    await tester.pumpAndSettle();
    expect(byKey('history.rollback.1'), findsOneWidget);
  });

  testWidgets('checkout: taka poisha hoye jay; bhul lekha server e jay', (
    tester,
  ) async {
    final draft = _draft();
    final api = await pump(
      tester,
      page: const CheckoutPage(),
      extra: {
        _get: [json(200, settingsJson(draft: draft))],
        _put: [json(200, saved(draft, 'u2')), json(200, saved(draft, 'u3'))],
      },
    );
    await tester.pumpAndSettle();
    expect(text(tester, 'checkout.risk.cod_amount_over'), '5000.50');
    await type(tester, 'checkout.risk.cod_amount_over', '১২০.৫');
    await type(tester, 'checkout.risk.new_phone_amount_over', '12.345');
    await type(tester, 'checkout.sms_daily_cap', '200');
    await type(tester, 'checkout.return_window_days', '');
    expect(find.text(bn.t('admin.taka_invalid')), findsOneWidget);
    await tap(tester, 'settings.save');
    final c = sent(api)['checkout'] as Map;
    expect(c['risk'], {
      'cod_amount_over': 12050,
      'new_phone_amount_over': '12.345',
    });
    expect(c['sms_daily_cap'], 200);
    expect(c['return_window_days'], isNull);
    expect(c['payment_methods'], ['cod']);
  });

  testWidgets('checkout: OTP mode bachai', (tester) async {
    final draft = _draft();
    final api = await pump(
      tester,
      page: const CheckoutPage(),
      extra: {
        _get: [json(200, settingsJson(draft: draft))],
        _put: [json(200, saved(draft, 'u2'))],
      },
    );
    await tester.pumpAndSettle();
    await tap(tester, 'settings.checkout.otp_mode');
    await tester.tap(find.text(bn.t('admin.checkout.otp.all')).last);
    await tester.pumpAndSettle();
    await tap(tester, 'settings.save');
    expect((sent(api)['checkout'] as Map)['otp_mode'], 'all');
  });

  testWidgets('feature: shudhu duita toggle, baki flag thake', (tester) async {
    final draft = _draft();
    final api = await pump(
      tester,
      page: const FeaturesPage(),
      extra: {
        _get: [json(200, settingsJson(draft: draft))],
        _put: [json(200, saved(draft, 'u2'))],
      },
    );
    await tester.pumpAndSettle();
    expect(find.byType(SwitchListTile), findsNWidgets(2));
    await tap(tester, 'settings.features.batch_expiry');
    await tap(tester, 'settings.features.certification');
    await tap(tester, 'settings.save');
    expect(sent(api)['features'], ['unit_pricing', 'batch_expiry']);
  });
}

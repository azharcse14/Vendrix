import 'package:admin/app.dart';
import 'package:admin/core/auth/auth_bloc.dart';
import 'package:admin/features/auth/pages/login_page.dart';
import 'package:admin/features/auth/pages/session_page.dart';
import 'package:admin/features/auth/pages/setup_page.dart';
import 'package:admin/router.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared/shared.dart';

import '../../helpers.dart';

class _Auth extends AuthBloc {
  _Auth(FakeApi api, AuthState s) : super(AdminAuthRepository(api.client)) {
    emit(s);
  }
}

void main() {
  final states = {
    for (final step in SetupStep.values)
      step: SetupRequired(step, secret: 'S', recoveryCodes: const ['AAAAA']),
  };

  for (final MapEntry(key: step, value: state) in states.entries) {
    testWidgets('setup ${step.name}: logout button → login', (tester) async {
      final api = FakeApi({
        'POST /api/admin/auth/logout': [json(204, null)],
      });
      final auth = _Auth(api, state);
      await tester.pumpWidget(AdminApp(auth: auth, router: buildRouter(auth)));
      await tester.pumpAndSettle();
      expect(find.byType(SetupPage), findsOneWidget);
      final logout = find.byKey(const Key('auth.logout'));
      await tester.ensureVisible(logout);
      await tester.tap(logout);
      await tester.pumpAndSettle();
      expect(api.calls, ['POST /api/admin/auth/logout']);
      expect(find.byType(LoginPage), findsOneWidget);
    });

    testWidgets('setup ${step.name}: logout fail hole page e bhul', (
      tester,
    ) async {
      final api = FakeApi({
        'POST /api/admin/auth/logout': [err(500, 'internal')],
      });
      final auth = _Auth(api, state);
      await tester.pumpWidget(AdminApp(auth: auth, router: buildRouter(auth)));
      await tester.pumpAndSettle();
      final logout = find.byKey(const Key('auth.logout'));
      await tester.ensureVisible(logout);
      await tester.tap(logout);
      await tester.pumpAndSettle();
      expect(find.byType(SetupPage), findsOneWidget);
      final text = const Translator('bn').t('error.internal');
      expect(find.text(text), findsOneWidget);
    });
  }

  testWidgets('session check fail: retry ar logout button', (tester) async {
    final api = FakeApi({
      'GET /api/admin/me': [err(403, 'setup_required')],
      'POST /api/admin/auth/totp/setup': [err(403, 'password_change_required')],
      'POST /api/admin/auth/logout': [json(204, null)],
    });
    final lost = SessionCheckFailed(const ApiError(500, 'internal'));
    final auth = _Auth(api, lost);
    await tester.pumpWidget(AdminApp(auth: auth, router: buildRouter(auth)));
    await tester.pumpAndSettle();
    expect(find.byType(SessionPage), findsOneWidget);
    expect(
      find.text(const Translator('bn').t('error.internal')),
      findsOneWidget,
    );
    expect(find.byKey(const Key('auth.logout')), findsOneWidget);
    await tester.tap(find.byType(FilledButton)); // retry
    await tester.pumpAndSettle();
    expect(find.byType(SetupPage), findsOneWidget);

    auth.add(LogoutRequested());
    await tester.pumpAndSettle();
    expect(find.byType(LoginPage), findsOneWidget);
  });
}

import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../../core/auth/auth_bloc.dart';
import '../../../core/l10n/locale_cubit.dart';
import '../widgets/auth_card.dart';

/// `/login/session`: session ache kina jana jay ni; abar cheshta ba logout (12.2 Login 5).
class SessionPage extends StatelessWidget {
  const SessionPage({super.key});

  @override
  Widget build(BuildContext context) {
    final s = context.watch<AuthBloc>().state;
    return AuthCard(
      title: context.t('admin.session.title'),
      hint: context.t('admin.session.hint'),
      error: s is SessionCheckFailed ? s.error : null,
      submitLabel: context.t('admin.retry'),
      onSubmit: () => context.read<AuthBloc>().add(AuthStarted()),
      fields: const [],
      actions: [logoutButton(context)],
    );
  }
}

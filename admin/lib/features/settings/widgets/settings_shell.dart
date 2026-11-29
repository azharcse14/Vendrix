import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../../core/auth/auth_bloc.dart';
import '../../../core/l10n/locale_cubit.dart';
import '../../../core/permissions.dart';

/// Settings er tab er route, kram e; lekha `admin.settings.tab.<naam>`.
const settingsRoutes = [
  '/settings/branding',
  '/settings/theme',
  '/settings/language',
  '/settings/checkout',
  '/settings/features',
  '/settings/homepage',
  '/settings/policies',
  '/settings/translations',
  '/settings/credentials',
];

/// `/settings/*` er gora: upore tab, niche page (draft er cubit router e, shob tab er jonno ek).
class SettingsShell extends StatelessWidget {
  final String location;
  final Widget child;
  const SettingsShell({super.key, required this.location, required this.child});

  @override
  Widget build(BuildContext context) {
    final auth = context.watch<AuthBloc>().state;
    return Material(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
            child: Wrap(
              spacing: 8,
              runSpacing: 4,
              children: [
                // credential shudhu owner (11.2)
                for (final r in settingsRoutes.where(
                  (r) => auth is Authenticated && auth.staff.canOpen(r),
                ))
                  ChoiceChip(
                    key: Key('settings.tab.${r.split('/').last}'),
                    label: Text(
                      context.t('admin.settings.tab.${r.split('/').last}'),
                    ),
                    selected: location == r,
                    onSelected: (_) => context.go(r),
                  ),
              ],
            ),
          ),
          Expanded(child: child),
        ],
      ),
    );
  }
}

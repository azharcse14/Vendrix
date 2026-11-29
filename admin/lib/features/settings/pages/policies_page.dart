import 'package:flutter/material.dart';

import '../../../core/l10n/locale_cubit.dart';
import '../bloc/settings_cubit.dart';
import '../widgets/settings_fields.dart';
import '../widgets/settings_view.dart';

const _kinds = ['terms', 'return', 'refund', 'delivery', 'privacy'];
const _maxRunes = 20000; // server o rune gone (9.2)

/// `/settings/policies` (9.2 `policies`, 11.8 item 12): website er policy page er plain text.
class PoliciesPage extends StatelessWidget {
  const PoliciesPage({super.key});

  String? _check(BuildContext context, SettingsReady s, String path, String l) {
    final value = s.draft.value(path) as String? ?? '';
    if (l == 'bn' && value.isEmpty) return context.t('admin.field.required');
    if (value.runes.length > _maxRunes) {
      return context.t('admin.field.too_long');
    }
    return null;
  }

  @override
  Widget build(BuildContext context) => SettingsView(
    fields: (context, s) => [
      for (final kind in _kinds) ...[
        SettingsHeading('admin.policy.$kind'),
        for (final l in const ['bn', 'en'])
          SettingsText(
            s,
            'policies.$kind.$l',
            'admin.policy.$kind',
            locale: l,
            maxLines: 10,
            error: _check(context, s, 'policies.$kind.$l', l),
          ),
      ],
    ],
  );
}

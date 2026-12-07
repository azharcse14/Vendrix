import 'package:flutter/material.dart';

import '../../../core/l10n/locale_cubit.dart';
import '../bloc/settings_cubit.dart';
import '../widgets/settings_fields.dart';
import '../widgets/settings_view.dart';

const _kinds = ['terms', 'return', 'refund', 'delivery', 'privacy', 'faq'];
const _maxRunes = 20000; // server o rune gone (9.2)

/// `/settings/policies` (9.2 `policies`, 11.8 item 12): website er policy ar FAQ page er plain text.
class PoliciesPage extends StatelessWidget {
  const PoliciesPage({super.key});

  String? _check(BuildContext context, SettingsReady s, String kind, String l) {
    final value = s.draft.value('policies.$kind.$l') as String? ?? '';
    // FAQ khali thakte pare (9.2).
    if (l == 'bn' && kind != 'faq' && value.isEmpty) {
      return context.t('admin.field.required');
    }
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
            error: _check(context, s, kind, l),
          ),
      ],
    ],
  );
}

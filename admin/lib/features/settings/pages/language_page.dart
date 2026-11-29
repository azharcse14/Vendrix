import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../../core/l10n/locale_cubit.dart';
import '../bloc/settings_cubit.dart';
import '../widgets/settings_fields.dart';
import '../widgets/settings_view.dart';

/// `/settings/language` (9.2 `locales`, 11.8 item 12): website er bhasha; `bn` shob shomoy chalu.
class LanguagePage extends StatelessWidget {
  const LanguagePage({super.key});

  @override
  Widget build(BuildContext context) => SettingsView(
    fields: (context, s) {
      final c = context.read<SettingsCubit>();
      final enabled = s.draft.enabledLocales;
      return [
        SwitchListTile(
          key: const Key('settings.locales.bn'),
          contentPadding: EdgeInsets.zero,
          title: Text(context.t('admin.locale.bn')),
          subtitle: Text(context.t('admin.settings.bn_required')),
          value: true,
          onChanged: null,
        ),
        SwitchListTile(
          key: const Key('settings.locales.en'),
          contentPadding: EdgeInsets.zero,
          title: Text(context.t('admin.locale.en')),
          value: enabled.contains('en'),
          onChanged: (on) {
            c.set('locales.enabled', ['bn', if (on) 'en']);
            // default enabled er moddhe thakte hobe (9.2 item 3)
            if (!on) c.set('locales.default', 'bn');
          },
        ),
        const SettingsHeading('admin.settings.default_locale'),
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: SegmentedButton<String>(
            key: const Key('settings.locales.default'),
            segments: [
              for (final l in enabled)
                ButtonSegment(
                  value: l,
                  label: Text(context.t('admin.locale.$l')),
                ),
            ],
            selected: {s.draft.defaultLocale},
            onSelectionChanged: (v) => c.set('locales.default', v.first),
          ),
        ),
        SwitchListTile(
          key: const Key('settings.locales.bangla_digits'),
          contentPadding: EdgeInsets.zero,
          title: Text(context.t('admin.settings.bangla_digits')),
          value: s.draft.banglaDigits,
          onChanged: (v) => c.set('locales.bangla_digits', v),
        ),
      ];
    },
  );
}

import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../../core/l10n/locale_cubit.dart';
import '../bloc/settings_cubit.dart';
import '../widgets/settings_view.dart';

/// `/settings/features` (11.8 item 6): shudhu je flag er code ache; baki flag draft e jemon ache temon thake.
class FeaturesPage extends StatelessWidget {
  const FeaturesPage({super.key});

  @override
  Widget build(BuildContext context) => SettingsView(
    fields: (context, s) {
      final on = s.draft.features;
      return [
        for (final f in const ['batch_expiry', 'certification'])
          SwitchListTile(
            key: Key('settings.features.$f'),
            contentPadding: EdgeInsets.zero,
            title: Text(context.t('admin.features.$f')),
            subtitle: Text(context.t('admin.features.$f.hint')),
            value: on.contains(f),
            onChanged: (v) => context.read<SettingsCubit>().set('features', [
              ...on.where((x) => x != f),
              if (v) f,
            ]),
          ),
      ];
    },
  );
}

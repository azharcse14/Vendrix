import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../../core/l10n/locale_cubit.dart';
import '../bloc/settings_cubit.dart';
import '../widgets/settings_fields.dart';
import '../widgets/settings_view.dart';

/// `/settings/branding` (9.2 `branding`, `seo`; 11.8 item 12).
class BrandingPage extends StatelessWidget {
  const BrandingPage({super.key});

  @override
  Widget build(BuildContext context) => SettingsView(
    fields: (context, s) {
      Widget one(String path, String label) => SettingsText(s, path, label);
      List<Widget> both(String path, String label, {int maxLines = 1}) => [
        for (final l in const ['bn', 'en'])
          SettingsText(s, '$path.$l', label, locale: l, maxLines: maxLines),
      ];
      return [
        ...both('branding.name', 'admin.settings.name'),
        ...both('branding.tagline', 'admin.settings.tagline'),
        ImageKeyField(s, 'branding.logo_key', 'admin.settings.logo'),
        ImageKeyField(s, 'branding.favicon_key', 'admin.settings.favicon'),
        const SettingsHeading('admin.settings.contact'),
        one('branding.phone', 'admin.settings.phone'),
        one('branding.whatsapp', 'admin.settings.whatsapp'),
        one('branding.email', 'admin.login.email'),
        ...both('branding.address', 'admin.settings.address', maxLines: 3),
        one('branding.dbid_number', 'admin.settings.dbid'),
        one('branding.bfsa_number', 'admin.settings.bfsa'),
        const SettingsHeading('admin.settings.social'),
        one('branding.social.facebook', 'admin.settings.facebook'),
        one('branding.social.instagram', 'admin.settings.instagram'),
        const SettingsHeading('admin.settings.seo'),
        ...both('seo.title', 'admin.settings.seo_title'),
        ...both(
          'seo.description',
          'admin.settings.seo_description',
          maxLines: 3,
        ),
        ImageKeyField(s, 'seo.og_image_key', 'admin.settings.og_image'),
        SwitchListTile(
          key: const Key('settings.seo.noindex'),
          contentPadding: EdgeInsets.zero,
          title: Text(context.t('admin.settings.noindex')),
          subtitle: Text(context.t('admin.settings.noindex_hint')),
          value: s.draft.noindex,
          onChanged: (v) => context.read<SettingsCubit>().set('seo.noindex', v),
        ),
      ];
    },
  );
}

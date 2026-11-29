import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:shared/shared.dart';

import '../../../core/l10n/bn.dart' as admin_bn;
import '../../../core/l10n/locale_cubit.dart';
import '../../../core/theme/theme_cubit.dart';
import '../../../core/widgets/common.dart';
import '../bloc/settings_cubit.dart';
import '../widgets/settings_fields.dart';
import '../widgets/settings_view.dart';
import '../widgets/theme_preview.dart';

/// `/settings/theme` (9.2 `theme`, 11.4): preset, 5 rong, font, radius, live preview. Contrast warning toolbar e.
class ThemePage extends StatefulWidget {
  final Future<void> Function() loadFonts;
  const ThemePage({super.key, this.loadFonts = loadThemeFonts});

  @override
  State<ThemePage> createState() => _ThemePageState();
}

class _ThemePageState extends State<ThemePage> {
  // lazy: FutureBuilder er age na, na hole load er bhul keu dhore na
  late final Future<void> _fonts = widget.loadFonts();

  // form er baire: save ba preset e form notun hoy, toggle thake
  var _mobile = false;

  @override
  Widget build(BuildContext context) => SettingsView(
    fields: (context, s) {
      final controls = _controls(context, s);
      final preview = _preview(context, s);
      return [
        LayoutBuilder(
          builder: (_, box) => box.maxWidth >= 900
              ? Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    SizedBox(width: 360, child: controls),
                    const SizedBox(width: 24),
                    Expanded(child: preview),
                  ],
                )
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [controls, preview],
                ),
        ),
      ];
    },
  );

  Widget _controls(BuildContext context, SettingsReady s) {
    final c = context.read<SettingsCubit>();
    // UI en holeo sample Bangla (font er juktakkhor dekha); Bangla lekha shudhu bn.dart e
    final sample = admin_bn.messages['admin.theme.font_sample']!;
    final radius = s.draft.radius.clamp(0, 24);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const SettingsHeading('admin.theme.preset'),
        Wrap(
          spacing: 8,
          runSpacing: 4,
          children: [
            for (final p in themePresets.keys)
              ChoiceChip(
                key: Key('theme.preset.$p'),
                label: Text(context.t('admin.theme.preset.$p')),
                selected: s.draft.value('theme.preset') == p,
                // bachai kora ta abar tap = preset er man e ferot
                onSelected: (_) => c.applyPreset(p),
              ),
          ],
        ),
        const SettingsHeading('admin.theme.colors'),
        for (final k in colorKeys)
          SettingsText(
            s,
            'theme.colors.$k',
            'admin.theme.color.$k',
            error: switch (s.draft.value('theme.colors.$k')) {
              final String v when !isHexColor(v) => context.t(
                'admin.theme.hex_invalid',
              ),
              _ => null,
            },
            prefix: Padding(
              padding: const EdgeInsets.all(12),
              child: Container(
                key: Key('theme.swatch.$k'),
                width: 24,
                height: 24,
                decoration: BoxDecoration(
                  color: hexColor(s.colors[k]!),
                  border: Border.all(
                    color: Theme.of(context).colorScheme.outline,
                  ),
                ),
              ),
            ),
          ),
        const SettingsHeading('admin.theme.fonts'),
        FutureBuilder(
          future: _fonts,
          builder: (context, f) => f.hasError
              ? ErrorLine(context.t('admin.theme.font_failed'))
              : const SizedBox.shrink(),
        ),
        for (final (role, current) in [
          ('heading', s.draft.headingFont),
          ('body', s.draft.bodyFont),
        ])
          Padding(
            padding: const EdgeInsets.only(bottom: 12),
            child: DropdownButtonFormField<String>(
              key: Key('settings.theme.fonts.$role'),
              initialValue: themeFonts.contains(current) ? current : null,
              isExpanded: true,
              decoration: InputDecoration(
                labelText: context.t('admin.theme.font.$role'),
              ),
              items: [
                for (final f in themeFonts)
                  DropdownMenuItem(
                    value: f,
                    child: Text(
                      '$f: $sample',
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(fontFamily: fontFamilyOf(f)),
                    ),
                  ),
              ],
              onChanged: (v) => c.set('theme.fonts.$role', v),
            ),
          ),
        Text(context.t('admin.theme.radius', {'n': context.count(radius)})),
        Slider(
          key: const Key('settings.theme.radius'),
          max: 24,
          divisions: 24,
          label: context.count(radius),
          value: radius.toDouble(),
          onChanged: (v) => c.set('theme.radius', v.round()),
        ),
      ],
    );
  }

  Widget _preview(BuildContext context, SettingsReady s) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      const SettingsHeading('admin.theme.preview'),
      SegmentedButton<bool>(
        segments: [
          ButtonSegment(
            value: true,
            label: Text(context.t('admin.theme.mobile')),
          ),
          ButtonSegment(
            value: false,
            label: Text(context.t('admin.theme.desktop')),
          ),
        ],
        selected: {_mobile},
        onSelectionChanged: (v) => setState(() => _mobile = v.first),
      ),
      const SizedBox(height: 8),
      Center(
        child: ThemePreview(
          theme: buildTheme(
            deriveTokens(s.colors),
            radius: s.draft.radius.clamp(0, 24).toDouble(),
            headingFont: s.draft.headingFont,
            bodyFont: s.draft.bodyFont,
          ),
          shopName: context.text(s.draft.name),
          mobile: _mobile,
        ),
      ),
    ],
  );
}

import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../../core/browser.dart';
import '../../../core/l10n/locale_cubit.dart';
import '../../../core/widgets/image_field.dart';
import '../bloc/settings_cubit.dart';

/// Server er field bhul er lekha.
String? settingsFieldError(BuildContext context, SettingsReady s, String path) {
  final code = s.error?.fields[path];
  return code == null ? null : context.t('admin.field.$code');
}

/// Section er heading.
class SettingsHeading extends StatelessWidget {
  final String label;
  const SettingsHeading(this.label, {super.key});

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: 12, bottom: 8),
    child: Text(
      context.t(label),
      style: Theme.of(context).textTheme.titleMedium,
    ),
  );
}

/// Draft er ek lekha field ([path] dotted, [label] translation key; [locale] thakle lekhay bhashar naam).
/// Server `""` ke null dhore (9.2), tai khali field alada kore muchte hoy na.
class SettingsText extends StatelessWidget {
  final SettingsReady s;
  final String path;
  final String label;
  final String? locale;
  final int maxLines;

  /// Server er age form er nijer bhul, ar field er bhetorer chobi (rong er swatch).
  final String? error;
  final Widget? prefix;
  const SettingsText(
    this.s,
    this.path,
    this.label, {
    super.key,
    this.locale,
    this.maxLines = 1,
    this.error,
    this.prefix,
  });

  @override
  Widget build(BuildContext context) {
    final value = s.draft.value(path);
    final name = context.t(label);
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: TextFormField(
        key: Key('settings.$path'),
        initialValue: value is String ? value : '',
        maxLines: maxLines,
        decoration: InputDecoration(
          labelText: locale == null
              ? name
              : '$name (${context.t('admin.locale.$locale')})',
          errorText: error ?? settingsFieldError(context, s, path),
          errorMaxLines: 2,
          prefixIcon: prefix,
        ),
        onChanged: (v) => context.read<SettingsCubit>().set(path, v.trim()),
      ),
    );
  }
}

/// Draft er chobir key field (logo, favicon, OG).
class ImageKeyField extends StatelessWidget {
  final SettingsReady s;
  final String path;
  final String label;
  const ImageKeyField(this.s, this.path, this.label, {super.key});

  Future<void> _upload(BuildContext context) async {
    final c = context.read<SettingsCubit>();
    final f = await context.read<Browser>().pickFile();
    if (f != null) await c.upload(path, f);
  }

  @override
  Widget build(BuildContext context) {
    final value = s.draft.value(path);
    return ImagePickField(
      key: Key('field.$path'),
      path: path,
      label: context.t(label),
      imageKey: value is String && value.isNotEmpty ? value : null,
      error: settingsFieldError(context, s, path),
      onUpload: s.canEdit ? () => _upload(context) : null,
      onRemove: s.canEdit
          ? () => context.read<SettingsCubit>().set(path, null)
          : null,
    );
  }
}

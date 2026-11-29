import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../../core/browser.dart';
import '../../../core/l10n/locale_cubit.dart';
import '../../../core/widgets/common.dart';
import '../bloc/settings_cubit.dart';

String? _fieldError(BuildContext context, SettingsReady s, String path) {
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
          errorText: error ?? _fieldError(context, s, path),
          errorMaxLines: 2,
          prefixIcon: prefix,
        ),
        onChanged: (v) => context.read<SettingsCubit>().set(path, v.trim()),
      ),
    );
  }
}

/// Chobir key field (logo, favicon, OG): chobi, upload, muche fela (11.8 item 7).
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
    final key = value is String && value.isNotEmpty ? value : null;
    final error = _fieldError(context, s, path);
    return Padding(
      key: Key('field.$path'),
      padding: const EdgeInsets.only(bottom: 12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(context.t(label)),
          if (key != null)
            SizedBox.square(dimension: 96, child: StorageImage(key)),
          Wrap(
            spacing: 8,
            children: [
              OutlinedButton.icon(
                key: Key('upload.$path'),
                onPressed: s.canEdit ? () => _upload(context) : null,
                icon: const Icon(Icons.upload),
                label: Text(context.t('admin.image.upload')),
              ),
              if (key != null)
                TextButton(
                  key: Key('upload.$path.remove'),
                  onPressed: s.canEdit
                      ? () => context.read<SettingsCubit>().set(path, null)
                      : null,
                  child: Text(context.t('admin.delete')),
                ),
            ],
          ),
          Text(
            context.t('admin.upload.hint'),
            style: Theme.of(context).textTheme.bodySmall,
          ),
          if (error != null) ErrorLine(error),
        ],
      ),
    );
  }
}

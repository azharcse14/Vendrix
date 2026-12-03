import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../../core/l10n/locale_cubit.dart';
import '../../../core/widgets/common.dart';
import '../../../core/widgets/error_retry.dart';
import '../bloc/settings_cubit.dart';
import 'history_dialog.dart';
import 'settings_shell.dart';

/// Draft form er page: upore save, preview, publish ar obostha; niche [fields].
class SettingsView extends StatelessWidget {
  /// [BuildContext] ei widget er (`context.t` er jonno).
  final List<Widget> Function(BuildContext context, SettingsReady s) fields;
  const SettingsView({super.key, required this.fields});

  @override
  Widget build(BuildContext context) {
    final c = context.read<SettingsCubit>();
    return Scaffold(
      body: switch (context.watch<SettingsCubit>().state) {
        SettingsLoading() => const Center(child: CircularProgressIndicator()),
        SettingsFailed(:final error) => ErrorRetry(error, onRetry: c.load),
        final SettingsReady s => LayoutBuilder(
          builder: (_, box) => Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              // phone e lomba warning ar bhul form ke dhake na: ordhek porjonto, tarpor nijei scroll
              ConstrainedBox(
                constraints: BoxConstraints(maxHeight: box.maxHeight / 2),
                child: SingleChildScrollView(child: _Toolbar(s)),
              ),
              const Divider(height: 1),
              Expanded(
                // Column (ListView na): scroll e field er lekha harae na
                child: SingleChildScrollView(
                  padding: const EdgeInsets.all(16),
                  child: Column(
                    key: ValueKey(s.revision),
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: fields(context, s),
                  ),
                ),
              ),
            ],
          ),
        ),
      },
    );
  }
}

class _Toolbar extends StatelessWidget {
  final SettingsReady s;
  const _Toolbar(this.s);

  Future<void> _publish(BuildContext context) async {
    final c = context.read<SettingsCubit>();
    if (await confirmDialog(context, 'admin.settings.publish_confirm')) {
      await c.publish();
    }
  }

  Future<void> _reload(BuildContext context) async {
    final c = context.read<SettingsCubit>();
    if (!s.dirty ||
        await confirmDialog(context, 'admin.settings.discard_confirm')) {
      await c.load();
    }
  }

  // user ke token ba dotted path na (Rule 4): rong er field er lekha, ar bhul e tab er naam
  String _token(BuildContext context, String token) =>
      context.t('admin.theme.color.${token.replaceAll('-', '_')}');

  String _fieldError(BuildContext context, String path, String code) {
    final tab = switch (path.split('.').first) {
      'seo' => 'branding',
      'locales' => 'language',
      final block => block,
    };
    final reason = context.t('admin.field.$code');
    return settingsRoutes.contains('/settings/$tab')
        ? '${context.t('admin.settings.tab.$tab')}: $reason'
        : reason;
  }

  @override
  Widget build(BuildContext context) {
    final c = context.read<SettingsCubit>();
    final error = s.error;
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 8),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: 8,
            runSpacing: 4,
            children: [
              FilledButton(
                key: const Key('settings.save'),
                onPressed: s.canEdit && s.dirty ? c.save : null,
                child: Text(context.t('admin.settings.save')),
              ),
              OutlinedButton(
                key: const Key('settings.preview'),
                onPressed: s.canGoLive ? c.preview : null,
                child: Text(context.t('admin.settings.preview')),
              ),
              FilledButton.tonal(
                key: const Key('settings.publish'),
                onPressed: s.canGoLive ? () => _publish(context) : null,
                child: Text(context.t('admin.settings.publish')),
              ),
              TextButton(
                key: const Key('settings.history'),
                onPressed: s.canEdit ? () => showHistory(context) : null,
                child: Text(context.t('admin.settings.history')),
              ),
            ],
          ),
          if (s.busy) const LinearProgressIndicator(),
          if (s.dirty) Text(context.t('admin.settings.unsaved')),
          if (s.notice != null)
            Text(context.t(s.notice!, {'n': context.count(s.version)})),
          // ek lekha e: protiti jora alada line e hole phone e toolbar onek lomba
          if (s.warnings.isNotEmpty)
            Text(
              '${context.t('theme.low_contrast')} (${[for (final w in s.warnings) '${_token(context, w.foreground)} / ${_token(context, w.background)}'].join(', ')})',
            ),
          if (error != null) ...[
            ErrorLine(context.errorText(error)),
            // onno tab er field o chokhe pore; 5 ta, na hole phone e toolbar screen dhake
            if (error.fields.isNotEmpty)
              ErrorLine(
                {
                  for (final e in error.fields.entries)
                    _fieldError(context, e.key, e.value),
                }.take(5).join('\n'),
              ),
          ],
          if (s.conflict)
            TextButton(
              key: const Key('settings.reload'),
              onPressed: s.busy ? null : () => _reload(context),
              child: Text(context.t('admin.settings.reload')),
            ),
        ],
      ),
    );
  }
}

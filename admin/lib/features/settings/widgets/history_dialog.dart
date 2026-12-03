import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:shared/shared.dart';

import '../../../core/l10n/locale_cubit.dart';
import '../../../core/widgets/common.dart';
import '../../../core/widgets/error_retry.dart';
import '../bloc/settings_cubit.dart';

/// Ager published version (11.8 item 2). Bachle confirm, tarpor rollback.
Future<void> showHistory(BuildContext context) async {
  final c = context.read<SettingsCubit>();
  final version = await showDialog<int>(
    context: context,
    builder: (_) => _HistoryDialog(c.repo),
  );
  if (version == null || !context.mounted) return;
  if (await confirmDialog(context, 'admin.settings.rollback_confirm')) {
    await c.rollback(version);
  }
}

class _HistoryDialog extends StatefulWidget {
  final AdminSettingsRepository repo;
  const _HistoryDialog(this.repo);

  @override
  State<_HistoryDialog> createState() => _HistoryDialogState();
}

class _HistoryDialogState extends State<_HistoryDialog> {
  List<SettingsVersion>? _items;
  ApiError? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _error = null);
    try {
      final items = await widget.repo.history();
      if (mounted) setState(() => _items = items);
    } on ApiError catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(context.t('admin.settings.history')),
    content: SizedBox(
      width: 420,
      child: switch ((_items, _error)) {
        (_, final ApiError e) => ErrorRetry(e, onRetry: _load),
        (null, _) => const LinearProgressIndicator(),
        (final List<SettingsVersion> items, _) when items.isEmpty => Text(
          context.t('admin.settings.history_empty'),
        ),
        (final List<SettingsVersion> items, _) => SingleChildScrollView(
          child: Column(
            children: [
              for (final v in items)
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(
                    context.t('admin.settings.version', {
                      'n': context.count(v.version),
                    }),
                  ),
                  subtitle: Text(
                    [
                      // row = je version bodle gelo; tarikh tar bodlanor, publish er na
                      context.t('admin.settings.replaced', {
                        'at': context.dateTime(v.createdAt),
                      }),
                      ?v.staffName,
                    ].join(' · '),
                  ),
                  trailing: TextButton(
                    key: Key('history.rollback.${v.version}'),
                    onPressed: () => Navigator.of(context).pop(v.version),
                    child: Text(context.t('admin.settings.rollback')),
                  ),
                ),
            ],
          ),
        ),
      },
    ),
    actions: [
      TextButton(
        onPressed: () => Navigator.of(context).pop(),
        child: Text(context.t('admin.close')),
      ),
    ],
  );
}

import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../../core/l10n/locale_cubit.dart';
import '../../../core/widgets/common.dart';
import '../../../core/widgets/error_retry.dart';
import '../bloc/translations_cubit.dart';

final _placeholder = RegExp(r'\{\w+\}');

/// `/settings/translations`: key ba lekha diye search, bn/en pashapashi (11.8 item 8, 8.16).
class TranslationsPage extends StatelessWidget {
  const TranslationsPage({super.key});

  @override
  Widget build(BuildContext context) {
    final c = context.read<TranslationsCubit>();
    return Scaffold(
      body: switch (context.watch<TranslationsCubit>().state) {
        TranslationsLoading() => const Center(
          child: CircularProgressIndicator(),
        ),
        TranslationsFailed(:final error) => ErrorRetry(error, onRetry: c.load),
        final TranslationsReady s => _List(s),
      },
    );
  }
}

class _List extends StatelessWidget {
  final TranslationsReady s;
  const _List(this.s);

  @override
  Widget build(BuildContext context) {
    final keys = s.matches;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 8),
          child: TextFormField(
            key: const Key('translations.search'),
            initialValue: s.query,
            onChanged: context.read<TranslationsCubit>().search,
            decoration: InputDecoration(
              labelText: context.t('admin.translations.search'),
              helperText: context.t('admin.translations.live'),
              helperMaxLines: 3,
              prefixIcon: const Icon(Icons.search),
            ),
          ),
        ),
        Expanded(
          child: keys.isEmpty
              ? Center(
                  child: Text(
                    context.t('admin.translations.empty'),
                    key: const Key('translations.empty'),
                  ),
                )
              : ListView.builder(
                  padding: const EdgeInsets.all(16),
                  itemCount: keys.length,
                  itemBuilder: (_, i) =>
                      _Row(s, keys[i], key: ValueKey(keys[i])),
                ),
        ),
      ],
    );
  }
}

class _Row extends StatelessWidget {
  final TranslationsReady s;
  final String name;
  const _Row(this.s, this.name, {super.key});

  @override
  Widget build(BuildContext context) => Card(
    child: Padding(
      padding: const EdgeInsets.all(12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(name, style: Theme.of(context).textTheme.titleSmall),
          const SizedBox(height: 8),
          LayoutBuilder(
            builder: (_, box) {
              final cells = [
                for (final l in translationLocales) _Cell(s, l, name),
              ];
              return box.maxWidth < 600
                  ? Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: cells,
                    )
                  : Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      spacing: 12,
                      children: [for (final w in cells) Expanded(child: w)],
                    );
            },
          ),
        ],
      ),
    ),
  );
}

class _Cell extends StatelessWidget {
  final TranslationsReady s;
  final String locale;
  final String name;
  const _Cell(this.s, this.locale, this.name);

  @override
  Widget build(BuildContext context) {
    final c = context.read<TranslationsCubit>();
    final id = '$locale/$name';
    final cell = '$locale.$name';
    final sms = name.startsWith('sms.');
    final fallback = s.defaultText(locale, name);
    final draft = s.drafts[id];
    final text = draft ?? s.value(locale, name);
    final busy = s.busy.contains(id);
    final error = s.errors[id];
    // sms e server nijei 400 dey; UI key e shudhu warning (11.8 item 8)
    final lost = [
      if (!sms)
        for (final m in _placeholder.allMatches(fallback ?? ''))
          if (!text.contains(m[0]!)) m[0]!,
    ];
    final code = error?.fields['value'];
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          KeyedSubtree(
            key: Key('translation.$cell'),
            child: TextFormField(
              key: ValueKey(s.revisions[id] ?? 0),
              initialValue: text,
              readOnly: busy,
              minLines: 1,
              maxLines: 5,
              onChanged: (v) => c.edit(locale, name, v),
              decoration: InputDecoration(
                labelText: context.t('admin.translations.$locale'),
                helperText: fallback == null
                    ? null
                    : context.t('admin.translations.default', {
                        'text': fallback,
                      }),
                helperMaxLines: 6,
              ),
            ),
          ),
          if (lost.isNotEmpty)
            Text(
              context.t('admin.translations.lost', {'names': lost.join(' ')}),
              key: Key('translation.warning.$cell'),
              // danger token (9.3: 4.5 dey); tertiary shop er accent, background e pora na-o jete pare
              style: TextStyle(color: Theme.of(context).colorScheme.error),
            ),
          if (error != null)
            KeyedSubtree(
              key: Key('translation.error.$cell'),
              child: ErrorLine(
                code == null
                    ? context.errorText(error)
                    : context.t(
                        sms
                            ? 'admin.translations.sms.$code'
                            : 'admin.field.$code',
                      ),
              ),
            ),
          if (busy) const LinearProgressIndicator(),
          Wrap(
            spacing: 8,
            children: [
              FilledButton(
                key: Key('translation.save.$cell'),
                onPressed:
                    !busy && draft != null && draft != s.value(locale, name)
                    ? () => c.save(locale, name)
                    : null,
                child: Text(context.t('admin.save')),
              ),
              if (s.overrides[locale]!.containsKey(name))
                TextButton(
                  key: Key('translation.reset.$cell'),
                  onPressed: busy
                      ? null
                      : () async {
                          if (await confirmDialog(
                            context,
                            'admin.translations.reset_confirm',
                          )) {
                            await c.reset(locale, name);
                          }
                        },
                  child: Text(context.t('admin.translations.reset')),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

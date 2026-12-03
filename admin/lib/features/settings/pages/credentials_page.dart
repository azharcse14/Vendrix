import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../../core/l10n/locale_cubit.dart';
import '../../../core/widgets/common.dart';
import '../../../core/widgets/error_retry.dart';
import '../bloc/credentials_cubit.dart';

/// `/settings/credentials` (shudhu owner; 11.8 item 9): provider ar JSON textarea, kokhono ferot dekhay na.
class CredentialsPage extends StatefulWidget {
  const CredentialsPage({super.key});

  @override
  State<CredentialsPage> createState() => _CredentialsPageState();
}

class _CredentialsPageState extends State<CredentialsPage> {
  final _secret = TextEditingController();
  var _provider = credentialProviders.first;
  var _invalid = false;

  // secret er TextField er nijer undo history thake; clear er por Ctrl+Z e ferot na ashe tai notun state
  var _fresh = 0;

  @override
  void dispose() {
    _secret.dispose();
    super.dispose();
  }

  Future<void> _submit(CredentialsReady s) async {
    Object? json;
    try {
      json = jsonDecode(_secret.text);
    } on FormatException {
      // bhul er lekhay secret thake, tai log na
    }
    if (json is! Map<String, dynamic> || json.isEmpty) {
      setState(() => _invalid = true);
      return;
    }
    final c = context.read<CredentialsCubit>();
    // purono secret ferot ase na, tai age confirm; "na" hole lekha thake
    if (s.items.any((i) => i.provider == _provider) &&
        !await confirmDialog(context, 'admin.credentials.overwrite_confirm')) {
      return;
    }
    if (!mounted) return; // dialog er majhe page chole gele _secret dispose
    // pathanor shathe shathe muche: fail holeo screen e secret thake na
    _secret.clear();
    setState(() {
      _invalid = false;
      _fresh++;
    });
    unawaited(c.save(_provider, json));
  }

  @override
  Widget build(BuildContext context) {
    final c = context.read<CredentialsCubit>();
    return Scaffold(
      body: switch (context.watch<CredentialsCubit>().state) {
        CredentialsLoading() => const Center(
          child: CircularProgressIndicator(),
        ),
        CredentialsFailed(:final error) => ErrorRetry(error, onRetry: c.load),
        final CredentialsReady s => ListView(
          padding: const EdgeInsets.all(16),
          children: [
            Text(context.t('admin.credentials.hint')),
            const SizedBox(height: 12),
            DropdownButtonFormField<String>(
              key: const Key('credentials.provider'),
              initialValue: _provider,
              decoration: InputDecoration(
                labelText: context.t('admin.credentials.provider'),
              ),
              items: [
                for (final p in credentialProviders)
                  DropdownMenuItem(value: p, child: Text(p)),
              ],
              onChanged: (p) => _provider = p!,
            ),
            const SizedBox(height: 12),
            KeyedSubtree(
              key: ValueKey(_fresh),
              child: TextField(
                key: const Key('credentials.secret'),
                controller: _secret,
                minLines: 5,
                maxLines: 12,
                // browser spellcheck ba keyboard suggestion e secret jabe na
                autocorrect: false,
                enableSuggestions: false,
                spellCheckConfiguration:
                    const SpellCheckConfiguration.disabled(),
                decoration: InputDecoration(
                  labelText: context.t('admin.credentials.secret'),
                  errorText: _invalid
                      ? context.t('admin.credentials.not_object')
                      : null,
                ),
              ),
            ),
            const SizedBox(height: 12),
            if (s.busy) const LinearProgressIndicator(),
            if (s.saved) Text(context.t('admin.credentials.saved')),
            if (s.error case final e?)
              ErrorLine(
                e.status == 413
                    ? context.t('admin.credentials.too_large')
                    : e.fields.containsKey('secret')
                    ? context.t('admin.credentials.not_object')
                    : context.errorText(e),
              ),
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: FilledButton(
                key: const Key('credentials.submit'),
                onPressed: s.busy ? null : () => _submit(s),
                child: Text(context.t('admin.credentials.submit')),
              ),
            ),
            const Divider(height: 32),
            if (s.items.isEmpty) Text(context.t('admin.credentials.none')),
            for (final i in s.items)
              ListTile(
                key: Key('credentials.item.${i.provider}'),
                contentPadding: EdgeInsets.zero,
                title: Text(i.provider),
                subtitle: Text(context.dateTime(i.updatedAt)),
              ),
          ],
        ),
      },
    );
  }
}

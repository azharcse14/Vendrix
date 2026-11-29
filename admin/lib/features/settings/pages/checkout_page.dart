import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:shared/shared.dart';

import '../../../core/l10n/locale_cubit.dart';
import '../../../core/widgets/common.dart';
import '../bloc/settings_cubit.dart';
import '../widgets/settings_view.dart';

/// `/settings/checkout` (9.2 `checkout`, shima 11.8 item 4). `payment_methods` M10 porjonto shudhu COD, tai UI nai.
class CheckoutPage extends StatelessWidget {
  const CheckoutPage({super.key});

  @override
  Widget build(BuildContext context) => SettingsView(
    fields: (context, s) => [
      _Choice(s, 'otp_mode', 'admin.checkout.otp', const [
        'never',
        'risky',
        'all_cod',
        'all',
      ]),
      _Choice(s, 'cod_confirmation', 'admin.checkout.cod', const [
        'none',
        'risky',
        'all',
      ]),
      _Number(s, 'auto_cancel_unconfirmed_hours'),
      _Number(s, 'risk.cod_amount_over', taka: true),
      _Number(s, 'risk.new_phone_amount_over', taka: true),
      _Number(s, 'risk.max_orders_per_hour'),
      _Number(s, 'sms_daily_cap'),
      _Number(s, 'return_window_days'),
    ],
  );
}

class _Choice extends StatelessWidget {
  final SettingsReady s;
  final String name, label;
  final List<String> values;
  const _Choice(this.s, this.name, this.label, this.values);

  @override
  Widget build(BuildContext context) {
    final path = 'checkout.$name';
    final value = s.draft.value(path);
    final error = s.error?.fields[path];
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: DropdownButtonFormField<String>(
        key: Key('settings.$path'),
        initialValue: values.contains(value) ? value as String : null,
        isExpanded: true,
        decoration: InputDecoration(
          labelText: context.t(label),
          errorText: error == null ? null : context.t('admin.field.$error'),
        ),
        items: [
          for (final v in values)
            DropdownMenuItem(value: v, child: Text(context.t('$label.$v'))),
        ],
        onChanged: (v) => context.read<SettingsCubit>().set(path, v),
      ),
    );
  }
}

/// Purno shonkhya, [taka] hole form e taka ar draft e poisha. Bhul lekha string hoyei draft e thake: chupchap
/// ager man save na hoye server `400` dey.
class _Number extends StatelessWidget {
  final SettingsReady s;
  final String name;
  final bool taka;
  const _Number(this.s, this.name, {this.taka = false});

  @override
  Widget build(BuildContext context) {
    final path = 'checkout.$name';
    final value = s.draft.value(path);
    final code = s.error?.fields[path];
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: TextFormField(
        key: Key('settings.$path'),
        initialValue: switch (value) {
          final int v => taka ? takaInput(v) : '$v',
          final String v => v,
          _ => '',
        },
        keyboardType: TextInputType.numberWithOptions(decimal: taka),
        decoration: InputDecoration(
          labelText: context.t('admin.checkout.$name'),
          errorText: value is String
              ? context.t(taka ? 'admin.taka_invalid' : 'admin.number_invalid')
              : code == null
              ? null
              : context.t('admin.field.$code'),
          errorMaxLines: 2,
        ),
        onChanged: (text) {
          final v = text.trim();
          context.read<SettingsCubit>().set(
            path,
            v.isEmpty ? null : (taka ? parseTaka(v) : int.tryParse(v)) ?? v,
          );
        },
      ),
    );
  }
}

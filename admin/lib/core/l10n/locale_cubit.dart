import 'package:flutter/widgets.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:shared/shared.dart';

import '../auth/auth_bloc.dart';
import 'bn.dart' as admin_bn;
import 'en.dart' as admin_en;

/// UI bhasha `bn` ba `en` (11.3); memory te, default `bn`.
class LocaleCubit extends Cubit<String> {
  LocaleCubit() : super('bn');

  void toggle() => emit(state == 'bn' ? 'en' : 'bn');
}

// shared er lekha (`error.*`) + admin er `admin.*` (11.7 item 10).
final _translators = {
  for (final l in ['bn', 'en'])
    l: Translator(
      l,
      defaults: {
        'bn': {...defaultMessages['bn']!, ...admin_bn.messages},
        'en': {...defaultMessages['en']!, ...admin_en.messages},
      },
      onMissing: (k, l) => debugPrint('missing translation: $l $k'),
    ),
};

/// `context.t('admin.login.title')`; shudhu `build` e (LocaleCubit `watch` kore).
extension L10n on BuildContext {
  String t(String key, [Map<String, Object> args = const {}]) =>
      _translators[watch<LocaleCubit>().state]!.t(key, args);

  /// API bhul er lekha: `error.<code>`.
  String errorText(ApiError e) => t('error.${e.code}');

  // shop er `locales.bangla_digits` (9.8); login er age on
  bool get _banglaDigits {
    final auth = watch<AuthBloc>().state;
    return auth is! Authenticated || (auth.staff.shop?.banglaDigits ?? true);
  }

  String get _numbers =>
      numberLocale(watch<LocaleCubit>().state, banglaDigits: _banglaDigits);

  /// Content `{bn, en}` UI bhasha e.
  String text(LocalizedText l) => l.of(watch<LocaleCubit>().state);

  /// Taka (poisha) locale er digit e (9.8).
  String taka(int poisha) => formatTaka(poisha, _numbers);

  /// Shonkhya locale er digit e.
  String count(int n) => formatCount(n, _numbers);

  /// Tarikh shop er timezone e.
  String date(DateTime d) => formatDate(
    d,
    uiLocale: watch<LocaleCubit>().state,
    banglaDigits: _banglaDigits,
  );

  /// Tarikh ar shomoy (history, audit: kram bojha lage).
  String dateTime(DateTime d) => formatDate(
    d,
    uiLocale: watch<LocaleCubit>().state,
    banglaDigits: _banglaDigits,
    time: true,
  );

  /// API er din `YYYY-MM-DD` (shop timezone er din, tai +06:00 e pora).
  String day(String ymd) => date(DateTime.parse('${ymd}T00:00:00+06:00'));

  /// `key.one`/`key.other` (9.8); `{n}` = [n] locale er digit e.
  String plural(String key, int n, [Map<String, Object> args = const {}]) =>
      _translators[watch<LocaleCubit>().state]!.plural(key, n, {
        'n': count(n),
        ...args,
      });
}

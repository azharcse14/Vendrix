import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:shared/shared.dart';

import '../../../core/safe_emit.dart';

/// Content bhasha, kram e.
const translationLocales = ['bn', 'en'];

sealed class TranslationsState {}

class TranslationsLoading extends TranslationsState {}

class TranslationsFailed extends TranslationsState {
  final ApiError error;
  TranslationsFailed(this.error);
}

/// Map er key: [overrides] ar [smsDefaults] locale → key; baki gulo cell id (`bn/cart.add`).
class TranslationsReady extends TranslationsState {
  final Map<String, Map<String, String>> overrides;
  final Map<String, Map<String, String>> smsDefaults;
  final String query;

  /// Save na kora lekha; search ba scroll e harae na.
  final Map<String, String> drafts;
  final Set<String> busy;
  final Map<String, ApiError> errors;

  /// Save ba reset e barhe, field notun man niye abar bane.
  final Map<String, int> revisions;

  TranslationsReady(
    this.overrides,
    this.smsDefaults, {
    this.query = '',
    this.drafts = const {},
    this.busy = const {},
    this.errors = const {},
    this.revisions = const {},
  });

  /// Default lekha; UI er ta shared e, SMS er ta Go theke.
  String? defaultText(String locale, String key) => key.startsWith('sms.')
      ? smsDefaults[locale]![key]
      : defaultMessages[locale]![key];

  /// Ekhon live lekha.
  String value(String locale, String key) =>
      overrides[locale]![key] ?? defaultText(locale, key) ?? '';

  /// `admin.*` editable na (11.8 item 8).
  late final List<String> keys = [
    ...{
      for (final l in translationLocales) ...[
        ...defaultMessages[l]!.keys,
        ...smsDefaults[l]!.keys,
        ...overrides[l]!.keys,
      ],
    }.where((k) => !k.startsWith('admin.')),
  ]..sort();

  /// Key, override ba default e [query].
  List<String> get matches {
    final q = query.trim().toLowerCase();
    bool hit(String? s) => s != null && s.toLowerCase().contains(q);
    return [
      for (final k in keys)
        if (hit(k) ||
            translationLocales.any(
              (l) => hit(overrides[l]![k]) || hit(defaultText(l, k)),
            ))
          k,
    ];
  }

  TranslationsReady copy({
    Map<String, Map<String, String>>? overrides,
    String? query,
    Map<String, String>? drafts,
    Set<String>? busy,
    Map<String, ApiError>? errors,
    Map<String, int>? revisions,
  }) => TranslationsReady(
    overrides ?? this.overrides,
    smsDefaults,
    query: query ?? this.query,
    drafts: drafts ?? this.drafts,
    busy: busy ?? this.busy,
    errors: errors ?? this.errors,
    revisions: revisions ?? this.revisions,
  );
}

/// Translation override (11.8 item 8): protiti cell alada save, sathe sathe live (draft/publish nai).
class TranslationsCubit extends Cubit<TranslationsState> with SafeEmit {
  final AdminTranslationRepository repo;
  TranslationsCubit(this.repo) : super(TranslationsLoading());

  Future<void> load() async {
    emit(TranslationsLoading());
    try {
      final r = await Future.wait(translationLocales.map(repo.translations));
      emit(
        TranslationsReady(
          {for (final (i, l) in translationLocales.indexed) l: r[i].overrides},
          {
            for (final (i, l) in translationLocales.indexed)
              l: r[i].smsDefaults,
          },
        ),
      );
    } on ApiError catch (e) {
      emit(TranslationsFailed(e));
    }
  }

  void search(String q) {
    if (state case final TranslationsReady s) emit(s.copy(query: q));
  }

  void edit(String locale, String key, String text) {
    final s = state;
    if (s is! TranslationsReady) return;
    final id = '$locale/$key';
    emit(
      s.copy(
        drafts: {...s.drafts, id: text},
        errors: {...s.errors}..remove(id),
      ),
    );
  }

  Future<void> save(String locale, String key) async {
    final s = state;
    if (s is! TranslationsReady) return;
    final text = s.drafts['$locale/$key'];
    if (text == null) return;
    await _send(
      locale,
      key,
      () => repo.setTranslation(locale, key, text),
      // server o trim kore
      (m) => m[key] = text.trim(),
    );
  }

  /// Default e ferot.
  Future<void> reset(String locale, String key) => _send(
    locale,
    key,
    () => repo.deleteTranslation(locale, key),
    (m) => m.remove(key),
  );

  Future<void> _send(
    String locale,
    String key,
    Future<void> Function() call,
    void Function(Map<String, String> overrides) apply,
  ) async {
    final s = state;
    final id = '$locale/$key';
    if (s is! TranslationsReady || s.busy.contains(id)) return;
    emit(s.copy(busy: {...s.busy, id}, errors: {...s.errors}..remove(id)));
    ApiError? error;
    try {
      await call();
    } on ApiError catch (e) {
      error = e;
    }
    // onno cell ei majhe bodlate pare, tai ekhon er state
    final now = state;
    if (now is! TranslationsReady) return;
    final busy = {...now.busy}..remove(id);
    if (error != null) {
      emit(now.copy(busy: busy, errors: {...now.errors, id: error}));
      return;
    }
    final map = {...now.overrides[locale]!};
    apply(map);
    emit(
      now.copy(
        overrides: {...now.overrides, locale: map},
        drafts: {...now.drafts}..remove(id),
        busy: busy,
        revisions: {...now.revisions, id: (now.revisions[id] ?? 0) + 1},
      ),
    );
  }
}

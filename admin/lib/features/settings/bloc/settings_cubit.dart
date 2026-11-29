import 'package:bloc/bloc.dart';
import 'package:shared/shared.dart';

import '../../../core/browser.dart';
import '../../../core/safe_emit.dart';

/// Settings screen er obostha.
sealed class SettingsState {}

/// Load hocche.
final class SettingsLoading extends SettingsState {}

/// Load er bhul.
final class SettingsFailed extends SettingsState {
  final ApiError error;
  SettingsFailed(this.error);
}

/// Draft editor. [draft] edit kora document ([dirty] hole server e nai), [error] shesh kaj er bhul, [notice]
/// safol kaj er translation key.
final class SettingsReady extends SettingsState {
  final SettingsDocument draft;
  final String updatedAt;
  final int version;

  /// Server er draft boshle (load, save er normalize) barhe: field gulo notun man niye abar bane.
  final int revision;
  final bool dirty, busy;
  final ApiError? error;
  final List<ContrastWarning> warnings;
  final String? notice;
  SettingsReady(
    this.draft,
    this.updatedAt,
    this.version, {
    required this.revision,
    this.dirty = false,
    this.busy = false,
    this.error,
    this.warnings = const [],
    this.notice,
  });

  /// Onno admin draft bodleche: reload chhara save, publish hobe na (11.8 item 1).
  bool get conflict => error?.code == 'settings_conflict';

  /// Save, upload.
  bool get canEdit => !busy && !conflict;

  /// Publish ar preview server er draft dekhe, tai save na kora bodol thakle bondho.
  bool get canGoLive => canEdit && !dirty;

  // busy, error, notice na dile muche jay
  SettingsReady _with({
    SettingsDocument? draft,
    String? updatedAt,
    int? version,
    int? revision,
    bool? dirty,
    bool busy = false,
    ApiError? error,
    List<ContrastWarning>? warnings,
    String? notice,
  }) => SettingsReady(
    draft ?? this.draft,
    updatedAt ?? this.updatedAt,
    version ?? this.version,
    revision: revision ?? this.revision,
    dirty: dirty ?? this.dirty,
    busy: busy,
    error: error,
    warnings: warnings ?? this.warnings,
    notice: notice,
  );
}

/// `/settings/*` er draft form (11.8 item 1–3): shob tab ek cubit, tai tab bodlale lekha thake; save puro document.
class SettingsCubit extends Cubit<SettingsState> with SafeEmit {
  final AdminSettingsRepository repo;
  final AdminUploadRepository uploads;
  final void Function(Future<String> url) openTab;
  var _revision = 0;

  SettingsCubit(this.repo, this.uploads, this.openTab)
    : super(SettingsLoading());

  /// Server er draft; save na kora lekha muche jay (page age jiggesh kore).
  Future<void> load() async {
    if (state case SettingsReady(busy: true)) return;
    emit(SettingsLoading());
    try {
      final s = await repo.settings();
      emit(
        SettingsReady(s.draft, s.updatedAt, s.version, revision: ++_revision),
      );
    } on ApiError catch (e) {
      emit(SettingsFailed(e));
    }
  }

  /// Dotted [path] e [value] (null = muche). Cholti kaj ar bhul thake.
  void set(String path, Object? value) {
    final s = state;
    if (s is! SettingsReady) return;
    emit(
      s._with(
        draft: s.draft.withValue(path, value),
        dirty: true,
        busy: s.busy,
        error: s.error,
      ),
    );
  }

  // await er porer obostha (majhe lekha hote pare); busy thakte load hoy na, tai Ready-i
  SettingsReady get _now => state as SettingsReady;

  Future<void> _run(
    Future<void> Function(SettingsReady s) action, {
    ApiError Function(ApiError e)? onError,
  }) async {
    final s = state;
    if (s is! SettingsReady || s.busy) return;
    emit(s._with(busy: true));
    try {
      await action(s);
    } on ApiError catch (e) {
      emit(_now._with(error: onError?.call(e) ?? e));
    }
  }

  Future<void> save() => _run((s) async {
    final r = await repo.saveDraft(s.draft, s.updatedAt);
    // save cholar majhe lekha hole sheta rakha (dirty), shudhu notun updated_at
    final same = identical(_now.draft, s.draft);
    emit(
      _now._with(
        draft: same ? r.draft : null,
        revision: same ? ++_revision : null,
        updatedAt: r.updatedAt,
        dirty: !same,
        warnings: r.warnings,
        notice: 'admin.settings.saved',
      ),
    );
  });

  /// Shudhu save kora draft.
  Future<void> publish() async {
    final s = state;
    if (s is! SettingsReady || s.dirty) return;
    await _run((s) async {
      final r = await repo.publish(s.updatedAt);
      emit(
        _now._with(
          updatedAt: r.updatedAt,
          version: r.version,
          notice: 'admin.settings.published',
        ),
      );
    });
  }

  /// Logo, banner ityadi upload kore key [path] e; save na kora porjonto draft e jay na.
  Future<void> upload(String path, PickedFile f) => _run(
    (_) async {
      final key = await uploads.upload(f.bytes, f.name);
      emit(_now._with(draft: _now.draft.withValue(path, key), dirty: true));
    },
    // server `fields.file` bole; kon upload field seta [path]
    onError: (e) {
      final reason = e.status == 413 ? 'too_large' : e.fields['file'];
      return reason == null
          ? e
          : ApiError(e.status, e.code, fields: {path: reason});
    },
  );

  /// Draft preview notun tab e (11.8 item 3). Tap er bhetore dakte hobe (popup).
  void preview() {
    final s = state;
    if (s is! SettingsReady || !s.canGoLive) return;
    openLink(openTab, repo.previewToken().then((r) => r.url), (e) {
      final now = state;
      if (now is SettingsReady) {
        emit(now._with(busy: now.busy, error: e));
      }
    });
  }
}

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

  /// Server er draft (load, save er normalize) ba preset boshle barhe: field gulo notun man niye abar bane.
  final int revision;
  final bool dirty, busy;
  final ApiError? error;

  /// Theme preview er 5 rong: draft er thik hex; adhkhechra ba na thakle ager thik man.
  final Map<String, String> colors;

  /// [colors] er contrast (9.3); save er por server er ta (ekoi hishab).
  final List<ContrastWarning> warnings;
  final String? notice;
  SettingsReady(
    this.draft,
    this.updatedAt,
    this.version, {
    required this.revision,
    required this.colors,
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
  }) {
    final next = draft == null ? colors : _colors(draft, colors);
    return SettingsReady(
      draft ?? this.draft,
      updatedAt ?? this.updatedAt,
      version ?? this.version,
      revision: revision ?? this.revision,
      colors: next,
      dirty: dirty ?? this.dirty,
      busy: busy,
      error: error,
      warnings: warnings ?? (draft == null ? this.warnings : _contrast(next)),
      notice: notice,
    );
  }
}

Map<String, String> _colors(SettingsDocument d, Map<String, String> last) => {
  for (final k in colorKeys)
    k: switch (d.value('theme.colors.$k')) {
      final String v when isHexColor(v) => v,
      _ => last[k]!,
    },
};

List<ContrastWarning> _contrast(Map<String, String> colors) =>
    contrastWarnings(deriveTokens(colors));

/// `/settings/*` er draft form (11.8 item 1–3): shob tab ek cubit, tai tab bodlale lekha thake; save puro document.
class SettingsCubit extends Cubit<SettingsState> with SafeEmit {
  final AdminSettingsRepository repo;
  final AdminUploadRepository uploads;
  final void Function(Future<String> url) openTab;
  var _revision = 0;

  SettingsCubit(this.repo, this.uploads, this.openTab)
    : super(SettingsLoading());

  /// Server er draft; save na kora lekha muche jay (page age jiggesh kore).
  Future<void> load({String? notice}) async {
    if (state case SettingsReady(busy: true)) return;
    emit(SettingsLoading());
    try {
      final s = await repo.settings();
      final colors = _colors(s.draft, organicColors);
      emit(
        SettingsReady(
          s.draft,
          s.updatedAt,
          s.version,
          revision: ++_revision,
          colors: colors,
          warnings: _contrast(colors),
          notice: notice,
        ),
      );
    } on ApiError catch (e) {
      emit(SettingsFailed(e));
    }
  }

  /// Dotted [path] e [value] (null = muche). Cholti kaj ar bhul thake.
  /// [reindex]: list er kram bodle index bodlay, tai ager field bhul onno item e boshto (11.8 item 1).
  void set(String path, Object? value, {bool reindex = false}) => _edit(
    (d) => d.withValue(path, value),
    reindexPath: reindex ? path : null,
  );

  /// 9.4: preset 5 rong, font ar radius bhore; field gulo notun man niye abar bane (revision).
  void applyPreset(String name) {
    final p = themePresets[name]!;
    _edit(
      (d) => d
          .withValue('theme.preset', name)
          .withValue('theme.colors', <String, dynamic>{...p.colors})
          .withValue('theme.fonts', <String, dynamic>{
            'heading': p.headingFont,
            'body': p.bodyFont,
          })
          .withValue('theme.radius', p.radius),
      revision: ++_revision,
    );
  }

  void _edit(
    SettingsDocument Function(SettingsDocument) change, {
    int? revision,
    String? reindexPath,
  }) {
    final s = state;
    if (s is! SettingsReady) return;
    var error = s.error;
    if (reindexPath != null && error != null && error.fields.isNotEmpty) {
      // shudhu oi list er field bhul jay; onno tab er bhul thake, conflict er moto field chhara bhul o
      final rest = {...error.fields}
        ..removeWhere((k, _) => k.startsWith('$reindexPath.'));
      error = rest.isEmpty
          ? null
          : ApiError(error.status, error.code, fields: rest);
    }
    emit(
      s._with(
        draft: change(s.draft),
        revision: revision,
        dirty: true,
        busy: s.busy,
        error: error,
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
        warnings: same ? r.warnings : null,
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

  /// History er [version] live ar draft duitate (11.8 item 2); save na kora lekha o jay.
  Future<void> rollback(int version) => _run(
    (s) async {
      await repo.rollback(version, s.updatedAt);
      emit(_now._with()); // busy thakte load hoy na
      await load(notice: 'admin.settings.rolled_back');
    },
    // purono version er field bhul ekhonkar draft er field na
    onError: (e) => e.fields.isEmpty ? e : ApiError(e.status, e.code),
  );

  /// Logo, banner ityadi upload kore key [path] e; save na kora porjonto draft e jay na.
  /// List er bhetore (banner) [put] diye boshao; [path] tokhon shudhu bhul er jonno.
  Future<void> upload(
    String path,
    PickedFile f, {
    SettingsDocument Function(SettingsDocument d, String key)? put,
  }) => _run(
    (_) async {
      final key = await uploads.upload(f.bytes, f.name);
      final d = _now.draft;
      final SettingsDocument next;
      try {
        next = put == null ? d.withValue(path, key) : put(d, key);
      } on RangeError {
        // upload cholar majhe list chhoto hoyeche; chobi boshar jaygai nai, tai busy chhere dei
        emit(_now._with());
        return;
      }
      emit(_now._with(draft: next, dirty: true));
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

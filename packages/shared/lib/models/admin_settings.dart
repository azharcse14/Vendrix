import 'json.dart';
import 'settings.dart';

/// Admin er `draft` ba `published` (9.2). Puro JSON rakhe, karon draft save puro document pathay: typed field e
/// gele model er na chena key harie jeto. Public block er getter [PublicSettings] er; baki [value] diye.
class SettingsDocument extends PublicSettings {
  /// SettingsDocument.
  const SettingsDocument(super.raw);

  /// Dotted path (`checkout.otp_mode`) er man; na thakle null. List er vitore jay na.
  Object? value(String path) => path
      .split('.')
      .fold<Object?>(
        raw,
        (node, key) => node is Map<String, dynamic> ? node[key] : null,
      );

  /// [path] e [value] boshano notun document (eta bodlay na). Na thaka ba null block banay; majher kono man
  /// object na hole (list, string) [ArgumentError], na hole oi data chupchap muche jeto. List puro bodlao.
  SettingsDocument withValue(String path, Object? value) =>
      SettingsDocument(_with(raw, path.split('.'), value));
}

Map<String, dynamic> _with(Object? node, List<String> keys, Object? value) {
  if (node is! Map<String, dynamic>?) {
    throw ArgumentError.value(node, keys.first, 'object na');
  }
  final key = keys.first;
  return {
    ...?node,
    key: keys.length == 1 ? value : _with(node?[key], keys.sublist(1), value),
  };
}

/// `GET /api/admin/settings` (7.7).
class AdminSettings {
  /// Draft (editor eta bodlay).
  final SettingsDocument draft;

  /// Live.
  final SettingsDocument published;

  /// Published version.
  final int version;

  /// Opaque string: parse na kore draft save, publish, rollback e hubohu ferot dao (11.8 item 1).
  final String updatedAt;

  /// AdminSettings.
  const AdminSettings(this.draft, this.published, this.version, this.updatedAt);

  /// JSON theke.
  factory AdminSettings.fromJson(Map<String, dynamic> j) => AdminSettings(
    SettingsDocument(field(j, 'draft')),
    SettingsDocument(field(j, 'published')),
    field(j, 'version'),
    field(j, 'updated_at'),
  );
}

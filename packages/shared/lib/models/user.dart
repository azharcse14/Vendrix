import 'json.dart';

/// Saved delivery thikana (`/api/me/addresses`, 7.3); [recipientPhone] `+8801..`.
class Address {
  /// Id.
  final int id;

  /// Naam deya (na thakle null).
  final String? label;

  /// Prapok, thikana.
  final String recipientName, recipientPhone, district, area, line;

  /// Default (list e age).
  final bool isDefault;

  /// Address.
  const Address(
    this.id,
    this.label,
    this.recipientName,
    this.recipientPhone,
    this.district,
    this.area,
    this.line,
    this.isDefault,
  );

  /// JSON theke.
  factory Address.fromJson(Map<String, dynamic> j) => Address(
    field(j, 'id'),
    field(j, 'label'),
    field(j, 'recipient_name'),
    field(j, 'recipient_phone'),
    field(j, 'district'),
    field(j, 'area'),
    field(j, 'address_line'),
    field(j, 'is_default'),
  );
}

/// Customer er profile (`GET /api/me`, verify er `user`; 7.3). Id nai (client er lage na).
class User {
  /// Phone (8.1 er normalize kora).
  final String phone;

  /// Naam, email (na thakle null).
  final String? name, email;

  /// SMS er bhasha (`bn`, `en`).
  final String locale;

  /// User.
  const User(this.phone, this.name, this.email, this.locale);

  /// JSON theke.
  factory User.fromJson(Map<String, dynamic> j) => User(
    field(j, 'phone'),
    field(j, 'name'),
    field(j, 'email'),
    field(j, 'locale'),
  );
}

/// Nijer export/delete request (`GET /api/me/privacy-requests`, 7.3).
class PrivacyRequest {
  /// `export`, `delete`; `pending`, `done`, `rejected`.
  final String kind, status;

  /// Chawar shomoy.
  final DateTime createdAt;

  /// Shesh howar shomoy (`pending` e null).
  final DateTime? doneAt;

  /// PrivacyRequest.
  const PrivacyRequest(this.kind, this.status, this.createdAt, this.doneAt);

  /// JSON theke.
  factory PrivacyRequest.fromJson(Map<String, dynamic> j) => PrivacyRequest(
    field(j, 'kind'),
    field(j, 'status'),
    time(j, 'created_at'),
    timeOrNull(j, 'done_at'),
  );
}

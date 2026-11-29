import 'package:shared/shared.dart' show organicColors;

/// 9.2 er draft; `future_block` model er na chena key.
Map<String, dynamic> settingsDraft() => {
  'branding': <String, dynamic>{
    'name': <String, dynamic>{'bn': 'সবুজ বাজার', 'en': 'Sobuj Bazar'},
  },
  'theme': <String, dynamic>{
    'preset': 'organic',
    'colors': <String, dynamic>{...organicColors},
    'fonts': <String, dynamic>{
      'heading': 'Baloo Da 2',
      'body': 'Hind Siliguri',
    },
    'radius': 14,
  },
  'locales': <String, dynamic>{
    'enabled': ['bn', 'en'],
    'default': 'bn',
    'bangla_digits': true,
  },
  'checkout': <String, dynamic>{'otp_mode': 'risky'},
  'seo': <String, dynamic>{'noindex': true},
  'future_block': <String, dynamic>{'keep': 1},
};

/// `GET /api/admin/settings` (7.7).
Map<String, Object?> settingsJson({
  Map<String, dynamic>? draft,
  String updatedAt = 'u1',
}) => {
  'draft': draft ?? settingsDraft(),
  'published': settingsDraft(),
  'version': 3,
  'updated_at': updatedAt,
};

/// `PUT /settings/draft` er uttor.
Map<String, Object?> saved(Map<String, dynamic> draft, String updatedAt) => {
  'draft': draft,
  'updated_at': updatedAt,
  'warnings': <Object?>[],
};

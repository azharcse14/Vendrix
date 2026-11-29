import 'package:jaspr/jaspr.dart';
import 'package:shared/shared.dart';

import '../services/image.dart';
import '../services/locale.dart';

/// Ek request er shop ar bhasha (9.8): page ar component `Site.of(context)` diye settings, lekha ar link pay.
class Site extends InheritedComponent {
  /// `https://<host>` (canonical, OG, sitemap er absolute URL).
  final String origin;

  /// URL er bhasha (`bn`, `en`).
  final String locale;

  /// Shop er published settings (shop na pele khali, tai getter er default).
  final PublicSettings settings;

  /// UI lekha (default + shop er override).
  final Translator translator;

  /// Ei request er API (shop `Host`, bhasha, IP; 10.2).
  final CatalogRepository catalog;

  /// Chobir URL.
  final ImageUrls images;

  /// Turnstile site key (website env, 10.11 item 2).
  final String turnstileSiteKey;

  /// `POST /track` er form (10.13 item 6); GET e null.
  final ({String number, String phone})? trackForm;

  /// Admin er draft preview (11.8 item 3): upore banner.
  final bool preview;

  /// Site.
  const Site({
    required this.origin,
    required this.locale,
    required this.settings,
    required this.translator,
    required this.catalog,
    required this.images,
    required super.child,
    this.turnstileSiteKey = '',
    this.trackForm,
    this.preview = false,
    super.key,
  });

  /// Upore thaka [Site].
  static Site of(BuildContext context) => context.dependOnInheritedComponentOfExactType<Site>()!;

  /// Lekha (9.8).
  String t(String key, [Map<String, Object> args = const {}]) => translator.t(key, args);

  String get _numbers => numberLocale(locale, banglaDigits: settings.banglaDigits);

  /// Taka (poisha) shop er digit setting e (9.8).
  String taka(int poisha) => formatTaka(poisha, _numbers);

  /// Shonkhya shop er digit setting e (9.8).
  String number(int n) => formatCount(n, _numbers);

  /// Tarikh shop er timezone e (Rule 5, 9.8).
  String date(DateTime t) => formatDate(t, uiLocale: locale, banglaDigits: settings.banglaDigits);

  /// Rating (ek doshomik) shop er digit setting e.
  String rating(double r) => formatRating(r, _numbers);

  /// API error code er lekha (7.1); ochena code (URL er `?error=` o) hole `error.internal`.
  String error(String code) => t(defaultMessages['bn']!.containsKey('error.$code') ? 'error.$code' : 'error.internal');

  /// Ei bhashar link: `en` e `/en` prefix (10.1).
  String href(String path) => localePath(locale, path);

  /// Shop e `en` chalu.
  bool get hasEnglish => settings.enabledLocales.contains('en');

  @override
  bool updateShouldNotify(Site oldComponent) => false;
}

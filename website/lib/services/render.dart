import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:jaspr/dom.dart';
import 'package:jaspr/server.dart';
import 'package:shared/shared.dart';

import '../app.dart';
import '../components/site.dart';
import '../pages/status.dart';
import 'api.dart';
import 'bff.dart';
import 'cache_control.dart';
import 'config.dart';
import 'image.dart';
import 'locale.dart';
import 'preview.dart';
import 'settings_cache.dart';
import 'theme.dart';

/// Ek request er page: status, extra header ar [Site] (child = page).
typedef ResolvedPage = ({int status, Map<String, String> headers, Site site, String? css});

/// Page thik kore (10.10 item 10): shop nai → 404; bondho → 503 + `Retry-After: 3600`; API down ba onno bhul →
/// 503 error page; `locales.enabled` e `en` na thakle `/en/*` 404. Non-2xx `no-store` (`cacheControl`).
/// [draft] (preview) thakle settings oi draft (11.8 item 3); API `404` dile published ar preview cookie muche.
Future<ResolvedPage> resolvePage(
  String host,
  String path,
  Future<ShopSettings> Function(String host) settingsFor, {
  required String origin,
  required CatalogRepository Function(String locale) catalogFor,
  required ImageUrls images,
  required void Function(Object error) log,
  String turnstileSiteKey = '',
  ({String number, String phone})? trackForm,
  Future<PublicSettings> Function()? draft,
}) async {
  final locale = localeOf(path).locale;
  ResolvedPage status(int code, StatusKind kind, [Map<String, String> headers = const {}]) => (
    status: code,
    headers: headers,
    // Shop chhara: default lekha, theme na (browser er default rong).
    site: Site(
      origin: origin,
      locale: locale,
      settings: const PublicSettings({}),
      translator: Translator(locale),
      catalog: catalogFor(locale),
      images: images,
      child: StatusPage(kind),
    ),
    css: null,
  );

  final ShopSettings shop;
  try {
    shop = await settingsFor(host);
  } on ApiError catch (e) {
    if (e.code == 'shop_not_found') return status(404, StatusKind.notFound);
    if (e.code == 'shop_suspended') return status(503, StatusKind.closed, {'retry-after': '3600'});
    log(e);
    return status(503, StatusKind.error);
  } catch (e) {
    log(e);
    return status(503, StatusKind.error);
  }

  // Draft shudhu ei request er `Site` e, cache e na; translation published.
  var settings = shop.settings;
  var preview = false;
  final headers = <String, String>{};
  if (draft != null) {
    try {
      settings = await draft();
      preview = true;
    } on ApiError catch (e) {
      // 404: link purono ba staff ar owner/admin na.
      if (e.status == 404) {
        headers['set-cookie'] = previewSetCookie('', 0);
      } else {
        log('preview: $e');
      }
    } catch (e) {
      // Exception er lekhay URL (token) thakte pare.
      log('preview: ${e.runtimeType}');
    }
  }

  // Shop e `en` bondho hole `/en/*` 404, lekha Bangla e.
  final missing = locale == 'en' && !settings.enabledLocales.contains('en');
  final lang = missing ? 'bn' : locale;
  String? css;
  try {
    css = themeCss(settings);
  } catch (e) {
    // Settings 9.2 e validate hoy, tai hoy na; hole page thake, default rong.
    log(e);
  }
  return (
    status: missing ? 404 : 200,
    headers: headers,
    site: Site(
      origin: origin,
      locale: lang,
      settings: settings,
      preview: preview,
      translator: Translator(
        lang,
        overrides: shop.translations,
        onMissing: (key, l) => log('missing translation: $key ($l)'),
      ),
      catalog: catalogFor(lang),
      images: images,
      turnstileSiteKey: turnstileSiteKey,
      trackForm: trackForm,
      child: missing ? const StatusPage(StatusKind.notFound) : const App(),
    ),
    css: css,
  );
}

/// `serveApp` er handler: [resolvePage] er page `Document` e render kore status ar header boshay.
Future<Response> renderPage(
  Request request,
  RenderFunction render,
  Future<ShopSettings> Function(String host) settingsFor, {
  required Config cfg,
  required http.Client client,
  required void Function(Object error) log,
}) async {
  ({String number, String phone})? trackForm;
  // `/track` er JS chhara form nijer page e POST (10.13 item 6): BFF er moto CSRF ar body shima; Go call page e.
  if (request.method == 'POST' && isTrackPage(request.url.path)) {
    if (!sameOrigin(request.headers, request.headers['host'] ?? '')) return Response.forbidden('');
    final bytes = <int>[];
    await for (final chunk in request.read()) {
      bytes.addAll(chunk);
      if (bytes.length > maxBody) return Response(413);
    }
    try {
      final f = Uri.splitQueryString(utf8.decode(bytes));
      trackForm = (number: f['number'] ?? '', phone: f['phone'] ?? '');
    } on FormatException {
      return Response(400);
    } on ArgumentError {
      return Response(400);
    }
  }
  // Print kagoj e draft naam jabe na.
  final token = request.url.path.startsWith('print/') ? null : parseCookies(request.headers['cookie'])[previewCookie];
  final page = await resolvePage(
    request.headers['host'] ?? '',
    '/${request.url.path}',
    settingsFor,
    origin: originOf(request.headers),
    catalogFor: (locale) => CatalogRepository(apiFor(request.headers, locale, cfg, client)),
    images: ImageUrls(cfg.imageBaseUrl, resize: cfg.imageResize),
    log: log,
    turnstileSiteKey: cfg.turnstileSiteKey,
    trackForm: trackForm,
    draft: token == null
        ? null
        : () => previewDraft(token, SettingsRepository(apiFor(request.headers, 'bn', cfg, client))),
  );
  final res = await render(
    Document(
      lang: page.site.locale,
      // `<base>` CSP `base-uri 'none'` e atke; base na thakle Jaspr client script `/main.client.dart.js` (absolute) dey.
      base: null,
      viewport: 'width=device-width, initial-scale=1, viewport-fit=cover',
      head: [
        link(rel: 'stylesheet', href: '/styles.css'),
        // 9.6 v1.38: shudhu body bn 400; LCP bhalo na hole bad (U10).
        if (page.css != null)
          if (fontPreload(page.site.settings) case final f?)
            link(rel: 'preload', href: f, as: 'font', type: 'font/woff2', attributes: const {'crossorigin': ''}),
        // Raw: CSS shudhu validate kora rong/font/radius theke (`cssVariables`), `</style>` ashte pare na.
        if (page.css != null) Component.element(tag: 'style', children: [RawText(page.css!)]),
      ],
      body: page.site,
    ),
  );
  if (request.url.path.startsWith('print/')) return _noClientScript(res, page);
  if (page.status == 200 && page.headers.isEmpty) return res;
  // Router er 404 (`NotFound`) render e status dey; tai shudhu 200 hole amader status boshe.
  return Response(
    res.statusCode == 200 ? page.status : res.statusCode,
    body: res.read(),
    headers: {...res.headersAll, ...page.headers},
  );
}

// Jaspr protiti page e client script dey; print page e JS na (10.1 token page, 11.6), tai tag bad.
final _clientScript = RegExp(r'<script src="/[^"]*\.client\.dart\.js" defer></script>');

Future<Response> _noClientScript(Response res, ResolvedPage page) async {
  final html = (await res.readAsString()).replaceAll(_clientScript, '');
  return Response(
    res.statusCode == 200 ? page.status : res.statusCode,
    body: html,
    headers: {...res.headersAll, ...page.headers}..removeWhere((k, _) => k.toLowerCase() == 'content-length'),
  );
}

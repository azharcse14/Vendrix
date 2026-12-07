import 'package:shared/validation/gateway.dart';
import 'package:shelf/shelf.dart';

import 'bff.dart';
import 'cache_control.dart';
import 'locale.dart';
import 'preview.dart';

const _turnstile = 'https://challenges.cloudflare.com';

// Turnstile widget thaka page (10.11 item 3, 10.13 item 2, 10.16 item 5).
const _turnstilePages = {'/login', '/checkout', '/complaint'};

// Pay form er page (10.15 item 4): `303` er por gateway te jawa o `form-action` dhore.
final _payPages = RegExp(r'^/order/[A-Za-z0-9_-]+(/done)?$');

/// Security header (12.2 Website 3, 10.10 item 7): protiti response e. Inline script nai (Jaspr client
/// `<script src>`, JSON-LD execute hoy na), tai `script-src 'self'`; `style-src 'unsafe-inline'` theme er
/// `:root` `<style>` er jonno (rong/font validate kora). Turnstile shudhu `/login`, `/checkout`, `/complaint` e (10.11
/// item 3, 10.13 item 2, 10.16 item 5); token page ar draft preview e `no-referrer` ar `X-Robots-Tag: noindex` (10.1, 10.4 item 7, 11.8
/// item 3); gateway `form-action` shudhu order ar done page e (10.15 item 4); HSTS M12 e (Caddy).
Middleware securityHeaders(Uri imageBase) {
  String csp({bool turnstile = false, bool pay = false}) => [
    "default-src 'self'",
    turnstile ? "script-src 'self' $_turnstile" : "script-src 'self'",
    if (turnstile) 'frame-src $_turnstile',
    "style-src 'self' 'unsafe-inline'",
    "img-src 'self' ${imageBase.origin} data:",
    "font-src 'self'",
    "connect-src 'self'",
    "base-uri 'none'",
    ["form-action 'self'", if (pay) ...gatewayOrigins].join(' '),
    "frame-ancestors 'none'",
  ].join('; ');
  final plain = csp(), login = csp(turnstile: true), pay = csp(pay: true);
  return (inner) => (request) async {
    // URL er token Referer e onno site e na jay (10.1); draft preview index o hoy na (11.8 item 3).
    final private =
        isTokenPage(request.url.path) ||
        request.url.path == '_/preview' ||
        parseCookies(request.headers['cookie']).containsKey(previewCookie);
    final path = localeOf('/${request.url.path}').path;
    return (await inner(request)).change(
      headers: {
        'x-content-type-options': 'nosniff',
        'referrer-policy': private ? 'no-referrer' : 'strict-origin-when-cross-origin',
        if (private) 'x-robots-tag': 'noindex',
        // dart:io er default `SAMEORIGIN` er bodole; CSP er frame-ancestors er sathe mile.
        'x-frame-options': 'DENY',
        'content-security-policy': _turnstilePages.contains(path)
            ? login
            : _payPages.hasMatch(path)
            ? pay
            : plain,
      },
    );
  };
}

import 'package:shared/shared.dart';
import 'package:shelf/shelf.dart';

/// Admin er draft preview er cookie (10.3, 11.8 item 3).
const previewCookie = 'preview';

// Go er token `base64url.base64url`; onno okkhor cookie header bhangte pare.
final _token = RegExp(r'^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$');

bool _valid(String token) => token.length <= 512 && _token.hasMatch(token);

/// `Set-Cookie` (10.3): 30 minute, token er meyader soman; [maxAge] 0 hole muche.
String previewSetCookie(String token, [int maxAge = 1800]) =>
    '$previewCookie=$token; HttpOnly; Secure; SameSite=Lax; Path=/; Max-Age=$maxAge';

/// `GET /_/preview`: `?token=` cookie boshay, `?off=1` muche; shob shomoy `303 /` (URL e token thake na). Token
/// verify API-i kore (draft anar shomoy), ekhane shudhu format.
Response previewEntry(Request request) {
  // Bhul UTF-8 query shelf `Request` banatei atkay, tai ekhane throw hoy na.
  final q = request.url.queryParameters;
  final cookie = q['off'] == '1'
      ? previewSetCookie('', 0)
      : switch (q['token']) {
          final t? when _valid(t) => previewSetCookie(t),
          _ => null,
        };
  return Response(303, headers: {'location': '/', 'cache-control': 'no-store', 'set-cookie': ?cookie});
}

/// Draft settings, [SettingsCache] chhara; bhul format API te jay na, API er `404` er moto.
Future<PublicSettings> previewDraft(String token, SettingsRepository repo) async =>
    _valid(token) ? repo.preview(token) : throw const ApiError(404, 'not_found');

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:shared/shared.dart';

import '../auth/auth_bloc.dart';

/// `#RRGGBB` (deriveTokens) → opaque Color.
Color hexColor(String hex) =>
    Color(int.parse('FF${hex.substring(1)}', radix: 16));

// Latin NotoSans, Bangla okkhor NotoSansBengali (duitai asset; CanvasKit CDN theke font na ane).
const _fallback = ['NotoSans', 'NotoSansBengali'];

/// 9.6 er font naam → asset family. `NotoSansBengali` pubspec er `fonts:` e age thekei.
String fontFamilyOf(String name) => name.replaceAll(' ', '');

// Ek file wala gulo variable font (`wght` axis e Regular theke Bold); Tiro Bangla r shudhu 400 (9.6).
const _fontFiles = {
  'HindSiliguri': ['HindSiliguri-Regular', 'HindSiliguri-Bold'],
  'BalooDa2': ['BalooDa2'],
  'TiroBangla': ['TiroBangla-Regular'],
  'NotoSerifBengali': ['NotoSerifBengali'],
  'AnekBangla': ['AnekBangla'],
};

Future<void>? _fonts;

/// Theme editor er font. `pubspec` er `fonts:` e na, jate admin er prothom load bhari na hoy (11.8 item 10);
/// ekbar-i load, bhul hole porer dake abar.
Future<void> loadThemeFonts([AssetBundle? bundle]) =>
    _fonts ??= _load(bundle ?? rootBundle).onError<Object>((e, st) {
      _fonts = null;
      Error.throwWithStackTrace(e, st);
    });

Future<void> _load(AssetBundle bundle) => Future.wait([
  for (final MapEntry(key: family, value: files) in _fontFiles.entries)
    _loadFamily(bundle, family, files),
]);

Future<void> _loadFamily(
  AssetBundle bundle,
  String family,
  List<String> files,
) async {
  final loader = FontLoader(family);
  for (final f in files) {
    // ek ek kore await: asset SynchronousFuture hole Future.wait khali list dey (font chupchap load hoy na),
    // ar `FontLoader.load` porer file er bhul dhore na
    final bytes = await bundle.load('assets/theme_fonts/$f.ttf');
    loader.addFont(Future.value(bytes));
  }
  await loader.load();
}

/// 9.7: token theke `ThemeData`. Font na dile admin er nijer font.
ThemeData buildTheme(
  Map<String, String> tokens, {
  double radius = 14,
  String? headingFont,
  String? bodyFont,
}) {
  final t = tokens.map((k, v) => MapEntry(k, hexColor(v)));
  final heading = headingFont == null
      ? null
      : TextStyle(fontFamily: fontFamilyOf(headingFont));
  final shape = RoundedRectangleBorder(
    borderRadius: BorderRadius.circular(radius),
  );
  return ThemeData(
    colorScheme: ColorScheme.light(
      primary: t['primary']!,
      onPrimary: t['on-primary']!,
      secondary: t['accent']!,
      onSecondary: t['on-accent']!,
      // selected chip, rail indicator (9.5); na dile Material accent boshay
      secondaryContainer: t['tint'],
      onSecondaryContainer: t['text'],
      surface: t['background']!,
      onSurface: t['text']!,
      onSurfaceVariant: t['text-muted']!,
      outline: t['border']!,
      error: t['danger']!,
    ),
    scaffoldBackgroundColor: t['background'],
    fontFamily: fontFamilyOf(bodyFont ?? 'NotoSans'),
    fontFamilyFallback: _fallback,
    textTheme: TextTheme(
      displaySmall: heading,
      headlineLarge: heading,
      headlineMedium: heading,
      headlineSmall: heading,
      titleLarge: heading,
    ),
    cardTheme: CardThemeData(color: t['surface'], shape: shape),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        shape: shape,
        minimumSize: const Size(64, 48), // 11.5: phone e boro button
      ),
    ),
    inputDecorationTheme: InputDecorationTheme(
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(radius)),
    ),
  );
}

/// App er theme (11.3): login er por shop er published theme (`/api/admin/me`, 11.8 item 10); na thakle ba
/// logout e organic preset.
class ThemeCubit extends Cubit<ThemeData> {
  final Future<void> Function() loadFonts;
  StreamSubscription<AuthState>? _sub;

  ThemeCubit({AuthBloc? auth, this.loadFonts = loadThemeFonts})
    : super(_preset()) {
    if (auth == null) return;
    // app chalur age-i session check hoy, tai ekhonkar state o
    _apply(auth.state);
    _sub = auth.stream.listen(_apply);
  }

  static ThemeData _preset() => buildTheme(deriveTokens(organicColors));

  void _apply(AuthState s) {
    final shop = s is Authenticated ? s.staff.shop : null;
    // adhura ba bhul rong e `deriveTokens` throw kore
    if (shop == null || !colorKeys.every((k) => isHexColor(shop.colors[k]))) {
      return emit(_preset());
    }
    final fonts = [shop.headingFont, shop.bodyFont];
    // file na lagle (pubspec er font) load na; fail hole fallback font, porer login e abar
    if (fonts.map(fontFamilyOf).any(_fontFiles.containsKey)) {
      unawaited(
        loadFonts().catchError((Object e) => debugPrint('theme font load: $e')),
      );
    }
    emit(
      buildTheme(
        deriveTokens(shop.colors),
        radius: shop.radius.toDouble(),
        headingFont: shop.headingFont,
        bodyFont: shop.bodyFont,
      ),
    );
  }

  @override
  Future<void> close() {
    _sub?.cancel();
    return super.close();
  }
}

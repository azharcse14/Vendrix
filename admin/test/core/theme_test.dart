import 'dart:io';

import 'package:admin/core/theme/theme_cubit.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared/shared.dart';

class _NoAssets extends CachingAssetBundle {
  @override
  Future<ByteData> load(String key) async => throw FlutterError('$key nai');
}

class _Recording extends CachingAssetBundle {
  final keys = <String>[];

  @override
  Future<ByteData> load(String key) {
    keys.add(key);
    return rootBundle.load(key);
  }
}

double _width(String family) {
  final p = TextPainter(
    text: TextSpan(
      text: 'Hello',
      style: TextStyle(fontFamily: family, fontSize: 40),
    ),
    textDirection: TextDirection.ltr,
  )..layout();
  return p.width;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  // 9.5: selected chip ar rail indicator `tint`, accent (shorshe) na.
  test('secondaryContainer = tint, tar upor text', () {
    final s = ThemeCubit().state.colorScheme;
    expect(s.secondaryContainer.toARGB32(), 0xFFE3EED3);
    expect(s.onSecondaryContainer.toARGB32(), 0xFF3B2A1A);
  });

  test('shop er heading font, body font ar radius (9.7)', () {
    final t = buildTheme(
      deriveTokens(organicColors),
      radius: 2,
      headingFont: 'Noto Serif Bengali',
      bodyFont: 'Hind Siliguri',
    );
    for (final s in [
      t.textTheme.displaySmall,
      t.textTheme.headlineLarge,
      t.textTheme.headlineMedium,
      t.textTheme.headlineSmall,
      t.textTheme.titleLarge,
    ]) {
      expect(s!.fontFamily, 'NotoSerifBengali');
      expect(s.fontFamilyFallback, contains('NotoSansBengali'));
    }
    expect(t.textTheme.bodyMedium!.fontFamily, 'HindSiliguri');
    // Latin na pele CDN na, asset NotoSans
    expect(t.textTheme.bodyMedium!.fontFamilyFallback, contains('NotoSans'));
    expect(
      t.cardTheme.shape,
      RoundedRectangleBorder(borderRadius: BorderRadius.circular(2)),
    );
  });

  test('font na dile admin er NotoSans', () {
    final t = ThemeCubit().state.textTheme;
    expect(t.bodyMedium!.fontFamily, 'NotoSans');
    expect(t.titleLarge!.fontFamily, 'NotoSans');
  });

  // 11.8 item 10: login e shudhu shop er family. Cache global, tai "shob load" test er age.
  test('loadThemeFonts: deya family r file-i, ekbar', () async {
    final bundle = _Recording();
    const shop = ['Baloo Da 2', 'Noto Sans Bengali', 'Baloo Da 2'];
    await loadThemeFonts(shop, bundle);
    await loadThemeFonts(shop, bundle);
    expect(bundle.keys, ['assets/theme_fonts/BalooDa2.ttf']);
  });

  // 11.8 item 10: load fail hole pore abar cheshta; safol hole 6 font er asset
  test('loadThemeFonts: asset na thakle bhul, abar cheshtay load', () async {
    await expectLater(
      loadThemeFonts(null, _NoAssets()),
      throwsA(isA<FlutterError>()),
    );
    await loadThemeFonts();
    // engine e register na hole ochena family r moto test font er prostho
    final missing = _width('nai');
    for (final f in themeFonts.map(fontFamilyOf)) {
      // pubspec er `fonts:` er ta, test e load hoy na
      if (f == 'NotoSansBengali') continue;
      expect(_width(f), isNot(missing), reason: f);
    }
  });

  test('font asset pubspec er fonts: e na, OFL shoho (11.8 item 10)', () {
    final pubspec = File('pubspec.yaml').readAsStringSync();
    expect(pubspec, contains('- assets/theme_fonts/'));
    expect(
      pubspec.substring(pubspec.indexOf('\n  fonts:')),
      isNot(contains('theme_fonts/')),
    );
    for (final f in themeFonts) {
      final family = fontFamilyOf(f);
      // Noto Sans Bengali admin er nijer font (assets/fonts, OFL.txt)
      if (family == 'NotoSansBengali') continue;
      final license = File('assets/theme_fonts/OFL-$family.txt');
      expect(
        license.readAsStringSync(),
        contains('SIL Open Font License'),
        reason: f,
      );
    }
  });
}

import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:shared/shared.dart';

// Browser tab ar install er naam Flutter er default na (M7b Safari proman e paoa).
void main() {
  test('web/index.html ar manifest e admin er naam', () {
    final html = File('web/index.html').readAsStringSync();
    final manifest = File('web/manifest.json').readAsStringSync();
    expect(html, contains('<title>Vendrix Admin</title>'));
    for (final s in [html, manifest]) {
      expect(s, isNot(contains('A new Flutter project')));
      expect(s, isNot(contains('vendrix_admin')));
    }
  });

  test('manifest er rong organic preset, icon Flutter er default na (9.4)', () {
    final m = jsonDecode(
      File('web/manifest.json').readAsStringSync(),
    ) as Map<String, dynamic>;
    expect(m['theme_color'], organicColors['primary']);
    expect(m['background_color'], organicColors['background']);
    // flutter create er default file er size
    for (final (path, flutterDefault) in [
      ('web/favicon.png', 917),
      ('web/icons/Icon-192.png', 5292),
      ('web/icons/Icon-512.png', 8252),
      ('web/icons/Icon-maskable-192.png', 5594),
      ('web/icons/Icon-maskable-512.png', 20998),
    ]) {
      expect(File(path).lengthSync(), isNot(flutterDefault), reason: path);
    }
  });
}

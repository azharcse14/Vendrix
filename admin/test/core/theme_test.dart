import 'package:admin/core/theme/theme_cubit.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  // 9.5: selected chip ar rail indicator `tint`, accent (shorshe) na.
  test('secondaryContainer = tint, tar upor text', () {
    final s = ThemeCubit().state.colorScheme;
    expect(s.secondaryContainer.toARGB32(), 0xFFE3EED3);
    expect(s.onSecondaryContainer.toARGB32(), 0xFF3B2A1A);
  });
}

import 'dart:io';

import 'package:admin/core/l10n/locale_cubit.dart';
import 'package:admin/features/audit/bloc/audit_cubit.dart';
import 'package:admin/features/audit/pages/audit_page.dart';
import 'package:admin/features/inventory/bloc/variant_stock_cubit.dart';
import 'package:admin/features/inventory/pages/variant_stock_page.dart';
import 'package:admin/features/packing/bloc/pick_list_cubit.dart';
import 'package:admin/features/packing/pages/packing_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';

import '../features/audit/audit_test.dart' show auditJson;
import '../features/inventory/inventory_test.dart' show batchJson, movementJson;
import '../features/packing/packing_test.dart' show pickList;
import '../helpers.dart';

void main() {
  testWidgets('din locale er lekhay, raw 2026-11-17 na (9.8)', (tester) async {
    final api = FakeApi({
      'GET /api/admin/packing/pick-list': [json(200, pickList)],
    });
    await pumpPage(
      tester,
      BlocProvider(
        create: (_) => PickListCubit(api.orders, (_) {})..load(),
        child: const PackingPage(),
      ),
      locale: 'en',
    );
    expect(find.text('17 November 2026'), findsOneWidget);
  });

  testWidgets('batch er meyad locale er lekhay', (tester) async {
    final api = FakeApi({
      'GET /api/admin/variants/3/batches': [
        json(200, page([batchJson(1)])),
      ],
      'GET /api/admin/inventory/movements': [
        json(200, page([movementJson(1)])),
      ],
    });
    await pumpPage(
      tester,
      BlocProvider(
        create: (_) => VariantStockCubit(api.inventory, 3)..load(),
        child: const VariantStockPage(),
      ),
      locale: 'en',
    );
    expect(find.textContaining('1 December 2026'), findsOneWidget);
    expect(find.textContaining('2026-12-01'), findsNothing);
  });

  testWidgets('audit e shomoy shoho (shop timezone)', (tester) async {
    final api = FakeApi({
      'GET /api/admin/audit-logs': [
        json(200, page([auditJson(1)])),
      ],
    });
    await pumpPage(
      tester,
      BlocProvider(
        create: (_) => AuditCubit(api.audit)..load(),
        child: const AuditPage(),
      ),
      locale: 'en',
    );
    expect(find.textContaining('10:00'), findsOneWidget); // 04:00Z + 6
  });

  testWidgets('en plural: 1 order, 2 orders; Used 1 time (9.8)', (
    tester,
  ) async {
    await pumpPage(
      tester,
      Builder(
        builder: (context) => Column(
          children: [
            for (final n in [1, 2]) ...[
              Text(context.plural('admin.customer.orders', n, {'amount': 'x'})),
              Text(context.plural('admin.coupon.used', n)),
            ],
          ],
        ),
      ),
      locale: 'en',
    );
    for (final s in [
      '1 order · x',
      '2 orders · x',
      'Used 1 time',
      'Used 2 times',
    ]) {
      expect(find.text(s), findsOneWidget);
    }
  });

  test('form er shonkhya parseCount diye (Bangla digit)', () {
    final bad = [
      for (final f in Directory('lib/features').listSync(recursive: true))
        if (f is File &&
            RegExp(r'(pages|widgets)/').hasMatch(f.path) &&
            RegExp(r'int\.(try)?[pP]arse').hasMatch(f.readAsStringSync()))
          f.path,
    ];
    expect(bad, isEmpty);
  });

  test('tarikh er hint translation key theke (Rule 4)', () {
    final bad = [
      for (final f in Directory('lib/features').listSync(recursive: true))
        if (f is File && f.readAsStringSync().contains("'YYYY-MM-DD'")) f.path,
    ];
    expect(bad, isEmpty);
  });
}

import 'package:admin/features/audit/bloc/audit_cubit.dart';
import 'package:admin/features/audit/pages/audit_page.dart';
import 'package:admin/features/customers/bloc/customers_cubit.dart';
import 'package:admin/features/customers/pages/customers_page.dart';
import 'package:admin/features/inventory/bloc/inventory_list_cubit.dart';
import 'package:admin/features/inventory/pages/inventory_page.dart';
import 'package:admin/features/orders/bloc/order_detail_cubit.dart';
import 'package:admin/features/orders/pages/order_detail_page.dart';
import 'package:admin/features/shipments/bloc/shipments_cubit.dart';
import 'package:admin/features/shipments/pages/shipments_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared/shared.dart';

import '../features/audit/audit_test.dart' show auditJson;
import '../features/customers/customers_test.dart' show customerJson;
import '../features/inventory/inventory_test.dart' show variantRow;
import '../features/shipments/shipments_test.dart' show row;
import '../helpers.dart';

const phone = Size(360, 560);

Future<void> scrollTo(WidgetTester tester, Finder f) async {
  FocusManager.instance.primaryFocus?.unfocus();
  await tester.pumpAndSettle();
  await tester.scrollUntilVisible(
    f,
    200,
    scrollable: find.byType(Scrollable).first,
  );
  await tester.ensureVisible(f);
  await tester.pumpAndSettle();
}

final forbidden = const Translator('bn').t('error.forbidden');

void main() {
  // 11.5: niche er button er bhul upore scroll na korei dekha jay.
  testWidgets('order detail: niche er button er bhul chokhe pore', (
    tester,
  ) async {
    final api = FakeApi({
      'GET /api/admin/orders/1': [
        json(
          200,
          orderJson(
            1,
            status: 'confirmed',
            fulfillments: [fulfillmentJson(10, status: 'packed')],
          ),
        ),
      ],
      'POST /api/admin/orders/1/notes': [err(403, 'forbidden')],
    });
    await pumpPage(
      tester,
      BlocProvider(
        create: (_) => OrderDetailCubit(api.orders, (_) {}, 1)..load(),
        child: const OrderDetailPage(),
      ),
      size: phone,
    );
    await scrollTo(tester, find.byKey(const Key('order.add_note')));
    await tester.tap(find.byKey(const Key('order.add_note')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('note.field')), 'x');
    await tester.tap(find.byKey(const Key('note.submit')));
    await tester.pumpAndSettle();
    expect(find.text(forbidden).hitTestable(), findsOneWidget);
  });

  testWidgets('shipments: niche er row er bhul chokhe pore', (tester) async {
    final api = FakeApi({
      'GET /api/admin/fulfillments': [
        json(200, page([for (var i = 1; i <= 8; i++) row(i, 'packed')])),
        json(200, page([])),
      ],
      'POST /api/admin/fulfillments/8/shipments': [err(403, 'forbidden')],
    });
    await pumpPage(
      tester,
      BlocProvider(
        create: (_) => ShipmentsCubit(api.orders)..load(),
        child: const ShipmentsPage(),
      ),
      size: phone,
    );
    await scrollTo(tester, find.byKey(const Key('ship.8')));
    await tester.tap(find.byKey(const Key('ship.8')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('ship.submit')));
    await tester.pumpAndSettle();
    expect(find.text(forbidden).hitTestable(), findsOneWidget);
  });

  // Lazy list e screen er baire gele field unmount hoye lekha muchto, filter chalu thakto.
  final cases = <(String, String, Key, Widget Function(FakeApi))>[
    (
      'audit',
      'GET /api/admin/audit-logs',
      const Key('audit.action'),
      (api) => BlocProvider(
        create: (_) => AuditCubit(api.audit)..load(),
        child: const AuditPage(),
      ),
    ),
    (
      'customers',
      'GET /api/admin/customers',
      const Key('customers.search'),
      (api) => BlocProvider(
        create: (_) => CustomersCubit(api.customers)..load(),
        child: const CustomersPage(),
      ),
    ),
    (
      'inventory',
      'GET /api/admin/inventory/variants',
      const Key('inventory.search'),
      (api) => BlocProvider(
        create: (_) => InventoryListCubit(api.inventory)..load(),
        child: const InventoryPage(),
      ),
    ),
  ];
  for (final (name, route, key, build) in cases) {
    testWidgets('$name: scroll korle filter er lekha muche na', (tester) async {
      final item = switch (name) {
        'audit' => auditJson,
        'customers' => customerJson,
        _ => variantRow,
      };
      final api = FakeApi({
        route: [
          json(200, page([for (var i = 1; i <= 20; i++) item(i)])),
        ],
      });
      await pumpPage(tester, build(api), size: phone);
      await tester.enterText(find.byKey(key), 'rahim');
      FocusManager.instance.primaryFocus?.unfocus();
      await tester.pumpAndSettle();
      final list = find.byType(Scrollable).first;
      await tester.drag(list, const Offset(0, -5000));
      await tester.pumpAndSettle();
      await tester.drag(list, const Offset(0, 5000));
      await tester.pumpAndSettle();
      expect(
        find.descendant(of: find.byKey(key), matching: find.text('rahim')),
        findsOneWidget,
      );
    });
  }
}

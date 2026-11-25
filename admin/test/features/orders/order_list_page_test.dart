import 'package:admin/features/orders/bloc/order_list_bloc.dart';
import 'package:admin/features/orders/pages/order_list_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';

import '../../helpers.dart';

void main() {
  for (final (w, locale) in [(360.0, 'bn'), (360.0, 'en'), (1280.0, 'bn')]) {
    testWidgets(
      'order list ${w.toInt()}px $locale: overflow nai, risk chip, phone link',
      (tester) async {
        final api = FakeApi({
          'GET /api/admin/orders': [
            json(
              200,
              page([
                orderJson(1, risk: ['cod_high_amount', 'many_orders']),
                orderJson(2, status: 'confirmed'),
              ], total: 30),
            ),
          ],
        });
        await pumpPage(
          tester,
          BlocProvider(
            create: (_) => OrderListBloc(api.orders)..add(OrderListStarted()),
            child: const OrderListPage(),
          ),
          size: Size(w, 800),
          locale: locale,
        );
        expect(tester.takeException(), isNull);
        expect(find.text('SB-1'), findsOneWidget);
        expect(
          find.byKey(const Key('order.1.risk.cod_high_amount')),
          findsOneWidget,
        );
        expect(find.byKey(const Key('order.1.call')), findsOneWidget);
        expect(find.byKey(const Key('orders.next')), findsOneWidget);
        await tester.tap(find.byKey(const Key('order.1.call')));
        expect(openedUrls, ['tel:+8801711000001']);
      },
    );
  }

  testWidgets('tab bodlale bloc e OrderTabSelected', (tester) async {
    final api = FakeApi({
      'GET /api/admin/orders': [json(200, page([]))],
    });
    await pumpPage(
      tester,
      BlocProvider(
        create: (_) => OrderListBloc(api.orders)..add(OrderListStarted()),
        child: const OrderListPage(),
      ),
      size: const Size(360, 800),
    );
    await tester.tap(find.byKey(const Key('orders.tab.awaiting_confirm')));
    await tester.pumpAndSettle();
    expect(api.calls.last, 'GET /api/admin/orders?tab=awaiting_confirm&page=1');
  });

  // 11.4: "confirm er opekkhay" (COD pending) ar "deadline kache" (< 24h, shesh hoyni) card e chinho.
  testWidgets('card e deadline; 24h er bhetore ar COD pending e badge', (
    tester,
  ) async {
    String inHours(int h) =>
        DateTime.now().toUtc().add(Duration(hours: h)).toIso8601String();
    Map<String, Object?> order(
      int id, {
      String status = 'confirmed',
      String method = 'cod',
      String? deadline,
    }) => {
      ...orderJson(id, status: status, method: method),
      'delivery_deadline': deadline,
    };
    final api = FakeApi({
      'GET /api/admin/orders': [
        json(
          200,
          page([
            order(1, deadline: inHours(5)),
            order(2, deadline: inHours(72)),
            order(3, status: 'delivered', deadline: inHours(-5)),
            order(4, status: 'pending'),
            order(5, status: 'pending', method: 'sslcommerz'),
            order(6, deadline: inHours(-5)), // periye geche
          ]),
        ),
      ],
    });
    await pumpPage(
      tester,
      BlocProvider(
        create: (_) => OrderListBloc(api.orders)..add(OrderListStarted()),
        child: const OrderListPage(),
      ),
      size: const Size(360, 3000),
      locale: 'en',
    );
    expect(tester.takeException(), isNull);
    expect(find.textContaining('Delivery by'), findsNWidgets(4)); // 1, 2, 3, 6
    Finder badge(int id, String k) => find.byKey(Key('order.$id.$k'));
    for (final (id, deadline, confirm) in [
      (1, true, false),
      (2, false, false),
      (3, false, false),
      (4, false, true),
      (5, false, false),
      (6, true, false),
    ]) {
      expect(
        badge(id, 'deadline_soon'),
        deadline ? findsOneWidget : findsNothing,
        reason: '$id',
      );
      expect(
        badge(id, 'awaiting_confirm'),
        confirm ? findsOneWidget : findsNothing,
        reason: '$id',
      );
    }
  });

  testWidgets('360px tarikh filter: bhul din e GET na; thik hole from/to', (
    tester,
  ) async {
    final api = FakeApi({
      'GET /api/admin/orders': [json(200, page([]))],
    });
    await pumpPage(
      tester,
      BlocProvider(
        create: (_) => OrderListBloc(api.orders)..add(OrderListStarted()),
        child: const OrderListPage(),
      ),
      size: const Size(360, 800),
    );
    expect(tester.takeException(), isNull);
    await tester.enterText(find.byKey(const Key('orders.from')), '2026-13-40');
    await tester.tap(find.byKey(const Key('orders.dates')));
    await tester.pumpAndSettle();
    expect(api.calls, hasLength(1));
    await tester.enterText(find.byKey(const Key('orders.from')), '2026-11-01');
    await tester.enterText(find.byKey(const Key('orders.to')), '2026-11-17');
    await tester.tap(find.byKey(const Key('orders.dates')));
    await tester.pumpAndSettle();
    expect(
      api.calls.last,
      'GET /api/admin/orders?from=2026-11-01&to=2026-11-17&page=1',
    );
  });
}

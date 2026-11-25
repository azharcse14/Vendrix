import 'dart:async';
import 'dart:io';

import 'package:admin/features/dashboard/bloc/dashboard_cubit.dart';
import 'package:admin/features/orders/bloc/order_list_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/testing.dart';
import 'package:shared/shared.dart';

import '../helpers.dart';

void main() {
  test('load er majhe page chharle (close) emit StateError na', () async {
    final api = FakeApi({}); // 404 → ApiError → emit
    final c = DashboardCubit(DashboardRepository(api.client));
    final f = c.load();
    await c.close();
    await expectLater(f, completes);
  });

  test('shob cubit SafeEmit use kore', () {
    final bad = [
      for (final f in Directory('lib/features').listSync(recursive: true))
        if (f is File &&
            RegExp(r'extends Cubit<\w+>(?!\s+with SafeEmit)')
                .hasMatch(f.readAsStringSync()))
          f.path,
    ];
    expect(bad, isEmpty);
  });

  // Bloc er event ekshathe chole: dhir purono uttor notun filter ke dhakbe na.
  test('order list: purono tab er dhir uttor fele dey', () async {
    final slow = Completer<void>();
    final repo = AdminOrderRepository(
      ApiClient(
        Uri.parse('https://api.test'),
        MockClient((req) async {
          if (req.url.queryParameters['status'] == 'packed') await slow.future;
          final id = req.url.queryParameters['status'] == 'packed' ? 1 : 2;
          return json(200, page([orderJson(id)]));
        }),
      ),
    );
    final b = OrderListBloc(repo)..add(OrderTabSelected('packed'));
    await Future<void>.delayed(Duration.zero);
    b.add(OrderTabSelected('pending'));
    await b.stream.firstWhere((s) => s is OrderListLoaded);
    slow.complete();
    await Future<void>.delayed(const Duration(milliseconds: 20));
    final s = b.state as OrderListLoaded;
    expect(s.filter.tab, 'pending');
    expect(s.page.items.single.id, 2);
    await b.close();
  });
}

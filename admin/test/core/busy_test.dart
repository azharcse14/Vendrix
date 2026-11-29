import 'dart:async';

import 'package:admin/features/coupons/bloc/coupons_cubit.dart';
import 'package:admin/features/customers/bloc/customers_cubit.dart';
import 'package:admin/features/inventory/bloc/variant_stock_cubit.dart';
import 'package:admin/features/orders/bloc/order_detail_cubit.dart';
import 'package:admin/features/shipments/bloc/shipments_cubit.dart';
import 'package:admin/features/staff/bloc/staff_cubit.dart';
import 'package:admin/features/zones/bloc/zones_cubit.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/testing.dart';
import 'package:shared/shared.dart';

import '../helpers.dart';

/// GET khali page (ba [getGate] khulle); onno anurodh [writeGate] porjonto atke, tarpor 500.
class _Server {
  final writeGate = Completer<void>();
  Completer<void>? getGate;
  var getStatus = 200;
  var gets = 0, writes = 0;

  late final api = ApiClient(
    Uri.parse('https://api.test'),
    MockClient((req) async {
      if (req.method != 'GET') {
        writes++;
        await writeGate.future;
        return err(500, 'internal');
      }
      gets++;
      final gate = getGate, status = getStatus;
      if (gate != null) await gate.future;
      return status == 200 ? json(200, page([])) : err(status, 'internal');
    }),
  );
}

typedef _Screen = ({
  Future<void> Function() load,
  Future<void> Function() act,

  /// Kaj cholar majhe UI theke ja ja load dake.
  List<Future<void> Function()> reloads,

  /// null = Loaded na.
  bool? Function() busy,
});

final _screens = <String, _Screen Function(ApiClient)>{
  'coupons': (api) {
    final c = CouponsCubit(AdminCouponRepository(api));
    return (
      load: c.load,
      act: () => c.setActive(1, false),
      reloads: [() => c.load(2)],
      busy: () => switch (c.state) {
        CouponsLoaded s => s.busy,
        _ => null,
      },
    );
  },
  'zones': (api) {
    final c = ZonesCubit(AdminZoneRepository(api));
    return (
      load: c.load,
      act: () => c.save(1, {}),
      reloads: [() => c.load(2)],
      busy: () => switch (c.state) {
        ZonesLoaded s => s.busy,
        _ => null,
      },
    );
  },
  'customers': (api) {
    final c = CustomersCubit(AdminCustomerRepository(api));
    return (
      load: c.load,
      act: () => c.unblock('+8801711000001'),
      reloads: [
        () => c.load(2),
        () => c.search('rahim'),
        () => c.tab(blocked: true),
      ],
      busy: () => switch (c.state) {
        CustomersLoaded s => s.busy,
        _ => null,
      },
    );
  },
  'shipments': (api) {
    final c = ShipmentsCubit(AdminOrderRepository(api));
    return (
      load: c.load,
      act: () => c.updateShipment(1, 'delivered'),
      reloads: [c.load], // pull-to-refresh
      busy: () => switch (c.state) {
        ShipmentsLoaded s => s.busy,
        _ => null,
      },
    );
  },
  'staff': (api) {
    final c = StaffCubit(StaffRepository(api));
    return (
      load: c.load,
      act: () => c.update(2, isActive: false),
      reloads: [() => c.load(2)],
      busy: () => switch (c.state) {
        StaffLoaded s => s.busy,
        _ => null,
      },
    );
  },
  'stock': (api) {
    final c = VariantStockCubit(InventoryRepository(api), 3);
    return (
      load: c.load,
      act: () => c.addBatch(5),
      reloads: [() => c.load(batches: 2)],
      busy: () => switch (c.state) {
        VariantStockLoaded s => s.busy,
        _ => null,
      },
    );
  },
};

void main() {
  // busy muche gele button abar chalu, ekoi anurodh duibar jay.
  for (final MapEntry(key: name, value: make) in _screens.entries) {
    test('$name: kaj cholar majhe load na, busy thake', () async {
      final server = _Server();
      final s = make(server.api);
      await s.load();
      final f = s.act();
      final gets = server.gets;
      for (final reload in s.reloads) {
        await reload();
        expect(s.busy(), isTrue);
      }
      expect(server.gets, gets);
      server.writeGate.complete();
      await f;
      expect(server.writes, 1);
    });

    for (final status in [200, 500]) {
      test('$name: kaj er ager cholti load ($status) busy muche na', () async {
        final server = _Server();
        final s = make(server.api);
        await s.load();
        final gate = server.getGate = Completer<void>();
        server.getStatus = status;
        final slow = s.reloads.first();
        final f = s.act();
        gate.complete();
        await slow;
        expect(s.busy(), isTrue);
        await s.act(); // dubar na
        server.writeGate.complete();
        await f;
        expect(s.busy(), isFalse);
        expect(server.writes, 1);
      });
    }
  }

  test('order detail: print er bhul cholti kaj er busy muche na', () async {
    final gate = Completer<void>();
    var notes = 0;
    final c = OrderDetailCubit(
      AdminOrderRepository(
        ApiClient(
          Uri.parse('https://api.test'),
          MockClient((req) async {
            if (req.method == 'GET') return json(200, orderJson(1));
            if (req.url.path.endsWith('/print-links')) {
              return err(500, 'internal');
            }
            notes++;
            await gate.future;
            return err(500, 'internal');
          }),
        ),
      ),
      (_) {},
      1,
    );
    await c.load();
    final f = c.addNote('call korechi');
    c.print('invoice');
    await Future<void>.delayed(const Duration(milliseconds: 20));
    final s = c.state as OrderDetailLoaded;
    expect(s.error?.code, 'internal');
    expect(s.busy, isTrue);
    await c.addNote('call korechi');
    gate.complete();
    await f;
    expect(notes, 1);
  });
}

import 'package:bloc/bloc.dart';
import 'package:shared/shared.dart';

/// Order list er tab (11.4, 11.7 13 vii): `all`, duita highlight tab, baki `display_status`.
const orderTabs = [
  'all',
  'awaiting_confirm',
  'deadline_soon',
  'pending',
  'confirmed',
  'packed',
  'shipped',
  'partial',
  'delivered',
  'returned',
  'cancelled',
];

const _tabParams = {'awaiting_confirm', 'deadline_soon'};

/// Order list er filter.
class OrderFilter {
  final String tab, q;

  /// Order er din `YYYY-MM-DD` (shop timezone, `to` shoho); khali = nai.
  final String from, to;
  final bool risk;
  const OrderFilter({
    this.tab = 'all',
    this.q = '',
    this.from = '',
    this.to = '',
    this.risk = false,
  });

  OrderFilter copyWith({
    String? tab,
    String? q,
    String? from,
    String? to,
    bool? risk,
  }) => OrderFilter(
    tab: tab ?? this.tab,
    q: q ?? this.q,
    from: from ?? this.from,
    to: to ?? this.to,
    risk: risk ?? this.risk,
  );
}

/// Order list er event.
sealed class OrderListEvent {}

/// Prothom load (ba refresh).
final class OrderListStarted extends OrderListEvent {}

/// Tab bodol; page 1.
final class OrderTabSelected extends OrderListEvent {
  final String tab;
  OrderTabSelected(this.tab);
}

/// Number ba phone diye khoja; khali = shob.
final class OrderSearchSubmitted extends OrderListEvent {
  final String q;
  OrderSearchSubmitted(this.q);
}

/// Tarikh filter (11.1); khali = shob.
final class OrderDatesSubmitted extends OrderListEvent {
  final String from, to;
  OrderDatesSubmitted(this.from, this.to);
}

/// Shudhu risk flag er order, chalu/bondho.
final class OrderRiskToggled extends OrderListEvent {}

/// Onno page (OFFSET paging, tai "aro" na: notun order ele row shore jay).
final class OrderPageRequested extends OrderListEvent {
  final int page;
  OrderPageRequested(this.page);
}

/// Order list er obostha; protitite [filter].
sealed class OrderListState {
  final OrderFilter filter;
  const OrderListState(this.filter);
}

/// Load hocche.
final class OrderListLoading extends OrderListState {
  const OrderListLoading(super.filter);
}

/// Ek page.
final class OrderListLoaded extends OrderListState {
  final Page<AdminOrder> page;
  const OrderListLoaded(super.filter, this.page);
}

/// Load er bhul.
final class OrderListFailed extends OrderListState {
  final ApiError error;
  const OrderListFailed(super.filter, this.error);
}

/// `/orders` (11.1, 11.4): tab, khoja, tarikh, risk, page.
class OrderListBloc extends Bloc<OrderListEvent, OrderListState> {
  final AdminOrderRepository repo;

  OrderListBloc(this.repo, {String tab = 'all'})
    : super(OrderListLoading(OrderFilter(tab: tab))) {
    on<OrderListStarted>((_, emit) => _load(emit, state.filter, 1));
    on<OrderTabSelected>(
      (e, emit) => _load(emit, state.filter.copyWith(tab: e.tab), 1),
    );
    on<OrderSearchSubmitted>(
      (e, emit) => _load(emit, state.filter.copyWith(q: e.q.trim()), 1),
    );
    on<OrderDatesSubmitted>(
      (e, emit) => _load(
        emit,
        state.filter.copyWith(from: e.from.trim(), to: e.to.trim()),
        1,
      ),
    );
    on<OrderRiskToggled>(
      (_, emit) =>
          _load(emit, state.filter.copyWith(risk: !state.filter.risk), 1),
    );
    on<OrderPageRequested>((e, emit) => _load(emit, state.filter, e.page));
  }

  // shesh anurodh er number: event ekshathe chole, purono dhir uttor fele dei
  var _seq = 0;

  Future<void> _load(
    Emitter<OrderListState> emit,
    OrderFilter f,
    int page,
  ) async {
    final seq = ++_seq;
    emit(OrderListLoading(f));
    try {
      final p = await repo.orders(
        status: f.tab == 'all' || _tabParams.contains(f.tab) ? null : f.tab,
        tab: _tabParams.contains(f.tab) ? f.tab : null,
        risk: f.risk ? true : null,
        q: f.q.isEmpty ? null : f.q,
        from: f.from.isEmpty ? null : f.from,
        to: f.to.isEmpty ? null : f.to,
        page: page,
      );
      if (seq == _seq) emit(OrderListLoaded(f, p));
    } on ApiError catch (e) {
      if (seq == _seq) emit(OrderListFailed(f, e));
    }
  }
}

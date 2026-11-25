import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:shared/shared.dart';

import '../../../core/browser.dart';
import '../../../core/l10n/locale_cubit.dart';
import '../../../core/widgets/common.dart';
import '../../../core/widgets/error_retry.dart';
import '../bloc/order_list_bloc.dart';
import '../widgets/status_chip.dart';

/// `/orders` (11.4, 11.5): tab, number/phone khoja, tarikh, risk, list (360px e ek column), ager/porer page.
class OrderListPage extends StatefulWidget {
  const OrderListPage({super.key});

  @override
  State<OrderListPage> createState() => _OrderListPageState();
}

class _OrderListPageState extends State<OrderListPage> {
  final _q = TextEditingController();
  final _dates = GlobalKey<FormState>();
  final _from = TextEditingController();
  final _to = TextEditingController();

  @override
  void dispose() {
    for (final c in [_q, _from, _to]) {
      c.dispose();
    }
    super.dispose();
  }

  void _applyDates() {
    if (!_dates.currentState!.validate()) return;
    context.read<OrderListBloc>().add(
      OrderDatesSubmitted(_from.text, _to.text),
    );
  }

  Widget _dateField(String key, TextEditingController c, String label) {
    final bad = context.t('admin.date_invalid'); // validator e watch na
    return Expanded(
      child: TextFormField(
        key: Key('orders.$key'),
        controller: c,
        decoration: InputDecoration(
          labelText: context.t(label),
          hintText: context.t('admin.date_hint'),
          isDense: true,
        ),
        onFieldSubmitted: (_) => _applyDates(),
        validator: (v) {
          final t = (v ?? '').trim();
          return t.isEmpty || validDate(t) ? null : bad;
        },
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final bloc = context.read<OrderListBloc>();
    final s = context.watch<OrderListBloc>().state;
    return Scaffold(
      body: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
            child: Row(
              children: [
                Expanded(
                  child: TextField(
                    key: const Key('orders.search'),
                    controller: _q,
                    decoration: InputDecoration(
                      labelText: context.t('admin.orders.search'),
                      prefixIcon: const Icon(Icons.search),
                      isDense: true,
                    ),
                    textInputAction: TextInputAction.search,
                    onSubmitted: (v) => bloc.add(OrderSearchSubmitted(v)),
                  ),
                ),
                const SizedBox(width: 8),
                FilterChip(
                  key: const Key('orders.risk'),
                  label: Text(context.t('admin.orders.risk')),
                  selected: s.filter.risk,
                  onSelected: (_) => bloc.add(OrderRiskToggled()),
                ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 4, 0),
            child: Form(
              key: _dates,
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  _dateField('from', _from, 'admin.audit.from'),
                  const SizedBox(width: 8),
                  _dateField('to', _to, 'admin.audit.to'),
                  IconButton(
                    key: const Key('orders.dates'),
                    tooltip: context.t('admin.audit.apply'),
                    onPressed: _applyDates,
                    icon: const Icon(Icons.filter_alt_outlined),
                  ),
                ],
              ),
            ),
          ),
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
            child: Row(
              children: [
                for (final t in orderTabs)
                  Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 4),
                    child: ChoiceChip(
                      key: Key('orders.tab.$t'),
                      label: Text(
                        context.t(
                          orderTabs.indexOf(t) < 3
                              ? 'admin.orders.tab.$t'
                              : 'order.status.$t',
                        ),
                      ),
                      selected: s.filter.tab == t,
                      onSelected: (_) => bloc.add(OrderTabSelected(t)),
                    ),
                  ),
              ],
            ),
          ),
          Expanded(
            child: switch (s) {
              OrderListLoading() => const Center(
                child: CircularProgressIndicator(),
              ),
              OrderListFailed(:final error) => ErrorRetry(
                error,
                onRetry: () => bloc.add(OrderListStarted()),
              ),
              OrderListLoaded(:final page) when page.items.isEmpty => Center(
                child: Text(context.t('admin.orders.empty')),
              ),
              OrderListLoaded(:final page) => ListView(
                padding: const EdgeInsets.symmetric(horizontal: 12),
                children: [
                  for (final o in page.items) _OrderCard(o),
                  Row(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      IconButton(
                        key: const Key('orders.prev'),
                        tooltip: context.t('admin.prev'),
                        onPressed: page.page > 1
                            ? () => bloc.add(OrderPageRequested(page.page - 1))
                            : null,
                        icon: const Icon(Icons.chevron_left),
                      ),
                      Text(context.count(page.page)),
                      IconButton(
                        key: const Key('orders.next'),
                        tooltip: context.t('admin.next'),
                        onPressed: page.hasNext
                            ? () => bloc.add(OrderPageRequested(page.page + 1))
                            : null,
                        icon: const Icon(Icons.chevron_right),
                      ),
                    ],
                  ),
                ],
              ),
            },
          ),
        ],
      ),
    );
  }
}

class _OrderCard extends StatelessWidget {
  final AdminOrder o;
  const _OrderCard(this.o);

  @override
  Widget build(BuildContext context) {
    final phone = o.customerPhone ?? o.recipientPhone;
    final text = Theme.of(context).textTheme;
    final scheme = Theme.of(context).colorScheme;
    // 11.4 highlight; "deadline kache" server er tab er moto (11.7 13 vii)
    final soon =
        o.deliveryDeadline != null &&
        o.deliveryDeadline!.isBefore(
          DateTime.now().add(const Duration(hours: 24)),
        ) &&
        !const {'delivered', 'returned', 'cancelled'}.contains(o.displayStatus);
    final confirm = o.status == 'pending' && o.paymentMethod == 'cod';
    return Card(
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: () => context.go('/orders/${o.id}'),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(12, 8, 4, 8),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Wrap(
                      spacing: 8,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      children: [
                        Text(o.orderNumber, style: text.titleMedium),
                        StatusChip(o.displayStatus),
                      ],
                    ),
                    Text('${o.recipientName} · ${o.area}, ${o.district}'),
                    Text(
                      '${context.taka(o.total)} · ${context.date(o.placedAt)}',
                      style: text.bodySmall,
                    ),
                    if (o.deliveryDeadline != null)
                      Text(
                        context.t('order.deadline', {
                          'date': context.date(o.deliveryDeadline!),
                        }),
                        style: text.bodySmall,
                      ),
                    if (soon || confirm)
                      Wrap(
                        spacing: 4,
                        runSpacing: 4,
                        children: [
                          if (soon)
                            _Badge(
                              Key('order.${o.id}.deadline_soon'),
                              context.t('admin.orders.tab.deadline_soon'),
                              scheme.error,
                              scheme.onError,
                            ),
                          if (confirm)
                            _Badge(
                              Key('order.${o.id}.awaiting_confirm'),
                              context.t('admin.orders.tab.awaiting_confirm'),
                              scheme.secondary,
                              scheme.onSecondary,
                            ),
                        ],
                      ),
                    if (o.riskFlags?.isNotEmpty ?? false)
                      Wrap(
                        spacing: 4,
                        runSpacing: 4,
                        children: [
                          for (final f in o.riskFlags!)
                            Chip(
                              key: Key('order.${o.id}.risk.$f'),
                              avatar: Icon(
                                Icons.warning_amber,
                                color: Theme.of(context).colorScheme.error,
                                size: 18,
                              ),
                              label: Text(context.t('admin.risk.$f')),
                              visualDensity: VisualDensity.compact,
                            ),
                        ],
                      ),
                  ],
                ),
              ),
              IconButton(
                key: Key('order.${o.id}.call'),
                tooltip: context.t('admin.orders.call'),
                onPressed: () => context.read<Browser>().open('tel:$phone'),
                icon: const Icon(Icons.call),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Theme rong er chinho (Rule 4).
class _Badge extends StatelessWidget {
  final String label;
  final Color color, onColor;
  const _Badge(Key key, this.label, this.color, this.onColor) : super(key: key);

  @override
  Widget build(BuildContext context) => Container(
    margin: const EdgeInsets.only(top: 4),
    padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
    decoration: BoxDecoration(
      color: color,
      borderRadius: BorderRadius.circular(8),
    ),
    child: Text(
      label,
      style: Theme.of(context).textTheme.labelSmall?.copyWith(color: onColor),
    ),
  );
}

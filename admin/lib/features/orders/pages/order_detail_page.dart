import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:shared/shared.dart';

import '../../../core/auth/auth_bloc.dart';
import '../../../core/browser.dart';
import '../../../core/l10n/locale_cubit.dart';
import '../../../core/widgets/common.dart';
import '../../../core/widgets/error_retry.dart';
import '../../../core/widgets/note_dialog.dart';
import '../bloc/order_detail_cubit.dart';
import '../order_actions.dart';
import '../widgets/edit_dialogs.dart';
import '../widgets/status_chip.dart';

/// `/orders/:id` (11.4): item (snapshot), taka er bhag, allowed button, history, note, print.
class OrderDetailPage extends StatelessWidget {
  const OrderDetailPage({super.key});

  @override
  Widget build(BuildContext context) {
    final s = context.watch<OrderDetailCubit>().state;
    return Scaffold(
      body: switch (s) {
        OrderDetailLoading() => const Center(
          child: CircularProgressIndicator(),
        ),
        OrderDetailFailed(:final error) => ErrorRetry(
          error,
          onRetry: context.read<OrderDetailCubit>().load,
        ),
        // kaj er bhul upore atka: niche scroll kora thakleo chokhe pore (11.5)
        OrderDetailLoaded() => Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (s.error != null)
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                child: ErrorLine(
                  s.errorKey != null
                      ? context.t(s.errorKey!)
                      : context.errorText(s.error!),
                ),
              ),
            Expanded(child: _Detail(s)),
          ],
        ),
      },
    );
  }
}

class _Detail extends StatelessWidget {
  final OrderDetailLoaded s;
  const _Detail(this.s);

  @override
  Widget build(BuildContext context) {
    final o = s.order;
    final c = context.read<OrderDetailCubit>();
    final auth = context.watch<AuthBloc>().state;
    final role = auth is Authenticated ? auth.staff.role : '';
    final shop = !role.startsWith('vendor');
    final actions = orderActions(o, role);
    final text = Theme.of(context).textTheme;
    final buyer = o.customerPhone;
    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        Wrap(
          spacing: 8,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            Text(o.orderNumber, style: text.titleLarge),
            StatusChip(o.displayStatus),
          ],
        ),
        Text(context.date(o.placedAt)),
        if (o.riskFlags?.isNotEmpty ?? false) RiskChips(o.id, o.riskFlags!),
        if (o.cancelReason case final r?)
          Text('${context.t('admin.order.cancel_reason')}: $r'),
        if (o.paymentMethod != null)
          Text(
            '${context.t('order.payment.${o.paymentMethod}')} · '
            '${context.t('print.payment_status.${o.paymentStatus}')}',
          ),
        if (o.deliveryDeadline != null)
          Text(
            context.t('order.deadline', {
              'date': context.date(o.deliveryDeadline!),
            }),
          ),
        const SizedBox(height: 12),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            if (actions.contains(OrderAction.confirm))
              FilledButton(
                key: const Key('order.confirm'),
                onPressed: s.busy ? null : () => c.transition('confirmed'),
                child: Text(context.t('admin.order.confirm')),
              ),
            if (actions.contains(OrderAction.cancel))
              OutlinedButton(
                key: const Key('order.cancel'),
                onPressed: s.busy
                    ? null
                    : () async {
                        final note = await showNoteDialog(
                          context,
                          title: 'admin.order.cancel',
                          required: false,
                        );
                        if (note != null) {
                          await c.transition(
                            'cancelled',
                            note: note.isEmpty ? null : note,
                          );
                        }
                      },
                child: Text(context.t('admin.order.cancel')),
              ),
            if (canEdit(o, role))
              OutlinedButton(
                key: const Key('order.edit'),
                onPressed: s.busy
                    ? null
                    : () async {
                        final r = await showEditDialog(context, o);
                        if (r != null) await c.editItems(r.$1, r.$2);
                      },
                child: Text(context.t('admin.order.edit')),
              ),
            OutlinedButton(
              key: const Key('order.print.packing_slip'),
              onPressed: () => c.print('packing_slip'),
              child: Text(context.t('print.packing_slip')),
            ),
            // vendor role e invoice 403 (11.7 item 8)
            if (shop)
              OutlinedButton(
                key: const Key('order.print.invoice'),
                onPressed: () => c.print('invoice'),
                child: Text(context.t('print.invoice')),
              ),
          ],
        ),
        const Divider(height: 32),
        Text(context.t('order.recipient'), style: text.titleSmall),
        _Contact(
          'recipient',
          '${o.recipientName}\n${o.recipientPhone}\n${o.address}, ${o.area}, ${o.district}',
          o.recipientPhone,
        ),
        // gift order: je kinlo se alada (vendor role e null)
        if (buyer != null && buyer != o.recipientPhone)
          _Contact(
            'customer',
            '${context.t('admin.order.customer')}: ${o.customerName ?? ''}\n$buyer',
            buyer,
          ),
        if (o.note != null) Text('${context.t('print.note')}: ${o.note}'),
        for (final f in o.fulfillments)
          _FulfillmentCard(o, f, role, busy: s.busy),
        if (o.subtotal != null) ...[
          const SizedBox(height: 8),
          for (final (k, v) in [
            ('admin.order.subtotal', o.subtotal!),
            ('admin.order.discount', -o.discount!),
            ('admin.order.delivery', o.deliveryCharge!),
          ])
            _Amount(context.t(k), context.taka(v)),
        ],
        _Amount(
          context.t('admin.order.total'),
          context.taka(o.total),
          bold: true,
        ),
        const Divider(height: 32),
        Text(context.t('admin.order.history'), style: text.titleSmall),
        for (final h in o.history)
          ListTile(
            dense: true,
            contentPadding: EdgeInsets.zero,
            title: Text(context.t('order.status.${h.toStatus}')),
            subtitle: Text([context.dateTime(h.at), ?h.note].join(' · ')),
          ),
        if (shop) ...[
          const Divider(height: 32),
          Text(context.t('admin.order.notes'), style: text.titleSmall),
          for (final n in o.notes)
            ListTile(
              dense: true,
              contentPadding: EdgeInsets.zero,
              leading: Icon(n.kind == 'call' ? Icons.call : Icons.notes),
              title: Text(n.note),
              subtitle: Text(context.dateTime(n.createdAt)),
            ),
          Wrap(
            spacing: 8,
            children: [
              for (final kind in ['note', 'call'])
                TextButton.icon(
                  key: Key('order.add_$kind'),
                  onPressed: s.busy
                      ? null
                      : () async {
                          final note = await showNoteDialog(
                            context,
                            title: 'admin.order.add_$kind',
                          );
                          if (note != null) await c.addNote(note, kind: kind);
                        },
                  icon: Icon(kind == 'call' ? Icons.call : Icons.add),
                  label: Text(context.t('admin.order.add_$kind')),
                ),
            ],
          ),
        ],
      ],
    );
  }
}

/// Lekha ar call button.
class _Contact extends StatelessWidget {
  final String who, text, phone;
  const _Contact(this.who, this.text, this.phone);

  @override
  Widget build(BuildContext context) => Row(
    children: [
      Expanded(child: Text(text)),
      IconButton(
        key: Key('order.call.$who'),
        tooltip: context.t('admin.orders.call'),
        onPressed: () => context.read<Browser>().open('tel:$phone'),
        icon: const Icon(Icons.call),
      ),
    ],
  );
}

class _Amount extends StatelessWidget {
  final String label, value;
  final bool bold;
  const _Amount(this.label, this.value, {this.bold = false});

  @override
  Widget build(BuildContext context) {
    final style = bold ? const TextStyle(fontWeight: FontWeight.bold) : null;
    return Row(
      children: [
        Expanded(child: Text(label, style: style)),
        Text(value, style: style),
      ],
    );
  }
}

class _FulfillmentCard extends StatelessWidget {
  final OrderDetail o;
  final Fulfillment f;
  final String role;
  final bool busy;
  const _FulfillmentCard(this.o, this.f, this.role, {required this.busy});

  @override
  Widget build(BuildContext context) {
    final c = context.read<OrderDetailCubit>();
    final actions = fulfillmentActions(o, f, role);
    Key key(FulfillmentAction a) => Key('fulfillment.${f.id}.${a.name}');
    Future<void> withNote(
      String title,
      String to, {
      required bool required,
    }) async {
      final note = await showNoteDialog(
        context,
        title: title,
        required: required,
      );
      if (note != null) {
        await c.transitionFulfillment(
          f.id,
          to,
          note: note.isEmpty ? null : note,
        );
      }
    }

    return Card(
      margin: const EdgeInsets.only(top: 12),
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Wrap(
              spacing: 8,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                Text(
                  context.t('admin.fulfillment.title', {
                    'seq': context.count(f.seq),
                  }),
                  style: Theme.of(context).textTheme.titleSmall,
                ),
                StatusChip(f.status),
              ],
            ),
            for (final i in f.items)
              ListTile(
                dense: true,
                contentPadding: EdgeInsets.zero,
                title: Text(
                  '${context.text(i.productName)} (${context.text(i.variantLabel)})',
                ),
                subtitle: Text(
                  [
                    '${context.count(i.quantity)} × ${context.taka(i.unitPrice)}',
                    if (i.packedWeightG ?? i.orderedWeightG case final g?)
                      context.t('print.grams', {'n': context.count(g)}),
                    if (i.status != 'active')
                      context.t('admin.item.${i.status}'),
                  ].join(' · '),
                ),
                trailing: Text(context.taka(i.lineTotal)),
              ),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                if (actions.contains(FulfillmentAction.pack))
                  FilledButton(
                    key: key(FulfillmentAction.pack),
                    onPressed: () => context.go('/packing/${o.id}/${f.id}'),
                    child: Text(context.t('admin.fulfillment.pack')),
                  ),
                if (actions.contains(FulfillmentAction.ship))
                  FilledButton(
                    key: key(FulfillmentAction.ship),
                    onPressed: () => context.go('/shipments'),
                    child: Text(context.t('admin.fulfillment.ship')),
                  ),
                if (actions.contains(FulfillmentAction.undo))
                  OutlinedButton(
                    key: key(FulfillmentAction.undo),
                    onPressed: busy
                        ? null
                        : () => withNote(
                            'admin.fulfillment.undo',
                            'open',
                            required: true,
                          ),
                    child: Text(context.t('admin.fulfillment.undo')),
                  ),
                if (canReturn(o, f, role))
                  OutlinedButton(
                    key: Key('fulfillment.${f.id}.return'),
                    onPressed: busy
                        ? null
                        : () async {
                            // taka newa: prepaid paid ba COD delivered (refund server hishab kore)
                            final r = await showReturnDialog(
                              context,
                              f,
                              refund:
                                  f.status == 'delivered' ||
                                  o.paymentStatus == 'paid' ||
                                  o.paymentStatus == 'partially_refunded',
                            );
                            if (r != null) {
                              await c.returnFulfillment(f.id, r.$1, r.$2);
                            }
                          },
                    child: Text(context.t('admin.fulfillment.return')),
                  ),
                if (actions.contains(FulfillmentAction.cancel))
                  OutlinedButton(
                    key: key(FulfillmentAction.cancel),
                    onPressed: busy
                        ? null
                        : () => withNote(
                            'admin.fulfillment.cancel',
                            'cancelled',
                            required: false,
                          ),
                    child: Text(context.t('admin.fulfillment.cancel')),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

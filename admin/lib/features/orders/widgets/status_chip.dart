import 'package:flutter/material.dart';

import '../../../core/l10n/locale_cubit.dart';

/// `display_status` ba fulfillment status er lekha (`order.status.*`, shared).
class StatusChip extends StatelessWidget {
  final String status;
  const StatusChip(this.status, {super.key});

  @override
  Widget build(BuildContext context) => Chip(
    label: Text(context.t('order.status.$status')),
    visualDensity: VisualDensity.compact,
  );
}

/// Order er risk flag chip (8.7); key `order.<id>.risk.<flag>`.
class RiskChips extends StatelessWidget {
  final int orderId;
  final List<String> flags;
  const RiskChips(this.orderId, this.flags, {super.key});

  @override
  Widget build(BuildContext context) => Wrap(
    spacing: 4,
    runSpacing: 4,
    children: [
      for (final f in flags)
        Chip(
          key: Key('order.$orderId.risk.$f'),
          avatar: Icon(
            Icons.warning_amber,
            color: Theme.of(context).colorScheme.error,
            size: 18,
          ),
          label: Text(context.t('admin.risk.$f')),
          visualDensity: VisualDensity.compact,
        ),
    ],
  );
}

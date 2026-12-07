import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:shared/shared.dart';

import '../../../core/l10n/locale_cubit.dart';
import '../../../core/widgets/common.dart';
import '../../../core/widgets/error_retry.dart';
import '../bloc/reviews_cubit.dart';

/// `/reviews`: filter, list (notun age), hide/unhide. Confirm nai: ulta button-i fire ane (11.9).
class ReviewsPage extends StatelessWidget {
  const ReviewsPage({super.key});

  @override
  Widget build(BuildContext context) {
    final c = context.read<ReviewsCubit>();
    final s = context.watch<ReviewsCubit>().state;
    return BlocListener<ReviewsCubit, ReviewsState>(
      listener: (context, next) {
        if (next case ReviewsLoaded(:final error?)) {
          ScaffoldMessenger.of(context).showSnackBar(
            // listener e context.t (watch) chole na, tai Builder
            SnackBar(
              content: Builder(
                builder: (context) => Text(context.errorText(error)),
              ),
            ),
          );
        }
      },
      child: Scaffold(
        body: ListView(
          padding: const EdgeInsets.all(16),
          children: [
            Wrap(
              spacing: 8,
              children: [
                for (final (name, value) in const [
                  ('all', null),
                  ('shown', false),
                  ('hidden', true),
                ])
                  ChoiceChip(
                    key: Key('reviews.filter.$name'),
                    label: Text(context.t('admin.review.$name')),
                    selected: c.hidden == value,
                    onSelected: (_) => c.filter(value),
                  ),
              ],
            ),
            ...switch (s) {
              ReviewsLoading() => [
                const Center(child: CircularProgressIndicator()),
              ],
              ReviewsFailed(:final error) => [
                ErrorRetry(error, onRetry: c.load),
              ],
              ReviewsLoaded(:final page, :final busy) => [
                if (page.items.isEmpty) Text(context.t('admin.empty')),
                for (final r in page.items) _card(context, r, busy),
                PageBar(
                  prefix: 'reviews',
                  page: page.page,
                  hasNext: page.hasNext,
                  onPage: c.load,
                ),
              ],
            },
          ],
        ),
      ),
    );
  }

  Widget _card(BuildContext context, AdminReview r, bool busy) {
    final theme = Theme.of(context);
    return Card(
      key: Key('review.${r.id}'),
      margin: const EdgeInsets.only(top: 8),
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              context.text(r.productName),
              style: theme.textTheme.titleSmall,
            ),
            Text(
              [
                context.plural('review.stars', r.rating, {
                  'count': context.count(r.rating),
                }),
                r.reviewerName,
                context.date(r.createdAt),
                if (r.isHidden) context.t('admin.review.hidden'),
              ].join(' · '),
              style: theme.textTheme.bodySmall,
            ),
            if (r.comment != null) Text(r.comment!),
            Wrap(
              spacing: 8,
              children: [
                TextButton(
                  onPressed: () => context.go('/orders/${r.orderId}'),
                  child: Text(r.orderNumber),
                ),
                OutlinedButton(
                  key: Key('review.${r.id}.toggle'),
                  onPressed: busy
                      ? null
                      : () => context.read<ReviewsCubit>().setHidden(
                          r.id,
                          !r.isHidden,
                        ),
                  child: Text(
                    context.t(
                      r.isHidden ? 'admin.review.show' : 'admin.review.hide',
                    ),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

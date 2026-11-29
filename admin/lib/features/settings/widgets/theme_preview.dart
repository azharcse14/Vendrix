import 'package:flutter/material.dart';

import '../../../core/l10n/locale_cubit.dart';

/// Website er chhoto namuna (header, product card, button) draft er [theme] e; click ba focus hoy na.
/// 360 ba 960 px e ake, jayga kom hole choto kore dekhay.
class ThemePreview extends StatelessWidget {
  final ThemeData theme;
  final String shopName;
  final bool mobile;
  const ThemePreview({
    super.key,
    required this.theme,
    required this.shopName,
    required this.mobile,
  });

  @override
  Widget build(BuildContext context) => ExcludeFocus(
    child: IgnorePointer(
      child: FittedBox(
        fit: BoxFit.scaleDown,
        child: SizedBox(
          key: const Key('theme.preview.page'),
          width: mobile ? 360 : 960,
          child: Theme(
            data: theme,
            child: Builder(builder: _page),
          ),
        ),
      ),
    ),
  );

  Widget _page(BuildContext context) {
    final t = Theme.of(context);
    final c = t.colorScheme;
    return Material(
      color: t.scaffoldBackgroundColor,
      shape: Border.all(color: c.outline),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.all(12),
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    shopName,
                    style: t.textTheme.titleLarge?.copyWith(color: c.primary),
                  ),
                ),
                const Icon(Icons.search),
                const SizedBox(width: 16),
                const Icon(Icons.shopping_cart_outlined),
              ],
            ),
          ),
          ColoredBox(
            color: c.secondaryContainer,
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    context.t('admin.theme.sample.title'),
                    key: const Key('theme.preview.heading'),
                    style: t.textTheme.headlineSmall,
                  ),
                  Text(
                    context.t('admin.theme.sample.body'),
                    key: const Key('theme.preview.body'),
                  ),
                ],
              ),
            ),
          ),
          Padding(
            padding: const EdgeInsets.all(8),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                for (var i = 0; i < (mobile ? 2 : 4); i++)
                  Expanded(child: _card(context, first: i == 0)),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _card(BuildContext context, {required bool first}) {
    final t = Theme.of(context);
    final c = t.colorScheme;
    return Card(
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Container(
            height: 96,
            color: c.secondaryContainer,
            child: const Icon(Icons.image_outlined, size: 40),
          ),
          Padding(
            padding: const EdgeInsets.all(8),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Badge(
                  backgroundColor: c.secondary,
                  textColor: c.onSecondary,
                  label: Text(context.t('admin.theme.sample.badge')),
                ),
                Text(context.t('admin.theme.sample.product')),
                Text(
                  context.taka(18000),
                  style: t.textTheme.titleLarge?.copyWith(color: c.primary),
                ),
                const SizedBox(height: 4),
                FilledButton(
                  key: first ? const Key('theme.preview.button') : null,
                  onPressed: () {},
                  child: Text(context.t('cart.add')),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:shared/shared.dart';

import '../../../core/browser.dart';
import '../../../core/l10n/locale_cubit.dart';
import '../../../core/widgets/error_retry.dart';
import '../../../core/widgets/image_field.dart';
import '../bloc/settings_cubit.dart';
import '../widgets/settings_fields.dart';
import '../widgets/settings_view.dart';

const _maxBanners = 10;
const _maxFeatured = 12;
const _banners = 'homepage.banners';

typedef _Option = ({String slug, LocalizedText name});
typedef _Banner = Map<String, dynamic>;

List<_Banner> _read(SettingsDocument d) => [
  for (final b in d.value(_banners) as List<dynamic>? ?? const [])
    {...b as Map<String, dynamic>},
];

/// `/settings/homepage` (9.2 `homepage`): announcement, banner (kram = list er kram), featured bachai.
class HomepagePage extends StatefulWidget {
  final AdminCatalogRepository catalog;
  const HomepagePage(this.catalog, {super.key});

  @override
  State<HomepagePage> createState() => _HomepagePageState();
}

class _HomepagePageState extends State<HomepagePage> {
  // banner shorle ba muchle barhe: field gulo notun jaygar lekha niye abar bane
  var _epoch = 0;
  List<_Option>? _categories, _products;
  ApiError? _error;

  @override
  void initState() {
    super.initState();
    _loadOptions();
  }

  Future<void> _loadOptions() async {
    setState(() => _error = null);
    try {
      final categories = await widget.catalog.categories();
      // ponytail: shob product chip hishebe; hajar product hole server e khoja lagbe
      final products = <AdminProduct>[];
      for (var page = 1; ; page++) {
        final r = await widget.catalog.products(page: page, limit: 100);
        products.addAll(r.items);
        if (r.items.isEmpty || products.length >= r.total) break;
      }
      if (!mounted) return;
      setState(() {
        _categories = [
          for (final c in categories) (slug: c.slug, name: c.name),
        ];
        _products = [for (final p in products) (slug: p.slug, name: p.name)];
      });
    } on ApiError catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  /// Cubit er ekhonkar list bodle puro list boshay.
  void _change(void Function(List<_Banner> list) change) {
    final c = context.read<SettingsCubit>();
    final s = c.state;
    if (s is! SettingsReady) return;
    final list = _read(s.draft);
    change(list);
    c.set(_banners, list);
  }

  /// [index] null = notun banner (chobi chhara banner hoy na).
  Future<void> _upload(BuildContext context, int? index) async {
    final c = context.read<SettingsCubit>();
    final f = await context.read<Browser>().pickFile();
    if (f == null) return;
    await c.upload(
      index == null ? _banners : '$_banners.$index.image_key',
      f,
      put: (d, key) {
        final list = _read(d);
        if (index == null) {
          list.add({'image_key': key});
        } else {
          list[index]['image_key'] = key;
        }
        return d.withValue(_banners, list);
      },
    );
  }

  Widget _banner(
    BuildContext context,
    SettingsReady s,
    _Banner b,
    int i,
    int n,
  ) {
    final alt = b['alt'] as Map<String, dynamic>?;
    Widget field(
      String name,
      String label,
      Object? value,
      void Function(_Banner b, String v) put,
    ) {
      final path = '$_banners.$i.$name';
      return Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: TextFormField(
          key: Key('settings.$path'),
          initialValue: value as String? ?? '',
          decoration: InputDecoration(
            labelText: label,
            errorText: settingsFieldError(context, s, path),
          ),
          onChanged: (v) => _change((list) => put(list[i], v.trim())),
        ),
      );
    }

    Widget action(String name, String tip, IconData icon, VoidCallback? run) =>
        IconButton(
          key: Key('banner.$i.$name'),
          tooltip: context.t(tip),
          icon: Icon(icon),
          // upload cholte kram bodlale chobi bhul banner e boshto
          onPressed: s.canEdit && run != null
              ? () {
                  _epoch++;
                  run();
                }
              : null,
        );
    void swap(int j) => _change((list) {
      final x = list[i];
      list[i] = list[j];
      list[j] = x;
    });
    final path = '$_banners.$i.image_key';
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Wrap(
              alignment: WrapAlignment.end,
              children: [
                action(
                  'up',
                  'admin.settings.move_up',
                  Icons.arrow_upward,
                  i > 0 ? () => swap(i - 1) : null,
                ),
                action(
                  'down',
                  'admin.settings.move_down',
                  Icons.arrow_downward,
                  i < n - 1 ? () => swap(i + 1) : null,
                ),
                action(
                  'remove',
                  'admin.delete',
                  Icons.delete_outline,
                  () => _change((list) => list.removeAt(i)),
                ),
              ],
            ),
            ImagePickField(
              path: path,
              label: context.t('admin.settings.banner', {
                'n': context.count(i + 1),
              }),
              imageKey: b['image_key'] as String?,
              removable: false,
              error: settingsFieldError(context, s, path),
              onUpload: s.canEdit ? () => _upload(context, i) : null,
            ),
            for (final l in const ['bn', 'en'])
              field(
                'alt.$l',
                '${context.t('admin.settings.banner_alt')} (${context.t('admin.locale.$l')})',
                alt?[l],
                (b, v) => b['alt'] = <String, dynamic>{
                  ...?b['alt'] as Map<String, dynamic>?,
                  l: v,
                },
              ),
            field(
              'link',
              context.t('admin.settings.banner_link'),
              b['link'],
              (b, v) => b['link'] = v,
            ),
          ],
        ),
      ),
    );
  }

  List<Widget> _featured(
    BuildContext context,
    SettingsReady s,
    String path,
    String label,
    List<_Option> options,
  ) {
    final chosen = [
      ...(s.draft.value(path) as List<dynamic>? ?? const []).cast<String>(),
    ];
    final known = {for (final o in options) o.slug};
    final error = settingsFieldError(context, s, path);
    return [
      SettingsHeading(label),
      Text('${context.count(chosen.length)} / ${context.count(_maxFeatured)}'),
      if (error != null) Text(error),
      Wrap(
        spacing: 8,
        runSpacing: 4,
        children: [
          for (final (:slug, :name) in [
            ...options,
            // muche jawa ba bodle jawa slug o bad dewa jay
            for (final x in chosen)
              if (!known.contains(x)) (slug: x, name: LocalizedText({'bn': x})),
          ])
            FilterChip(
              key: Key('pick.$path.$slug'),
              label: Text(context.text(name)),
              selected: chosen.contains(slug),
              onSelected: chosen.contains(slug) || chosen.length < _maxFeatured
                  ? (on) => context.read<SettingsCubit>().set(
                      path,
                      on
                          ? [...chosen, slug]
                          : [...chosen.where((x) => x != slug)],
                    )
                  : null,
            ),
        ],
      ),
    ];
  }

  @override
  Widget build(BuildContext context) => SettingsView(
    fields: (context, s) {
      final banners = _read(s.draft);
      final listError = settingsFieldError(context, s, _banners);
      final categories = _categories, products = _products;
      return [
        for (final l in const ['bn', 'en'])
          SettingsText(
            s,
            'homepage.announcement.$l',
            'admin.settings.announcement',
            locale: l,
          ),
        const SettingsHeading('admin.settings.banners'),
        KeyedSubtree(
          key: ValueKey(_epoch),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (final (i, b) in banners.indexed)
                _banner(context, s, b, i, banners.length),
            ],
          ),
        ),
        if (listError != null) Text(listError),
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: OutlinedButton.icon(
            key: const Key('banner.add'),
            onPressed: s.canEdit && banners.length < _maxBanners
                ? () => _upload(context, null)
                : null,
            icon: const Icon(Icons.add_photo_alternate_outlined),
            label: Text(context.t('admin.settings.banner_add')),
          ),
        ),
        if (_error != null)
          ErrorRetry(_error!, onRetry: _loadOptions)
        else if (categories == null || products == null)
          const LinearProgressIndicator()
        else ...[
          ..._featured(
            context,
            s,
            'homepage.featured_category_slugs',
            'admin.settings.featured_categories',
            categories,
          ),
          ..._featured(
            context,
            s,
            'homepage.featured_product_slugs',
            'admin.settings.featured_products',
            products,
          ),
        ],
      ];
    },
  );
}

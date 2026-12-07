import 'dart:io';

import 'package:jaspr/dom.dart';
import 'package:jaspr/server.dart';
import 'package:shared/shared.dart';

import '../components/add_to_cart.dart';
import '../components/gallery.dart';
import '../components/icon.dart';
import '../components/plain_text.dart';
import '../components/site.dart';
import '../components/trust.dart';
import '../components/variant_picker.dart';
import '../components/wishlist_button.dart';
import 'cart.dart';
import 'review.dart';
import 'status.dart';
import '../seo/json_ld.dart';
import '../seo/meta.dart';

/// Product (`/p/{slug}`, 10.1, 10.5): gallery, naam, rating, certificate badge, variant chip ar dam (API theke, Rule 1),
/// trust (shudhu shotto, 10.5 v1.38 item 3), description ar review `<details>` e (JS chhara, 10.14 item 4).
/// Cart e add (10.12 item 4): JS chhara `form#cart-add` (`variant_id` radio/hidden, `quantity`) `POST /_/cart/items`,
/// mobile e bottom nav er bodole niche sticky bar (dam + variant + button), [AddToCart] JS e. Heart: guest e
/// shuru te off (`wl` JS e, page public cache), login e `GET /api/wishlist` theke (page already `private`).
class ProductPage extends AsyncStatelessComponent {
  /// URL er slug.
  final String slug;

  /// URL query (JS chhara add er BFF `error`).
  final Map<String, String> query;

  /// ProductPage.
  const ProductPage(this.slug, {this.query = const {}, super.key});

  @override
  Future<Component> build(BuildContext context) async {
    final site = Site.of(context);
    final api = personalApi(context);
    // Product er shathe parallel; bhul hole heart off (page bhange na).
    final wished = api?.token == null
        ? null
        : WishlistRepository(api!).wishlist().then((l) => {for (final c in l) c.id}, onError: (_) => <int>{});
    // Product er shathe parallel; fail hole shudhu review er ongsho nai.
    // ponytail: shudhu prothom 20, "aro" link ba `?rpage=` na (10.14 item 4); lagle API paged-i ache.
    final reviewList = ReviewRepository(site.catalog.api)
        .forProduct(slug, limit: 20)
        .then<Page<PublicReview>?>(
          (r) => r,
          onError: (Object e) {
            stderr.writeln('reviews: $e');
            return null;
          },
        );
    final Product product;
    try {
      product = await site.catalog.product(slug);
    } catch (e) {
      return pageError(context, e);
    }
    final saved = (await wished)?.contains(product.id) ?? false;
    final reviews = await reviewList;
    final variants = product.variants;
    final selected = defaultVariant(variants);

    final seo = product.seo;
    final url = '${site.origin}${site.href('/p/${Uri.encodeComponent(product.slug)}')}';
    final images = [for (final im in product.images) ?site.images.url(im.storageKey, 1280)];
    final cert = _certificate(site, product);
    final trust = shopTrust(site);
    final info = _info(site, product);
    return div(classes: 'px-4 py-4', [
      SeoHead(
        title: seo['title'] is String && (seo['title'] as String).isNotEmpty ? seo['title'] as String : product.name,
        description: seo['description'] is String && (seo['description'] as String).isNotEmpty
            ? seo['description'] as String
            : product.description,
        imageKey: product.images.firstOrNull?.storageKey,
        type: 'product',
        price: selected?.price,
        data: productJsonLd(product, url: url, images: images),
      ),
      div(classes: 'md:grid md:grid-cols-2 md:gap-8', [
        div(classes: '-mx-4 md:sticky md:top-20 md:mx-0 md:self-start', [Gallery(product.images, alt: product.name)]),
        div(classes: 'mt-4 space-y-4 md:mt-0', [
          h1(classes: 'text-2xl md:text-4xl', [.text(product.name)]),
          if (product.reviewCount > 0)
            p(classes: 'text-sm text-muted', [
              span(attributes: {'aria-hidden': 'true'}, [.text('★ ')]),
              .text(
                site.translator.plural('product.rating', product.reviewCount, {
                  'rating': site.rating(product.rating),
                  'count': site.number(product.reviewCount),
                }),
              ),
            ]),
          if (cert != null)
            p([
              span(classes: 'badge badge-accent', [
                const Icon(Icons.certified, classes: 'size-4 shrink-0'),
                .text(site.t('product.certified', {'name': cert})),
              ]),
            ]),
          if (info.isNotEmpty)
            ul(id: 'product-info', classes: 'space-y-1 text-sm text-muted', [
              for (final line in info) li([.text(line)]),
            ]),
          if (selected == null)
            p(classes: 'text-lg text-muted', [.text(site.t('product.out_of_stock'))])
          else
            _cartForm(site, product, selected),
          // Heart JS chhara lukano, tokhon share puro width.
          div(classes: 'flex flex-wrap gap-2 [&>*]:flex-1', [
            wishlistToggle(site, product.id, saved: saved),
            // Sadharon link: JS ar third-party script lage na (CSP bodlay na).
            a(
              id: 'product-share',
              href: Uri.https('www.facebook.com', '/sharer/sharer.php', {'u': url}).toString(),
              target: Target.blank,
              classes: 'btn btn-secondary text-sm',
              attributes: {'rel': 'noopener'},
              [.text(site.t('product.share'))],
            ),
          ]),
          WishlistButton(loggedIn: api?.token != null),
          if (trust.isNotEmpty)
            ul(id: 'product-trust', classes: 'card space-y-3 text-sm', [
              for (final (icon, text) in trust)
                li(classes: 'flex items-center gap-2', [
                  Icon(icon, classes: 'size-5 shrink-0 text-primary'),
                  .text(text),
                ]),
            ]),
          if (product.description.trim().isNotEmpty)
            details(classes: 'card', [
              summary(classes: 'min-h-11 cursor-pointer content-center', [
                h2(classes: 'inline text-lg', [.text(site.t('product.description'))]),
              ]),
              div(classes: 'mt-2 space-y-2', plainText(product.description)),
            ]),
          if (reviews != null && reviews.items.isNotEmpty) _reviews(site, reviews),
        ]),
      ]),
    ]);
  }

  Component _reviews(Site site, Page<PublicReview> reviews) => details(id: 'product-reviews', classes: 'card', [
    summary(classes: 'min-h-11 cursor-pointer content-center', [
      h2(classes: 'inline text-lg', [
        .text(site.t('review.list', {'count': site.number(reviews.total)})),
      ]),
    ]),
    ul(classes: 'mt-2 divide-y divide-line', [
      for (final r in reviews.items)
        li(classes: 'space-y-1 py-3', [
          div(classes: 'flex flex-wrap items-center justify-between gap-2', [
            span([.text(r.reviewerName)]),
            span(classes: 'text-sm text-muted', [.text(site.date(r.createdAt))]),
          ]),
          div(classes: 'text-sm', [
            span(attributes: {'aria-hidden': 'true'}, [.text('${'★' * r.rating} ')]),
            .text(starsText(site, r.rating)),
          ]),
          if (r.comment case final c?) div(classes: 'space-y-2 break-words', plainText(c)),
        ]),
    ]),
  ]);

  Component _cartForm(Site site, Product product, Variant selected) {
    final variants = product.variants;
    final error = query['error'];
    const step = 'btn btn-secondary min-w-11 px-0 text-xl';
    return form(id: 'cart-add', action: '/_/cart/items', method: FormMethod.post, classes: 'space-y-4', [
      div(classes: 'rounded-lg bg-primary-soft p-4', [
        VariantPrices(variants, selected, perKg: product.variableWeight, large: true),
      ]),
      if (variants.length > 1)
        VariantPicker(variants, selected)
      else
        input(type: InputType.hidden, name: 'variant_id', value: '${selected.id}'),
      label(classes: 'block space-y-1', [
        span(classes: 'text-sm', [.text(site.t('cart.quantity'))]),
        div(classes: 'flex gap-2', [
          // Shudhu JS e (AddToCart dekhay); keyboard e input-i (tai tab e na).
          button(
            type: ButtonType.button,
            classes: step,
            attributes: {'data-qty-step': '-1', 'hidden': '', 'aria-hidden': 'true', 'tabindex': '-1'},
            [.text('−')],
          ),
          input(
            type: InputType.number,
            name: 'quantity',
            value: '1',
            classes: 'input w-20 text-base', // text-base: 16px, iOS zoom na (test dekhe)
            attributes: {'min': '1', 'max': '50', 'inputmode': 'numeric', 'required': ''},
          ),
          button(
            type: ButtonType.button,
            classes: step,
            attributes: {'data-qty-step': '1', 'hidden': '', 'aria-hidden': 'true', 'tabindex': '-1'},
            [.text('+')],
          ),
        ]),
      ]),
      p(
        id: 'cart-add-error',
        classes: 'notice notice-danger text-sm',
        attributes: {'role': 'alert', if (error == null) 'hidden': ''},
        [if (error != null) .text(site.error(error))],
      ),
      p(
        id: 'cart-add-status',
        classes: 'notice notice-success text-sm',
        attributes: {'role': 'status', 'hidden': ''},
        [
          const Icon(Icons.check),
          a(href: site.href('/cart'), classes: 'underline', [.text(site.t('cart.added'))]),
        ],
      ),
      div(
        attributes: {'hidden': ''},
        [
          for (final code in _errors) span(attributes: {'data-cart-error': code}, [.text(site.error(code))]),
        ],
      ),
      // Mobile sticky bar (10.5 niyom 1; Layout ei page e bottom nav dekhay na), desktop e button inline.
      div(
        classes:
            'fixed inset-x-0 bottom-0 z-20 flex min-h-[calc(3.5rem+env(safe-area-inset-bottom))] items-center gap-3 '
            'rounded-t-lg border-t border-line bg-surface px-4 pb-[env(safe-area-inset-bottom)] shadow-2 '
            'md:static md:z-auto md:min-h-0 md:border-0 md:bg-transparent md:p-0 md:shadow-none',
        [
          div(classes: 'flex-1 md:hidden', [
            VariantPrices(variants, selected, perKg: product.variableWeight, withLabel: true),
          ]),
          button(type: ButtonType.submit, classes: 'btn btn-primary min-h-12 px-6 md:flex-1', [
            .text(site.t('cart.add')),
          ]),
        ],
      ),
      AddToCart(digits: [for (var i = 0; i < 10; i++) site.number(i)].join()),
    ]);
  }
}

/// Certificate er naam (6.x `attributes.certification.name`, lekha ba `{bn,en}`), shudhu `features` e `certification`
/// thakle (10.5 v1.38 item 3); na hole null (faka dabi na).
String? _certificate(Site site, Product product) {
  if (!site.settings.features.contains('certification')) return null;
  final name = switch (product.attributes['certification']) {
    {'name': final String n} => n,
    {'name': final Map<String, dynamic> m} => LocalizedText.fromJson(m).of(site.locale),
    _ => '',
  };
  return name.trim().isEmpty ? null : name.trim();
}

/// Utpadoner jayga ar BFSA number (12.1, 10.16 item 8). `origin` `{bn,en}` ba purono lekha.
List<String> _info(Site site, Product product) {
  String text(Object? v) => switch (v) {
    final String s => s.trim(),
    final Map<String, dynamic> m => LocalizedText.fromJson(m).of(site.locale).trim(),
    _ => '',
  };
  final origin = text(product.attributes['origin']);
  final bfsa = text(product.attributes['bfsa_number']);
  return [
    if (origin.isNotEmpty) site.t('product.origin', {'place': origin}),
    if (bfsa.isNotEmpty) site.t('product.bfsa', {'number': bfsa}),
  ];
}

// Add e ashte pare emon code; lekha server e, client shudhu dekhay.
const _errors = [
  'out_of_stock',
  'cart_full',
  'not_found',
  'validation_failed',
  'rate_limited',
  'forbidden',
  'network_error',
  'timeout',
  'internal',
];

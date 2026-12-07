import 'package:jaspr/dom.dart';
import 'package:jaspr/server.dart';
import 'package:shared/shared.dart';

import '../components/empty_state.dart';
import '../components/icon.dart';
import '../components/plain_text.dart';
import '../components/site.dart';
import '../seo/meta.dart';
import 'order.dart';
import 'status.dart';

/// `n` tarar lekha (shop er digit e).
String starsText(Site site, int n) => site.translator.plural('review.stars', n, {'count': site.number(n)});

/// `/order/{token}/review` (10.14 item 1): `GET /api/orders/{token}/reviews` er protiti product; `can_review` hole JS
/// chhara form (`/_/review/{token}`), na hole ager review shudhu lekha. Header (`no-referrer`, `noindex`) middleware e.
class ReviewPage extends AsyncStatelessComponent {
  /// `public_token`.
  final String token;

  /// URL query (BFF er `error`).
  final Map<String, String> query;

  /// ReviewPage.
  const ReviewPage(this.token, this.query, {super.key});

  @override
  Future<Component> build(BuildContext context) async {
    final site = Site.of(context);
    if (badToken(context, token) case final bad?) return bad;
    final List<ReviewItem> items;
    try {
      items = await ReviewRepository(site.catalog.api).forOrder(token);
    } catch (e) {
      return pageError(context, e);
    }
    final order = site.href('/order/$token');
    final error = query['error'];
    return div(classes: 'mx-auto max-w-screen-sm space-y-4 px-4 py-8', [
      SeoHead(title: site.t('review.title'), noindex: true),
      h1([.text(site.t('review.title'))]),
      if (error != null)
        p(classes: 'notice notice-danger max-w-none', attributes: {'role': 'alert'}, [.text(site.error(error))]),
      if (items.isEmpty)
        emptyState(Icons.leaf, site.t('review.empty'), href: order, label: site.t('order.done.view'))
      else ...[
        for (final item in items)
          section(classes: 'card space-y-3', [
            h2(classes: 'text-xl', [.text(item.name.of(site.locale))]),
            if (item.canReview) _form(site, item) else ..._readOnly(site, item.review),
          ]),
        a(href: order, classes: 'btn btn-ghost w-full', [.text(site.t('order.done.view'))]),
      ],
    ]);
  }

  // Naam order er theke bhora na (public hoy); ager review thakle sheta-i (10.14 item 1).
  Component _form(Site site, ReviewItem item) {
    final mine = item.review;
    return form(
      action: tokenFormAction(site, '/_/review/$token'),
      method: FormMethod.post,
      classes: 'space-y-3',
      [
        input(type: InputType.hidden, name: 'order_token', value: token),
        input(type: InputType.hidden, name: 'product_id', value: '${item.productId}'),
        fieldset([
          legend(classes: 'mb-1 text-sm', [.text(site.t('review.rating'))]),
          div(classes: 'flex flex-wrap gap-2', [
            for (var n = 1; n <= 5; n++)
              label(classes: 'chip cursor-pointer', [
                input(
                  type: InputType.radio,
                  name: 'rating',
                  value: '$n',
                  attributes: {'required': '', if (mine?.rating == n) 'checked': ''},
                ),
                span([.text(starsText(site, n))]),
              ]),
          ]),
        ]),
        label(classes: 'block space-y-1', [
          span(classes: 'text-sm', [.text(site.t('review.name'))]),
          input(
            type: InputType.text,
            name: 'reviewer_name',
            value: mine?.reviewerName,
            classes: 'input',
            attributes: {'required': '', 'maxlength': '50', 'autocomplete': 'name'},
          ),
          span(classes: 'block text-sm text-muted', [.text(site.t('review.name_hint'))]),
        ]),
        label(classes: 'block space-y-1', [
          span(classes: 'text-sm', [.text(site.t('review.comment'))]),
          textarea(
            name: 'comment',
            rows: 4,
            classes: 'input',
            attributes: {'maxlength': '1000'},
            [
              // Prothom '\n': Jaspr newline er por indent boshay na (nahole comment bodle jay); browser eta fele dey.
              .text('\n'),
              .text(mine?.comment ?? ''),
            ],
          ),
        ]),
        button(type: ButtonType.submit, classes: 'btn btn-primary w-full', [
          .text(site.t(mine == null ? 'review.submit' : 'review.update')),
        ]),
      ],
    );
  }

  List<Component> _readOnly(Site site, MyReview? mine) => [
    if (mine != null) ...[
      p([.text('${starsText(site, mine.rating)} · ${mine.reviewerName}')]),
      if (mine.comment case final c?) div(classes: 'space-y-2', plainText(c)),
      p(classes: 'text-sm text-muted', [.text(site.t('review.locked'))]),
    ],
  ];
}

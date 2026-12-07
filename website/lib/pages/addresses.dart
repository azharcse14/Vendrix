import 'package:jaspr/dom.dart';
import 'package:jaspr/server.dart';
import 'package:shared/shared.dart';

import '../components/empty_state.dart';
import '../components/icon.dart';
import '../components/site.dart';
import '../seo/meta.dart';
import 'cart.dart';
import 'status.dart';

// Go er shima (11.10 item 6); beshi hole Go `400`, ekhane shudhu form lukano.
const _max = 10;

/// `/account/addresses` (10.16 item 1): login chay; list, add form, `?edit={id}` e edit. JS chhara: shob write BFF
/// `/_/account/addresses...` er form, `303` abar ei page e. District zone er list theke (checkout er sathe mile), area
/// lekha jay (`datalist`); zone check checkout ei.
class AddressesPage extends AsyncStatelessComponent {
  /// URL query (`edit`, BFF er `error`).
  final Map<String, String> query;

  /// AddressesPage.
  const AddressesPage(this.query, {super.key});

  @override
  Future<Component> build(BuildContext context) async {
    final site = Site.of(context);
    final path = site.href('/account/addresses');
    Component login() => toLogin(context, path);

    final api = personalApi(context);
    if (api == null || api.token == null) return login();
    final List<Address> items;
    final List<DeliveryZone> zones;
    try {
      items = await AccountRepository(api).addresses();
      zones = await CheckoutRepository(api).zones();
    } on ApiError catch (e) {
      if (e.status == 401) return login();
      return pageError(context, e);
    }
    final edit = items.where((x) => '${x.id}' == query['edit']).firstOrNull;
    final error = query['error'];
    // Zone bondho hoye gele-o saved district form e thake.
    final districts = {for (final z in zones) z.district, ?edit?.district};

    Component field(
      String name,
      String key,
      String? value, {
      InputType type = InputType.text,
      required Map<String, String> attrs,
    }) => label(classes: 'block space-y-1', [
      span(classes: 'text-sm', [.text(site.t(key))]),
      input(
        type: type,
        name: name,
        value: value ?? '',
        classes: 'input',
        attributes: attrs,
      ),
    ]);

    return div(classes: 'mx-auto max-w-screen-sm space-y-4 px-4 py-6', [
      SeoHead(title: site.t('address.title'), noindex: true),
      h1([.text(site.t('address.title'))]),
      if (error != null) p(classes: 'notice notice-danger', attributes: {'role': 'alert'}, [.text(site.error(error))]),
      if (items.isEmpty)
        emptyState(Icons.home, site.t('address.empty'))
      else
        ul(id: 'addresses', classes: 'space-y-3', [
          for (final it in items)
            li(classes: 'card space-y-1', [
              div(classes: 'flex items-center justify-between gap-2', [
                span(classes: 'font-heading', [.text(it.label ?? it.recipientName)]),
                if (it.isDefault) span(classes: 'badge badge-success', [.text(site.t('address.default'))]),
              ]),
              p([.text('${it.recipientName}, ${it.recipientPhone}')]),
              p(classes: 'text-muted', [.text('${it.line}, ${it.area}, ${it.district}')]),
              div(classes: 'flex gap-3 pt-2', [
                a(href: '$path?edit=${it.id}', classes: 'btn btn-secondary', [.text(site.t('address.edit'))]),
                form(action: '/_/account/addresses/${it.id}/delete', method: FormMethod.post, [
                  button(type: ButtonType.submit, classes: 'btn btn-ghost', [.text(site.t('address.delete'))]),
                ]),
              ]),
            ]),
        ]),
      if (edit == null && items.length >= _max)
        p(classes: 'notice notice-warning', [
          .text(site.t('address.full', {'max': site.number(_max)})),
        ])
      else
        // `key`: edit bodlale notun form (ager value na thake).
        form(
          key: ValueKey(edit?.id),
          id: 'address-form',
          action: edit == null ? '/_/account/addresses' : '/_/account/addresses/${edit.id}',
          method: FormMethod.post,
          classes: 'card space-y-4',
          [
            h2(classes: 'text-xl', [.text(site.t(edit == null ? 'address.add' : 'address.edit'))]),
            field('label', 'address.label', edit?.label, attrs: const {'maxlength': '40'}),
            field(
              'recipient_name',
              'checkout.recipient_name',
              edit?.recipientName,
              attrs: const {'maxlength': '100', 'required': '', 'autocomplete': 'name'},
            ),
            field(
              'recipient_phone',
              'checkout.recipient_phone',
              edit?.recipientPhone,
              type: InputType.tel,
              attrs: const {'required': '', 'inputmode': 'numeric', 'autocomplete': 'tel'},
            ),
            label(classes: 'block space-y-1', [
              span(classes: 'text-sm', [.text(site.t('checkout.district'))]),
              select(
                name: 'district',
                classes: 'input',
                attributes: {'required': ''},
                [
                  for (final d in districts) option(value: d, selected: d == edit?.district, [.text(d)]),
                ],
              ),
            ]),
            field(
              'area',
              'checkout.area',
              edit?.area,
              attrs: const {'maxlength': '100', 'required': '', 'list': 'address-areas'},
            ),
            datalist(id: 'address-areas', [
              for (final z in zones)
                for (final x in z.areas) option(value: x.area, [.text(x.name)]),
            ]),
            label(classes: 'block space-y-1', [
              span(classes: 'text-sm', [.text(site.t('checkout.address'))]),
              textarea(
                name: 'address_line',
                classes: 'input',
                attributes: {'autocomplete': 'street-address', 'minlength': '5', 'maxlength': '500', 'required': ''},
                [.text(edit?.line ?? '')],
              ),
            ]),
            // Default ta bad dewa jay na, onno ta default korte hoy (11.10 item 6).
            if (edit?.isDefault != true)
              label(classes: 'flex min-h-11 items-center gap-2', [
                input(type: InputType.checkbox, name: 'is_default', classes: 'size-5'),
                span([.text(site.t('address.make_default'))]),
              ]),
            button(type: ButtonType.submit, classes: 'btn btn-primary w-full', [.text(site.t('account.save'))]),
            if (edit != null) a(href: path, classes: 'btn btn-ghost w-full', [.text(site.t('address.cancel'))]),
          ],
        ),
    ]);
  }
}

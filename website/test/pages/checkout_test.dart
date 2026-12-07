import 'dart:convert';

import 'package:html/dom.dart' as dom;
import 'package:html/parser.dart' show parse;
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:jaspr/server.dart';
import 'package:shared/shared.dart';
import 'package:test/test.dart';
import 'package:website/main.server.options.dart';
import 'package:website/services/config.dart';
import 'package:website/services/render.dart';
import 'package:website/services/settings_cache.dart';

void main() {
  setUpAll(() => Jaspr.initializeApp(options: defaultServerOptions));

  final cfg = Config.fromEnv({
    'API_BASE_URL': 'http://api.test',
    'JASPR_INTERNAL_SECRET': 's',
    'IMAGE_BASE_URL': 'https://img.test',
    'IMAGE_RESIZE': 'none',
    'TURNSTILE_SITE_KEY': '1x00000000000000000000AA',
  });
  const t = Translator('bn');
  const key = 'AAAABBBBCCCCDDDDEEEEFFFF22';
  const json = {'content-type': 'application/json; charset=utf-8'};

  final cart = {
    'items': [
      {
        'variant_id': 8,
        'product_slug': 'red-rice',
        'name': 'লাল চাল',
        'variant_label': '৫ কেজি',
        'image': null,
        'unit_price': 85000,
        'compare_at_price': null,
        'variable_weight': false,
        'quantity': 2,
        'max_quantity': 10,
        'in_stock': true,
        'line_total': 170000,
      },
    ],
    'count': 1,
    'subtotal': 170000,
    'notices': <Object>[],
  };
  final zones = [
    {
      'district': 'Dhaka',
      'areas': [
        {'area': 'Mirpur', 'name': 'মিরপুর', 'days': 5},
        {'area': 'Dhanmondi', 'name': 'ধানমন্ডি', 'days': 5},
      ],
      'district_wide': true,
      'district_wide_days': 10,
    },
    {
      'district': 'Chattogram',
      'areas': [
        {'area': 'Agrabad', 'name': 'আগ্রাবাদ', 'days': 10},
      ],
      'district_wide': false,
      'district_wide_days': null,
    },
  ];

  late List<http.Request> seen;
  var emptyCart = false;
  // null = address API fail.
  List<Map<String, Object?>>? addresses = [];
  final api = MockClient((r) async {
    seen.add(r);
    final auth = r.headers['Authorization'];
    if (auth != null && auth != 'Bearer GOOD') {
      return http.Response(
        jsonEncode({
          'error': {'code': 'session_expired', 'message': ''},
        }),
        401,
        headers: json,
      );
    }
    final body = switch (r.url.path) {
      '/api/cart' => emptyCart ? {...cart, 'items': <Object>[], 'count': 0, 'subtotal': 0} : cart,
      '/api/cart/count' => {'count': emptyCart ? 0 : 1},
      '/api/delivery-zones' => zones,
      '/api/me/addresses' => addresses == null ? null : {'items': addresses},
      '/api/me' => {'phone': '01712345678', 'name': 'রহিম', 'email': 'r@example.com', 'locale': 'bn'},
      _ => null,
    };
    if (body == null) return http.Response('{"error":{"code":"not_found","message":""}}', 404, headers: json);
    return http.Response(jsonEncode(body), 200, headers: json);
  });

  Future<ShopSettings> shop(String _) async => const ShopSettings(
    PublicSettings({
      'checkout': {
        'payment_methods': ['cod'],
      },
    }),
    1,
    {},
  );

  Future<(Response, String, dom.Document)> page(String path, {String? cookie}) async {
    seen = [];
    final handler = serveApp((r, render) => renderPage(r, render, shop, cfg: cfg, client: api, log: (_) {}));
    final res = await handler(
      Request('GET', Uri.parse('http://shop.test$path'), headers: {'host': 'shop.test', 'cookie': ?cookie}),
    );
    final html = await res.readAsString();
    return (res, html, parse(html));
  }

  setUp(() {
    emptyCart = false;
    addresses = [];
  });

  group('Saved address (10.16 item 2)', () {
    Map<String, Object?> address(int id, String name, String phone, String district, String area) => {
      'id': id,
      'label': id == 1 ? 'বাসা' : null,
      'recipient_name': name,
      'recipient_phone': phone,
      'district': district,
      'area': area,
      'address_line': 'বাড়ি $id',
      'is_default': id == 1,
    };

    test('login: select API er kram e, option e form er value; account theke alada hole data-other', () async {
      addresses = [
        address(1, 'রহিম', '+8801712345678', 'dhaka', 'মিরপুর'),
        address(2, 'করিম', '+8801712345678', 'Dhaka', 'Uttara'),
        address(3, 'রহিম', '+8801812345678', 'Chattogram', 'Halishahar'),
        address(4, 'রহিম', '+8801712345678', 'Sylhet', 'Zindabazar'),
      ];
      final (_, _, doc) = await page('/checkout', cookie: '__Host-sid=GOOD');
      final options = doc.querySelectorAll('form#checkout select[name="saved_address"] option');
      expect([for (final o in options) o.attributes['value']], ['1', '2', '3', '4']);
      expect(options.first.text, allOf(contains('বাসা'), contains('রহিম'), contains('বাড়ি 1')));
      List<String?> data(int i) => [
        for (final k in ['name', 'phone', 'district', 'area', 'area-other', 'line']) options[i].attributes['data-$k'],
      ];
      // Zone er naam er sathe mile (locale naam, boro-choto hat).
      expect(data(0), ['রহিম', '+8801712345678', 'Dhaka', 'Mirpur', '', 'বাড়ি 1']);
      // District-wide e list er baire area "Onno area".
      expect(data(1), ['করিম', '+8801712345678', 'Dhaka', '', 'Uttara', 'বাড়ি 2']);
      // Serve na kora area/district: value hubohu (client e bachai khali thake).
      expect(data(2).sublist(2, 5), ['Chattogram', 'Halishahar', '']);
      expect(data(3).sublist(2, 5), ['Sylhet', 'Zindabazar', '']);
      expect([for (final o in options) o.attributes.containsKey('data-other')], [false, true, true, false]);
      // "Save koro" checkbox na.
      expect(doc.querySelector('[name="save_address"]'), isNull);
    });

    test('guest, thikana nai ba address API fail: select na, form thake', () async {
      var (_, _, doc) = await page('/checkout', cookie: '__Host-cart=$key');
      expect(seen.where((r) => r.url.path == '/api/me/addresses'), isEmpty);
      expect(doc.querySelector('[name="saved_address"]'), isNull);
      for (final list in [<Map<String, Object?>>[], null]) {
        addresses = list;
        final (res, _, d) = await page('/checkout', cookie: '__Host-sid=GOOD');
        expect(res.statusCode, 200);
        expect(d.querySelector('form#checkout'), isNotNull);
        expect(d.querySelector('[name="saved_address"]'), isNull);
      }
    });
  });

  group('Footer ar consent (12.1, 10.16 item 7)', () {
    test('checkout: consent er pashe terms ar privacy, notun tab; checkbox ek-i', () async {
      final (_, _, doc) = await page('/checkout', cookie: '__Host-cart=$key');
      for (final k in ['terms', 'privacy']) {
        final a = doc.querySelector('#checkout-consent a[href="/policy/$k"]')!;
        expect(a.attributes['target'], '_blank', reason: k);
        expect(a.attributes['rel'], 'noopener', reason: k);
        expect(a.text, t.t('policy.$k'), reason: k);
      }
      expect(doc.querySelectorAll('input[name="consent"]'), hasLength(1));
      // DBID/BFSA na thakle footer e faka line na (dile ki hoy: catalog_pages_test).
      final footer = doc.querySelector('footer')!.text;
      expect(footer, isNot(contains('DBID')));
      expect(footer, isNot(contains('BFSA')));
    });
  });

  group('Checkout page (10.1, 10.6, 10.13 item 1–3)', () {
    test('guest: cart ar zone SSR e, form er field (10.5 item 5), Turnstile, @client marker, noindex', () async {
      final (res, html, doc) = await page('/checkout', cookie: '__Host-cart=$key');
      expect(res.statusCode, 200);
      expect(seen.singleWhere((r) => r.url.path == '/api/cart').headers['X-Cart-Key'], key);
      expect(seen.where((r) => r.url.path == '/api/delivery-zones'), hasLength(1));
      expect(seen.where((r) => r.url.path == '/api/me'), isEmpty);
      expect(doc.querySelector('h1')!.text, t.t('checkout.title'));
      expect(doc.querySelector('meta[name="robots"]')!.attributes['content'], 'noindex');

      final form = doc.querySelector('form#checkout')!;
      expect(form.attributes['method'], 'post');
      expect(form.attributes['action'], '/_/checkout');
      dom.Element field(String name) => form.querySelector('[name="$name"]')!;
      expect(field('customer.name').attributes['autocomplete'], 'name');
      expect(field('customer.name').attributes['maxlength'], '100');
      final phone = field('customer.phone');
      expect(phone.attributes['type'], 'tel');
      expect(phone.attributes['inputmode'], 'numeric');
      expect(phone.attributes['autocomplete'], 'tel');
      expect(phone.attributes.containsKey('readonly'), isFalse);
      expect(phone.classes, contains('text-base'));
      expect(field('customer.email').attributes['type'], 'email');
      expect(field('address.line').attributes['autocomplete'], 'street-address');
      expect(field('address.line').attributes['maxlength'], '500');
      expect(field('note').attributes['maxlength'], '500');
      expect(field('coupon_code').attributes['maxlength'], '32');
      // Protiti input label er bhetore (10.7).
      for (final n in ['customer.name', 'customer.phone', 'address.line', 'coupon_code']) {
        expect(field(n).parent!.localName, 'label', reason: n);
      }

      // District ar protiti district er area select (8.19 item 2); "Onno area" shudhu district-wide e.
      final district = field('address.district');
      expect([for (final o in district.querySelectorAll('option')) o.attributes['value']], ['Dhaka', 'Chattogram']);
      final dhaka = form.querySelector('select[data-district="Dhaka"]')!;
      expect([for (final o in dhaka.querySelectorAll('option')) o.attributes['value']], ['Mirpur', 'Dhanmondi', '']);
      expect(dhaka.querySelector('option[value=""]')!.text, t.t('checkout.area_other'));
      expect(dhaka.querySelector('option[value="Mirpur"]')!.text, 'মিরপুর');
      final ctg = form.querySelector('select[data-district="Chattogram"]')!;
      expect([for (final o in ctg.querySelectorAll('option')) o.attributes['value']], ['Agrabad']);
      // Prothom district chhara baki select lukano ar disabled.
      expect(dhaka.attributes.containsKey('hidden'), isFalse);
      expect(ctg.attributes.containsKey('hidden'), isTrue);
      expect(ctg.attributes.containsKey('disabled'), isTrue);
      expect(field('area_other').attributes['maxlength'], '100');
      // Delivery er shomoy order er age (10.6, 12.2): protiti option e server er lekha (din API theke, niyom
      // server e), shuru te prothom area er ta; client bachai onujayi bodlay.
      String days(String d) => t.t('checkout.delivery_time', {'days': d});
      expect(dhaka.querySelector('option[value="Mirpur"]')!.attributes['data-delivery'], days('৫'));
      expect(dhaka.querySelector('option[value=""]')!.attributes['data-delivery'], days('১০'));
      expect(ctg.querySelector('option[value="Agrabad"]')!.attributes['data-delivery'], days('১০'));
      final time = form.querySelector('#checkout-delivery-time')!;
      expect(time.text, days('৫'));
      expect(time.attributes['aria-live'], 'polite');

      // Recipient (off thakle lukano), payment (settings theke), consent, honeypot.
      expect(form.querySelector('input[name="other_recipient"]')!.attributes['type'], 'checkbox');
      expect(form.querySelector('#checkout-recipient')!.attributes.containsKey('hidden'), isTrue);
      expect(field('recipient.phone').attributes['type'], 'tel');
      final pay = form.querySelectorAll('input[name="payment_method"]');
      expect([for (final p in pay) p.attributes['value']], ['cod']);
      expect(pay.single.attributes.containsKey('checked'), isTrue);
      expect(field('consent').attributes['type'], 'checkbox');
      expect(field('consent').attributes.containsKey('required'), isTrue);
      final honeypot = field('website');
      expect(honeypot.attributes['tabindex'], '-1');
      expect(honeypot.attributes['autocomplete'], 'off');

      // OTP box (10.6): lukano, one-time-code.
      final otp = form.querySelector('#checkout-otp')!;
      expect(otp.attributes.containsKey('hidden'), isTrue);
      expect(otp.querySelector('input[name="otp_code"]')!.attributes['autocomplete'], 'one-time-code');

      final widget = form.querySelector('.cf-turnstile')!;
      expect(widget.attributes['data-sitekey'], '1x00000000000000000000AA');
      expect(widget.attributes['data-response-field-name'], 'turnstile_token');
      expect(
        doc.querySelector('script[src="https://challenges.cloudflare.com/turnstile/v0/api.js"]'),
        isNotNull,
      );

      // Cart er line, total quote theke (Rule 1): shuru te faka, submit disabled.
      expect(doc.body!.text, contains('লাল চাল'));
      expect(doc.querySelector('[data-quote="total"]')!.text, isEmpty);
      expect(form.querySelector('button[type="submit"]')!.attributes.containsKey('disabled'), isTrue);
      // Bhul er lekha server e (client shudhu dekhay).
      expect(doc.querySelector('[data-error="price_changed"]')!.text, t.t('error.price_changed'));
      expect(doc.querySelector('[data-error="area_not_served"]')!.text, t.t('error.area_not_served'));
      // OTP box khola, code khali ba 6 digit na: client ei lekha dekhay, submit kore na.
      expect(form.querySelector('[data-error="otp_required"]')!.text, t.t('error.otp_required'));
      expect(doc.querySelector('#checkout-error')!.attributes['role'], 'alert');
      // OTP er lekha `{phone}` client bosay.
      expect(doc.querySelector('[data-otp-text]')!.text, t.t('checkout.otp_sent', {'phone': '{phone}'}));
      // CheckoutForm `_el` form er bhetore khoje (Safari proman e OTP er lekha faka chhilo).
      expect(form.querySelector('[data-otp-text]'), isNotNull);
      expect(html, contains('<!--@checkout_form data={"digits":"০১২৩৪৫৬৭৮৯","orderBase":"/order/"}-->'));
    });

    test('section card, radio card, OTP box, mobile summary, client er id/data (10.5, 10.6 v1.38, MU U8)', () async {
      final (_, _, doc) = await page('/checkout', cookie: '__Host-cart=$key');
      final form = doc.querySelector('form#checkout')!;

      // Numbered section (step indicator na): 1 Contact, 2 Thikana, 3 Payment, 4 OTP; h1 er por h2.
      final heads = form.querySelectorAll('section > h2');
      final keys = ['checkout.contact', 'checkout.shipping', 'checkout.payment', 'checkout.otp_title'];
      expect(heads, hasLength(4));
      for (var i = 0; i < 4; i++) {
        expect(heads[i].text.trim(), startsWith('১২৩৪'[i]), reason: keys[i]);
        expect(heads[i].text.trim(), endsWith(t.t(keys[i])), reason: keys[i]);
      }
      dom.Element sec(int i) => heads[i].parent!;
      for (final n in ['customer.name', 'customer.phone', 'customer.email', 'recipient.phone']) {
        expect(sec(0).querySelector('[name="$n"]'), isNotNull, reason: n);
      }
      for (final n in ['address.district', 'address.area', 'area_other', 'address.line', 'note']) {
        expect(sec(1).querySelector('[name="$n"]'), isNotNull, reason: n);
      }
      expect(sec(1).querySelector('#checkout-delivery-time'), isNotNull);

      // Payment radio card: radio label er bhetore, fieldset heading diye chena.
      final radios = sec(2).querySelectorAll('input[type="radio"][name="payment_method"]');
      expect(radios, isNotEmpty);
      for (final r in radios) {
        expect(r.parent!.localName, 'label');
      }
      final fs = sec(2).querySelector('fieldset')!;
      expect(fs.attributes['aria-labelledby'], heads[2].id);

      // OTP box: section nijei #checkout-otp, lukano, numeric one-time-code input.
      expect(sec(3).id, 'checkout-otp');
      expect(sec(3).attributes.containsKey('hidden'), isTrue);
      final code = sec(3).querySelector('input[name="otp_code"]')!;
      expect(code.attributes['inputmode'], 'numeric');
      expect(code.attributes['autocomplete'], 'one-time-code');

      // Mobile summary: JS chhara `<details>` + `<summary>`, form er shurute, line er naam.
      final details = form.querySelector('details')!;
      expect(form.children.first, details);
      expect(details.querySelector('summary')!.text.trim(), t.t('checkout.summary', {'count': '১'}));
      expect(details.text, contains('লাল চাল'));

      // Ekta-i submit button.
      expect(form.querySelectorAll('button[type="submit"]'), hasLength(1));

      // CheckoutForm je id/data khoje, protiti ekbar (querySelector prothom ta ney).
      for (final s in [
        '#checkout-recipient',
        '#checkout-area-other',
        '#checkout-delivery-time',
        '#checkout-problems',
        '#checkout-otp',
        '#checkout-otp-text',
        '#checkout-error',
        '#checkout-area-label',
        '[data-otp-resend]',
        '[data-otp-text]',
        '[data-quote="subtotal"]',
        '[data-quote="discount"]',
        '[data-quote="delivery_charge"]',
        '[data-quote="total"]',
        '[name="other_recipient"]',
        '[name="consent"]',
        '[name="website"]',
        '.cf-turnstile',
      ]) {
        expect(doc.querySelectorAll(s), hasLength(1), reason: s);
      }
      expect(form.querySelectorAll('select[data-district]'), hasLength(2));
      expect(form.querySelector('[data-error="internal"]'), isNotNull);
      for (final s in ['#checkout-problems', '#checkout-error', '#checkout-otp', '#checkout-recipient']) {
        expect(doc.querySelector(s)!.attributes.containsKey('hidden'), isTrue, reason: s);
      }
    });

    test('field er nijer bhul lekha SSR e lukano, field er pashe (10.13 item 3)', () async {
      final (_, _, doc) = await page('/checkout', cookie: '__Host-cart=$key');
      final form = doc.querySelector('form#checkout')!;
      final texts = {
        'customer.name': t.t('checkout.invalid.name'),
        'customer.phone': t.t('error.invalid_phone'),
        'customer.email': t.t('checkout.invalid.email'),
        'recipient.name': t.t('checkout.invalid.recipient_name'),
        'recipient.phone': t.t('error.invalid_phone'),
        'address.area': t.t('checkout.invalid.area'),
        'address.line': t.t('checkout.invalid.address', {'min': '৫'}),
      };
      expect([
        for (final e in form.querySelectorAll('[data-field-error]')) e.attributes['data-field-error'],
      ], unorderedEquals(texts.keys));
      for (final MapEntry(key: name, value: text) in texts.entries) {
        final e = form.querySelector('[data-field-error="$name"]')!;
        // Translation key nai hole Translator key-i ferot dey.
        expect(text, isNot(startsWith('checkout.invalid.')), reason: name);
        expect(e.text, text, reason: name);
        expect(e.attributes.containsKey('hidden'), isTrue, reason: name);
        expect(e.attributes['role'], 'alert', reason: name);
        expect(e.id, isNotEmpty, reason: name);
        expect(doc.querySelectorAll('#${e.id}'), hasLength(1), reason: name);
        // Label er baire (field er accessible name e dhoke na), kintu oi field er jaygay.
        expect(e.parent!.localName, isNot('label'), reason: name);
        final input = name == 'address.area' ? 'area_other' : name;
        expect(e.parent!.querySelector('[name="$input"]'), isNotNull, reason: name);
      }
    });

    test('login: /api/me Bearer diye; phone readonly (8.19 item 4), naam/email prefill', () async {
      final (res, _, doc) = await page('/checkout', cookie: '__Host-sid=GOOD');
      expect(res.statusCode, 200);
      expect(seen.singleWhere((r) => r.url.path == '/api/me').headers['Authorization'], 'Bearer GOOD');
      final phone = doc.querySelector('[name="customer.phone"]')!;
      expect(phone.attributes['value'], '01712345678');
      expect(phone.attributes.containsKey('readonly'), isTrue);
      expect(doc.querySelector('[name="customer.name"]')!.attributes['value'], 'রহিম');
      expect(doc.querySelector('[name="customer.email"]')!.attributes['value'], 'r@example.com');
    });

    test('session expire (401): 303 /login?next=/checkout', () async {
      final (res, _, _) = await page('/checkout', cookie: '__Host-sid=OLD');
      expect(res.statusCode, 303);
      expect(res.headers['location'], '/login?next=%2Fcheckout');
    });

    test('cookie nai ba cart khali: form na, cart er link; zone call na', () async {
      for (final cookie in [null, '__Host-cart=$key']) {
        emptyCart = true;
        final (res, html, doc) = await page('/checkout', cookie: cookie);
        expect(res.statusCode, 200, reason: cookie);
        expect(doc.querySelector('form#checkout'), isNull, reason: cookie);
        expect(doc.body!.text, contains(t.t('cart.empty')), reason: cookie);
        expect(doc.querySelector('main a[href="/cart"]'), isNotNull, reason: cookie);
        expect(seen.where((r) => r.url.path == '/api/delivery-zones'), isEmpty, reason: cookie);
        expect(html, isNot(contains('<!--@checkout_form')), reason: cookie);
      }
    });

    test('/cart e item thakle checkout link (10.12 item 4 er "M6 porjonto" shesh)', () async {
      final (_, _, doc) = await page('/cart', cookie: '__Host-cart=$key');
      expect(doc.querySelector('a[href="/checkout"]')!.text, t.t('cart.checkout'));
      emptyCart = true;
      final (_, _, empty) = await page('/cart', cookie: '__Host-cart=$key');
      expect(empty.querySelector('a[href="/checkout"]'), isNull);
    });
  });
}

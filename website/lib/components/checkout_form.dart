import 'dart:convert';
import 'dart:math';

import 'package:http/http.dart' as http;
import 'package:jaspr/jaspr.dart';
import 'package:shared/api/api_client.dart';
import 'package:shared/format/money.dart' show formatTakaDigits;
import 'package:shared/validation/gateway.dart';
import 'package:universal_web/js_interop.dart';
import 'package:universal_web/web.dart' as web;

import 'wishlist_button.dart' show loginHref;

// Turnstile er token ekbar e shesh, tai protiti submit er por notun widget token.
@JS('turnstile.reset')
external void _turnstileReset();

const _base32 = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';

/// `Idempotency-Key` (10.13 item 1): 128 bit random (`Random.secure` browser e `crypto.getRandomValues`), base32 26
/// okkhor.
String newIdempotencyKey() {
  final r = Random.secure();
  final out = StringBuffer();
  var bits = 0, n = 0;
  for (var i = 0; i < 16; i++) {
    bits = (bits << 8) | r.nextInt(256);
    n += 8;
    while (n >= 5) {
      n -= 5;
      out.write(_base32[(bits >> n) & 31]);
    }
    bits &= (1 << n) - 1;
  }
  if (n > 0) out.write(_base32[(bits << (5 - n)) & 31]);
  return out.toString();
}

/// OTP code 6 ASCII digit (8.2). Khali code e submit hole `otp_code` jay na, Go abar Turnstile chay.
bool otpCodeOk(String code) => RegExp(r'^[0-9]{6}$').hasMatch(code);

/// `201` er por kothay (10.15 item 1): gateway er `payment_url`, na hole done page; uttor bhanga hole null.
String? afterOrder(Object? res, String orderBase) {
  if (res case {'public_token': final String token} when RegExp(r'^[A-Za-z0-9_-]+$').hasMatch(token)) {
    final url = res['payment_url'];
    return url is String && isGatewayUrl(url) ? url : '$orderBase$token/done';
  }
  return null;
}

/// `validation_failed` er `fields` key → form er field: quote e `phone`, `district`, `area` (7.5), order e hubohu.
String checkoutField(String key) =>
    const {'phone': 'customer.phone', 'district': 'address.district', 'area': 'address.area'}[key] ?? key;

// Quote er body te je field jay; quote er uttor shudhu egulor bhul bosay ba muche.
const _quoteFields = ['customer.phone', 'address.district', 'address.area', 'coupon_code', 'payment_method'];

/// Ekoi body (hash er field, 8.6 step 1) er retry (network, OTP) e ekoi key; body bodlale notun key.
class IdempotencyKeys {
  String? _body, _key;

  /// [hashed] er key.
  String keyFor(Map<String, Object?> hashed) {
    final b = jsonEncode(hashed);
    if (b != _body) {
      _body = b;
      _key = newIdempotencyKey();
    }
    return _key!;
  }
}

/// `/checkout` er `form#checkout` (10.13 item 1; saved address bachle field bhore, 10.16 item 2): district/area/coupon/payment/phone bodlale `/_/checkout/quote`
/// (total shudhu quote theke, Rule 1), submit JSON e `/_/checkout` (`Idempotency-Key`), `409 otp_required` e
/// `#checkout-otp`, `price_changed` e notun total, `201` e [afterOrder]. Lekha server e render
/// (`[data-error]`, `[data-otp-text]`); client er data shudhu digit ar path.
@client
class CheckoutForm extends StatefulComponent {
  /// `0`–`9` shop er digit e.
  final String digits;

  /// `/order/` (bhasha prefix shoho).
  final String orderBase;

  /// CheckoutForm.
  const CheckoutForm({required this.digits, required this.orderBase, super.key});

  @override
  State<CheckoutForm> createState() => _CheckoutFormState();
}

class _CheckoutFormState extends State<CheckoutForm> {
  late final ApiClient _bff = ApiClient(Uri.base, http.Client());
  final _keys = IdempotencyKeys();
  web.HTMLFormElement? _form;
  int? _total;
  var _quoteSeq = 0;
  var _busy = false;

  @override
  void initState() {
    super.initState();
    if (!kIsWeb) return;
    final form = _form = web.document.getElementById('checkout') as web.HTMLFormElement?;
    if (form == null) return;
    void on(String selector, void Function() f) {
      final list = form.querySelectorAll(selector);
      for (var i = 0; i < list.length; i++) {
        web.EventStreamProviders.changeEvent.forTarget(list.item(i) as web.Element).listen((_) => f());
      }
    }

    on('[name="address.district"]', () {
      _areas();
      _quote();
    });
    on('select[data-district]', () {
      _areas();
      _quote();
    });
    on('[name="area_other"], [name="coupon_code"], [name="customer.phone"], [name="payment_method"]', _quote);
    on('[name="other_recipient"]', _recipient);
    on('[name="saved_address"]', _pick);
    final resend = form.querySelector('[data-otp-resend]');
    if (resend != null) web.EventStreamProviders.clickEvent.forTarget(resend).listen((_) => _submit(resend: true));
    // Customer field bodlate shuru korle tar bhul jay.
    web.EventStreamProviders.inputEvent.forTarget(form).listen((e) {
      final name = (e.target as web.Element?)?.getAttribute('name');
      if (name != null) _clear(name == 'area_other' ? 'address.area' : name);
    });
    web.EventStreamProviders.submitEvent.forTarget(form).listen((e) {
      e.preventDefault();
      _submit();
    });
    // JS ashar age customer thikana likhe thakle tar opor boshai na.
    if (_el('[name="saved_address"]') != null && _v('address.line').isEmpty) return _pick();
    _areas();
    _quote();
  }

  web.Element? _el(String selector) => _form?.querySelector(selector);

  void _recipient() {
    final on = _checked('other_recipient');
    final box = _el('#checkout-recipient');
    box?.toggleAttribute('hidden', !on);
    final inputs = box?.querySelectorAll('input');
    for (var i = 0; i < (inputs?.length ?? 0); i++) {
      (inputs!.item(i) as web.Element).toggleAttribute('required', on);
    }
  }

  // Bachai kora saved address (10.16 item 2): value server er `data-*` theke.
  void _pick() {
    final s = _el('[name="saved_address"]') as web.HTMLSelectElement;
    final o = s.options.item(s.selectedIndex)!;
    String data(String k) => o.getAttribute('data-$k') ?? '';
    void set(String name, String value) => (_el('[name="$name"]') as web.HTMLInputElement?)?.value = value;
    set('recipient.name', data('name'));
    set('recipient.phone', data('phone'));
    (_el('[name="other_recipient"]') as web.HTMLInputElement?)?.checked = o.hasAttribute('data-other');
    _recipient();
    set('address.district', data('district'));
    _areas();
    // List e na thakle kichu bachai hoy na (selectedIndex -1).
    _areaSelect?.value = data('area');
    set('area_other', data('area-other'));
    set('address.line', data('line'));
    _areas();
    _clear();
    _quote();
    _error(_area.isEmpty ? 'area_not_served' : null);
  }

  // Disabled (onno district er) field bad.
  String _v(String name) => ((_el('[name="$name"]:not([disabled])') as web.HTMLInputElement?)?.value ?? '').trim();

  bool _checked(String name) => (_el('[name="$name"]') as web.HTMLInputElement?)?.checked ?? false;

  String get _district => _v('address.district');

  web.HTMLSelectElement? get _areaSelect => _el('select[data-district]:not([disabled])') as web.HTMLSelectElement?;

  // Area: district er select; "Onno area" (`''`) hole free text (8.19 item 2).
  String get _area => _areaSelect?.value == '' ? _v('area_other') : (_areaSelect?.value ?? '');

  String get _payment => (_el('[name="payment_method"]:checked') as web.HTMLInputElement?)?.value ?? '';

  // Ei district er area select dekhay, baki lukano + disabled (submit e jay na).
  void _areas() {
    final list = _form?.querySelectorAll('select[data-district]');
    for (var i = 0; i < (list?.length ?? 0); i++) {
      final s = list!.item(i) as web.HTMLSelectElement;
      final off = s.getAttribute('data-district') != _district;
      s.toggleAttribute('hidden', off);
      s.disabled = off;
    }
    final sel = _areaSelect;
    final other = sel != null && sel.selectedIndex >= 0 && sel.value == '';
    _el('#checkout-area-other')?.toggleAttribute('hidden', !other);
    // Delivery er shomoy: lekha server bosiyeche (10.6).
    final pick = sel == null || sel.selectedIndex < 0 ? null : sel.options.item(sel.selectedIndex);
    _el('#checkout-delivery-time')?.textContent = pick?.getAttribute('data-delivery') ?? '';
    (_el('[name="area_other"]') as web.HTMLInputElement?)?.required = other;
  }

  Future<void> _quote() async {
    final seq = ++_quoteSeq;
    _setTotal(null);
    if (_v('customer.phone').isEmpty || _area.isEmpty) return;
    try {
      final q = await _bff.send(
        'POST',
        '/_/checkout/quote',
        body: {
          'coupon_code': _v('coupon_code'),
          'district': _district,
          'area': _area,
          'payment_method': _payment,
          'phone': _v('customer.phone'),
        },
      );
      if (seq != _quoteSeq || q is! Map) return;
      _show(q);
      _problems([for (final p in q['problems'] as List? ?? const []) '$p']);
      _quoteFields.forEach(_clear);
      _error(null);
    } on ApiError catch (e) {
      if (seq != _quoteSeq) return;
      if (e.status == 401) return web.window.location.assign(loginHref(web.window.location.pathname));
      _problems(const []);
      _quoteFields.forEach(_clear);
      // Quote `change` e ashe, tai focus sorano hoy na.
      _error(e.code == 'validation_failed' && _invalid(e.fields.keys, focus: false) ? null : e.code);
    }
  }

  // Quote ba `price_changed` er `details` er taka.
  void _show(Map<dynamic, dynamic> q) {
    for (final k in const ['subtotal', 'discount', 'delivery_charge', 'total']) {
      final v = q[k];
      _el('[data-quote="$k"]')?.textContent = v is int ? formatTakaDigits(v, component.digits) : '';
    }
    _setTotal(q['total'] is int ? q['total'] as int : null);
  }

  void _setTotal(int? total) {
    _total = total;
    (_el('button[type="submit"]') as web.HTMLButtonElement?)?.disabled = total == null;
  }

  void _problems(List<String> codes) {
    final box = _el('#checkout-problems');
    if (box == null) return;
    box.textContent = [for (final c in codes) _text(c)].join('\n');
    box.toggleAttribute('hidden', codes.isEmpty);
  }

  Map<String, Object?> _hashed() {
    final email = _v('customer.email');
    return {
      'customer': {'name': _v('customer.name'), 'phone': _v('customer.phone'), 'email': email.isEmpty ? null : email},
      'recipient': _checked('other_recipient') ? {'name': _v('recipient.name'), 'phone': _v('recipient.phone')} : null,
      'address': {'district': _district, 'area': _area, 'line': _v('address.line')},
      'note': _v('note'),
      'coupon_code': _v('coupon_code'),
      'payment_method': _payment,
      'expected_total': _total,
      'consent': _checked('consent'),
    };
  }

  Future<void> _submit({bool resend = false}) async {
    if (_busy || _total == null) return;
    _error(null);
    _clear();
    final otpBox = _el('#checkout-otp');
    final otp = otpBox != null && !otpBox.hasAttribute('hidden') && !resend ? _v('otp_code') : null;
    if (otp != null && !otpCodeOk(otp)) {
      _invalid(const ['otp_code']);
      _error('otp_required');
      return;
    }
    _busy = true;
    final hashed = _hashed();
    try {
      final res = await _bff.send(
        'POST',
        '/_/checkout',
        body: {
          ...hashed,
          'website': _v('website'),
          // OTP er submit e Turnstile lage na (8.6 step 3).
          'turnstile_token': otp == null ? _v('turnstile_token') : '',
          'otp_code': ?otp,
        },
        headers: {'Idempotency-Key': _keys.keyFor(hashed)},
      );
      if (afterOrder(res, component.orderBase) case final to?) {
        // _busy thake jate abar submit na hoy.
        web.window.location.assign(to);
        return;
      }
      _error('internal');
    } on ApiError catch (e) {
      if (e.status == 401) return web.window.location.assign(loginHref(web.window.location.pathname));
      switch (e.code) {
        case 'otp_required':
          final text = _el('[data-otp-text]')?.textContent ?? '';
          _el('#checkout-otp-text')?.textContent = text.replaceAll('{phone}', '${e.details['phone_masked'] ?? ''}');
          otpBox?.removeAttribute('hidden');
          final code = _el('[name="otp_code"]') as web.HTMLInputElement?;
          code?.value = '';
          code?.focus();
        case 'price_changed':
          // Notun total → body bodlay → notun key (8.6 step 1); customer dekhe abar submit kore.
          _show(e.details);
          _error(e.code);
        case 'validation_failed':
          if (!_invalid(e.fields.keys)) _error(e.code);
        default:
          _error(e.code);
      }
    } finally {
      if (otp == null) _resetTurnstile();
    }
    _busy = false;
  }

  // "Onno area" te asol field `area_other`.
  web.HTMLElement? _input(String field) {
    final name = field == 'address.area' && _areaSelect?.value == '' ? 'area_other' : field;
    return _el('[name="$name"]:not([disabled])') as web.HTMLElement?;
  }

  // [field] er (null = shob) `aria-invalid` ar bhul er lekha muche.
  void _clear([String? field]) {
    final inputs = field == null
        ? '[aria-invalid]'
        : '[name="$field"]${field == 'address.area' ? ', [name="area_other"]' : ''}';
    final marked = _form?.querySelectorAll(inputs);
    for (var i = 0; i < (marked?.length ?? 0); i++) {
      (marked!.item(i) as web.Element)
        ..removeAttribute('aria-invalid')
        ..removeAttribute('aria-describedby');
    }
    final texts = _form?.querySelectorAll(field == null ? '[data-field-error]' : '[data-field-error="$field"]');
    for (var i = 0; i < (texts?.length ?? 0); i++) {
      (texts!.item(i) as web.Element).setAttribute('hidden', '');
    }
  }

  // Bhul field e `aria-invalid` ar nijer lekha (10.13 item 3), prothom tay focus. true = protiti field er lekha
  // dekhano geche, tai general box lage na.
  bool _invalid(Iterable<String> keys, {bool focus = true}) {
    var shown = keys.isNotEmpty;
    for (final key in keys.toList().reversed) {
      final f = checkoutField(key);
      final el = RegExp(r'^[a-z_.]+$').hasMatch(f) ? _input(f) : null;
      el?.setAttribute('aria-invalid', 'true');
      if (focus) el?.focus();
      // Readonly phone (account er) customer thik korte pare na, tar lekha bibhranti.
      final text = el == null || el.hasAttribute('readonly') ? null : _el('[data-field-error="$f"]');
      // Listed area te lekha lukano `#checkout-area-other` er bhetore.
      if (text == null || text.closest('[hidden]:not([data-field-error])') != null) {
        shown = false;
        continue;
      }
      text.removeAttribute('hidden');
      el!.setAttribute('aria-describedby', text.id);
    }
    return shown;
  }

  // Server er render kora lekha; ochena code e `internal`.
  String _text(String code) {
    final known = RegExp(r'^[a-z_]+$').hasMatch(code) ? code : 'internal';
    return (web.document.querySelector('[data-error="$known"]') ??
                web.document.querySelector('[data-error="internal"]'))
            ?.textContent ??
        '';
  }

  void _error(String? code) {
    final box = web.document.getElementById('checkout-error');
    if (box == null) return;
    box.textContent = code == null ? '' : _text(code);
    box.toggleAttribute('hidden', code == null);
  }

  void _resetTurnstile() {
    try {
      _turnstileReset();
    } catch (_) {
      // Script ashe ni (network); porer submit e Go `turnstile_failed` dey.
    }
  }

  @override
  Component build(BuildContext context) => const Component.empty();
}

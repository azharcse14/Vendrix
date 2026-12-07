import 'package:http/http.dart' as http;
import 'package:jaspr/jaspr.dart';
import 'package:shared/api/api_client.dart';
import 'package:universal_web/js_interop.dart';
import 'package:universal_web/web.dart' as web;

// Turnstile er token ekbar e shesh, tai bhul er por notun token.
@JS('turnstile.reset')
external void _turnstileReset();

/// `/complaint` er kaj (10.16 item 5): `#complaint` submit → BFF `/_/complaint` (JSON) → `#complaint-done`. Bhul hole
/// lekha form e thake. Lekha server e render (`[data-error]`), tai client er data nai.
@client
class ComplaintForm extends StatefulComponent {
  /// ComplaintForm.
  const ComplaintForm({super.key});

  @override
  State<ComplaintForm> createState() => _ComplaintFormState();
}

class _ComplaintFormState extends State<ComplaintForm> {
  bool _busy = false;
  late final ApiClient _bff = ApiClient(Uri.base, http.Client());

  @override
  void initState() {
    super.initState();
    if (!kIsWeb) return;
    final form = web.document.getElementById('complaint') as web.HTMLFormElement?;
    if (form == null) return;
    web.EventStreamProviders.submitEvent.forTarget(form).listen((e) {
      e.preventDefault();
      _send(form);
    });
  }

  Future<void> _send(web.HTMLFormElement form) async {
    if (_busy) return;
    _busy = true;
    _show('complaint-error', null);
    String value(String name) {
      final el = form.querySelector('[name="$name"]');
      if (el == null) return '';
      return el.tagName == 'TEXTAREA' ? (el as web.HTMLTextAreaElement).value : (el as web.HTMLInputElement).value;
    }

    try {
      await _bff.send(
        'POST',
        '/_/complaint',
        // Thik ei 6 ta: Go ochena field e `400`.
        body: {
          for (final k in const ['name', 'phone', 'message', 'order_number', 'turnstile_token', 'website']) k: value(k),
        },
      );
      // _busy thake: ek complaint ekbar.
      form.setAttribute('hidden', '');
      final done = web.document.getElementById('complaint-done') as web.HTMLElement?;
      done?.removeAttribute('hidden');
      done?.focus();
    } on ApiError catch (e) {
      _show('complaint-error', e.fields['phone'] == 'invalid_phone' ? 'invalid_phone' : e.code);
      _busy = false;
      try {
        _turnstileReset();
      } catch (_) {
        // Script ashe ni; porer send e Go `turnstile_failed` dey.
      }
    }
  }

  // Server er render kora lekha; ochena code e `internal`. Code selector e jay, tai shudhu `[a-z_]`.
  void _show(String id, String? code) {
    final box = web.document.getElementById(id);
    if (box == null) return;
    final known = code != null && RegExp(r'^[a-z_]+$').hasMatch(code) ? code : 'internal';
    final text = code == null
        ? null
        : (web.document.querySelector('[data-error="$known"]') ?? web.document.querySelector('[data-error="internal"]'))
              ?.textContent;
    box.textContent = text ?? '';
    box.toggleAttribute('hidden', text == null);
  }

  @override
  Component build(BuildContext context) => const Component.empty();
}

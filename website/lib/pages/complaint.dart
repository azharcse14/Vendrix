import 'package:jaspr/dom.dart';
import 'package:jaspr/server.dart';

import '../components/complaint_form.dart';
import '../components/site.dart';
import '../seo/meta.dart';

// `POST /_/complaint` e ashte pare emon code; lekha server e render, client shudhu dekhay.
const _errors = [
  'validation_failed',
  'invalid_phone',
  'turnstile_failed',
  'rate_limited',
  'forbidden',
  'network_error',
  'timeout',
  'internal',
];

/// `/complaint` (10.16 item 5): kaj [ComplaintForm] e (Turnstile JS chhara chole na, `/login` er moto). Form er
/// `action` BFF e, tai JS chhara submit e `?sent=1` ba `?error=` niye phire ashe. `required`/`maxlength` Go er shima:
/// bhul submit o ghontar 5 er gonay (7.8).
class ComplaintPage extends StatelessComponent {
  /// URL query (`sent`, `error`).
  final Map<String, String> query;

  /// ComplaintPage.
  const ComplaintPage(this.query, {super.key});

  @override
  Component build(BuildContext context) {
    final site = Site.of(context);
    final sent = query['sent'] == '1';
    final error = query['error'];
    Component field(String key, Component input) => label(classes: 'block space-y-1', [
      span(classes: 'text-sm', [.text(site.t(key))]),
      input,
    ]);
    return div(classes: 'mx-auto max-w-screen-sm space-y-4 px-4 py-8', [
      SeoHead(title: site.t('complaint.title')),
      h1([.text(site.t('complaint.title'))]),
      p(
        id: 'complaint-done',
        classes: 'notice notice-success',
        attributes: {'role': 'status', 'tabindex': '-1', if (!sent) 'hidden': ''},
        [.text(site.t('complaint.done'))],
      ),
      if (!sent) ...[
        Document.head(
          children: [script(src: 'https://challenges.cloudflare.com/turnstile/v0/api.js', async: true, defer: true)],
        ),
        Component.element(
          tag: 'noscript',
          children: [
            p([.text(site.t('complaint.noscript'))]),
          ],
        ),
        form(id: 'complaint', method: FormMethod.post, action: '/_/complaint', classes: 'card space-y-4', [
          p(classes: 'text-sm text-muted', [.text(site.t('complaint.intro'))]),
          field(
            'complaint.name',
            input(
              type: InputType.text,
              name: 'name',
              classes: 'input',
              attributes: {'required': '', 'maxlength': '100', 'autocomplete': 'name'},
            ),
          ),
          field(
            'complaint.phone',
            input(
              type: InputType.tel,
              name: 'phone',
              classes: 'input',
              attributes: {'required': '', 'inputmode': 'numeric', 'autocomplete': 'tel'},
            ),
          ),
          field(
            'complaint.order_number',
            input(type: InputType.text, name: 'order_number', classes: 'input', attributes: {'maxlength': '20'}),
          ),
          field(
            'complaint.message',
            textarea(name: 'message', classes: 'input', rows: 5, attributes: {'required': '', 'maxlength': '2000'}, []),
          ),
          // Honeypot (checkout er moto): manush dekhe na.
          div(
            classes: 'hidden',
            attributes: {'aria-hidden': 'true'},
            [
              input(type: InputType.text, name: 'website', attributes: {'tabindex': '-1', 'autocomplete': 'off'}),
            ],
          ),
          div(
            classes: 'cf-turnstile',
            attributes: {
              'data-sitekey': site.turnstileSiteKey,
              'data-response-field-name': 'turnstile_token',
              'data-language': site.locale,
            },
            [],
          ),
          button(type: ButtonType.submit, classes: 'btn btn-primary w-full', [.text(site.t('complaint.submit'))]),
        ]),
        const ComplaintForm(),
      ],
      p(
        id: 'complaint-error',
        classes: 'notice notice-danger text-sm',
        attributes: {'role': 'alert', if (error == null) 'hidden': ''},
        [if (error != null) .text(site.error(error))],
      ),
      div(
        attributes: {'hidden': ''},
        [
          for (final code in _errors) span(attributes: {'data-error': code}, [.text(site.error(code))]),
        ],
      ),
    ]);
  }
}

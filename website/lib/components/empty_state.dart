import 'package:jaspr/dom.dart';
import 'package:jaspr/jaspr.dart';

import 'icon.dart';

/// Khali ba kichu na paoa: gol icon, lekha, porer kaj er link.
Component emptyState(Icons icon, String text, {String? href, String? label}) => div(classes: 'empty-state', [
  span(classes: 'empty-icon', [Icon(icon, classes: 'size-9 shrink-0')]),
  p(classes: 'text-muted', [.text(text)]),
  if (href != null && label != null) a(href: href, classes: 'btn btn-primary', [.text(label)]),
]);

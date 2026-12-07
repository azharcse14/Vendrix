import 'package:admin/features/reviews/bloc/reviews_cubit.dart';
import 'package:admin/features/reviews/pages/reviews_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;

import '../../helpers.dart';

Map<String, Object?> reviewJson(int id, {bool hidden = false}) => {
  'id': id,
  'product_id': 3,
  'product_name': {'bn': 'চাল', 'en': 'Rice'},
  'order_id': 7,
  'order_number': 'SB-7',
  'reviewer_name': 'Karim',
  'rating': 4,
  'comment': 'Khub bhalo ' * 20,
  'is_hidden': hidden,
  'created_at': '2026-11-17T04:00:00Z',
  'updated_at': '2026-11-17T04:00:00Z',
};

const list = 'GET /api/admin/reviews';
const patch = 'PATCH /api/admin/reviews/1';

Future<FakeApi> pump(
  WidgetTester tester,
  Map<String, List<http.Response>> routes, {
  Size size = const Size(1280, 900),
}) async {
  final api = FakeApi({
    for (final e in routes.entries) e.key: [...e.value],
  });
  await pumpPage(
    tester,
    BlocProvider(
      create: (_) => ReviewsCubit(api.reviews)..load(),
      child: const ReviewsPage(),
    ),
    size: size,
  );
  return api;
}

Future<void> tap(WidgetTester tester, String key) async {
  await tester.ensureVisible(find.byKey(Key(key)));
  await tester.tap(find.byKey(Key(key)));
  await tester.pumpAndSettle();
}

void main() {
  for (final w in [360.0, 1280.0]) {
    testWidgets('list ${w.toInt()}px: overflow nai', (tester) async {
      await pump(tester, {
        list: [
          json(200, page([reviewJson(1), reviewJson(2, hidden: true)])),
        ],
      }, size: Size(w, 800));
      expect(tester.takeException(), isNull);
      expect(find.text('চাল'), findsNWidgets(2));
      expect(find.textContaining('Karim'), findsNWidgets(2));
      expect(find.textContaining('SB-7'), findsNWidgets(2));
      expect(find.textContaining('৪ তারা'), findsNWidgets(2));
    });
  }

  testWidgets('khali list', (tester) async {
    await pump(tester, {
      list: [json(200, page([]))],
    });
    expect(find.text('কিছু নেই'), findsOneWidget);
  });

  testWidgets('filter: sob, lukano, dekha jawa', (tester) async {
    final api = await pump(tester, {
      list: [
        json(200, page([reviewJson(1)])),
      ],
    });
    await tap(tester, 'reviews.filter.hidden');
    expect(api.calls.last, '$list?hidden=1');
    await tap(tester, 'reviews.filter.shown');
    expect(api.calls.last, '$list?hidden=0');
    await tap(tester, 'reviews.filter.all');
    expect(api.calls.last, list);
  });

  testWidgets('hide ar unhide: confirm chhara PATCH, tarpor abar load', (
    tester,
  ) async {
    final api = await pump(tester, {
      list: [
        json(200, page([reviewJson(1)])),
        json(200, page([reviewJson(1, hidden: true)])),
        json(200, page([reviewJson(1)])),
      ],
      patch: [json(200, reviewJson(1, hidden: true))],
    });
    await tap(tester, 'review.1.toggle');
    expect(find.byType(AlertDialog), findsNothing);
    expect(api.bodies[patch], {'is_hidden': true});
    expect(api.calls, [list, patch, list]);
    await tap(tester, 'review.1.toggle');
    expect(api.bodies[patch], {'is_hidden': false});
  });

  testWidgets('PATCH er bhul snackbar e, list thake', (tester) async {
    await pump(tester, {
      list: [
        json(200, page([reviewJson(1)])),
      ],
      patch: [err(403, 'forbidden')],
    });
    await tap(tester, 'review.1.toggle');
    expect(find.byType(SnackBar), findsOneWidget);
    expect(find.byKey(const Key('review.1.toggle')), findsOneWidget);
  });

  testWidgets('paging filter shoho; shesh row sorle ager page', (tester) async {
    final api = await pump(tester, {
      list: [
        json(200, page([reviewJson(2)], total: 21)),
        json(200, page([reviewJson(2)], total: 21)),
        json(200, page([reviewJson(1)], page: 2, total: 21)),
        json(200, page([], page: 2, total: 20)),
        json(200, page([reviewJson(2)], total: 20)),
      ],
      patch: [json(200, reviewJson(1, hidden: true))],
    });
    await tap(tester, 'reviews.filter.shown');
    await tap(tester, 'reviews.next');
    expect(api.calls.last, '$list?hidden=0&page=2');
    await tap(tester, 'review.1.toggle');
    expect(api.calls.last, '$list?hidden=0');
    expect(find.byKey(const Key('review.2')), findsOneWidget);
  });
}

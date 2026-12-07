import 'package:shared/shared.dart';
import 'package:test/test.dart';

void main() {
  group('Review model (7.2, 7.5, 7.7, 8.14, M9)', () {
    test('public review: comment null hote pare', () {
      final r = PublicReview.fromJson({
        'rating': 4,
        'comment': null,
        'reviewer_name': 'রহিম',
        'created_at': '2026-12-07T10:00:00+06:00',
      });
      expect(
        [r.rating, r.comment, r.reviewerName, r.createdAt],
        [4, null, 'রহিম', DateTime.utc(2026, 12, 7, 4)],
      );
    });
    test('order er review-joggo item: review null ba bhora, name e en nai', () {
      final a = ReviewItem.fromJson({
        'product_id': 9,
        'name': {'bn': 'মধু'},
        'can_review': true,
        'review': null,
      });
      expect(
        [a.productId, a.name.of('en'), a.canReview, a.review],
        [9, 'মধু', true, null],
      );
      final m = ReviewItem.fromJson({
        'product_id': 9,
        'name': {'bn': 'মধু', 'en': 'Honey'},
        'can_review': false,
        'review': {
          'rating': 5,
          'comment': 'ভালো',
          'reviewer_name': 'রহিম',
          'is_editable': false,
        },
      }).review!;
      expect(
        [m.rating, m.comment, m.reviewerName, m.isEditable],
        [5, 'ভালো', 'রহিম', false],
      );
    });
    test('admin row', () {
      final r = AdminReview.fromJson({
        'id': 3,
        'product_id': 9,
        'product_name': {'bn': 'মধু'},
        'order_id': 7,
        'order_number': 'SB-100001',
        'reviewer_name': 'রহিম',
        'rating': 2,
        'comment': null,
        'is_hidden': true,
        'created_at': '2026-12-07T04:00:00Z',
        'updated_at': '2026-12-07T05:00:00Z',
      });
      expect(
        [
          r.id,
          r.productId,
          r.productName.of('en'),
          r.orderId,
          r.orderNumber,
          r.reviewerName,
          r.rating,
          r.comment,
          r.isHidden,
          r.createdAt,
          r.updatedAt,
        ],
        [
          3,
          9,
          'মধু',
          7,
          'SB-100001',
          'রহিম',
          2,
          null,
          true,
          DateTime.utc(2026, 12, 7, 4),
          DateTime.utc(2026, 12, 7, 5),
        ],
      );
    });
    test('bhul type e FormatException', () {
      expect(
        () => PublicReview.fromJson({'rating': '4'}),
        throwsFormatException,
      );
    });
  });
}

import 'json.dart';
import 'localized_text.dart';

/// `GET /api/products/{slug}/reviews` er item (7.2): order, user ba ID nai.
class PublicReview {
  /// 1–5.
  final int rating;

  /// Plain text (newline thakte pare); na thakle null.
  final String? comment;

  /// Public naam.
  final String reviewerName;

  /// Kokhon.
  final DateTime createdAt;

  /// JSON theke.
  PublicReview.fromJson(Map<String, dynamic> j)
    : rating = field(j, 'rating'),
      comment = field(j, 'comment'),
      reviewerName = field(j, 'reviewer_name'),
      createdAt = time(j, 'created_at');
}

/// Customer er nijer review ([ReviewItem.review]).
class MyReview {
  /// 1–5.
  final int rating;

  /// Na thakle null.
  final String? comment;

  /// Public naam.
  final String reviewerName;

  /// 30 din er moddhe (server er niyom).
  final bool isEditable;

  /// JSON theke.
  MyReview.fromJson(Map<String, dynamic> j)
    : rating = field(j, 'rating'),
      comment = field(j, 'comment'),
      reviewerName = field(j, 'reviewer_name'),
      isEditable = field(j, 'is_editable');
}

/// `GET /api/orders/{token}/reviews` er ek product (7.5, 8.14 item 8).
class ReviewItem {
  /// `POST /api/reviews` er `product_id`.
  final int productId;

  /// Order er snapshot.
  final LocalizedText name;

  /// Ekhon submit sofol hobe.
  final bool canReview;

  /// Age na dile null.
  final MyReview? review;

  /// JSON theke.
  ReviewItem.fromJson(Map<String, dynamic> j)
    : productId = field(j, 'product_id'),
      name = LocalizedText.fromJson(field(j, 'name')),
      canReview = field(j, 'can_review'),
      review = j['review'] == null
          ? null
          : MyReview.fromJson(field(j, 'review'));
}

/// `GET /api/admin/reviews` er row (7.7, 11.9).
class AdminReview {
  /// ID gulo.
  final int id, productId, orderId;

  /// Product er ekhonkar naam.
  final LocalizedText productName;

  /// Order number, public naam.
  final String orderNumber, reviewerName;

  /// 1–5.
  final int rating;

  /// Na thakle null.
  final String? comment;

  /// Lukano.
  final bool isHidden;

  /// Toiri ar customer er shesh edit.
  final DateTime createdAt, updatedAt;

  /// JSON theke.
  AdminReview.fromJson(Map<String, dynamic> j)
    : id = field(j, 'id'),
      productId = field(j, 'product_id'),
      productName = LocalizedText.fromJson(field(j, 'product_name')),
      orderId = field(j, 'order_id'),
      orderNumber = field(j, 'order_number'),
      reviewerName = field(j, 'reviewer_name'),
      rating = field(j, 'rating'),
      comment = field(j, 'comment'),
      isHidden = field(j, 'is_hidden'),
      createdAt = time(j, 'created_at'),
      updatedAt = time(j, 'updated_at');
}

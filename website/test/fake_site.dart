// Page test er fake Go API (7.2 er shape) ar Site.
import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:jaspr/server.dart';
import 'package:shared/shared.dart';
import 'package:website/app.dart';
import 'package:website/components/site.dart';
import 'package:website/services/image.dart';

// Fake Go API (7.2 er shape).
Map<String, dynamic> card(String slug, int price, {bool inStock = true, String? image, int? compareAt}) => {
  'id': slug.length,
  'slug': slug,
  'name': 'নাম $slug',
  'unit': 'kg',
  'variable_weight': false,
  'price': price,
  'compare_at_price': compareAt,
  'in_stock': inStock,
  'rating': 0,
  'review_count': 0,
  'image': image,
};

/// Fake API te jawa URL (test clear kore).
final requests = <Uri>[];

const _json = {'content-type': 'application/json; charset=utf-8'};
final fakeApi = MockClient((r) async {
  requests.add(r.url);
  Object? body;
  switch (r.url.path) {
    case '/api/categories':
      body = [
        {
          'id': 1,
          'slug': 'chal',
          'name': 'চাল',
          'image_key': null,
          'children': [
            {'id': 2, 'slug': 'lal', 'name': 'লাল চাল', 'image_key': null, 'children': []},
          ],
        },
      ];
    case '/api/products':
      body = {
        // q=nothing: khali list (empty state).
        'items': r.url.queryParameters['q'] == 'nothing'
            ? []
            : [
                // 10% chhar (badge), 3% (badge na).
                card('red-rice', 18000, image: 'shops/1/rice.jpg', compareAt: 20000),
                card('chinigura', 16000, inStock: false, compareAt: 16500),
              ],
        'page': 1,
        'limit': 24,
        'total': r.url.queryParameters['q'] == 'nothing' ? 0 : 30,
      };
    case '/api/policies/terms':
      body = {'kind': 'terms', 'body': 'প্রথম <b>লাইন</b>\n\nদ্বিতীয়'};
    case '/api/products/red-rice':
      body = {
        'id': 1,
        'slug': 'red-rice',
        'name': 'লাল চাল',
        'description': 'প্রথম <script>x</script>\nদ্বিতীয়\n\nতৃতীয়',
        'unit': 'kg',
        'variable_weight': false,
        'category': 'lal',
        'attributes': <String, dynamic>{},
        'seo': {'description': 'SEO বিবরণ'},
        'rating': 4.5,
        'review_count': 24,
        'variants': [
          for (final (id, w, price, stock) in [(7, '১ কেজি', 18000, false), (8, '৫ কেজি', 85000, true)])
            {
              'id': id,
              'sku': 'R$id',
              'options': {'weight': w},
              'price': price,
              'compare_at_price': null,
              'nominal_weight_g': null,
              'in_stock': stock,
            },
        ],
        'images': [
          for (final k in ['a', 'b']) {'storage_key': 'shops/1/$k.jpg', 'alt': '', 'width': 800, 'height': 600},
        ],
      };
    case '/api/products/red-rice/reviews':
      // Mot 24, ek page e 20 (7.1); prothom tar comment e HTML ar newline.
      body = {
        'items': [
          for (var i = 0; i < 20; i++)
            {
              'rating': i == 0 ? 4 : 5,
              'comment': i == 0 ? 'ভালো <b>চাল</b>\nআবার নেব' : null,
              'reviewer_name': i == 0 ? 'রহিম <i>' : 'ক্রেতা $i',
              'created_at': '2026-11-16T04:00:00Z',
            },
        ],
        'page': 1,
        'limit': 20,
        'total': 24,
      };
    case '/api/products/honey/reviews':
      body = {'items': <Object>[], 'page': 1, 'limit': 20, 'total': 0};
    // `ghee/reviews` nai: review API fail (404).
    case '/api/products/honey':
      // Ek variant, 20% chhar, certificate (6.x `attributes`).
      body = {
        'id': 2,
        'slug': 'honey',
        'name': 'মধু',
        'description': '',
        'unit': 'piece',
        'variable_weight': false,
        'category': 'lal',
        'attributes': {
          'certification': {'name': 'BD Organic', 'doc_key': 'certs/a.pdf'},
          'origin': {'bn': 'নওগাঁ <b>', 'en': 'Naogaon'},
          'bfsa_number': 'BF-<i>1',
        },
        'seo': <String, dynamic>{},
        'rating': 0,
        'review_count': 0,
        'variants': [
          {
            'id': 9,
            'sku': 'H9',
            'options': {'size': '৫০০ গ্রাম'},
            'price': 40000,
            'compare_at_price': 50000,
            'nominal_weight_g': null,
            'in_stock': true,
          },
        ],
        'images': <Object>[],
      };
    case '/api/products/ghee':
      // v1.67 er ager data: `origin` shudhu lekha.
      body = {
        'id': 3,
        'slug': 'ghee',
        'name': 'ঘি',
        'description': '',
        'unit': 'piece',
        'variable_weight': false,
        'category': 'lal',
        'attributes': {'origin': 'পাবনা', 'bfsa_number': '  '},
        'seo': <String, dynamic>{},
        'rating': 0,
        'review_count': 0,
        'variants': <Object>[],
        'images': <Object>[],
      };
    default:
      return http.Response(
        jsonEncode({
          'error': {'code': 'not_found', 'message': 'x'},
        }),
        404,
        headers: _json,
      );
  }
  return http.Response(jsonEncode(body), 200, headers: _json);
});

/// Fake shop (`https://shop.test`), settings [settings].
Component site(Map<String, dynamic> settings, {String locale = 'bn'}) => Site(
  origin: 'https://shop.test',
  locale: locale,
  settings: PublicSettings(settings),
  translator: Translator(locale),
  catalog: CatalogRepository(ApiClient(Uri.parse('http://api.test'), fakeApi)),
  images: ImageUrls(Uri.parse('https://img.test'), resize: true),
  child: const App(),
);

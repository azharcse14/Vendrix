import 'package:bloc/bloc.dart';
import 'package:shared/shared.dart';

import '../../../core/safe_emit.dart';

typedef HomepageOption = ({String slug, LocalizedText name});

sealed class HomepageOptionsState {}

final class HomepageOptionsLoading extends HomepageOptionsState {}

final class HomepageOptionsFailed extends HomepageOptionsState {
  final ApiError error;
  HomepageOptionsFailed(this.error);
}

/// Featured bachair category ar product (slug + naam).
final class HomepageOptionsReady extends HomepageOptionsState {
  final List<HomepageOption> categories, products;
  HomepageOptionsReady(this.categories, this.products);
}

/// `/settings/homepage` er featured chip (11.3: API call cubit/repository diye, widget e na).
class HomepageOptionsCubit extends Cubit<HomepageOptionsState> with SafeEmit {
  final AdminCatalogRepository catalog;
  HomepageOptionsCubit(this.catalog) : super(HomepageOptionsLoading());

  Future<void> load() async {
    emit(HomepageOptionsLoading());
    try {
      final categories = await catalog.categories();
      // ponytail: shob product chip hishebe; hajar product hole server e khoja lagbe
      final products = <AdminProduct>[];
      for (var page = 1; ; page++) {
        final r = await catalog.products(page: page, limit: 100);
        products.addAll(r.items);
        if (r.items.isEmpty || products.length >= r.total) break;
      }
      emit(
        HomepageOptionsReady(
          [for (final c in categories) (slug: c.slug, name: c.name)],
          [for (final p in products) (slug: p.slug, name: p.name)],
        ),
      );
    } on ApiError catch (e) {
      emit(HomepageOptionsFailed(e));
    }
  }
}

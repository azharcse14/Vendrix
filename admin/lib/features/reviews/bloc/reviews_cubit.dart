import 'package:bloc/bloc.dart';
import 'package:shared/shared.dart';

import '../../../core/safe_emit.dart';

/// Review screen er obostha.
sealed class ReviewsState {}

/// Load hocche.
final class ReviewsLoading extends ReviewsState {}

/// Load er bhul.
final class ReviewsFailed extends ReviewsState {
  final ApiError error;
  ReviewsFailed(this.error);
}

/// Ek page (notun age); [error] shesh hide/unhide er bhul.
final class ReviewsLoaded extends ReviewsState {
  final Page<AdminReview> page;
  final bool busy;
  final ApiError? error;
  ReviewsLoaded(this.page, {this.busy = false, this.error});
}

/// `/reviews` (owner/admin, 11.9): list, lukano filter, hide/unhide.
class ReviewsCubit extends Cubit<ReviewsState> with SafeEmit, LatestLoad {
  final AdminReviewRepository repo;

  /// Filter; null = shob.
  bool? hidden;
  ReviewsCubit(this.repo) : super(ReviewsLoading());

  bool get _busy => switch (state) {
    ReviewsLoaded(:final busy) => busy,
    _ => false,
  };

  Future<void> load([int page = 1]) async {
    // kaj cholar majhe load busy muche dito (kaj duibar)
    if (!_busy) await _load(page);
  }

  Future<void> filter(bool? value) async {
    if (_busy) return;
    hidden = value;
    emit(ReviewsLoading());
    await _load(1);
  }

  Future<Page<AdminReview>> _fetch(int page) =>
      repo.reviews(hidden: hidden, page: page > 1 ? page : null);

  Future<void> _load(int page) => latest(() async {
    var p = await _fetch(page);
    // filter er page theke shesh row sore gele khali page na
    if (p.items.isEmpty && page > 1) p = await _fetch(page - 1);
    return ReviewsLoaded(p);
  }, ReviewsFailed.new);

  Future<void> setHidden(int id, bool value) async {
    final s = state;
    if (s is! ReviewsLoaded || s.busy) return;
    dropLoads();
    emit(ReviewsLoaded(s.page, busy: true));
    try {
      await repo.setHidden(id, value);
      await _load(s.page.page);
    } on ApiError catch (e) {
      emit(ReviewsLoaded(s.page, error: e));
    }
  }
}

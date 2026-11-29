import 'package:bloc/bloc.dart';
import 'package:shared/shared.dart';

import '../../../core/safe_emit.dart';

/// Variant er stock screen er obostha.
sealed class VariantStockState {}

/// Load hocche.
final class VariantStockLoading extends VariantStockState {}

/// Load er bhul.
final class VariantStockFailed extends VariantStockState {
  final ApiError error;
  VariantStockFailed(this.error);
}

/// Ek page batch (FIFO kram) ar ek page movement (notun age); [error] shesh kaj er bhul.
final class VariantStockLoaded extends VariantStockState {
  final Page<Batch> batches;
  final Page<Movement> movements;
  final bool busy;
  final ApiError? error;
  VariantStockLoaded(
    this.batches,
    this.movements, {
    this.busy = false,
    this.error,
  });
}

/// `/inventory/:variantId` (8.12, 11.7 item 2): batch, movement, stock entry (batch), komano (adjust/wastage).
class VariantStockCubit extends Cubit<VariantStockState> with SafeEmit {
  final InventoryRepository repo;
  final int variantId;
  int _batchPage = 1, _movementPage = 1;
  VariantStockCubit(this.repo, this.variantId) : super(VariantStockLoading());

  /// Na dile ager page (abar load).
  Future<void> load({int? batches, int? movements}) async {
    final s = state;
    // kaj cholar majhe page bodol busy muche dito (stock dubar)
    if (s is VariantStockLoaded && s.busy) return;
    _batchPage = batches ?? _batchPage;
    _movementPage = movements ?? _movementPage;
    await _load();
  }

  Future<void> _load() async {
    try {
      emit(
        VariantStockLoaded(
          await repo.batches(
            variantId,
            page: _batchPage > 1 ? _batchPage : null,
          ),
          await repo.movements(
            variantId: variantId,
            page: _movementPage > 1 ? _movementPage : null,
          ),
        ),
      );
    } on ApiError catch (e) {
      emit(VariantStockFailed(e));
    }
  }

  Future<void> _run(Future<void> Function() action) async {
    final s = state;
    if (s is! VariantStockLoaded || s.busy) return;
    emit(VariantStockLoaded(s.batches, s.movements, busy: true));
    try {
      await action();
    } on ApiError catch (e) {
      return emit(VariantStockLoaded(s.batches, s.movements, error: e));
    }
    // kaj hoye geche: refetch fail e Failed (abar load); purono data dekhale staff abar dito
    _movementPage = 1; // notun movement sobar upore
    await _load();
  }

  /// Stock barano shudhu batch diye (8.12).
  Future<void> addBatch(
    int quantity, {
    int? costPrice,
    String? batchCode,
    String? harvestDate,
    String? expiryDate,
  }) => _run(
    () => repo.createBatch(
      variantId,
      quantity,
      costPrice: costPrice,
      batchCode: batchCode,
      harvestDate: harvestDate,
      expiryDate: expiryDate,
    ),
  );

  /// Shudhu komano: [quantity] > 0, API te `change = -quantity`; [reason] `wastage` ba `adjust`, note lagbe.
  Future<void> reduce(int quantity, String reason, String note) =>
      _run(() => repo.adjust(variantId, -quantity, reason, note));
}

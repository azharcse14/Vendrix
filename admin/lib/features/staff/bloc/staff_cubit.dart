import 'package:bloc/bloc.dart';
import 'package:shared/shared.dart';

import '../../../core/safe_emit.dart';

/// Staff screen er obostha.
sealed class StaffState {}

/// Load hocche.
final class StaffLoading extends StaffState {}

/// Load er bhul.
final class StaffFailed extends StaffState {
  final ApiError error;
  StaffFailed(this.error);
}

/// Ek page staff (purono age); [error] shesh kaj er bhul. Temporary password state e rakha hoy na (ekbar dialog e).
final class StaffLoaded extends StaffState {
  final Page<Staff> page;
  final bool busy;
  final ApiError? error;
  StaffLoaded(this.page, {this.busy = false, this.error});
}

/// `/staff` (owner, 11.7 item 11): create, role/active, reset.
class StaffCubit extends Cubit<StaffState> with SafeEmit {
  final StaffRepository repo;
  StaffCubit(this.repo) : super(StaffLoading());

  Future<void> load([int page = 1]) async {
    final s = state;
    // kaj cholar majhe page bodol busy muche dito (kaj duibar)
    if (s is StaffLoaded && s.busy) return;
    await _load(page);
  }

  Future<void> _load(int page) async {
    try {
      emit(StaffLoaded(await repo.staff(page: page > 1 ? page : null)));
    } on ApiError catch (e) {
      emit(StaffFailed(e));
    }
  }

  /// Kaj er uttor (temporary password ba null); kaj er bhul hole null ar state e error. Porer list load fail holeo
  /// uttor ferot (temporary password ar paoa jay na).
  Future<T?> _run<T>(Future<T> Function() action) async {
    final s = state;
    if (s is! StaffLoaded || s.busy) return null;
    emit(StaffLoaded(s.page, busy: true));
    final T r;
    try {
      r = await action();
    } on ApiError catch (e) {
      emit(StaffLoaded(s.page, error: e));
      return null;
    }
    // kaj hoye geche: refetch fail e Failed (abar load); purono data dekhale staff abar dito
    await _load(s.page.page);
    return r;
  }

  /// Notun staff → temporary password (ekbar dekhano).
  Future<String?> create(String email, String name, String role) =>
      _run<String?>(
        () async => (await repo.create(email, name, role)).tempPassword,
      );

  /// Notun temporary password; TOTP muche, staff abar setup kore (8.3).
  Future<String?> reset(int id) => _run(() => repo.reset(id));

  /// Shudhu deya field (role ba active bodlale oi staff er session bondho, server e).
  Future<void> update(int id, {String? role, bool? isActive}) =>
      _run(() => repo.update(id, role: role, isActive: isActive));
}

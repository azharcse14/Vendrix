import 'package:bloc/bloc.dart';
import 'package:shared/shared.dart' show ApiError;

/// Page chere gele (cubit close) pore asha uttor fele dey; na hole `emit` `StateError` dey (console error).
mixin SafeEmit<S> on Cubit<S> {
  @override
  void emit(S state) {
    if (!isClosed) super.emit(state);
  }
}

/// List er load, `busy` kaj ache emon cubit e. Kaj er ager cholti load er uttor busy muche dito (button chalu,
/// anurodh duibar); tai shudhu shesh load er uttor, ar kaj shurute [dropLoads]. Kaj cholar majhe notun load na:
/// oi check cubit er `load` e.
mixin LatestLoad<S> on Cubit<S> {
  var _seq = 0;

  void dropLoads() => _seq++;

  Future<void> latest(
    Future<S> Function() fetch,
    S Function(ApiError) failed,
  ) async {
    final seq = ++_seq;
    S next;
    try {
      next = await fetch();
    } on ApiError catch (e) {
      next = failed(e);
    }
    if (seq == _seq) emit(next);
  }
}

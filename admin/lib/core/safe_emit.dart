import 'package:bloc/bloc.dart';

/// Page chere gele (cubit close) pore asha uttor fele dey; na hole `emit` `StateError` dey (console error).
mixin SafeEmit<S> on Cubit<S> {
  @override
  void emit(S state) {
    if (!isClosed) super.emit(state);
  }
}

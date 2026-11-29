import 'package:bloc/bloc.dart';
import 'package:shared/shared.dart';

import '../../../core/safe_emit.dart';

/// Backend er allowed list (`shop.providers`, `shop_credentials` er CHECK).
const credentialProviders = [
  'sslcommerz',
  'bkash',
  'nagad',
  'sms',
  'steadfast',
  'pathao',
  'redx',
];

typedef CredentialItem = ({String provider, DateTime updatedAt});

/// Credential screen er obostha. Secret kokhono ekhane rakha hoy na (state log ba devtools e jay).
sealed class CredentialsState {}

final class CredentialsLoading extends CredentialsState {}

final class CredentialsFailed extends CredentialsState {
  final ApiError error;
  CredentialsFailed(this.error);
}

/// Set kora provider; [error] shesh `PUT` ba tar porer list er bhul, [saved] `PUT` safol.
final class CredentialsReady extends CredentialsState {
  final List<CredentialItem> items;
  final bool busy, saved;
  final ApiError? error;
  CredentialsReady(
    this.items, {
    this.busy = false,
    this.saved = false,
    this.error,
  });
}

/// `/settings/credentials` (11.8 item 9): list ar write-only `PUT`.
class CredentialsCubit extends Cubit<CredentialsState> with SafeEmit {
  final AdminCredentialRepository repo;
  CredentialsCubit(this.repo) : super(CredentialsLoading());

  Future<void> load() async {
    emit(CredentialsLoading());
    try {
      emit(CredentialsReady(await repo.credentials()));
    } on ApiError catch (e) {
      emit(CredentialsFailed(e));
    }
  }

  Future<void> save(String provider, Map<String, Object?> secret) async {
    final s = state;
    if (s is! CredentialsReady || s.busy) return;
    emit(CredentialsReady(s.items, busy: true));
    var saved = false;
    try {
      await repo.setCredential(provider, secret);
      saved = true;
      emit(CredentialsReady(await repo.credentials(), saved: true));
    } on ApiError catch (e) {
      emit(CredentialsReady(s.items, saved: saved, error: e));
    }
  }
}

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/settings/data/account_security_api.dart';

/// The signed-in user's passkeys (oldest first, as registered).
final AsyncNotifierProvider<PasskeysController, List<PasskeyDto>>
passkeysControllerProvider =
    AsyncNotifierProvider.autoDispose<PasskeysController, List<PasskeyDto>>(
      PasskeysController.new,
    );

/// Loads, renames and removes passkeys.
class PasskeysController extends AsyncNotifier<List<PasskeyDto>> {
  @override
  Future<List<PasskeyDto>> build() =>
      ref.read(accountSecurityApiProvider).listPasskeys();

  /// Reloads the list, keeping the current list visible meanwhile.
  Future<void> reload() async {
    ref.invalidateSelf();
    try {
      await future;
    } on Object {
      // The error is exposed through `state`.
    }
  }

  /// Renames [passkey]. Throws [ApiException] on failure.
  Future<void> rename(PasskeyDto passkey, String nickname) async {
    await ref
        .read(accountSecurityApiProvider)
        .renamePasskey(passkey.id, nickname);
    await reload();
  }

  /// Removes [passkey]. Returns false when it was already gone (404).
  /// Throws [ApiException] for other failures (including the coded refusal
  /// `last_sign_in_method`).
  Future<bool> remove(PasskeyDto passkey) async {
    try {
      await ref.read(accountSecurityApiProvider).deletePasskey(passkey.id);
    } on ApiException catch (error) {
      if (error.code != ErrorObjectCode.notFound) {
        rethrow;
      }
      await reload();
      return false;
    }
    await reload();
    return true;
  }
}

/// Linked sign-in identities of the signed-in user.
final AsyncNotifierProvider<IdentitiesController, List<IdentityDto>>
identitiesControllerProvider =
    AsyncNotifierProvider.autoDispose<IdentitiesController, List<IdentityDto>>(
      IdentitiesController.new,
    );

/// Loads and unlinks identities.
class IdentitiesController extends AsyncNotifier<List<IdentityDto>> {
  @override
  Future<List<IdentityDto>> build() =>
      ref.read(accountSecurityApiProvider).listIdentities();

  /// Reloads the list.
  Future<void> reload() async {
    ref.invalidateSelf();
    try {
      await future;
    } on Object {
      // The error is exposed through `state`.
    }
  }

  /// Unlinks Google. Throws [ApiException] (e.g. `last_sign_in_method`).
  Future<void> unlinkGoogle() async {
    await ref.read(accountSecurityApiProvider).unlinkIdentity('google');
    await reload();
  }
}

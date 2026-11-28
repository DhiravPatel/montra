import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Work that must run while the session is still valid, right before the
/// person signs out (this device or everywhere): for example removing this
/// device's push registration. Hooks are best effort: a failing hook never
/// stops the sign-out.
typedef SignOutHook = Future<void> Function();

/// The registered [SignOutHook]s. `AuthController` runs them before
/// `POST /auth/logout` / `/auth/logout-all`.
class SignOutHooks {
  final List<SignOutHook> _hooks = <SignOutHook>[];

  /// Registers [hook]; returns a function that unregisters it.
  void Function() add(SignOutHook hook) {
    _hooks.add(hook);
    return () => _hooks.remove(hook);
  }

  /// Runs every hook, in order, swallowing failures.
  Future<void> run() async {
    for (final SignOutHook hook in List<SignOutHook>.of(_hooks)) {
      try {
        await hook();
      } on Object {
        // Best effort (the server also drops the session's registrations).
      }
    }
  }
}

/// The app's sign-out hooks.
final Provider<SignOutHooks> signOutHooksProvider = Provider<SignOutHooks>(
  (Ref ref) => SignOutHooks(),
);

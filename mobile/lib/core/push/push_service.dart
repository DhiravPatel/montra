import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/auth/sign_out_hooks.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/push/push_endpoints_api.dart';
import 'package:montra_mobile/core/push/push_messaging.dart';
import 'package:montra_mobile/core/storage/preferences_store.dart';

/// Why phone notifications cannot be turned on in this build.
enum PushUnavailableReason {
  /// The build has no push plugin, or was built without
  /// `--dart-define=PUSH_ENABLED=true`.
  notInBuild,

  /// The build still carries the placeholder Firebase files (project id
  /// `montra-placeholder`), so messaging was not initialised.
  placeholderCredentials,

  /// This server has no FCM credentials (`push-config.fcm.available` is
  /// false): registering would record deliveries that are never sent.
  serverNotConfigured,
}

/// Phone notifications on this device, as the settings screen shows them.
@immutable
sealed class PushState {
  const PushState();
}

/// Cannot be turned on here; see [reason].
final class PushUnavailable extends PushState {
  /// Creates the state.
  const PushUnavailable(this.reason);

  /// Why.
  final PushUnavailableReason reason;

  @override
  bool operator ==(Object other) =>
      other is PushUnavailable && other.reason == reason;

  @override
  int get hashCode => reason.hashCode;
}

/// Available, not turned on for this device (or not signed in).
final class PushOff extends PushState {
  /// Creates the state.
  const PushOff();

  @override
  bool operator ==(Object other) => other is PushOff;

  @override
  int get hashCode => 1;
}

/// The phone blocks notifications from Montra; only the system settings
/// can change that.
final class PushDenied extends PushState {
  /// Creates the state.
  const PushDenied();

  @override
  bool operator ==(Object other) => other is PushDenied;

  @override
  int get hashCode => 2;
}

/// This device is registered for the current session.
final class PushOn extends PushState {
  /// Creates the state.
  const PushOn(this.endpointId);

  /// The server's id of this device's registration.
  final String endpointId;

  @override
  bool operator ==(Object other) =>
      other is PushOn && other.endpointId == endpointId;

  @override
  int get hashCode => endpointId.hashCode;
}

/// The device produced no registration token (iOS before the APNs token,
/// no connection to FCM). The person can try again.
class PushTokenUnavailableException implements Exception {
  /// Creates the exception.
  const PushTokenUnavailableException();

  @override
  String toString() => 'PushTokenUnavailableException';
}

/// Phone notifications for this device (MOB-005).
///
/// Started once from `main()` ([start]). Permission is requested only from
/// [turnOn], after the person tapped "Turn on push" and read what is sent.
/// The FCM token is registered with `POST /me/push-endpoints` (kind `fcm`,
/// device model and app version as the label), re-registered when the
/// platform rotates it, and removed when the person turns push off or signs
/// out. Taps on notifications and foreground messages are exposed as
/// [opened] and [received]; the app layer resolves them against the API
/// (payload text is never trusted) and navigates.
final NotifierProvider<PushService, PushState> pushServiceProvider =
    NotifierProvider<PushService, PushState>(PushService.new);

/// See [pushServiceProvider].
class PushService extends Notifier<PushState> {
  final StreamController<PushMessage> _opened =
      StreamController<PushMessage>.broadcast();
  final StreamController<PushMessage> _received =
      StreamController<PushMessage>.broadcast();
  final List<StreamSubscription<Object?>> _subscriptions =
      <StreamSubscription<Object?>>[];

  bool _started = false;
  bool _ready = false;
  Future<void>? _starting;
  Future<void>? _syncing;

  /// Notifications the person tapped (background or terminated app).
  Stream<PushMessage> get opened => _opened.stream;

  /// Messages that arrived while the app was in the foreground.
  Stream<PushMessage> get received => _received.stream;

  PushMessaging get _messaging => ref.read(pushMessagingProvider);
  PushEndpointsApi get _api => ref.read(pushEndpointsApiProvider);
  PreferencesStore get _prefs => ref.read(preferencesStoreProvider);

  @override
  PushState build() {
    final void Function() removeHook = ref
        .read(signOutHooksProvider)
        .add(_beforeSignOut);
    ref.onDispose(() {
      removeHook();
      for (final StreamSubscription<Object?> s in _subscriptions) {
        unawaited(s.cancel());
      }
      _subscriptions.clear();
      unawaited(_opened.close());
      unawaited(_received.close());
    });
    ref.listen<AuthState>(authControllerProvider, (
      AuthState? previous,
      AuthState next,
    ) {
      if (!_ready) {
        return;
      }
      if (next is SignedIn && previous is! SignedIn) {
        unawaited(sync());
      } else if (next is SignedOut && previous is SignedIn) {
        _onSignedOut();
      }
    });
    return _messaging.isAvailable
        ? const PushOff()
        : const PushUnavailable(PushUnavailableReason.notInBuild);
  }

  /// Initialises messaging when the build has it, and follows the session.
  /// Safe to call more than once.
  Future<void> start() => _starting ??= _start();

  Future<void> _start() async {
    if (_started) {
      return;
    }
    _started = true;
    final PushMessaging messaging = _messaging;
    if (!messaging.isAvailable) {
      state = const PushUnavailable(PushUnavailableReason.notInBuild);
      return;
    }
    try {
      await messaging.initialize();
    } on Object {
      // Unusable Firebase files: behave like a build without push.
      state = const PushUnavailable(PushUnavailableReason.notInBuild);
      return;
    }
    final String? project = messaging.projectId;
    if (project == null ||
        project.isEmpty ||
        project == PushBuild.placeholderProjectId) {
      state = const PushUnavailable(
        PushUnavailableReason.placeholderCredentials,
      );
      return;
    }
    _ready = true;
    _subscriptions
      ..add(messaging.onTokenRefresh.listen(_onTokenRefresh))
      ..add(
        messaging.onMessageOpened.listen((PushMessage m) {
          if (!m.isEmpty) {
            _opened.add(m);
          }
        }),
      )
      ..add(messaging.onForegroundMessage.listen(_received.add));
    if (ref.read(authControllerProvider) is SignedIn) {
      await sync();
    }
    final PushMessage? initial = await messaging.initialMessage();
    if (initial != null && !initial.isEmpty) {
      _opened.add(initial);
    }
  }

  /// Re-reads the device's permission and the server's configuration and
  /// registers this device when the person turned push on here before.
  /// Called after sign-in and when the app returns to the foreground.
  Future<void> sync() => _syncing ??= _sync().whenComplete(() {
    _syncing = null;
  });

  Future<void> _sync() async {
    if (!_ready || ref.read(authControllerProvider) is! SignedIn) {
      return;
    }
    final PushPermission permission = await _messaging.permissionStatus();
    if (!ref.mounted) {
      return;
    }
    if (permission == PushPermission.denied) {
      state = const PushDenied();
      return;
    }
    if (!await _serverReady()) {
      return;
    }
    if (!await _prefs.readPushEnabled()) {
      if (state is! PushOn) {
        state = const PushOff();
      }
      return;
    }
    try {
      await _register();
    } on Object {
      // Offline or refused: shown as off; the person can turn it on again.
      if (ref.mounted && state is! PushOn) {
        state = const PushOff();
      }
    }
  }

  /// False (and the state set) when the server cannot send to phones.
  /// Unreachable server: assume it can, so the person is not blocked.
  Future<bool> _serverReady() async {
    try {
      final PushConfigDto config = await _api.config();
      if (!config.fcm.available) {
        if (ref.mounted) {
          state = const PushUnavailable(
            PushUnavailableReason.serverNotConfigured,
          );
        }
        return false;
      }
    } on Object {
      // Decided when the call succeeds next time.
    }
    return true;
  }

  /// Asks the phone for permission (the first time) and registers this
  /// device. Returns false when the phone refused (state [PushDenied]).
  /// Throws [ApiException] when the server refused the registration and
  /// [PushTokenUnavailableException] when the device has no token yet.
  Future<bool> turnOn() async {
    if (!_ready || state is PushUnavailable) {
      return false;
    }
    final PushPermission permission = await _messaging.requestPermission();
    if (!ref.mounted) {
      return false;
    }
    if (permission != PushPermission.granted) {
      await _prefs.writePushEnabled(false);
      if (ref.mounted) {
        state = const PushDenied();
      }
      return false;
    }
    await _register();
    await _prefs.writePushEnabled(true);
    return true;
  }

  /// Removes this device's registration and token; stays off until the
  /// person turns push on again here.
  Future<void> turnOff() async {
    await _prefs.writePushEnabled(false);
    await _unregister(deleteToken: true);
    if (ref.mounted) {
      state = const PushOff();
    }
  }

  Future<void> _register() async {
    final String? token = await _messaging.token();
    if (token == null) {
      throw const PushTokenUnavailableException();
    }
    final String id = await _api.register(
      token: token,
      deviceLabel: _deviceLabel(ref.read(appConfigProvider)),
    );
    if (ref.mounted) {
      state = PushOn(id);
    }
  }

  /// "Google Pixel 8 · Montra 1.0.0+1": the device model (never the owner's
  /// device name) and the app version.
  static String _deviceLabel(AppConfig config) {
    final String device = config.deviceName?.trim() ?? '';
    final String app = 'Montra ${config.clientVersion}';
    return device.isEmpty ? app : '$device · $app';
  }

  Future<void> _onTokenRefresh(String token) async {
    final PushState current = state;
    if (current is! PushOn || ref.read(authControllerProvider) is! SignedIn) {
      return;
    }
    try {
      final String id = await _api.register(
        token: token,
        deviceLabel: _deviceLabel(ref.read(appConfigProvider)),
      );
      if (ref.mounted) {
        state = PushOn(id);
      }
      if (id != current.endpointId) {
        await _remove(current.endpointId);
      }
    } on Object {
      // The old registration stays until the server reports it gone.
    }
  }

  /// Sign-out hook: remove the registration while the session is valid,
  /// invalidate the token, and forget the choice (the next person on this
  /// phone decides for themselves).
  Future<void> _beforeSignOut() async {
    if (!_ready) {
      return;
    }
    await _prefs.writePushEnabled(false);
    await _unregister(deleteToken: true);
    if (ref.mounted) {
      state = const PushOff();
    }
  }

  /// The session ended otherwise (expired, revoked): the server no longer
  /// delivers to it. Keep the device's choice so the same person gets push
  /// back after signing in again.
  void _onSignedOut() {
    if (state is PushOn || state is PushDenied) {
      state = const PushOff();
    }
  }

  Future<void> _unregister({required bool deleteToken}) async {
    final PushState current = state;
    if (current is PushOn) {
      await _remove(current.endpointId);
    }
    if (deleteToken) {
      try {
        await _messaging.deleteToken();
      } on Object {
        // Best effort.
      }
    }
  }

  Future<void> _remove(String id) async {
    try {
      await _api.remove(id);
    } on ApiException catch (error) {
      if (error.code != ErrorObjectCode.notFound &&
          error.kind != ApiErrorKind.sessionEnded) {
        rethrow;
      }
    }
  }
}

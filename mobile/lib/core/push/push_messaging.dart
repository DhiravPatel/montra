import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Build-time facts about mobile push (MOB-005).
///
/// Push is wired into the build only when it is passed
/// `--dart-define=PUSH_ENABLED=true` **and** the Firebase files in the
/// project are the owner's real ones. The committed
/// `android/app/google-services.json` and `ios/Runner/GoogleService-Info.plist`
/// are labelled placeholders for the project id [placeholderProjectId];
/// with them, or without the define, the app never initialises messaging
/// and the notification settings show "not set up in this build".
abstract final class PushBuild {
  /// Raw `--dart-define=PUSH_ENABLED=...` value (empty when not provided).
  static const String enabledDefine = String.fromEnvironment('PUSH_ENABLED');

  /// Whether this build asked for push to be initialised.
  static bool get enabled => enabledDefine.trim().toLowerCase() == 'true';

  /// The project id of the committed placeholder Firebase files.
  static const String placeholderProjectId = 'montra-placeholder';
}

/// What the device said when asked to show notifications.
enum PushPermission {
  /// Notifications may be shown (including iOS "provisional").
  granted,

  /// The person refused, or the system blocks the app.
  denied,

  /// Never asked yet.
  notDetermined,
}

/// The parts of a push message the app trusts: the notification's id and
/// its deep link (an app path). Any text in the payload is ignored; the
/// app re-reads the notification from the API before showing or opening
/// anything.
@immutable
class PushMessage {
  /// Creates a message.
  const PushMessage({this.notificationId, this.deepLink});

  /// Reads the identifiers from a message's `data` map; everything else is
  /// dropped. Empty values count as absent.
  factory PushMessage.fromData(Map<String, Object?> data) {
    String? text(String key) {
      final Object? value = data[key];
      if (value is! String) {
        return null;
      }
      final String trimmed = value.trim();
      return trimmed.isEmpty ? null : trimmed;
    }

    return PushMessage(
      notificationId: text('notification_id'),
      deepLink: text('deep_link'),
    );
  }

  /// `notifications.id` of the notification this message announces.
  final String? notificationId;

  /// The notification's `deep_link` (a web route carrying ids only).
  final String? deepLink;

  /// Whether the message names anything the app can act on.
  bool get isEmpty => notificationId == null && deepLink == null;

  @override
  bool operator ==(Object other) =>
      other is PushMessage &&
      other.notificationId == notificationId &&
      other.deepLink == deepLink;

  @override
  int get hashCode => Object.hash(notificationId, deepLink);

  @override
  String toString() => 'PushMessage(${notificationId == null ? '' : 'id'})';
}

/// The push plugin as the app uses it. `FirebasePushMessaging` (in
/// `firebase_push_messaging.dart`) wraps `firebase_messaging`;
/// [UnavailablePushMessaging] is the no-op for builds without push and
/// for tests, which fake this interface instead of the plugin.
abstract interface class PushMessaging {
  /// False when this build bundles no usable push plugin: nothing else may
  /// be called.
  bool get isAvailable;

  /// Initialises the SDK (reads the platform's Firebase files). Call once,
  /// before anything else; throws when the files are unusable.
  Future<void> initialize();

  /// The Firebase project id the build was configured with, after
  /// [initialize]. The placeholder files report
  /// [PushBuild.placeholderProjectId].
  String? get projectId;

  /// The current permission, without asking.
  Future<PushPermission> permissionStatus();

  /// Shows the system permission prompt (Android 13+ `POST_NOTIFICATIONS`,
  /// iOS alerts/badges/sounds). Only called after the person tapped
  /// "Turn on push" and read what is sent.
  Future<PushPermission> requestPermission();

  /// The device's registration token, or null when the platform has none
  /// yet (for example iOS before the APNs token arrives).
  Future<String?> token();

  /// Invalidates the registration token so the device stops receiving.
  Future<void> deleteToken();

  /// New tokens when the platform rotates them; the registration on the
  /// server must follow.
  Stream<String> get onTokenRefresh;

  /// Messages that arrive while the app is in the foreground.
  Stream<PushMessage> get onForegroundMessage;

  /// Messages whose system notification the person tapped while the app
  /// was in the background.
  Stream<PushMessage> get onMessageOpened;

  /// The message whose notification started the app from a terminated
  /// state, once; null otherwise.
  Future<PushMessage?> initialMessage();
}

/// The push plugin of a build without push: unavailable, nothing happens.
final class UnavailablePushMessaging implements PushMessaging {
  /// Creates the no-op plugin.
  const UnavailablePushMessaging();

  @override
  bool get isAvailable => false;

  @override
  Future<void> initialize() async {}

  @override
  String? get projectId => null;

  @override
  Future<PushPermission> permissionStatus() async =>
      PushPermission.notDetermined;

  @override
  Future<PushPermission> requestPermission() async => PushPermission.denied;

  @override
  Future<String?> token() async => null;

  @override
  Future<void> deleteToken() async {}

  @override
  Stream<String> get onTokenRefresh => const Stream<String>.empty();

  @override
  Stream<PushMessage> get onForegroundMessage =>
      const Stream<PushMessage>.empty();

  @override
  Stream<PushMessage> get onMessageOpened => const Stream<PushMessage>.empty();

  @override
  Future<PushMessage?> initialMessage() async => null;
}

/// The push plugin of this build. `Bootstrap` overrides it with the
/// Firebase implementation when [PushBuild.enabled]; the default is the
/// no-op, which is also what tests get unless they override it.
final Provider<PushMessaging> pushMessagingProvider = Provider<PushMessaging>(
  (Ref ref) => const UnavailablePushMessaging(),
);

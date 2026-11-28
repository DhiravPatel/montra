import 'package:firebase_core/firebase_core.dart';
import 'package:firebase_messaging/firebase_messaging.dart';
import 'package:montra_mobile/core/push/push_messaging.dart';

/// [PushMessaging] over `firebase_core` + `firebase_messaging` (Firebase
/// Cloud Messaging on Android and, through APNs, on iOS). Created by
/// `Bootstrap` only when the build asked for push
/// (`--dart-define=PUSH_ENABLED=true`); never in tests.
///
/// The server sends through the FCM HTTP v1 API to **registration tokens**
/// (`backend/internal/notifications/fcm.go`), so this wrapper uses the
/// token API (`getToken`, `onTokenRefresh`, `deleteToken`). firebase_messaging
/// 17 marks it deprecated in favour of the Installation-ID "direct send"
/// API (`register`/`onRegistered`), which the backend does not speak; the
/// ignores below are deliberate and go away when the server moves.
final class FirebasePushMessaging implements PushMessaging {
  /// Creates the plugin wrapper.
  FirebasePushMessaging();

  FirebaseMessaging? _messaging;

  @override
  bool get isAvailable => true;

  @override
  Future<void> initialize() async {
    if (Firebase.apps.isEmpty) {
      // Options come from the platform files (google-services.json,
      // GoogleService-Info.plist); nothing is compiled into Dart.
      await Firebase.initializeApp();
    }
    final FirebaseMessaging messaging = FirebaseMessaging.instance;
    // Foreground messages are shown by the app itself (an in-app banner),
    // never as a second system notification.
    await messaging.setForegroundNotificationPresentationOptions(
      alert: false,
      badge: false,
      sound: false,
    );
    _messaging = messaging;
  }

  FirebaseMessaging get _m {
    final FirebaseMessaging? m = _messaging;
    if (m == null) {
      throw StateError('FirebasePushMessaging.initialize() was not awaited');
    }
    return m;
  }

  @override
  String? get projectId =>
      Firebase.apps.isEmpty ? null : Firebase.app().options.projectId;

  @override
  Future<PushPermission> permissionStatus() async =>
      _permission(await _m.getNotificationSettings());

  @override
  Future<PushPermission> requestPermission() async => _permission(
    await _m.requestPermission(alert: true, badge: true, sound: true),
  );

  static PushPermission _permission(NotificationSettings settings) =>
      switch (settings.authorizationStatus) {
        AuthorizationStatus.authorized ||
        AuthorizationStatus.provisional => PushPermission.granted,
        AuthorizationStatus.denied ||
        AuthorizationStatus.deniedPermanently => PushPermission.denied,
        AuthorizationStatus.notDetermined => PushPermission.notDetermined,
      };

  @override
  Future<String?> token() async {
    try {
      // ignore: deprecated_member_use, see the class comment
      final String? token = await _m.getToken();
      return token == null || token.isEmpty ? null : token;
    } on FirebaseException {
      // iOS before the APNs token exists, or a transient FCM failure: the
      // caller reports "could not get a push address" and the person can
      // try again.
      return null;
    }
  }

  @override
  Future<void> deleteToken() async {
    try {
      // ignore: deprecated_member_use, see the class comment
      await _m.deleteToken();
    } on FirebaseException {
      // Best effort: the server registration is removed regardless.
    }
  }

  @override
  // ignore: deprecated_member_use, see the class comment
  Stream<String> get onTokenRefresh => _m.onTokenRefresh;

  @override
  Stream<PushMessage> get onForegroundMessage =>
      FirebaseMessaging.onMessage.map(_message);

  @override
  Stream<PushMessage> get onMessageOpened =>
      FirebaseMessaging.onMessageOpenedApp.map(_message);

  @override
  Future<PushMessage?> initialMessage() async {
    final RemoteMessage? message = await _m.getInitialMessage();
    return message == null ? null : _message(message);
  }

  static PushMessage _message(RemoteMessage message) =>
      PushMessage.fromData(message.data);
}

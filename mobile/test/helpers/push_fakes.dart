import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/push/push_endpoints_api.dart';
import 'package:montra_mobile/core/push/push_messaging.dart';
import 'package:montra_mobile/core/push/system_settings.dart';
import 'package:montra_mobile/core/storage/preferences_store.dart';

import 'fakes.dart';

class MockPushEndpointsApi extends Mock implements PushEndpointsApi {}

/// A controllable stand-in for the push plugin: no Firebase in tests.
class FakePushMessaging implements PushMessaging {
  /// Creates the fake.
  FakePushMessaging({
    this.isAvailable = true,
    this.projectId = 'montra-real-project',
    this.permission = PushPermission.notDetermined,
    this.nextToken = 'fcm-token-0001-abcdefghijklmnopqrstuvwxyz',
    this.initial,
  });

  @override
  bool isAvailable;

  /// Project id reported after [initialize].
  @override
  String? projectId;

  /// Permission the device reports and gives when asked.
  PushPermission permission;

  /// What [requestPermission] answers (defaults to granting).
  PushPermission grantOnRequest = PushPermission.granted;

  /// Token the device hands out, or null for "none yet".
  String? nextToken;

  /// Message that started the app, if any.
  PushMessage? initial;

  /// Whether [initialize] throws.
  bool initializeFails = false;

  int initializeCalls = 0;
  int permissionRequests = 0;
  int deletedTokens = 0;

  final StreamController<String> tokenRefresh =
      StreamController<String>.broadcast();
  final StreamController<PushMessage> foreground =
      StreamController<PushMessage>.broadcast();
  final StreamController<PushMessage> opened =
      StreamController<PushMessage>.broadcast();

  /// Closes the fake's streams (registered with `addTearDown` by tests).
  Future<void> close() async {
    await tokenRefresh.close();
    await foreground.close();
    await opened.close();
  }

  @override
  Future<void> initialize() async {
    initializeCalls++;
    if (initializeFails) {
      throw StateError('bad Firebase files');
    }
  }

  @override
  Future<PushPermission> permissionStatus() async => permission;

  @override
  Future<PushPermission> requestPermission() async {
    permissionRequests++;
    permission = grantOnRequest;
    return permission;
  }

  @override
  Future<String?> token() async => nextToken;

  @override
  Future<void> deleteToken() async => deletedTokens++;

  @override
  Stream<String> get onTokenRefresh => tokenRefresh.stream;

  @override
  Stream<PushMessage> get onForegroundMessage => foreground.stream;

  @override
  Stream<PushMessage> get onMessageOpened => opened.stream;

  @override
  Future<PushMessage?> initialMessage() async => initial;
}

/// [PreferencesStore] kept in memory.
class MemoryPreferencesStore implements PreferencesStore {
  ThemeMode? theme;
  bool installed = true;
  bool pushEnabled = false;

  @override
  Future<ThemeMode?> readThemeMode() async => theme;

  @override
  Future<void> writeThemeMode(ThemeMode mode) async => theme = mode;

  @override
  Future<bool> hasInstallMarker() async => installed;

  @override
  Future<void> writeInstallMarker() async => installed = true;

  @override
  Future<bool> readPushEnabled() async => pushEnabled;

  @override
  Future<void> writePushEnabled(bool enabled) async => pushEnabled = enabled;
}

/// Records attempts to open the phone's notification settings.
class FakeSettingsLauncher implements SystemSettingsLauncher {
  FakeSettingsLauncher({this.succeeds = true});

  bool succeeds;
  int opened = 0;

  @override
  Future<bool> openNotificationSettings() async {
    opened++;
    return succeeds;
  }
}

/// An [AuthController] whose state tests set directly.
class FakeAuthController extends AuthController {
  FakeAuthController(this.initial);

  final AuthState initial;

  @override
  AuthState build() => initial;

  /// Moves the session to [next].
  void set(AuthState next) => state = next;
}

/// A signed-in session for [FakeAuthController].
SignedIn signedInState() => SignedIn(user: UserDto.fromJson(userJson()));

/// Overrides for the push service's collaborators.
List<Override> pushOverrides({
  required FakePushMessaging messaging,
  required MockPushEndpointsApi api,
  required MemoryPreferencesStore prefs,
  FakeSettingsLauncher? launcher,
}) => <Override>[
  pushMessagingProvider.overrideWithValue(messaging),
  pushEndpointsApiProvider.overrideWithValue(api),
  preferencesStoreProvider.overrideWithValue(prefs),
  systemSettingsLauncherProvider.overrideWithValue(
    launcher ?? FakeSettingsLauncher(),
  ),
];

/// A `PushEndpointDTO` JSON object.
Map<String, Object?> pushEndpointJson({
  String id = 'ep-this',
  String kind = 'fcm',
  String? deviceLabel = 'Google Pixel 8 · Montra 1.0.0+1',
  bool currentSession = true,
  String createdAt = '2026-11-10T09:00:00Z',
  String? lastUsedAt,
  String? disabledAt,
}) => <String, Object?>{
  'id': id,
  'kind': kind,
  'device_label': ?deviceLabel,
  'current_session': currentSession,
  'created_at': createdAt,
  'last_used_at': ?lastUsedAt,
  'disabled_at': ?disabledAt,
};

/// A `PushEndpointDTO`.
PushEndpointDto pushEndpoint({
  String id = 'ep-this',
  String kind = 'fcm',
  String? deviceLabel = 'Google Pixel 8 · Montra 1.0.0+1',
  bool currentSession = true,
  String? disabledAt,
}) => PushEndpointDto.fromJson(
  pushEndpointJson(
    id: id,
    kind: kind,
    deviceLabel: deviceLabel,
    currentSession: currentSession,
    disabledAt: disabledAt,
  ),
);

/// A `PushConfigDTO` with FCM [available].
PushConfigDto pushConfig({bool available = true}) =>
    PushConfigDto.fromJson(<String, Object?>{
      'web_push': <String, Object?>{'available': false},
      'fcm': <String, Object?>{'available': available},
    });

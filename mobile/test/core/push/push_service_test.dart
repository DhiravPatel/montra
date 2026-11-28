import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/auth/session_tokens.dart';
import 'package:montra_mobile/core/auth/sign_out_hooks.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/push/push_messaging.dart';
import 'package:montra_mobile/core/push/push_service.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';

import '../../helpers/fakes.dart';
import '../../helpers/push_fakes.dart';

/// MOB-005: the push service initialises only when the build has push and
/// real Firebase files, asks for permission only from "Turn on push",
/// registers and removes the device's token, follows token rotation and
/// the session, and surfaces tapped and foreground messages.
void main() {
  late FakePushMessaging messaging;
  late MockPushEndpointsApi api;
  late MemoryPreferencesStore prefs;
  late FakeAuthController auth;

  setUp(() {
    messaging = FakePushMessaging();
    addTearDown(messaging.close);
    api = MockPushEndpointsApi();
    prefs = MemoryPreferencesStore();
    when(() => api.config()).thenAnswer((_) async => pushConfig());
    when(
      () => api.register(
        token: any(named: 'token'),
        deviceLabel: any(named: 'deviceLabel'),
      ),
    ).thenAnswer((_) async => 'ep-1');
    when(() => api.remove(any())).thenAnswer((_) async {});
  });

  ProviderContainer container({AuthState initial = const SignedOut()}) {
    auth = FakeAuthController(initial);
    final ProviderContainer c = ProviderContainer(
      retry: (int retryCount, Object error) => null,
      overrides: <Override>[
        appConfigProvider.overrideWithValue(testConfig),
        connectivityMonitorProvider.overrideWithValue(
          FakeConnectivityMonitor(),
        ),
        secureStoreProvider.overrideWithValue(MemorySecureStore()),
        authControllerProvider.overrideWith(() => auth),
        ...pushOverrides(messaging: messaging, api: api, prefs: prefs),
      ],
    );
    addTearDown(c.dispose);
    return c;
  }

  Future<void> settle() => Future<void>.delayed(Duration.zero);

  group('availability', () {
    test('a build without the plugin is "not in this build" and never '
        'touches Firebase', () async {
      messaging.isAvailable = false;
      final ProviderContainer c = container(initial: signedInState());
      final PushService service = c.read(pushServiceProvider.notifier);
      expect(
        c.read(pushServiceProvider),
        const PushUnavailable(PushUnavailableReason.notInBuild),
      );
      await service.start();
      expect(messaging.initializeCalls, 0);
      expect(messaging.permissionRequests, 0);
      expect(await service.turnOn(), isFalse);
      verifyNever(
        () => api.register(
          token: any(named: 'token'),
          deviceLabel: any(named: 'deviceLabel'),
        ),
      );
    });

    test('the placeholder Firebase project is detected at runtime', () async {
      messaging.projectId = PushBuild.placeholderProjectId;
      final ProviderContainer c = container(initial: signedInState());
      await c.read(pushServiceProvider.notifier).start();
      expect(
        c.read(pushServiceProvider),
        const PushUnavailable(PushUnavailableReason.placeholderCredentials),
      );
      expect(messaging.initializeCalls, 1);
      verifyNever(() => api.config());
    });

    test('unusable Firebase files behave like a build without push', () async {
      messaging.initializeFails = true;
      final ProviderContainer c = container(initial: signedInState());
      await c.read(pushServiceProvider.notifier).start();
      expect(
        c.read(pushServiceProvider),
        const PushUnavailable(PushUnavailableReason.notInBuild),
      );
    });

    test('a server without FCM credentials is reported', () async {
      when(() => api.config())
          .thenAnswer((_) async => pushConfig(available: false));
      final ProviderContainer c = container(initial: signedInState());
      await c.read(pushServiceProvider.notifier).start();
      expect(
        c.read(pushServiceProvider),
        const PushUnavailable(PushUnavailableReason.serverNotConfigured),
      );
    });

    test('an unreachable server does not block the person', () async {
      when(() => api.config()).thenThrow(const ApiException.invalidResponse());
      final ProviderContainer c = container(initial: signedInState());
      await c.read(pushServiceProvider.notifier).start();
      expect(c.read(pushServiceProvider), const PushOff());
    });
  });

  group('turning on', () {
    test(
      'permission is requested only from turnOn, then the token is '
      'registered with kind fcm, the device model and the app version',
      () async {
        final ProviderContainer c = container(initial: signedInState());
        final PushService service = c.read(pushServiceProvider.notifier);
        await service.start();
        expect(c.read(pushServiceProvider), const PushOff());
        expect(messaging.permissionRequests, 0);

        expect(await service.turnOn(), isTrue);
        expect(messaging.permissionRequests, 1);
        final VerificationResult sent = verify(
          () => api.register(
            token: captureAny(named: 'token'),
            deviceLabel: captureAny(named: 'deviceLabel'),
          ),
        )..called(1);
        expect(sent.captured, <Object?>[
          'fcm-token-0001-abcdefghijklmnopqrstuvwxyz',
          'Google Pixel 8 · Montra 1.0.0+1',
        ]);
        expect(c.read(pushServiceProvider), const PushOn('ep-1'));
        expect(prefs.pushEnabled, isTrue);
      },
    );

    test('a refused permission is "denied": nothing is registered and the '
        'choice is not remembered', () async {
      messaging.grantOnRequest = PushPermission.denied;
      final ProviderContainer c = container(initial: signedInState());
      final PushService service = c.read(pushServiceProvider.notifier);
      await service.start();
      expect(await service.turnOn(), isFalse);
      expect(c.read(pushServiceProvider), const PushDenied());
      expect(prefs.pushEnabled, isFalse);
      verifyNever(
        () => api.register(
          token: any(named: 'token'),
          deviceLabel: any(named: 'deviceLabel'),
        ),
      );
    });

    test('no token yet is reported, not registered', () async {
      messaging.nextToken = null;
      final ProviderContainer c = container(initial: signedInState());
      final PushService service = c.read(pushServiceProvider.notifier);
      await service.start();
      await expectLater(
        service.turnOn,
        throwsA(isA<PushTokenUnavailableException>()),
      );
      expect(c.read(pushServiceProvider), const PushOff());
      expect(prefs.pushEnabled, isFalse);
    });

    test('a server refusal keeps push off and surfaces the error', () async {
      when(
        () => api.register(
          token: any(named: 'token'),
          deviceLabel: any(named: 'deviceLabel'),
        ),
      ).thenThrow(const ApiException.invalidResponse());
      final ProviderContainer c = container(initial: signedInState());
      final PushService service = c.read(pushServiceProvider.notifier);
      await service.start();
      await expectLater(service.turnOn, throwsA(isA<ApiException>()));
      expect(c.read(pushServiceProvider), const PushOff());
      expect(prefs.pushEnabled, isFalse);
    });

    test(
      'a device already blocking notifications shows "denied" on sign-in '
      'and recovers when the permission is granted in the settings',
      () async {
        messaging.permission = PushPermission.denied;
        final ProviderContainer c = container(initial: signedInState());
        final PushService service = c.read(pushServiceProvider.notifier);
        await service.start();
        expect(c.read(pushServiceProvider), const PushDenied());

        prefs.pushEnabled = true; // turned on earlier on this phone
        messaging.permission = PushPermission.granted;
        await service.sync();
        expect(c.read(pushServiceProvider), const PushOn('ep-1'));
      },
    );
  });

  group('turning off and signing out', () {
    test('turnOff removes the registration and the token', () async {
      final ProviderContainer c = container(initial: signedInState());
      final PushService service = c.read(pushServiceProvider.notifier);
      await service.start();
      await service.turnOn();
      await service.turnOff();
      verify(() => api.remove('ep-1')).called(1);
      expect(messaging.deletedTokens, 1);
      expect(c.read(pushServiceProvider), const PushOff());
      expect(prefs.pushEnabled, isFalse);
    });

    test('a registration already gone on the server is fine', () async {
      when(() => api.remove(any())).thenThrow(
        ApiException.fromResponse(_response(404, ErrorObjectCode.notFound)),
      );
      final ProviderContainer c = container(initial: signedInState());
      final PushService service = c.read(pushServiceProvider.notifier);
      await service.start();
      await service.turnOn();
      await service.turnOff();
      expect(c.read(pushServiceProvider), const PushOff());
    });

    test('the sign-out hook removes the registration while the session is '
        'valid and forgets the choice', () async {
      final ProviderContainer c = container(initial: signedInState());
      final PushService service = c.read(pushServiceProvider.notifier);
      await service.start();
      await service.turnOn();
      await c.read(signOutHooksProvider).run();
      verify(() => api.remove('ep-1')).called(1);
      expect(messaging.deletedTokens, 1);
      expect(c.read(pushServiceProvider), const PushOff());
      expect(prefs.pushEnabled, isFalse);
    });

    test('an expired session keeps the choice: the same person gets push '
        'back after signing in again', () async {
      final ProviderContainer c = container(initial: signedInState());
      final PushService service = c.read(pushServiceProvider.notifier);
      await service.start();
      await service.turnOn();

      auth.set(const SignedOut(reason: SessionEndReason.expired));
      await settle();
      expect(c.read(pushServiceProvider), const PushOff());
      expect(prefs.pushEnabled, isTrue);
      verifyNever(() => api.remove(any()));

      when(
        () => api.register(
          token: any(named: 'token'),
          deviceLabel: any(named: 'deviceLabel'),
        ),
      ).thenAnswer((_) async => 'ep-2');
      auth.set(signedInState());
      await settle();
      await settle();
      expect(c.read(pushServiceProvider), const PushOn('ep-2'));
      expect(messaging.permissionRequests, 1, reason: 'asked once, earlier');
    });

    test('signed out at start: nothing is registered until sign-in', () async {
      prefs.pushEnabled = true;
      messaging.permission = PushPermission.granted;
      final ProviderContainer c = container();
      await c.read(pushServiceProvider.notifier).start();
      expect(c.read(pushServiceProvider), const PushOff());
      verifyNever(
        () => api.register(
          token: any(named: 'token'),
          deviceLabel: any(named: 'deviceLabel'),
        ),
      );
      auth.set(signedInState());
      await settle();
      await settle();
      expect(c.read(pushServiceProvider), const PushOn('ep-1'));
    });
  });

  group('token rotation and messages', () {
    test(
      'a rotated token is registered and the old registration removed',
      () async {
        final ProviderContainer c = container(initial: signedInState());
        final PushService service = c.read(pushServiceProvider.notifier);
        await service.start();
        await service.turnOn();
        when(
          () => api.register(
            token: 'fcm-token-0002-rotated',
            deviceLabel: any(named: 'deviceLabel'),
          ),
        ).thenAnswer((_) async => 'ep-2');
        messaging.tokenRefresh.add('fcm-token-0002-rotated');
        await settle();
        await settle();
        expect(c.read(pushServiceProvider), const PushOn('ep-2'));
        verify(() => api.remove('ep-1')).called(1);
      },
    );

    test('a rotated token while push is off changes nothing', () async {
      final ProviderContainer c = container(initial: signedInState());
      await c.read(pushServiceProvider.notifier).start();
      messaging.tokenRefresh.add('fcm-token-0002-rotated');
      await settle();
      verifyNever(
        () => api.register(
          token: any(named: 'token'),
          deviceLabel: any(named: 'deviceLabel'),
        ),
      );
    });

    test('tapped notifications (including the one that started the app) and '
        'foreground messages are surfaced with ids and links only', () async {
      messaging.initial = PushMessage.fromData(<String, Object?>{
        'notification_id': 'n-start',
        'deep_link': '/goals/g-1',
        'title': 'ignored payload text',
      });
      final ProviderContainer c = container(initial: signedInState());
      final PushService service = c.read(pushServiceProvider.notifier);
      final List<PushMessage> opened = <PushMessage>[];
      final List<PushMessage> received = <PushMessage>[];
      service.opened.listen(opened.add);
      service.received.listen(received.add);
      await service.start();
      messaging.opened.add(
        const PushMessage(notificationId: 'n-2', deepLink: '/planning/bills'),
      );
      messaging.opened.add(const PushMessage()); // nothing to act on
      messaging.foreground.add(const PushMessage(notificationId: 'n-3'));
      await settle();
      expect(opened, <PushMessage>[
        const PushMessage(notificationId: 'n-start', deepLink: '/goals/g-1'),
        const PushMessage(notificationId: 'n-2', deepLink: '/planning/bills'),
      ]);
      expect(received, <PushMessage>[const PushMessage(notificationId: 'n-3')]);
    });
  });

  test('PushMessage keeps identifiers only and treats blanks as absent', () {
    final PushMessage m = PushMessage.fromData(<String, Object?>{
      'notification_id': ' n-1 ',
      'deep_link': '',
      'body': 'Amount ₹1,200 at Big Mart',
      'category': 'budget',
    });
    expect(m.notificationId, 'n-1');
    expect(m.deepLink, isNull);
    expect(m.isEmpty, isFalse);
    expect(m.toString(), isNot(contains('Big Mart')));
    expect(PushMessage.fromData(<String, Object?>{}).isEmpty, isTrue);
  });
}

Response<Object?> _response(int status, ErrorObjectCode code) =>
    Response<Object?>(
      requestOptions: RequestOptions(path: '/me/push-endpoints/x'),
      statusCode: status,
      data: errorBody(code),
    );

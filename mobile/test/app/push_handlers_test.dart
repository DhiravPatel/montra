import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/push_handlers.dart';
import 'package:montra_mobile/app/router/app_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/push/push_messaging.dart';
import 'package:montra_mobile/core/push/push_service.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';
import 'package:montra_mobile/features/notifications/application/unread_count.dart';
import 'package:montra_mobile/features/notifications/data/notifications_api.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';

import '../helpers/fakes.dart';
import '../helpers/notifications_fakes.dart';
import '../helpers/push_fakes.dart';

/// MOB-005: a tapped push notification is re-read from the API (and marked
/// read) and opened through the centre's route mapping; a foreground
/// message refreshes the badge and shows a banner with the server's title.
void main() {
  late MockNotificationsApi notifications;
  late FakePushMessaging messaging;
  late MockPushEndpointsApi api;
  late MemoryPreferencesStore store;

  setUpAll(registerNotificationFallbacks);

  setUp(() {
    notifications = MockNotificationsApi();
    messaging = FakePushMessaging();
    addTearDown(messaging.close);
    api = MockPushEndpointsApi();
    store = MemoryPreferencesStore();
    when(() => api.config()).thenAnswer((_) async => pushConfig());
    when(() => notifications.unreadCount()).thenAnswer((_) async => 3);
    when(
      () => notifications.update(
        any(),
        read: any(named: 'read'),
        archived: any(named: 'archived'),
      ),
    ).thenAnswer(
      (_) async => notification(id: 'n-1', readAt: '2026-11-16T10:00:00Z'),
    );
    when(
      () => notifications.list(
        unread: any(named: 'unread'),
        archived: any(named: 'archived'),
        category: any(named: 'category'),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => notificationPage(<NotificationDto>[
        notification(id: 'n-1', title: 'New friend request'),
      ]),
    );
  });

  /// The real route table with [PushHandlers] installed the way the app
  /// does (inside the MaterialApp builder).
  Future<({GoRouter router, ProviderContainer container})> pump(
    WidgetTester tester, {
    AuthState auth = const SignedOut(),
    bool signedIn = true,
  }) async {
    final GoRouter router = GoRouter(
      initialLocation: AppRoutes.home,
      routes: buildAppRoutes(),
    );
    addTearDown(router.dispose);
    final ProviderContainer container = ProviderContainer(
      retry: (int retryCount, Object error) => null,
      overrides: <Override>[
        appConfigProvider.overrideWithValue(testConfig),
        connectivityMonitorProvider.overrideWithValue(
          FakeConnectivityMonitor(),
        ),
        secureStoreProvider.overrideWithValue(MemorySecureStore()),
        authControllerProvider.overrideWith(
          () => FakeAuthController(signedIn ? signedInState() : auth),
        ),
        notificationsApiProvider.overrideWithValue(notifications),
        ...pushOverrides(messaging: messaging, api: api, prefs: store),
      ],
    );
    addTearDown(container.dispose);
    await tester.pumpWidget(
      UncontrolledProviderScope(
        container: container,
        child: MaterialApp.router(
          theme: AppTheme.light(),
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          routerConfig: router,
          builder: (BuildContext context, Widget? child) =>
              PushHandlers(router: router, child: child!),
        ),
      ),
    );
    await container.read(pushServiceProvider.notifier).start();
    await tester.pump();
    return (router: router, container: container);
  }

  testWidgets('a tapped notification is marked read on the server and opens '
      "the server's deep link, not the payload's", (WidgetTester tester) async {
    final ({GoRouter router, ProviderContainer container}) r = await pump(
      tester,
    );
    final int revision = r.container.read(notificationsRevisionProvider);
    messaging.opened.add(
      const PushMessage(
        notificationId: 'n-1',
        deepLink: '/transactions/forged-id',
      ),
    );
    await tester.pumpAndSettle();
    verify(() => notifications.update('n-1', read: true)).called(1);
    expect(
      r.router.state.uri.toString(),
      appRouteForDeepLink('/friends?tab=requests'),
    );
    expect(
      r.container.read(notificationsRevisionProvider),
      greaterThan(revision),
    );
  });

  testWidgets('the notification that started the app opens the same way', (
    WidgetTester tester,
  ) async {
    messaging.initial = const PushMessage(notificationId: 'n-1');
    final ({GoRouter router, ProviderContainer container}) r = await pump(
      tester,
    );
    await tester.pumpAndSettle();
    verify(() => notifications.update('n-1', read: true)).called(1);
    expect(
      r.router.state.uri.toString(),
      appRouteForDeepLink('/friends?tab=requests'),
    );
  });

  testWidgets('without a session only the allow-listed app path of the '
      'payload is used, so the router can ask for sign-in first', (
    WidgetTester tester,
  ) async {
    final ({GoRouter router, ProviderContainer container}) r = await pump(
      tester,
      signedIn: false,
    );
    messaging.opened.add(
      const PushMessage(notificationId: 'n-1', deepLink: '/planning/bills/b-1'),
    );
    await tester.pumpAndSettle();
    verifyNever(
      () => notifications.update(
        any(),
        read: any(named: 'read'),
        archived: any(named: 'archived'),
      ),
    );
    expect(r.router.state.uri.toString(), AppRoutes.billDetail('b-1'));
  });

  testWidgets('a link the app has no screen for, or a failed re-read, opens '
      'the notification centre', (WidgetTester tester) async {
    when(
      () => notifications.update(
        any(),
        read: any(named: 'read'),
        archived: any(named: 'archived'),
      ),
    ).thenThrow(StateError('offline'));
    final ({GoRouter router, ProviderContainer container}) r = await pump(
      tester,
    );
    messaging.opened.add(
      const PushMessage(
        notificationId: 'n-9',
        deepLink: 'https://evil.example/phish',
      ),
    );
    await tester.pumpAndSettle();
    expect(r.router.state.uri.toString(), AppRoutes.notifications);
  });

  testWidgets('a foreground message refreshes the unread count and shows a '
      "banner with the server's title; View opens it", (
    WidgetTester tester,
  ) async {
    final ({GoRouter router, ProviderContainer container}) r = await pump(
      tester,
    );
    final int revision = r.container.read(notificationsRevisionProvider);
    messaging.foreground.add(
      const PushMessage(notificationId: 'n-1', deepLink: '/friends'),
    );
    await tester.pumpAndSettle();
    expect(
      r.container.read(notificationsRevisionProvider),
      greaterThan(revision),
    );
    expect(find.text('New friend request'), findsOneWidget);
    verifyNever(
      () => notifications.update(
        any(),
        read: any(named: 'read'),
        archived: any(named: 'archived'),
      ),
    );
    await tester.tap(find.text('View'));
    await tester.pumpAndSettle();
    verify(() => notifications.update('n-1', read: true)).called(1);
    expect(
      r.router.state.uri.toString(),
      appRouteForDeepLink('/friends?tab=requests'),
    );
  });

  testWidgets('a foreground message the app cannot re-read shows a generic '
      'banner (payload text is never shown)', (WidgetTester tester) async {
    when(
      () => notifications.list(
        unread: any(named: 'unread'),
        archived: any(named: 'archived'),
        category: any(named: 'category'),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenThrow(StateError('offline'));
    await pump(tester);
    messaging.foreground.add(const PushMessage(notificationId: 'n-7'));
    await tester.pumpAndSettle();
    expect(find.text('You have a new notification'), findsOneWidget);
  });
}

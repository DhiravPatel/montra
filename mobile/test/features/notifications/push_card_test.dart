import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/push/push_messaging.dart';
import 'package:montra_mobile/core/push/push_service.dart';
import 'package:montra_mobile/features/insights/data/insights_api.dart';
import 'package:montra_mobile/features/notifications/data/notifications_api.dart';
import 'package:montra_mobile/features/settings/data/preferences_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/insights_feature_fakes.dart';
import '../../helpers/notifications_fakes.dart';
import '../../helpers/push_fakes.dart';
import '../../helpers/router_app.dart';

/// MOB-005: the push card on the notification settings screen, in every
/// state, with the permission-first flow and the device list.
void main() {
  late MockNotificationsApi notifications;
  late MockPreferencesApi prefs;
  late MockInsightsApi insights;
  late FakePushMessaging messaging;
  late MockPushEndpointsApi api;
  late MemoryPreferencesStore store;
  late FakeSettingsLauncher launcher;

  setUpAll(() {
    registerFinanceFallbacks();
    registerNotificationFallbacks();
  });

  setUp(() {
    notifications = MockNotificationsApi();
    prefs = MockPreferencesApi();
    insights = MockInsightsApi();
    messaging = FakePushMessaging();
    addTearDown(messaging.close);
    api = MockPushEndpointsApi();
    store = MemoryPreferencesStore();
    launcher = FakeSettingsLauncher();
    when(() => notifications.unreadCount()).thenAnswer((_) async => 0);
    when(() => notifications.preferences())
        .thenAnswer((_) async => preferenceList());
    when(() => prefs.preferences()).thenAnswer((_) async => preferences());
    when(() => insights.mutes()).thenAnswer((_) async => <InsightMuteDto>[]);
    when(() => api.config()).thenAnswer((_) async => pushConfig());
    when(
      () => api.register(
        token: any(named: 'token'),
        deviceLabel: any(named: 'deviceLabel'),
      ),
    ).thenAnswer((_) async => 'ep-this');
    when(() => api.remove(any())).thenAnswer((_) async {});
    when(() => api.list()).thenAnswer(
      (_) async => <PushEndpointDto>[
        pushEndpoint(),
        pushEndpoint(
          id: 'ep-tablet',
          deviceLabel: 'Samsung Galaxy Tab S9 · Montra 1.0.0+1',
          currentSession: false,
        ),
        pushEndpoint(
          id: 'ep-browser',
          kind: 'webpush',
          deviceLabel: 'Chrome on macOS',
          currentSession: false,
        ),
        pushEndpoint(
          id: 'ep-old',
          deviceLabel: 'Old phone',
          currentSession: false,
          disabledAt: '2026-11-12T10:00:00Z',
        ),
      ],
    );
  });

  List<Override> overrides() => <Override>[
    notificationsApiProvider.overrideWithValue(notifications),
    preferencesApiProvider.overrideWithValue(prefs),
    insightsApiProvider.overrideWithValue(insights),
    ...pushOverrides(
      messaging: messaging,
      api: api,
      prefs: store,
      launcher: launcher,
    ),
  ];

  /// Opens the settings with the push service started (as `main()` does).
  Future<({Widget app, GoRouter router})> pump(
    WidgetTester tester, {
    Locale locale = const Locale('en'),
  }) async {
    final ({Widget app, GoRouter router}) r = routedApp(
      '/notifications/settings',
      overrides: overrides(),
      locale: locale,
    );
    await tester.pumpWidget(r.app);
    final ProviderScope scope = tester.widget<ProviderScope>(
      find.byType(ProviderScope).first,
    );
    final ProviderContainer container = ProviderScope.containerOf(
      tester.element(find.byWidget(scope.child)),
    );
    await container.read(pushServiceProvider.notifier).start();
    await tester.pumpAndSettle();
    return r;
  }

  Finder pushSwitch(String category) => find.descendant(
    of: find.ancestor(of: find.text(category), matching: find.byType(Card)),
    matching: find.widgetWithText(SwitchListTile, 'Phone notifications'),
  );

  testWidgets('a build without push says so and the per-category push '
      'switches explain it', (WidgetTester tester) async {
    messaging.isAvailable = false;
    await pump(tester);
    expect(find.text('Phone notifications are not set up'), findsOneWidget);
    expect(find.byKey(const Key('push.turnOn')), findsNothing);
    expect(messaging.initializeCalls, 0);
    await tester.scrollUntilVisible(
      find.text('Budgets'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
    expect(find.text('Not set up in this version of the app'), findsWidgets);
  });

  testWidgets('the placeholder Firebase project shows the same honest state', (
    WidgetTester tester,
  ) async {
    messaging.projectId = PushBuild.placeholderProjectId;
    await pump(tester);
    expect(find.text('Phone notifications are not set up'), findsOneWidget);
    expect(
      find.textContaining("doesn't receive push notifications"),
      findsOneWidget,
    );
    expect(find.byKey(const Key('push.turnOn')), findsNothing);
  });

  testWidgets('a server without FCM credentials is named as the reason', (
    WidgetTester tester,
  ) async {
    when(() => api.config())
        .thenAnswer((_) async => pushConfig(available: false));
    await pump(tester);
    expect(find.text('Phone notifications are not set up'), findsOneWidget);
    expect(find.textContaining("server isn't set up to send"), findsOneWidget);
  });

  testWidgets('off: what is sent, then "Turn on push" explains before the '
      'phone asks, asks once, registers, and the card turns on', (
    WidgetTester tester,
  ) async {
    await pump(tester);
    expect(find.text('Phone notifications'), findsWidgets);
    expect(
      find.textContaining('never include amounts, merchants'),
      findsOneWidget,
    );
    expect(messaging.permissionRequests, 0);
    await tester.scrollUntilVisible(
      find.text('Budgets'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
    expect(find.text('Turn on phone notifications above first'), findsWidgets);
    await tester.drag(find.byType(Scrollable).first, const Offset(0, 2000));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('push.turnOn')));
    await tester.pumpAndSettle();
    // The explanation comes first; the phone has not been asked yet.
    expect(find.text('Before your phone asks'), findsOneWidget);
    expect(find.textContaining('never amounts, merchants'), findsOneWidget);
    expect(messaging.permissionRequests, 0);
    verifyNever(
      () => api.register(
        token: any(named: 'token'),
        deviceLabel: any(named: 'deviceLabel'),
      ),
    );

    // Cancelling asks nothing.
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(messaging.permissionRequests, 0);
    expect(find.byKey(const Key('push.turnOn')), findsOneWidget);

    await tester.tap(find.byKey(const Key('push.turnOn')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Continue'));
    await tester.pumpAndSettle();
    expect(messaging.permissionRequests, 1);
    verify(
      () => api.register(
        token: 'fcm-token-0001-abcdefghijklmnopqrstuvwxyz',
        deviceLabel: 'Google Pixel 8 · Montra 1.0.0+1',
      ),
    ).called(1);
    expect(find.text('Phone notifications are on.'), findsOneWidget);
    expect(find.byKey(const Key('push.switch')), findsOneWidget);
    expect(find.text('On for this phone'), findsOneWidget);
    expect(store.pushEnabled, isTrue);
  });

  testWidgets('a refused permission shows the blocked state with a link to '
      'the phone settings and a re-check', (WidgetTester tester) async {
    messaging.grantOnRequest = PushPermission.denied;
    await pump(tester);
    await tester.tap(find.byKey(const Key('push.turnOn')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Continue'));
    await tester.pumpAndSettle();
    expect(find.text('Notifications are blocked'), findsOneWidget);
    expect(find.textContaining("didn't allow notifications"), findsOneWidget);
    verifyNever(
      () => api.register(
        token: any(named: 'token'),
        deviceLabel: any(named: 'deviceLabel'),
      ),
    );

    await tester.tap(find.byKey(const Key('push.openSettings')));
    await tester.pumpAndSettle();
    expect(launcher.opened, 1);

    // Allowed in the system settings meanwhile: "Check again" recovers.
    messaging.permission = PushPermission.granted;
    store.pushEnabled = true;
    await tester.tap(find.byKey(const Key('push.recheck')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('push.switch')), findsOneWidget);
  });

  testWidgets('a phone that could not open its settings says so', (
    WidgetTester tester,
  ) async {
    messaging.permission = PushPermission.denied;
    launcher.succeeds = false;
    await pump(tester);
    expect(find.text('Notifications are blocked'), findsOneWidget);
    await tester.tap(find.byKey(const Key('push.openSettings')));
    await tester.pumpAndSettle();
    expect(
      find.textContaining("Couldn't open the phone settings"),
      findsOneWidget,
    );
  });

  testWidgets('no push address yet is reported and push stays off', (
    WidgetTester tester,
  ) async {
    messaging.nextToken = null;
    await pump(tester);
    await tester.tap(find.byKey(const Key('push.turnOn')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Continue'));
    await tester.pumpAndSettle();
    expect(find.textContaining("couldn't get a push address"), findsOneWidget);
    expect(find.byKey(const Key('push.turnOn')), findsOneWidget);
  });

  testWidgets('on: this phone, the other devices with remove, stopped ones '
      'explained; removing asks first and calls DELETE; the switch turns '
      'push off', (WidgetTester tester) async {
    store.pushEnabled = true;
    messaging.permission = PushPermission.granted;
    await pump(tester);
    expect(find.byKey(const Key('push.switch')), findsOneWidget);
    expect(find.text('Google Pixel 8 · Montra 1.0.0+1'), findsOneWidget);
    expect(find.text('This phone'), findsOneWidget);
    expect(find.text('Samsung Galaxy Tab S9 · Montra 1.0.0+1'), findsOneWidget);
    expect(find.text('Chrome on macOS'), findsOneWidget);
    expect(find.textContaining('Stopped receiving'), findsOneWidget);
    expect(find.byKey(const Key('push.remove.ep-this')), findsNothing);
    expect(find.byKey(const Key('push.remove.ep-tablet')), findsOneWidget);
    // Per-category push switches carry no note when push is on.
    await tester.scrollUntilVisible(
      find.text('Budgets'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
    expect(find.text('Turn on phone notifications above first'), findsNothing);
    expect(find.text('Not set up in this version of the app'), findsNothing);
    final SwitchListTile budgetPush = tester.widget<SwitchListTile>(
      pushSwitch('Budgets'),
    );
    expect(budgetPush.onChanged, isNotNull);
    await tester.drag(find.byType(Scrollable).first, const Offset(0, 2000));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('push.remove.ep-tablet')));
    await tester.pumpAndSettle();
    expect(find.text('Stop notifications on that device?'), findsOneWidget);
    expect(
      find.textContaining('Samsung Galaxy Tab S9 · Montra 1.0.0+1 will no'),
      findsOneWidget,
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Remove'));
    await tester.pumpAndSettle();
    verify(() => api.remove('ep-tablet')).called(1);
    expect(find.text('Removed.'), findsOneWidget);

    await tester.tap(find.byKey(const Key('push.switch')));
    await tester.pumpAndSettle();
    verify(() => api.remove('ep-this')).called(1);
    expect(messaging.deletedTokens, 1);
    expect(find.byKey(const Key('push.turnOn')), findsOneWidget);
    expect(
      find.text('Phone notifications are off on this phone.'),
      findsOneWidget,
    );
    expect(store.pushEnabled, isFalse);
  });

  testWidgets('the device list has its own error and retry', (
    WidgetTester tester,
  ) async {
    store.pushEnabled = true;
    messaging.permission = PushPermission.granted;
    int calls = 0;
    when(() => api.list()).thenAnswer((_) async {
      if (calls++ == 0) {
        throw StateError('offline');
      }
      return <PushEndpointDto>[pushEndpoint()];
    });
    await pump(tester);
    expect(find.text('Try again'), findsOneWidget);
    await tester.tap(find.text('Try again'));
    await tester.pumpAndSettle();
    expect(find.text('This phone'), findsOneWidget);
  });

  for (final Locale locale in <Locale>[
    const Locale('en'),
    const Locale('hi'),
  ]) {
    testWidgets('every push state fits at 200% text ($locale)', (
      WidgetTester tester,
    ) async {
      tester.view.physicalSize = const Size(1080, 2340);
      tester.view.devicePixelRatio = 3;
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.view.reset);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);

      // On, with the device list.
      store.pushEnabled = true;
      messaging.permission = PushPermission.granted;
      await pump(tester, locale: locale);
      expect(tester.takeException(), isNull);
      // Blocked.
      messaging.permission = PushPermission.denied;
      final ProviderScope scope = tester.widget<ProviderScope>(
        find.byType(ProviderScope).first,
      );
      final ProviderContainer container = ProviderScope.containerOf(
        tester.element(find.byWidget(scope.child)),
      );
      await container.read(pushServiceProvider.notifier).sync();
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('push.openSettings')), findsOneWidget);
      expect(tester.takeException(), isNull);
      // Off, and the explanation dialog.
      messaging.permission = PushPermission.granted;
      await container.read(pushServiceProvider.notifier).turnOff();
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.byKey(const Key('push.turnOn')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('push.turnOn')));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(find.byType(AlertDialog), findsOneWidget);
    });
  }
}

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_router.dart';
import 'package:montra_mobile/app/router/screen_view_reporter.dart';
import 'package:montra_mobile/core/analytics/product_analytics.dart';
import 'package:montra_mobile/core/api/generated/models.dart';

void main() {
  late List<AnalyticsBatchInput> sent;
  late ProductAnalytics analytics;

  setUp(() {
    sent = <AnalyticsBatchInput>[];
    analytics = ProductAnalytics(
      send: (AnalyticsBatchInput b) async => sent.add(b),
      clientVersion: '1.0.0+1',
    )..setEnabled(true);
  });

  List<String?> routes() =>
      analytics.pending.map((AnalyticsEventInput e) => e.route).toList();

  Widget page(String name) => Scaffold(body: Text(name));

  GoRouter testRouter() => GoRouter(
    initialLocation: '/budgets',
    routes: <RouteBase>[
      GoRoute(
        path: '/budgets',
        builder: (_, _) => page('budgets'),
        routes: <RouteBase>[
          GoRoute(path: ':budgetId', builder: (_, _) => page('budget')),
        ],
      ),
      GoRoute(path: '/settings/2fa', builder: (_, _) => page('2fa')),
    ],
  );

  Future<GoRouter> pump(WidgetTester tester, GoRouter router) async {
    addTearDown(router.dispose);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [productAnalyticsProvider.overrideWithValue(analytics)],
        child: MaterialApp.router(
          routerConfig: router,
          builder: (BuildContext context, Widget? child) =>
              ScreenViewReporter(router: router, child: child!),
        ),
      ),
    );
    await tester.pumpAndSettle();
    return router;
  }

  testWidgets('screen views carry the route definition, never the IDs', (
    WidgetTester tester,
  ) async {
    final GoRouter router = await pump(tester, testRouter());
    expect(routes(), <String>['/budgets']);

    router.go('/budgets/abc-123');
    await tester.pumpAndSettle();
    expect(routes().last, '/budgets/:budgetId');

    // Another budget is the same screen: counted once.
    router.go('/budgets/def-456');
    await tester.pumpAndSettle();
    expect(routes(), <String>['/budgets', '/budgets/:budgetId']);

    // A template the server would refuse is skipped.
    router.go('/settings/2fa');
    await tester.pumpAndSettle();
    expect(routes(), <String>['/budgets', '/budgets/:budgetId']);

    // A pushed screen counts as the visible one.
    router.go('/budgets');
    await tester.pumpAndSettle();
    unawaited(router.push<void>('/budgets/xyz-789'));
    await tester.pumpAndSettle();
    expect(routes(), <String>[
      '/budgets',
      '/budgets/:budgetId',
      '/budgets',
      '/budgets/:budgetId',
    ]);
    expect(routes().join(), isNot(contains('xyz')));
    analytics.setEnabled(false);
  });

  test('the real route table yields templates', () {
    final GoRouter router = GoRouter(routes: buildAppRoutes());
    addTearDown(router.dispose);
    String? template(String location) => visibleRouteTemplate(
      router.configuration.findMatch(Uri.parse(location)),
    );
    expect(template('/budgets/abc-123'), '/budgets/:id');
    expect(template('/accounts/acc-1'), '/accounts/:accountId');
    expect(template('/accounts/acc-1/edit'), '/accounts/:accountId/edit');
    expect(template('/home'), '/home');
    expect(template('/no/such/place'), isNull);
    for (final String t in <String>[
      '/budgets/:id',
      '/accounts/:accountId',
      '/home',
    ]) {
      expect(isRouteTemplate(t), isTrue);
    }
  });

  testWidgets('leaving the foreground sends the queued screen views', (
    WidgetTester tester,
  ) async {
    await pump(tester, testRouter());
    expect(analytics.pending, hasLength(1));
    tester.binding
      ..handleAppLifecycleStateChanged(AppLifecycleState.inactive)
      ..handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    await tester.pump();
    expect(sent.single.events.single.route, '/budgets');
    expect(analytics.pending, isEmpty);
    tester.binding
      ..handleAppLifecycleStateChanged(AppLifecycleState.inactive)
      ..handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pump();
  });

  testWidgets('nothing is recorded while opted out', (
    WidgetTester tester,
  ) async {
    analytics.setEnabled(false);
    final GoRouter router = await pump(tester, testRouter());
    router.go('/budgets/abc-123');
    await tester.pumpAndSettle();
    tester.binding
      ..handleAppLifecycleStateChanged(AppLifecycleState.inactive)
      ..handleAppLifecycleStateChanged(AppLifecycleState.hidden)
      ..handleAppLifecycleStateChanged(AppLifecycleState.paused);
    await tester.pump();
    expect(analytics.pending, isEmpty);
    expect(sent, isEmpty);
    tester.binding
      ..handleAppLifecycleStateChanged(AppLifecycleState.hidden)
      ..handleAppLifecycleStateChanged(AppLifecycleState.inactive)
      ..handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pump();
  });
}

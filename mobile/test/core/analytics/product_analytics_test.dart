import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/analytics/product_analytics.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/settings/app_preferences.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';

import '../../helpers/fakes.dart';
import '../../helpers/finance_fakes.dart';

/// Records batches; [fail] decides how each attempt ends.
class RecordingSender {
  final List<AnalyticsBatchInput> batches = <AnalyticsBatchInput>[];
  Exception? Function(int attempt)? fail;

  Future<void> call(AnalyticsBatchInput batch) async {
    batches.add(batch);
    final Exception? error = fail?.call(batches.length);
    if (error != null) {
      throw error;
    }
  }
}

PreferencesDto optedIn(bool on) => PreferencesDto.fromJson(<String, Object?>{
  ...preferences().toJson(),
  'analytics_opt_in': on,
});

void main() {
  late RecordingSender sender;

  setUp(() => sender = RecordingSender());

  ProductAnalytics module({bool enabled = true}) =>
      ProductAnalytics(send: sender.call, clientVersion: '1.0.0+1')
        ..setEnabled(enabled);

  void views(ProductAnalytics a, int count) {
    for (int i = 0; i < count; i++) {
      a.featureUsed(AnalyticsEventInputFeature.transactionCreated);
    }
  }

  group('opt-in', () {
    testWidgets('nothing is recorded or sent while opted out', (
      WidgetTester tester,
    ) async {
      final ProductAnalytics a = module(enabled: false);
      views(a, 25);
      a
        ..screenView('/budgets/:id')
        ..onboardingStep(
          AnalyticsEventInputStep.privacy,
          AnalyticsEventInputOutcome.completed,
        )
        ..errorShown(AnalyticsEventInputCode.networkError)
        ..lifecycleChanged(AppLifecycleState.paused);
      await tester.pump(const Duration(seconds: 31));
      expect(a.pending, isEmpty);
      expect(sender.batches, isEmpty);
    });

    testWidgets('turning it off drops a queued batch and cancels the send', (
      WidgetTester tester,
    ) async {
      final ProductAnalytics a = module();
      views(a, 5);
      expect(a.pending, hasLength(5));
      a.setEnabled(false);
      expect(a.pending, isEmpty);
      await tester.pump(const Duration(seconds: 31));
      a.lifecycleChanged(AppLifecycleState.paused);
      await tester.pump();
      expect(sender.batches, isEmpty);
    });

    testWidgets('a withdrawal while a batch is failing stops the retry', (
      WidgetTester tester,
    ) async {
      sender.fail = (_) => const ApiException(kind: ApiErrorKind.network);
      final ProductAnalytics a = module();
      views(a, 20);
      await tester.pump();
      expect(sender.batches, hasLength(1));
      a.setEnabled(false);
      await tester.pump(const Duration(seconds: 10));
      expect(sender.batches, hasLength(1));
    });

    test('the version is sent without the build number; an odd version '
        'sends nothing', () {
      expect(analyticsAppVersion('1.0.0+1'), '1.0.0');
      expect(analyticsAppVersion('12.4.1033'), '12.4.1033');
      expect(analyticsAppVersion('1.0'), isNull);
      expect(analyticsAppVersion('1.0.0-beta'), isNull);
      final ProductAnalytics a = ProductAnalytics(
        send: sender.call,
        clientVersion: 'dev',
      )..setEnabled(true);
      expect(a.enabled, isFalse);
      views(a, 20);
      expect(sender.batches, isEmpty);
    });
  });

  group('batching', () {
    testWidgets('20 events go out as one request', (WidgetTester tester) async {
      final ProductAnalytics a = module();
      views(a, 19);
      await tester.pump();
      expect(sender.batches, isEmpty);
      views(a, 1);
      await tester.pump();
      expect(sender.batches, hasLength(1));
      expect(sender.batches.single.events, hasLength(20));
      expect(sender.batches.single.appVersion, '1.0.0');
      expect(a.pending, isEmpty);
    });

    testWidgets('a smaller batch goes out 30 s after its first event', (
      WidgetTester tester,
    ) async {
      final ProductAnalytics a = module();
      views(a, 2);
      await tester.pump(const Duration(seconds: 20));
      views(a, 1);
      await tester.pump(const Duration(seconds: 9));
      expect(sender.batches, isEmpty);
      await tester.pump(const Duration(seconds: 1));
      expect(sender.batches.single.events, hasLength(3));
    });

    testWidgets('pausing, hiding or closing the app sends what is queued', (
      WidgetTester tester,
    ) async {
      final ProductAnalytics a = module();
      for (final AppLifecycleState state in <AppLifecycleState>[
        AppLifecycleState.paused,
        AppLifecycleState.hidden,
        AppLifecycleState.detached,
      ]) {
        views(a, 2);
        a
          ..lifecycleChanged(AppLifecycleState.inactive)
          ..lifecycleChanged(AppLifecycleState.resumed);
        await tester.pump();
        expect(a.pending, hasLength(2));
        a.lifecycleChanged(state);
        await tester.pump();
        expect(a.pending, isEmpty);
      }
      expect(sender.batches, hasLength(3));
      await tester.pump(const Duration(seconds: 31));
      expect(sender.batches, hasLength(3));
    });

    testWidgets('each event carries only its own field', (
      WidgetTester tester,
    ) async {
      final ProductAnalytics a = module()
        ..screenView('/budgets/:id')
        ..featureUsed(AnalyticsEventInputFeature.searchUsed)
        ..onboardingStep(
          AnalyticsEventInputStep.region,
          AnalyticsEventInputOutcome.skipped,
        )
        ..errorShown(AnalyticsEventInputCode.notFound);
      a.lifecycleChanged(AppLifecycleState.paused);
      await tester.pump();
      expect(sender.batches.single.toJson(), <String, Object?>{
        'app_version': '1.0.0',
        'events': <Object?>[
          <String, Object?>{'name': 'screen_view', 'route': '/budgets/:id'},
          <String, Object?>{'feature': 'search_used', 'name': 'feature_used'},
          <String, Object?>{
            'name': 'onboarding_step',
            'outcome': 'skipped',
            'step': 'region',
          },
          <String, Object?>{'code': 'NOT_FOUND', 'name': 'error_shown'},
        ],
      });
    });

    testWidgets('the same screen twice in a row counts once', (
      WidgetTester tester,
    ) async {
      final ProductAnalytics a = module()
        ..screenView('/budgets/:id')
        ..screenView('/budgets/:id')
        ..screenView('/budgets')
        ..screenView('/budgets/:id');
      expect(a.pending.map((AnalyticsEventInput e) => e.route), <String>[
        '/budgets/:id',
        '/budgets',
        '/budgets/:id',
      ]);
      a.setEnabled(false);
    });

    test('route templates follow the server rules', () {
      for (final String ok in <String>[
        '/',
        '/home',
        '/budgets/:id',
        '/transactions/transfers/:transferId',
        '/groups/:id/settlements/new',
        '/profile/security/two-step',
      ]) {
        expect(isRouteTemplate(ok), isTrue, reason: ok);
      }
      for (final String bad in <String>[
        '',
        'home',
        '/home/',
        '/budgets/abc-123',
        '/settings/2fa',
        '/a_b',
        '/Budgets',
        '/budgets/:budget_id',
        '/a/b/c/d/e/f/g/h/i',
        '/${'a' * 33}',
        '/budgets?id=1',
      ]) {
        expect(isRouteTemplate(bad), isFalse, reason: bad);
      }
    });

    testWidgets('a route that is not a template is skipped', (
      WidgetTester tester,
    ) async {
      final ProductAnalytics a = module()
        ..screenView('/budgets/1b2c3d')
        ..screenView('/settings/2fa');
      expect(a.pending, isEmpty);
    });
  });

  group('failures', () {
    testWidgets('a network failure or 5xx is retried once, then dropped', (
      WidgetTester tester,
    ) async {
      for (final ApiException error in <ApiException>[
        const ApiException(kind: ApiErrorKind.network),
        const ApiException(kind: ApiErrorKind.timeout),
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.serviceUnavailable,
          statusCode: 503,
        ),
      ]) {
        sender = RecordingSender()..fail = (_) => error;
        final ProductAnalytics a = module();
        views(a, 20);
        await tester.pump();
        expect(sender.batches, hasLength(1));
        await tester.pump(const Duration(seconds: 3));
        expect(sender.batches, hasLength(2), reason: '$error');
        await tester.pump(const Duration(minutes: 5));
        expect(sender.batches, hasLength(2));
        expect(a.pending, isEmpty);
      }
    });

    testWidgets('a retry that succeeds sends the same batch', (
      WidgetTester tester,
    ) async {
      sender.fail = (int attempt) =>
          attempt == 1 ? const ApiException(kind: ApiErrorKind.network) : null;
      final ProductAnalytics a = module();
      views(a, 20);
      await tester.pump();
      await tester.pump(const Duration(seconds: 3));
      expect(sender.batches, hasLength(2));
      expect(sender.batches[0], sender.batches[1]);
      expect(a.pending, isEmpty);
    });

    testWidgets('a 4xx or 429 drops the batch without a retry', (
      WidgetTester tester,
    ) async {
      for (final ApiException error in <ApiException>[
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.validationError,
          statusCode: 422,
        ),
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.rateLimited,
          statusCode: 429,
        ),
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.unauthenticated,
          statusCode: 401,
        ),
      ]) {
        sender = RecordingSender()..fail = (_) => error;
        final ProductAnalytics a = module();
        views(a, 20);
        await tester.pump(const Duration(minutes: 1));
        expect(sender.batches, hasLength(1), reason: '$error');
        expect(a.pending, isEmpty);
      }
    });

    testWidgets('nothing is sent offline; the bounded queue waits for the '
        'connection', (WidgetTester tester) async {
      final ProductAnalytics a = module()..setOnline(false);
      for (int i = 0; i < 60; i++) {
        a.screenView(i.isEven ? '/budgets' : '/goals');
      }
      a.lifecycleChanged(AppLifecycleState.paused);
      await tester.pump(const Duration(minutes: 2));
      expect(sender.batches, isEmpty);
      expect(a.pending, hasLength(50));
      a.setOnline(true);
      await tester.pump();
      expect(sender.batches.single.events, hasLength(50));
      expect(a.pending, isEmpty);
    });
  });

  test('error codes: the server code, NETWORK_ERROR offline, else '
      'UNKNOWN_ERROR', () {
    expect(
      analyticsErrorCode(
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.notFound,
          statusCode: 404,
        ),
      ),
      AnalyticsEventInputCode.notFound,
    );
    expect(
      analyticsErrorCode(const ApiException(kind: ApiErrorKind.network)),
      AnalyticsEventInputCode.networkError,
    );
    expect(
      analyticsErrorCode(const ApiException.invalidResponse()),
      AnalyticsEventInputCode.unknownError,
    );
    expect(
      analyticsErrorCode(StateError('x')),
      AnalyticsEventInputCode.unknownError,
    );
  });

  group('app wiring', () {
    late FakeConnectivityMonitor connectivity;
    late FakeHttpAdapter adapter;

    setUp(() {
      connectivity = FakeConnectivityMonitor();
      adapter = FakeHttpAdapter(
        (RequestOptions o) async => ResponseBody.fromString('', 204),
      );
    });

    tearDown(() => connectivity.dispose());

    ProviderContainer container() {
      final ProviderContainer c = ProviderContainer(
        overrides: [
          appConfigProvider.overrideWithValue(testConfig),
          connectivityMonitorProvider.overrideWithValue(connectivity),
          secureStoreProvider.overrideWithValue(MemorySecureStore()),
          apiClientProvider.overrideWithValue(
            ApiClient(
              createApiDio(testConfig, adapter: adapter, enableLogging: false),
            ),
          ),
          ...signedInOverrides(),
        ],
      );
      addTearDown(c.dispose);
      return c;
    }

    Future<void> settle() async {
      for (int i = 0; i < 5; i++) {
        await Future<void>.delayed(Duration.zero);
      }
    }

    test('follows analytics_opt_in and sends 204 batches to '
        'POST /analytics/events', () async {
      final ProviderContainer c = container();
      // The app keeps the module listened (see ScreenViewReporter).
      c.listen(productAnalyticsProvider, (_, _) {});
      final ProductAnalytics a = c.read(productAnalyticsProvider);
      // Preferences not known yet: off.
      expect(a.enabled, isFalse);
      c.read(preferencesSnapshotProvider.notifier).update(optedIn(false));
      await settle();
      expect(a.enabled, isFalse);

      c.read(preferencesSnapshotProvider.notifier).update(optedIn(true));
      await settle();
      expect(a.enabled, isTrue);
      a.screenView('/home');
      await a.flush();
      final RequestOptions sent = adapter.requests.single;
      expect(sent.method, 'POST');
      expect(sent.uri.path, '/api/v1/analytics/events');
      expect(jsonDecode(jsonEncode(sent.data)), <String, Object?>{
        'app_version': '1.0.0',
        'events': <Object?>[
          <String, Object?>{'name': 'screen_view', 'route': '/home'},
        ],
      });

      // Offline: kept until the connection is back.
      connectivity.set(false);
      await settle();
      a.screenView('/goals');
      await a.flush();
      expect(adapter.requests, hasLength(1));
      connectivity.set(true);
      await settle();
      expect(adapter.requests, hasLength(2));

      c.read(preferencesSnapshotProvider.notifier).update(optedIn(false));
      await settle();
      expect(a.enabled, isFalse);
    });
  });
}

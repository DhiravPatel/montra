import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/features/health_check/data/health_check_api.dart';
import 'package:montra_mobile/features/health_check/presentation/health_check_dashboard_card.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';
import 'health_check_fixtures.dart';

class _SlowApi extends FakeHealthCheckApi {
  final Completer<HealthCheck> gate = Completer<HealthCheck>();

  @override
  Future<HealthCheck> get() => gate.future;
}

Future<GoRouter> _pump(
  WidgetTester tester,
  String location,
  FakeHealthCheckApi api, {
  bool settle = true,
}) async {
  tester.view.physicalSize = const Size(1200, 9000);
  tester.view.devicePixelRatio = 1.5;
  addTearDown(tester.view.reset);
  final ({Widget app, GoRouter router}) r = routedApp(
    location,
    overrides: <Override>[healthCheckApiProvider.overrideWithValue(api)],
  );
  await tester.pumpWidget(r.app);
  if (settle) {
    await tester.pumpAndSettle();
  } else {
    await tester.pump();
  }
  return r.router;
}

/// The Money Health Check (WAVE4 §5) on mobile: the headline count (no
/// score), each measure's band in words, figure, thresholds and working,
/// "not enough data" naming the input, the once-a-day snapshot, the
/// history list, the settings body and the Home card.
void main() {
  late AppLocalizations en;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
  });

  testWidgets('loading shows its label, then the measures', (
    WidgetTester tester,
  ) async {
    final _SlowApi api = _SlowApi();
    await _pump(tester, AppRoutes.healthCheck, api, settle: false);
    expect(find.text(en.hcLoading), findsOneWidget);
    api.gate.complete(check());
    await tester.pumpAndSettle();
    expect(find.text(en.hcHeadline(3, 8)), findsOneWidget);
  });

  testWidgets(
    'shows every measure with its figure, band in words and thresholds',
    (WidgetTester tester) async {
      await _pump(tester, AppRoutes.healthCheck, FakeHealthCheckApi());
      expect(find.text(en.hcHeadline(3, 8)), findsOneWidget);
      expect(find.text(en.hcMeasureCushion), findsOneWidget);
      expect(find.text(en.hcFigureMonths('4.87')), findsOneWidget);
      expect(find.text('34.99 %'), findsOneWidget);
      expect(find.text('16.00 %'), findsOneWidget);
      expect(find.text(en.hcFigureCover(1, 2)), findsOneWidget);
      expect(find.text(en.hcBandAttention), findsOneWidget);
      expect(
        find.textContaining('Good at 6.00 months or more'),
        findsOneWidget,
      );
      expect(find.text(en.hcLiquidDefault), findsOneWidget);
      // The working: formula, input, the records counted and the currencies left out.
      await tester.tap(find.text(en.hcHowWorkedOut).first);
      await tester.pumpAndSettle();
      expect(find.text(en.hcFormulaCushion), findsOneWidget);
      expect(find.text(en.hcInputLiquidBalance), findsOneWidget);
      expect(find.text('Wallet'), findsOneWidget);
      expect(find.text(en.hcNotIncluded('EUR')), findsOneWidget);
    },
  );

  testWidgets(
    'not enough data names the missing input and links to choosing essentials',
    (WidgetTester tester) async {
      final GoRouter router = await _pump(
        tester,
        AppRoutes.healthCheck,
        FakeHealthCheckApi(value: emptyCheck()),
      );
      expect(find.text(en.hcReasonEssentialNotChosen), findsOneWidget);
      expect(find.text(en.hcReasonNoCards), findsOneWidget);
      expect(find.text(en.hcEmptyHint), findsOneWidget);
      await tester.tap(find.text(en.hcChooseEssentials));
      await tester.pumpAndSettle();
      expect(router.state.uri.path, AppRoutes.healthCheckSettings);
    },
  );

  testWidgets(
    'saves a snapshot with an idempotency key, then the button is off for the day',
    (WidgetTester tester) async {
      final FakeHealthCheckApi api = FakeHealthCheckApi();
      await _pump(tester, AppRoutes.healthCheck, api);
      await tester.tap(find.text(en.hcSaveSnapshot));
      await tester.pumpAndSettle();
      expect(api.snapshotKeys, hasLength(1));
      expect(api.snapshotKeys.single.length, greaterThanOrEqualTo(8));
      expect(find.text(en.hcSnapshotSaved), findsOneWidget);
      expect(find.text(en.hcSavedToday), findsOneWidget);
      final FilledButton button = tester.widget<FilledButton>(
        find.ancestor(
          of: find.text(en.hcSaveSnapshot),
          matching: find.byWidgetPredicate((Widget w) => w is FilledButton),
        ),
      );
      expect(button.onPressed, isNull);
    },
  );

  testWidgets('an error offers a retry', (WidgetTester tester) async {
    final FakeHealthCheckApi api = FakeHealthCheckApi(
      failWith: const ApiException(
        kind: ApiErrorKind.server,
        code: ErrorObjectCode.internalError,
      ),
    );
    await _pump(tester, AppRoutes.healthCheck, api);
    expect(find.text(en.actionRetry), findsOneWidget);
    api.failWith = null;
    await tester.tap(find.text(en.actionRetry));
    await tester.pumpAndSettle();
    expect(find.text(en.hcHeadline(3, 8)), findsOneWidget);
  });

  testWidgets('the history lists every snapshot with its figure and band', (
    WidgetTester tester,
  ) async {
    await _pump(
      tester,
      AppRoutes.healthMeasure('cushion'),
      FakeHealthCheckApi(),
    );
    expect(find.text(en.hcHistoryTitle), findsOneWidget);
    expect(
      find.text(
        en.hcHistorySummary(
          2,
          LocalDates.display('2026-10-01', locale: 'en'),
          LocalDates.display('2026-11-01', locale: 'en'),
        ),
      ),
      findsOneWidget,
    );
    await tester.tap(find.text(en.chartShowTable));
    await tester.pumpAndSettle();
    expect(find.text(en.hcFigureMonths('2.50')), findsWidgets);
  });

  testWidgets('the history says when there are no snapshots yet', (
    WidgetTester tester,
  ) async {
    final FakeHealthCheckApi api = FakeHealthCheckApi()
      ..historyValue = hcHistory(empty: true);
    await _pump(tester, AppRoutes.healthMeasure('cushion'), api);
    expect(find.text(en.hcHistoryEmpty), findsOneWidget);
  });

  testWidgets(
    'settings send only changed thresholds, chosen essentials, hidden measures and the notice',
    (WidgetTester tester) async {
      final FakeHealthCheckApi api = FakeHealthCheckApi();
      await _pump(tester, AppRoutes.healthCheckSettings, api);
      final Finder good = find.widgetWithText(
        TextField,
        '${en.hcMeasureDebtLoad}: ${en.hcSettingsGood}',
      );
      await tester.enterText(good, '35');
      await tester.tap(find.text('Rent'));
      await tester.tap(
        find.text(en.hcSettingsHide(en.hcMeasureRecordsUpToDate)),
      );
      await tester.tap(find.text(en.hcSettingsNotify));
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text(en.hcSettingsSave));
      await tester.tap(find.text(en.hcSettingsSave));
      await tester.pumpAndSettle();
      expect(api.saved, hasLength(1));
      final HealthCheckSettingsInput input = api.saved.single;
      expect(input.thresholds.debtLoad?.goodBp, 3500);
      expect(input.thresholds.debtLoad?.attentionBp, 4000);
      expect(input.thresholds.cushion, isNull);
      expect(input.essentialCategoryIds, <String>['r1']);
      expect(
        input.hiddenMeasures.map(
          (HealthCheckSettingsInputHiddenMeasuresItem h) => h.json,
        ),
        <String>['records_up_to_date'],
      );
      expect(input.notifyMonthly, isTrue);
      expect(
        input.liquidSource,
        HealthCheckSettingsInputLiquidSource.defaultValue,
      );
      expect(input.liquidAccountIds, isEmpty);
      expect(input.version, 0);
      expect(find.text(en.hcSettingsSaved), findsOneWidget);
    },
  );

  testWidgets('settings refuse a malformed number before sending', (
    WidgetTester tester,
  ) async {
    final FakeHealthCheckApi api = FakeHealthCheckApi();
    await _pump(tester, AppRoutes.healthCheckSettings, api);
    await tester.enterText(
      find.widgetWithText(
        TextField,
        '${en.hcMeasureCushion}: ${en.hcSettingsGood}',
      ),
      'abc',
    );
    await tester.ensureVisible(find.text(en.hcSettingsSave));
    await tester.tap(find.text(en.hcSettingsSave));
    await tester.pumpAndSettle();
    expect(api.saved, isEmpty);
    expect(find.text(en.hcSettingsInvalid), findsOneWidget);
  });

  testWidgets(
    'the Home card shows x of y in the good band and the measures needing attention',
    (WidgetTester tester) async {
      await tester.pumpWidget(
        testApp(
          Scaffold(body: HealthCheckDashboardCard(title: en.widgetHealthCheck)),
          overrides: <Override>[
            ...signedInOverrides(),
            healthCheckApiProvider.overrideWithValue(FakeHealthCheckApi()),
          ],
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text(en.hcHeadline(3, 8)), findsOneWidget);
      expect(
        find.text(en.hcCardAttention(en.hcMeasureBillsOnTime)),
        findsOneWidget,
      );
      expect(find.text(en.hcCardOpen), findsOneWidget);
    },
  );

  test('the monthly notice and every input link open app screens', () {
    expect(appRouteForDeepLink('/health'), AppRoutes.healthCheck);
    expect(
      appRouteForDeepLink('/health/settings'),
      AppRoutes.healthCheckSettings,
    );
    expect(
      appRouteForDeepLink('/health/measures/cushion'),
      AppRoutes.healthMeasure('cushion'),
    );
    for (final String link in <String>[
      '/accounts',
      '/analytics',
      '/transactions',
      '/loans',
      '/cards',
      '/budgets',
      '/planning/bills',
      '/insurance',
    ]) {
      expect(appRouteForDeepLink(link), isNotNull, reason: link);
    }
  });
}

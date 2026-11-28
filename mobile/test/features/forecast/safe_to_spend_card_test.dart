import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/forecast/data/forecast_api.dart';
import 'package:montra_mobile/features/forecast/presentation/safe_to_spend_card.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/test_app.dart';
import 'forecast_fixtures.dart';

/// The Home card `safe_to_spend`: the figure, the short case, no accounts
/// and a failed load with Retry.
void main() {
  late AppLocalizations en;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
  });

  Future<void> card(WidgetTester tester, FakeForecastApi api) async {
    await tester.pumpWidget(
      testApp(
        const Scaffold(
          body: SingleChildScrollView(
            child: SafeToSpendDashboardCard(title: 'Safe to spend'),
          ),
        ),
        overrides: <Override>[
          ...signedInOverrides(),
          forecastApiProvider.overrideWithValue(api),
        ],
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('normal: the figure, low days, left out and the sentence', (
    WidgetTester tester,
  ) async {
    await card(tester, FakeForecastApi());
    expect(find.text('Safe to spend'), findsOneWidget);
    expect(find.text(en.forecastSafeCurrency('INR')), findsOneWidget);
    expect(find.textContaining('11,000.00'), findsOneWidget);
    expect(find.text(en.forecastSafeUntil(shown(day(7)))), findsOneWidget);
    expect(
      find.text(en.forecastLowDaysSummary(3, shown(day(5)))),
      findsOneWidget,
    );
    expect(find.text(en.forecastExcludedCount(2)), findsOneWidget);
    expect(find.text(en.forecastNoteOnlyScheduled), findsOneWidget);
    expect(find.text(en.forecastOpen), findsOneWidget);
  });

  testWidgets('short: "Short by … before …" instead of a figure', (
    WidgetTester tester,
  ) async {
    await card(tester, FakeForecastApi(short: true));
    expect(find.text(en.forecastShortLabel), findsOneWidget);
    expect(
      find.textContaining(RegExp('^Short by .*2,500\\.00 before ')),
      findsOneWidget,
    );
    expect(find.textContaining(shown(day(8))), findsWidgets);
    expect(find.text(en.forecastSafeUntil(shown(day(7)))), findsNothing);
  });

  testWidgets('empty: no accounts leads to Accounts', (
    WidgetTester tester,
  ) async {
    await card(tester, FakeForecastApi(hasAccounts: false));
    expect(find.text(en.forecastCardNoAccounts), findsOneWidget);
    expect(
      find.widgetWithText(TextButton, en.forecastEmptyAction),
      findsOneWidget,
    );
    expect(find.text(en.forecastSafeCurrency('INR')), findsNothing);
  });

  testWidgets('error: explained, and Retry loads the figure', (
    WidgetTester tester,
  ) async {
    final FakeForecastApi api = FakeForecastApi()..summaryError = offline;
    await card(tester, api);
    expect(find.text(describeError(en, offline)), findsOneWidget);
    expect(find.text(en.actionRetry), findsOneWidget);
    expect(find.text(en.forecastSafeCurrency('INR')), findsNothing);
    final int calls = api.summaryCalls;
    api.summaryError = null;
    await tester.tap(find.text(en.actionRetry));
    await tester.pumpAndSettle();
    expect(api.summaryCalls, calls + 1);
    expect(find.text(en.actionRetry), findsNothing);
    expect(find.text(en.forecastSafeCurrency('INR')), findsOneWidget);
  });

  testWidgets('permission denied says so', (WidgetTester tester) async {
    await card(
      tester,
      FakeForecastApi()
        ..summaryError = const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.forbidden,
        ),
    );
    expect(find.text(en.errorPermissionTitle), findsOneWidget);
    expect(find.text(en.actionRetry), findsOneWidget);
  });
}

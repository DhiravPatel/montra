import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/forecast/presentation/forecast_screen.dart';

import '../../helpers/finance_fakes.dart' show offline;
import '../../helpers/router_app.dart';
import 'forecast_fixtures.dart';

/// The Forecast screen (WAVE4 §1): safe to spend with its formula (and the
/// short and no-income cases), low days, the chart's day-by-day list,
/// counted items by week, what is not counted and why, the "only
/// scheduled" sentence, the in-memory what-if, and the empty, error,
/// 200 % text and accessibility checks.
void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  const String rentKey = 'bill:$billId:2026-11-26';

  Finder tileOf(String label) =>
      find.widgetWithText(CountedItemTile, label, skipOffstage: false);

  double topOf(WidgetTester tester, Finder f) => tester.getTopLeft(f).dy;

  testWidgets('safe to spend shows the amount, the window and next income', (
    WidgetTester tester,
  ) async {
    await pumpForecast(tester, AppRoutes.forecast, FakeForecastApi());
    expect(find.text(en.forecastSafeCurrency('INR')), findsOneWidget);
    expect(find.textContaining('11,000.00'), findsWidgets);
    expect(find.text(en.forecastSafeUntil(shown(day(7)))), findsOneWidget);
    expect(find.text(en.forecastNextIncome(shown(day(8)))), findsOneWidget);
    expect(find.text(en.forecastShortLabel), findsNothing);
    expect(
      find.text(
        'Only scheduled and planned items are counted; everyday spending is '
        'not predicted.',
      ),
      findsOneWidget,
    );
  });

  testWidgets('expanding the formula shows its figures and counted items', (
    WidgetTester tester,
  ) async {
    await pumpForecast(tester, AppRoutes.forecast, FakeForecastApi());
    expect(find.text(en.forecastFormula), findsNothing);
    await tester.tap(find.text(en.forecastShowFormula('INR')));
    await tester.pumpAndSettle();
    expect(find.text(en.forecastFormula), findsOneWidget);
    expect(find.text(en.forecastFormulaBalance), findsOneWidget);
    expect(find.text(en.forecastFormulaOutflows), findsOneWidget);
    expect(find.text(en.forecastFormulaBuffers), findsOneWidget);
    expect(find.text(en.forecastFormulaResult), findsOneWidget);
    expect(find.text(en.forecastWindow), findsOneWidget);
    expect(find.text('${shown(today)} – ${shown(day(7))}'), findsOneWidget);
    expect(find.text(en.forecastFormulaAccounts), findsOneWidget);
    expect(
      find.text(en.forecastBufferOf(_moneyText(tester, 500000))),
      findsOneWidget,
    );
    expect(find.text(en.forecastFormulaItems(1)), findsOneWidget);
    expect(
      find.text(en.forecastItemOn('Rent', en.forecastKindBill, shown(day(5)))),
      findsOneWidget,
    );
  });

  testWidgets('short: "Short by … before …", never a negative amount', (
    WidgetTester tester,
  ) async {
    await pumpForecast(
      tester,
      AppRoutes.forecast,
      FakeForecastApi(short: true),
    );
    expect(find.text(en.forecastShortLabel), findsOneWidget);
    expect(
      find.text(en.forecastShortBy(_moneyText(tester, 250000), shown(day(8)))),
      findsOneWidget,
    );
    // The allowance itself (0) is not shown as a figure, nor anything below
    // zero.
    expect(find.text(en.forecastSafeUntil(shown(day(7)))), findsNothing);
    final Finder headline = find.byType(SafeToSpendHeadline);
    expect(
      find.descendant(
        of: headline,
        matching: find.textContaining(RegExp(r'(^|[^\d,])0\.00')),
      ),
      findsNothing,
    );
    expect(
      find.descendant(of: headline, matching: find.textContaining('-')),
      findsNothing,
    );
    await tester.tap(find.text(en.forecastShowFormula('INR')));
    await tester.pumpAndSettle();
    expect(find.text(en.forecastFormulaShort), findsOneWidget);
    expect(find.text(en.forecastFormulaResult), findsNothing);
  });

  testWidgets('no income in the horizon is explained', (
    WidgetTester tester,
  ) async {
    await pumpForecast(
      tester,
      AppRoutes.forecast,
      FakeForecastApi(noIncome: true),
    );
    expect(find.text(en.forecastNoIncome(30, shown(day(30)))), findsOneWidget);
    expect(find.textContaining('Next income'), findsNothing);
    expect(find.text(en.forecastSafeUntil(shown(day(30)))), findsOneWidget);
  });

  testWidgets('low days are said in text, with each low stretch', (
    WidgetTester tester,
  ) async {
    await pumpForecast(tester, AppRoutes.forecast, FakeForecastApi());
    expect(
      find.text(en.forecastLowDaysSummary(3, shown(day(5)))),
      findsOneWidget,
    );
    expect(
      find.text(en.forecastStretch('${shown(day(5))} – ${shown(day(7))}', 3)),
      findsOneWidget,
    );
    expect(
      find.text(
        en.forecastStretchLowest(_moneyText(tester, 400000), shown(day(5))),
      ),
      findsOneWidget,
    );
    expect(find.text(en.forecastAccountLowDays(3)), findsOneWidget);
  });

  testWidgets('the chart has a spoken summary and a day-by-day list', (
    WidgetTester tester,
  ) async {
    await pumpForecast(tester, AppRoutes.forecast, FakeForecastApi());
    // A summary in words, read before the drawing.
    expect(
      find.text(
        en.forecastChartSummary(
          'HDFC Savings',
          _moneyText(tester, 2000000),
          _moneyText(tester, 6400000),
          shown(day(30)),
          _moneyText(tester, 400000),
          shown(day(5)),
          3,
        ),
      ),
      findsOneWidget,
    );
    expect(find.text(en.forecastLowLabel), findsNothing);
    await tester.tap(find.text(en.chartShowTable));
    await tester.pumpAndSettle();
    // Every day of the horizon (today + 30), in text.
    for (int i = 0; i <= 30; i++) {
      expect(find.text(shown(day(i))), findsWidgets, reason: day(i));
    }
    // The three days under the buffer carry a "Low" label, not just colour.
    expect(find.text(en.forecastLowLabel), findsNWidgets(3));
    expect(
      find.text(en.forecastDayChange(_moneyText(tester, -1600000))),
      findsOneWidget,
    );
    expect(
      find.text(en.forecastDayChange(_moneyText(tester, 6000000))),
      findsOneWidget,
    );
    // A card has no buffer and is never low.
    await tester.tap(find.text('Visa card · INR'));
    await tester.pumpAndSettle();
    expect(find.text(en.forecastLiabilityNote), findsOneWidget);
    expect(find.text(en.forecastLowLabel), findsNothing);
  });

  testWidgets('counted items are grouped by week with their details', (
    WidgetTester tester,
  ) async {
    await pumpForecast(tester, AppRoutes.forecast, FakeForecastApi());
    expect(find.text(en.forecastItemsTitle(3)), findsOneWidget);
    final Finder week1 = find.text(en.forecastWeekOf(shown(day(2))));
    final Finder week2 = find.text(en.forecastWeekOf(shown(day(9))));
    expect(week1, findsOneWidget);
    expect(week2, findsOneWidget);
    // No week without items.
    expect(find.text(en.forecastWeekOf(shown(day(-5)))), findsNothing);
    expect(topOf(tester, week1), lessThan(topOf(tester, tileOf('Rent'))));
    expect(
      topOf(tester, tileOf('Rent')),
      lessThan(topOf(tester, tileOf('Salary'))),
    );
    expect(topOf(tester, tileOf('Salary')), lessThan(topOf(tester, week2)));
    expect(topOf(tester, week2), lessThan(topOf(tester, tileOf('Music'))));
    expect(
      find.descendant(
        of: tileOf('Music'),
        matching: find.text(en.forecastBasisLastAmount),
      ),
      findsOneWidget,
    );
    expect(
      find.descendant(
        of: tileOf('Music'),
        matching: find.text(en.forecastAccountFromDefault),
      ),
      findsOneWidget,
    );
    expect(
      find.descendant(
        of: tileOf('Salary'),
        matching: find.text(en.forecastIntoAccount('HDFC Savings')),
      ),
      findsOneWidget,
    );
    expect(
      find.descendant(
        of: tileOf('Rent'),
        matching: find.text(
          en.forecastKindOn(en.forecastKindBill, shown(day(5))),
        ),
      ),
      findsOneWidget,
    );
  });

  testWidgets('what is not counted: the count and every reason', (
    WidgetTester tester,
  ) async {
    await pumpForecast(tester, AppRoutes.forecast, FakeForecastApi());
    expect(find.text(en.forecastExcludedTitle), findsOneWidget);
    expect(find.text(en.forecastExcludedCount(2)), findsOneWidget);
    expect(find.text('Electricity'), findsOneWidget);
    expect(find.text(en.forecastReasonAmountUnknown), findsOneWidget);
    expect(find.text('Car loan'), findsOneWidget);
    expect(find.text(en.forecastReasonNoAccount), findsOneWidget);
    // An item without an account points to where the default is chosen.
    expect(
      find.widgetWithText(TextButton, en.forecastSettingsTitle),
      findsOneWidget,
    );
    expect(find.text(en.forecastNotesTitle), findsOneWidget);
    expect(find.text(en.forecastNoteEstimates), findsOneWidget);
  });

  testWidgets('switching an item off runs a what-if; Reset restores', (
    WidgetTester tester,
  ) async {
    final FakeForecastApi api = FakeForecastApi();
    await pumpForecast(tester, AppRoutes.forecast, api);
    expect(find.text(en.forecastWhatIfTitle), findsNothing);
    final int loads = api.forecastCalls;
    await tester.tap(
      find.descendant(of: tileOf('Rent'), matching: find.byType(Switch)),
    );
    await tester.pumpAndSettle();
    expect(api.whatIfs, hasLength(1));
    expect(api.whatIfs.single.off, <String>[rentKey]);
    expect(api.whatIfs.single.add, isNull);
    expect(find.text('What-if: nothing is saved'), findsOneWidget);
    expect(find.text(en.forecastWhatIfBody(1, 0)), findsOneWidget);
    // Rent leaves the counted items and is listed as switched off.
    expect(tileOf('Rent'), findsNothing);
    expect(find.text(en.forecastReasonSwitchedOff), findsOneWidget);
    expect(find.text(en.forecastCountAgain), findsOneWidget);
    // Nothing was written.
    expect(api.creates, isEmpty);
    expect(api.savedSettings, isEmpty);

    await tester.tap(find.text(en.forecastWhatIfReset));
    await tester.pumpAndSettle();
    expect(find.text('What-if: nothing is saved'), findsNothing);
    expect(tileOf('Rent'), findsOneWidget);
    expect(find.text(en.forecastReasonSwitchedOff), findsNothing);
    expect(api.forecastCalls, greaterThan(loads));
    expect(api.whatIfs, hasLength(1));
  });

  testWidgets('no accounts: an empty state that leads to Accounts', (
    WidgetTester tester,
  ) async {
    final GoRouter router = await pumpForecast(
      tester,
      AppRoutes.forecast,
      FakeForecastApi(hasAccounts: false),
    );
    expect(find.text(en.forecastEmptyTitle), findsOneWidget);
    expect(find.text(en.forecastEmptyBody), findsOneWidget);
    expect(find.text(en.forecastSafeTitle), findsNothing);
    await tester.tap(find.text(en.forecastEmptyAction));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));
    expect(locationOf(router), AppRoutes.accounts);
  });

  testWidgets('a failed load explains it and Retry loads the forecast', (
    WidgetTester tester,
  ) async {
    final FakeForecastApi api = FakeForecastApi()..forecastError = offline;
    await pumpForecast(tester, AppRoutes.forecast, api);
    expect(find.text(en.errorOfflineTitle), findsOneWidget);
    expect(find.text(en.forecastSafeTitle), findsNothing);
    final int calls = api.forecastCalls;
    api.forecastError = null;
    await tester.tap(find.text(en.actionRetry));
    await tester.pumpAndSettle();
    expect(api.forecastCalls, calls + 1);
    expect(find.text(en.errorOfflineTitle), findsNothing);
    expect(find.text(en.forecastSafeCurrency('INR')), findsOneWidget);
  });

  for (final Locale locale in const <Locale>[Locale('en'), Locale('hi')]) {
    testWidgets('200 % text in ${locale.languageCode} lays out without '
        'overflow', (WidgetTester tester) async {
      final FakeForecastApi api = FakeForecastApi(short: true);
      await pumpForecast(
        tester,
        AppRoutes.forecast,
        api,
        locale: locale,
        textScale: 2,
        phone: true,
      );
      final AppLocalizations l = locale.languageCode == 'hi' ? hi : en;
      expect(find.text(l.forecastTitle), findsOneWidget);
      expect(tester.takeException(), isNull);
      final Finder formula = find.text(l.forecastShowFormula('INR'));
      await tester.ensureVisible(formula);
      await tester.pumpAndSettle();
      await tester.tap(formula);
      await tester.pumpAndSettle();
      expect(find.text(l.forecastFormula), findsOneWidget);
      expect(tester.takeException(), isNull);
      // Scroll the whole screen so every section is laid out.
      final Finder list = find.byType(Scrollable).first;
      for (int i = 0; i < 60; i++) {
        await tester.drag(list, const Offset(0, -500));
        await tester.pump();
        expect(tester.takeException(), isNull);
        if (find.text(l.forecastNotesTitle).evaluate().isNotEmpty &&
            tester.getTopLeft(find.text(l.forecastNotesTitle)).dy < 300) {
          break;
        }
      }
      await tester.pumpAndSettle();
      expect(find.text(l.forecastNotesTitle), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('the forecast meets the tap target and label guidelines', (
    WidgetTester tester,
  ) async {
    final SemanticsHandle semantics = tester.ensureSemantics();
    await pumpForecast(tester, AppRoutes.forecast, FakeForecastApi());
    await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
    await expectLater(tester, meetsGuideline(iOSTapTargetGuideline));
    await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
    // The what-if switch is named after its item.
    expect(find.bySemanticsLabel(en.forecastCountItem('Rent')), findsOneWidget);
    // Expanded, the formula's rows (one opens its bill) and the day list
    // too.
    await tester.tap(find.text(en.forecastShowFormula('INR')));
    await tester.tap(find.text(en.chartShowTable));
    await tester.pumpAndSettle();
    await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
    await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
    semantics.dispose();
  });
}

/// [minor] INR as the screen formats it.
String _moneyText(WidgetTester tester, int minor) {
  final BuildContext context = tester.element(find.byType(Scaffold).first);
  return formatMoneyText(
    Money.fromJson(m(minor)),
    Localizations.localeOf(context).toString(),
  );
}

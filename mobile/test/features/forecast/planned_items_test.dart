import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/features/forecast/presentation/planned_items_screen.dart';

import 'forecast_fixtures.dart';

/// Planned items (WAVE4 §1): the list with "Did this happen?" for items
/// whose date has passed, adding one (with an API error shown under its
/// field), marking one done linked to the transaction that happened, and
/// removing one after a confirmation.
void main() {
  late AppLocalizations en;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
  });

  Finder cardOf(String label) => find.widgetWithText(PlannedItemCard, label);

  testWidgets('open items list "Did this happen?" first; done on its tab', (
    WidgetTester tester,
  ) async {
    await pumpForecast(tester, AppRoutes.forecastPlanned, FakeForecastApi());
    expect(find.text(en.forecastPlannedIntro), findsOneWidget);
    expect(find.text(en.forecastPlannedOpenTab(2)), findsOneWidget);
    expect(find.text(en.forecastPlannedDoneTab(1)), findsOneWidget);
    // The past-due item comes first and asks whether it happened.
    expect(
      tester.getTopLeft(cardOf('Bonus')).dy,
      lessThan(tester.getTopLeft(cardOf('School fees')).dy),
    );
    expect(
      find.descendant(
        of: cardOf('Bonus'),
        matching: find.text(en.forecastPlannedDidItHappen),
      ),
      findsWidgets,
    );
    expect(
      find.descendant(
        of: cardOf('Bonus'),
        matching: find.text(en.forecastPlannedPastDueBody),
      ),
      findsOneWidget,
    );
    expect(
      find.descendant(
        of: cardOf('School fees'),
        matching: find.text(en.forecastPlannedDidItHappen),
      ),
      findsNothing,
    );
    expect(
      find.descendant(
        of: cardOf('School fees'),
        matching: find.text(en.forecastStateUpcoming),
      ),
      findsOneWidget,
    );
    expect(
      find.text(
        en.forecastPlannedLine(
          en.forecastIncome,
          shown(day(-3)),
          'HDFC Savings',
        ),
      ),
      findsOneWidget,
    );
    expect(cardOf('Car service'), findsNothing);

    await tester.tap(find.text(en.forecastPlannedDoneTab(1)));
    await tester.pumpAndSettle();
    expect(cardOf('Car service'), findsOneWidget);
    expect(find.text(en.forecastPlannedLinkedNote), findsOneWidget);
    expect(find.text(en.forecastPlannedReopen), findsOneWidget);
    expect(cardOf('Bonus'), findsNothing);
  });

  testWidgets('a new item is sent once with an Idempotency-Key; the date '
      'error from the API shows under the date field', (
    WidgetTester tester,
  ) async {
    final FakeForecastApi api = FakeForecastApi()
      ..createError = const ApiException(
        kind: ApiErrorKind.server,
        code: ErrorObjectCode.validationError,
        details: <Detail>[
          Detail(
            code: 'date_out_of_range',
            field: 'body.planned_on',
            message: 'server text',
            params: <String, String>{'min': '2026-11-21', 'max': '2028-11-21'},
          ),
        ],
      );
    await pumpForecast(tester, AppRoutes.forecastPlanned, api);
    await tester.tap(
      find.widgetWithText(FloatingActionButton, en.forecastPlannedAdd),
    );
    await tester.pumpAndSettle();
    expect(find.text(en.forecastPlannedFormNote), findsOneWidget);

    // Nothing is sent before the required fields are filled in.
    await tester.tap(find.text(en.actionSave));
    await tester.pumpAndSettle();
    expect(find.text(en.fieldRequired), findsOneWidget);
    expect(find.text(en.forecastChooseAccount), findsOneWidget);
    expect(find.text(en.forecastChooseDate), findsOneWidget);
    expect(api.creates, isEmpty);

    await tester.enterText(
      find.widgetWithText(TextFormField, en.forecastLabelField),
      'Bonus',
    );
    await tester.tap(find.text(en.forecastIncome));
    await tester.tap(find.text(en.forecastAccountField));
    await tester.pumpAndSettle();
    await tester.tap(find.text('HDFC Savings · INR').last);
    await tester.pumpAndSettle();
    await tester.enterText(
      find.widgetWithText(TextField, en.forecastAmountField),
      '25000',
    );
    await tester.tap(find.byIcon(Icons.event_outlined));
    await tester.pumpAndSettle();
    await tester.tap(find.text('OK'));
    await tester.pumpAndSettle();
    await tester.tap(find.text(en.actionSave));
    await tester.pumpAndSettle();

    final (PlannedItemInput input, String key) = api.creates.single;
    expect(input.label, 'Bonus');
    expect(input.direction, PlannedItemInputDirection.income);
    expect(input.accountId, bankId);
    expect(input.amount, '25000.00');
    expect(input.plannedOn, LocalDates.format(LocalDates.today()));
    expect(input.notes, isNull);
    expect(key, isNotEmpty);
    // The coded error in the user's language, under the date; never the
    // server's text.
    expect(
      find.text(
        en.forecastErrDateOutOfRange(shown('2026-11-21'), shown('2028-11-21')),
      ),
      findsOneWidget,
    );
    expect(find.text('server text'), findsNothing);
    expect(find.text(en.forecastPlannedFormNote), findsOneWidget);

    // A retry of the same item reuses its key; saved, the form closes and
    // the list shows the new item.
    api.createError = null;
    await tester.tap(find.text(en.actionSave));
    await tester.pumpAndSettle();
    expect(api.creates, hasLength(2));
    expect(api.creates.last.$2, key);
    expect(find.text(en.forecastPlannedFormNote), findsNothing);
    expect(find.text(en.forecastPlannedSaved), findsOneWidget);
    expect(cardOf('Bonus'), findsNWidgets(2));
  });

  testWidgets('a past item is marked done linked to its transaction', (
    WidgetTester tester,
  ) async {
    final FakeForecastApi api = FakeForecastApi();
    await pumpForecast(tester, AppRoutes.forecastPlanned, api);
    await tester.tap(
      find.descendant(
        of: cardOf('Bonus'),
        matching: find.text(en.forecastPlannedLink),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text(en.forecastPlannedLinkTitle('Bonus')), findsOneWidget);
    expect(find.text('Employer payroll'), findsOneWidget);
    expect(
      find.textContaining(
        '${shown(day(-2))} · HDFC Savings · ${en.forecastSameAmount} · '
        '${en.forecastSameAccount}',
      ),
      findsOneWidget,
    );
    await tester.tap(find.text('Employer payroll'));
    await tester.pumpAndSettle();
    expect(api.dones.single, (plannedPastId, 3, txnId));
    expect(find.text(en.forecastPlannedLinked), findsOneWidget);
    // It has left the open items.
    expect(find.text(en.forecastPlannedOpenTab(1)), findsOneWidget);
    expect(find.text(en.forecastPlannedDoneTab(2)), findsOneWidget);
    expect(cardOf('Bonus'), findsNothing);
  });

  testWidgets('remove asks first; Cancel keeps the item, Remove removes it', (
    WidgetTester tester,
  ) async {
    final FakeForecastApi api = FakeForecastApi();
    await pumpForecast(tester, AppRoutes.forecastPlanned, api);
    Finder removeOf(String label) => find.descendant(
      of: cardOf(label),
      matching: find.widgetWithText(TextButton, en.forecastPlannedRemove),
    );

    await tester.tap(removeOf('School fees'));
    await tester.pumpAndSettle();
    expect(find.text(en.forecastPlannedRemoveTitle), findsOneWidget);
    expect(
      find.text(en.forecastPlannedRemoveBody('School fees')),
      findsOneWidget,
    );
    await tester.tap(find.text(en.actionCancel));
    await tester.pumpAndSettle();
    expect(api.removes, isEmpty);
    expect(cardOf('School fees'), findsOneWidget);

    await tester.tap(removeOf('School fees'));
    await tester.pumpAndSettle();
    await tester.tap(
      find.widgetWithText(FilledButton, en.forecastPlannedRemove),
    );
    await tester.pumpAndSettle();
    expect(api.removes.single, (plannedUpcomingId, 3));
    expect(find.text(en.forecastPlannedRemoved), findsOneWidget);
    expect(cardOf('School fees'), findsNothing);
  });

  testWidgets('planned items meet the tap target and label guidelines', (
    WidgetTester tester,
  ) async {
    final SemanticsHandle semantics = tester.ensureSemantics();
    await pumpForecast(tester, AppRoutes.forecastPlanned, FakeForecastApi());
    await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
    await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
    // Edit and Remove name their item for screen readers.
    expect(
      find.bySemanticsLabel(en.forecastPlannedRemoveOf('Bonus')),
      findsOneWidget,
    );
    expect(
      find.bySemanticsLabel(en.forecastPlannedEditOf('Bonus')),
      findsOneWidget,
    );
    semantics.dispose();
  });
}

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/generated/models.dart';

import 'forecast_fixtures.dart';

/// Forecast settings (WAVE4 §1): saving sends the whole account list (it
/// replaces the stored one) with the shown version; cards and loans are
/// shown disabled with the reason.
void main() {
  late AppLocalizations en;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
  });

  List<SwitchListTile> switches(WidgetTester tester) =>
      tester.widgetList<SwitchListTile>(find.byType(SwitchListTile)).toList();

  testWidgets('saving sends every account and the version', (
    WidgetTester tester,
  ) async {
    final FakeForecastApi api = FakeForecastApi();
    await pumpForecast(tester, AppRoutes.forecastSettings, api);
    expect(find.text('HDFC Savings · INR'), findsOneWidget);
    expect(find.text('Wallet · INR'), findsOneWidget);
    expect(find.text('Visa card · INR'), findsOneWidget);
    // Pending, then spending and default for each of the three accounts,
    // then the two alerts (off by default).
    expect(switches(tester), hasLength(9));
    expect(switches(tester)[7].value, isFalse);
    expect(switches(tester)[8].value, isFalse);

    // The wallet becomes a spending account with a buffer; the horizon
    // changes to 60 days.
    await tester.tap(find.byType(SwitchListTile).at(3));
    await tester.enterText(
      find.widgetWithText(TextField, en.forecastBufferField('Wallet')),
      '1000',
    );
    await tester.tap(find.text(en.forecastDays(60)));
    await tester.pumpAndSettle();
    await tester.tap(find.text(en.actionSave));
    await tester.pumpAndSettle();

    final CashForecastSettingsInput sent = api.savedSettings.single;
    expect(sent.version, 3);
    expect(sent.horizonDays, 60);
    expect(sent.includePending, isTrue);
    expect(sent.alertLowBalance, isFalse);
    expect(sent.alertPlannedOverdue, isFalse);
    // Every account that can have settings, not only the changed one.
    expect(
      <Object?>[
        for (final CashForecastAccountSettingInput a in sent.accounts)
          a.toJson(),
      ],
      <Object?>[
        <String, Object?>{
          'account_id': bankId,
          'spending': true,
          'buffer': '5000.00',
          'default_for_unassigned': true,
        },
        <String, Object?>{
          'account_id': walletId,
          'spending': true,
          'buffer': '1000.00',
          'default_for_unassigned': false,
        },
      ],
    );
    expect(find.text(en.forecastSettingsSaved), findsOneWidget);
  });

  testWidgets('cards and loans are disabled, with the reason', (
    WidgetTester tester,
  ) async {
    final FakeForecastApi api = FakeForecastApi();
    await pumpForecast(tester, AppRoutes.forecastSettings, api);
    expect(find.text(en.forecastLiabilityDisabled), findsOneWidget);
    // The card's reason sits under its own heading.
    expect(
      tester.getTopLeft(find.text(en.forecastLiabilityDisabled)).dy,
      greaterThan(tester.getTopLeft(find.text('Visa card · INR')).dy),
    );
    final List<SwitchListTile> all = switches(tester);
    // Bank and wallet can be changed …
    for (final int i in <int>[1, 2, 3, 4]) {
      expect(all[i].onChanged, isNotNull, reason: 'switch $i');
    }
    // … the card's spending and default switches cannot, and are off.
    for (final int i in <int>[5, 6]) {
      expect(all[i].onChanged, isNull, reason: 'switch $i');
      expect(all[i].value, isFalse, reason: 'switch $i');
    }
    final TextField cardBuffer = tester.widget<TextField>(
      find.widgetWithText(TextField, en.forecastBufferField('Visa card')),
    );
    expect(cardBuffer.enabled, isFalse);
    final TextField bankBuffer = tester.widget<TextField>(
      find.widgetWithText(TextField, en.forecastBufferField('HDFC Savings')),
    );
    expect(bankBuffer.enabled, isNot(isFalse));
  });

  testWidgets('choosing a default account clears the other of that currency', (
    WidgetTester tester,
  ) async {
    final FakeForecastApi api = FakeForecastApi();
    await pumpForecast(tester, AppRoutes.forecastSettings, api);
    expect(switches(tester)[2].value, isTrue);
    await tester.tap(find.byType(SwitchListTile).at(4));
    await tester.pumpAndSettle();
    expect(switches(tester)[2].value, isFalse);
    expect(switches(tester)[4].value, isTrue);
    await tester.tap(find.text(en.actionSave));
    await tester.pumpAndSettle();
    final List<CashForecastAccountSettingInput> rows =
        api.savedSettings.single.accounts;
    expect(
      <bool?>[
        for (final CashForecastAccountSettingInput a in rows)
          a.defaultForUnassigned,
      ],
      <bool?>[false, true],
    );
  });
}

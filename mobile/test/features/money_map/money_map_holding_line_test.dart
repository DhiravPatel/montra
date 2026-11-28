import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_en.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_hi.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/money_map/domain/money_map_display.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_widgets.dart';

/// An active holding (Investments & Net Worth) is included automatically
/// in Investments: its kind, type, institution label, the value with its
/// date (stale when older than 90 days) or "at cost", and a deposit's
/// maturity, in words (labels only, never a reference number).
void main() {
  final MoneyMapLive fd = MoneyMapLive.fromJson(<String, dynamic>{
    'kind': 'holding',
    'id': '00000000-0000-4000-8000-000000000011',
    'available': true,
    'name': 'SBI FD',
    'detail': 'SBI',
    'holding_type': 'fd',
    'amount': <String, dynamic>{
      'amount': '100000.00',
      'amount_minor': 10000000,
      'currency': 'INR',
    },
    'value_basis': 'cost',
    'matures_on': '2031-11-10',
    'status': 'active',
  });
  final MoneyMapLive fund = MoneyMapLive.fromJson(<String, dynamic>{
    'kind': 'holding',
    'id': '00000000-0000-4000-8000-000000000012',
    'available': true,
    'name': 'Index fund',
    'detail': 'Kuvera',
    'holding_type': 'mutual_fund',
    'amount': <String, dynamic>{
      'amount': '12500.00',
      'amount_minor': 1250000,
      'currency': 'INR',
    },
    'value_basis': 'recorded',
    'value_as_of': '2026-07-01',
    'value_stale': true,
    'status': 'active',
  });

  test('a deposit reads with its type, value at cost and maturity', () {
    expect(fd.kind, MoneyMapLiveKind.holding);
    final String line = moneyMapLiveLine(AppLocalizationsEn(), fd);
    expect(
      line,
      'Holding · Fixed deposit · SBI · '
      '100000.00 INR at cost (no value entered yet) · matures 2031-11-10',
    );
  });

  test('a recorded value reads with its date and the stale mark', () {
    final String line = moneyMapLiveLine(AppLocalizationsEn(), fund);
    expect(
      line,
      'Holding · Mutual fund · Kuvera · 12500.00 INR as of 2026-07-01 · '
      'value older than 90 days',
    );
    expect(line, isNot(contains('at cost')));
    expect(line, isNot(contains('matures')));
  });

  test('in Hindi', () {
    final AppLocalizationsHi hi = AppLocalizationsHi();
    final String deposit = moneyMapLiveLine(hi, fd);
    expect(deposit, startsWith('निवेश · सावधि जमा (एफ़डी)'));
    expect(deposit, contains('लागत पर'));
    expect(deposit, contains('2031-11-10 को परिपक्व'));
    final String stale = moneyMapLiveLine(hi, fund);
    expect(stale, contains('म्यूचुअल फ़ंड'));
    expect(stale, contains('2026-07-01 तक 12500.00 INR'));
    expect(stale, contains('मूल्य 90 दिन से पुराना'));
  });

  test('every holding type has a label', () {
    for (final MoneyMapLiveHoldingType t in MoneyMapLiveHoldingType.values) {
      final String label = moneyMapHoldingTypeLabel(AppLocalizationsEn(), t);
      expect(label, isNotEmpty);
      expect(label, isNot(contains('_')), reason: t.json);
    }
  });

  testWidgets('a copy shows the holding with its value and maturity', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(
      MaterialApp(
        theme: AppTheme.light(),
        locale: const Locale('en', 'IN'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        home: Scaffold(
          body: ListView(
            children: <Widget>[
              MoneyMapItemCard(fields: const MoneyMapFields(), record: fd),
              MoneyMapLiveTile(record: fund),
            ],
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('SBI FD'), findsOneWidget);
    expect(find.textContaining('Fixed deposit · SBI'), findsOneWidget);
    expect(find.textContaining('at cost (no value entered yet)'), findsOne);
    expect(find.textContaining('matures '), findsOneWidget);
    expect(find.text('Index fund'), findsOneWidget);
    expect(find.textContaining('value older than 90 days'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/dashboard/domain/widget_info.dart';
import 'package:montra_mobile/features/dashboard/presentation/dashboard_widgets.dart';
import 'package:montra_mobile/features/insurance/data/insurance_api.dart';
import 'package:montra_mobile/features/insurance/presentation/insurance_dashboard_card.dart';
import 'package:montra_mobile/features/insurance/presentation/insurance_screen.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/test_app.dart';
import 'insurance_fixtures.dart';

/// The Home widget `insurance` ("Premiums coming up"): the premiums
/// waiting, the empty and nothing-due states, and a failed load.
void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  test('the widget key `insurance` is known, named in English and Hindi', () {
    final DashboardWidgetKind kind = DashboardWidgetKind.of('insurance')!;
    expect(kind, DashboardWidgetKind.insurance);
    expect(widgetTitle(en, kind), en.widgetInsurance);
    expect(widgetTitle(hi, kind), hi.widgetInsurance);
    expect(hi.widgetInsurance, isNot(en.widgetInsurance));
  });

  Future<void> card(WidgetTester tester, FakeInsuranceApi api) async {
    await tester.pumpWidget(
      testApp(
        Scaffold(
          body: SingleChildScrollView(
            child: DashboardWidgetCard(
              kind: DashboardWidgetKind.of('insurance')!,
              data: DashboardContext(summary: summary(), currency: 'INR'),
            ),
          ),
        ),
        overrides: <Override>[
          ...signedInOverrides(),
          insuranceApiProvider.overrideWithValue(api),
        ],
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('lists the premiums coming up', (WidgetTester tester) async {
    await card(tester, FakeInsuranceApi());
    expect(find.byType(InsuranceDashboardCard), findsOneWidget);
    expect(find.text(en.widgetInsurance), findsOneWidget);
    expect(find.byType(UpcomingPremiumTile), findsOneWidget);
    expect(find.text('Family floater'), findsOneWidget);
    expect(find.text(en.insDueUpcoming), findsOneWidget);
    expect(find.text(en.insOpen), findsOneWidget);
  });

  testWidgets('says how many more are waiting', (WidgetTester tester) async {
    final FakeInsuranceApi api = FakeInsuranceApi()
      ..summaryFixture = InsuranceSummary.fromJson(<String, Object?>{
        ...summaryData().toJson(),
        'more': 2,
      });
    await card(tester, api);
    expect(find.text(en.insCardMore(2)), findsOneWidget);
  });

  testWidgets('empty: no policies yet', (WidgetTester tester) async {
    final FakeInsuranceApi api = FakeInsuranceApi()
      ..summaryFixture = summaryData(policies: false, upcoming: false);
    await card(tester, api);
    expect(find.text(en.insCardEmpty), findsOneWidget);
    expect(find.byType(UpcomingPremiumTile), findsNothing);
  });

  testWidgets('nothing due in the next 30 days', (WidgetTester tester) async {
    final FakeInsuranceApi api = FakeInsuranceApi()
      ..summaryFixture = summaryData(upcoming: false);
    await card(tester, api);
    expect(find.text(en.insCardNothingDue), findsOneWidget);
  });

  testWidgets('error: said, with a retry that loads again', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi(
      readError: const ApiException(kind: ApiErrorKind.network),
    );
    await card(tester, api);
    expect(find.text(en.errorOfflineBody), findsOneWidget);
    expect(find.text(en.actionRetry), findsOneWidget);
    api.readError = null;
    await tester.tap(find.text(en.actionRetry));
    await tester.pumpAndSettle();
    expect(find.text(en.errorOfflineBody), findsNothing);
    expect(find.byType(UpcomingPremiumTile), findsOneWidget);
  });

  testWidgets('permission denied is said as such', (WidgetTester tester) async {
    await card(
      tester,
      FakeInsuranceApi(
        readError: const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.forbidden,
        ),
      ),
    );
    expect(find.text(en.errorPermissionTitle), findsOneWidget);
    expect(find.text(en.actionRetry), findsOneWidget);
  });
}

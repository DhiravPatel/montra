import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/budgets/data/budgets_api.dart';
import 'package:montra_mobile/features/budgets/domain/budget_display.dart';
import 'package:montra_mobile/features/budgets/presentation/budget_alerts_banner.dart';
import 'package:montra_mobile/features/gift_register/data/gift_register_api.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';

import '../../helpers/budgets_fakes.dart';
import '../../helpers/finance_fakes.dart';
import '../../helpers/gift_register_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';

/// Gift season alerts are budget alerts: listed with the others in words
/// ("Gift season “Wedding season” at 80 % (INR)"), snoozed and dismissed
/// the same way, and opening the season instead of a budget.
void main() {
  late MockBudgetsApi api;
  late MockLabelsApi labels;
  late MockAccountsApi accounts;
  late MockGiftRegisterApi gifts;
  late List<(String, BudgetAlertsUpdateRequest)> sent;

  AlertDto seasonAlert({int threshold = 80, String? currency = 'INR'}) =>
      budgetAlert(
        id: 'alert-s1',
        budgetName: 'Wedding season',
        threshold: threshold,
        giftSeasonId: 'season-1',
        currency: currency,
      );

  setUpAll(() {
    registerBudgetFallbacks();
    registerGiftFallbacks();
  });

  setUp(() {
    api = MockBudgetsApi();
    labels = MockLabelsApi();
    accounts = MockAccountsApi();
    gifts = MockGiftRegisterApi();
    sent = <(String, BudgetAlertsUpdateRequest)>[];
    stubLabels(labels);
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <AccountDto>[account()]);
    when(() => api.updateAlert(any(), any())).thenAnswer((Invocation i) async {
      sent.add((
        i.positionalArguments[0] as String,
        i.positionalArguments[1] as BudgetAlertsUpdateRequest,
      ));
    });
    when(
      () => api.alerts(
        status: any(named: 'status'),
        budgetId: any(named: 'budgetId'),
      ),
    ).thenAnswer((_) async => <AlertDto>[seasonAlert()]);
    when(() => gifts.season('season-1'))
        .thenAnswer((_) async => GiftSeason.fromJson(giftSeasonJson()));
  });

  group('display', () {
    late AppLocalizations en;
    late AppLocalizations hi;

    setUpAll(() async {
      en = await AppLocalizations.delegate.load(const Locale('en'));
      hi = await AppLocalizations.delegate.load(const Locale('hi'));
    });

    test('a season alert reads as the season at a level, per currency', () {
      expect(
        budgetAlertTitle(en, seasonAlert()),
        'Gift season “Wedding season” at 80 % (INR)',
      );
      expect(
        budgetAlertTitle(en, seasonAlert(threshold: 100)),
        'Gift season “Wedding season” at 100 % (INR)',
      );
      expect(
        budgetAlertTitle(en, seasonAlert(currency: null)),
        'Gift season “Wedding season” at 80 %',
      );
      expect(
        budgetAlertTitle(hi, seasonAlert()),
        'उपहार मौसम “Wedding season” 80 % पर (INR)',
      );
      // A budget's alert is unchanged.
      expect(
        budgetAlertTitle(en, budgetAlert()),
        'Monthly spending: 90% of the limit used',
      );
    });

    test('a season alert opens its season; a budget alert its budget', () {
      expect(budgetAlertRoute(seasonAlert()), '/gifts/seasons/season-1');
      expect(budgetAlertRoute(budgetAlert()), '/budgets/bud-1');
    });
  });

  testWidgets('the alerts list shows a season alert in words, dismisses it '
      'and opens the season', (WidgetTester tester) async {
    when(
      () => api.alertsPage(
        status: 'active',
        cursor: any(named: 'cursor'),
      ),
    ).thenAnswer(
      (_) async => budgetPage(<AlertDto>[
        seasonAlert(),
        budgetAlert(id: 'alert-2', budgetName: 'Food', threshold: 100),
      ]),
    );
    final ({Widget app, GoRouter router}) r = routedApp(
      '/budget-alerts',
      overrides: <Override>[
        budgetsApiProvider.overrideWithValue(api),
        labelsApiProvider.overrideWithValue(labels),
        accountsApiProvider.overrideWithValue(accounts),
        giftRegisterApiProvider.overrideWithValue(gifts),
      ],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();

    expect(
      find.text('Gift season “Wedding season” at 80 % (INR)'),
      findsOneWidget,
    );
    expect(find.text('Food: the whole limit is used'), findsOneWidget);
    expect(find.byIcon(Icons.redeem_outlined), findsOneWidget);

    await tester.tap(find.text('Dismiss').first);
    await tester.pumpAndSettle();
    expect(sent.single.$1, 'alert-s1');
    expect(sent.single.$2.status, BudgetAlertsUpdateRequestStatus.dismissed);

    await tester.tap(find.text('Gift season “Wedding season” at 80 % (INR)'));
    await tester.pumpAndSettle();
    expect(locationOf(r.router), '/gifts/seasons/season-1');
    expect(find.text('Wedding season'), findsWidgets);
  });

  testWidgets('the banner names a season alert like the list does', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(
      testApp(
        const Scaffold(body: BudgetAlertsBanner()),
        overrides: <Override>[
          ...signedInOverrides(),
          budgetsApiProvider.overrideWithValue(api),
        ],
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('1 budget alert'), findsOneWidget);
    expect(
      find.text('Gift season “Wedding season” at 80 % (INR)'),
      findsOneWidget,
    );
  });
}

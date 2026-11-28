import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/budgets/data/budgets_api.dart';
import 'package:montra_mobile/features/dashboard/data/dashboard_api.dart';
import 'package:montra_mobile/features/gift_register/data/gift_register_api.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/payment_methods/data/payment_methods_api.dart';
import 'package:montra_mobile/features/settings/data/preferences_api.dart';
import 'package:montra_mobile/features/transactions/data/transactions_api.dart';

import '../../helpers/budgets_fakes.dart';
import '../../helpers/dashboard_fakes.dart';
import '../../helpers/finance_fakes.dart';
import '../../helpers/gift_register_fakes.dart';
import '../../helpers/router_app.dart';

/// A gift season alert on the Home alerts card (`GET /dashboard/planning`):
/// in words, with the same snooze and dismiss, opening the season.
void main() {
  late MockDashboardApi api;
  late MockPreferencesApi prefs;
  late MockLabelsApi labels;
  late MockTransactionsApi transactions;
  late MockAccountsApi accounts;
  late MockPaymentMethodsApi methods;
  late MockBudgetsApi budgets;
  late MockGiftRegisterApi gifts;
  late List<(String, BudgetAlertsUpdateRequest)> sent;

  final AlertDto seasonAlert = budgetAlert(
    id: 'alert-s1',
    budgetName: 'Wedding season',
    threshold: 80,
    giftSeasonId: 'season-1',
    currency: 'INR',
  );

  setUpAll(() {
    registerFinanceFallbacks();
    registerBudgetFallbacks();
    registerGiftFallbacks();
  });

  setUp(() {
    api = MockDashboardApi();
    prefs = MockPreferencesApi();
    labels = MockLabelsApi();
    transactions = MockTransactionsApi();
    accounts = MockAccountsApi();
    methods = MockPaymentMethodsApi();
    budgets = MockBudgetsApi();
    gifts = MockGiftRegisterApi();
    sent = <(String, BudgetAlertsUpdateRequest)>[];
    when(
      () => budgets.alerts(
        status: any(named: 'status'),
        budgetId: any(named: 'budgetId'),
      ),
    ).thenAnswer((_) async => <AlertDto>[]);
    when(() => budgets.updateAlert(any(), any()))
        .thenAnswer((Invocation i) async {
          sent.add((
            i.positionalArguments[0] as String,
            i.positionalArguments[1] as BudgetAlertsUpdateRequest,
          ));
        });
    stubLabels(labels, categories: <CategoryDto>[category()]);
    when(() => prefs.preferences()).thenAnswer((_) async => preferences());
    when(() => api.summary(any())).thenAnswer((_) async => summary());
    when(() => api.widgets())
        .thenAnswer((_) async => widgetLayout(keys: const <String>['alerts']));
    when(() => api.planning()).thenAnswer(
      (_) async => dashboardPlanning(alerts: <AlertDto>[seasonAlert]),
    );
    when(
      () => transactions.list(
        any(),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer((_) async => page(<TransactionDto>[transaction()]));
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <AccountDto>[account()]);
    when(() => methods.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <PaymentMethodDto>[]);
    when(() => gifts.season('season-1'))
        .thenAnswer((_) async => GiftSeason.fromJson(giftSeasonJson()));
  });

  Future<GoRouter> pump(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1080, 4200);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      '/home',
      overrides: <Override>[
        dashboardApiProvider.overrideWithValue(api),
        preferencesApiProvider.overrideWithValue(prefs),
        labelsApiProvider.overrideWithValue(labels),
        transactionsApiProvider.overrideWithValue(transactions),
        accountsApiProvider.overrideWithValue(accounts),
        paymentMethodsApiProvider.overrideWithValue(methods),
        budgetsApiProvider.overrideWithValue(budgets),
        giftRegisterApiProvider.overrideWithValue(gifts),
      ],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  Future<void> scrollTo(WidgetTester tester, Finder finder) async {
    final Finder list = find.byType(Scrollable).first;
    for (int i = 0; i < 25 && finder.hitTestable().evaluate().isEmpty; i++) {
      await tester.drag(list, const Offset(0, -120));
      await tester.pumpAndSettle();
    }
    expect(finder.hitTestable(), findsWidgets);
  }

  testWidgets('a gift season alert reads in words, dismisses like a budget '
      'alert and opens the season', (WidgetTester tester) async {
    final GoRouter router = await pump(tester);
    final Finder title = find.text(
      'Gift season “Wedding season” at 80 % (INR)',
    );
    await scrollTo(tester, title);
    expect(
      find.bySemanticsLabel('Snooze the alert for Wedding season'),
      findsOneWidget,
    );

    await tester.tap(
      find.bySemanticsLabel('Dismiss the alert for Wedding season'),
    );
    await tester.pumpAndSettle();
    expect(sent.single.$1, 'alert-s1');
    expect(sent.single.$2.status, BudgetAlertsUpdateRequestStatus.dismissed);

    await scrollTo(tester, title);
    await tester.tap(title.hitTestable().first);
    await tester.pumpAndSettle();
    expect(locationOf(router), '/gifts/seasons/season-1');
  });
}

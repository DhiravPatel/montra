import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/charts.dart';
import 'package:montra_mobile/features/analytics/data/analytics_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/insights_fakes.dart';
import '../../helpers/router_app.dart';

/// Unexplained cash (cash missing or found at a count with nothing to
/// explain it) is its own line on cash flow and spending by category:
/// never spending, never a category, and shown even without transactions.
void main() {
  late MockAnalyticsApi api;

  setUpAll(registerInsightsFallbacks);

  const String missingText =
      'Cash missing at a count that nothing explains. It isn’t spending and '
      'isn’t in any category.';
  const String extraText =
      'Extra cash found at a count that nothing explains. It isn’t income or '
      'spending and isn’t in any category.';

  CashFlowReport report({required String unexplained, bool only = false}) =>
      CashFlowReport.fromJson(<String, Object?>{
        'window': windowJson(),
        'totals': <Object?>[
          <String, Object?>{
            ...only
                ? cashFlowTotalsJson(
                    income: '0.00',
                    grossExpense: '0.00',
                    netExpense: '0.00',
                    net: '0.00',
                    savingsRateBp: null,
                    count: 0,
                  )
                : cashFlowTotalsJson(),
            'claims_reimbursed': moneyJson('0.00'),
            'unexplained_cash': moneyJson(unexplained),
          },
        ],
        'previous_window': windowJson(from: '2026-10-02', to: '2026-10-31'),
        'previous_period': <Object?>[],
        'series': <Object?>[
          if (!only)
            seriesPointJson(
              '2026-10-27',
              income: '85000.00',
              netExpense: '1749.50',
              net: '83250.50',
            ),
        ],
        'series_granularity': 'week',
        'reimbursement_view': 'net',
        'series_source': 'live',
        'coverage': <String, Object?>{
          'transaction_count': only ? 0 : 5,
          'uncategorized_count': 0,
          'pending_count': 0,
          'provider_synced': false,
        },
      });

  CategoryReport categories({String kind = 'expense'}) =>
      CategoryReport.fromJson(<String, Object?>{
        'window': windowJson(),
        'categories': <Object?>[categorySliceJson()],
        'kind': kind,
        'reimbursement_view': 'net',
        'unexplained_cash': <Object?>[
          moneyJson('340.00'),
          moneyJson('5.00', currency: 'USD'),
        ],
      });

  setUp(() {
    api = MockAnalyticsApi();
  });

  List<Override> overrides() => <Override>[
    analyticsApiProvider.overrideWithValue(api),
  ];

  Future<GoRouter> pump(WidgetTester tester, String location) async {
    // A tall phone, so each report fits without scrolling.
    tester.view.physicalSize = const Size(1080, 6000);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  void answerCashFlow(CashFlowReport r) => when(
    () => api.cashFlow(
      any(),
      currency: any(named: 'currency'),
      granularity: any(named: 'granularity'),
    ),
  ).thenAnswer((_) async => r);

  testWidgets('cash flow shows missing cash as its own line, apart from '
      'spending', (WidgetTester tester) async {
    answerCashFlow(report(unexplained: '340.00'));
    await pump(tester, '/analytics/cash-flow?range=this_month&currency=INR');
    expect(find.text('Unexplained cash'), findsOneWidget);
    expect(find.text('₹340.00'), findsOneWidget);
    expect(find.text(missingText), findsOneWidget);
    // Spending is the server's figure, untouched.
    expect(find.text('−₹4,609.50'), findsOneWidget);
  });

  testWidgets('extra cash found is explained as such', (
    WidgetTester tester,
  ) async {
    answerCashFlow(report(unexplained: '-120.00'));
    await pump(tester, '/analytics/cash-flow?range=this_month&currency=INR');
    expect(find.text('Unexplained cash'), findsOneWidget);
    expect(find.text(extraText), findsOneWidget);
  });

  testWidgets('a currency with only unexplained cash still shows its line, '
      'on the report and the overview', (WidgetTester tester) async {
    answerCashFlow(report(unexplained: '340.00', only: true));
    await pump(tester, '/analytics/cash-flow?range=this_month&currency=INR');
    expect(find.textContaining('No income or spending for'), findsWidgets);
    expect(find.text('Unexplained cash'), findsOneWidget);
    expect(find.text('₹340.00'), findsOneWidget);

    await pump(tester, '/analytics');
    expect(find.text('Unexplained cash'), findsOneWidget);
    expect(find.text(missingText), findsOneWidget);
  });

  testWidgets('spending by category shows it below the list, never as a '
      'category, and only in its currency', (WidgetTester tester) async {
    answerCashFlow(report(unexplained: '340.00'));
    when(
      () => api.categories(
        any(),
        currency: any(named: 'currency'),
        subcategories: any(named: 'subcategories'),
        income: any(named: 'income'),
      ),
    ).thenAnswer((_) async => categories());
    await pump(tester, '/analytics/categories?range=this_month&currency=INR');
    expect(find.text('Unexplained cash'), findsOneWidget);
    expect(find.text('₹340.00'), findsOneWidget);
    expect(find.text(missingText), findsOneWidget);
    expect(
      find.descendant(
        of: find.byType(HorizontalBars),
        matching: find.text('Unexplained cash'),
      ),
      findsNothing,
    );
    // The USD amount is not shown in the INR report.
    expect(find.textContaining(r'$'), findsNothing);
  });

  testWidgets('income by category has no unexplained cash line', (
    WidgetTester tester,
  ) async {
    answerCashFlow(report(unexplained: '340.00'));
    when(
      () => api.categories(
        any(),
        currency: any(named: 'currency'),
        subcategories: any(named: 'subcategories'),
        income: any(named: 'income'),
      ),
    ).thenAnswer((_) async => categories(kind: 'income'));
    await pump(tester, '/analytics/categories?range=this_month&currency=INR');
    expect(find.text('Unexplained cash'), findsNothing);
  });
}

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/loans/data/loans_api.dart';
import 'package:montra_mobile/features/loans/presentation/explained_figure.dart';
import 'package:montra_mobile/features/loans/presentation/loans_dashboard_card.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';
import 'loans_fixtures.dart';

/// Loans screens: the list (per-currency totals, empty state), the add
/// form's live preview, the loan detail (schedule vs account and the
/// existing adjustment flow), the what-if panel (never saved until Apply),
/// the planner (chart summary and table fallback, "never finishes"), the
/// dashboard widget and the explanation widget, in English and Hindi at
/// 200 %.
void main() {
  late MockLoansApi api;
  late MockAccountsApi accounts;

  setUpAll(() {
    registerFinanceFallbacks();
    registerLoansFallbacks();
  });

  setUp(() {
    api = MockLoansApi();
    accounts = MockAccountsApi();
    when(() => api.list(status: any(named: 'status')))
        .thenAnswer((_) async => <Loan>[loan()]);
    when(() => api.summary()).thenAnswer((_) async => loansSummary());
    when(() => api.get('loan-1')).thenAnswer((_) async => loanDetail());
    when(() => api.preview(any())).thenAnswer((_) async => preview());
    when(() => api.whatIf(any(), any())).thenAnswer((_) async => comparison());
    when(() => api.createEvent(any(), any(), key: any(named: 'key')))
        .thenAnswer((_) async => loanDetail());
    when(() => api.planner()).thenAnswer((_) async => plannerSetup());
    when(() => api.simulate(any())).thenAnswer((_) async => plannerResult());
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <AccountDto>[]);
    when(() => accounts.get(any())).thenAnswer(
      (_) async =>
          account(id: 'acc-loan', type: 'loan', balance: '-5000000.00'),
    );
  });

  List<Override> overrides() => <Override>[
    loansApiProvider.overrideWithValue(api),
    accountsApiProvider.overrideWithValue(accounts),
  ];

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
  }) async {
    tester.view.physicalSize = const Size(1200, 8000);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
      locale: locale,
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  Future<void> tapText(WidgetTester tester, String text) async {
    final Finder f = find.text(text).last;
    await tester.ensureVisible(f);
    await tester.pumpAndSettle();
    await tester.tap(f);
    await tester.pumpAndSettle();
  }

  Future<void> pickDay(WidgetTester tester, String label) async {
    final Finder field = find.widgetWithText(InkWell, label).last;
    await tester.ensureVisible(field);
    await tester.pumpAndSettle();
    await tester.tap(field);
    await tester.pumpAndSettle();
    await tester.tap(find.text('15').last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('OK').last);
    await tester.pumpAndSettle();
  }

  group('list', () {
    testWidgets('shows totals per currency without adding them, and loans', (
      WidgetTester tester,
    ) async {
      final GoRouter router = await pump(tester, '/loans');
      expect(find.text('Loans'), findsWidgets);
      expect(find.text('HDFC home loan'), findsOneWidget);
      // Two currencies, two separate lines.
      expect(find.text('₹49,92,025.51'), findsOneWidget);
      expect(find.textContaining('1,200.00'), findsOneWidget);
      expect(
        find.text(
          'Amounts in different currencies are shown separately and never '
          'added together.',
        ),
        findsOneWidget,
      );
      await tapText(tester, 'HDFC home loan');
      expect(locationOf(router), '/loans/loan-1');
    });

    testWidgets('empty state offers to add a loan', (
      WidgetTester tester,
    ) async {
      when(() => api.list(status: any(named: 'status')))
          .thenAnswer((_) async => <Loan>[]);
      when(() => api.summary())
          .thenAnswer((_) async => loansSummary(active: 0));
      final GoRouter router = await pump(tester, '/loans');
      expect(find.text('No loans yet'), findsOneWidget);
      await tapText(tester, 'Add your first loan');
      expect(locationOf(router), '/loans/new');
    });

    testWidgets('Hindi at 200 % text', (WidgetTester tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await pump(tester, '/loans', locale: const Locale('hi'));
      expect(find.text('HDFC home loan'), findsOneWidget);
      expect(find.text('लोन जोड़ें'), findsWidgets);
      expect(tester.takeException(), isNull);
    });
  });

  group('add form', () {
    testWidgets('shows the live schedule preview before saving', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/loans/new');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Lender'),
        'HDFC home loan',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Amount borrowed'),
        '5000000',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Annual interest rate'),
        '8.5',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'EMI day of the month'),
        '5',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Tenure (number of EMIs)'),
        '240',
      );
      await pickDay(tester, 'Disbursement date');
      await tester.pump(const Duration(milliseconds: 600));
      await tester.pumpAndSettle();
      final LoanInput sent =
          verify(() => api.preview(captureAny())).captured.last as LoanInput;
      expect(sent.principal, '5000000.00');
      expect(sent.annualRate, '8.5');
      expect(sent.tenureMonths, 240);
      expect(sent.emiDay, 5);
      expect(sent.accountId, isNull);
      expect(sent.currency, 'INR');
      expect(find.text('Schedule preview'), findsOneWidget);
      expect(find.text('₹43,391.16'), findsWidgets);
      verifyNever(() => api.create(any(), key: any(named: 'key')));
      // Each figure expands to its formula.
      await tapText(tester, '₹43,391.16');
      expect(find.text('P·r·(1+r)^n ÷ ((1+r)^n − 1)'), findsOneWidget);
    });

    testWidgets('a loan cannot be saved without its liability account', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/loans/new');
      await tapText(tester, 'Save loan');
      expect(
        find.text('Choose the account this loan belongs to.'),
        findsOneWidget,
      );
      verifyNever(() => api.create(any(), key: any(named: 'key')));
    });
  });

  group('detail', () {
    testWidgets('schedule vs account: both shown, adjustment flow offered', (
      WidgetTester tester,
    ) async {
      when(() => api.get('loan-1'))
          .thenAnswer((_) async => loanDetail(matches: false));
      final GoRouter router = await pump(tester, '/loans/loan-1');
      expect(find.text('Schedule says owed'), findsOneWidget);
      expect(find.text('HDFC loan account says owed'), findsOneWidget);
      expect(find.text('₹50,00,000.00'), findsWidgets);
      await tapText(tester, 'Adjust the account balance');
      expect(
        locationOf(router),
        '/accounts/acc-loan/adjust?target=-4992025.51',
      );
      expect(find.widgetWithText(TextFormField, '-4992025.51'), findsOneWidget);
    });

    testWidgets('what-if is never saved until Apply', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/loans/loan-1/what-if');
      expect(
        find.text('A what-if is never saved. Only Apply records it.'),
        findsOneWidget,
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Prepayment amount'),
        '50000',
      );
      await pickDay(tester, 'Prepayment date');
      await tapText(tester, 'See the effect');
      final List<LoanEventInput> events =
          verify(() => api.whatIf('loan-1', captureAny())).captured.single
              as List<LoanEventInput>;
      expect(events.single.kind, LoanEventInputKind.prepayment);
      expect(events.single.amount, '50000.00');
      expect(find.text('Interest saved'), findsOneWidget);
      expect(find.text('₹5,13,878.40'), findsOneWidget);
      verifyNever(() => api.createEvent(any(), any(), key: any(named: 'key')));

      await tapText(tester, 'Apply');
      expect(find.text('Apply this what-if?'), findsOneWidget);
      await tester.tap(find.widgetWithText(FilledButton, 'Apply'));
      await tester.pumpAndSettle();
      final LoanEventCreate created =
          verify(
                () => api.createEvent(
                  'loan-1',
                  captureAny(),
                  key: any(named: 'key'),
                ),
              ).captured.single
              as LoanEventCreate;
      expect(created.planned, isTrue);
      expect(created.version, 3);
      expect(created.kind, LoanEventCreateKind.prepayment);
    });
  });

  group('planner', () {
    testWidgets('chart has a summary label and a table fallback', (
      WidgetTester tester,
    ) async {
      final SemanticsHandle semantics = tester.ensureSemantics();
      await pump(tester, '/loans/planner');
      verify(() => api.simulate(any())).called(1);
      const String summaryText =
          '2 debts, month by month for 2 months. All reach zero in Jan 2027.';
      expect(find.text(summaryText), findsOneWidget);
      expect(
        find.bySemanticsLabel(RegExp(RegExp.escape(summaryText))),
        findsWidgets,
      );
      await tapText(tester, 'Show as a list');
      expect(find.text('HDFC home loan: ₹10.00'), findsOneWidget);
      expect(find.text('ICICI card: ₹2.50'), findsOneWidget);
      semantics.dispose();
    });

    testWidgets('says when a plan never finishes', (WidgetTester tester) async {
      when(() => api.simulate(any()))
          .thenAnswer((_) async => plannerResult(finished: false));
      await pump(tester, '/loans/planner');
      expect(find.text('This plan never finishes'), findsOneWidget);
      expect(find.text('Never, at this budget'), findsWidgets);
    });
  });

  group('dashboard widget', () {
    testWidgets('next EMI and totals per currency', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        testApp(
          const Scaffold(
            body: SingleChildScrollView(
              child: LoansDashboardCard(title: 'Loans'),
            ),
          ),
          overrides: <Override>[...signedInOverrides(), ...overrides()],
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('1 open loan · 1 EMI due soon'), findsOneWidget);
      expect(find.text('Next: HDFC home loan EMI #2'), findsOneWidget);
      expect(find.textContaining('1,200.00'), findsOneWidget);
    });
  });

  group('explanation widget', () {
    testWidgets('expands to formula, inputs, exact value and rounding', (
      WidgetTester tester,
    ) async {
      final SemanticsHandle semantics = tester.ensureSemantics();
      final AppLocalizations en = await AppLocalizations.delegate.load(
        const Locale('en'),
      );
      await tester.pumpWidget(
        testApp(
          Scaffold(
            body: ExplainedFigure(
              label: 'EMI',
              money: const Money(
                amount: '43391.16',
                amountMinor: 4339116,
                currency: 'INR',
              ),
              math: FigureMath.of(
                en,
                LoanExplanation.fromJson(
                  explanationJson(estimate: 'formula_from_lender_balance'),
                ),
              ),
            ),
          ),
          overrides: signedInOverrides(),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Formula'), findsNothing);
      final Finder row = find.bySemanticsLabel(RegExp('^EMI, 43,391.16 INR'));
      expect(row, findsOneWidget);
      expect(
        tester.getSemantics(row),
        isSemantics(isButton: true, hasExpandedState: true, isExpanded: false),
      );
      expect(find.text('Estimate'), findsOneWidget);
      await tester.tap(find.text('₹43,391.16'));
      await tester.pumpAndSettle();
      expect(find.text('Formula'), findsOneWidget);
      expect(find.text('P·r·(1+r)^n ÷ ((1+r)^n − 1)'), findsOneWidget);
      expect(find.text('Principal (P) = 5000000.00'), findsOneWidget);
      expect(find.text('43391.155303'), findsOneWidget);
      expect(
        find.text('Rounded up to the smallest unit of the currency'),
        findsOneWidget,
      );
      expect(find.textContaining('This is an estimate'), findsOneWidget);
      expect(tester.getSemantics(row), isSemantics(isExpanded: true));
      semantics.dispose();
    });
  });
}

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/credit_cards/data/credit_cards_api.dart';
import 'package:montra_mobile/features/loans/data/loans_api.dart';
import 'package:montra_mobile/features/transactions/data/transactions_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import '../loans/loans_fixtures.dart';
import 'credit_cards_fixtures.dart';

/// Credit Card Manager forms and card detail additions: the fee form
/// (render, checks before sending, the payload for a tagged charge and a
/// new fee, coded errors), the EMI form (render, the first EMI date filled
/// in from the card's cycles and editable, tenure limits by kind, the
/// payload, the new coded errors and Loans' rule codes in their words),
/// and on the card: a statement paid late, voided statements opening their
/// history, and an EMI opening its loan; English, and Hindi at 200 %.
void main() {
  late MockCreditCardsApi api;
  late MockAccountsApi accounts;
  late MockTransactionsApi transactions;
  late MockLoansApi loans;

  setUpAll(() {
    registerFinanceFallbacks();
    registerCardsFallbacks();
  });

  setUp(() {
    api = MockCreditCardsApi();
    accounts = MockAccountsApi();
    transactions = MockTransactionsApi();
    loans = MockLoansApi();
    when(
      () => api.get('card-1'),
    ).thenAnswer((_) async => cardDetail(recorded: true, emiAvailable: true));
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <AccountDto>[]);
    stubPurchase(transactions, '2026-11-10');
    when(() => loans.get('loan-9')).thenAnswer((_) async => loanDetail());
  });

  List<Override> overrides() => <Override>[
    creditCardsApiProvider.overrideWithValue(api),
    accountsApiProvider.overrideWithValue(accounts),
    transactionsApiProvider.overrideWithValue(transactions),
    loansApiProvider.overrideWithValue(loans),
  ];

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
  }) async {
    tester.view.physicalSize = const Size(1200, 9000);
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

  Future<void> submit(WidgetTester tester) async {
    final Finder f = find.byType(SubmitButton).first;
    await tester.ensureVisible(f);
    await tester.pumpAndSettle();
    await tester.tap(f);
    await tester.pumpAndSettle();
  }

  ApiException coded(String code, [Map<String, String>? params]) =>
      ApiException(
        kind: ApiErrorKind.server,
        code: ErrorObjectCode.domainRuleViolation,
        statusCode: 422,
        details: <Detail>[
          Detail(code: code, message: 'English text', params: params),
        ],
      );

  group('fee form', () {
    testWidgets('renders; a charge must be picked before sending', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/cards/card-1/fees/new');
      expect(
        find.textContaining('Tag a charge already on this card'),
        findsOne,
      );
      expect(find.text('Kind of fee'), findsOneWidget);
      expect(find.text('Finance charges'), findsOneWidget);
      expect(find.text('A charge already on this card'), findsOneWidget);
      await submit(tester);
      expect(find.text('Choose a charge on this card'), findsWidgets);
      verifyNever(() => api.recordFee(any(), any(), key: any(named: 'key')));
    });

    testWidgets('tags a picked charge with the chosen kind', (
      WidgetTester tester,
    ) async {
      when(() => api.recordFee(any(), any(), key: any(named: 'key')))
          .thenAnswer((_) async => cardDetail(recorded: true));
      await pump(tester, '/cards/card-1/fees/new');
      await tapText(tester, 'Finance charges');
      await tapText(tester, 'Late fee');
      await tapText(tester, 'Choose a charge on this card');
      await tapText(tester, 'Croma');
      await submit(tester);
      final CardFeeInput input =
          verify(
                () => api.recordFee(
                  'card-1',
                  captureAny(),
                  key: any(named: 'key', that: isNotEmpty),
                ),
              ).captured.single
              as CardFeeInput;
      expect(input.toJson(), <String, Object?>{
        'kind': 'late_fee',
        'transaction_id': 'tx-1',
      });
      expect(find.text('Fee recorded'), findsOneWidget);
    });

    testWidgets('a new fee needs an amount, then sends it', (
      WidgetTester tester,
    ) async {
      when(() => api.recordFee(any(), any(), key: any(named: 'key')))
          .thenAnswer((_) async => cardDetail(recorded: true));
      await pump(tester, '/cards/card-1/fees/new');
      await tapText(tester, 'A new fee');
      await submit(tester);
      verifyNever(() => api.recordFee(any(), any(), key: any(named: 'key')));
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Amount charged'),
        '500',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Description (optional)'),
        'Interest for October',
      );
      await submit(tester);
      final CardFeeInput input =
          verify(
                () => api.recordFee(
                  'card-1',
                  captureAny(),
                  key: any(named: 'key'),
                ),
              ).captured.single
              as CardFeeInput;
      expect(input.toJson(), <String, Object?>{
        'kind': 'finance_charge',
        'amount': '500.00',
        'description': 'Interest for October',
      });
    });

    testWidgets('a charge already tagged answers in a card\'s words', (
      WidgetTester tester,
    ) async {
      when(() => api.recordFee(any(), any(), key: any(named: 'key')))
          .thenThrow(coded('card_fee_exists'));
      await pump(tester, '/cards/card-1/fees/new');
      await tapText(tester, 'Choose a charge on this card');
      await tapText(tester, 'Croma');
      await submit(tester);
      expect(
        find.text('This charge is already tagged as a fee.'),
        findsOneWidget,
      );
    });
  });

  group('EMI form', () {
    Future<void> pickPurchase(WidgetTester tester) async {
      await tapText(tester, 'Choose a purchase on this card');
      await tapText(tester, 'Croma');
    }

    Future<void> tenure(WidgetTester tester, String months) async {
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Tenure (months)'),
        months,
      );
      await tester.pumpAndSettle();
    }

    CardEmiInput sent() =>
        verify(
              () => api.createEmi(
                'card-1',
                captureAny(),
                key: any(named: 'key', that: isNotEmpty),
              ),
            ).captured.single
            as CardEmiInput;

    setUp(() {
      when(
        () => api.createEmi(any(), any(), key: any(named: 'key')),
      ).thenAnswer((_) async => cardDetail(recorded: true, emiAvailable: true));
    });

    testWidgets('says so when card EMIs are not available', (
      WidgetTester tester,
    ) async {
      when(() => api.get('card-1')).thenAnswer((_) async => cardDetail());
      await pump(tester, '/cards/card-1/emis/new');
      expect(find.text('Card EMIs are not available'), findsOneWidget);
      expect(find.byType(SubmitButton), findsNothing);
    });

    testWidgets('renders; a purchase must be picked before sending', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/cards/card-1/emis/new');
      expect(find.text('First EMI on'), findsOneWidget);
      expect(find.text("Due date of the purchase's statement"), findsOneWidget);
      expect(find.text('No-cost EMI'), findsOneWidget);
      expect(find.text('Standard EMI'), findsOneWidget);
      await tenure(tester, '6');
      await submit(tester);
      expect(find.text('Choose a purchase on this card'), findsWidgets);
      verifyNever(() => api.createEmi(any(), any(), key: any(named: 'key')));
    });

    testWidgets('a purchase in the current cycle gets its due date', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/cards/card-1/emis/new');
      await pickPurchase(tester);
      expect(find.text('Dec 25, 2026'), findsOneWidget);
      await tenure(tester, '6');
      await submit(tester);
      expect(sent().toJson(), <String, Object?>{
        'transaction_id': 'tx-1',
        'kind': 'no_cost',
        'tenure_months': 6,
        'first_due_on': '2026-12-25',
      });
      expect(find.text('Card EMI created'), findsOneWidget);
    });

    testWidgets('a purchase in the last statement gets that due date', (
      WidgetTester tester,
    ) async {
      stubPurchase(transactions, '2026-10-20');
      await pump(tester, '/cards/card-1/emis/new');
      await pickPurchase(tester);
      await tenure(tester, '3');
      await submit(tester);
      expect(sent().firstDueOn, '2026-11-25');
    });

    testWidgets('an older purchase leaves the date to the server', (
      WidgetTester tester,
    ) async {
      stubPurchase(transactions, '2026-08-01');
      await pump(tester, '/cards/card-1/emis/new');
      await pickPurchase(tester);
      expect(find.text("Due date of the purchase's statement"), findsOneWidget);
      await tenure(tester, '3');
      await submit(tester);
      expect(sent().toJson().containsKey('first_due_on'), isFalse);
    });

    testWidgets('the first EMI date can be changed', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/cards/card-1/emis/new');
      await pickPurchase(tester);
      final Finder field = find.widgetWithText(InkWell, 'First EMI on').last;
      await tester.ensureVisible(field);
      await tester.tap(field);
      await tester.pumpAndSettle();
      await tester.tap(find.text('20').last);
      await tester.tap(find.text('OK').last);
      await tester.pumpAndSettle();
      expect(find.text('Dec 20, 2026'), findsOneWidget);
      await tenure(tester, '6');
      await submit(tester);
      expect(sent().firstDueOn, '2026-12-20');
    });

    testWidgets('a cleared first EMI date is left to the server', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/cards/card-1/emis/new');
      await pickPurchase(tester);
      await tester.tap(find.byTooltip('Clear First EMI on'));
      await tester.pumpAndSettle();
      expect(find.text("Due date of the purchase's statement"), findsOneWidget);
      await tenure(tester, '6');
      await submit(tester);
      expect(sent().toJson().containsKey('first_due_on'), isFalse);
    });

    testWidgets('tenure: at most 60 months no-cost, 120 standard', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/cards/card-1/emis/new');
      await pickPurchase(tester);
      await tenure(tester, '61');
      await submit(tester);
      expect(find.text('Enter 1 to 60 months.'), findsOneWidget);
      verifyNever(() => api.createEmi(any(), any(), key: any(named: 'key')));

      await tapText(tester, 'Standard EMI');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Interest rate a year'),
        '14',
      );
      await tenure(tester, '121');
      await submit(tester);
      expect(find.text('Enter 1 to 120 months.'), findsOneWidget);
      verifyNever(() => api.createEmi(any(), any(), key: any(named: 'key')));

      await tenure(tester, '100');
      await submit(tester);
      expect(sent().toJson(), <String, Object?>{
        'transaction_id': 'tx-1',
        'kind': 'standard',
        'tenure_months': 100,
        'annual_rate': '14',
        'first_due_on': '2026-12-25',
      });
    });

    final Map<String, (Map<String, String>?, String)> codes =
        <String, (Map<String, String>?, String)>{
          'card_emi_tenure_too_long': (
            <String, String>{'max': '60'},
            'This EMI can run for at most 60 months.',
          ),
          'card_emi_first_due_invalid': (
            <String, String>{'purchase_on': '2026-11-10'},
            'The first EMI must fall after the purchase date (Nov 10, 2026) '
                'and within a year of it.',
          ),
          'card_emi_loan_limit': (
            <String, String>{'limit': '50'},
            'You can track up to 50 active loans. Close or archive one in '
                'Loans first.',
          ),
          'card_emi_terms_invalid': (
            <String, String>{'field': 'tenure_months'},
            'Loans cannot use these EMI terms. Check the tenure, rate and '
                'amounts.',
          ),
          // A Loans rule code passed through: Loans' own words.
          'balance_too_large': (
            null,
            'The balance would grow beyond what Montra can record.',
          ),
        };
    codes.forEach((String code, (Map<String, String>?, String) want) {
      testWidgets('$code is shown in words', (WidgetTester tester) async {
        when(() => api.createEmi(any(), any(), key: any(named: 'key')))
            .thenThrow(coded(code, want.$1));
        await pump(tester, '/cards/card-1/emis/new');
        await pickPurchase(tester);
        await tenure(tester, '6');
        await submit(tester);
        expect(find.text(want.$2), findsOneWidget);
        expect(find.text('English text'), findsNothing);
      });
    });

    testWidgets('Hindi at 200 % text', (WidgetTester tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await pump(tester, '/cards/card-1/emis/new', locale: const Locale('hi'));
      expect(find.text('पहली EMI की तारीख़'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });

  group('card detail', () {
    testWidgets('a statement paid late says what it means', (
      WidgetTester tester,
    ) async {
      final SemanticsHandle semantics = tester.ensureSemantics();
      when(() => api.get('card-1')).thenAnswer(
        (_) async => cardDetail(
          recorded: true,
          lastStatus: 'paid_late',
          paidAfterDue: '1725.00',
          remaining: '32775.00',
        ),
      );
      await pump(tester, '/cards/card-1');
      expect(find.text('Paid late'), findsWidgets);
      expect(
        find.text(
          'Paid after the due date. Your bank may charge a late fee and '
          'interest.',
        ),
        findsOneWidget,
      );
      expect(find.text('Paid after the due date'), findsOneWidget);
      expect(find.text('₹32,775.00'), findsOneWidget);
      expect(
        find.bySemanticsLabel(RegExp(r'Paid late\. Paid after the due date')),
        findsWidgets,
      );
      semantics.dispose();
    });

    testWidgets('voided statements are listed and open their history', (
      WidgetTester tester,
    ) async {
      when(() => api.get('card-1'))
          .thenAnswer((_) async => cardDetail(voided: [voidedStatementJson()]));
      when(() => api.statementHistory('card-1', 'st-0')).thenAnswer(
        (_) async => CardStatementHistory.fromJson(<String, Object?>{
          'statement_id': 'st-0',
          'statement_date': '2026-09-05',
          'voided': true,
          'revisions': <Object?>[],
        }),
      );
      final GoRouter router = await pump(tester, '/cards/card-1');
      expect(find.text('Voided statements'), findsOneWidget);
      expect(find.text('Statement of Sep 5, 2026'), findsOneWidget);
      expect(find.text('Voided on Oct 1, 2026'), findsOneWidget);
      await tapText(tester, 'Statement of Sep 5, 2026');
      expect(locationOf(router), '/cards/card-1/statements/st-0/history');
      verify(() => api.statementHistory('card-1', 'st-0')).called(1);
    });

    testWidgets('no voided statements: no section', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/cards/card-1');
      expect(find.text('Voided statements'), findsNothing);
    });

    testWidgets('a card EMI opens its loan', (WidgetTester tester) async {
      when(() => api.get('card-1')).thenAnswer(
        (_) async => cardDetail(emiAvailable: true, emis: [cardEmiJson()]),
      );
      final GoRouter router = await pump(tester, '/cards/card-1');
      expect(find.text('Card EMIs'), findsOneWidget);
      await tapText(tester, 'Phone');
      expect(locationOf(router), '/loans/loan-9');
      verify(() => loans.get('loan-9')).called(greaterThanOrEqualTo(1));
    });

    testWidgets('Hindi at 200 % text with voided and late statements', (
      WidgetTester tester,
    ) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      when(() => api.get('card-1')).thenAnswer(
        (_) async => cardDetail(
          recorded: true,
          lastStatus: 'paid_late',
          paidAfterDue: '1725.00',
          voided: [voidedStatementJson()],
        ),
      );
      await pump(tester, '/cards/card-1', locale: const Locale('hi'));
      expect(find.text('रद्द किए गए स्टेटमेंट'), findsOneWidget);
      expect(find.text('देर से चुकाया'), findsWidgets);
      expect(tester.takeException(), isNull);
    });
  });
}

/// The transaction picker offers one purchase on the card, made on [date].
void stubPurchase(MockTransactionsApi transactions, String date) {
  when(
    () => transactions.list(
      any(),
      cursor: any(named: 'cursor'),
      limit: any(named: 'limit'),
    ),
  ).thenAnswer(
    (_) async => page(<TransactionDto>[
      transaction(
        merchant: 'Croma',
        amount: '60000.00',
        localDate: date,
        accountId: 'card-1',
        accountName: 'HDFC Regalia',
      ),
    ]),
  );
}

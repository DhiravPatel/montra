import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/loans/data/loans_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import 'loans_fixtures.dart';

/// Loans screens that change a loan: editing the terms, the lender's CSV
/// import, recording a rate change, a moratorium or a foreclosure (old vs
/// new before recording), and confirming or voiding an event. Success and
/// the coded failures (emi_below_interest, VERSION_CONFLICT, masked_only,
/// contains_secret, not found), with Hindi at 200 % where cheap.
void main() {
  late MockLoansApi api;
  late MockAccountsApi accounts;

  const ApiException conflict = ApiException(
    kind: ApiErrorKind.server,
    code: ErrorObjectCode.versionConflict,
    statusCode: 409,
  );

  ApiException rule(String code, [Map<String, String>? params]) => ApiException(
    kind: ApiErrorKind.server,
    code: ErrorObjectCode.domainRuleViolation,
    statusCode: 422,
    details: <Detail>[
      Detail(code: code, message: 'English text', params: params),
    ],
  );

  setUpAll(() {
    registerFinanceFallbacks();
    registerLoansFallbacks();
    registerFallbackValue(
      const LoanUpdate(
        version: 1,
        lenderLabel: 'x',
        loanType: LoanUpdateLoanType.home,
        principal: '1',
        annualRate: '1',
        startOn: '2026-01-01',
        emiDay: 5,
      ),
    );
    registerFallbackValue(const LoanLenderCsvInput(currency: 'INR', csv: 'x'));
    registerFallbackValue(
      const LoanLenderSchedule(version: 1, rows: <LoanLenderRowInput>[]),
    );
  });

  setUp(() {
    api = MockLoansApi();
    accounts = MockAccountsApi();
    when(() => api.get('loan-1')).thenAnswer((_) async => loanDetail());
    when(() => api.preview(any())).thenAnswer((_) async => preview());
    when(() => api.update(any(), any())).thenAnswer((_) async => loanDetail());
    when(() => api.whatIf(any(), any())).thenAnswer((_) async => comparison());
    when(() => api.createEvent(any(), any(), key: any(named: 'key')))
        .thenAnswer((_) async => loanDetail());
    when(() => api.confirmEvent(any(), any(), version: any(named: 'version')))
        .thenAnswer((_) async => loanDetail());
    when(
      () => api.voidEvent(
        any(),
        any(),
        version: any(named: 'version'),
        reason: any(named: 'reason'),
      ),
    ).thenAnswer((_) async => loanDetail());
    when(() => api.parseLenderCsv(any()))
        .thenAnswer((_) async => lenderCsvResult());
    when(() => api.replaceLenderSchedule(any(), any()))
        .thenAnswer((_) async => loanDetail());
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <AccountDto>[]);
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

  Future<void> tap(WidgetTester tester, Finder f) async {
    await tester.ensureVisible(f);
    await tester.pumpAndSettle();
    await tester.tap(f);
    await tester.pumpAndSettle();
  }

  Future<void> tapText(WidgetTester tester, String text) =>
      tap(tester, find.text(text).last);

  Future<void> enter(WidgetTester tester, String label, String text) async {
    final Finder f = find.widgetWithText(TextFormField, label).last;
    await tester.ensureVisible(f);
    await tester.enterText(f, text);
    await tester.pumpAndSettle();
  }

  Future<void> pickDay(WidgetTester tester, String label) async {
    await tap(tester, find.widgetWithText(InkWell, label).last);
    await tester.tap(find.text('15').last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('OK').last);
    await tester.pumpAndSettle();
  }

  group('edit loan', () {
    testWidgets('loads the stored terms and saves them with the version', (
      WidgetTester tester,
    ) async {
      final GoRouter router = await pump(tester, '/loans/loan-1/edit');
      expect(find.text('Change loan terms'), findsOneWidget);
      expect(find.text('HDFC home loan'), findsOneWidget);
      // The stored terms are previewed before anything is saved.
      await tester.pump(const Duration(milliseconds: 600));
      await tester.pumpAndSettle();
      verify(() => api.preview(any())).called(greaterThanOrEqualTo(1));
      expect(find.text('Schedule preview'), findsOneWidget);

      await enter(tester, 'Annual interest rate', '9');
      await tapText(tester, 'Save');
      final LoanUpdate sent =
          verify(() => api.update('loan-1', captureAny())).captured.single
              as LoanUpdate;
      expect(sent.version, 3);
      expect(sent.annualRate, '9');
      expect(sent.principal, '5000000.00');
      expect(sent.tenureMonths, 240);
      expect(sent.accountId, 'acc-loan');
      expect(sent.paidThrough, 0);
      verifyNever(() => api.create(any(), key: any(named: 'key')));
      expect(find.text('Loan saved.'), findsOneWidget);
      expect(locationOf(router), '/loans/loan-1');
    });

    testWidgets('a version conflict reloads the loan and says so', (
      WidgetTester tester,
    ) async {
      when(() => api.update(any(), any())).thenThrow(conflict);
      final GoRouter router = await pump(tester, '/loans/loan-1/edit');
      await tapText(tester, 'Save');
      verify(() => api.get('loan-1')).called(2);
      expect(
        find.text(
          'This was changed somewhere else, so we loaded the latest version. '
          'Review it and make your change again.',
        ),
        findsOneWidget,
      );
      expect(locationOf(router), '/loans/loan-1/edit');
    });

    testWidgets('masked_only and contains_secret show on their fields', (
      WidgetTester tester,
    ) async {
      when(() => api.update(any(), any())).thenThrow(
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.validationError,
          statusCode: 422,
          details: <Detail>[
            Detail(
              field: 'body.lender_ref',
              code: 'masked_only',
              message: 'English text',
            ),
            Detail(
              field: 'body.notes',
              code: 'contains_secret',
              message: 'English text',
            ),
          ],
        ),
      );
      await pump(tester, '/loans/loan-1/edit');
      await tapText(tester, 'Save');
      expect(
        find.text(
          'Keep only the last 4 letters or digits of the loan reference, '
          'never the full number.',
        ),
        findsOneWidget,
      );
      expect(
        find.text(
          'Remove card, account or loan numbers from the text. Montra does '
          'not store them.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('a loan that is not there (or not yours) is not found', (
      WidgetTester tester,
    ) async {
      when(() => api.get('loan-1')).thenThrow(
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.notFound,
          statusCode: 404,
        ),
      );
      when(() => api.list(status: any(named: 'status')))
          .thenAnswer((_) async => <Loan>[]);
      when(() => api.summary())
          .thenAnswer((_) async => loansSummary(active: 0));
      final GoRouter router = await pump(tester, '/loans/loan-1/edit');
      expect(find.text('Loan not found'), findsOneWidget);
      await tapText(tester, 'Back to loans');
      expect(locationOf(router), '/loans');
    });

    testWidgets('a closed loan keeps its terms (no form to send)', (
      WidgetTester tester,
    ) async {
      when(() => api.get('loan-1'))
          .thenAnswer((_) async => loanDetail(state: 'closed'));
      await pump(tester, '/loans/loan-1/edit');
      expect(find.text('This loan is closed'), findsOneWidget);
      expect(
        find.text(
          'This loan is closed. Void its foreclosure or restore a payment to change it.',
        ),
        findsOneWidget,
      );
      expect(find.byType(TextFormField), findsNothing);
    });

    testWidgets('Hindi at 200 % text', (WidgetTester tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await pump(tester, '/loans/loan-1/edit', locale: const Locale('hi'));
      expect(find.text('लोन की शर्तें बदलें'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });

  group('lender CSV import', () {
    const String csv =
        'No,Date,EMI,Interest,Principal\n'
        '1,05-02-2026,43391.16,35416.67,7974.49';

    testWidgets('reads the pasted table, shows each row, then saves it', (
      WidgetTester tester,
    ) async {
      final GoRouter router = await pump(
        tester,
        '/loans/loan-1/lender-schedule',
      );
      expect(find.text("Lender's schedule"), findsOneWidget);
      await tester.enterText(find.byType(TextField).first, csv);
      await tapText(tester, 'Read the table');
      final LoanLenderCsvInput parsed =
          verify(() => api.parseLenderCsv(captureAny())).captured.single
              as LoanLenderCsvInput;
      expect(parsed.currency, 'INR');
      expect(parsed.csv, csv);
      expect(find.text('2 rows read'), findsOneWidget);
      expect(find.text('1 line could not be read'), findsOneWidget);
      expect(find.text('Line 4: date not readable'), findsOneWidget);
      expect(find.textContaining('Due ₹43,391.16'), findsNWidgets(2));
      // Nothing is saved until the person says so.
      verifyNever(() => api.replaceLenderSchedule(any(), any()));

      await tapText(tester, 'Use these rows');
      final LoanLenderSchedule saved =
          verify(() => api.replaceLenderSchedule('loan-1', captureAny()))
                  .captured
                  .single
              as LoanLenderSchedule;
      expect(saved.version, 3);
      expect(saved.rows, hasLength(2));
      expect(saved.rows.first.number, 1);
      expect(saved.rows.first.dueOn, '2026-02-05');
      expect(saved.rows.first.installment, '43391.16');
      expect(saved.rows.first.interest, '35416.67');
      expect(saved.rows.first.principal, '7974.49');
      expect(find.text("The lender's schedule is in use."), findsOneWidget);
      expect(locationOf(router), '/loans/loan-1');
    });

    testWidgets('a table with no readable rows cannot be saved', (
      WidgetTester tester,
    ) async {
      when(() => api.parseLenderCsv(any()))
          .thenAnswer((_) async => lenderCsvResult(rows: 0));
      await pump(tester, '/loans/loan-1/lender-schedule');
      await tester.enterText(find.byType(TextField).first, 'nonsense');
      await tapText(tester, 'Read the table');
      expect(
        find.text('Nothing could be read. Check the columns and try again.'),
        findsOneWidget,
      );
      expect(find.text('Use these rows'), findsNothing);
    });

    testWidgets('a row that does not add up is named', (
      WidgetTester tester,
    ) async {
      when(() => api.replaceLenderSchedule(any(), any())).thenThrow(
        rule('lender_row_invalid', <String, String>{'installment': '2'}),
      );
      await pump(tester, '/loans/loan-1/lender-schedule');
      await tester.enterText(find.byType(TextField).first, csv);
      await tapText(tester, 'Read the table');
      await tapText(tester, 'Use these rows');
      expect(
        find.textContaining("Row #2 of the lender's table does not add up"),
        findsOneWidget,
      );
    });

    testWidgets('a version conflict reloads the loan and says so', (
      WidgetTester tester,
    ) async {
      when(() => api.replaceLenderSchedule(any(), any())).thenThrow(conflict);
      await pump(tester, '/loans/loan-1/lender-schedule');
      await tester.enterText(find.byType(TextField).first, csv);
      await tapText(tester, 'Read the table');
      await tapText(tester, 'Use these rows');
      verify(() => api.get('loan-1')).called(2);
      expect(
        find.textContaining('This was changed somewhere else'),
        findsOneWidget,
      );
    });
  });

  group('rate change', () {
    testWidgets('emi_below_interest offers changing the EMI instead', (
      WidgetTester tester,
    ) async {
      final List<LoanEventInputMode?> modes = <LoanEventInputMode?>[];
      when(() => api.whatIf(any(), any())).thenAnswer((Invocation i) async {
        final List<LoanEventInput> events =
            i.positionalArguments[1] as List<LoanEventInput>;
        modes.add(events.single.mode);
        if (events.single.mode == LoanEventInputMode.keepEmi) {
          throw rule('emi_below_interest');
        }
        return comparison();
      });
      await pump(tester, '/loans/loan-1/events/new?kind=rate_change');
      expect(find.text('Record: Rate change'), findsOneWidget);
      await enter(tester, 'New annual rate', '24');
      await enter(tester, 'From EMI number', '4');
      await tapText(tester, 'Preview the change');
      expect(
        find.text(
          'Keeping this EMI would never repay the loan: it does not cover '
          "the month's interest. Choose to change the EMI instead.",
        ),
        findsOneWidget,
      );
      expect(find.text('Record this change'), findsNothing);

      await tapText(tester, 'Change the EMI instead');
      expect(modes, <LoanEventInputMode?>[
        LoanEventInputMode.keepEmi,
        LoanEventInputMode.changeEmi,
      ]);
      expect(find.text('Now'), findsOneWidget);
      expect(find.text('With the change'), findsOneWidget);
      verifyNever(() => api.createEvent(any(), any(), key: any(named: 'key')));

      await tapText(tester, 'Record this change');
      final LoanEventCreate created =
          verify(
                () => api.createEvent(
                  'loan-1',
                  captureAny(),
                  key: any(named: 'key'),
                ),
              ).captured.single
              as LoanEventCreate;
      expect(created.kind, LoanEventCreateKind.rateChange);
      expect(created.mode, LoanEventCreateMode.changeEmi);
      expect(created.annualRate, '24');
      expect(created.fromInstallment, 4);
      expect(created.version, 3);
      expect(find.text('Change recorded.'), findsOneWidget);
    });

    testWidgets('a version conflict reloads and asks for a new preview', (
      WidgetTester tester,
    ) async {
      when(() => api.createEvent(any(), any(), key: any(named: 'key')))
          .thenThrow(conflict);
      await pump(tester, '/loans/loan-1/events/new?kind=rate_change');
      await enter(tester, 'New annual rate', '9');
      await enter(tester, 'From EMI number', '4');
      await tapText(tester, 'Preview the change');
      await tapText(tester, 'Record this change');
      verify(() => api.get('loan-1')).called(2);
      expect(
        find.textContaining('This was changed somewhere else'),
        findsOneWidget,
      );
      expect(find.text('Record this change'), findsNothing);
      expect(
        find.text(
          'Preview the change to see the old and new schedules before you '
          'record it.',
        ),
        findsOneWidget,
      );
    });
  });

  group('moratorium', () {
    testWidgets('sends interest paid (not capitalized) after the preview', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/loans/loan-1/events/new?kind=moratorium');
      await enter(tester, 'From EMI number', '4');
      await enter(tester, 'Months', '3');
      await tapText(tester, 'Pay the interest each month');
      await tapText(tester, 'Keep the end date, raise the EMI afterwards');
      await tapText(tester, 'Preview the change');
      final List<LoanEventInput> events =
          verify(() => api.whatIf('loan-1', captureAny())).captured.single
              as List<LoanEventInput>;
      expect(events.single.kind, LoanEventInputKind.moratorium);
      expect(events.single.interest, LoanEventInputInterest.pay);
      expect(events.single.months, 3);
      expect(events.single.fromInstallment, 4);
      expect(events.single.mode, LoanEventInputMode.keepEndDate);
      expect(find.text('Interest saved'), findsOneWidget);

      await tapText(tester, 'Record this change');
      final LoanEventCreate created =
          verify(
                () => api.createEvent(
                  'loan-1',
                  captureAny(),
                  key: any(named: 'key'),
                ),
              ).captured.single
              as LoanEventCreate;
      expect(created.kind, LoanEventCreateKind.moratorium);
      expect(created.interest, LoanEventCreateInterest.pay);
      expect(created.planned, isNull);
    });

    testWidgets('changing a field after the preview asks for a new one', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/loans/loan-1/events/new?kind=moratorium');
      await enter(tester, 'From EMI number', '4');
      await enter(tester, 'Months', '3');
      await tapText(tester, 'Preview the change');
      expect(find.text('Record this change'), findsOneWidget);
      await enter(tester, 'Months', '6');
      expect(find.text('Record this change'), findsNothing);
    });

    testWidgets('Hindi at 200 % text', (WidgetTester tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await pump(
        tester,
        '/loans/loan-1/events/new?kind=moratorium',
        locale: const Locale('hi'),
      );
      expect(find.text('दर्ज करें: मोरेटोरियम'), findsOneWidget);
      expect(find.text('हर महीने ब्याज चुकाएँ'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });

  group('foreclosure', () {
    testWidgets('previews old vs new, says it closes the loan, records it', (
      WidgetTester tester,
    ) async {
      final GoRouter router = await pump(
        tester,
        '/loans/loan-1/events/new?kind=foreclosure',
      );
      await pickDay(tester, 'Foreclosure date');
      await enter(tester, 'Foreclosure charge (optional)', '5000');
      await tapText(tester, 'Preview the change');
      final List<LoanEventInput> events =
          verify(() => api.whatIf('loan-1', captureAny())).captured.single
              as List<LoanEventInput>;
      expect(events.single.kind, LoanEventInputKind.foreclosure);
      expect(events.single.amount, '5000.00');
      expect(events.single.onValue, isNotNull);
      expect(find.text('Now'), findsOneWidget);
      expect(
        find.text(
          'Recording a foreclosure closes the loan. You can void it later to '
          'reopen the loan.',
        ),
        findsOneWidget,
      );
      await tapText(tester, 'Record this change');
      final LoanEventCreate created =
          verify(
                () => api.createEvent(
                  'loan-1',
                  captureAny(),
                  key: any(named: 'key'),
                ),
              ).captured.single
              as LoanEventCreate;
      expect(created.kind, LoanEventCreateKind.foreclosure);
      expect(created.amount, '5000.00');
      expect(locationOf(router), '/loans/loan-1');
    });

    testWidgets('a closed loan cannot take another change', (
      WidgetTester tester,
    ) async {
      when(() => api.get('loan-1'))
          .thenAnswer((_) async => loanDetail(state: 'closed'));
      await pump(tester, '/loans/loan-1/events/new?kind=foreclosure');
      expect(find.text('This loan is closed'), findsOneWidget);
      expect(find.text('Preview the change'), findsNothing);
    });
  });

  group('confirm and void an event', () {
    final List<Object?> events = <Object?>[
      eventJson(id: 'ev-1', kind: 'prepayment', status: 'planned'),
      eventJson(id: 'ev-2', kind: 'rate_change', status: 'recorded'),
    ];

    testWidgets('confirms a planned prepayment with the version', (
      WidgetTester tester,
    ) async {
      when(() => api.get('loan-1'))
          .thenAnswer((_) async => loanDetail(events: events));
      await pump(tester, '/loans/loan-1');
      expect(find.text('Changes to this loan'), findsOneWidget);
      expect(find.text('Planned'), findsOneWidget);
      // Only the planned prepayment can be confirmed.
      expect(find.text('I made this payment'), findsOneWidget);
      await tapText(tester, 'I made this payment');
      verify(() => api.confirmEvent('loan-1', 'ev-1', version: 3)).called(1);
      expect(find.text('Prepayment confirmed.'), findsOneWidget);
    });

    testWidgets('voids an event with a reason (kept as history)', (
      WidgetTester tester,
    ) async {
      when(() => api.get('loan-1'))
          .thenAnswer((_) async => loanDetail(events: events));
      await pump(tester, '/loans/loan-1');
      await tap(tester, find.widgetWithText(TextButton, 'Void').last);
      expect(find.text('Void this change?'), findsOneWidget);
      await tester.enterText(
        find.widgetWithText(TextField, 'Reason (optional)'),
        'Entered twice',
      );
      await tap(tester, find.widgetWithText(FilledButton, 'Void'));
      verify(
        () =>
            api.voidEvent('loan-1', any(), version: 3, reason: 'Entered twice'),
      ).called(1);
      expect(
        find.text('Change voided. It stays in the history.'),
        findsOneWidget,
      );
    });

    testWidgets('a cancelled void sends nothing', (WidgetTester tester) async {
      when(() => api.get('loan-1'))
          .thenAnswer((_) async => loanDetail(events: events));
      await pump(tester, '/loans/loan-1');
      await tap(tester, find.widgetWithText(TextButton, 'Void').first);
      await tapText(tester, 'Cancel');
      verifyNever(
        () => api.voidEvent(
          any(),
          any(),
          version: any(named: 'version'),
          reason: any(named: 'reason'),
        ),
      );
    });

    testWidgets('an event already voided elsewhere is told in words', (
      WidgetTester tester,
    ) async {
      when(() => api.get('loan-1'))
          .thenAnswer((_) async => loanDetail(events: events));
      when(
        () => api.voidEvent(
          any(),
          any(),
          version: any(named: 'version'),
          reason: any(named: 'reason'),
        ),
      ).thenThrow(rule('event_already_voided'));
      await pump(tester, '/loans/loan-1');
      await tap(tester, find.widgetWithText(TextButton, 'Void').first);
      await tap(tester, find.widgetWithText(FilledButton, 'Void'));
      expect(find.text('This change was already voided.'), findsOneWidget);
    });

    testWidgets('a version conflict on confirm reloads the loan', (
      WidgetTester tester,
    ) async {
      when(() => api.get('loan-1'))
          .thenAnswer((_) async => loanDetail(events: events));
      when(() => api.confirmEvent(any(), any(), version: any(named: 'version')))
          .thenThrow(conflict);
      await pump(tester, '/loans/loan-1');
      await tapText(tester, 'I made this payment');
      verify(() => api.get('loan-1')).called(2);
      expect(
        find.textContaining('This was changed somewhere else'),
        findsOneWidget,
      );
    });

    testWidgets('Hindi', (WidgetTester tester) async {
      when(() => api.get('loan-1'))
          .thenAnswer((_) async => loanDetail(events: events));
      await pump(tester, '/loans/loan-1', locale: const Locale('hi'));
      expect(find.text('मैंने यह भुगतान किया'), findsOneWidget);
      expect(find.text('रद्द करें'), findsWidgets);
    });
  });
}

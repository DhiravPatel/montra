import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';

import '../../helpers/cash_drawer_fakes.dart';

void main() {
  late MockCashDrawerApi api;
  late MockCashAccountsApi accounts;
  late MockCashLabelsApi labels;

  setUpAll(registerCashDrawerFallbacks);

  setUp(() {
    api = MockCashDrawerApi();
    accounts = MockCashAccountsApi();
    labels = MockCashLabelsApi();
    when(() => api.drawer('cash-1')).thenAnswer((_) async => cashDrawer());
    when(() => api.board('cash-1')).thenAnswer((_) async => cashBoard());
    when(
      () => api.envelopeTransactions('cash-1', limit: any(named: 'limit')),
    ).thenAnswer((_) async => <CashEnvelopeTransactionDto>[cashEnvelopeTx()]);
    when(
      () => api.counts(
        'cash-1',
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => CursorPage<CashCountDto>(<CashCountDto>[
        cashCount(status: 'left', changedSince: true, changedBy: '-50.00'),
        cashCount(
          id: 'count-0',
          status: 'matched',
          total: '1000.00',
          difference: '0.00',
          countedAt: '2026-11-01T10:00:00Z',
        ),
      ], null),
    );
    when(
      () => api.leak(
        accountId: any(named: 'accountId'),
        months: any(named: 'months'),
      ),
    ).thenAnswer((_) async => cashLeak());
    when(
      () =>
          labels.listCategories(includeArchived: any(named: 'includeArchived')),
    ).thenAnswer((_) async => <CategoryDto>[]);
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer(
          (_) async => <AccountDto>[
            cashTestAccount(),
            cashTestAccount(id: 'cash-1', name: 'Wallet', type: 'cash'),
            cashTestAccount(id: 'usd-1', name: 'US card', currency: 'USD'),
          ],
        );
  });

  List<Override> overrides() => <Override>[
    cashDrawerApiProvider.overrideWithValue(api),
    accountsApiProvider.overrideWithValue(accounts),
    labelsApiProvider.overrideWithValue(labels),
  ];

  Future<GoRouter> pump(
    WidgetTester tester, [
    String location = '/accounts/cash-1/cash',
  ]) async {
    // A tall phone, so sheets show their whole form.
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = cashDrawerApp(
      location,
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  Future<void> scrollTo(WidgetTester tester, Finder finder) async {
    await tester.scrollUntilVisible(
      finder,
      300,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
  }

  group('drawer states', () {
    testWidgets('shows the summary, envelopes, history, leak and reminder', (
      WidgetTester tester,
    ) async {
      await pump(tester);
      expect(find.text('Cash Drawer: Wallet'), findsOneWidget);
      expect(find.text('Tracked balance'), findsOneWidget);
      expect(find.text('₹1,000.00'), findsWidgets);
      expect(find.text('Last counted'), findsOneWidget);
      expect(find.text('Count cash'), findsOneWidget);
      expect(find.text('Withdrew from ATM'), findsOneWidget);
      expect(find.text('Deposited cash'), findsOneWidget);

      await scrollTo(tester, find.text('Rent'));
      expect(find.text('Groceries'), findsWidgets);
      expect(find.text('Pays Groceries expenses'), findsOneWidget);
      expect(find.text('Monthly target: ₹5,000.00'), findsOneWidget);
      await scrollTo(tester, find.text('Unassigned'));
      expect(
        find.text('Envelopes and Unassigned add up to ₹1,000.00'),
        findsOneWidget,
      );

      await scrollTo(tester, find.text('Chai and snacks'));
      expect(find.textContaining('Paid from Unassigned'), findsOneWidget);

      await scrollTo(
        tester,
        find.textContaining('Balance changed since this count'),
      );
      expect(
        find.text(
          'Balance changed since this count (back-dated entries). '
          'Changed by -₹50.00',
        ),
        findsOneWidget,
      );
      expect(find.text('Left as it is'), findsOneWidget);
      expect(find.text('Matched'), findsOneWidget);

      await scrollTo(tester, find.textContaining('unexplained in the last'));
      expect(
        find.text(
          '₹340.00 unexplained in the last six months: 4.3% of cash spending.',
        ),
        findsOneWidget,
      );
      await scrollTo(tester, find.text('Remind me'));
      expect(find.text('Never'), findsWidgets);
    });

    testWidgets('the drawer meets the tap target, label and contrast '
        'guidelines', (WidgetTester tester) async {
      final SemanticsHandle semantics = tester.ensureSemantics();
      await pump(tester);
      await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
      await expectLater(tester, meetsGuideline(iOSTapTargetGuideline));
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
      await expectLater(tester, meetsGuideline(textContrastGuideline));
      await scrollTo(tester, find.byTooltip('More for Rent'));
      await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
      semantics.dispose();
    });

    testWidgets('an account that is not the user\'s answers not found', (
      WidgetTester tester,
    ) async {
      when(() => api.drawer('nope'))
          .thenThrow(cashError(ErrorObjectCode.notFound, status: 404));
      final GoRouter router = await pump(tester, '/accounts/nope/cash');
      expect(find.text('Account not found'), findsOneWidget);
      await tester.tap(find.text('All accounts'));
      await tester.pumpAndSettle();
      expect(cashLocationOf(router), '/accounts');
    });

    testWidgets('a non-cash account explains that the drawer is for cash', (
      WidgetTester tester,
    ) async {
      when(() => api.drawer('bank-1')).thenThrow(
        cashError(
          ErrorObjectCode.domainRuleViolation,
          detail: 'not_cash_account',
        ),
      );
      final GoRouter router = await pump(tester, '/accounts/bank-1/cash');
      expect(find.text('Cash Drawer is for cash accounts'), findsOneWidget);
      await tester.tap(find.text('Back to the account'));
      await tester.pumpAndSettle();
      expect(cashLocationOf(router), '/accounts/bank-1');
    });

    testWidgets('a failure offers a retry that loads the drawer', (
      WidgetTester tester,
    ) async {
      int calls = 0;
      when(() => api.drawer('cash-1')).thenAnswer((_) async {
        calls++;
        if (calls == 1) {
          throw cashError(ErrorObjectCode.internalError, status: 500);
        }
        return cashDrawer();
      });
      await pump(tester);
      expect(find.text('Try again'), findsOneWidget);
      await tester.tap(find.text('Try again'));
      await tester.pumpAndSettle();
      expect(find.text('Cash Drawer: Wallet'), findsOneWidget);
    });

    testWidgets('an archived drawer is read-only', (WidgetTester tester) async {
      when(() => api.drawer('cash-1'))
          .thenAnswer((_) async => cashDrawer(status: 'archived'));
      await pump(tester);
      expect(find.text('This account is archived or closed'), findsOneWidget);
      expect(find.text('Count cash'), findsNothing);
      expect(find.text('Withdrew from ATM'), findsNothing);
      await scrollTo(tester, find.text('Unassigned'));
      expect(find.text('Add envelope'), findsNothing);
      expect(find.byTooltip('More for Rent'), findsNothing);
    });

    testWidgets('no envelopes and no counts show their empty states', (
      WidgetTester tester,
    ) async {
      when(() => api.board('cash-1')).thenAnswer(
        (_) async => cashBoard(
          unassigned: '1000.00',
          envelopes: <Map<String, Object?>>[],
        ),
      );
      when(
        () => api.counts(
          'cash-1',
          cursor: any(named: 'cursor'),
          limit: any(named: 'limit'),
        ),
      ).thenAnswer(
        (_) async => const CursorPage<CashCountDto>(<CashCountDto>[], null),
      );
      when(
        () => api.leak(
          accountId: any(named: 'accountId'),
          months: any(named: 'months'),
        ),
      ).thenAnswer((_) async => cashLeak(empty: true));
      await pump(tester);
      await scrollTo(tester, find.textContaining('No envelopes yet'));
      // Without envelopes there is nothing to reassign.
      expect(find.text('Recent cash transactions'), findsNothing);
      expect(find.text('Fill envelopes'), findsNothing);
      await scrollTo(tester, find.text('No counts yet.'));
      await scrollTo(
        tester,
        find.text('No unexplained cash in the last six months.'),
      );
    });

    testWidgets('Count cash opens the count screen', (
      WidgetTester tester,
    ) async {
      when(() => api.denominations('INR'))
          .thenAnswer((_) async => cashDenominations());
      final GoRouter router = await pump(tester);
      await tester.tap(find.text('Count cash'));
      await tester.pumpAndSettle();
      expect(cashLocationOf(router), '/accounts/cash-1/cash/count');
      expect(find.text('Count Wallet'), findsWidgets);
    });

    testWidgets('the reminder frequency is saved with the settings version', (
      WidgetTester tester,
    ) async {
      when(() => api.updateSettings('cash-1', any()))
          .thenAnswer((_) async => cashDrawer(reminder: 'weekly'));
      await pump(tester);
      await scrollTo(tester, find.text('Remind me'));
      await tester.tap(find.text('Remind me'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Every week'));
      await tester.pumpAndSettle();
      final CashDrawerSettingsPatch patch =
          verify(() => api.updateSettings('cash-1', captureAny()))
                  .captured
                  .single
              as CashDrawerSettingsPatch;
      expect(patch.toJson(), <String, Object?>{
        'reminder_frequency': 'weekly',
        'version': 3,
      });
      expect(find.text('Reminder saved.'), findsOneWidget);
    });
  });

  group('envelope board', () {
    testWidgets('fill envelopes keeps the split exact and refuses more '
        'than the balance', (WidgetTester tester) async {
      when(() => api.split('cash-1', any(), key: any(named: 'key')))
          .thenAnswer((_) async => cashBoard());
      await pump(tester);
      await scrollTo(tester, find.text('Fill envelopes'));
      await tester.tap(find.text('Fill envelopes'));
      await tester.pumpAndSettle();
      expect(find.text('Balance to split: ₹1,000.00'), findsOneWidget);
      expect(find.text('Unassigned after this: ₹400.00'), findsOneWidget);

      final Finder rent = find.byKey(const ValueKey<String>('split-env-rent'));
      await tester.enterText(rent, '950');
      await tester.pump();
      expect(find.text('Unassigned after this: -₹50.00'), findsOneWidget);
      expect(
        find.text(
          'The envelopes hold more than the balance. Lower one of them.',
        ),
        findsOneWidget,
      );
      await tester.ensureVisible(find.text('Save split'));
      await tester.tap(find.text('Save split'));
      await tester.pump();
      verifyNever(() => api.split(any(), any(), key: any(named: 'key')));

      await tester.enterText(rent, '600.5');
      await tester.pump();
      expect(find.text('Unassigned after this: ₹299.50'), findsOneWidget);
      await tester.ensureVisible(find.text('Save split'));
      await tester.tap(find.text('Save split'));
      await tester.pumpAndSettle();
      final List<Object?> captured = verify(
        () => api.split('cash-1', captureAny(), key: captureAny(named: 'key')),
      ).captured;
      expect((captured.first! as CashSplitInput).toJson(), <String, Object?>{
        'balance': '1000.00',
        'envelopes': <Object?>[
          <String, Object?>{'amount': '600.50', 'envelope_id': 'env-rent'},
          <String, Object?>{'amount': '100.00', 'envelope_id': 'env-food'},
        ],
        'unassigned': '299.50',
      });
      expect(captured.last, isA<String>());
      expect(find.text('Envelopes filled.'), findsOneWidget);
    });

    testWidgets('a cash expense that would go below zero offers to take the '
        'shortfall from another envelope', (WidgetTester tester) async {
      final List<CashExpenseInput> sent = <CashExpenseInput>[];
      when(() => api.expense('cash-1', any(), key: any(named: 'key')))
          .thenAnswer((Invocation i) async {
            final CashExpenseInput input =
                i.positionalArguments[1] as CashExpenseInput;
            sent.add(input);
            if (input.cover == null && input.allowNegative != true) {
              throw cashError(
                ErrorObjectCode.domainRuleViolation,
                detail: 'envelope_would_go_negative',
                params: <String, String>{
                  'available': '100.00',
                  'shortfall': '20.00',
                },
              );
            }
            return cashSpend(balance: '0.00');
          });
      await pump(tester);
      await scrollTo(tester, find.text('Add cash expense'));
      await tester.tap(find.text('Add cash expense'));
      await tester.pumpAndSettle();
      await tester.enterText(find.widgetWithText(TextField, 'Amount'), '120');
      await tester.tap(find.text('Default: Unassigned'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Groceries').last);
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text('Save expense'));
      await tester.tap(find.text('Save expense'));
      await tester.pumpAndSettle();

      expect(find.text('This envelope would go below zero'), findsOneWidget);
      expect(find.text('It holds ₹100.00; ₹20.00 is missing.'), findsOneWidget);
      expect(find.text('Take the missing amount from'), findsOneWidget);
      await tester.ensureVisible(find.text('Take it and save'));
      await tester.tap(find.text('Take it and save'));
      await tester.pumpAndSettle();

      expect(sent, hasLength(2));
      expect(sent.last.toJson(), <String, Object?>{
        'amount': '120.00',
        'cover': <String, Object?>{'mode': 'unassigned'},
        'envelope': <String, Object?>{
          'envelope_id': 'env-food',
          'mode': 'envelope',
        },
        'local_date': LocalDates.format(LocalDates.today()),
      });
      expect(find.text('Saved. Groceries now holds ₹0.00.'), findsOneWidget);
    });

    testWidgets('the warning can also let the envelope go below zero', (
      WidgetTester tester,
    ) async {
      final List<CashExpenseInput> sent = <CashExpenseInput>[];
      when(
        () => api.expense('cash-1', any(), key: any(named: 'key')),
      ).thenAnswer((Invocation i) async {
        final CashExpenseInput input =
            i.positionalArguments[1] as CashExpenseInput;
        sent.add(input);
        if (input.allowNegative != true) {
          throw cashError(
            ErrorObjectCode.domainRuleViolation,
            detail: 'envelope_would_go_negative',
            params: <String, String>{'available': '0.00', 'shortfall': '60.00'},
          );
        }
        return cashSpend(name: null, balance: '-60.00');
      });
      await pump(tester);
      await scrollTo(tester, find.text('Add cash expense'));
      await tester.tap(find.text('Add cash expense'));
      await tester.pumpAndSettle();
      await tester.enterText(find.widgetWithText(TextField, 'Amount'), '60');
      await tester.ensureVisible(find.text('Save expense'));
      await tester.tap(find.text('Save expense'));
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text('Save anyway (below zero)'));
      await tester.tap(find.text('Save anyway (below zero)'));
      await tester.pumpAndSettle();
      expect(sent.last.allowNegative, isTrue);
      expect(sent.last.cover, isNull);
      expect(sent.last.envelope?.mode, CashEnvelopeChoiceMode.defaultValue);
      expect(find.text('Saved. Unassigned now holds -₹60.00.'), findsOneWidget);
    });

    testWidgets('an envelope is archived with its version after confirming', (
      WidgetTester tester,
    ) async {
      when(
        () => api.archiveEnvelope('env-rent', version: any(named: 'version')),
      ).thenAnswer((_) async => cashBoard());
      await pump(tester);
      await scrollTo(tester, find.byTooltip('More for Rent'));
      await tester.tap(find.byTooltip('More for Rent'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Archive Rent'));
      await tester.pumpAndSettle();
      expect(find.text('Archive Rent?'), findsOneWidget);
      await tester.tap(find.widgetWithText(FilledButton, 'Archive'));
      await tester.pumpAndSettle();
      verify(() => api.archiveEnvelope('env-rent', version: 2)).called(1);
      expect(find.text('Envelope archived.'), findsOneWidget);
    });

    testWidgets('a new envelope needs a name and sends its fields', (
      WidgetTester tester,
    ) async {
      when(() => api.createEnvelope('cash-1', any(), key: any(named: 'key')))
          .thenAnswer((_) async => cashEnvelope());
      await pump(tester);
      await scrollTo(tester, find.text('Add envelope'));
      await tester.tap(find.text('Add envelope'));
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text('Save envelope'));
      await tester.tap(find.text('Save envelope'));
      await tester.pumpAndSettle();
      expect(find.text('Enter a name.'), findsOneWidget);
      await tester.enterText(find.widgetWithText(TextField, 'Name'), 'School');
      await tester.enterText(
        find.widgetWithText(TextField, 'Monthly target'),
        '1500',
      );
      FocusManager.instance.primaryFocus?.unfocus();
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text('Save envelope'));
      await tester.pumpAndSettle();

      await tester.tap(find.text('Save envelope'));
      await tester.pumpAndSettle();
      final CashEnvelopeInput input =
          verify(
                () => api.createEnvelope(
                  'cash-1',
                  captureAny(),
                  key: any(named: 'key'),
                ),
              ).captured.single
              as CashEnvelopeInput;
      expect(input.toJson(), <String, Object?>{
        'color': '#C62828',
        'monthly_target': '1500.00',
        'name': 'School',
        'reset_leftover': 'keep',
        'reset_monthly': false,
      });
      expect(find.text('Envelope saved.'), findsOneWidget);
    });

    testWidgets('a cash transaction can move to another envelope', (
      WidgetTester tester,
    ) async {
      when(() => api.assignEnvelope('tx-1', any()))
          .thenAnswer((_) async => cashSpend());
      await pump(tester);
      await scrollTo(tester, find.text('Chai and snacks'));
      await tester.tap(find.text('Chai and snacks'));
      await tester.pumpAndSettle();
      expect(find.text('Envelope for Chai and snacks'), findsOneWidget);
      await tester.tap(find.text('Rent').last);
      await tester.pumpAndSettle();
      final CashEnvelopeAssignInput input =
          verify(() => api.assignEnvelope('tx-1', captureAny())).captured.single
              as CashEnvelopeAssignInput;
      expect(input.toJson(), <String, Object?>{
        'envelope': <String, Object?>{
          'envelope_id': 'env-rent',
          'mode': 'envelope',
        },
      });
      expect(find.text('Envelope changed.'), findsOneWidget);
    });
  });

  testWidgets('an ATM withdrawal is a transfer from a same-currency bank '
      'account with an optional fee', (WidgetTester tester) async {
    when(() => api.withdraw('cash-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async => cashTransfer());
    await pump(tester);
    await tester.tap(find.text('Withdrew from ATM'));
    await tester.pumpAndSettle();
    expect(find.text('Withdrew from an ATM'), findsOneWidget);
    await tester.ensureVisible(find.text('Save withdrawal'));
    await tester.tap(find.text('Save withdrawal'));
    await tester.pumpAndSettle();
    expect(find.text('Choose an account.'), findsOneWidget);
    verifyNever(() => api.withdraw(any(), any(), key: any(named: 'key')));

    await tester.tap(find.text('Choose an account'));
    await tester.pumpAndSettle();
    // Cash accounts and other currencies are not offered.
    expect(find.text('US card'), findsNothing);
    expect(find.text('Wallet'), findsNothing);
    await tester.tap(find.text('HDFC Savings'));
    await tester.pumpAndSettle();
    await tester.enterText(find.widgetWithText(TextField, 'Amount'), '2000');
    await tester.enterText(find.widgetWithText(TextField, 'ATM fee'), '21');
    await tester.ensureVisible(find.text('Save withdrawal'));
    await tester.tap(find.text('Save withdrawal'));
    await tester.pumpAndSettle();
    final CashWithdrawalInput input =
        verify(
              () =>
                  api.withdraw('cash-1', captureAny(), key: any(named: 'key')),
            ).captured.single
            as CashWithdrawalInput;
    expect(input.toJson(), <String, Object?>{
      'amount': '2000.00',
      'bank_account_id': 'bank-1',
      'fee': '21.00',
      'local_date': LocalDates.format(LocalDates.today()),
    });
    // The drawer has envelopes: the new cash can go into them.
    expect(
      find.text('Withdrawal saved. Put the new cash into envelopes?'),
      findsOneWidget,
    );
    await tester.tap(find.text('Fill envelopes').last);
    await tester.pumpAndSettle();
    expect(find.text('Fill envelopes'), findsWidgets);
    expect(
      find.byKey(const ValueKey<String>('split-env-rent')),
      findsOneWidget,
    );
  });
}

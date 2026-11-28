import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';

import '../../helpers/cash_drawer_fakes.dart';

/// One past count: its lines, figures, status, resolution and recorded
/// transactions, the "balance changed since" note, resolving an open count
/// right there, and the not-found states.
void main() {
  late MockCashDrawerApi api;
  late MockCashLabelsApi labels;
  late MockCashAccountsApi accounts;

  setUpAll(registerCashDrawerFallbacks);

  setUp(() {
    api = MockCashDrawerApi();
    labels = MockCashLabelsApi();
    accounts = MockCashAccountsApi();
    when(
      () =>
          labels.listCategories(includeArchived: any(named: 'includeArchived')),
    ).thenAnswer((_) async => <CategoryDto>[]);
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, (_) async => null);
  });

  List<Override> overrides() => <Override>[
    cashDrawerApiProvider.overrideWithValue(api),
    labelsApiProvider.overrideWithValue(labels),
    accountsApiProvider.overrideWithValue(accounts),
  ];

  Future<GoRouter> pump(
    WidgetTester tester, [
    String location = '/accounts/cash-1/cash/counts/count-1',
  ]) async {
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
    FocusManager.instance.primaryFocus?.unfocus();
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
      finder,
      300,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
  }

  test('the count location and its deep link', () {
    expect(
      AppRoutes.cashCountDetail('cash-1', 'count 1'),
      '/accounts/cash-1/cash/counts/count%201',
    );
    expect(
      appRouteForDeepLink('/accounts/cash-1/cash/counts/count-1'),
      '/accounts/cash-1/cash/counts/count-1',
    );
    // Without a count it is the drawer.
    expect(
      appRouteForDeepLink('/accounts/cash-1/cash/counts'),
      '/accounts/cash-1/cash',
    );
  });

  testWidgets('a resolved count shows its lines, figures, resolution and '
      'recorded transactions, and that the balance changed since', (
    WidgetTester tester,
  ) async {
    when(() => api.getCount('count-1')).thenAnswer(
      (_) async => cashCount(
        status: 'resolved',
        resolution: 'forgotten_items_and_unexplained',
        total: '1200.00',
        expected: '1000.00',
        difference: '200.00',
        changedSince: true,
        changedBy: '-50.00',
        note: 'Before the trip',
        lines: <Map<String, Object?>>[
          cashCountLineJson('note', '500.00', 2, '1000.00'),
          cashCountLineJson('coin', '20.00', 10, '200.00'),
        ],
        transactions: <Map<String, Object?>>[
          cashCountTxJson(
            id: 'tx-atm',
            type: 'transfer',
            amount: '150.00',
            transferId: 'tr-9',
          ),
          cashCountTxJson(
            id: 'tx-adj',
            type: 'adjustment',
            role: 'unexplained',
            amount: '50.00',
          ),
        ],
      ),
    );
    await pump(tester);
    final SemanticsHandle semantics = tester.ensureSemantics();
    expect(find.text('Cash count'), findsOneWidget);
    expect(
      find.text(
        'Balance changed since this count (back-dated entries). '
        'Changed by -₹50.00',
      ),
      findsOneWidget,
    );
    expect(find.text('Resolved'), findsOneWidget);
    expect(
      find.text('Forgotten items, and the rest as unexplained'),
      findsOneWidget,
    );
    expect(find.text('Before the trip'), findsOneWidget);
    expect(find.text('₹1,200.00'), findsOneWidget);
    expect(find.text('₹200.00'), findsWidgets);
    // No resolve panel for a resolved count.
    expect(find.text('Resolve the difference'), findsNothing);

    await scrollTo(tester, find.text('₹500.00 note × 2'));
    expect(find.text('₹1,000.00'), findsWidgets);
    expect(find.text('₹20.00 coin × 10'), findsOneWidget);
    await scrollTo(
      tester,
      find.text('ATM withdrawal (transfer from a bank account)'),
    );
    expect(find.text('Unexplained cash'), findsOneWidget);
    await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
    semantics.dispose();
  });

  testWidgets('a recorded transaction shows the person\'s own note, never '
      'the server\'s English text', (WidgetTester tester) async {
    when(() => api.getCount('count-1')).thenAnswer(
      (_) async => cashCount(
        status: 'resolved',
        resolution: 'forgotten_items_and_unexplained',
        total: '1200.00',
        expected: '1000.00',
        difference: '200.00',
        transactions: <Map<String, Object?>>[
          // Recorded now: a code, and a description only when typed.
          cashCountTxJson(
            id: 'tx-atm',
            type: 'transfer',
            amount: '150.00',
            transferId: 'tr-9',
            descriptionCode: 'atm_withdrawal',
            description: 'SBI ATM',
          ),
          // Recorded before description codes: English default text.
          cashCountTxJson(
            id: 'tx-adj',
            type: 'adjustment',
            role: 'unexplained',
            amount: '50.00',
            description: 'Unexplained cash difference',
          ),
        ],
      ),
    );
    await pump(tester);
    await scrollTo(tester, find.text('Unexplained cash'));
    expect(find.textContaining('SBI ATM'), findsOneWidget);
    expect(find.textContaining('Unexplained cash difference'), findsNothing);
  });

  testWidgets('an open count is resolved right there with a forgotten ATM '
      'withdrawal', (WidgetTester tester) async {
    when(() => api.getCount('count-1')).thenAnswer(
      (_) async => cashCount(
        total: '1200.00',
        expected: '1000.00',
        difference: '200.00',
      ),
    );
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer(
          (_) async => <AccountDto>[
            cashTestAccount(),
            cashTestAccount(id: 'cash-1', name: 'Wallet', type: 'cash'),
          ],
        );
    when(() => api.resolve('count-1', any(), key: any(named: 'key')))
        .thenAnswer(
          (_) async => cashCount(
            status: 'resolved',
            resolution: 'forgotten_items',
            version: 2,
            total: '1200.00',
            expected: '1000.00',
            difference: '200.00',
            transactions: <Map<String, Object?>>[
              cashCountTxJson(
                id: 'tx-atm',
                type: 'transfer',
                amount: '200.00',
                transferId: 'tr-1',
              ),
            ],
          ),
        );
    await pump(tester);
    expect(find.text('Resolve the difference'), findsOneWidget);
    await scrollTo(tester, find.text('Add forgotten income'));
    await tester.tap(find.text('Add forgotten income'));
    await tester.pumpAndSettle();
    await scrollTo(tester, find.text('ATM withdrawal'));
    await tester.tap(find.text('ATM withdrawal'));
    await tester.pumpAndSettle();
    await scrollTo(tester, find.text('Choose an account'));
    await tester.tap(find.text('Choose an account'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('HDFC Savings'));
    await tester.pumpAndSettle();
    await tester.enterText(find.widgetWithText(TextField, 'Amount'), '200');
    await tester.pumpAndSettle();
    await scrollTo(tester, find.text('Save'));
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    final CashResolveInput input =
        verify(
              () =>
                  api.resolve('count-1', captureAny(), key: any(named: 'key')),
            ).captured.single
            as CashResolveInput;
    expect(input.toJson(), <String, Object?>{
      'items': <Object?>[
        <String, Object?>{
          'amount': '200.00',
          'bank_account_id': 'bank-1',
          'local_date': '2026-11-15',
          'type': 'atm_withdrawal',
        },
      ],
      'remainder': 'leave',
      'version': 1,
    });
    // The answer is shown straight away: resolved, with the transfer row.
    expect(find.text('Forgotten items recorded'), findsOneWidget);
    await scrollTo(
      tester,
      find.text('ATM withdrawal (transfer from a bank account)'),
    );
  });

  testWidgets('a count that does not exist answers not found', (
    WidgetTester tester,
  ) async {
    when(() => api.getCount('count-1'))
        .thenThrow(cashError(ErrorObjectCode.notFound, status: 404));
    final GoRouter router = await pump(tester);
    expect(find.text('Count not found'), findsOneWidget);
    await tester.tap(find.text('Back to the drawer'));
    await tester.pumpAndSettle();
    expect(cashLocationOf(router), '/accounts/cash-1/cash');
  });

  testWidgets('a count of another account answers not found', (
    WidgetTester tester,
  ) async {
    when(() => api.getCount('count-1'))
        .thenAnswer((_) async => cashCount(accountId: 'cash-2'));
    await pump(tester);
    expect(find.text('Count not found'), findsOneWidget);
    expect(find.text('Resolve the difference'), findsNothing);
  });

  testWidgets('a failure offers a retry that loads the count', (
    WidgetTester tester,
  ) async {
    int calls = 0;
    when(() => api.getCount('count-1')).thenAnswer((_) async {
      calls++;
      if (calls == 1) {
        throw cashError(ErrorObjectCode.internalError, status: 500);
      }
      return cashCount(status: 'left', resolution: 'left');
    });
    await pump(tester);
    expect(find.text('Try again'), findsOneWidget);
    await tester.tap(find.text('Try again'));
    await tester.pumpAndSettle();
    expect(find.text('The difference was left open'), findsOneWidget);
  });

  testWidgets('history rows open their count', (WidgetTester tester) async {
    when(() => api.drawer('cash-1')).thenAnswer((_) async => cashDrawer());
    when(() => api.board('cash-1')).thenAnswer((_) async => cashBoard());
    when(() => api.envelopeTransactions('cash-1', limit: any(named: 'limit')))
        .thenAnswer((_) async => <CashEnvelopeTransactionDto>[]);
    when(
      () => api.counts(
        'cash-1',
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => CursorPage<CashCountDto>(<CashCountDto>[
        cashCount(status: 'left', resolution: 'left'),
      ], null),
    );
    when(
      () => api.leak(
        accountId: any(named: 'accountId'),
        months: any(named: 'months'),
      ),
    ).thenAnswer((_) async => cashLeak());
    when(() => api.getCount('count-1'))
        .thenAnswer((_) async => cashCount(status: 'left', resolution: 'left'));
    final GoRouter router = await pump(tester, '/accounts/cash-1/cash');
    final Finder row = find.byKey(const ValueKey<String>('count-count-1'));
    await scrollTo(tester, row);
    final SemanticsHandle semantics = tester.ensureSemantics();
    expect(
      tester.getSemantics(row),
      isSemantics(
        isButton: true,
        hasTapAction: true,
        onTapHint: 'open this count',
      ),
    );
    semantics.dispose();
    await tester.tap(row);
    await tester.pumpAndSettle();
    expect(cashLocationOf(router), '/accounts/cash-1/cash/counts/count-1');
    expect(find.text('The difference was left open'), findsOneWidget);
    verify(() => api.getCount('count-1')).called(1);
  });
}

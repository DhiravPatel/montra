import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';

import '../../helpers/cash_drawer_fakes.dart';
import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';

/// The account screen leads to the Cash Drawer of cash accounts only, with
/// when the cash was last counted (in the real route table).
void main() {
  late MockAccountsApi accounts;
  late MockLabelsApi labels;
  late MockCashDrawerApi cash;

  setUpAll(() {
    registerFinanceFallbacks();
    registerCashDrawerFallbacks();
  });

  setUp(() {
    accounts = MockAccountsApi();
    labels = MockLabelsApi();
    cash = MockCashDrawerApi();
    stubLabels(labels);
    when(
      () => accounts.balance(
        any(),
        from: any(named: 'from'),
        to: any(named: 'to'),
      ),
    ).thenThrow(offline);
    when(
      () => accounts.transactions(
        any(),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => const CursorPage<TransactionDto>(<TransactionDto>[], null),
    );
    when(() => cash.drawer('cash-1')).thenAnswer((_) async => cashDrawer());
    when(() => cash.board('cash-1')).thenAnswer((_) async => cashBoard());
    when(() => cash.envelopeTransactions('cash-1', limit: any(named: 'limit')))
        .thenAnswer((_) async => <CashEnvelopeTransactionDto>[]);
    when(
      () => cash.counts(
        'cash-1',
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => const CursorPage<CashCountDto>(<CashCountDto>[], null),
    );
    when(
      () => cash.leak(
        accountId: any(named: 'accountId'),
        months: any(named: 'months'),
      ),
    ).thenAnswer((_) async => cashLeak());
  });

  Future<GoRouter> pump(WidgetTester tester, String location) async {
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: [
        accountsApiProvider.overrideWithValue(accounts),
        labelsApiProvider.overrideWithValue(labels),
        cashDrawerApiProvider.overrideWithValue(cash),
      ],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  testWidgets('a cash account opens its drawer', (WidgetTester tester) async {
    when(() => accounts.get('cash-1')).thenAnswer(
      (_) async => cashTestAccount(
        id: 'cash-1',
        name: 'Wallet',
        type: 'cash',
        lastCountedAt: '2026-11-10T09:30:00Z',
      ),
    );
    final GoRouter router = await pump(tester, '/accounts/cash-1');
    expect(find.text('Cash Drawer'), findsOneWidget);
    expect(find.textContaining('Last counted'), findsOneWidget);
    await tester.tap(find.text('Cash Drawer'));
    await tester.pumpAndSettle();
    expect(locationOf(router), '/accounts/cash-1/cash');
    expect(find.text('Cash Drawer: Wallet'), findsOneWidget);
  });

  testWidgets('Count cash is one tap from an active cash account', (
    WidgetTester tester,
  ) async {
    when(() => accounts.get('cash-1')).thenAnswer(
      (_) async => cashTestAccount(id: 'cash-1', name: 'Wallet', type: 'cash'),
    );
    when(() => cash.denominations('INR'))
        .thenAnswer((_) async => cashDenominations());
    final GoRouter router = await pump(tester, '/accounts/cash-1');
    // The drawer entry stays next to the direct action.
    expect(find.text('Cash Drawer'), findsOneWidget);
    await tester.tap(find.text('Count cash'));
    await tester.pumpAndSettle();
    expect(locationOf(router), '/accounts/cash-1/cash/count');
    expect(find.text('Count Wallet'), findsOneWidget);
  });

  testWidgets('an archived cash account has no Count cash action', (
    WidgetTester tester,
  ) async {
    when(() => accounts.get('cash-1')).thenAnswer(
      (_) async => AccountDto.fromJson(<String, Object?>{
        ...cashTestAccount(id: 'cash-1', name: 'Wallet', type: 'cash').toJson(),
        'status': 'archived',
      }),
    );
    await pump(tester, '/accounts/cash-1');
    expect(find.text('Cash Drawer'), findsOneWidget);
    expect(find.text('Count cash'), findsNothing);
  });

  testWidgets('a never-counted cash account says so', (
    WidgetTester tester,
  ) async {
    when(() => accounts.get('cash-1')).thenAnswer(
      (_) async => cashTestAccount(id: 'cash-1', name: 'Wallet', type: 'cash'),
    );
    await pump(tester, '/accounts/cash-1');
    expect(find.text('Not counted yet'), findsOneWidget);
    await tester.scrollUntilVisible(
      find.text('Last counted'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
  });

  testWidgets('other accounts have no drawer', (WidgetTester tester) async {
    when(() => accounts.get('acc-1')).thenAnswer((_) async => account());
    await pump(tester, '/accounts/acc-1');
    expect(find.text('Cash Drawer'), findsNothing);
    expect(find.text('Not counted yet'), findsNothing);
  });
}

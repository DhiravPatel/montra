import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/cash_drawer_dashboard_card.dart';

import '../../helpers/cash_drawer_fakes.dart';

void main() {
  late MockCashDrawerApi api;

  setUpAll(registerCashDrawerFallbacks);

  setUp(() {
    api = MockCashDrawerApi();
    when(() => api.denominations('INR'))
        .thenAnswer((_) async => cashDenominations());
    when(() => api.drawer(any())).thenAnswer((_) async => cashDrawer());
    when(() => api.board(any())).thenAnswer((_) async => cashBoard());
  });

  Future<GoRouter> pump(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = cashDrawerApp(
      '/home',
      overrides: [cashDrawerApiProvider.overrideWithValue(api)],
      home: Scaffold(
        body: ListView(
          children: const <Widget>[
            CashDrawerDashboardCard(title: 'Cash Drawer'),
          ],
        ),
      ),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  Map<String, Object?> brief(String id, String name, String balance) =>
      <String, Object?>{
        'id': id,
        'name': name,
        'color': '#1565C0',
        'balance': cashMoneyJson(balance),
        'negative': balance.startsWith('-'),
      };

  testWidgets('lists each drawer with the first four envelopes and '
      'Unassigned', (WidgetTester tester) async {
    when(() => api.drawers()).thenAnswer(
      (_) async => <CashDrawerDto>[
        cashDrawer(
          envelopes: <Map<String, Object?>>[
            brief('e1', 'Rent', '500.00'),
            brief('e2', 'Groceries', '100.00'),
            brief('e3', 'School', '50.00'),
            brief('e4', 'Travel', '-20.00'),
            brief('e5', 'Gifts', '10.00'),
          ],
          unassigned: '360.00',
        ),
        cashDrawer(
          accountId: 'cash-2',
          name: 'Home safe',
          balance: '200.00',
          unassigned: '200.00',
          lastCountedAt: null,
          envelopes: <Map<String, Object?>>[],
        ),
      ],
    );
    final GoRouter router = await pump(tester);
    expect(find.text('Cash Drawer'), findsOneWidget);
    expect(find.text('Cash accounts, as of now'), findsOneWidget);
    expect(find.text('Wallet'), findsOneWidget);
    expect(find.text('Rent'), findsOneWidget);
    expect(find.text('Travel'), findsOneWidget);
    expect(find.text('-₹20.00'), findsOneWidget);
    expect(find.text('Gifts'), findsNothing);
    expect(find.text('Unassigned'), findsOneWidget);
    expect(find.text('₹360.00'), findsOneWidget);
    expect(find.text('See all 5 envelopes'), findsOneWidget);
    expect(find.text('Home safe'), findsOneWidget);
    expect(find.text('Not counted yet'), findsOneWidget);
    expect(find.textContaining('Last counted'), findsOneWidget);

    await tester.tap(find.text('Count Home safe'));
    await tester.pumpAndSettle();
    expect(cashLocationOf(router), '/accounts/cash-2/cash/count');
  });

  testWidgets('with no cash account it offers to add one', (
    WidgetTester tester,
  ) async {
    when(() => api.drawers()).thenAnswer((_) async => <CashDrawerDto>[]);
    final GoRouter router = await pump(tester);
    expect(find.text('No cash account yet'), findsOneWidget);
    await tester.tap(find.text('Add an account'));
    await tester.pumpAndSettle();
    expect(cashLocationOf(router), '/accounts/new');
  });

  testWidgets('a failure is shown in the card with a retry', (
    WidgetTester tester,
  ) async {
    int calls = 0;
    when(() => api.drawers()).thenAnswer((_) async {
      calls++;
      if (calls == 1) {
        throw cashError(ErrorObjectCode.internalError, status: 500);
      }
      return <CashDrawerDto>[cashDrawer()];
    });
    await pump(tester);
    expect(find.text('We couldn’t load your cash drawers'), findsOneWidget);
    await tester.tap(find.text('Try again'));
    await tester.pumpAndSettle();
    expect(find.text('Wallet'), findsOneWidget);
  });
}

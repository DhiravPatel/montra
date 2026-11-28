import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/cash_drawer_widgets.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';

import '../../helpers/cash_drawer_fakes.dart';

/// The Cash Drawer screens at 200 % text in English and Hindi must lay out
/// without overflow: the drawer, the counter, the result with the resolve
/// panel, and the envelope sheets.
void main() {
  late MockCashDrawerApi api;
  late MockCashAccountsApi accounts;
  late MockCashLabelsApi labels;

  setUpAll(registerCashDrawerFallbacks);

  setUp(() {
    api = MockCashDrawerApi();
    accounts = MockCashAccountsApi();
    labels = MockCashLabelsApi();
    const String longName = 'Household cash kept in the kitchen drawer';
    when(() => api.drawer('cash-1')).thenAnswer(
      (_) async => cashDrawer(
        name: longName,
        balance: '123456789.50',
        lastCount: <String, Object?>{
          'id': 'count-1',
          'counted_at': '2026-11-15T10:00:00Z',
          'difference': cashMoneyJson('-340.00'),
          'status': 'open',
          'total': cashMoneyJson('660.00'),
        },
      ),
    );
    when(() => api.board('cash-1')).thenAnswer(
      (_) async => cashBoard(
        envelopes: <Map<String, Object?>>[
          cashEnvelopeJson(
            name: 'School fees for both children this term',
            target: '25000.00',
            categoryId: 'cat-1',
            categoryName: 'Education and tuition',
          ),
          cashEnvelopeJson(
            id: 'env-food',
            name: 'Groceries',
            balance: '-120.00',
            negative: true,
          ),
        ],
      ),
    );
    when(
      () => api.envelopeTransactions('cash-1', limit: any(named: 'limit')),
    ).thenAnswer(
      (_) async => <CashEnvelopeTransactionDto>[
        cashEnvelopeTx(description: 'Vegetables, milk and bread at the market'),
        cashEnvelopeTx(id: 'tx-2', type: 'income', description: null),
      ],
    );
    when(
      () => api.counts(
        'cash-1',
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => CursorPage<CashCountDto>(<CashCountDto>[
        cashCount(
          status: 'left',
          changedSince: true,
          changedBy: '-50.00',
          envelopeName: 'School fees',
        ),
      ], 'more'),
    );
    when(
      () => api.leak(
        accountId: any(named: 'accountId'),
        months: any(named: 'months'),
      ),
    ).thenAnswer((_) async => cashLeak());
    when(() => api.denominations('INR')).thenAnswer(
      (_) async => cashDenominations(
        list: <(String, String, bool, bool)>[
          ('note', '2000.00', false, true),
          ('note', '500.00', false, false),
          ('note', '200.00', false, false),
          ('coin', '0.50', false, false),
        ],
      ),
    );
    when(() => api.count('cash-1', any(), key: any(named: 'key'))).thenAnswer(
      (_) async => cashCount(
        total: '1234567.50',
        expected: '1234907.50',
        difference: '-340.00',
      ),
    );
    when(
      () =>
          labels.listCategories(includeArchived: any(named: 'includeArchived')),
    ).thenAnswer((_) async => <CategoryDto>[]);
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <AccountDto>[cashTestAccount()]);
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, (_) async => null);
  });

  List<Override> overrides() => <Override>[
    cashDrawerApiProvider.overrideWithValue(api),
    accountsApiProvider.overrideWithValue(accounts),
    labelsApiProvider.overrideWithValue(labels),
  ];

  Future<GoRouter> start(WidgetTester tester, Locale locale, String at) async {
    tester.view.physicalSize = const Size(1080, 2340);
    tester.view.devicePixelRatio = 3;
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.reset);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    final ({Widget app, GoRouter router}) r = cashDrawerApp(
      at,
      overrides: overrides(),
      locale: locale,
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull, reason: at);
    return r.router;
  }

  Future<void> scrollThrough(
    WidgetTester tester,
    String reason, {
    Finder? scrollable,
  }) async {
    for (int i = 0; i < 14; i++) {
      await tester.drag(
        scrollable ?? find.byType(Scrollable).first,
        const Offset(0, -500),
      );
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull, reason: '$reason ($i)');
    }
  }

  for (final Locale locale in <Locale>[
    const Locale('en'),
    const Locale('hi'),
  ]) {
    testWidgets('the drawer and its sheets fit at 200% text ($locale)', (
      WidgetTester tester,
    ) async {
      await start(tester, locale, '/accounts/cash-1/cash');
      await scrollThrough(tester, 'drawer');

      // Every envelope sheet, opened from the board of a fresh drawer.
      for (final String route in <String>['split', 'move', 'expense', 'add']) {
        await start(tester, locale, '/accounts/cash-1/cash');
        final Finder button = find.byIcon(switch (route) {
          'split' => Icons.call_split,
          'move' => Icons.swap_horiz,
          'expense' => Icons.remove_circle_outline,
          _ => Icons.add,
        });
        await tester.scrollUntilVisible(
          button,
          300,
          scrollable: find.byType(Scrollable).first,
        );
        await tester.pumpAndSettle();
        await tester.tap(button);
        await tester.pumpAndSettle();
        expect(find.byType(SheetForm), findsOneWidget, reason: route);
        expect(tester.takeException(), isNull, reason: route);
        await scrollThrough(
          tester,
          route,
          scrollable: find
              .descendant(
                of: find.byType(SheetForm),
                matching: find.byType(Scrollable),
              )
              .first,
        );
      }
    });

    testWidgets('counting and resolving fit at 200% text ($locale)', (
      WidgetTester tester,
    ) async {
      await start(tester, locale, '/accounts/cash-1/cash/count');
      // Large quantities make the widest subtotals.
      await tester.enterText(find.byType(TextField).first, '999999');
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull, reason: 'counter');
      await scrollThrough(tester, 'counter');
      final Finder done = find.byKey(const ValueKey<String>('count-done'));
      FocusManager.instance.primaryFocus?.unfocus();
      await tester.pumpAndSettle();
      await tester.scrollUntilVisible(
        done,
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.pumpAndSettle();
      await tester.tap(done);
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull, reason: 'result');
      // Add two forgotten items, then scroll the whole resolve panel.
      for (int i = 0; i < 2; i++) {
        await tester.scrollUntilVisible(
          find.byIcon(Icons.add),
          300,
          scrollable: find.byType(Scrollable).first,
        );
        await tester.pumpAndSettle();
        await tester.tap(find.byIcon(Icons.add));
        await tester.pumpAndSettle();
      }
      expect(tester.takeException(), isNull, reason: 'items');
      await scrollThrough(tester, 'resolve');
    });
  }
}

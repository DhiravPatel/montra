import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';

import '../../helpers/cash_drawer_fakes.dart';

void main() {
  test('drawer and count locations', () {
    expect(AppRoutes.cashDrawer('cash-1'), '/accounts/cash-1/cash');
    expect(AppRoutes.cashCount('cash-1'), '/accounts/cash-1/cash/count');
    expect(
      AppRoutes.cashCount('cash-1', envelopeId: 'env 1'),
      '/accounts/cash-1/cash/count?envelope=env+1',
    );
    expect(AppRoutes.cashDrawer('a/b'), '/accounts/a%2Fb/cash');
  });

  test('the count reminder deep link opens the drawer', () {
    expect(
      appRouteForDeepLink('/accounts/cash-1/cash'),
      '/accounts/cash-1/cash',
    );
    expect(
      appRouteForDeepLink('/accounts/cash-1/cash/count'),
      '/accounts/cash-1/cash/count',
    );
    // Other account links are unchanged.
    expect(appRouteForDeepLink('/accounts/cash-1'), '/accounts/cash-1');
    expect(appRouteForDeepLink('/accounts'), '/accounts');
    expect(appRouteForDeepLink('https://evil.example/accounts/x/cash'), isNull);
  });

  testWidgets('opening the deep link shows the drawer', (
    WidgetTester tester,
  ) async {
    registerCashDrawerFallbacks();
    final MockCashDrawerApi api = MockCashDrawerApi();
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
      (_) async => const CursorPage<CashCountDto>(<CashCountDto>[], null),
    );
    when(
      () => api.leak(
        accountId: any(named: 'accountId'),
        months: any(named: 'months'),
      ),
    ).thenAnswer((_) async => cashLeak());
    final ({Widget app, GoRouter router}) r = cashDrawerApp(
      appRouteForDeepLink('/accounts/cash-1/cash')!,
      overrides: [cashDrawerApiProvider.overrideWithValue(api)],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    expect(find.text('Cash Drawer: Wallet'), findsOneWidget);
  });
}

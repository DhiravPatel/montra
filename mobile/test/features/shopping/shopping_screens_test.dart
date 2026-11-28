import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/routes/shopping_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/shopping/data/shopping_api.dart';
import 'package:montra_mobile/features/shopping/presentation/shopping_widgets.dart';

import '../../helpers/fakes.dart';
import '../../helpers/finance_fakes.dart';
import '../../helpers/shopping_fakes.dart';

/// Shopping Lists on mobile (WAVE4 §4): the overview's states, the
/// in-store list (large tick targets, who ticked what with the kept name
/// label, estimates with their label or the reason there is none, sticky
/// totals with the budget beside them), optimistic ticks rolled back on
/// failure, the poll that stops on dispose and pauses in the background,
/// a member's view, not-found for someone the list is not shared with, and
/// "Record the purchase" linking the recorded expense once (a retry resends
/// the same expense). In English and Hindi at 200 % text.
void main() {
  late MockShoppingApi api;
  late MockLabelsApi labels;

  setUpAll(registerFinanceFallbacks);

  setUp(() {
    api = MockShoppingApi();
    labels = MockLabelsApi();
    stubLabels(labels);
    when(
      () => api.lists(
        status: any(named: 'status'),
        usuals: any(named: 'usuals'),
      ),
    ).thenAnswer((_) async => <ShoppingList>[shopListSummary()]);
    when(() => api.get(shopListId)).thenAnswer((_) async => shopDetail());
  });

  ApiException coded(ErrorObjectCode code, {String? detail}) => ApiException(
    kind: ApiErrorKind.server,
    code: code,
    statusCode: code == ErrorObjectCode.notFound ? 404 : 409,
    details: <Detail>[
      if (detail != null) Detail(code: detail, message: detail),
    ],
  );

  /// The shopping routes plus a stand-in add-expense form that hands back
  /// [recorded] (the real form returns the expense it saved).
  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
    TransactionDto? recorded,
    bool tall = true,
  }) async {
    if (tall) {
      tester.view.physicalSize = const Size(1200, 4000);
      tester.view.devicePixelRatio = 1.5;
      addTearDown(tester.view.reset);
    }
    final GoRouter router = GoRouter(
      initialLocation: location,
      routes: <RouteBase>[
        ...shoppingRoutes(),
        GoRoute(
          path: AppRoutes.newTransaction,
          builder: (BuildContext context, GoRouterState state) => Scaffold(
            body: Center(
              child: FilledButton(
                onPressed: () => context.pop(recorded),
                child: const Text('Save stand-in expense'),
              ),
            ),
          ),
        ),
      ],
    );
    await tester.pumpWidget(
      ProviderScope(
        retry: (int retryCount, Object error) => null,
        overrides: <Override>[
          appConfigProvider.overrideWithValue(testConfig),
          connectivityMonitorProvider.overrideWithValue(
            FakeConnectivityMonitor(),
          ),
          secureStoreProvider.overrideWithValue(MemorySecureStore()),
          ...signedInOverrides(),
          shoppingApiProvider.overrideWithValue(api),
          labelsApiProvider.overrideWithValue(labels),
        ],
        child: MaterialApp.router(
          theme: AppTheme.light(),
          locale: locale,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          routerConfig: router,
        ),
      ),
    );
    await tester.pump();
    await tester.pump();
    return router;
  }

  group('lists', () {
    testWidgets('shows each list with its exact total and what it leaves out', (
      WidgetTester tester,
    ) async {
      await pump(tester, AppRoutes.shopping);
      expect(find.text('Weekly shop'), findsOneWidget);
      expect(find.text('1 item has no estimate'), findsOneWidget);
      expect(find.text('Shopping now'), findsOneWidget);
      expect(find.textContaining('1 of 3 ticked'), findsOneWidget);
      expect(
        find.text(
          'A list never changes a balance. Only the purchase you record does.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('an empty overview says so, and an error offers a retry', (
      WidgetTester tester,
    ) async {
      when(() => api.lists(status: 'active', usuals: null))
          .thenAnswer((_) async => <ShoppingList>[]);
      await pump(tester, AppRoutes.shopping);
      expect(find.text('No shopping lists yet'), findsOneWidget);
      when(() => api.lists(status: 'done', usuals: null))
          .thenThrow(const ApiException(kind: ApiErrorKind.network));
      await tester.tap(find.text('Done'));
      await tester.pump();
      await tester.pump();
      expect(find.text('Try again'), findsWidgets);
    });
  });

  group('in the store', () {
    testWidgets(
      'labels estimates, keeps a former member’s name, says why there is no estimate, and pins the totals with the budget',
      (WidgetTester tester) async {
        await pump(tester, AppRoutes.shoppingList(shopListId));
        expect(
          find.textContaining(RegExp(r'^estimate, last price · .*2026')),
          findsOneWidget,
        );
        expect(find.text('your estimate'), findsOneWidget);
        expect(
          find.text('Ticked by Ravi (no longer on this list)'),
          findsOneWidget,
        );
        expect(
          find.text('No estimate: type one or link a Price Book product'),
          findsOneWidget,
        );
        expect(find.text('Left in Groceries this period'), findsOneWidget);
        expect(find.text('1 item has no estimate'), findsOneWidget);
        // The tick target is at least 48 × 48 and announced as a checkbox.
        final Size target = tester.getSize(
          find.byKey(const ValueKey<String>('shopping-tick-target')).first,
        );
        expect(target.width, greaterThanOrEqualTo(48));
        expect(target.height, greaterThanOrEqualTo(48));
        expect(find.bySemanticsLabel('Tick Milk'), findsOneWidget);
        expect(find.bySemanticsLabel('Untick Bread'), findsOneWidget);
        // The totals stay at the bottom of the screen.
        final Scaffold scaffold = tester.widget<Scaffold>(
          find.byType(Scaffold).first,
        );
        expect(scaffold.bottomNavigationBar, isA<ShoppingTotalsBar>());
      },
    );

    testWidgets(
      'a tick shows at once, sends only that tick, and reads the list again',
      (WidgetTester tester) async {
        when(() => api.tick(shopListId, shopMilk, ticked: true))
            .thenAnswer((_) async => shopTickResult());
        await pump(tester, AppRoutes.shoppingList(shopListId));
        when(() => api.get(shopListId)).thenAnswer(
          (_) async => shopDetail(
            milkTicked: true,
            milkTickedBy: <String, Object?>{
              'user_id': shopMe,
              'name': 'Asha',
              'kind': 'you',
            },
          ),
        );
        await tester.tap(find.bySemanticsLabel('Tick Milk'));
        await tester.pump();
        expect(find.bySemanticsLabel('Untick Milk'), findsOneWidget);
        await tester.pump();
        await tester.pump();
        expect(find.text('Ticked by you'), findsOneWidget);
        verify(() => api.tick(shopListId, shopMilk, ticked: true)).called(1);
      },
    );

    testWidgets('a failed tick falls back and says why', (
      WidgetTester tester,
    ) async {
      when(() => api.tick(shopListId, shopMilk, ticked: true))
          .thenThrow(coded(ErrorObjectCode.conflict, detail: 'list_not_open'));
      await pump(tester, AppRoutes.shoppingList(shopListId));
      await tester.tap(find.bySemanticsLabel('Tick Milk'));
      await tester.pump();
      await tester.pump();
      expect(
        find.text(
          'This list is done or archived. Reopen or duplicate it to change it.',
        ),
        findsOneWidget,
      );
      expect(find.bySemanticsLabel('Tick Milk'), findsOneWidget);
    });

    testWidgets(
      'polls while open, pauses in the background and stops when closed',
      (WidgetTester tester) async {
        await pump(tester, AppRoutes.shoppingList(shopListId));
        verify(() => api.get(shopListId)).called(1);
        await tester.pump(const Duration(seconds: 10));
        verify(() => api.get(shopListId)).called(1);
        tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
        await tester.pump(const Duration(seconds: 35));
        verifyNever(() => api.get(shopListId));
        tester.binding.handleAppLifecycleStateChanged(
          AppLifecycleState.resumed,
        );
        await tester.pump();
        verify(() => api.get(shopListId)).called(1);
        await tester.pumpWidget(const SizedBox());
        await tester.pump(const Duration(seconds: 35));
        verifyNever(() => api.get(shopListId));
      },
    );

    testWidgets('a list that is not shared with you is not found', (
      WidgetTester tester,
    ) async {
      when(() => api.get(shopListId))
          .thenThrow(coded(ErrorObjectCode.notFound));
      await pump(tester, AppRoutes.shoppingList(shopListId));
      expect(find.text('List not found'), findsOneWidget);
      expect(
        find.text(
          'It may have been deleted, or it is no longer shared with you.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('a member can leave but not manage the list', (
      WidgetTester tester,
    ) async {
      when(() => api.get(shopListId))
          .thenAnswer((_) async => shopDetail(member: true, withBudget: false));
      await pump(tester, AppRoutes.shoppingList(shopListId));
      expect(find.text('Shared by Meera'), findsOneWidget);
      expect(
        find.text('Only the owner manages who is on the list.'),
        findsOneWidget,
      );
      expect(find.textContaining('Groceries'), findsNothing);
      await tester.tap(find.byTooltip('List actions'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      expect(find.text('Leave this list'), findsOneWidget);
      expect(find.text('Delete list'), findsNothing);
      expect(find.text('Settings'), findsNothing);
    });
  });

  group('record the purchase', () {
    testWidgets(
      'links the recorded expense once; a retry after a failure resends the same expense',
      (WidgetTester tester) async {
        int calls = 0;
        when(
          () => api.finish(
            shopListId,
            transactionId: any(named: 'transactionId'),
            groupExpenseId: any(named: 'groupExpenseId'),
            prices: any(named: 'prices'),
          ),
        ).thenAnswer((_) async {
          calls++;
          if (calls == 1) {
            throw const ApiException(kind: ApiErrorKind.network);
          }
          return shopDetail(status: 'done');
        });
        await pump(
          tester,
          AppRoutes.shoppingFinish(shopListId),
          recorded: transaction(id: 'tx-77'),
        );
        await tester.tap(find.text('Record my expense'));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 400));
        await tester.tap(find.text('Save stand-in expense'));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 400));
        expect(
          find.text('The expense is recorded. Mark the list done to link it.'),
          findsOneWidget,
        );
        await tester.enterText(
          find.widgetWithText(TextFormField, 'Price paid for 2 L of Milk'),
          '136',
        );
        await tester.tap(find.text('Mark done'));
        await tester.pump();
        await tester.pump();
        expect(
          find.textContaining('nothing is recorded twice'),
          findsOneWidget,
        );
        await tester.tap(find.text('Try again').last);
        await tester.pump();
        await tester.pump();
        // Both attempts carry the same recorded expense and price: nothing
        // is recorded twice.
        verify(
          () => api.finish(
            shopListId,
            transactionId: 'tx-77',
            groupExpenseId: null,
            prices: <String, String>{shopMilk: '136.00'},
          ),
        ).called(2);
      },
    );

    testWidgets('can be marked done without recording a purchase', (
      WidgetTester tester,
    ) async {
      when(
        () => api.finish(
          shopListId,
          transactionId: any(named: 'transactionId'),
          groupExpenseId: any(named: 'groupExpenseId'),
          prices: any(named: 'prices'),
        ),
      ).thenAnswer((_) async => shopDetail(status: 'done'));
      await pump(tester, AppRoutes.shoppingFinish(shopListId));
      await tester.tap(find.text('Mark done without recording a purchase'));
      await tester.pump();
      await tester.pump();
      verify(
        () => api.finish(
          shopListId,
          transactionId: null,
          groupExpenseId: null,
          prices: <String, String>{},
        ),
      ).called(1);
    });
  });

  group('200 % text', () {
    for (final Locale locale in const <Locale>[Locale('en'), Locale('hi')]) {
      for (final String location in <String>[
        AppRoutes.shopping,
        AppRoutes.shoppingList(shopListId),
        AppRoutes.shoppingFinish(shopListId),
      ]) {
        testWidgets(
          '${locale.languageCode} $location lays out without overflow, with 48 dp tick targets',
          (WidgetTester tester) async {
            tester.view.physicalSize = const Size(1080, 2340);
            tester.view.devicePixelRatio = 3;
            tester.platformDispatcher.textScaleFactorTestValue = 2;
            addTearDown(tester.view.reset);
            addTearDown(
              tester.platformDispatcher.clearTextScaleFactorTestValue,
            );
            await pump(tester, location, locale: locale, tall: false);
            expect(tester.takeException(), isNull);
            final Finder targets = find.byKey(
              const ValueKey<String>('shopping-tick-target'),
            );
            for (final Element e in targets.evaluate()) {
              final Size s = tester.getSize(find.byWidget(e.widget));
              expect(s.width >= 48 && s.height >= 48, isTrue);
            }
          },
        );
      }
    }
  });
}

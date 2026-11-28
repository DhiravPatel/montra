import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/think_twice/application/think_twice_providers.dart';
import 'package:montra_mobile/features/think_twice/data/think_twice_api.dart';
import 'package:montra_mobile/features/think_twice/presentation/think_twice_dashboard_card.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';
import '../../helpers/think_twice_fakes.dart';

/// Think Twice screens: list, add (with a shared link, the wait preview and
/// the shorter-wait confirmation), item detail, decision, stats, rules,
/// buddy answer and the dashboard widget, with their empty, error and
/// not-found states, in English and Hindi at 200 % text.
void main() {
  late MockThinkTwiceApi api;
  late MockLabelsApi labels;

  setUpAll(() {
    registerFinanceFallbacks();
    registerThinkTwiceFallbacks();
  });

  setUp(() {
    api = MockThinkTwiceApi();
    labels = MockLabelsApi();
    stubLabels(
      labels,
      categories: <CategoryDto>[category(id: 'cat-1', name: 'Gadgets')],
    );
    when(
      () => api.list(
        tab: any(named: 'tab'),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => const CursorPage<WishlistItem>(<WishlistItem>[], null),
    );
    when(() => api.get('item-1')).thenAnswer((_) async => wishlistDetail());
  });

  List<Override> overrides() => <Override>[
    thinkTwiceApiProvider.overrideWithValue(api),
    labelsApiProvider.overrideWithValue(labels),
    thinkTwiceClockProvider.overrideWithValue(() => ttNow),
  ];

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
    bool tall = true,
  }) async {
    if (tall) {
      // Room for whole screens, so lazily built lists show every section.
      tester.view.physicalSize = const Size(1200, 4800);
      tester.view.devicePixelRatio = 1.5;
      addTearDown(tester.view.reset);
    }
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
      locale: locale,
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  Future<void> tapText(
    WidgetTester tester,
    String text, {
    bool settle = true,
  }) async {
    final Finder f = find.text(text).last;
    await tester.ensureVisible(f);
    await tester.pumpAndSettle();
    await tester.tap(f);
    if (settle) {
      await tester.pumpAndSettle();
    } else {
      // A busy submit button spins while its dialog is open.
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 500));
    }
  }

  group('list', () {
    testWidgets('waiting items show the countdown and the price change', (
      WidgetTester tester,
    ) async {
      when(
        () => api.list(
          tab: 'waiting',
          cursor: any(named: 'cursor'),
          limit: any(named: 'limit'),
        ),
      ).thenAnswer(
        (_) async =>
            CursorPage<WishlistItem>(<WishlistItem>[wishlistItem()], null),
      );
      final SemanticsHandle semantics = tester.ensureSemantics();
      final GoRouter router = await pump(tester, '/think-twice');

      expect(find.text('Think Twice'), findsOneWidget);
      for (final String tab in <String>[
        'Waiting',
        'Decide',
        'Bought',
        'Skipped',
      ]) {
        expect(find.widgetWithText(Tab, tab), findsOneWidget);
      }
      expect(find.text('Noise-cancelling headphones'), findsOneWidget);
      expect(find.text('Decide in 6 d 18 h'), findsOneWidget);
      expect(find.textContaining('since you added it'), findsOneWidget);
      expect(
        find.bySemanticsLabel(RegExp('Price down by .*1,200')),
        findsOneWidget,
      );
      await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));

      await tester.tap(find.text('Noise-cancelling headphones'));
      await tester.pumpAndSettle();
      expect(router.state.uri.path, '/think-twice/items/item-1');
      semantics.dispose();
    });

    testWidgets('each tab has its own empty state', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/think-twice?tab=decide');
      expect(find.text('Nothing to decide yet'), findsOneWidget);
      await tester.tap(find.widgetWithText(Tab, 'Skipped'));
      await tester.pumpAndSettle();
      expect(find.text('Nothing skipped yet'), findsOneWidget);
    });

    testWidgets('a failed load shows the error with a retry', (
      WidgetTester tester,
    ) async {
      when(
        () => api.list(
          tab: 'waiting',
          cursor: any(named: 'cursor'),
          limit: any(named: 'limit'),
        ),
      ).thenThrow(offline);
      await pump(tester, '/think-twice');
      expect(find.text('Try again'), findsOneWidget);
    });
  });

  group('add', () {
    testWidgets('a shared link is filled in; the rules wait is previewed with '
        'its exchange rate; adding sends one idempotent request', (
      WidgetTester tester,
    ) async {
      when(
        () => api.waitPreview(
          price: any(named: 'price'),
          currency: any(named: 'currency'),
          categoryId: any(named: 'categoryId'),
        ),
      ).thenAnswer((_) async => wishlistPreview());
      when(() => api.create(any(), key: any(named: 'key')))
          .thenAnswer((_) async => wishlistDetail());
      final GoRouter router = await pump(
        tester,
        '/think-twice/new?link=${Uri.encodeQueryComponent('https://shop.example/p/42')}',
      );
      expect(find.text('https://shop.example/p/42'), findsOneWidget);
      expect(find.textContaining("Montra doesn't open it"), findsOneWidget);
      expect(find.text('Enter the price to see your wait.'), findsOneWidget);

      await tester.enterText(
        find.widgetWithText(TextFormField, 'What do you want to buy?'),
        'Noise-cancelling headphones',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Price'),
        '25000',
      );
      await tester.pump(const Duration(milliseconds: 500));
      await tester.pumpAndSettle();
      expect(find.textContaining("You'll decide on"), findsOneWidget);
      expect(find.text('Your rules give a wait of 7 days.'), findsOneWidget);
      expect(find.textContaining('1 USD = 83.25 INR'), findsOneWidget);
      expect(find.textContaining('European Central Bank'), findsOneWidget);
      verify(() => api.waitPreview(price: '25000.00', currency: 'INR'))
          .called(1);

      await tapText(tester, 'Add item');
      final List<Object?> captured = verify(
        () => api.create(captureAny(), key: captureAny(named: 'key')),
      ).captured;
      final WishlistItemInput input = captured.first! as WishlistItemInput;
      expect(input.name, 'Noise-cancelling headphones');
      expect(input.price, '25000.00');
      expect(input.currency, 'INR');
      expect(input.linkUrl, 'https://shop.example/p/42');
      expect(input.waitHours, isNull);
      expect(input.confirmShorterWait, isNull);
      expect((captured[1]! as String).length, greaterThanOrEqualTo(8));
      expect(router.state.uri.path, '/think-twice/items/item-1');
    });

    testWidgets('a wait shorter than the rule needs a confirmation', (
      WidgetTester tester,
    ) async {
      when(
        () => api.waitPreview(
          price: any(named: 'price'),
          currency: any(named: 'currency'),
          categoryId: any(named: 'categoryId'),
        ),
      ).thenAnswer((_) async => wishlistPreview());
      when(() => api.create(any(), key: any(named: 'key')))
          .thenAnswer((_) async => wishlistDetail());
      await pump(tester, '/think-twice/new');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'What do you want to buy?'),
        'Watch',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Price'),
        '25000',
      );
      await tester.pump(const Duration(milliseconds: 500));
      await tester.pumpAndSettle();

      await tapText(tester, 'Choose a wait');
      await tapText(tester, '1 day');
      await tapText(tester, 'Add item', settle: false);
      expect(find.text('Wait less than your rule?'), findsOneWidget);
      expect(find.textContaining('your rule says 7 days'), findsOneWidget);

      // Cancelling sends nothing.
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
      verifyNever(() => api.create(any(), key: any(named: 'key')));

      await tapText(tester, 'Add item', settle: false);
      await tester.tap(find.widgetWithText(FilledButton, 'Wait less'));
      await tester.pumpAndSettle();
      final WishlistItemInput input =
          verify(() => api.create(captureAny(), key: any(named: 'key')))
                  .captured
                  .single!
              as WishlistItemInput;
      expect(input.waitHours, 24);
      expect(input.confirmShorterWait, isTrue);
    });

    testWidgets('without an exchange rate the person picks the wait', (
      WidgetTester tester,
    ) async {
      when(
        () => api.waitPreview(
          price: any(named: 'price'),
          currency: any(named: 'currency'),
          categoryId: any(named: 'categoryId'),
        ),
      ).thenAnswer((_) async => wishlistPreview(noRate: true));
      when(() => api.create(any(), key: any(named: 'key')))
          .thenAnswer((_) async => wishlistDetail());
      await pump(tester, '/think-twice/new');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'What do you want to buy?'),
        'Camera',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Price'),
        '500',
      );
      await tester.pump(const Duration(milliseconds: 500));
      await tester.pumpAndSettle();
      expect(find.textContaining('no exchange rate'), findsOneWidget);
      expect(find.text('Choose a wait'), findsNothing);

      await tapText(tester, 'Add item');
      verifyNever(() => api.create(any(), key: any(named: 'key')));
      expect(
        find.text('Choose a wait between 1 hour and 1 year.'),
        findsOneWidget,
      );

      await tapText(tester, '3 days');
      await tapText(tester, 'Add item');
      final WishlistItemInput input =
          verify(() => api.create(captureAny(), key: any(named: 'key')))
                  .captured
                  .single!
              as WishlistItemInput;
      expect(input.waitHours, 72);
    });

    testWidgets('an http link is refused before anything is sent', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/think-twice/new');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'What do you want to buy?'),
        'Lamp',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Price'),
        '900',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Link (optional)'),
        'http://shop.example/lamp',
      );
      await tapText(tester, 'Add item');
      expect(find.text('Enter an https link (https://…).'), findsOneWidget);
      verifyNever(() => api.create(any(), key: any(named: 'key')));
    });
  });

  group('item', () {
    testWidgets('buy now anyway asks first and marks the item impulse', (
      WidgetTester tester,
    ) async {
      // The server answers the bought item from then on.
      WishlistItemDetail current = wishlistDetail();
      when(() => api.get('item-1')).thenAnswer((_) async => current);
      when(() => api.buy('item-1', any())).thenAnswer((_) async {
        return current = wishlistDetail(
          status: 'bought',
          impulse: true,
          version: 4,
          boughtAt: '2026-11-17T06:00:00Z',
        );
      });
      when(() => api.purchaseMatches('item-1'))
          .thenAnswer((_) async => <WishlistPurchaseMatch>[]);
      await pump(tester, '/think-twice/items/item-1');
      expect(find.text('Price history'), findsOneWidget);
      expect(find.text('Croma'), findsOneWidget);

      await tapText(tester, 'Buy now anyway');
      expect(find.text('You set a 7-day wait. Buy now?'), findsOneWidget);
      await tester.tap(find.widgetWithText(FilledButton, 'Buy now'));
      await tester.pumpAndSettle();
      final WishlistBuyInput sent =
          verify(() => api.buy('item-1', captureAny())).captured.single!
              as WishlistBuyInput;
      expect(sent.version, 3);
      expect(sent.confirmImpulse, isTrue);
      expect(find.text('Bought before the wait ended'), findsWidgets);
      expect(find.text('Your purchase'), findsOneWidget);
      expect(find.textContaining('No matching expense yet'), findsOneWidget);
    });

    testWidgets('a stale version is reloaded, not overwritten', (
      WidgetTester tester,
    ) async {
      when(() => api.buy('item-1', any()))
          .thenThrow(serverError(ErrorObjectCode.versionConflict, status: 409));
      await pump(tester, '/think-twice/items/item-1');
      await tapText(tester, 'Buy now anyway');
      await tester.tap(find.widgetWithText(FilledButton, 'Buy now'));
      await tester.pumpAndSettle();
      verify(() => api.get('item-1')).called(2);
    });

    testWidgets('an item that is not the user\'s says "not found"', (
      WidgetTester tester,
    ) async {
      when(() => api.get('other'))
          .thenThrow(serverError(ErrorObjectCode.notFound, status: 404));
      await pump(tester, '/think-twice/items/other');
      expect(find.text('Item not found'), findsOneWidget);
    });

    testWidgets('the buddy answer is shown to the owner with a withdraw', (
      WidgetTester tester,
    ) async {
      when(() => api.get('item-1'))
          .thenAnswer((_) async => wishlistDetail(buddy: buddyJson()));
      await pump(tester, '/think-twice/items/item-1');
      expect(find.text('You asked Asha'), findsOneWidget);
      expect(find.text('Asha said: 👍 Buy it'), findsOneWidget);
      expect(find.text('“Go for it”'), findsOneWidget);
      expect(find.text('Withdraw question'), findsOneWidget);
    });

    testWidgets('a bought item answers the regret check', (
      WidgetTester tester,
    ) async {
      when(() => api.get('item-1')).thenAnswer(
        (_) async => wishlistDetail(
          status: 'bought',
          linkedTransactionId: 'tx-1',
          boughtAt: '2026-11-10T06:00:00Z',
        ),
      );
      when(() => api.review('item-1', any())).thenAnswer(
        (_) async => wishlistDetail(
          status: 'reviewed',
          linkedTransactionId: 'tx-1',
          boughtAt: '2026-11-10T06:00:00Z',
          review: <String, Object?>{
            'answer': 'regret',
            'reviewed_at': '2026-11-17T06:00:00Z',
          },
        ),
      );
      await pump(tester, '/think-twice/items/item-1');
      expect(find.text('Linked to a transaction'), findsOneWidget);
      await tapText(tester, 'Regret');
      await tapText(tester, 'Save answer');
      final WishlistReviewInput sent =
          verify(() => api.review('item-1', captureAny())).captured.single!
              as WishlistReviewInput;
      expect(sent.answer, WishlistReviewInputAnswer.regret);
      expect(find.text('Thanks. Your answer is saved.'), findsOneWidget);
    });
  });

  group('decision', () {
    setUp(() {
      when(() => api.decision('item-1'))
          .thenAnswer((_) async => wishlistDecision());
      when(() => api.get('item-1')).thenAnswer(
        (_) async => wishlistDetail(status: 'ready_to_decide', version: 5),
      );
    });

    testWidgets('shows the price, buddy, budget, bills and history', (
      WidgetTester tester,
    ) async {
      final SemanticsHandle semantics = tester.ensureSemantics();
      await pump(tester, '/think-twice/items/item-1/decide');
      expect(find.text('Budget check'), findsOneWidget);
      expect(find.text('Monthly · Gadgets'), findsOneWidget);
      expect(find.text('Spending slower than planned'), findsOneWidget);
      expect(find.text('Spending faster than planned'), findsOneWidget);
      expect(
        find.textContaining('of bills are due before your next Salary'),
        findsOneWidget,
      );
      expect(find.text('Electricity'), findsOneWidget);
      expect(
        find.text('You marked 2 of 3 Gadgets purchases “Regret”.'),
        findsOneWidget,
      );
      expect(find.text('Asha said: 👍 Buy it'), findsOneWidget);
      expect(
        find.text('Amounts in different currencies are never added together.'),
        findsOneWidget,
      );
      await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
      semantics.dispose();
    });

    testWidgets('skip says what Kept means and plans no goal unless asked', (
      WidgetTester tester,
    ) async {
      when(() => api.skip('item-1', any())).thenAnswer(
        (_) async =>
            wishlistDetail(status: 'skipped', kept: '23800.00', version: 6),
      );
      final GoRouter router = await pump(
        tester,
        '/think-twice/items/item-1/decide',
      );
      await tapText(tester, 'Skip');
      expect(find.text('Skip it?'), findsOneWidget);
      expect(
        find.textContaining("It isn't counted as income or savings."),
        findsOneWidget,
      );
      await tester.tap(
        find.descendant(
          of: find.byType(AlertDialog),
          matching: find.widgetWithText(FilledButton, 'Skip'),
        ),
      );
      await tester.pumpAndSettle();
      final WishlistSkipInput sent =
          verify(() => api.skip('item-1', captureAny())).captured.single!
              as WishlistSkipInput;
      expect(sent.version, 5);
      expect(sent.goalId, isNull);
      expect(router.state.uri.path, '/think-twice/items/item-1');
    });

    testWidgets('without a category, budget or income it says so', (
      WidgetTester tester,
    ) async {
      when(() => api.decision('item-1')).thenAnswer(
        (_) async => wishlistDecision(
          budgetStatus: 'no_category',
          withHistory: false,
          incomeStatus: 'no_recurring_income',
        ),
      );
      await pump(tester, '/think-twice/items/item-1/decide');
      expect(find.textContaining('This item has no category'), findsOneWidget);
      expect(
        find.textContaining('No recurring income is scheduled'),
        findsOneWidget,
      );
      expect(find.text('Your history'), findsNothing);
    });
  });

  group('stats', () {
    testWidgets('kept is per currency with the honest note; a longer wait '
        'is applied only when tapped', (WidgetTester tester) async {
      when(() => api.stats()).thenAnswer((_) async => wishlistStats());
      when(() => api.setCategoryWait('cat-1', any()))
          .thenAnswer((_) async => wishlistSettings(version: 3));
      await pump(tester, '/think-twice/stats');
      expect(
        find.textContaining(
          'Money you decided not to spend on items you listed.',
        ),
        findsOneWidget,
      );
      expect(find.text('INR · 6 items'), findsOneWidget);
      expect(find.text('USD · 1 item'), findsOneWidget);
      expect(find.text('25% (3 of 12)'), findsOneWidget);
      verifyNever(() => api.setCategoryWait(any(), any()));

      await tapText(tester, 'Make waits longer for Gadgets');
      expect(find.textContaining('will wait at least 14 days'), findsOneWidget);
      await tester.tap(find.widgetWithText(FilledButton, 'Make longer'));
      await tester.pumpAndSettle();
      final WishlistCategoryWaitInput sent =
          verify(() => api.setCategoryWait('cat-1', captureAny()))
                  .captured
                  .single!
              as WishlistCategoryWaitInput;
      expect(sent.minWaitHours, 336);
      expect(sent.source, WishlistCategoryWaitInputSource.regretSuggestion);
    });

    testWidgets('with nothing yet it explains how stats appear', (
      WidgetTester tester,
    ) async {
      when(() => api.stats())
          .thenAnswer((_) async => wishlistStats(empty: true));
      await pump(tester, '/think-twice/stats');
      expect(find.textContaining('Nothing kept yet.'), findsOneWidget);
      expect(find.textContaining('Answer “Worth it?”'), findsOneWidget);
    });
  });

  testWidgets('rules save the tiers (the first from 0) and the regret delay', (
    WidgetTester tester,
  ) async {
    when(() => api.settings()).thenAnswer((_) async => wishlistSettings());
    when(() => api.updateSettings(any()))
        .thenAnswer((_) async => wishlistSettings(version: 3));
    await pump(tester, '/think-twice/settings');
    expect(find.text('From 0'), findsOneWidget);
    expect(find.text('Wait 7 days'), findsOneWidget);
    expect(find.text('Gadgets'), findsOneWidget);
    await tapText(tester, '90 days');
    await tapText(tester, 'Save rules');
    final WishlistSettingsInput sent =
        verify(() => api.updateSettings(captureAny())).captured.single!
            as WishlistSettingsInput;
    expect(sent.version, 2);
    expect(sent.regretCheckDays, 90);
    expect(sent.currency, isNull);
    expect(
      sent.tiers.map((WishlistTierInput t) => t.minAmount).toList(),
      <String>['0', '1000.00', '10000.00', '50000.00'],
    );
    expect(find.text('Rules saved.'), findsOneWidget);
  });

  group('buddy', () {
    testWidgets('the friend sees only what was shared and answers 👍', (
      WidgetTester tester,
    ) async {
      when(() => api.buddyRequest('req-1'))
          .thenAnswer((_) async => buddyRequest());
      when(() => api.answerBuddy('req-1', any()))
          .thenAnswer((_) async => buddyRequest(answer: 'yes'));
      await pump(tester, '/think-twice/buddy/req-1');
      expect(find.text('Ravi wants your opinion'), findsOneWidget);
      expect(find.text('Espresso machine'), findsOneWidget);
      expect(find.text('Coffee every morning'), findsOneWidget);

      await tapText(tester, 'Send answer');
      expect(find.text('Choose 👍 or 👎.'), findsOneWidget);
      verifyNever(() => api.answerBuddy(any(), any()));

      await tapText(tester, '👍 Buy it');
      await tester.enterText(
        find.widgetWithText(TextField, 'Short comment (optional)'),
        'Treat yourself',
      );
      await tapText(tester, 'Send answer');
      final WishlistBuddyAnswerInput sent =
          verify(() => api.answerBuddy('req-1', captureAny())).captured.single!
              as WishlistBuddyAnswerInput;
      expect(sent.answer, WishlistBuddyAnswerInputAnswer.yes);
      expect(sent.comment, 'Treat yourself');
      expect(sent.version, 1);
    });

    testWidgets('a withdrawn question is "not found"; the inbox has an '
        'empty state', (WidgetTester tester) async {
      when(() => api.buddyRequest('gone'))
          .thenThrow(serverError(ErrorObjectCode.notFound, status: 404));
      when(() => api.buddyRequests())
          .thenAnswer((_) async => <WishlistBuddyRequest>[]);
      final GoRouter router = await pump(tester, '/think-twice/buddy/gone');
      expect(find.text('Question not found'), findsOneWidget);
      router.go('/think-twice/buddy');
      await tester.pumpAndSettle();
      expect(find.text('No questions right now'), findsOneWidget);
    });
  });

  testWidgets('the dashboard widget shows ready, waiting and kept this month', (
    WidgetTester tester,
  ) async {
    when(() => api.summary()).thenAnswer((_) async => wishlistSummary());
    await tester.pumpWidget(
      testApp(
        const Scaffold(
          body: SingleChildScrollView(
            child: ThinkTwiceDashboardCard(title: 'Think Twice'),
          ),
        ),
        overrides: overrides(),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('2 items ready to decide'), findsOneWidget);
    expect(find.text('3 items waiting'), findsOneWidget);
    expect(find.text('Kept this month'), findsOneWidget);
  });

  testWidgets('the dashboard widget invites a first item when empty', (
    WidgetTester tester,
  ) async {
    when(() => api.summary())
        .thenAnswer((_) async => wishlistSummary(empty: true));
    await tester.pumpWidget(
      testApp(
        const Scaffold(body: ThinkTwiceDashboardCard(title: 'Think Twice')),
        overrides: overrides(),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.textContaining('Nothing on your Think Twice list'), findsOne);
  });

  group('Hindi at 200 % text', () {
    setUp(() {
      when(
        () => api.list(
          tab: 'waiting',
          cursor: any(named: 'cursor'),
          limit: any(named: 'limit'),
        ),
      ).thenAnswer(
        (_) async => CursorPage<WishlistItem>(<WishlistItem>[
          wishlistItem(),
          wishlistItem(id: 'item-2', impulse: true),
        ], null),
      );
      when(() => api.decision('item-1'))
          .thenAnswer((_) async => wishlistDecision());
      when(() => api.stats()).thenAnswer((_) async => wishlistStats());
      when(() => api.settings()).thenAnswer((_) async => wishlistSettings());
    });

    for (final String location in <String>[
      '/think-twice',
      '/think-twice/new',
      '/think-twice/items/item-1',
      '/think-twice/items/item-1/decide',
      '/think-twice/stats',
      '/think-twice/settings',
    ]) {
      testWidgets('$location lays out without overflow', (
        WidgetTester tester,
      ) async {
        tester.view.physicalSize = const Size(1080, 2340);
        tester.view.devicePixelRatio = 3;
        tester.platformDispatcher.textScaleFactorTestValue = 2;
        addTearDown(tester.view.reset);
        addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
        await pump(tester, location, locale: const Locale('hi'), tall: false);
        expect(tester.takeException(), isNull);
      });
    }
  });
}

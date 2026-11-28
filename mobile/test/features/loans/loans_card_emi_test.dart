import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/credit_cards/data/credit_cards_api.dart';
import 'package:montra_mobile/features/loans/data/loans_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import '../credit_cards/credit_cards_fixtures.dart';
import 'loans_fixtures.dart';

/// Loans and card EMIs: a loan made from a card purchase shows the
/// purchase (the card opens) and is not compared with the card's balance
/// (no adjustment offered); the planner says when a card's EMIs are left
/// out of its balance; English, and Hindi at 200 %.
void main() {
  late MockLoansApi api;
  late MockAccountsApi accounts;
  late MockCreditCardsApi cards;

  setUpAll(() {
    registerFinanceFallbacks();
    registerLoansFallbacks();
  });

  setUp(() {
    api = MockLoansApi();
    accounts = MockAccountsApi();
    cards = MockCreditCardsApi();
    when(() => api.get('loan-1')).thenAnswer(
      (_) async => loanDetail(matches: false, cardPurchase: cardPurchaseJson()),
    );
    when(() => api.planner()).thenAnswer((_) async => plannerSetup());
    when(() => api.simulate(any())).thenAnswer((_) async => plannerResult());
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <AccountDto>[]);
    when(() => cards.get('card-1')).thenAnswer((_) async => cardDetail());
  });

  List<Override> overrides() => <Override>[
    loansApiProvider.overrideWithValue(api),
    accountsApiProvider.overrideWithValue(accounts),
    creditCardsApiProvider.overrideWithValue(cards),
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

  const String notCompared =
      "This loan is a card EMI. The card's balance holds other spending "
      'too, so it is not compared with this schedule.';

  group('loan from a card purchase', () {
    testWidgets('shows the purchase; the card opens', (
      WidgetTester tester,
    ) async {
      final GoRouter router = await pump(tester, '/loans/loan-1');
      expect(find.text('From card purchase'), findsOneWidget);
      expect(find.text('HDFC Regalia'), findsOneWidget);
      expect(find.text('Purchase date'), findsOneWidget);
      expect(find.text('Nov 10, 2026'), findsOneWidget);
      expect(find.text('Purchase amount'), findsOneWidget);
      expect(find.text('₹60,000.00'), findsOneWidget);
      expect(find.text('Phone'), findsOneWidget);
      expect(find.text('No-cost EMI'), findsOneWidget);
      final Finder card = find.text('HDFC Regalia');
      await tester.ensureVisible(card);
      await tester.pumpAndSettle();
      await tester.tap(card);
      await tester.pumpAndSettle();
      expect(locationOf(router), '/cards/card-1');
      verify(() => cards.get('card-1')).called(greaterThanOrEqualTo(1));
    });

    testWidgets('the card balance is not compared and no adjustment is '
        'offered', (WidgetTester tester) async {
      await pump(tester, '/loans/loan-1');
      expect(find.text('Schedule says owed'), findsOneWidget);
      expect(find.text(notCompared), findsOneWidget);
      expect(find.text('HDFC loan account says owed'), findsNothing);
      expect(find.text('Adjust the account balance'), findsNothing);
    });

    testWidgets('a standard EMI without a description', (
      WidgetTester tester,
    ) async {
      when(() => api.get('loan-1')).thenAnswer(
        (_) async => loanDetail(
          cardPurchase: cardPurchaseJson(kind: 'standard', description: null),
        ),
      );
      await pump(tester, '/loans/loan-1');
      expect(find.text('Standard EMI'), findsOneWidget);
      expect(find.text('Description'), findsNothing);
    });

    testWidgets('an ordinary loan keeps the account check', (
      WidgetTester tester,
    ) async {
      when(() => api.get('loan-1'))
          .thenAnswer((_) async => loanDetail(matches: false));
      await pump(tester, '/loans/loan-1');
      expect(find.text('From card purchase'), findsNothing);
      expect(find.text(notCompared), findsNothing);
      expect(find.text('Adjust the account balance'), findsOneWidget);
    });

    testWidgets('Hindi at 200 % text', (WidgetTester tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await pump(tester, '/loans/loan-1', locale: const Locale('hi'));
      expect(find.text('कार्ड ख़रीद से'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });

  group('planner', () {
    testWidgets('a card with EMIs says they are left out of its balance', (
      WidgetTester tester,
    ) async {
      when(() => api.planner())
          .thenAnswer((_) async => plannerSetup(cardInLoans: '60000.00'));
      await pump(tester, '/loans/planner');
      expect(
        find.text(
          'Card EMIs on this card (₹60,000.00) are planned as loans and left '
          'out of this balance.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('no note without card EMIs', (WidgetTester tester) async {
      await pump(tester, '/loans/planner');
      expect(find.textContaining('are planned as loans'), findsNothing);
    });

    testWidgets('Hindi at 200 % text', (WidgetTester tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      when(() => api.planner())
          .thenAnswer((_) async => plannerSetup(cardInLoans: '60000.00'));
      await pump(tester, '/loans/planner', locale: const Locale('hi'));
      expect(find.textContaining('लोन के रूप में योजना में'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });
}

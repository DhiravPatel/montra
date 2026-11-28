import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/credit_cards/data/credit_cards_api.dart';
import 'package:montra_mobile/features/credit_cards/presentation/cards_dashboard_card.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';
import 'credit_cards_fixtures.dart';

/// Credit Card Manager screens: the overview (utilization bar with its
/// spoken value, the gentle note, interest-free days, cards to manage,
/// archived cards to restore, the empty state), the card detail (estimate
/// vs recorded statement, EMI hidden when unavailable, not found), the
/// statement form's checks, and the dashboard widget, in English and Hindi
/// at 200 %.
void main() {
  late MockCreditCardsApi api;
  late MockAccountsApi accounts;

  setUpAll(() {
    registerFinanceFallbacks();
    registerCardsFallbacks();
  });

  setUp(() {
    api = MockCreditCardsApi();
    accounts = MockAccountsApi();
    when(() => api.overview()).thenAnswer((_) async => overview());
    when(() => api.summary()).thenAnswer((_) async => cardsSummary());
    when(() => api.get('card-1')).thenAnswer((_) async => cardDetail());
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <AccountDto>[]);
  });

  List<Override> overrides() => <Override>[
    creditCardsApiProvider.overrideWithValue(api),
    accountsApiProvider.overrideWithValue(accounts),
  ];

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
  }) async {
    tester.view.physicalSize = const Size(1200, 9000);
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

  Future<void> tapText(WidgetTester tester, String text) async {
    final Finder f = find.text(text).last;
    await tester.ensureVisible(f);
    await tester.pumpAndSettle();
    await tester.tap(f);
    await tester.pumpAndSettle();
  }

  group('overview', () {
    testWidgets('utilization is spoken and shown, with the gentle note', (
      WidgetTester tester,
    ) async {
      final SemanticsHandle semantics = tester.ensureSemantics();
      await pump(tester, '/cards');
      expect(find.text('HDFC Regalia'), findsOneWidget);
      expect(find.text('34.5 % of limit used'), findsOneWidget);
      expect(find.bySemanticsLabel('Limit used'), findsOneWidget);
      final SemanticsNode node = tester.getSemantics(
        find.bySemanticsLabel('Limit used'),
      );
      expect(node.value, '34.5 % of limit used');
      expect(find.textContaining('More than 30 %'), findsOneWidget);
      expect(find.textContaining('36 days'), findsOneWidget);
      expect(find.text('Unpaid'), findsOneWidget);
      expect(find.text('ICICI Amazon Pay'), findsOneWidget);
      expect(find.text('Old SBI card'), findsOneWidget);
      expect(find.textContaining('1 of 30 cards'), findsOneWidget);
      semantics.dispose();
    });

    testWidgets('the formula opens on tap', (WidgetTester tester) async {
      await pump(tester, '/cards');
      expect(find.textContaining('outstanding ÷ credit limit'), findsNothing);
      await tapText(tester, 'How is this calculated?');
      expect(find.textContaining('outstanding ÷ credit limit'), findsOneWidget);
    });

    testWidgets('restores an archived card with its version', (
      WidgetTester tester,
    ) async {
      when(() => api.unarchive('card-2', version: 3))
          .thenAnswer((_) async => cardDetail());
      await pump(tester, '/cards');
      await tapText(tester, 'Restore');
      verify(() => api.unarchive('card-2', version: 3)).called(1);
      expect(find.text('Card restored'), findsOneWidget);
    });

    testWidgets('empty state offers to add a credit-card account', (
      WidgetTester tester,
    ) async {
      when(() => api.overview()).thenAnswer((_) async => overview(empty: true));
      final GoRouter router = await pump(tester, '/cards');
      expect(find.text('No credit cards yet'), findsOneWidget);
      await tapText(tester, 'Add a credit-card account');
      expect(locationOf(router), '/accounts/new');
    });

    testWidgets('Hindi at 200 % text', (WidgetTester tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await pump(tester, '/cards', locale: const Locale('hi'));
      expect(find.text('HDFC Regalia'), findsOneWidget);
      expect(find.text('सीमा का 34.5 % उपयोग हुआ'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });

  group('detail', () {
    testWidgets('an unrecorded cycle shows a labelled estimate, never a '
        'minimum due', (WidgetTester tester) async {
      await pump(tester, '/cards/card-1');
      expect(find.text('Last statement (billed)'), findsOneWidget);
      expect(find.text('Estimate'), findsWidgets);
      expect(
        find.text('Estimate — record your statement for exact figures.'),
        findsOneWidget,
      );
      expect(find.text('Minimum due'), findsNothing);
      expect(find.text('Record statement'), findsWidgets);
      // The unbilled cycle and its transactions.
      expect(find.text('Current cycle (unbilled)'), findsOneWidget);
      expect(find.text('Amazon'), findsOneWidget);
    });

    testWidgets('a recorded statement shows its figures and status', (
      WidgetTester tester,
    ) async {
      when(() => api.get('card-1'))
          .thenAnswer((_) async => cardDetail(recorded: true));
      await pump(tester, '/cards/card-1');
      expect(find.text('Minimum due'), findsOneWidget);
      expect(find.text('Statement amount'), findsOneWidget);
      expect(find.text('Statement − Montra'), findsOneWidget);
      expect(find.text('Unpaid'), findsWidgets);
      expect(
        find.text('Estimate — record your statement for exact figures.'),
        findsNothing,
      );
    });

    testWidgets('the EMI action is hidden when card EMIs are unavailable', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/cards/card-1');
      expect(find.text('Turn a purchase into an EMI'), findsNothing);
      expect(find.text('Record a payment'), findsOneWidget);
    });

    testWidgets('the EMI action shows when card EMIs are available', (
      WidgetTester tester,
    ) async {
      when(() => api.get('card-1'))
          .thenAnswer((_) async => cardDetail(emiAvailable: true));
      await pump(tester, '/cards/card-1');
      expect(find.text('Turn a purchase into an EMI'), findsOneWidget);
    });

    testWidgets('a card that is not there says so', (
      WidgetTester tester,
    ) async {
      when(() => api.get('card-x')).thenThrow(
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.notFound,
          statusCode: 404,
        ),
      );
      final GoRouter router = await pump(tester, '/cards/card-x');
      expect(find.text('Card not found'), findsOneWidget);
      await tapText(tester, 'Open credit cards');
      expect(locationOf(router), '/cards');
    });

    testWidgets('Hindi at 200 % text', (WidgetTester tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      when(() => api.get('card-1'))
          .thenAnswer((_) async => cardDetail(recorded: true));
      await pump(tester, '/cards/card-1', locale: const Locale('hi'));
      expect(find.text('न्यूनतम देय'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });

  group('statement form', () {
    Future<void> submit(WidgetTester tester) async {
      final Finder f = find.byType(SubmitButton).first;
      await tester.ensureVisible(f);
      await tester.pumpAndSettle();
      await tester.tap(f);
      await tester.pumpAndSettle();
    }

    Future<void> fill(
      WidgetTester tester, {
      required String amount,
      required String minimum,
    }) async {
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Statement amount'),
        amount,
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Minimum due'),
        minimum,
      );
      await tester.pumpAndSettle();
    }

    testWidgets('a minimum above the amount is caught before sending', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/cards/card-1/statements/new?date=2026-11-05');
      await fill(tester, amount: '100', minimum: '200');
      await submit(tester);
      expect(
        find.text('The minimum due cannot be more than the statement amount.'),
        findsOneWidget,
      );
      verifyNever(
        () => api.recordStatement(any(), any(), key: any(named: 'key')),
      );
    });

    testWidgets('records the chosen cycle with an idempotency key', (
      WidgetTester tester,
    ) async {
      when(() => api.recordStatement(any(), any(), key: any(named: 'key')))
          .thenAnswer((_) async => cardDetail(recorded: true));
      await pump(tester, '/cards/card-1/statements/new?date=2026-11-05');
      await fill(tester, amount: '34500', minimum: '1725');
      await submit(tester);
      final CardStatementInput input =
          verify(
                () => api.recordStatement(
                  'card-1',
                  captureAny(),
                  key: any(named: 'key', that: isNotEmpty),
                ),
              ).captured.single
              as CardStatementInput;
      expect(input.statementDate, '2026-11-05');
      expect(input.statementAmount, '34500.00');
      expect(input.minimumDue, '1725.00');
      expect(input.dueDate, '2026-11-25');
    });

    testWidgets('a statement already recorded answers in a card\'s words', (
      WidgetTester tester,
    ) async {
      when(() => api.recordStatement(any(), any(), key: any(named: 'key')))
          .thenThrow(
            const ApiException(
              kind: ApiErrorKind.server,
              code: ErrorObjectCode.conflict,
              statusCode: 409,
              details: <Detail>[
                Detail(code: 'card_statement_exists', message: 'English text'),
              ],
            ),
          );
      await pump(tester, '/cards/card-1/statements/new?date=2026-11-05');
      await fill(tester, amount: '34500', minimum: '1725');
      await submit(tester);
      expect(
        find.text(
          'A statement is already recorded for this date. Edit it instead.',
        ),
        findsOneWidget,
      );
    });
  });

  group('settings', () {
    testWidgets('sends only what changed, with the displayed version', (
      WidgetTester tester,
    ) async {
      when(() => api.update(any(), any()))
          .thenAnswer((_) async => cardDetail());
      await pump(tester, '/cards/card-1/settings');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Credit limit (optional)'),
        '150000',
      );
      final Finder save = find.byType(SubmitButton).first;
      await tester.ensureVisible(save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      final CardSettingsInput input =
          verify(() => api.update('card-1', captureAny())).captured.single
              as CardSettingsInput;
      expect(input.toJson(), <String, Object?>{
        'version': 3,
        'credit_limit': '150000.00',
      });
    });

    testWidgets('the last 4 digits must be exactly 4 digits', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/cards/card-1/settings');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Last 4 digits (optional)'),
        '12',
      );
      final Finder save = find.byType(SubmitButton).first;
      await tester.ensureVisible(save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      expect(find.text('Enter exactly 4 digits.'), findsOneWidget);
      verifyNever(() => api.update(any(), any()));
    });
  });

  group('dashboard widget', () {
    testWidgets('shows counts, utilization and the next due date', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        testApp(
          const Scaffold(
            body: SingleChildScrollView(
              child: CardsDashboardCard(title: 'Credit cards'),
            ),
          ),
          overrides: <Override>[...signedInOverrides(), ...overrides()],
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('1 card · 1 due within 7 days'), findsOneWidget);
      expect(find.text('34.5 % of limit used'), findsOneWidget);
      expect(find.text('Next due · HDFC Regalia'), findsOneWidget);
    });

    testWidgets('empty state', (WidgetTester tester) async {
      when(() => api.summary()).thenAnswer((_) async => cardsSummary(count: 0));
      await tester.pumpWidget(
        testApp(
          const Scaffold(
            body: SingleChildScrollView(
              child: CardsDashboardCard(title: 'Credit cards'),
            ),
          ),
          overrides: <Override>[...signedInOverrides(), ...overrides()],
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('No credit cards managed yet.'), findsOneWidget);
    });
  });
}

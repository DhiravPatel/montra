import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart' show Ref;
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/kitty/application/kitty_providers.dart';
import 'package:montra_mobile/features/kitty/data/kitty_api.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_dashboard_card.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_held_line.dart';
import 'package:montra_mobile/features/people/data/people_api.dart';

import '../../helpers/cash_drawer_fakes.dart'
    show MockCashDrawerApi, cashDenominations;
import '../../helpers/finance_fakes.dart';
import '../../helpers/group_money_fakes.dart' show goaGroup;
import '../../helpers/kitty_fakes.dart';
import '../../helpers/people_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';

/// The page's main vertical scroll view (not the tab bar, a text field or
/// a screen underneath).
Finder pageScroll() => find
    .byWidgetPredicate(
      (Widget w) => w is Scrollable && w.axisDirection == AxisDirection.down,
    )
    .hitTestable()
    .first;

void main() {
  late MockKittyApi api;
  late MockPeopleApi people;
  late MockAccountsApi accounts;
  late MockCashDrawerApi cash;

  setUpAll(() {
    registerFinanceFallbacks();
    registerKittyFallbacks();
  });

  setUp(() {
    api = MockKittyApi();
    people = MockPeopleApi();
    accounts = MockAccountsApi();
    cash = MockCashDrawerApi();
    stubKitty(api);
    stubPeople(people);
    when(() => people.group(any())).thenAnswer((_) async => goaGroup());
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <AccountDto>[account()]);
    when(() => cash.denominations(any()))
        .thenAnswer((_) async => cashDenominations());
  });

  List<Override> overrides() => <Override>[
    kittyApiProvider.overrideWithValue(api),
    // Montra has no rate for the pair (the rate step is typed by hand).
    kittyMontraRateProvider.overrideWith(
      (Ref ref, (String, String) pair) async => null,
    ),
    peopleApiProvider.overrideWithValue(people),
    accountsApiProvider.overrideWithValue(accounts),
    cashDrawerApiProvider.overrideWithValue(cash),
  ];

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
  }) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.5;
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

  Future<void> openTab(WidgetTester tester, String tab) async {
    await tester.ensureVisible(find.widgetWithText(Tab, tab));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(Tab, tab));
    await tester.pumpAndSettle();
  }

  Future<void> scrollTo(WidgetTester tester, Finder finder) async {
    await tester.scrollUntilVisible(finder, 200, scrollable: pageScroll());
    await tester.pumpAndSettle();
  }

  const String detail = '/groups/$kGroup/kitties/$kKitty';

  /// Scrolls the current tab to its end (every action button is built).
  Future<void> toEnd(WidgetTester tester) async {
    for (int i = 0; i < 6; i++) {
      await tester.drag(pageScroll(), const Offset(0, -800));
      await tester.pumpAndSettle();
    }
  }

  group('detail', () {
    testWidgets('the holder sees cash on hand, its working and every tab', (
      WidgetTester tester,
    ) async {
      await pump(tester, detail);
      expect(find.text('Goa food'), findsWidgets);
      for (final String tab in <String>[
        'Overview',
        'Contributions',
        'Expenses',
        'Members',
        'History',
      ]) {
        expect(find.widgetWithText(Tab, tab), findsOneWidget);
      }
      expect(find.text('Cash on hand'), findsWidgets);
      expect(find.text('2 of 3 have paid'), findsOneWidget);
      await tester.tap(find.text('How this is worked out'));
      await tester.pumpAndSettle();
      expect(find.text('Kitty expenses (subtracted)'), findsOneWidget);

      await openTab(tester, 'Expenses');
      expect(find.text('Fish thali'), findsOneWidget);
      expect(find.textContaining('Your share'), findsOneWidget);

      await openTab(tester, 'Members');
      expect(find.text('Not yet paid'), findsWidgets);
      expect(find.text('Meera Iyer'), findsWidgets);
    });

    testWidgets('actions come from permissions: the holder confirms a '
        'reported contribution with its own version', (
      WidgetTester tester,
    ) async {
      when(() => api.answerContribution(any(), any(), any(), any()))
          .thenAnswer((_) async => kittyDetail());
      await pump(tester, detail);
      await toEnd(tester);
      expect(find.text('Count cash'), findsOneWidget);
      expect(find.text('Hand over'), findsOneWidget);
      expect(find.text('Close kitty'), findsOneWidget);

      await openTab(tester, 'Contributions');
      expect(find.text('To confirm'), findsOneWidget);
      await tester.tap(find.text('Confirm received').first);
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(ListTile, 'Confirm'));
      await tester.pumpAndSettle();
      final KittyContributionAction sent =
          verify(
                () => api.answerContribution(
                  kKitty,
                  'con-1',
                  KittyContributionAnswer.confirm,
                  captureAny(),
                ),
              ).captured.single
              as KittyContributionAction;
      expect(sent.version, 1);
      expect(find.text('Contribution confirmed.'), findsOneWidget);
    });

    testWidgets('a plain member never sees who has not paid or the holder '
        'actions', (WidgetTester tester) async {
      when(() => api.get(any())).thenAnswer(
        (_) async => kittyDetail(
          role: 'member',
          holder: kRavi,
          history: <Map<String, Object?>>[
            <String, Object?>{
              'id': 3,
              'kind': 'contribution_confirmed',
              'actor': kittyPerson(kRavi, 'Ravi Kumar'),
              'subject': kittyPerson(kMeera, 'Meera Iyer'),
              'amount': moneyJson('5000.00'),
              'params': <String, Object?>{},
              'created_at': '2026-11-02T08:00:00Z',
            },
            <String, Object?>{
              'id': 2,
              'kind': 'contribution_confirmed',
              'actor': kittyPerson(kRavi, 'Ravi Kumar'),
              'subject': kittyPerson(kMe, 'Asha Rao'),
              'amount': moneyJson('5000.00'),
              'params': <String, Object?>{},
              'created_at': '2026-11-02T07:00:00Z',
            },
          ],
        ),
      );
      await pump(tester, detail);
      expect(find.text('2 of 3 have paid'), findsOneWidget);
      await toEnd(tester);
      expect(find.text("I've paid"), findsOneWidget);
      expect(find.text('Count cash'), findsNothing);
      expect(find.text('Hand over'), findsNothing);
      expect(find.text('Record a contribution'), findsNothing);

      await openTab(tester, 'Contributions');
      expect(find.text('To confirm'), findsNothing);
      expect(find.text('Confirm received'), findsNothing);

      await openTab(tester, 'Members');
      expect(find.text('Not yet paid'), findsNothing);
      expect(find.text('Not paid yet'), findsNothing);

      await openTab(tester, 'History');
      await toEnd(tester);
      expect(
        find.text('Ravi Kumar confirmed a contribution from Asha Rao'),
        findsOneWidget,
      );
      expect(
        find.text('Ravi Kumar confirmed a contribution from Meera Iyer'),
        findsNothing,
        reason: 'who has paid is for the holder and admins only',
      );
    });

    testWidgets('nobody holds money without accepting: the asked holder '
        'accepts with the kitty version', (WidgetTester tester) async {
      when(() => api.get(any())).thenAnswer(
        (_) async => kittyDetail(
          state: 'draft',
          holderAccepted: false,
          permissions: kittyPermissionsJson(acceptHolding: true, edit: true),
        ),
      );
      when(() => api.step(any(), any(), version: any(named: 'version')))
          .thenAnswer((_) async => kittyDetail(state: 'collecting'));
      await pump(tester, detail);
      expect(
        find.text("You've been asked to hold this kitty's money"),
        findsOneWidget,
      );
      await tester.tap(find.text('Accept holding'));
      await tester.pumpAndSettle();
      verify(() => api.step(kKitty, KittyStep.acceptHolding, version: 4))
          .called(1);
    });

    testWidgets('others wait for the holder', (WidgetTester tester) async {
      when(() => api.get(any())).thenAnswer(
        (_) async => kittyDetail(
          state: 'draft',
          role: 'member',
          holder: kRavi,
          holderAccepted: false,
          permissions: kittyPermissionsJson(),
        ),
      );
      await pump(tester, detail);
      expect(
        find.text('Waiting for Ravi Kumar to accept holding the money.'),
        findsOneWidget,
      );
      expect(find.text('Accept holding'), findsNothing);
    });

    testWidgets('a group admin replaces a holder who deleted their account: '
        'any active member but the holder, who must accept', (
      WidgetTester tester,
    ) async {
      when(() => api.get(any())).thenAnswer(
        (_) async => kittyDetail(
          role: 'member',
          holder: kRavi,
          permissions: kittyPermissionsJson(
            contribute: true,
            replaceHolder: true,
          ),
        ),
      );
      final KittyDetailDto asked = kittyDetail(
        role: 'member',
        holder: kRavi,
        pendingHandover: handoverJson(
          from: kRavi,
          to: kMeera,
          replacement: true,
          requestedBy: kMe,
        ),
        permissions: kittyPermissionsJson(cancelHandover: true),
      );
      when(() => api.handOver(any(), any(), key: any(named: 'key')))
          .thenAnswer((_) async {
            when(() => api.get(any())).thenAnswer((_) async => asked);
            return asked;
          });
      await pump(tester, detail);
      expect(find.text('The holder deleted their account'), findsOneWidget);
      expect(find.textContaining('recorded as a difference'), findsOneWidget);
      await tester.tap(
        find.widgetWithText(FilledButton, 'Choose a new holder'),
      );
      await tester.pumpAndSettle();
      final Finder sheet = find.byType(BottomSheet);
      expect(
        find.descendant(of: sheet, matching: find.text('Meera Iyer')),
        findsOneWidget,
      );
      // The deleted holder is not offered.
      expect(
        find.descendant(of: sheet, matching: find.text('Ravi Kumar')),
        findsNothing,
      );
      await tester.tap(
        find.descendant(of: sheet, matching: find.text('Meera Iyer')),
      );
      await tester.pumpAndSettle();
      verify(() => api.handOver(kKitty, kMeera, key: any(named: 'key')))
          .called(1);
      expect(
        find.text(
          'Waiting for Meera Iyer to take over from the deleted holder.',
        ),
        findsOneWidget,
      );
      expect(find.text('The holder deleted their account'), findsNothing);
    });

    testWidgets(
      'the admin cancels a pending replacement (can_cancel_handover)',
      (WidgetTester tester) async {
        when(() => api.get(any())).thenAnswer(
          (_) async => kittyDetail(
            role: 'member',
            holder: kRavi,
            pendingHandover: handoverJson(
              from: kRavi,
              to: kMeera,
              replacement: true,
              requestedBy: kMe,
              version: 2,
            ),
            permissions: kittyPermissionsJson(cancelHandover: true),
          ),
        );
        when(
          () => api.answerHandover(any(), any(), any(), any()),
        ).thenAnswer((_) async => kittyDetail(role: 'member', holder: kRavi));
        await pump(tester, detail);
        await tester.tap(find.text('Cancel handover'));
        await tester.pumpAndSettle();
        final KittyHandoverAction sent =
            verify(
                  () => api.answerHandover(
                    kKitty,
                    'ho-1',
                    KittyHandoverAnswer.cancel,
                    captureAny(),
                  ),
                ).captured.single
                as KittyHandoverAction;
        expect(sent.version, 2);
      },
    );

    for (final Locale locale in const <Locale>[Locale('en'), Locale('hi')]) {
      testWidgets('the new holder of a replacement accepts without an amount '
          '($locale)', (WidgetTester tester) async {
        when(() => api.get(any())).thenAnswer(
          (_) async => kittyDetail(
            role: 'member',
            holder: kRavi,
            pendingHandover: handoverJson(
              from: kRavi,
              to: kMe,
              replacement: true,
              requestedBy: kMeera,
            ),
            permissions: memberPermissions(),
          ),
        );
        when(() => api.answerHandover(any(), any(), any(), any()))
            .thenAnswer((_) async => kittyDetail());
        await pump(tester, detail, locale: locale);
        final bool hi = locale.languageCode == 'hi';
        expect(
          find.text(
            hi
                ? 'आपसे यह किटी संभालने को कहा गया है'
                : "You're asked to take over this kitty",
          ),
          findsOneWidget,
        );
        await tester.tap(find.text(hi ? 'स्वीकार करें' : 'Accept').first);
        await tester.pumpAndSettle();
        final Finder dialog = find.byType(AlertDialog);
        expect(dialog, findsOneWidget);
        expect(
          find.descendant(of: dialog, matching: find.byType(TextField)),
          findsNothing,
        );
        await tester.tap(
          find.descendant(of: dialog, matching: find.byType(FilledButton)),
        );
        await tester.pumpAndSettle();
        final KittyHandoverAction sent =
            verify(
                  () => api.answerHandover(
                    kKitty,
                    'ho-1',
                    KittyHandoverAnswer.accept,
                    captureAny(),
                  ),
                ).captured.single
                as KittyHandoverAction;
        expect(sent.received, isNull);
      });
    }

    testWidgets('a kitty the user may not see is not found', (
      WidgetTester tester,
    ) async {
      when(() => api.get(any())).thenThrow(
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.notFound,
          statusCode: 404,
        ),
      );
      await pump(tester, detail);
      expect(find.widgetWithText(Tab, 'Overview'), findsNothing);
      // Not found is its own state (never "forbidden"), with the way back.
      expect(find.text("This kitty isn't available"), findsOneWidget);
      expect(find.text("Back to the group's kitties"), findsOneWidget);
      expect(find.text("You can't do this here"), findsNothing);
    });

    testWidgets('a member moves their position out of a kitty in another '
        'currency at the rate they confirm', (WidgetTester tester) async {
      when(() => api.get(any())).thenAnswer(
        (_) async => kittyDetail(
          role: 'member',
          holder: kRavi,
          currency: 'USD',
          permissions: kittyPermissionsJson(
            contribute: true,
            movePosition: true,
            moveNeedsRate: true,
          ),
        ),
      );
      when(
        () => api.step(
          any(),
          any(),
          version: any(named: 'version'),
          fxRate: any(named: 'fxRate'),
        ),
      ).thenAnswer((_) async => kittyDetail());
      await pump(tester, detail);
      await toEnd(tester);
      await tester.tap(find.text('Move my position to group balances'));
      await tester.pumpAndSettle();
      expect(
        find.text('Montra has no USD to INR rate. Enter the rate you use.'),
        findsOneWidget,
      );
      final Finder confirm = find.descendant(
        of: find.byType(AlertDialog),
        matching: find.widgetWithText(
          FilledButton,
          'Move my position to group balances',
        ),
      );
      await tester.tap(confirm);
      await tester.pumpAndSettle();
      expect(find.text('Enter a rate like 83.25.'), findsOneWidget);
      await tester.enterText(
        find.descendant(
          of: find.byType(AlertDialog),
          matching: find.byType(TextField),
        ),
        '83,50',
      );
      await tester.tap(confirm);
      await tester.pumpAndSettle();
      verify(
        () => api.step(
          kKitty,
          KittyStep.movePosition,
          version: 4,
          fxRate: '83.5',
        ),
      ).called(1);
    });

    testWidgets('loading shows a progress indicator', (
      WidgetTester tester,
    ) async {
      final Completer<KittyDetailDto> pending = Completer<KittyDetailDto>();
      when(() => api.get(any())).thenAnswer((_) => pending.future);
      final ({Widget app, GoRouter router}) r = routedApp(
        detail,
        overrides: overrides(),
      );
      await tester.pumpWidget(r.app);
      await tester.pump();
      expect(find.byType(CircularProgressIndicator), findsOneWidget);
      pending.complete(kittyDetail());
      await tester.pumpAndSettle();
      expect(find.text('Cash on hand'), findsWidgets);
    });
  });

  group('close plan', () {
    testWidgets('every person expands into their arithmetic; another rule '
        'can be previewed', (WidgetTester tester) async {
      await pump(tester, '$detail/close');
      expect(find.text('Close plan'), findsOneWidget);
      expect(
        find.text('Checked: the plan adds up to exactly zero.'),
        findsOneWidget,
      );
      expect(find.textContaining('Asha Rao → Ravi Kumar'), findsOneWidget);
      final Finder ravi = find.widgetWithText(ExpansionTile, 'Ravi Kumar');
      await scrollTo(tester, ravi);
      expect(find.text('= Position'), findsNothing);
      await tester.tap(ravi);
      await tester.pumpAndSettle();
      expect(find.text('Put in'), findsOneWidget);
      expect(find.text('= Position'), findsOneWidget);
      expect(find.text('= Ends up with'), findsOneWidget);

      await tester.drag(pageScroll(), const Offset(0, 3000));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(ChoiceChip, 'Return equally'));
      await tester.pumpAndSettle();
      verify(() => api.closePlan(kKitty, rule: 'return_equally')).called(1);
    });

    testWidgets('a member declines the treat; the plan goes back to rule '
        'selection', (WidgetTester tester) async {
      when(() => api.get(any())).thenAnswer(
        (_) async => kittyDetail(
          state: 'closing',
          role: 'member',
          holder: kRavi,
          closeRule: 'donate',
          treatDescription: 'Farewell dinner',
          closePlan: closePlanJson(rule: 'donate', frozen: true),
          permissions: kittyPermissionsJson(
            approveTreat: true,
            declineTreat: true,
          ),
        ),
      );
      when(
        () => api.step(
          any(),
          any(),
          version: any(named: 'version'),
          fxRate: any(named: 'fxRate'),
        ),
      ).thenAnswer((_) async => kittyDetail());
      await pump(tester, '$detail/close');
      await scrollTo(tester, find.text('Farewell dinner'));
      expect(find.text('Farewell dinner'), findsOneWidget);
      final Finder decline = find.widgetWithText(OutlinedButton, 'Decline');
      await scrollTo(tester, decline);
      await tester.tap(decline);
      await tester.pumpAndSettle();
      expect(find.text('Decline the treat?'), findsOneWidget);
      await tester.tap(
        find.descendant(
          of: find.byType(AlertDialog),
          matching: find.text('Decline'),
        ),
      );
      await tester.pumpAndSettle();
      verify(() => api.step(kKitty, KittyStep.declineTreat, version: 4))
          .called(1);
    });

    testWidgets('the holder chooses the rule again while the plan waits for '
        'one', (WidgetTester tester) async {
      when(() => api.get(any())).thenAnswer(
        (_) async => kittyDetail(
          state: 'closing',
          closeRule: 'donate',
          closeAwaitingRule: true,
          closeRound: 2,
          permissions: kittyPermissionsJson(close: true),
        ),
      );
      when(() => api.close(any(), any()))
          .thenAnswer((_) async => kittyDetail());
      await pump(tester, '$detail/close');
      expect(find.text('This kitty needs a close rule'), findsOneWidget);
      await tester.tap(find.widgetWithText(ChoiceChip, 'Return by usage'));
      await tester.pumpAndSettle();
      final Finder start = find.widgetWithText(FilledButton, 'Start closing');
      await scrollTo(tester, start);
      await tester.tap(start);
      await tester.pumpAndSettle();
      expect(find.text('Close with this rule instead?'), findsOneWidget);
      await tester.tap(
        find.descendant(
          of: find.byType(AlertDialog),
          matching: find.text('Close kitty'),
        ),
      );
      await tester.pumpAndSettle();
      final KittyCloseInput sent =
          verify(() => api.close(kKitty, captureAny())).captured.single
              as KittyCloseInput;
      expect(sent.version, 4);
      expect(sent.rule, KittyCloseInputRule.returnByUsage);
    });

    testWidgets('a member reports a settle-up payment with a method', (
      WidgetTester tester,
    ) async {
      when(() => api.get(any())).thenAnswer(
        (_) async => kittyDetail(
          state: 'closing',
          role: 'member',
          holder: kRavi,
          permissions: kittyPermissionsJson(),
          closePlan: closePlanJson(frozen: true),
          settlements: <Map<String, Object?>>[
            <String, Object?>{
              'id': 'set-1',
              'kind': 'top_up',
              'payer': kittyPerson(kMe, 'Asha Rao'),
              'payee': kittyPerson(kRavi, 'Ravi Kumar'),
              'amount': moneyJson('1000.00'),
              'method': 'cash',
              'status': 'proposed',
              'version': 2,
              'can_report': true,
              'can_confirm': false,
              'can_waive': false,
              'can_move': true,
              'move_needs_rate': false,
            },
          ],
        ),
      );
      when(() => api.answerSettlement(any(), any(), any(), any()))
          .thenAnswer((_) async => kittyDetail());
      await pump(tester, '$detail/close');
      expect(find.text('This plan was fixed when closing started.'), findsOne);
      expect(find.widgetWithText(ChoiceChip, 'Return equally'), findsNothing);
      final Finder report = find.widgetWithText(FilledButton, "I've paid");
      await scrollTo(tester, report);
      await tester.tap(report);
      await tester.pumpAndSettle();
      await tester.tap(find.text('UPI'));
      await tester.pumpAndSettle();
      final KittySettlementAction sent =
          verify(
                () => api.answerSettlement(
                  kKitty,
                  'set-1',
                  KittySettlementAnswer.report,
                  captureAny(),
                ),
              ).captured.single
              as KittySettlementAction;
      expect(sent.version, 2);
      expect(sent.method, KittySettlementActionMethod.upi);
    });
  });

  group('cards, widget and held money', () {
    testWidgets('the group list shows cards with progress, never who paid', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/groups/$kGroup/kitties');
      expect(find.text('Goa food'), findsOneWidget);
      expect(find.text('Held by you'), findsOneWidget);
      expect(find.text('2 of 3 have paid'), findsOneWidget);
      expect(find.text('1 to confirm'), findsOneWidget);
    });

    testWidgets('an empty group list says how to start', (
      WidgetTester tester,
    ) async {
      when(() => api.forGroup(any(), state: any(named: 'state')))
          .thenAnswer((_) async => <KittyDto>[]);
      await pump(tester, '/groups/$kGroup/kitties');
      expect(find.text('No open kitty'), findsOneWidget);
    });

    testWidgets('the dashboard widget shows each open kitty and position', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        testApp(
          const Scaffold(
            body: SingleChildScrollView(
              child: KittyDashboardCard(title: 'Kitties'),
            ),
          ),
          overrides: overrides(),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Goa food'), findsOneWidget);
      expect(find.textContaining('The kitty owes you'), findsOneWidget);

      when(() => api.mine()).thenAnswer((_) async => <KittyDto>[]);
      await tester.pumpWidget(const SizedBox());
      await tester.pumpWidget(
        testApp(
          const Scaffold(body: KittyDashboardCard(title: 'Kitties')),
          overrides: overrides(),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text("You're not in any open kitty."), findsOneWidget);
    });

    testWidgets('"Held for others" shows under the chosen account only', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        testApp(
          const Scaffold(
            body: Column(
              children: <Widget>[
                KittyHeldLine(accountId: 'acc-1'),
                KittyHeldLine(accountId: 'acc-2'),
              ],
            ),
          ),
          overrides: overrides(),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.textContaining('Held for others: '), findsOneWidget);
      expect(find.textContaining('in 1 kitty'), findsOneWidget);
    });
  });

  group('forms', () {
    testWidgets('"I\'ve paid" reports a contribution once, with a key', (
      WidgetTester tester,
    ) async {
      final List<String> keys = <String>[];
      when(() => api.contribute(any(), any(), key: any(named: 'key')))
          .thenAnswer((Invocation i) async {
            keys.add(i.namedArguments[#key] as String);
            return kittyDetail();
          });
      await pump(tester, '$detail/contribute');
      expect(find.textContaining('Your pledge'), findsOneWidget);
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Amount'),
        '2500',
      );
      await tester.tap(find.widgetWithText(ChoiceChip, 'UPI'));
      final Finder submit = find.widgetWithText(FilledButton, 'Report payment');
      await scrollTo(tester, submit);
      await tester.tap(submit);
      await tester.pumpAndSettle();
      final KittyContributionInput sent =
          verify(
                () => api.contribute(
                  kKitty,
                  captureAny(),
                  key: any(named: 'key'),
                ),
              ).captured.single
              as KittyContributionInput;
      expect(sent.amount, '2500.00');
      expect(sent.method, KittyContributionInputMethod.upi);
      expect(sent.contributorUserId, isNull);
      expect(keys.single, isNotEmpty);
    });

    testWidgets('a member without the right sees why, not the form', (
      WidgetTester tester,
    ) async {
      when(() => api.get(any())).thenAnswer(
        (_) async => kittyDetail(
          role: 'member',
          holder: kRavi,
          permissions: kittyPermissionsJson(contribute: true),
        ),
      );
      await pump(tester, '$detail/count');
      // Permission denied is its own state, not "not found".
      expect(find.text("You can't do this here"), findsOneWidget);
      expect(
        find.text(
          "Only the holder can count this kitty's cash while it is open.",
        ),
        findsOneWidget,
      );
      expect(find.text("This kitty isn't available"), findsNothing);
    });

    testWidgets('a missed expense opens add-expense paid from the kitty', (
      WidgetTester tester,
    ) async {
      final GoRouter router = await pump(tester, '$detail/count');
      await tester.tap(find.text('Count notes and coins'));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Total counted'),
        '5800',
      );
      await tester.pumpAndSettle();
      final Finder missed = find.widgetWithText(
        RadioListTile<String>,
        'A missed expense',
      );
      await scrollTo(tester, missed);
      await tester.tap(missed);
      await tester.pumpAndSettle();
      final Finder add = find.widgetWithText(
        OutlinedButton,
        'Add the missed expense',
      );
      await scrollTo(tester, add);
      await tester.tap(add);
      await tester.pumpAndSettle();
      expect(
        router.state.uri.toString(),
        '/groups/$kGroup/expenses/new?kitty=$kKitty',
      );
    });

    testWidgets('a count that differs needs a reason', (
      WidgetTester tester,
    ) async {
      when(() => api.countCash(any(), any(), key: any(named: 'key')))
          .thenAnswer((_) async => kittyDetail());
      await pump(tester, '$detail/count');
      await tester.tap(find.text('Count notes and coins'));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Total counted'),
        '5800',
      );
      await tester.pumpAndSettle();
      expect(find.textContaining('less than cash on hand'), findsOneWidget);
      final Finder save = find.widgetWithText(FilledButton, 'Save count');
      await scrollTo(tester, save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      verifyNever(() => api.countCash(any(), any(), key: any(named: 'key')));
      final Finder unexplained = find.widgetWithText(
        RadioListTile<String>,
        'Unexplained',
      );
      await scrollTo(tester, unexplained);
      await tester.tap(unexplained);
      await tester.pumpAndSettle();
      await scrollTo(tester, save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      final KittyCashCountInput sent =
          verify(
                () =>
                    api.countCash(kKitty, captureAny(), key: any(named: 'key')),
              ).captured.single
              as KittyCashCountInput;
      expect(sent.counted, '5800.00');
      expect(sent.reason, KittyCashCountInputReason.unexplained);
      expect(sent.treatment, KittyCashCountInputTreatment.holderAbsorbs);
    });
  });

  group('large text', () {
    for (final Locale locale in <Locale>[
      const Locale('en'),
      const Locale('hi'),
    ]) {
      testWidgets('kitty screens fit at 200% text ($locale)', (
        WidgetTester tester,
      ) async {
        tester.view.physicalSize = const Size(1080, 2340);
        tester.view.devicePixelRatio = 3;
        tester.platformDispatcher.textScaleFactorTestValue = 2;
        addTearDown(tester.view.reset);
        addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
        final ({Widget app, GoRouter router}) r = routedApp(
          '/groups/$kGroup/kitties',
          overrides: overrides(),
          locale: locale,
        );
        await tester.pumpWidget(r.app);
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull, reason: 'list');
        for (final String location in <String>[
          detail,
          '/groups/$kGroup/kitties/new',
          '$detail/settings',
          '$detail/contribute',
          '$detail/contribute?record=1',
          '$detail/count',
          '$detail/top-up',
          '$detail/close',
        ]) {
          unawaited(r.router.push<Object?>(location));
          await tester.pumpAndSettle();
          for (int i = 0; i < 8; i++) {
            await tester.drag(pageScroll(), const Offset(0, -600));
            await tester.pumpAndSettle();
          }
          expect(tester.takeException(), isNull, reason: location);
          r.router.pop();
          await tester.pumpAndSettle();
        }
      });
    }
  });
}

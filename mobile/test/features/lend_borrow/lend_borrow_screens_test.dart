import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/lend_borrow/data/lend_borrow_api.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/lend_borrow_dashboard_card.dart';
import 'package:montra_mobile/features/people/data/people_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/lend_borrow_fakes.dart';
import '../../helpers/people_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';

void main() {
  late MockLendBorrowApi api;
  late MockAccountsApi accounts;
  late MockPeopleApi people;

  setUpAll(() {
    registerFinanceFallbacks();
    registerLendBorrowFallbacks();
  });

  setUp(() {
    api = MockLendBorrowApi();
    accounts = MockAccountsApi();
    people = MockPeopleApi();
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <AccountDto>[account()]);
    stubPeople(people);
    when(() => people.group(any())).thenThrow(offline);
    when(() => api.summary()).thenAnswer((_) async => summaryDto());
    when(
      () => api.ious(
        tab: any(named: 'tab'),
        personUserId: any(named: 'personUserId'),
        personName: any(named: 'personName'),
      ),
    ).thenAnswer((Invocation i) async {
      final String tab = i.namedArguments[#tab] as String;
      return tab == 'money'
          ? <Ioudto>[
              iouRow(),
              iouRow(
                id: 'iou-2',
                role: 'borrower',
                status: 'pending_confirmation',
                overdue: true,
                waitingForMe: const <String>['confirm'],
                person: personRefJson(userId: null, name: 'Mohan'),
                currency: 'USD',
                remaining: '50.00',
              ),
            ]
          : <Ioudto>[iouRow(id: 'iou-9', status: 'settled')];
    });
    when(() => api.items(tab: any(named: 'tab')))
        .thenAnswer((_) async => <ItemLoanDto>[itemLoan()]);
    when(() => api.iou(any())).thenAnswer((_) async => iouDetail());
    when(() => api.item(any())).thenAnswer((_) async => itemLoan());
  });

  List<Override> overrides() => <Override>[
    lendBorrowApiProvider.overrideWithValue(api),
    accountsApiProvider.overrideWithValue(accounts),
    peopleApiProvider.overrideWithValue(people),
  ];

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
  }) async {
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
      locale: locale,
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
      200,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
  }

  group('home', () {
    testWidgets(
      'totals stay per currency; tabs show money, things and settled',
      (WidgetTester tester) async {
        when(() => api.summary()).thenAnswer(
          (_) async => summaryDto(
            waiting: 1,
            totals: <Map<String, Object?>>[
              totalsJson(),
              totalsJson(
                currency: 'USD',
                owed: '0.00',
                owe: '50.00',
                net: '-50.00',
                overdue: 1,
              ),
            ],
          ),
        );
        await pump(tester, '/lend-borrow');

        expect(find.text('Lend & Borrow'), findsWidgets);
        expect(find.text('In INR'), findsOneWidget);
        expect(find.text('In USD'), findsOneWidget);
        expect(find.text('Owed to me'), findsNWidgets(2));
        expect(find.text('1 thing waits for your answer'), findsOneWidget);
        expect(find.textContaining('Next promise: Ravi Kumar'), findsOneWidget);
        expect(
          find.text(
            'Amounts are recorded by the people involved, not guaranteed.',
          ),
          findsOneWidget,
        );

        await scrollTo(tester, find.text('Mohan'));
        expect(find.text('Ravi Kumar'), findsWidgets);
        expect(find.text('Overdue'), findsWidgets);
        expect(find.text('Please confirm'), findsOneWidget);
        expect(find.text('Private record'), findsNothing);

        await tester.scrollUntilVisible(
          find.text('Things'),
          -200,
          scrollable: find.byType(Scrollable).first,
        );
        await tester.tap(find.text('Things'));
        await tester.pumpAndSettle();
        expect(find.text('Drill'), findsOneWidget);
        expect(find.text('Lent to Amit'), findsOneWidget);

        await tester.tap(find.text('Settled'));
        await tester.pumpAndSettle();
        verify(
          () => api.ious(
            tab: 'settled',
            personUserId: any(named: 'personUserId'),
            personName: any(named: 'personName'),
          ),
        ).called(1);
        verify(() => api.items(tab: 'closed')).called(1);
      },
    );

    testWidgets('empty lists say how to start', (WidgetTester tester) async {
      when(() => api.summary()).thenAnswer(
        (_) async => summaryDto(
          totals: const <Map<String, Object?>>[],
          nextPromise: false,
        ),
      );
      when(
        () => api.ious(
          tab: any(named: 'tab'),
          personUserId: any(named: 'personUserId'),
          personName: any(named: 'personName'),
        ),
      ).thenAnswer((_) async => <Ioudto>[]);
      await pump(tester, '/lend-borrow');
      expect(find.text('Nothing open right now.'), findsOneWidget);
      await scrollTo(tester, find.text('No money lent or borrowed'));
      expect(find.text('No money lent or borrowed'), findsOneWidget);
    });

    testWidgets('a failed list shows the error with a retry', (
      WidgetTester tester,
    ) async {
      int calls = 0;
      when(
        () => api.ious(
          tab: any(named: 'tab'),
          personUserId: any(named: 'personUserId'),
          personName: any(named: 'personName'),
        ),
      ).thenAnswer((_) async {
        calls++;
        if (calls == 1) {
          throw offline;
        }
        return <Ioudto>[iouRow()];
      });
      await pump(tester, '/lend-borrow');
      await scrollTo(tester, find.text('Try again').last);
      expect(find.text("You're offline"), findsOneWidget);
      await tester.tap(find.text('Try again').last);
      await tester.pumpAndSettle();
      expect(find.text('Ravi Kumar'), findsWidgets);
    });

    testWidgets('New offers money and things', (WidgetTester tester) async {
      final GoRouter router = await pump(tester, '/lend-borrow');
      await tester.tap(find.text('New').last);
      await tester.pumpAndSettle();
      expect(find.text('I lent money'), findsOneWidget);
      expect(find.text('I borrowed something'), findsOneWidget);
      await tester.tap(find.text('I borrowed money'));
      await tester.pumpAndSettle();
      expect(locationOf(router), '/lend-borrow/ious/new?direction=borrowed');
    });
  });

  group('IOU detail', () {
    testWidgets('buttons come from actions; the calculation is shown in full', (
      WidgetTester tester,
    ) async {
      when(() => api.iou('iou-1')).thenAnswer(
        (_) async => iouDetail(
          actions: iouActionsJson(
            recordRepayment: true,
            sendReminder: true,
            forgive: true,
            proposeChange: true,
          ),
          myNote: 'Cash from the locker',
        ),
      );
      await pump(tester, '/lend-borrow/ious/iou-1');

      expect(find.text('Owed to you'), findsOneWidget);
      expect(find.text('Record repayment'), findsOneWidget);
      expect(find.text('Send a reminder'), findsOneWidget);
      expect(find.text('Forgive'), findsOneWidget);
      expect(find.text('Propose a change'), findsOneWidget);
      expect(find.text('Confirm'), findsNothing);
      expect(find.text('Decline'), findsNothing);

      await scrollTo(tester, find.text('Rounding difference'));
      expect(find.text('147.94520548 INR'), findsWidgets);
      expect(find.text('-0.00479452 INR'), findsOneWidget);
      expect(find.textContaining('× 12 % × 45/365'), findsOneWidget);
      expect(
        find.text(
          'Simple interest only: it never compounds and there are no fees.',
        ),
        findsOneWidget,
      );

      await scrollTo(tester, find.text('Cash from the locker'));
      expect(
        find.text(
          'Only you see this note; it is never shown to the other person.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('the borrower confirms with the displayed version', (
      WidgetTester tester,
    ) async {
      when(() => api.iou('iou-1')).thenAnswer(
        (_) async => iouDetail(
          role: 'borrower',
          status: 'pending_confirmation',
          actions: iouActionsJson(
            confirm: true,
            decline: true,
            proposeChange: true,
          ),
        ),
      );
      when(() => api.confirm(any(), any()))
          .thenAnswer((_) async => iouDetail(role: 'borrower', version: 4));
      await pump(tester, '/lend-borrow/ious/iou-1');
      expect(find.text('Suggest a change'), findsOneWidget);
      expect(find.text('You owe'), findsOneWidget);

      await tester.tap(find.widgetWithText(FilledButton, 'Confirm'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Confirm').last);
      await tester.pumpAndSettle();

      final IouConfirmInput sent =
          verify(() => api.confirm('iou-1', captureAny())).captured.single
              as IouConfirmInput;
      expect(sent.version, 3);
      expect(sent.accountId, isNull);
      expect(find.text('Loan confirmed.'), findsOneWidget);
    });

    testWidgets('a stale version reloads and says so', (
      WidgetTester tester,
    ) async {
      when(() => api.iou('iou-1')).thenAnswer(
        (_) async => iouDetail(actions: iouActionsJson(sendReminder: true)),
      );
      when(() => api.remind(any()))
          .thenThrow(serverError(ErrorObjectCode.versionConflict, status: 409));
      await pump(tester, '/lend-borrow/ious/iou-1');
      await tester.tap(find.text('Send a reminder'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Send'));
      await tester.pumpAndSettle();
      expect(find.textContaining('changed'), findsWidgets);
      verify(() => api.iou('iou-1')).called(2);
    });

    testWidgets('reminder limits are told in words', (
      WidgetTester tester,
    ) async {
      when(() => api.iou('iou-1')).thenAnswer(
        (_) async => iouDetail(actions: iouActionsJson(sendReminder: true)),
      );
      when(() => api.remind(any())).thenThrow(
        serverError(
          ErrorObjectCode.domainRuleViolation,
          details: const <Detail>[
            Detail(code: 'reminder_too_soon', message: 'server'),
          ],
        ),
      );
      await pump(tester, '/lend-borrow/ious/iou-1');
      await tester.tap(find.text('Send a reminder'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Send'));
      await tester.pumpAndSettle();
      expect(
        find.text('You can send one reminder a week for each loan.'),
        findsOneWidget,
      );
    });

    testWidgets('the lender answers a reported repayment with its version', (
      WidgetTester tester,
    ) async {
      when(() => api.iou('iou-1')).thenAnswer(
        (_) async => iouDetail(
          repayments: <Map<String, Object?>>[repaymentJson(version: 7)],
        ),
      );
      when(
        () => api.answerRepayment(
          any(),
          any(),
          any(),
          confirm: any(named: 'confirm'),
        ),
      ).thenAnswer((_) async => iouDetail());
      await pump(tester, '/lend-borrow/ious/iou-1');
      await scrollTo(tester, find.text('Waiting for the lender'));
      final Finder confirm = find.widgetWithText(FilledButton, 'Confirm');
      await tester.ensureVisible(confirm);
      await tester.tap(confirm);
      await tester.pumpAndSettle();
      final IouRepaymentActionInput input =
          verify(
                () => api.answerRepayment(
                  'iou-1',
                  'rep-1',
                  captureAny(),
                  confirm: true,
                ),
              ).captured.single
              as IouRepaymentActionInput;
      expect(input.version, 7);
    });

    testWidgets('records the user may not see read as not found', (
      WidgetTester tester,
    ) async {
      when(() => api.iou('iou-x'))
          .thenThrow(serverError(ErrorObjectCode.notFound, status: 404));
      await pump(tester, '/lend-borrow/ious/iou-x');
      expect(find.byIcon(Icons.error_outline), findsOneWidget);
      expect(find.text('Try again'), findsOneWidget);
    });
  });

  group('forms', () {
    testWidgets('a private record with a typed name is created idempotently', (
      WidgetTester tester,
    ) async {
      when(() => api.createIou(any(), key: any(named: 'key'))).thenAnswer(
        (_) async => iouDetail(id: 'iou-new', visibility: 'private'),
      );
      final GoRouter router = await pump(
        tester,
        '/lend-borrow/ious/new?direction=lent',
      );
      await tester.tap(find.text('Someone else'));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Their name'),
        'Mohan',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Amount'),
        '2500',
      );
      await scrollTo(tester, find.text('Save record'));
      await tester.tap(find.text('Save record'));
      await tester.pumpAndSettle();

      final VerificationResult v = verify(
        () => api.createIou(captureAny(), key: captureAny(named: 'key')),
      );
      final IouInput input = v.captured.first as IouInput;
      expect(input.direction, IouInputDirection.lent);
      expect(input.counterpartName, 'Mohan');
      expect(input.counterpartUserId, isNull);
      expect(input.amount, '2500.00');
      expect(input.currency, 'INR');
      expect((v.captured[1] as String).length, greaterThanOrEqualTo(8));
      expect(locationOf(router), '/lend-borrow/ious/iou-new');
    });

    testWidgets('a friend must be chosen for a shared record', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/lend-borrow/ious/new');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Amount'),
        '100',
      );
      await scrollTo(tester, find.text('Save record'));
      await tester.tap(find.text('Save record'));
      await tester.pumpAndSettle();
      verifyNever(() => api.createIou(any(), key: any(named: 'key')));
      await tester.scrollUntilVisible(
        find.text('Choose a friend.'),
        -200,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.text('Choose a friend.'), findsOneWidget);
    });

    testWidgets('a repayment above what remains is refused in words', (
      WidgetTester tester,
    ) async {
      when(() => api.iou('iou-1')).thenAnswer(
        (_) async => iouDetail(actions: iouActionsJson(recordRepayment: true)),
      );
      when(() => api.recordRepayment(any(), any(), key: any(named: 'key')))
          .thenThrow(
            serverError(
              ErrorObjectCode.domainRuleViolation,
              details: const <Detail>[
                Detail(
                  code: 'repayment_exceeds_remaining',
                  message: 'server',
                  params: <String, String>{
                    'remaining_minor': '1014795',
                    'currency': 'INR',
                  },
                ),
              ],
            ),
          );
      await pump(tester, '/lend-borrow/ious/iou-1/repay');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Amount in INR'),
        '20000',
      );
      final Finder submit = find.byType(SubmitButton);
      await scrollTo(tester, submit);
      await tester.tap(submit);
      await tester.pumpAndSettle();
      await tester.scrollUntilVisible(
        find.textContaining('This is more than what remains'),
        -200,
        scrollable: find.byType(Scrollable).first,
      );
      expect(find.textContaining('10,147.95'), findsWidgets);
    });

    testWidgets('a repayment form is refused when the action is not offered', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/lend-borrow/ious/iou-1/repay');
      expect(find.text("This can't be done now"), findsOneWidget);
    });
  });

  group('things', () {
    testWidgets('the borrower confirms having it with the version', (
      WidgetTester tester,
    ) async {
      when(() => api.item('item-1')).thenAnswer(
        (_) async => itemLoan(
          role: 'borrower',
          actions: itemActionsJson(acknowledge: true),
        ),
      );
      when(
        () => api.acknowledge(
          any(),
          accept: any(named: 'accept'),
          version: any(named: 'version'),
        ),
      ).thenAnswer((_) async => itemLoan(role: 'borrower'));
      await pump(tester, '/lend-borrow/items/item-1');
      expect(find.text('Please confirm you have it'), findsOneWidget);
      await tester.tap(find.text('I have it'));
      await tester.pumpAndSettle();
      verify(() => api.acknowledge('item-1', accept: true, version: 2))
          .called(1);
    });
  });

  group('dashboard widget', () {
    testWidgets('shows owed to me, I owe and the next promise', (
      WidgetTester tester,
    ) async {
      await tester.pumpWidget(
        testApp(
          const Scaffold(
            body: SingleChildScrollView(
              child: LendBorrowDashboardCard(title: 'Lend & Borrow'),
            ),
          ),
          overrides: overrides(),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Owed to me:'), findsOneWidget);
      expect(find.text('I owe:'), findsOneWidget);
      expect(find.textContaining('Next promise'), findsOneWidget);
    });

    testWidgets('has its own error state', (WidgetTester tester) async {
      when(() => api.summary()).thenThrow(offline);
      await tester.pumpWidget(
        testApp(
          const Scaffold(body: LendBorrowDashboardCard(title: 'Lend & Borrow')),
          overrides: overrides(),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Try again'), findsOneWidget);
    });
  });

  for (final Locale locale in <Locale>[
    const Locale('en'),
    const Locale('hi'),
  ]) {
    testWidgets('screens fit at 200% text ($locale)', (
      WidgetTester tester,
    ) async {
      when(() => api.iou(any())).thenAnswer(
        (_) async => iouDetail(
          overdue: true,
          warnings: const <String>[
            'linked_transaction_voided',
            'declined_transfer_open',
          ],
          actions: iouActionsJson(
            recordRepayment: true,
            sendReminder: true,
            forgive: true,
            proposeChange: true,
            linkAccount: true,
            resolveDeclinedTransfer: true,
          ),
          repayments: <Map<String, Object?>>[repaymentJson()],
          proposals: <Map<String, Object?>>[
            <String, Object?>{
              'id': 'p-1',
              'proposed_by_me': false,
              'status': 'pending',
              'changes': <String, Object?>{
                'amount': moneyJson('12000.00'),
                'clear_promise_date': false,
                'clear_interest': true,
                'clear_shared_terms': false,
              },
              'message': 'Can we make it 12k?',
              'created_at': '2026-11-14T08:00:00Z',
            },
          ],
        ),
      );
      when(
        () => api.person(
          userId: any(named: 'userId'),
          name: any(named: 'name'),
        ),
      ).thenAnswer((Invocation i) async {
        if (i.namedArguments[#name] == 'Nobody') {
          throw serverError(ErrorObjectCode.notFound, status: 404);
        }
        return LendBorrowPersonDto.fromJson(<String, Object?>{
          'person': personRefJson(),
          'totals': <Object?>[totalsJson()],
          'ious': <Object?>[iouJson()],
          'items': <Object?>[itemLoanJson()],
          'label': 'x',
        });
      });
      when(() => api.item(any())).thenAnswer(
        (_) async => itemLoan(
          acknowledgement: 'confirmed',
          actions: itemActionsJson(
            proposeChange: true,
            markReturned: true,
            close: true,
            giveAway: true,
          ),
          proposals: <Map<String, Object?>>[itemProposalJson()],
        ),
      );
      tester.view.physicalSize = const Size(1080, 2340);
      tester.view.devicePixelRatio = 3;
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.view.reset);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      final GoRouter router = await pump(
        tester,
        '/lend-borrow',
        locale: locale,
      );
      expect(tester.takeException(), isNull, reason: 'home');
      for (final String location in <String>[
        '/lend-borrow/ious/iou-1',
        '/lend-borrow/ious/new',
        '/lend-borrow/items/new',
        '/lend-borrow/ious/iou-1/repay',
        '/lend-borrow/ious/iou-1/propose',
        '/lend-borrow/ious/iou-1/forgive',
        '/lend-borrow/items/item-1',
        '/lend-borrow/items/item-1/propose',
        '/lend-borrow/items/item-1/close',
        '/lend-borrow/person?user_id=u-ravi',
        '/lend-borrow/person?name=Nobody',
        '/lend-borrow/group-conversions/new?group_id=grp-home&other_user_id=u-ravi&amount=10.00',
      ]) {
        unawaited(router.push<Object?>(location));
        await tester.pumpAndSettle();
        for (int i = 0; i < 8; i++) {
          await tester.drag(
            find.byType(Scrollable).first,
            const Offset(0, -600),
          );
          await tester.pumpAndSettle();
        }
        expect(tester.takeException(), isNull, reason: location);
        router.pop();
        await tester.pumpAndSettle();
      }
    });
  }
}

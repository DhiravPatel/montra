import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_en.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/calendar/presentation/calendar_screen.dart';
import 'package:montra_mobile/features/lend_borrow/data/lend_borrow_api.dart';
import 'package:montra_mobile/features/people/data/people_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/lend_borrow_fakes.dart';
import '../../helpers/people_fakes.dart';
import '../../helpers/router_app.dart';

/// The Lend & Borrow audit fixes: forgiving with or without the Gift
/// Register, proposals on money and things, who confirms a shared item,
/// lost or damaged items, the person view, moving a group balance, linking
/// an existing transaction and a declined loan's transfer.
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
    when(() => api.iou(any())).thenAnswer((_) async => iouDetail());
    when(() => api.item(any())).thenAnswer((_) async => itemLoan());
  });

  List<Override> overrides() => <Override>[
    lendBorrowApiProvider.overrideWithValue(api),
    accountsApiProvider.overrideWithValue(accounts),
    peopleApiProvider.overrideWithValue(people),
  ];

  Future<GoRouter> pump(WidgetTester tester, String location) async {
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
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

  group('forgive', () {
    Future<IouForgiveInput> forgive(
      WidgetTester tester, {
      required bool turnOff,
    }) async {
      when(() => api.iou('iou-1')).thenAnswer(
        (_) async => iouDetail(actions: iouActionsJson(forgive: true)),
      );
      when(() => api.forgive(any(), any()))
          .thenAnswer((_) async => iouDetail(status: 'forgiven', version: 4));
      await pump(tester, '/lend-borrow/ious/iou-1');
      await tester.tap(find.text('Forgive'));
      await tester.pumpAndSettle();
      final Finder toggle = find.widgetWithText(
        SwitchListTile,
        'Also add it to my Gift Register',
      );
      await scrollTo(tester, toggle);
      expect(tester.widget<SwitchListTile>(toggle).value, isTrue);
      if (turnOff) {
        await tester.tap(toggle);
        await tester.pumpAndSettle();
        expect(tester.widget<SwitchListTile>(toggle).value, isFalse);
      }
      final Finder submit = find.byType(SubmitButton);
      await scrollTo(tester, submit);
      await tester.tap(submit);
      // The button shows progress while the confirmation is open.
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      expect(find.text('Forgive this amount?'), findsOneWidget);
      await tester.tap(find.text('Forgive').last);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      return verify(() => api.forgive('iou-1', captureAny())).captured.single
          as IouForgiveInput;
    }

    testWidgets('records a gift given by default', (WidgetTester tester) async {
      final IouForgiveInput sent = await forgive(tester, turnOff: false);
      expect(sent.recordAsGift, isTrue);
      expect(sent.version, 3);
      expect(sent.amount, isNull);
    });

    testWidgets('the Gift Register entry is optional', (
      WidgetTester tester,
    ) async {
      final IouForgiveInput sent = await forgive(tester, turnOff: true);
      expect(sent.recordAsGift, isFalse);
      expect(sent.toJson()['record_as_gift'], false);
    });
  });

  group('IOU proposals', () {
    testWidgets('a proposal sends only what changed with the version', (
      WidgetTester tester,
    ) async {
      when(() => api.iou('iou-1')).thenAnswer(
        (_) async => iouDetail(actions: iouActionsJson(proposeChange: true)),
      );
      when(() => api.propose(any(), any()))
          .thenAnswer((_) async => iouDetail());
      await pump(tester, '/lend-borrow/ious/iou-1');
      await tester.tap(find.text('Propose a change'));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Amount given'),
        '12000',
      );
      final Finder submit = find.byType(SubmitButton);
      await scrollTo(tester, submit);
      await tester.tap(submit);
      await tester.pumpAndSettle();
      final IouProposalInput sent =
          verify(() => api.propose('iou-1', captureAny())).captured.single
              as IouProposalInput;
      expect(sent.version, 3);
      expect(sent.amount, '12000.00');
      expect(sent.promiseDate, isNull);
      expect(sent.sharedTerms, isNull);
    });

    Map<String, Object?> proposal({required bool mine}) => <String, Object?>{
      'id': 'p-1',
      'proposed_by_me': mine,
      'status': 'pending',
      'changes': <String, Object?>{
        'amount': moneyJson('12000.00'),
        'clear_promise_date': false,
        'clear_interest': false,
        'clear_shared_terms': false,
      },
      'created_at': '2026-11-14T08:00:00Z',
    };

    for (final String action in <String>['accept', 'reject']) {
      testWidgets('the other person can $action it', (
        WidgetTester tester,
      ) async {
        when(() => api.iou('iou-1')).thenAnswer(
          (_) async => iouDetail(
            proposals: <Map<String, Object?>>[proposal(mine: false)],
          ),
        );
        when(
          () => api.answerProposal(
            any(),
            any(),
            any(),
            version: any(named: 'version'),
          ),
        ).thenAnswer((_) async => iouDetail(version: 4));
        await pump(tester, '/lend-borrow/ious/iou-1');
        expect(find.text('Ravi Kumar proposed'), findsOneWidget);
        expect(find.text('Withdraw'), findsNothing);
        final Finder button = find.text(
          action == 'accept' ? 'Accept' : 'Reject',
        );
        await scrollTo(tester, button);
        await tester.tap(button);
        await tester.pumpAndSettle();
        verify(() => api.answerProposal('iou-1', 'p-1', action, version: 3))
            .called(1);
      });
    }

    testWidgets('the proposer withdraws it', (WidgetTester tester) async {
      when(() => api.iou('iou-1')).thenAnswer(
        (_) async =>
            iouDetail(proposals: <Map<String, Object?>>[proposal(mine: true)]),
      );
      when(
        () => api.answerProposal(
          any(),
          any(),
          any(),
          version: any(named: 'version'),
        ),
      ).thenAnswer((_) async => iouDetail(version: 4));
      await pump(tester, '/lend-borrow/ious/iou-1');
      expect(find.text('You proposed'), findsOneWidget);
      expect(find.text('Accept'), findsNothing);
      await scrollTo(tester, find.text('Withdraw'));
      await tester.tap(find.text('Withdraw'));
      await tester.pumpAndSettle();
      verify(() => api.answerProposal('iou-1', 'p-1', 'withdraw', version: 3))
          .called(1);
      expect(find.text('Proposal withdrawn.'), findsOneWidget);
    });
  });

  group('who confirms a shared item', () {
    testWidgets('the borrower confirms they have it', (
      WidgetTester tester,
    ) async {
      when(() => api.item('item-1')).thenAnswer(
        (_) async => itemLoan(
          role: 'borrower',
          owned: false,
          actions: itemActionsJson(acknowledge: true),
        ),
      );
      await pump(tester, '/lend-borrow/items/item-1');
      expect(find.text('Please confirm you have it'), findsOneWidget);
      expect(find.text('I have it'), findsOneWidget);
      expect(find.text("I don't have it"), findsOneWidget);
      expect(find.text('I lent it'), findsNothing);
    });

    testWidgets('for a borrowed record, the lender confirms they lent it', (
      WidgetTester tester,
    ) async {
      when(() => api.item('item-1')).thenAnswer(
        (_) async => itemLoan(
          owned: false,
          actions: itemActionsJson(acknowledge: true, markReturned: true),
        ),
      );
      when(
        () => api.acknowledge(
          any(),
          accept: any(named: 'accept'),
          version: any(named: 'version'),
        ),
      ).thenAnswer((_) async => itemLoan(owned: false));
      await pump(tester, '/lend-borrow/items/item-1');
      expect(find.text('Please confirm you lent it'), findsOneWidget);
      expect(find.text('I have it'), findsNothing);
      await tester.tap(find.text("I didn't lend this"));
      await tester.pumpAndSettle();
      expect(find.text("You didn't lend it?"), findsOneWidget);
      expect(
        find.text("The borrower is told that you didn't lend it."),
        findsOneWidget,
      );
      await tester.tap(find.text("I didn't lend this").last);
      await tester.pumpAndSettle();
      verify(() => api.acknowledge('item-1', accept: false, version: 2))
          .called(1);
    });

    testWidgets('the borrower who recorded it waits for the lender', (
      WidgetTester tester,
    ) async {
      when(() => api.item('item-1'))
          .thenAnswer((_) async => itemLoan(role: 'borrower', owned: true));
      await pump(tester, '/lend-borrow/items/item-1');
      expect(
        find.text('Waiting for them to confirm they lent it'),
        findsOneWidget,
      );
      expect(find.text('I have it'), findsNothing);
      expect(find.text('I lent it'), findsNothing);
    });
  });

  group('item proposals', () {
    testWidgets('a confirmed loan offers a proposal, not an edit', (
      WidgetTester tester,
    ) async {
      when(() => api.item('item-1')).thenAnswer(
        (_) async => itemLoan(
          acknowledgement: 'confirmed',
          actions: itemActionsJson(proposeChange: true, markReturned: true),
        ),
      );
      when(() => api.proposeItemChange(any(), any()))
          .thenAnswer((_) async => itemLoan(acknowledgement: 'confirmed'));
      final GoRouter router = await pump(tester, '/lend-borrow/items/item-1');
      expect(find.byTooltip('Edit item record'), findsNothing);
      await tester.tap(find.text('Propose a change'));
      await tester.pumpAndSettle();
      expect(locationOf(router), '/lend-borrow/items/item-1/propose');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'What is it?'),
        'Bosch drill',
      );
      final Finder submit = find.byType(SubmitButton);
      await scrollTo(tester, submit);
      await tester.tap(submit);
      await tester.pumpAndSettle();
      final ItemLoanProposalInput sent =
          verify(() => api.proposeItemChange('item-1', captureAny()))
                  .captured
                  .single
              as ItemLoanProposalInput;
      expect(sent.version, 2);
      expect(sent.itemName, 'Bosch drill');
      expect(sent.dueBackOn, isNull);
      expect(sent.clearDueBackOn, isNull);
      expect(sent.removePhoto, isNull);
    });

    testWidgets('the other person sees the change and accepts it', (
      WidgetTester tester,
    ) async {
      when(() => api.item('item-1')).thenAnswer(
        (_) async => itemLoan(
          role: 'borrower',
          owned: false,
          acknowledgement: 'confirmed',
          proposals: <Map<String, Object?>>[itemProposalJson()],
        ),
      );
      when(
        () => api.answerItemProposal(
          any(),
          any(),
          any(),
          version: any(named: 'version'),
        ),
      ).thenAnswer((_) async => itemLoan(acknowledgement: 'confirmed'));
      await pump(tester, '/lend-borrow/items/item-1');
      await scrollTo(tester, find.text('Accept'));
      expect(find.text('Amit proposed'), findsOneWidget);
      expect(find.text('• Name: Bosch drill'), findsOneWidget);
      expect(find.textContaining('• Due back:'), findsOneWidget);
      await tester.tap(find.text('Accept'));
      await tester.pumpAndSettle();
      verify(
        () => api.answerItemProposal('item-1', 'iprop-1', 'accept', version: 2),
      ).called(1);
      expect(find.text('Change accepted.'), findsOneWidget);
    });
  });

  group('lost or damaged', () {
    testWidgets('damaged with compensation sends the outcome and amount', (
      WidgetTester tester,
    ) async {
      when(() => api.item('item-1')).thenAnswer(
        (_) async => itemLoan(actions: itemActionsJson(close: true)),
      );
      when(() => api.close(any(), any()))
          .thenAnswer((_) async => itemLoan(status: 'closed_with_note'));
      await pump(tester, '/lend-borrow/items/item-1');
      await tester.tap(find.text('Lost or damaged'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Damaged'));
      await tester.pumpAndSettle();
      final Finder note = find.widgetWithText(
        TextFormField,
        'Note (both of you see it) (optional)',
      );
      expect(note, findsOneWidget);
      await tester.enterText(note, 'Cracked handle');
      await tester.tap(find.text('Ask for compensation'));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Compensation amount'),
        '1500',
      );
      final Finder submit = find.byType(SubmitButton);
      await scrollTo(tester, submit);
      await tester.tap(submit);
      await tester.pumpAndSettle();
      final ItemLoanCloseInput sent =
          verify(() => api.close('item-1', captureAny())).captured.single
              as ItemLoanCloseInput;
      expect(sent.version, 2);
      expect(sent.outcome, ItemLoanCloseInputOutcome.damaged);
      expect(sent.note, 'Cracked handle');
      expect(sent.compensationAmount, '1500.00');
      expect(sent.compensationCurrency, isNotNull);
    });

    testWidgets('the give-away note is labelled as shared', (
      WidgetTester tester,
    ) async {
      when(() => api.item('item-1')).thenAnswer(
        (_) async => itemLoan(actions: itemActionsJson(giveAway: true)),
      );
      await pump(tester, '/lend-borrow/items/item-1');
      await tester.tap(find.text('Give it away'));
      await tester.pumpAndSettle();
      expect(find.text('Note (both of you see it) (optional)'), findsWidgets);
    });
  });

  group('person view', () {
    testWidgets('shows money and things with one person', (
      WidgetTester tester,
    ) async {
      when(
        () => api.person(
          userId: any(named: 'userId'),
          name: any(named: 'name'),
        ),
      ).thenAnswer(
        (_) async => LendBorrowPersonDto.fromJson(<String, Object?>{
          'person': personRefJson(),
          'totals': <Object?>[totalsJson()],
          'ious': <Object?>[iouJson()],
          'items': <Object?>[itemLoanJson()],
          'label': 'x',
        }),
      );
      await pump(tester, '/lend-borrow/person?user_id=u-ravi');
      expect(find.text('Ravi Kumar'), findsWidgets);
      expect(find.text('Net with this person'), findsOneWidget);
      await scrollTo(tester, find.text('Drill'));
      expect(find.text('Drill'), findsOneWidget);
    });

    testWidgets('404 is an empty page, not an error', (
      WidgetTester tester,
    ) async {
      when(
        () => api.person(
          userId: any(named: 'userId'),
          name: any(named: 'name'),
        ),
      ).thenThrow(serverError(ErrorObjectCode.notFound, status: 404));
      await pump(tester, '/lend-borrow/person?name=Nobody');
      expect(find.text('Nothing recorded with this person'), findsOneWidget);
      expect(find.text('Try again'), findsNothing);
      expect(find.byIcon(Icons.error_outline), findsNothing);
    });

    testWidgets('other failures keep the error state', (
      WidgetTester tester,
    ) async {
      when(
        () => api.person(
          userId: any(named: 'userId'),
          name: any(named: 'name'),
        ),
      ).thenThrow(offline);
      await pump(tester, '/lend-borrow/person?name=Nobody');
      expect(find.text('Try again'), findsOneWidget);
    });
  });

  group('group move', () {
    testWidgets('asks the other member with a key and opens the IOU', (
      WidgetTester tester,
    ) async {
      when(() => api.moveGroupBalance(any(), key: any(named: 'key')))
          .thenAnswer(
            (_) async =>
                iouDetail(id: 'iou-moved', status: 'pending_confirmation'),
          );
      final GoRouter router = await pump(
        tester,
        '/lend-borrow/group-conversions/new?group_id=grp-home&other_user_id=u-ravi&amount=1500.00&currency=INR',
      );
      final Finder submit = find.byType(SubmitButton);
      await scrollTo(tester, submit);
      await tester.tap(submit);
      await tester.pumpAndSettle();
      final VerificationResult v = verify(
        () => api.moveGroupBalance(captureAny(), key: captureAny(named: 'key')),
      );
      final LendBorrowGroupConversionInput sent =
          v.captured.first as LendBorrowGroupConversionInput;
      expect(sent.groupId, 'grp-home');
      expect(sent.otherUserId, 'u-ravi');
      expect(sent.amount, '1500.00');
      expect((v.captured[1] as String).length, greaterThanOrEqualTo(8));
      expect(locationOf(router), '/lend-borrow/ious/iou-moved');
    });

    testWidgets('a balance that changed is refused in words', (
      WidgetTester tester,
    ) async {
      when(() => api.moveGroupBalance(any(), key: any(named: 'key'))).thenThrow(
        serverError(
          ErrorObjectCode.domainRuleViolation,
          details: const <Detail>[
            Detail(code: 'no_balance_to_move', message: 'server'),
          ],
        ),
      );
      await pump(
        tester,
        '/lend-borrow/group-conversions/new?group_id=grp-home&other_user_id=u-ravi&currency=INR',
      );
      final Finder submit = find.byType(SubmitButton);
      await scrollTo(tester, submit);
      await tester.tap(submit);
      await tester.pumpAndSettle();
      await tester.scrollUntilVisible(
        find.text(AppLocalizationsEn().lbErrNoBalanceToMove),
        -200,
        scrollable: find.byType(Scrollable).first,
      );
      expect(
        find.text(AppLocalizationsEn().lbErrNoBalanceToMove),
        findsOneWidget,
      );
    });
  });

  group('link an existing transaction', () {
    Future<void> openPicker(WidgetTester tester) async {
      when(() => api.iou('iou-1')).thenAnswer(
        (_) async => iouDetail(actions: iouActionsJson(linkAccount: true)),
      );
      await pump(tester, '/lend-borrow/ious/iou-1');
      await tester.tap(find.text('Record in an account'));
      await tester.pumpAndSettle();
      expect(find.text('A new lending transfer in an account'), findsOneWidget);
      await tester.tap(find.text('A transaction I already have'));
      await tester.pumpAndSettle();
    }

    testWidgets('the chosen transaction is linked, not a new transfer', (
      WidgetTester tester,
    ) async {
      when(
        () => api.linkCandidates(any(), repaymentId: any(named: 'repaymentId')),
      ).thenAnswer(
        (_) async => <LendingCandidate>[
          LendingCandidate.fromJson(lendingCandidateJson()),
        ],
      );
      when(
        () => api.linkAccount(
          any(),
          accountId: any(named: 'accountId'),
          transactionId: any(named: 'transactionId'),
        ),
      ).thenAnswer((_) async => iouDetail());
      await openPicker(tester);
      expect(find.text('Choose your transaction'), findsOneWidget);
      expect(find.text('NEFT to Ravi'), findsOneWidget);
      expect(find.textContaining('HDFC Savings'), findsOneWidget);
      await tester.tap(find.text('NEFT to Ravi'));
      await tester.pumpAndSettle();
      verify(() => api.linkAccount('iou-1', transactionId: 'tx-imported'))
          .called(1);
      verify(() => api.linkCandidates('iou-1')).called(greaterThanOrEqualTo(1));
      expect(
        find.text('Linked. It is a lending transfer now.'),
        findsOneWidget,
      );
    });

    testWidgets('no matching transaction has its own empty state', (
      WidgetTester tester,
    ) async {
      when(
        () => api.linkCandidates(any(), repaymentId: any(named: 'repaymentId')),
      ).thenAnswer((_) async => <LendingCandidate>[]);
      await openPicker(tester);
      expect(find.text('No matching transaction'), findsOneWidget);
      verifyNever(
        () => api.linkAccount(
          any(),
          accountId: any(named: 'accountId'),
          transactionId: any(named: 'transactionId'),
        ),
      );
    });

    testWidgets('a transaction already linked is refused in words', (
      WidgetTester tester,
    ) async {
      when(
        () => api.linkCandidates(any(), repaymentId: any(named: 'repaymentId')),
      ).thenAnswer(
        (_) async => <LendingCandidate>[
          LendingCandidate.fromJson(lendingCandidateJson()),
        ],
      );
      when(
        () => api.linkAccount(
          any(),
          accountId: any(named: 'accountId'),
          transactionId: any(named: 'transactionId'),
        ),
      ).thenThrow(
        serverError(
          ErrorObjectCode.conflict,
          status: 409,
          details: const <Detail>[
            Detail(code: 'transaction_already_linked', message: 'server'),
          ],
        ),
      );
      await openPicker(tester);
      await tester.tap(find.text('NEFT to Ravi'));
      await tester.pumpAndSettle();
      expect(
        find.text(
          'This transaction is already recorded as money lent, borrowed or repaid.',
        ),
        findsOneWidget,
      );
    });
  });

  group('declined loan transfer', () {
    testWidgets('the creator voids or keeps the transfer', (
      WidgetTester tester,
    ) async {
      when(() => api.iou('iou-1')).thenAnswer(
        (_) async => iouDetail(
          status: 'declined',
          warnings: const <String>['declined_transfer_open'],
          actions: iouActionsJson(resolveDeclinedTransfer: true),
        ),
      );
      when(() => api.resolveDeclinedTransfer(any(), any()))
          .thenAnswer((_) async => iouDetail(status: 'declined', version: 4));
      await pump(tester, '/lend-borrow/ious/iou-1');
      expect(find.text('Your transfer for a declined loan'), findsOneWidget);
      await tester.ensureVisible(find.text('Void the transfer'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Void the transfer'));
      await tester.pumpAndSettle();
      expect(find.text('Void the transfer?'), findsOneWidget);
      await tester.tap(find.text('Void the transfer').last);
      await tester.pumpAndSettle();
      final IouDeclinedTransferInput sent =
          verify(() => api.resolveDeclinedTransfer('iou-1', captureAny()))
                  .captured
                  .single
              as IouDeclinedTransferInput;
      expect(sent.action, IouDeclinedTransferInputAction.voidValue);
      expect(sent.version, 3);
      expect(find.text('Transfer voided.'), findsOneWidget);
    });

    testWidgets('without the action the warning has no buttons', (
      WidgetTester tester,
    ) async {
      when(() => api.iou('iou-1')).thenAnswer(
        (_) async => iouDetail(
          status: 'declined',
          warnings: const <String>['declined_transfer_open'],
        ),
      );
      await pump(tester, '/lend-borrow/ious/iou-1');
      expect(find.text('Your transfer for a declined loan'), findsOneWidget);
      expect(find.text('Void the transfer'), findsNothing);
      expect(find.text('Keep it'), findsNothing);
    });
  });

  group('calendar titles', () {
    CalendarItem item(String? partyKind, String title) =>
        CalendarItem.fromJson(<String, Object?>{
          'date': '2026-12-01',
          'kind': 'iou_promise',
          'title': title,
          'status': 'expected',
          'entity_type': 'iou',
          'entity_id': 'iou-1',
          'party_kind': ?partyKind,
        });

    test('a deleted or hidden person is told in the app language', () {
      final AppLocalizationsEn l10n = AppLocalizationsEn();
      expect(calendarItemTitle(l10n, item('named', 'Ravi')), 'Ravi');
      expect(calendarItemTitle(l10n, item('deleted', '')), 'Deleted member');
      expect(calendarItemTitle(l10n, item('montra_user', '')), 'Montra member');
      expect(calendarItemTitle(l10n, item(null, 'Rent')), 'Rent');
    });
  });
}

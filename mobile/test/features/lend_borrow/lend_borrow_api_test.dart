import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/lend_borrow/data/lend_borrow_api.dart';

import '../../helpers/fakes.dart';
import '../../helpers/lend_borrow_fakes.dart';

/// The requests `LendBorrowApi` sends, checked on the wire.
void main() {
  late FakeHttpAdapter adapter;
  late LendBorrowApi api;
  Object? answer;
  int status = 200;

  setUp(() {
    answer = envelope(iouDetailJson());
    status = 200;
    adapter = FakeHttpAdapter(
      (RequestOptions o) async => jsonResponse(status, answer),
    );
    final Dio dio = createApiDio(
      testConfig,
      adapter: adapter,
      enableLogging: false,
    );
    api = LendBorrowApi(ApiClient(dio));
  });

  RequestOptions sent() => adapter.requests.single;
  Map<String, Object?> body() => sent().data is String
      ? jsonDecode(sent().data as String) as Map<String, Object?>
      : sent().data as Map<String, Object?>;

  test('summary decodes totals per currency and the next promise', () async {
    answer = envelope(<String, Object?>{
      'totals': <Object?>[
        totalsJson(),
        totalsJson(currency: 'USD', owed: '0.00', owe: '50.00', net: '-50.00'),
      ],
      'waiting_for_me': 2,
      'items_lent_out': 1,
      'items_borrowed': 0,
      'items_overdue': 0,
      'label': 'Amounts are recorded by the people involved, not guaranteed',
    });
    final LendBorrowSummaryDto s = await api.summary();
    expect(sent().method, 'GET');
    expect(sent().uri.path, '/api/v1/lend-borrow/summary');
    expect(s.totals.map((LendBorrowTotalsDto t) => t.currency), <String>[
      'INR',
      'USD',
    ]);
    expect(s.totals.last.iOwe.amount, '50.00');
    expect(s.nextPromise, isNull);
    expect(s.waitingForMe, 2);
  });

  test('lists IOUs for a tab and one person', () async {
    answer = envelope(<Object?>[iouJson()]);
    final List<Ioudto> list = await api.ious(
      tab: 'settled',
      personUserId: 'u-ravi',
    );
    expect(sent().uri.path, '/api/v1/lend-borrow/ious');
    expect(sent().uri.queryParameters, <String, String>{
      'tab': 'settled',
      'person_user_id': 'u-ravi',
    });
    expect(list.single.myRole, IoudtoMyRole.lender);
  });

  test('creating an IOU sends the Idempotency-Key and the body', () async {
    await api.createIou(
      const IouInput(
        direction: IouInputDirection.lent,
        counterpartUserId: 'u-ravi',
        amount: '10000.00',
        currency: 'INR',
        promiseDate: '2026-12-01',
        interestRateBp: 1200,
        note: 'private',
        accountId: 'acc-1',
      ),
      key: 'key-12345678',
    );
    expect(sent().method, 'POST');
    expect(sent().uri.path, '/api/v1/lend-borrow/ious');
    expect(sent().headers['Idempotency-Key'], 'key-12345678');
    expect(body(), <String, Object?>{
      'direction': 'lent',
      'counterpart_user_id': 'u-ravi',
      'amount': '10000.00',
      'currency': 'INR',
      'promise_date': '2026-12-01',
      'interest_rate_bp': 1200,
      'note': 'private',
      'account_id': 'acc-1',
    });
  });

  test('confirm, decline and forgive send the IOU version', () async {
    await api.confirm('iou-1', const IouConfirmInput(version: 3));
    expect(sent().uri.path, '/api/v1/lend-borrow/ious/iou-1/confirm');
    expect(body(), <String, Object?>{'version': 3});
    adapter.requests.clear();
    await api.decline(
      'iou-1',
      const IouDeclineInput(version: 3, reason: 'Not mine'),
    );
    expect(sent().uri.path, '/api/v1/lend-borrow/ious/iou-1/decline');
    expect(body(), <String, Object?>{'version': 3, 'reason': 'Not mine'});
    adapter.requests.clear();
    await api.forgive('iou-1', const IouForgiveInput(version: 4));
    expect(sent().uri.path, '/api/v1/lend-borrow/ious/iou-1/forgive');
    expect(body(), <String, Object?>{'version': 4});
  });

  test('proposal answers use the right path and the IOU version', () async {
    await api.answerProposal('iou-1', 'p-1', 'accept', version: 5);
    expect(
      sent().uri.path,
      '/api/v1/lend-borrow/ious/iou-1/proposals/p-1/accept',
    );
    expect(body(), <String, Object?>{'version': 5});
    adapter.requests.clear();
    await api.answerProposal('iou-1', 'p-1', 'withdraw', version: 5);
    expect(
      sent().uri.path,
      '/api/v1/lend-borrow/ious/iou-1/proposals/p-1/withdraw',
    );
  });

  test(
    'repayments are idempotent; answers carry the repayment version',
    () async {
      await api.recordRepayment(
        'iou-1',
        const IouRepaymentInput(
          amount: '2000.00',
          methodLabel: 'UPI',
          originalAmount: '24.00',
          originalCurrency: 'USD',
        ),
        key: 'rep-key-123',
      );
      expect(sent().uri.path, '/api/v1/lend-borrow/ious/iou-1/repayments');
      expect(sent().headers['Idempotency-Key'], 'rep-key-123');
      expect(body()['original_currency'], 'USD');
      adapter.requests.clear();
      await api.answerRepayment(
        'iou-1',
        'rep-1',
        const IouRepaymentActionInput(version: 1, reason: 'Not received'),
        confirm: false,
      );
      expect(
        sent().uri.path,
        '/api/v1/lend-borrow/ious/iou-1/repayments/rep-1/reject',
      );
      expect(body(), <String, Object?>{'version': 1, 'reason': 'Not received'});
    },
  );

  test('reminders, mute and the private note', () async {
    await api.remind('iou-1');
    expect(sent().method, 'POST');
    expect(sent().uri.path, '/api/v1/lend-borrow/ious/iou-1/reminders');
    adapter.requests.clear();
    await api.muteReminders('iou-1', muted: true);
    expect(sent().method, 'PUT');
    expect(body(), <String, Object?>{'muted': true});
    adapter.requests.clear();
    await api.iouNote('iou-1', 'only me');
    expect(sent().method, 'PUT');
    expect(sent().uri.path, '/api/v1/lend-borrow/ious/iou-1/note');
    expect(body(), <String, Object?>{'body': 'only me'});
  });

  test('moving a group balance is idempotent', () async {
    await api.moveGroupBalance(
      const LendBorrowGroupConversionInput(
        groupId: 'grp-1',
        otherUserId: 'u-ravi',
      ),
      key: 'move-key-1',
    );
    expect(sent().uri.path, '/api/v1/lend-borrow/group-conversions');
    expect(sent().headers['Idempotency-Key'], 'move-key-1');
    expect(body(), <String, Object?>{
      'group_id': 'grp-1',
      'other_user_id': 'u-ravi',
    });
  });

  test('items: create with a key, return and close with the version', () async {
    answer = envelope(itemLoanJson());
    await api.createItem(
      const ItemLoanInput(
        direction: ItemLoanInputDirection.lent,
        counterpartName: 'Amit',
        itemName: 'Drill',
        condition: ItemLoanInputCondition.good,
        photoFileId: 'file-1',
      ),
      key: 'item-key-1',
    );
    expect(sent().uri.path, '/api/v1/lend-borrow/items');
    expect(sent().headers['Idempotency-Key'], 'item-key-1');
    expect(body()['photo_file_id'], 'file-1');
    adapter.requests.clear();
    await api.markReturned(
      'item-1',
      const ItemLoanReturnInput(
        version: 2,
        condition: ItemLoanReturnInputCondition.fair,
      ),
    );
    expect(sent().uri.path, '/api/v1/lend-borrow/items/item-1/return');
    expect(body(), <String, Object?>{'version': 2, 'condition': 'fair'});
    adapter.requests.clear();
    await api.close(
      'item-1',
      const ItemLoanCloseInput(
        version: 2,
        outcome: ItemLoanCloseInputOutcome.lost,
        compensationAmount: '1500.00',
        compensationCurrency: 'INR',
      ),
    );
    expect(sent().uri.path, '/api/v1/lend-borrow/items/item-1/close');
    expect(body()['compensation_amount'], '1500.00');
  });

  test('the person view asks by user or typed name', () async {
    answer = envelope(<String, Object?>{
      'person': personRefJson(userId: null, name: 'Mohan'),
      'totals': <Object?>[],
      'ious': <Object?>[],
      'items': <Object?>[],
      'label': 'Amounts are recorded by the people involved, not guaranteed',
    });
    final LendBorrowPersonDto p = await api.person(name: 'Mohan');
    expect(sent().uri.path, '/api/v1/lend-borrow/person');
    expect(sent().uri.queryParameters, <String, String>{'name': 'Mohan'});
    expect(p.person.onMontra, isFalse);
  });

  test('a coded rule violation reaches the caller with its code', () async {
    status = 422;
    answer = errorBody(
      ErrorObjectCode.domainRuleViolation,
      details: <Map<String, Object?>>[
        <String, Object?>{
          'code': 'repayment_exceeds_remaining',
          'message': 'too much',
          'params': <String, Object?>{
            'remaining_minor': '1014795',
            'currency': 'INR',
          },
        },
      ],
    );
    await expectLater(
      api.recordRepayment(
        'iou-1',
        const IouRepaymentInput(amount: '99999.00'),
        key: 'rep-key-999',
      ),
      throwsA(
        isA<ApiException>().having(
          (ApiException e) => e.details.single.code,
          'code',
          'repayment_exceeds_remaining',
        ),
      ),
    );
  });

  test(
    'linking: an account or an existing transaction, and candidates',
    () async {
      await api.linkAccount('iou-1', transactionId: 'tx-imported');
      expect(sent().uri.path, '/api/v1/lend-borrow/ious/iou-1/link-account');
      expect(body(), <String, Object?>{'transaction_id': 'tx-imported'});
      adapter.requests.clear();
      await api.linkRepaymentAccount('iou-1', 'rep-1', accountId: 'acc-1');
      expect(
        sent().uri.path,
        '/api/v1/lend-borrow/ious/iou-1/repayments/rep-1/link-account',
      );
      expect(body(), <String, Object?>{'account_id': 'acc-1'});
      adapter.requests.clear();
      answer = envelope(<Object?>[lendingCandidateJson()]);
      final List<LendingCandidate> list = await api.linkCandidates(
        'iou-1',
        repaymentId: 'rep-1',
      );
      expect(sent().method, 'GET');
      expect(sent().uri.path, '/api/v1/lend-borrow/ious/iou-1/link-candidates');
      expect(sent().uri.queryParameters['repayment_id'], 'rep-1');
      expect(list.single.transactionId, 'tx-imported');
      expect(list.single.typeValue, LendingCandidateType.expense);
    },
  );

  test('forgiving can leave out the Gift Register', () async {
    await api.forgive(
      'iou-1',
      const IouForgiveInput(version: 4, recordAsGift: false),
    );
    expect(body(), <String, Object?>{'version': 4, 'record_as_gift': false});
  });

  test(
    'a declined loan\'s transfer is voided or kept with the version',
    () async {
      await api.resolveDeclinedTransfer(
        'iou-1',
        const IouDeclinedTransferInput(
          version: 6,
          action: IouDeclinedTransferInputAction.voidValue,
        ),
      );
      expect(
        sent().uri.path,
        '/api/v1/lend-borrow/ious/iou-1/declined-transfer',
      );
      expect(body(), <String, Object?>{'version': 6, 'action': 'void'});
    },
  );

  test('item proposals: propose and answer with the item version', () async {
    answer = envelope(itemLoanJson(acknowledgement: 'confirmed'));
    await api.proposeItemChange(
      'item-1',
      const ItemLoanProposalInput(version: 2, dueBackOn: '2026-12-15'),
    );
    expect(sent().uri.path, '/api/v1/lend-borrow/items/item-1/proposals');
    expect(body(), <String, Object?>{
      'version': 2,
      'due_back_on': '2026-12-15',
    });
    adapter.requests.clear();
    await api.answerItemProposal('item-1', 'ip-1', 'reject', version: 3);
    expect(
      sent().uri.path,
      '/api/v1/lend-borrow/items/item-1/proposals/ip-1/reject',
    );
    expect(body(), <String, Object?>{'version': 3});
  });

  test('a record the user may not see answers not found', () async {
    status = 404;
    answer = errorBody(ErrorObjectCode.notFound);
    await expectLater(
      api.iou('iou-x'),
      throwsA(
        isA<ApiException>().having(
          (ApiException e) => e.code,
          'code',
          ErrorObjectCode.notFound,
        ),
      ),
    );
  });
}

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Lend & Borrow` tag of the contract: one-to-one
/// IOUs for money and things.
///
/// Creates (an IOU, a repayment, an item loan and a moved group balance)
/// take an `Idempotency-Key`, so a retry after a lost connection never
/// records a second one. Changes send the displayed `version` (the IOU's,
/// or the repayment's for repayment answers), so a change made elsewhere
/// answers `VERSION_CONFLICT` instead of being overwritten. Records the
/// user may not see answer `NOT_FOUND`. Montra never moves money: every
/// amount here is recorded by the people involved.
class LendBorrowApi {
  /// Creates the API over [client].
  LendBorrowApi(this._client);

  final ApiClient _client;

  /// `GET /lend-borrow/summary`: totals per currency, the next promise
  /// date and what waits for the user.
  Future<LendBorrowSummaryDto> summary() => _client.send(
    ApiEndpoints.lendBorrowSummary,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeLendBorrowSummaryDto(json).data,
  );

  /// `GET /lend-borrow/ious` for [tab] (`money`, `settled` or `all`),
  /// optionally only with one person ([personUserId] or, for private
  /// records, the typed [personName]).
  Future<List<Ioudto>> ious({
    String tab = 'money',
    String? personUserId,
    String? personName,
  }) => _client.send(
    ApiEndpoints.lendBorrowIous,
    query: <String, Object?>{
      'tab': tab,
      'person_user_id': personUserId,
      'person_name': personName,
    },
    decode: (Map<String, Object?> json) => decodeEnvelopeListIoudto(json).data,
  );

  /// `POST /lend-borrow/ious` with an `Idempotency-Key` ([key]).
  Future<IouDetailDto> createIou(IouInput input, {required String key}) =>
      _client.send(
        ApiEndpoints.lendBorrowIouCreate,
        body: input.toJson(),
        headers: <String, String>{Idempotency.header: key},
        decode: _decodeIou,
      );

  /// `GET /lend-borrow/ious/{id}` with the calculation and timeline.
  Future<IouDetailDto> iou(String id) =>
      _iou(ApiEndpoints.lendBorrowIouGet, id);

  /// `PATCH /lend-borrow/ious/{id}`: a private record, or a shared one
  /// before it is confirmed.
  Future<IouDetailDto> updateIou(String id, IouPatch patch) =>
      _iou(ApiEndpoints.lendBorrowIouUpdate, id, body: patch.toJson());

  /// `POST /lend-borrow/ious/{id}/send`: a draft goes to the friend.
  Future<IouDetailDto> send(String id, {required int version}) => _iou(
    ApiEndpoints.lendBorrowIouSend,
    id,
    body: LendBorrowVersionInput(version: version).toJson(),
  );

  /// `POST /lend-borrow/ious/{id}/keep-private`: the friend never sees it.
  Future<IouDetailDto> keepPrivate(String id, {required int version}) => _iou(
    ApiEndpoints.lendBorrowIouKeepPrivate,
    id,
    body: LendBorrowVersionInput(version: version).toJson(),
  );

  /// `POST /lend-borrow/ious/{id}/confirm`.
  Future<IouDetailDto> confirm(String id, IouConfirmInput input) =>
      _iou(ApiEndpoints.lendBorrowIouConfirm, id, body: input.toJson());

  /// `POST /lend-borrow/ious/{id}/decline`.
  Future<IouDetailDto> decline(String id, IouDeclineInput input) =>
      _iou(ApiEndpoints.lendBorrowIouDecline, id, body: input.toJson());

  /// `POST /lend-borrow/ious/{id}/proposals`: propose (or suggest) a
  /// change the other person accepts or rejects.
  Future<IouDetailDto> propose(String id, IouProposalInput input) =>
      _iou(ApiEndpoints.lendBorrowIouPropose, id, body: input.toJson());

  /// Answers proposal [proposalId] of IOU [id]: `accept` or `reject` (the
  /// other person) or `withdraw` (the one who proposed it). [version] is
  /// the IOU's.
  Future<IouDetailDto> answerProposal(
    String id,
    String proposalId,
    String action, {
    required int version,
  }) => _client.send(
    switch (action) {
      'accept' => ApiEndpoints.lendBorrowProposalAccept,
      'reject' => ApiEndpoints.lendBorrowProposalReject,
      _ => ApiEndpoints.lendBorrowProposalWithdraw,
    },
    pathParameters: <String, String>{'id': id, 'proposalId': proposalId},
    body: LendBorrowVersionInput(version: version).toJson(),
    decode: _decodeIou,
  );

  /// `POST /lend-borrow/ious/{id}/repayments` with an `Idempotency-Key`.
  Future<IouDetailDto> recordRepayment(
    String id,
    IouRepaymentInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.lendBorrowRepaymentCreate,
    pathParameters: <String, String>{'id': id},
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _decodeIou,
  );

  /// Confirms ([confirm] true) or rejects a reported repayment. [input]
  /// carries the repayment's own `version`.
  Future<IouDetailDto> answerRepayment(
    String id,
    String repaymentId,
    IouRepaymentActionInput input, {
    required bool confirm,
  }) => _client.send(
    confirm
        ? ApiEndpoints.lendBorrowRepaymentConfirm
        : ApiEndpoints.lendBorrowRepaymentReject,
    pathParameters: <String, String>{'id': id, 'repaymentId': repaymentId},
    body: input.toJson(),
    decode: _decodeIou,
  );

  /// Records a repayment in one of the user's accounts ([accountId], a new
  /// lending transfer) or links one of their existing transactions
  /// ([transactionId], re-typed to a lending transfer). Exactly one is
  /// given.
  Future<IouDetailDto> linkRepaymentAccount(
    String id,
    String repaymentId, {
    String? accountId,
    String? transactionId,
  }) => _client.send(
    ApiEndpoints.lendBorrowRepaymentLinkAccount,
    pathParameters: <String, String>{'id': id, 'repaymentId': repaymentId},
    body: LendBorrowLinkAccountInput(
      accountId: accountId,
      transactionId: transactionId,
    ).toJson(),
    decode: _decodeIou,
  );

  /// Records the money given in one of the user's accounts as a lending
  /// transfer ([accountId]), or links one of their existing transactions
  /// ([transactionId]); either way never income or spending.
  Future<IouDetailDto> linkAccount(
    String id, {
    String? accountId,
    String? transactionId,
  }) => _iou(
    ApiEndpoints.lendBorrowIouLinkAccount,
    id,
    body: LendBorrowLinkAccountInput(
      accountId: accountId,
      transactionId: transactionId,
    ).toJson(),
  );

  /// `GET /lend-borrow/ious/{id}/link-candidates`: the user's own
  /// transactions that could stand for their side of the loan (or of
  /// repayment [repaymentId]): exactly the amount, within 30 days, closest
  /// first.
  Future<List<LendingCandidate>> linkCandidates(
    String id, {
    String? repaymentId,
  }) => _client.send(
    ApiEndpoints.lendBorrowIouLinkCandidates,
    pathParameters: <String, String>{'id': id},
    query: <String, Object?>{'repayment_id': repaymentId},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListLendingCandidate(json).data,
  );

  /// `POST /lend-borrow/ious/{id}/declined-transfer`: the creator of a
  /// declined loan voids or keeps the lending transfer they recorded.
  Future<IouDetailDto> resolveDeclinedTransfer(
    String id,
    IouDeclinedTransferInput input,
  ) => _iou(
    ApiEndpoints.lendBorrowIouDeclinedTransfer,
    id,
    body: input.toJson(),
  );

  /// `POST /lend-borrow/ious/{id}/forgive`: all that remains, or [input]'s
  /// amount.
  Future<IouDetailDto> forgive(String id, IouForgiveInput input) =>
      _iou(ApiEndpoints.lendBorrowIouForgive, id, body: input.toJson());

  /// `POST /lend-borrow/ious/{id}/reminders`: one polite reminder (once a
  /// week for each loan).
  Future<IouDetailDto> remind(String id) =>
      _iou(ApiEndpoints.lendBorrowIouRemind, id);

  /// `PUT /lend-borrow/ious/{id}/reminder-mute`.
  Future<IouDetailDto> muteReminders(String id, {required bool muted}) => _iou(
    ApiEndpoints.lendBorrowIouMute,
    id,
    body: IouMuteInput(muted: muted).toJson(),
  );

  /// `PUT /lend-borrow/ious/{id}/note`: the private note ("" removes it).
  Future<IouDetailDto> iouNote(String id, String body) => _iou(
    ApiEndpoints.lendBorrowIouNote,
    id,
    body: LendBorrowNoteInput(body: body).toJson(),
  );

  /// `POST /lend-borrow/group-conversions` with an `Idempotency-Key`: moves
  /// the balance between the user and another member into a shared IOU
  /// once they confirm.
  Future<IouDetailDto> moveGroupBalance(
    LendBorrowGroupConversionInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.lendBorrowGroupConversion,
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _decodeIou,
  );

  /// `GET /lend-borrow/person`: everything with one person.
  Future<LendBorrowPersonDto> person({String? userId, String? name}) =>
      _client.send(
        ApiEndpoints.lendBorrowPerson,
        query: <String, Object?>{'user_id': userId, 'name': name},
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeLendBorrowPersonDto(json).data,
      );

  /// `GET /lend-borrow/items` for [tab] (`open`, `closed` or `all`).
  Future<List<ItemLoanDto>> items({String tab = 'open'}) => _client.send(
    ApiEndpoints.lendBorrowItems,
    query: <String, Object?>{'tab': tab},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListItemLoanDto(json).data,
  );

  /// `POST /lend-borrow/items` with an `Idempotency-Key` ([key]).
  Future<ItemLoanDto> createItem(ItemLoanInput input, {required String key}) =>
      _client.send(
        ApiEndpoints.lendBorrowItemCreate,
        body: input.toJson(),
        headers: <String, String>{Idempotency.header: key},
        decode: _decodeItem,
      );

  /// `GET /lend-borrow/items/{id}` with its timeline.
  Future<ItemLoanDto> item(String id) =>
      _item(ApiEndpoints.lendBorrowItemGet, id);

  /// `PATCH /lend-borrow/items/{id}`.
  Future<ItemLoanDto> updateItem(String id, ItemLoanPatch patch) =>
      _item(ApiEndpoints.lendBorrowItemUpdate, id, body: patch.toJson());

  /// `POST /lend-borrow/items/{id}/acknowledge`: the person who did not
  /// record a shared item loan confirms it ([accept]) or says it is wrong
  /// (the borrower that they have it; the lender that they lent it).
  Future<ItemLoanDto> acknowledge(
    String id, {
    required bool accept,
    required int version,
  }) => _item(
    ApiEndpoints.lendBorrowItemAcknowledge,
    id,
    body: ItemLoanAcknowledgeInput(accept: accept, version: version).toJson(),
  );

  /// `POST /lend-borrow/items/{id}/return`: the lender marks it returned.
  Future<ItemLoanDto> markReturned(String id, ItemLoanReturnInput input) =>
      _item(ApiEndpoints.lendBorrowItemReturn, id, body: input.toJson());

  /// `POST /lend-borrow/items/{id}/close`: lost or damaged, optionally with
  /// a compensation IOU.
  Future<ItemLoanDto> close(String id, ItemLoanCloseInput input) =>
      _item(ApiEndpoints.lendBorrowItemClose, id, body: input.toJson());

  /// `POST /lend-borrow/items/{id}/give-away`.
  Future<ItemLoanDto> giveAway(String id, ItemLoanGiveAwayInput input) =>
      _item(ApiEndpoints.lendBorrowItemGiveAway, id, body: input.toJson());

  /// `POST /lend-borrow/items/{id}/proposals`: a change to a confirmed
  /// shared item loan that the other person accepts or rejects.
  Future<ItemLoanDto> proposeItemChange(
    String id,
    ItemLoanProposalInput input,
  ) => _item(ApiEndpoints.lendBorrowItemPropose, id, body: input.toJson());

  /// Answers item proposal [proposalId]: `accept` or `reject` (the other
  /// person) or `withdraw` (the one who proposed it). [version] is the
  /// item loan's.
  Future<ItemLoanDto> answerItemProposal(
    String id,
    String proposalId,
    String action, {
    required int version,
  }) => _client.send(
    switch (action) {
      'accept' => ApiEndpoints.lendBorrowItemProposalAccept,
      'reject' => ApiEndpoints.lendBorrowItemProposalReject,
      _ => ApiEndpoints.lendBorrowItemProposalWithdraw,
    },
    pathParameters: <String, String>{'id': id, 'proposalId': proposalId},
    body: LendBorrowVersionInput(version: version).toJson(),
    decode: _decodeItem,
  );

  /// `PUT /lend-borrow/items/{id}/note`: the private note.
  Future<ItemLoanDto> itemNote(String id, String body) => _item(
    ApiEndpoints.lendBorrowItemNote,
    id,
    body: LendBorrowNoteInput(body: body).toJson(),
  );

  Future<IouDetailDto> _iou(
    ApiEndpoint endpoint,
    String id, {
    Map<String, Object?>? body,
  }) => _client.send(
    endpoint,
    pathParameters: <String, String>{'id': id},
    body: body,
    decode: _decodeIou,
  );

  Future<ItemLoanDto> _item(
    ApiEndpoint endpoint,
    String id, {
    Map<String, Object?>? body,
  }) => _client.send(
    endpoint,
    pathParameters: <String, String>{'id': id},
    body: body,
    decode: _decodeItem,
  );

  static IouDetailDto _decodeIou(Map<String, Object?> json) =>
      decodeEnvelopeIouDetailDto(json).data;

  static ItemLoanDto _decodeItem(Map<String, Object?> json) =>
      decodeEnvelopeItemLoanDto(json).data;
}

/// The [LendBorrowApi] over the shared client.
final Provider<LendBorrowApi> lendBorrowApiProvider = Provider<LendBorrowApi>(
  (Ref ref) => LendBorrowApi(ref.watch(apiClientProvider)),
);

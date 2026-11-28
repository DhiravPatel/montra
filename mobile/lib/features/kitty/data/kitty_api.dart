import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// A contribution answer (`POST /kitties/{id}/contributions/{cid}/…`).
enum KittyContributionAnswer {
  /// The holder confirms the money was received.
  confirm,

  /// The holder marks it not received.
  dispute,

  /// The holder voids it (with a reason), or the contributor withdraws an
  /// unconfirmed one.
  voidIt,
}

/// A handover answer (`POST /kitties/{id}/handovers/{hid}/…`).
enum KittyHandoverAnswer {
  /// The new holder accepts and confirms the amount received.
  accept,

  /// The new holder declines.
  decline,

  /// The outgoing holder cancels.
  cancel,
}

/// A kitty settlement answer (`POST /kitties/{id}/settlements/{sid}/…`).
enum KittySettlementAnswer {
  /// The payer reports it paid.
  report,

  /// The payee confirms it was received.
  confirm,

  /// The payee disputes a reported payment.
  dispute,

  /// The payee waives it.
  waive,

  /// The member moves it into group balances instead of paying.
  move,
}

/// A versioned kitty step (`POST /kitties/{id}/{step}` with `{version}`).
enum KittyStep {
  /// Start collecting (draft → collecting, once the holder accepted).
  start,

  /// The holder accepts holding the money.
  acceptHolding,

  /// The holder declines holding the money.
  declineHolding,

  /// Collecting → active.
  startSpending,

  /// Cancel (only while nothing was confirmed or spent).
  cancel,

  /// Approve a donate/treat close.
  approveTreat,

  /// Decline a donate/treat close (the plan goes back to rule selection).
  declineTreat,

  /// Move the caller's position into group balances (while open, the
  /// whole position; while closing, their open settlements).
  movePosition,
}

/// Typed calls for the `Kitty` tag of the contract: a group's pool of
/// money held by one member.
///
/// Creates (a kitty, a contribution, a top-up, a cash count and a
/// handover) take an `Idempotency-Key`, so a retry after a lost connection
/// never records a second one. Changes send the displayed `version` (the
/// kitty's, or the contribution's, handover's or settlement's own), so a
/// change made elsewhere answers `VERSION_CONFLICT` instead of being
/// overwritten. Kitties the user may not see answer `NOT_FOUND`. Montra
/// never moves money: every amount is reported by the people involved.
class KittyApi {
  /// Creates the API over [client].
  KittyApi(this._client);

  final ApiClient _client;

  /// `GET /kitties`: the user's open kitties across groups (the dashboard
  /// widget).
  Future<List<KittyDto>> mine() => _client.send(
    ApiEndpoints.kittiesMine,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListKittyDto(json).data,
  );

  /// `GET /kitties/held`: money the user holds for others, per account.
  Future<List<KittyHeldDto>> held() => _client.send(
    ApiEndpoints.kittiesHeld,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListKittyHeldDto(json).data,
  );

  /// `GET /groups/{id}/kitties` for [state] (`open`, `closed` or `all`).
  Future<List<KittyDto>> forGroup(String groupId, {String state = 'open'}) =>
      _client.send(
        ApiEndpoints.groupKitties,
        pathParameters: <String, String>{'id': groupId},
        query: <String, Object?>{'state': state},
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeListKittyDto(json).data,
      );

  /// `POST /groups/{id}/kitties` with an `Idempotency-Key` ([key]).
  Future<KittyDetailDto> create(
    String groupId,
    KittyInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.groupKittyCreate,
    pathParameters: <String, String>{'id': groupId},
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _decode,
  );

  /// `GET /kitties/{id}`: everything the user may see, with permissions.
  Future<KittyDetailDto> get(String id) => _kitty(ApiEndpoints.kittyGet, id);

  /// `PATCH /kitties/{id}` (versioned).
  Future<KittyDetailDto> update(String id, KittyPatch patch) =>
      _kitty(ApiEndpoints.kittyUpdate, id, body: patch.toJson());

  /// A versioned [step] of kitty [id]. [fxRate] is the rate the member
  /// confirms for [KittyStep.movePosition] from a kitty in another
  /// currency than the group.
  Future<KittyDetailDto> step(
    String id,
    KittyStep step, {
    required int version,
    String? fxRate,
  }) => _kitty(
    switch (step) {
      KittyStep.start => ApiEndpoints.kittyStart,
      KittyStep.acceptHolding => ApiEndpoints.kittyAcceptHolding,
      KittyStep.declineHolding => ApiEndpoints.kittyDeclineHolding,
      KittyStep.startSpending => ApiEndpoints.kittyStartSpending,
      KittyStep.cancel => ApiEndpoints.kittyCancel,
      KittyStep.approveTreat => ApiEndpoints.kittyApproveTreat,
      KittyStep.declineTreat => ApiEndpoints.kittyDeclineTreat,
      KittyStep.movePosition => ApiEndpoints.kittyMovePosition,
    },
    id,
    body: step == KittyStep.movePosition
        ? KittyMoveInput(version: version, fxRate: fxRate).toJson()
        : KittyVersionInput(version: version).toJson(),
  );

  /// `POST /kitties/{id}/members`: adds a group member (late joiner).
  Future<KittyDetailDto> addMember(String id, KittyAddMemberInput input) =>
      _kitty(ApiEndpoints.kittyAddMember, id, body: input.toJson());

  /// `PUT /kitties/{id}/holder-account`: where the holder keeps the money
  /// (null clears it).
  Future<KittyDetailDto> setHolderAccount(String id, {String? accountId}) =>
      _kitty(
        ApiEndpoints.kittyHolderAccount,
        id,
        body: KittyAccountInput(accountId: accountId).toJson(),
      );

  /// `POST /kitties/{id}/contributions` with an `Idempotency-Key`: a
  /// member reports a payment, or the holder records one received.
  Future<KittyDetailDto> contribute(
    String id,
    KittyContributionInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.kittyContributionCreate,
    pathParameters: <String, String>{'id': id},
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _decode,
  );

  /// Answers contribution [contributionId]; [input] carries its version.
  Future<KittyDetailDto> answerContribution(
    String id,
    String contributionId,
    KittyContributionAnswer answer,
    KittyContributionAction input,
  ) => _client.send(
    switch (answer) {
      KittyContributionAnswer.confirm => ApiEndpoints.kittyContributionConfirm,
      KittyContributionAnswer.dispute => ApiEndpoints.kittyContributionDispute,
      KittyContributionAnswer.voidIt => ApiEndpoints.kittyContributionVoid,
    },
    pathParameters: <String, String>{
      'id': id,
      'contributionId': contributionId,
    },
    body: input.toJson(),
    decode: _decode,
  );

  /// `POST /kitties/{id}/top-ups/preview`: each member's share (nothing
  /// is saved).
  Future<KittyTopUpPreviewDto> previewTopUp(String id, KittyTopUpInput input) =>
      _client.send(
        ApiEndpoints.kittyTopUpPreview,
        pathParameters: <String, String>{'id': id},
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeKittyTopUpPreviewDto(json).data,
      );

  /// `POST /kitties/{id}/top-ups` with an `Idempotency-Key`.
  Future<KittyDetailDto> requestTopUp(
    String id,
    KittyTopUpInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.kittyTopUpCreate,
    pathParameters: <String, String>{'id': id},
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _decode,
  );

  /// `POST /kitties/{id}/cash-counts` with an `Idempotency-Key`.
  Future<KittyDetailDto> countCash(
    String id,
    KittyCashCountInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.kittyCashCountCreate,
    pathParameters: <String, String>{'id': id},
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _decode,
  );

  /// `POST /kitties/{id}/handovers` with an `Idempotency-Key`.
  Future<KittyDetailDto> handOver(
    String id,
    String toUserId, {
    required String key,
  }) => _client.send(
    ApiEndpoints.kittyHandoverCreate,
    pathParameters: <String, String>{'id': id},
    body: KittyHandoverInput(toUserId: toUserId).toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _decode,
  );

  /// Answers handover [handoverId]; [input] carries its version.
  Future<KittyDetailDto> answerHandover(
    String id,
    String handoverId,
    KittyHandoverAnswer answer,
    KittyHandoverAction input,
  ) => _client.send(
    switch (answer) {
      KittyHandoverAnswer.accept => ApiEndpoints.kittyHandoverAccept,
      KittyHandoverAnswer.decline => ApiEndpoints.kittyHandoverDecline,
      KittyHandoverAnswer.cancel => ApiEndpoints.kittyHandoverCancel,
    },
    pathParameters: <String, String>{'id': id, 'handoverId': handoverId},
    body: input.toJson(),
    decode: _decode,
  );

  /// `GET /kitties/{id}/close-plan`, optionally for another [rule].
  Future<KittyClosePlanDto> closePlan(String id, {String? rule}) =>
      _client.send(
        ApiEndpoints.kittyClosePlan,
        pathParameters: <String, String>{'id': id},
        query: <String, Object?>{'rule': rule},
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeKittyClosePlanDto(json).data,
      );

  /// `POST /kitties/{id}/close` (versioned).
  Future<KittyDetailDto> close(String id, KittyCloseInput input) =>
      _kitty(ApiEndpoints.kittyClose, id, body: input.toJson());

  /// Answers kitty settlement [settlementId]; [input] carries its version.
  Future<KittyDetailDto> answerSettlement(
    String id,
    String settlementId,
    KittySettlementAnswer answer,
    KittySettlementAction input,
  ) => _client.send(
    switch (answer) {
      KittySettlementAnswer.report => ApiEndpoints.kittySettlementReport,
      KittySettlementAnswer.confirm => ApiEndpoints.kittySettlementConfirm,
      KittySettlementAnswer.dispute => ApiEndpoints.kittySettlementDispute,
      KittySettlementAnswer.waive => ApiEndpoints.kittySettlementWaive,
      KittySettlementAnswer.move => ApiEndpoints.kittySettlementMove,
    },
    pathParameters: <String, String>{'id': id, 'settlementId': settlementId},
    body: input.toJson(),
    decode: _decode,
  );

  Future<KittyDetailDto> _kitty(
    ApiEndpoint endpoint,
    String id, {
    Map<String, Object?>? body,
  }) => _client.send(
    endpoint,
    pathParameters: <String, String>{'id': id},
    body: body,
    decode: _decode,
  );

  static KittyDetailDto _decode(Map<String, Object?> json) =>
      decodeEnvelopeKittyDetailDto(json).data;
}

/// The [KittyApi] over the shared client.
final Provider<KittyApi> kittyApiProvider = Provider<KittyApi>(
  (Ref ref) => KittyApi(ref.watch(apiClientProvider)),
);

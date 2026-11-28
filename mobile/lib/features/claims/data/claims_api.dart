import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Reimbursement Claims` tag of the contract: payer
/// labels, reimbursable marks, claims with their items, approvals,
/// payments and claim packs.
///
/// Montra never moves money: every payment is one the person records.
/// Creates a retry could duplicate take an `Idempotency-Key`; every other
/// change sends the claim's displayed `version`, so a change made elsewhere
/// answers `VERSION_CONFLICT`. Claims belong to their owner only: anyone
/// else's answer `NOT_FOUND`.
class ClaimsApi {
  /// Creates the API over [client].
  ClaimsApi(this._client);

  final ApiClient _client;

  static ClaimDto _claim(Map<String, Object?> json) =>
      decodeEnvelopeClaimDto(json).data;

  /// `GET /claims/summary`: what employers owe and the `claims` widget.
  Future<ClaimsSummaryDto> summary() => _client.send(
    ApiEndpoints.claimsSummary,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeClaimsSummaryDto(json).data,
  );

  /// `GET /claims` for one [view]: `open`, `submitted`, `paid`,
  /// `cancelled` or `all` (first 100, newest first).
  Future<List<ClaimSummaryDto>> list(String view) => _client.send(
    ApiEndpoints.claimsList,
    query: <String, Object?>{'view': view, 'limit': 100},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListClaimSummaryDto(json).data,
  );

  /// `GET /claims/{id}`.
  Future<ClaimDto> get(String id) => _client.send(
    ApiEndpoints.claimsGet,
    pathParameters: <String, String>{'id': id},
    decode: _claim,
  );

  /// `POST /claims` with an `Idempotency-Key` ([key]).
  Future<ClaimDto> create(ClaimInput input, {required String key}) =>
      _client.send(
        ApiEndpoints.claimsCreate,
        body: input.toJson(),
        headers: <String, String>{Idempotency.header: key},
        decode: _claim,
      );

  /// `PATCH /claims/{id}`: title, notes, reference and period; the payer
  /// and currency only in a draft without expenses. Sends the version
  /// shown (a change made elsewhere answers `VERSION_CONFLICT`).
  Future<ClaimDto> update(String id, ClaimPatch patch) => _client.send(
    ApiEndpoints.claimsUpdate,
    pathParameters: <String, String>{'id': id},
    body: patch.toJson(),
    decode: _claim,
  );

  /// `POST /claims/{id}/items` (drafts only): expenses chosen by hand
  /// and/or every unclaimed one of the payer dated in a range.
  Future<ClaimDto> addItems(String id, ClaimItemsInput input) => _client.send(
    ApiEndpoints.claimsItemsAdd,
    pathParameters: <String, String>{'id': id},
    body: input.toJson(),
    decode: _claim,
  );

  /// `POST /claims/{id}/submit`.
  Future<ClaimDto> submit(String id, ClaimSubmitInput input) => _client.send(
    ApiEndpoints.claimsSubmit,
    pathParameters: <String, String>{'id': id},
    body: input.toJson(),
    decode: _claim,
  );

  /// `POST /claims/{id}/approve`.
  Future<ClaimDto> approve(String id, ClaimApproveInput input) => _client.send(
    ApiEndpoints.claimsApprove,
    pathParameters: <String, String>{'id': id},
    body: input.toJson(),
    decode: _claim,
  );

  /// `GET /claims/{id}/payment-candidates`.
  Future<List<ClaimPaymentCandidate>> candidates(String id) => _client.send(
    ApiEndpoints.claimsPaymentCandidates,
    pathParameters: <String, String>{'id': id},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListClaimPaymentCandidate(json).data,
  );

  /// `POST /claims/{id}/payments` with an `Idempotency-Key` ([key]).
  Future<ClaimDto> recordPayment(
    String id,
    ClaimPaymentInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.claimsPaymentsCreate,
    pathParameters: <String, String>{'id': id},
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _claim,
  );

  /// `DELETE /claims/{id}/payments/{payment_id}`.
  Future<ClaimDto> removePayment(
    String id,
    String paymentId, {
    required int version,
    bool voidTransaction = false,
  }) => _client.send(
    ApiEndpoints.claimsPaymentsRemove,
    pathParameters: <String, String>{'id': id, 'payment_id': paymentId},
    query: <String, Object?>{
      'version': version,
      if (voidTransaction) 'void_transaction': true,
    },
    decode: _claim,
  );

  /// `DELETE /claims/{id}/items/{item_id}` (drafts only).
  Future<ClaimDto> removeItem(
    String id,
    String itemId, {
    required int version,
  }) => _client.send(
    ApiEndpoints.claimsItemsRemove,
    pathParameters: <String, String>{'id': id, 'item_id': itemId},
    query: <String, Object?>{'version': version},
    decode: _claim,
  );

  /// `POST /claims/{id}/close`.
  Future<ClaimDto> close(String id, ClaimCloseInput input) => _client.send(
    ApiEndpoints.claimsClose,
    pathParameters: <String, String>{'id': id},
    body: input.toJson(),
    decode: _claim,
  );

  /// `POST /claims/{id}/cancel`.
  Future<ClaimDto> cancel(String id, {required int version}) => _client.send(
    ApiEndpoints.claimsCancel,
    pathParameters: <String, String>{'id': id},
    body: ClaimVersionInput(version: version).toJson(),
    decode: _claim,
  );

  /// `POST /claims/{id}/packs` with an `Idempotency-Key` ([key]): no URL.
  Future<ClaimPackDto> createPack(
    String id,
    List<ClaimPackInputPartsItem> parts, {
    required String key,
  }) => _client.send(
    ApiEndpoints.claimsPacksCreate,
    pathParameters: <String, String>{'id': id},
    body: ClaimPackInput(parts: parts).toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeClaimPackDto(json).data,
  );

  /// `POST /claims/{id}/packs/{pack_id}/access`: a short-lived signed link.
  Future<Access> packAccess(
    String id,
    String packId,
    ClaimPackAccessInputFile file,
  ) => _client.send(
    ApiEndpoints.claimsPacksAccess,
    pathParameters: <String, String>{'id': id, 'pack_id': packId},
    body: ClaimPackAccessInput(file: file).toJson(),
    decode: (Map<String, Object?> json) => decodeEnvelopeAccess(json).data,
  );

  /// `GET /claims/reimbursables` for a payer (unclaimed by default),
  /// optionally dated [from]–[to] (`YYYY-MM-DD`, inclusive).
  Future<List<ReimbursableExpenseDto>> reimbursables({
    String? payerId,
    String status = 'unclaimed',
    String? from,
    String? to,
  }) => _client.send(
    ApiEndpoints.claimsReimbursables,
    query: <String, Object?>{
      'payer_id': payerId,
      'status': status,
      'from': ?from,
      'to': ?to,
    },
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListReimbursableExpenseDto(json).data,
  );

  /// `POST /claims/reimbursables`: mark expenses for a payer.
  Future<ReimbursableMarkResult> mark(ReimbursableMarkInput input) =>
      _client.send(
        ApiEndpoints.claimsReimbursablesMark,
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeReimbursableMarkResult(json).data,
      );

  /// `POST /claims/reimbursables/remove`.
  Future<ReimbursableMarkResult> unmark(List<String> ids) => _client.send(
    ApiEndpoints.claimsReimbursablesUnmark,
    body: ReimbursableUnmarkInput(transactionIds: ids).toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeReimbursableMarkResult(json).data,
  );

  /// `GET /claims/payers`.
  Future<List<ClaimPayerDto>> payers() => _client.send(
    ApiEndpoints.claimsPayers,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListClaimPayerDto(json).data,
  );

  /// `GET /claims/settings`.
  Future<ClaimSettingsDto> settings() => _client.send(
    ApiEndpoints.claimsSettings,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeClaimSettingsDto(json).data,
  );

  /// `PATCH /claims/settings`.
  Future<ClaimSettingsDto> updateSettings(ClaimSettingsPatch input) =>
      _client.send(
        ApiEndpoints.claimsSettingsUpdate,
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeClaimSettingsDto(json).data,
      );
}

/// The Reimbursement Claims API.
final Provider<ClaimsApi> claimsApiProvider = Provider<ClaimsApi>(
  (Ref ref) => ClaimsApi(ref.watch(apiClientProvider)),
);

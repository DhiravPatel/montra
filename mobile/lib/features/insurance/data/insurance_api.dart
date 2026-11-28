import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Insurance` tag of the contract (WAVE4 §2):
/// policies with their terms, the premium schedule, payments (a linked
/// transaction or the expense recorded from the due row), renewals, the
/// claims log, documents, cover targets and reminder settings.
///
/// Creates a retry could duplicate (a policy, a renewal, a payment, a
/// claim) take an `Idempotency-Key`; every other change sends the shown
/// `version`, so a change made elsewhere answers `VERSION_CONFLICT`.
/// Policies belong to their owner only: anyone else's answer `NOT_FOUND`.
class InsuranceApi {
  /// Creates the API over [client].
  InsuranceApi(this._client);

  final ApiClient _client;

  static Map<String, String> _id(String id) => <String, String>{'id': id};

  static Map<String, String> _claim(String id) => <String, String>{
    'claimId': id,
  };

  static InsurancePolicyDetail _detail(Map<String, Object?> json) =>
      decodeEnvelopeInsurancePolicyDetail(json).data;

  static InsuranceOverview _overview(Map<String, Object?> json) =>
      decodeEnvelopeInsuranceOverview(json).data;

  /// `GET /insurance/overview`.
  Future<InsuranceOverview> overview() =>
      _client.send(ApiEndpoints.insuranceOverview, decode: _overview);

  /// `GET /insurance/summary` (the Home card).
  Future<InsuranceSummary> summary() => _client.send(
    ApiEndpoints.insuranceSummary,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeInsuranceSummary(json).data,
  );

  /// `PUT /insurance/cover-targets`: your own target ([target] `""`
  /// removes it).
  Future<InsuranceOverview> setTarget(InsuranceCoverTargetInput input) =>
      _client.send(
        ApiEndpoints.insuranceCoverTargetSet,
        body: input.toJson(),
        decode: _overview,
      );

  /// `GET /insurance/policies` ([status] open, ended or all).
  Future<List<InsurancePolicy>> list({String status = 'open'}) => _client.send(
    ApiEndpoints.insurancePolicies,
    query: <String, Object?>{'status': status},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListInsurancePolicy(json).data,
  );

  /// `POST /insurance/policies` with an `Idempotency-Key` ([key]).
  Future<InsurancePolicyDetail> create(
    InsurancePolicyInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.insurancePolicyCreate,
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _detail,
  );

  /// `GET /insurance/policies/{id}`.
  Future<InsurancePolicyDetail> get(String id) => _client.send(
    ApiEndpoints.insurancePolicyGet,
    pathParameters: _id(id),
    decode: _detail,
  );

  /// `PATCH /insurance/policies/{id}`: only the changed fields ([body],
  /// built with `partialPatch`) and the shown `version`.
  Future<InsurancePolicyDetail> update(String id, Map<String, Object?> body) =>
      _client.send(
        ApiEndpoints.insurancePolicyUpdate,
        pathParameters: _id(id),
        body: body,
        decode: _detail,
      );

  /// `DELETE /insurance/policies/{id}?version=`: linked transactions stay.
  Future<void> delete(String id, int version) => _client.send(
    ApiEndpoints.insurancePolicyDelete,
    pathParameters: _id(id),
    query: <String, Object?>{'version': version},
    decode: decodeEnvelopeEmpty,
  );

  /// `POST /insurance/policies/{id}/reinstate` (only while lapsed).
  Future<InsurancePolicyDetail> reinstate(String id, int version) =>
      _client.send(
        ApiEndpoints.insurancePolicyReinstate,
        pathParameters: _id(id),
        body: InsurancePolicyVersionInput(version: version).toJson(),
        decode: _detail,
      );

  /// `POST /insurance/policies/{id}/end`: matured, surrendered, claimed
  /// out or closed on a date.
  Future<InsurancePolicyDetail> end(String id, InsurancePolicyEndInput input) =>
      _client.send(
        ApiEndpoints.insurancePolicyEnd,
        pathParameters: _id(id),
        body: input.toJson(),
        decode: _detail,
      );

  /// `POST /insurance/policies/{id}/reopen`: undoes a recorded end.
  Future<InsurancePolicyDetail> reopen(String id, int version) => _client.send(
    ApiEndpoints.insurancePolicyReopen,
    pathParameters: _id(id),
    body: InsurancePolicyVersionInput(version: version).toJson(),
    decode: _detail,
  );

  /// `POST /insurance/policies/{id}/renew` with an `Idempotency-Key`.
  Future<InsurancePolicyDetail> renew(
    String id,
    InsurancePolicyRenewInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.insurancePolicyRenew,
    pathParameters: _id(id),
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _detail,
  );

  /// `POST /insurance/policies/{id}/premiums` with an `Idempotency-Key`:
  /// a linked transaction, or the expense recorded now.
  Future<InsurancePolicyDetail> pay(
    String id,
    InsurancePremiumPayInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.insurancePremiumPay,
    pathParameters: _id(id),
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _detail,
  );

  /// `DELETE /insurance/policies/{id}/premiums/{paymentId}`: the payment
  /// is kept as history and the transaction is not touched.
  Future<InsurancePolicyDetail> removePayment(String id, String paymentId) =>
      _client.send(
        ApiEndpoints.insurancePremiumRemove,
        pathParameters: <String, String>{'id': id, 'paymentId': paymentId},
        decode: _detail,
      );

  /// `GET /insurance/policies/{id}/premium-candidates?due_on=`.
  Future<List<InsurancePremiumCandidate>> candidates(
    String id, {
    required String dueOn,
  }) => _client.send(
    ApiEndpoints.insurancePremiumCandidates,
    pathParameters: _id(id),
    query: <String, Object?>{'due_on': dueOn},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListInsurancePremiumCandidate(json).data,
  );

  /// `POST /insurance/policies/{id}/documents`.
  Future<InsurancePolicyDetail> attach(String id, String fileId) =>
      _client.send(
        ApiEndpoints.insuranceDocumentAttach,
        pathParameters: _id(id),
        body: InsuranceDocumentInput(fileId: fileId).toJson(),
        decode: _detail,
      );

  /// `DELETE /insurance/policies/{id}/documents/{fileId}` (the file stays).
  Future<InsurancePolicyDetail> detach(String id, String fileId) =>
      _client.send(
        ApiEndpoints.insuranceDocumentDetach,
        pathParameters: <String, String>{'id': id, 'fileId': fileId},
        decode: _detail,
      );

  /// `POST /insurance/policies/{id}/claims` with an `Idempotency-Key`.
  Future<InsurancePolicyDetail> addClaim(
    String id,
    InsuranceClaimInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.insuranceClaimCreate,
    pathParameters: _id(id),
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _detail,
  );

  /// `PATCH /insurance/claims/{claimId}`: only the changed fields.
  Future<InsurancePolicyDetail> updateClaim(
    String claimId,
    Map<String, Object?> body,
  ) => _client.send(
    ApiEndpoints.insuranceClaimUpdate,
    pathParameters: _claim(claimId),
    body: body,
    decode: _detail,
  );

  /// `DELETE /insurance/claims/{claimId}?version=`.
  Future<InsurancePolicyDetail> deleteClaim(String claimId, int version) =>
      _client.send(
        ApiEndpoints.insuranceClaimDelete,
        pathParameters: _claim(claimId),
        query: <String, Object?>{'version': version},
        decode: _detail,
      );

  /// `POST /insurance/claims/{claimId}/documents`.
  Future<InsurancePolicyDetail> attachClaim(String claimId, String fileId) =>
      _client.send(
        ApiEndpoints.insuranceClaimDocumentAttach,
        pathParameters: _claim(claimId),
        body: InsuranceDocumentInput(fileId: fileId).toJson(),
        decode: _detail,
      );

  /// `DELETE /insurance/claims/{claimId}/documents/{fileId}`.
  Future<InsurancePolicyDetail> detachClaim(String claimId, String fileId) =>
      _client.send(
        ApiEndpoints.insuranceClaimDocumentDetach,
        pathParameters: <String, String>{'claimId': claimId, 'fileId': fileId},
        decode: _detail,
      );

  /// `GET /insurance/settings`.
  Future<InsuranceSettings> settings() => _client.send(
    ApiEndpoints.insuranceSettings,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeInsuranceSettings(json).data,
  );

  /// `PUT /insurance/settings` (versioned; 0 before the first save).
  Future<InsuranceSettings> saveSettings(InsuranceSettingsInput input) =>
      _client.send(
        ApiEndpoints.insuranceSettingsUpdate,
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeInsuranceSettings(json).data,
      );
}

/// The Insurance API over the signed-in client.
final Provider<InsuranceApi> insuranceApiProvider = Provider<InsuranceApi>(
  (Ref ref) => InsuranceApi(ref.watch(apiClientProvider)),
);

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Credit Cards` tag of the contract: managed cards
/// with their billing cycles, recorded statements (versioned, with
/// history), fee tags and card EMIs.
///
/// Everything is manual, from the person's own statement: Montra never
/// moves money (a card payment is recorded with the existing transfer
/// endpoint). Creates a retry could duplicate (managing a card, a
/// statement, a fee, an EMI) take an `Idempotency-Key`; every other change
/// sends the displayed `version`, so a change made elsewhere answers
/// `VERSION_CONFLICT`. Cards belong to their owner only: anyone else's
/// answer `NOT_FOUND`.
class CreditCardsApi {
  /// Creates the API over [client].
  CreditCardsApi(this._client);

  final ApiClient _client;

  /// `GET /cards`: managed and archived cards, credit-card accounts not
  /// managed yet, whether card EMIs are available and the fair-use cap.
  Future<CardsOverview> overview() => _client.send(
    ApiEndpoints.cardsList,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCardsOverview(json).data,
  );

  /// `GET /cards/summary`: the `cards` dashboard widget.
  Future<CardsSummary> summary() => _client.send(
    ApiEndpoints.cardsSummary,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCardsSummary(json).data,
  );

  /// `POST /cards` with an `Idempotency-Key` ([key]): starts managing one
  /// of the person's credit-card accounts.
  Future<CardDetail> manage(CardManageInput input, {required String key}) =>
      _client.send(
        ApiEndpoints.cardsManage,
        body: input.toJson(),
        headers: <String, String>{Idempotency.header: key},
        decode: _decodeDetail,
      );

  /// `GET /cards/{id}`: the current cycle, the last 12 closed cycles,
  /// fees per cycle and card EMIs.
  Future<CardDetail> get(String id) => _card(ApiEndpoints.cardsGet, id);

  /// `PATCH /cards/{id}`: settings, sent with the displayed version.
  Future<CardDetail> update(String id, CardSettingsInput input) =>
      _card(ApiEndpoints.cardsUpdate, id, body: input.toJson());

  /// `POST /cards/{id}/archive`.
  Future<CardDetail> archive(String id, {required int version}) => _card(
    ApiEndpoints.cardsArchive,
    id,
    body: CardVersion(version: version).toJson(),
  );

  /// `POST /cards/{id}/unarchive`.
  Future<CardDetail> unarchive(String id, {required int version}) => _card(
    ApiEndpoints.cardsUnarchive,
    id,
    body: CardVersion(version: version).toJson(),
  );

  /// `GET /cards/{id}/cycles/{statement_date}`: the statement next to
  /// Montra's total with the transactions on each side.
  Future<CardCycleComparison> cycle(String id, String statementDate) =>
      _client.send(
        ApiEndpoints.cardsCycle,
        pathParameters: <String, String>{
          'id': id,
          'statement_date': statementDate,
        },
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeCardCycleComparison(json).data,
      );

  /// `POST /cards/{id}/statements` with an `Idempotency-Key` ([key]).
  Future<CardDetail> recordStatement(
    String id,
    CardStatementInput input, {
    required String key,
  }) => _card(
    ApiEndpoints.cardsStatementRecord,
    id,
    body: input.toJson(),
    key: key,
  );

  /// `PATCH /cards/{id}/statements/{statement_id}`: a new revision (the
  /// earlier ones are kept).
  Future<CardDetail> editStatement(
    String id,
    String statementId,
    CardStatementEdit input,
  ) => _client.send(
    ApiEndpoints.cardsStatementUpdate,
    pathParameters: <String, String>{'id': id, 'statement_id': statementId},
    body: input.toJson(),
    decode: _decodeDetail,
  );

  /// `POST /cards/{id}/statements/{statement_id}/void`: kept as history.
  Future<CardDetail> voidStatement(
    String id,
    String statementId, {
    required int version,
  }) => _client.send(
    ApiEndpoints.cardsStatementVoid,
    pathParameters: <String, String>{'id': id, 'statement_id': statementId},
    body: CardVersion(version: version).toJson(),
    decode: _decodeDetail,
  );

  /// `GET /cards/{id}/statements/{statement_id}/history`, newest first.
  Future<CardStatementHistory> statementHistory(
    String id,
    String statementId,
  ) => _client.send(
    ApiEndpoints.cardsStatementHistory,
    pathParameters: <String, String>{'id': id, 'statement_id': statementId},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCardStatementHistory(json).data,
  );

  /// `POST /cards/{id}/fees` with an `Idempotency-Key` ([key]): tags a
  /// spend as a card fee, or records a new fee as an expense on the card.
  Future<CardDetail> recordFee(
    String id,
    CardFeeInput input, {
    required String key,
  }) => _card(ApiEndpoints.cardsFeeRecord, id, body: input.toJson(), key: key);

  /// `DELETE /cards/{id}/fees/{fee_id}?version=`: the tag is kept as
  /// history and the transaction stays.
  Future<CardDetail> removeFee(
    String id,
    String feeId, {
    required int version,
  }) => _client.send(
    ApiEndpoints.cardsFeeRemove,
    pathParameters: <String, String>{'id': id, 'fee_id': feeId},
    query: <String, Object?>{'version': version},
    decode: _decodeDetail,
  );

  /// `POST /cards/{id}/emis` with an `Idempotency-Key` ([key]): creates
  /// exactly one linked loan. Answers `FEATURE_NOT_CONFIGURED` when card
  /// EMIs are not available (the button is hidden then).
  Future<CardDetail> createEmi(
    String id,
    CardEmiInput input, {
    required String key,
  }) => _card(ApiEndpoints.cardsEmiCreate, id, body: input.toJson(), key: key);

  Future<CardDetail> _card(
    ApiEndpoint endpoint,
    String id, {
    Map<String, Object?>? body,
    String? key,
  }) => _client.send(
    endpoint,
    pathParameters: <String, String>{'id': id},
    body: body,
    headers: key == null
        ? const <String, String>{}
        : <String, String>{Idempotency.header: key},
    decode: _decodeDetail,
  );

  static CardDetail _decodeDetail(Map<String, Object?> json) =>
      decodeEnvelopeCardDetail(json).data;
}

/// The [CreditCardsApi] over the shared client.
final Provider<CreditCardsApi> creditCardsApiProvider =
    Provider<CreditCardsApi>(
      (Ref ref) => CreditCardsApi(ref.watch(apiClientProvider)),
    );

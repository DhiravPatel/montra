import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Quick Add` tag of the contract (WAVE4 §3):
/// templates, pinned favourites, one-tap use and suggestions.
///
/// Creates a retry could duplicate (a template, a template saved from a
/// transaction, a use) take an `Idempotency-Key`, so a double tap records
/// once. Edits send the template's displayed `version`; pin, unpin and
/// reorder send the pinned list's `pins_version`; a change made elsewhere
/// answers `VERSION_CONFLICT`. Templates belong to their owner only:
/// anyone else's answer `NOT_FOUND`. A use is recorded by the server with
/// the same code as a hand-made transaction; Undo is the existing void.
class QuickAddApi {
  /// Creates the API over [client].
  QuickAddApi(this._client);

  final ApiClient _client;

  static Map<String, String> _id(String id) => <String, String>{'id': id};

  static QuickAddTemplate _template(Map<String, Object?> json) =>
      decodeEnvelopeQuickAddTemplate(json).data;

  static QuickAddTemplateList _list(Map<String, Object?> json) =>
      decodeEnvelopeQuickAddTemplateList(json).data;

  /// `GET /quick-add/favourites`: the pinned templates in order, and the
  /// suggestions.
  Future<QuickAddFavourites> favourites() => _client.send(
    ApiEndpoints.quickAddFavourites,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeQuickAddFavourites(json).data,
  );

  /// `GET /quick-add/templates` ([sort] pinned, most_used, recent or name).
  Future<QuickAddTemplateList> list({String sort = 'pinned'}) => _client.send(
    ApiEndpoints.quickAddTemplates,
    query: <String, Object?>{'sort': sort},
    decode: _list,
  );

  /// `GET /quick-add/templates/{id}`.
  Future<QuickAddTemplate> get(String id) => _client.send(
    ApiEndpoints.quickAddTemplateGet,
    pathParameters: _id(id),
    decode: _template,
  );

  /// `POST /quick-add/templates` with an `Idempotency-Key` ([key]).
  Future<QuickAddTemplate> create(
    QuickAddTemplateInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.quickAddTemplateCreate,
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _template,
  );

  /// `POST /quick-add/templates/from-transaction` with an
  /// `Idempotency-Key`.
  Future<QuickAddTemplate> createFromTransaction(
    QuickAddFromTransactionInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.quickAddTemplateFromTransaction,
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _template,
  );

  /// `PATCH /quick-add/templates/{id}`: edits with the shown `version`.
  Future<QuickAddTemplate> update(String id, QuickAddTemplatePatch patch) =>
      _client.send(
        ApiEndpoints.quickAddTemplateUpdate,
        pathParameters: _id(id),
        body: patch.toJson(),
        decode: _template,
      );

  /// `DELETE /quick-add/templates/{id}`.
  Future<void> delete(String id) => _client.sendNoContent(
    ApiEndpoints.quickAddTemplateDelete,
    pathParameters: _id(id),
  );

  /// `POST /quick-add/templates/{id}/use` with an `Idempotency-Key`: the
  /// transaction dated today. [input] carries the amount(s) the template
  /// asks for at use time.
  Future<QuickAddUseResult> use(
    String id,
    QuickAddUseInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.quickAddTemplateUse,
    pathParameters: _id(id),
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeQuickAddUseResult(json).data,
  );

  /// Undo of a use: the existing void (`DELETE /transactions/{id}`, or
  /// `DELETE /transactions/transfers/{id}` for a transfer).
  Future<void> undo(QuickAddUseResult result) async {
    final TransferDto? transfer = result.transfer;
    if (transfer != null) {
      await _client.send(
        ApiEndpoints.deleteTransfer,
        pathParameters: _id(transfer.id),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeTransferDto(json).data,
      );
      return;
    }
    final TransactionDto? transaction = result.transaction;
    if (transaction != null) {
      await _client.send(
        ApiEndpoints.deleteTransaction,
        pathParameters: _id(transaction.id),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeTransactionDto(json).data,
      );
    }
  }

  /// `PUT /quick-add/pins`: the favourites in order ([templateIds]); the
  /// others are unpinned.
  Future<QuickAddTemplateList> setPins(
    List<String> templateIds, {
    required int pinsVersion,
  }) => _client.send(
    ApiEndpoints.quickAddPinsSet,
    body: QuickAddPinsInput(
      pinsVersion: pinsVersion,
      templateIds: templateIds,
    ).toJson(),
    decode: _list,
  );

  /// `POST /quick-add/templates/{id}/pin` or `/unpin`.
  Future<QuickAddTemplateList> pin(
    String id, {
    required int pinsVersion,
    required bool pinned,
  }) => _client.send(
    pinned
        ? ApiEndpoints.quickAddTemplatePin
        : ApiEndpoints.quickAddTemplateUnpin,
    pathParameters: _id(id),
    body: QuickAddPinVersionInput(pinsVersion: pinsVersion).toJson(),
    decode: _list,
  );

  /// `POST /quick-add/suggestions/dismissals`: never suggested again.
  Future<void> dismiss(QuickAddSuggestion suggestion) => _client.sendNoContent(
    ApiEndpoints.quickAddSuggestionDismiss,
    body: QuickAddDismissInput(
      amount: suggestion.amount.amount,
      categoryId: suggestion.category.id,
      currency: suggestion.amount.currency,
      merchantId: suggestion.merchant.id,
      typeValue: QuickAddDismissInputType.fromJson(suggestion.typeValue.json),
    ).toJson(),
  );
}

/// The Quick Add API over the signed-in client.
final Provider<QuickAddApi> quickAddApiProvider = Provider<QuickAddApi>(
  (Ref ref) => QuickAddApi(ref.watch(apiClientProvider)),
);

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Things I Own` tag of the contract: items with a
/// return window, warranty, cover, services, readings, claims and an end of
/// life.
///
/// Creates a retry could duplicate (an item, a service, a reading, a "Used
/// it" check-in, the end of life, a replacement, a claim pack and an
/// inventory export) take an `Idempotency-Key`. Every other change sends the
/// item's displayed `version` (a claim change sends the claim's), so a
/// change made elsewhere answers `VERSION_CONFLICT` instead of being
/// overwritten. Items belong to their owner only: anyone else's answer
/// `NOT_FOUND`. Claim packs and exports are private files: creating one
/// answers no link, and the access call gives a short-lived signed link that
/// is fetched at once and never stored.
class ThingsIOwnApi {
  /// Creates the API over [client].
  ThingsIOwnApi(this._client);

  final ApiClient _client;

  /// Items per page (the server's default).
  static const int pageSize = 50;

  /// One page of `GET /owned-items`: [filter] is `active`, `returnable`,
  /// `warranty_ending`, `service_due`, `ended` or `all`; [status], [room],
  /// [categoryId] and the search text [q] narrow it further.
  Future<CursorPage<OwnedItem>> list({
    String? filter,
    String? status,
    String? room,
    String? categoryId,
    String? q,
    String? cursor,
    int limit = pageSize,
  }) => _client.send(
    ApiEndpoints.ownedItems,
    query: <String, Object?>{
      'filter': filter,
      'status': status,
      'room': room,
      'category_id': categoryId,
      'q': q,
      'cursor': cursor,
      'limit': limit,
    },
    decode: (Map<String, Object?> json) {
      final EnvelopeListOwnedItem envelope = decodeEnvelopeListOwnedItem(json);
      return CursorPage<OwnedItem>(envelope.data, envelope.meta.nextCursor);
    },
  );

  /// `GET /owned-items/prefill`: what a transaction, a receipt or a bought
  /// wishlist item fills in (exactly one source, or a transaction with its
  /// receipt).
  Future<OwnedItemPrefill> prefill({
    String? transactionId,
    String? receiptId,
    String? wishlistItemId,
  }) => _client.send(
    ApiEndpoints.ownedItemPrefill,
    query: <String, Object?>{
      'transaction_id': transactionId,
      'receipt_id': receiptId,
      'wishlist_item_id': wishlistItemId,
    },
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeOwnedItemPrefill(json).data,
  );

  /// `POST /owned-items` with an `Idempotency-Key` ([key]).
  Future<OwnedItemDetail> create(OwnedItemInput input, {required String key}) =>
      _client.send(
        ApiEndpoints.ownedItemCreate,
        body: input.toJson(),
        headers: <String, String>{Idempotency.header: key},
        decode: _decodeDetail,
      );

  /// `GET /owned-items/{id}` with its parts, costs and timeline.
  Future<OwnedItemDetail> get(String id) =>
      _item(ApiEndpoints.ownedItemGet, id);

  /// `PATCH /owned-items/{id}`: only the fields in [patch] change.
  Future<OwnedItemDetail> update(String id, OwnedItemPatch patch) =>
      _item(ApiEndpoints.ownedItemUpdate, id, body: patch.toJson());

  /// `POST /owned-items/{id}/repair`: the item goes in for repair.
  Future<OwnedItemDetail> repair(String id, {required int version}) => _item(
    ApiEndpoints.ownedItemRepair,
    id,
    body: OwnedVersionInput(version: version).toJson(),
  );

  /// `POST /owned-items/{id}/back`: back from repair.
  Future<OwnedItemDetail> back(String id, {required int version}) => _item(
    ApiEndpoints.ownedItemBack,
    id,
    body: OwnedVersionInput(version: version).toJson(),
  );

  /// `POST /owned-items/{id}/end` with an `Idempotency-Key`: sold, given
  /// away, discarded, lost or stolen. Reminders stop; history is kept.
  Future<OwnedItemDetail> end(
    String id,
    OwnedEndInput input, {
    required String key,
  }) => _item(ApiEndpoints.ownedItemEnd, id, body: input.toJson(), key: key);

  /// `POST /owned-items/{id}/coverages`: an extended warranty or insurance.
  Future<OwnedItemDetail> addCoverage(String id, OwnedCoverageWrite input) =>
      _item(ApiEndpoints.ownedItemCoverageAdd, id, body: input.toJson());

  /// `PUT /owned-items/{id}/coverages/{coverage_id}`.
  Future<OwnedItemDetail> updateCoverage(
    String id,
    String coverageId,
    OwnedCoverageWrite input,
  ) => _part(
    ApiEndpoints.ownedItemCoverageUpdate,
    id,
    'coverage_id',
    coverageId,
    body: input.toJson(),
  );

  /// `DELETE /owned-items/{id}/coverages/{coverage_id}`.
  Future<OwnedItemDetail> removeCoverage(
    String id,
    String coverageId, {
    required int version,
  }) => _part(
    ApiEndpoints.ownedItemCoverageRemove,
    id,
    'coverage_id',
    coverageId,
    query: <String, Object?>{'version': version},
  );

  /// `POST /owned-items/{id}/documents`: links an uploaded file
  /// (`owned_item_photo` or `owned_item_document`).
  Future<OwnedItemDetail> addDocument(String id, OwnedDocumentWrite input) =>
      _item(ApiEndpoints.ownedItemDocumentAdd, id, body: input.toJson());

  /// `DELETE /owned-items/{id}/documents/{file_id}`.
  Future<OwnedItemDetail> removeDocument(
    String id,
    String fileId, {
    required int version,
  }) => _part(
    ApiEndpoints.ownedItemDocumentRemove,
    id,
    'file_id',
    fileId,
    query: <String, Object?>{'version': version},
  );

  /// `POST /owned-items/{id}/schedules`.
  Future<OwnedItemDetail> addSchedule(String id, OwnedScheduleWrite input) =>
      _item(ApiEndpoints.ownedItemScheduleAdd, id, body: input.toJson());

  /// `PUT /owned-items/{id}/schedules/{schedule_id}`.
  Future<OwnedItemDetail> updateSchedule(
    String id,
    String scheduleId,
    OwnedScheduleWrite input,
  ) => _part(
    ApiEndpoints.ownedItemScheduleUpdate,
    id,
    'schedule_id',
    scheduleId,
    body: input.toJson(),
  );

  /// `DELETE /owned-items/{id}/schedules/{schedule_id}`.
  Future<OwnedItemDetail> removeSchedule(
    String id,
    String scheduleId, {
    required int version,
  }) => _part(
    ApiEndpoints.ownedItemScheduleRemove,
    id,
    'schedule_id',
    scheduleId,
    query: <String, Object?>{'version': version},
  );

  /// `POST /owned-items/{id}/services` with an `Idempotency-Key`.
  Future<OwnedItemDetail> addService(
    String id,
    OwnedServiceInput input, {
    required String key,
  }) => _item(
    ApiEndpoints.ownedItemServiceAdd,
    id,
    body: input.toJson(),
    key: key,
  );

  /// `POST /owned-items/{id}/services/{service_id}/void`.
  Future<OwnedItemDetail> voidService(
    String id,
    String serviceId, {
    required int version,
  }) => _part(
    ApiEndpoints.ownedItemServiceVoid,
    id,
    'service_id',
    serviceId,
    body: OwnedVersionInput(version: version).toJson(),
  );

  /// `POST /owned-items/{id}/readings` with an `Idempotency-Key` (no
  /// version: readings only add).
  Future<OwnedItemDetail> addReading(
    String id,
    OwnedReadingInput input, {
    required String key,
  }) => _item(
    ApiEndpoints.ownedItemReadingAdd,
    id,
    body: input.toJson(),
    key: key,
  );

  /// `POST /owned-items/{id}/check-ins` ("Used it") with an
  /// `Idempotency-Key` (no version).
  Future<OwnedItemDetail> checkIn(
    String id,
    OwnedCheckInInput input, {
    required String key,
  }) =>
      _item(ApiEndpoints.ownedItemCheckIn, id, body: input.toJson(), key: key);

  /// `DELETE /owned-items/{id}/usage/{usage_id}`: removes a reading or a
  /// check-in.
  Future<OwnedItemDetail> removeUsage(
    String id,
    String usageId, {
    required int version,
  }) => _part(
    ApiEndpoints.ownedItemUsageRemove,
    id,
    'usage_id',
    usageId,
    query: <String, Object?>{'version': version},
  );

  /// `POST /owned-items/{id}/claims`: logs a warranty or insurance claim.
  Future<OwnedItemDetail> openClaim(String id, OwnedClaimInput input) =>
      _item(ApiEndpoints.ownedItemClaimOpen, id, body: input.toJson());

  /// `PATCH /owned-items/{id}/claims/{claim_id}` with the claim's version.
  Future<OwnedItemDetail> updateClaim(
    String id,
    String claimId,
    OwnedClaimPatch patch,
  ) => _part(
    ApiEndpoints.ownedItemClaimUpdate,
    id,
    'claim_id',
    claimId,
    body: patch.toJson(),
  );

  /// `POST /owned-items/{id}/claims/{claim_id}/replacement` with an
  /// `Idempotency-Key`: answers the NEW item, which carries the warranty.
  Future<OwnedItemDetail> replace(
    String id,
    String claimId,
    OwnedReplacementInput input, {
    required String key,
  }) => _part(
    ApiEndpoints.ownedItemClaimReplace,
    id,
    'claim_id',
    claimId,
    body: input.toJson(),
    key: key,
  );

  /// `POST /owned-items/{id}/claim-packs` with an `Idempotency-Key`: the
  /// pack is stored privately and the answer carries no link.
  Future<OwnedClaimPack> createClaimPack(
    String id,
    OwnedClaimPackInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.ownedItemClaimPackCreate,
    pathParameters: <String, String>{'id': id},
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeOwnedClaimPack(json).data,
  );

  /// `POST /owned-items/{id}/claim-packs/{pack_id}/access`: a short-lived
  /// signed link for the owner only.
  Future<Access> claimPackAccess(String id, String packId) => _client.send(
    ApiEndpoints.ownedItemClaimPackAccess,
    pathParameters: <String, String>{'id': id, 'pack_id': packId},
    decode: (Map<String, Object?> json) => decodeEnvelopeAccess(json).data,
  );

  /// `GET /owned-items/rooms`: the rooms the user has used.
  Future<List<String>> rooms() => _client.send(
    ApiEndpoints.ownedItemRooms,
    decode: (Map<String, Object?> json) => decodeEnvelopeListString(json).data,
  );

  /// `GET /owned-items/inventory` grouped by `room` or `category`, valued
  /// at the `value` (current or estimated) or the `purchase` price.
  Future<Inventory> inventory({
    String groupBy = 'room',
    String valuation = 'value',
  }) => _client.send(
    ApiEndpoints.ownedItemInventory,
    query: <String, Object?>{'group_by': groupBy, 'valuation': valuation},
    decode: (Map<String, Object?> json) => decodeEnvelopeInventory(json).data,
  );

  /// `POST /owned-items/inventory/exports` with an `Idempotency-Key`: a
  /// private PDF or CSV, answered without a link.
  Future<InventoryExport> exportInventory(
    InventoryExportInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.ownedItemInventoryExport,
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeInventoryExport(json).data,
  );

  /// `POST /owned-items/inventory/exports/{file_id}/access`.
  Future<Access> exportAccess(String fileId) => _client.send(
    ApiEndpoints.ownedItemInventoryExportAccess,
    pathParameters: <String, String>{'file_id': fileId},
    decode: (Map<String, Object?> json) => decodeEnvelopeAccess(json).data,
  );

  /// `GET /owned-items/summary`: the `ownership` dashboard widget.
  Future<OwnershipSummary> summary() => _client.send(
    ApiEndpoints.ownedItemSummary,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeOwnershipSummary(json).data,
  );

  /// `GET /owned-items/settings`: the "Track warranty?" prompt rule.
  Future<OwnershipSettings> settings() => _client.send(
    ApiEndpoints.ownedItemSettings,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeOwnershipSettings(json).data,
  );

  /// `PUT /owned-items/settings`.
  Future<OwnershipSettings> updateSettings(OwnershipSettingsInput input) =>
      _client.send(
        ApiEndpoints.ownedItemSettingsUpdate,
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeOwnershipSettings(json).data,
      );

  /// `GET /owned-items/track-prompt`: whether transaction
  /// [transactionId] shows "Track warranty?", and why.
  Future<TrackPrompt> trackPrompt(String transactionId) => _client.send(
    ApiEndpoints.ownedItemTrackPrompt,
    query: <String, Object?>{'transaction_id': transactionId},
    decode: (Map<String, Object?> json) => decodeEnvelopeTrackPrompt(json).data,
  );

  /// `POST /owned-items/track-prompt/dismissals`: never ask again for
  /// [transactionId].
  Future<void> dismissTrackPrompt(String transactionId) => _client.send(
    ApiEndpoints.ownedItemTrackPromptDismiss,
    body: OwnedItemsTrackPromptDismissRequest(transactionId: transactionId)
        .toJson(),
    decode: (Map<String, Object?> json) => decodeEnvelopeEmpty(json).data,
  );

  /// `POST /think-twice/items/{id}/review`: answers the regret check of the
  /// Think Twice purchase an item came from ([input] carries the wishlist
  /// item's version, `wishlist.wishlist_version`).
  Future<WishlistItemDetail> answerRegretCheck(
    String wishlistItemId,
    WishlistReviewInput input,
  ) => _client.send(
    ApiEndpoints.thinkTwiceReview,
    pathParameters: <String, String>{'id': wishlistItemId},
    body: input.toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeWishlistItemDetail(json).data,
  );

  Future<OwnedItemDetail> _item(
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

  Future<OwnedItemDetail> _part(
    ApiEndpoint endpoint,
    String id,
    String name,
    String partId, {
    Map<String, Object?>? body,
    Map<String, Object?> query = const <String, Object?>{},
    String? key,
  }) => _client.send(
    endpoint,
    pathParameters: <String, String>{'id': id, name: partId},
    body: body,
    query: query,
    headers: key == null
        ? const <String, String>{}
        : <String, String>{Idempotency.header: key},
    decode: _decodeDetail,
  );

  static OwnedItemDetail _decodeDetail(Map<String, Object?> json) =>
      decodeEnvelopeOwnedItemDetail(json).data;
}

/// The [ThingsIOwnApi] over the shared client.
final Provider<ThingsIOwnApi> thingsIOwnApiProvider = Provider<ThingsIOwnApi>(
  (Ref ref) => ThingsIOwnApi(ref.watch(apiClientProvider)),
);

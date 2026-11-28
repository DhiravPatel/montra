import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Think Twice` tag of the contract: the cooling-off
/// wishlist.
///
/// Adding an item and recording its purchase take an `Idempotency-Key` (a
/// retry after a lost connection never adds a second one). Every change to
/// an item sends the displayed `version`, so a change made elsewhere
/// answers `VERSION_CONFLICT` instead of being overwritten. Items belong to
/// their owner only: anyone else's answer `NOT_FOUND`.
class ThinkTwiceApi {
  /// Creates the API over [client].
  ThinkTwiceApi(this._client);

  final ApiClient _client;

  /// Items per page (the server's default).
  static const int pageSize = 50;

  /// One page of `GET /think-twice/items` for [tab] (`waiting`, `decide`,
  /// `bought`, `skipped`, `removed` or `all`).
  Future<CursorPage<WishlistItem>> list({
    required String tab,
    String? cursor,
    int limit = pageSize,
  }) => _client.send(
    ApiEndpoints.thinkTwiceList,
    query: <String, Object?>{'tab': tab, 'cursor': cursor, 'limit': limit},
    decode: (Map<String, Object?> json) {
      final EnvelopeListWishlistItem envelope = decodeEnvelopeListWishlistItem(
        json,
      );
      return CursorPage<WishlistItem>(envelope.data, envelope.meta.nextCursor);
    },
  );

  /// `POST /think-twice/items` with an `Idempotency-Key` ([key]).
  Future<WishlistItemDetail> create(
    WishlistItemInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.thinkTwiceCreate,
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _decodeDetail,
  );

  /// `GET /think-twice/items/{id}` with its price history.
  Future<WishlistItemDetail> get(String id) =>
      _item(ApiEndpoints.thinkTwiceGet, id);

  /// `PATCH /think-twice/items/{id}`: only the fields in [patch] change; a
  /// new price is added to the price history.
  Future<WishlistItemDetail> update(String id, WishlistItemPatch patch) =>
      _item(ApiEndpoints.thinkTwiceUpdate, id, body: patch.toJson());

  /// `DELETE /think-twice/items/{id}`: removed items count nowhere (the
  /// history is kept).
  Future<WishlistItemDetail> remove(String id, {required int version}) => _item(
    ApiEndpoints.thinkTwiceRemove,
    id,
    query: <String, Object?>{'version': version},
  );

  /// `GET /think-twice/items/{id}/decision`: the decision screen.
  Future<WishlistDecision> decision(String id) => _client.send(
    ApiEndpoints.thinkTwiceDecision,
    pathParameters: <String, String>{'id': id},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeWishlistDecision(json).data,
  );

  /// `POST /think-twice/items/{id}/buy`.
  Future<WishlistItemDetail> buy(String id, WishlistBuyInput input) =>
      _item(ApiEndpoints.thinkTwiceBuy, id, body: input.toJson());

  /// `POST /think-twice/items/{id}/skip`: the price now counts as Kept.
  Future<WishlistItemDetail> skip(String id, WishlistSkipInput input) =>
      _item(ApiEndpoints.thinkTwiceSkip, id, body: input.toJson());

  /// `POST /think-twice/items/{id}/plan`: a planned goal contribution only.
  Future<WishlistItemDetail> plan(String id, WishlistPlanInput input) =>
      _item(ApiEndpoints.thinkTwicePlan, id, body: input.toJson());

  /// `POST /think-twice/items/{id}/reopen`: the amount leaves Kept.
  Future<WishlistItemDetail> reopen(String id, {required int version}) => _item(
    ApiEndpoints.thinkTwiceReopen,
    id,
    body: WishlistVersionInput(version: version).toJson(),
  );

  /// `POST /think-twice/items/{id}/wait`: a new wait counted from now.
  Future<WishlistItemDetail> wait(String id, WishlistWaitInput input) =>
      _item(ApiEndpoints.thinkTwiceWait, id, body: input.toJson());

  /// `POST /think-twice/items/{id}/review`: the regret check.
  Future<WishlistItemDetail> review(String id, WishlistReviewInput input) =>
      _item(ApiEndpoints.thinkTwiceReview, id, body: input.toJson());

  /// `GET /think-twice/items/{id}/purchase-matches`.
  Future<List<WishlistPurchaseMatch>> purchaseMatches(String id) =>
      _client.send(
        ApiEndpoints.thinkTwicePurchaseMatches,
        pathParameters: <String, String>{'id': id},
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeListWishlistPurchaseMatch(json).data,
      );

  /// `POST /think-twice/items/{id}/link`.
  Future<WishlistItemDetail> link(String id, WishlistLinkInput input) =>
      _item(ApiEndpoints.thinkTwiceLink, id, body: input.toJson());

  /// `POST /think-twice/items/{id}/unlink`.
  Future<WishlistItemDetail> unlink(String id, {required int version}) => _item(
    ApiEndpoints.thinkTwiceUnlink,
    id,
    body: WishlistVersionInput(version: version).toJson(),
  );

  /// `POST /think-twice/items/{id}/purchase` with an `Idempotency-Key`:
  /// records the purchase as a new expense and links it.
  Future<WishlistItemDetail> recordPurchase(
    String id,
    WishlistPurchaseInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.thinkTwicePurchase,
    pathParameters: <String, String>{'id': id},
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _decodeDetail,
  );

  /// `POST /think-twice/items/{id}/buddy`: asks one friend.
  Future<WishlistItemDetail> askBuddy(String id, WishlistBuddyAskInput input) =>
      _item(ApiEndpoints.thinkTwiceBuddyAsk, id, body: input.toJson());

  /// `DELETE /think-twice/items/{id}/buddy`.
  Future<WishlistItemDetail> withdrawBuddy(String id, {required int version}) =>
      _item(
        ApiEndpoints.thinkTwiceBuddyWithdraw,
        id,
        query: <String, Object?>{'version': version},
      );

  /// `PUT /think-twice/items/{id}/buddy/share-decision`: whether the buddy
  /// sees the decision (still waiting, bought or skipped, nothing else).
  /// `NOT_FOUND` when nobody was asked.
  Future<WishlistItemDetail> shareDecision(
    String id,
    WishlistShareDecisionInput input,
  ) => _item(
    ApiEndpoints.thinkTwiceBuddyShareDecision,
    id,
    body: input.toJson(),
  );

  /// `GET /think-twice/buddy-requests`: opinions friends asked the user for.
  Future<List<WishlistBuddyRequest>> buddyRequests() => _client.send(
    ApiEndpoints.thinkTwiceBuddyRequests,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListWishlistBuddyRequest(json).data,
  );

  /// `GET /think-twice/buddy-requests/{id}`.
  Future<WishlistBuddyRequest> buddyRequest(String id) => _client.send(
    ApiEndpoints.thinkTwiceBuddyRequest,
    pathParameters: <String, String>{'id': id},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeWishlistBuddyRequest(json).data,
  );

  /// `POST /think-twice/buddy-requests/{id}/answer`.
  Future<WishlistBuddyRequest> answerBuddy(
    String id,
    WishlistBuddyAnswerInput input,
  ) => _client.send(
    ApiEndpoints.thinkTwiceBuddyAnswer,
    pathParameters: <String, String>{'id': id},
    body: input.toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeWishlistBuddyRequest(json).data,
  );

  /// `GET /think-twice/settings` (defaults on first use).
  Future<WishlistSettings> settings() =>
      _client.send(ApiEndpoints.thinkTwiceSettings, decode: _decodeSettings);

  /// `PUT /think-twice/settings`: the tiers and the regret-check delay.
  Future<WishlistSettings> updateSettings(WishlistSettingsInput input) =>
      _client.send(
        ApiEndpoints.thinkTwiceSettingsUpdate,
        body: input.toJson(),
        decode: _decodeSettings,
      );

  /// `PUT /think-twice/settings/category-waits/{categoryId}`.
  Future<WishlistSettings> setCategoryWait(
    String categoryId,
    WishlistCategoryWaitInput input,
  ) => _client.send(
    ApiEndpoints.thinkTwiceCategoryWaitSet,
    pathParameters: <String, String>{'categoryId': categoryId},
    body: input.toJson(),
    decode: _decodeSettings,
  );

  /// `DELETE /think-twice/settings/category-waits/{categoryId}`.
  Future<WishlistSettings> deleteCategoryWait(String categoryId) =>
      _client.send(
        ApiEndpoints.thinkTwiceCategoryWaitDelete,
        pathParameters: <String, String>{'categoryId': categoryId},
        decode: _decodeSettings,
      );

  /// `GET /think-twice/wait-preview`: the wait the rules give [price]
  /// (exact decimal) in [currency], raised to [categoryId]'s minimum.
  Future<WishlistWaitPreview> waitPreview({
    required String price,
    String? currency,
    String? categoryId,
  }) => _client.send(
    ApiEndpoints.thinkTwiceWaitPreview,
    query: <String, Object?>{
      'price': price,
      'currency': currency,
      'category_id': categoryId,
    },
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeWishlistWaitPreview(json).data,
  );

  /// `GET /think-twice/stats`.
  Future<WishlistStats> stats() => _client.send(
    ApiEndpoints.thinkTwiceStats,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeWishlistStats(json).data,
  );

  /// `GET /think-twice/summary`: the dashboard widget.
  Future<WishlistSummary> summary() => _client.send(
    ApiEndpoints.thinkTwiceSummary,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeWishlistSummary(json).data,
  );

  Future<WishlistItemDetail> _item(
    ApiEndpoint endpoint,
    String id, {
    Map<String, Object?>? body,
    Map<String, Object?> query = const <String, Object?>{},
  }) => _client.send(
    endpoint,
    pathParameters: <String, String>{'id': id},
    body: body,
    query: query,
    decode: _decodeDetail,
  );

  static WishlistItemDetail _decodeDetail(Map<String, Object?> json) =>
      decodeEnvelopeWishlistItemDetail(json).data;

  static WishlistSettings _decodeSettings(Map<String, Object?> json) =>
      decodeEnvelopeWishlistSettings(json).data;
}

/// The [ThinkTwiceApi] over the shared client.
final Provider<ThinkTwiceApi> thinkTwiceApiProvider = Provider<ThinkTwiceApi>(
  (Ref ref) => ThinkTwiceApi(ref.watch(apiClientProvider)),
);

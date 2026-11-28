import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Shopping lists` tag of the contract (WAVE4 §4).
///
/// Creates (a list, an item) take an `Idempotency-Key`. Edits send the
/// displayed `version`, so a change made by someone else meanwhile answers
/// `VERSION_CONFLICT` (reload and re-apply). A tick is a small idempotent
/// call that touches one item: two people ticking at once never lose each
/// other's ticks. A list the person cannot open answers `NOT_FOUND`.
/// Totals and estimates are the server's exact figures, never recomputed.
class ShoppingApi {
  /// Creates the API over [client].
  ShoppingApi(this._client);

  final ApiClient _client;

  static ShoppingListDetail _detail(Map<String, Object?> json) =>
      decodeEnvelopeShoppingListDetail(json).data;

  static Map<String, String> _id(String id) => <String, String>{'id': id};

  static Map<String, String> _item(String id, String itemId) =>
      <String, String>{'id': id, 'itemId': itemId};

  /// `GET /shopping/lists`: [status] `active` (default), `done`,
  /// `archived` or `all`; [usuals] true keeps lists of usuals only.
  Future<List<ShoppingList>> lists({String status = 'active', bool? usuals}) =>
      _client.send(
        ApiEndpoints.shoppingLists,
        query: <String, Object?>{
          'status': status,
          'usuals': usuals?.toString(),
        },
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeListShoppingList(json).data,
      );

  /// `GET /shopping/lists/{id}`.
  Future<ShoppingListDetail> get(String id) => _client.send(
    ApiEndpoints.shoppingListGet,
    pathParameters: _id(id),
    decode: _detail,
  );

  /// `POST /shopping/lists` with an `Idempotency-Key` ([key]). [body] is a
  /// `ShoppingListInput`.
  Future<ShoppingListDetail> create(
    Map<String, Object?> body, {
    required String key,
  }) => _client.send(
    ApiEndpoints.shoppingListCreate,
    body: body,
    headers: <String, String>{Idempotency.header: key},
    decode: _detail,
  );

  /// `PATCH /shopping/lists/{id}` (the owner; [body] carries `version`).
  Future<ShoppingListDetail> update(String id, Map<String, Object?> body) =>
      _client.send(
        ApiEndpoints.shoppingListUpdate,
        pathParameters: _id(id),
        body: body,
        decode: _detail,
      );

  /// `DELETE /shopping/lists/{id}` (the owner): gone for everyone.
  Future<void> delete(String id) => _client.send(
    ApiEndpoints.shoppingListDelete,
    pathParameters: _id(id),
    decode: (Map<String, Object?> json) => decodeEnvelopeEmpty(json).data,
  );

  /// `POST /shopping/lists/{id}/{action}`: `start`, `reopen`, `archive` or
  /// `restore`, from the displayed [version].
  Future<ShoppingListDetail> status(String id, String action, int version) =>
      _client.send(
        switch (action) {
          'start' => ApiEndpoints.shoppingListStart,
          'reopen' => ApiEndpoints.shoppingListReopen,
          'archive' => ApiEndpoints.shoppingListArchive,
          _ => ApiEndpoints.shoppingListRestore,
        },
        pathParameters: _id(id),
        body: <String, Object?>{'version': version},
        decode: _detail,
      );

  /// `POST /shopping/lists/{id}/finish`: idempotent by state, so a retry
  /// with the same purchase links nothing twice.
  Future<ShoppingListDetail> finish(
    String id, {
    String? transactionId,
    String? groupExpenseId,
    Map<String, String> prices = const <String, String>{},
  }) => _client.send(
    ApiEndpoints.shoppingListFinish,
    pathParameters: _id(id),
    body: <String, Object?>{
      'transaction_id': ?transactionId,
      'group_expense_id': ?groupExpenseId,
      if (prices.isNotEmpty)
        'prices': <Map<String, Object?>>[
          for (final MapEntry<String, String> p in prices.entries)
            <String, Object?>{'item_id': p.key, 'paid': p.value},
        ],
    },
    decode: _detail,
  );

  /// `POST /shopping/lists/{id}/items` with an `Idempotency-Key` ([key]).
  Future<ShoppingListDetail> addItem(
    String id,
    Map<String, Object?> body, {
    required String key,
  }) => _client.send(
    ApiEndpoints.shoppingItemCreate,
    pathParameters: _id(id),
    body: body,
    headers: <String, String>{Idempotency.header: key},
    decode: _detail,
  );

  /// `PATCH /shopping/lists/{id}/items/{itemId}` ([body] carries `version`).
  Future<ShoppingListDetail> updateItem(
    String id,
    String itemId,
    Map<String, Object?> body,
  ) => _client.send(
    ApiEndpoints.shoppingItemUpdate,
    pathParameters: _item(id, itemId),
    body: body,
    decode: _detail,
  );

  /// `DELETE /shopping/lists/{id}/items/{itemId}?version=`.
  Future<ShoppingListDetail> deleteItem(
    String id,
    String itemId,
    int version,
  ) => _client.send(
    ApiEndpoints.shoppingItemDelete,
    pathParameters: _item(id, itemId),
    query: <String, Object?>{'version': version},
    decode: _detail,
  );

  /// `POST /shopping/lists/{id}/items/{itemId}/tick`.
  Future<ShoppingTickResult> tick(
    String id,
    String itemId, {
    required bool ticked,
  }) => _client.send(
    ApiEndpoints.shoppingItemTick,
    pathParameters: _item(id, itemId),
    body: <String, Object?>{'ticked': ticked},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeShoppingTickResult(json).data,
  );

  /// `PUT /shopping/lists/{id}/members/{userId}` (the owner shares with a friend).
  Future<ShoppingListDetail> addMember(String id, String userId) =>
      _client.send(
        ApiEndpoints.shoppingMemberAdd,
        pathParameters: <String, String>{'id': id, 'userId': userId},
        decode: _detail,
      );

  /// `DELETE /shopping/lists/{id}/members/{userId}`: the owner removes
  /// someone, or a member leaves (their own ID).
  Future<void> removeMember(String id, String userId) => _client.send(
    ApiEndpoints.shoppingMemberRemove,
    pathParameters: <String, String>{'id': id, 'userId': userId},
    decode: (Map<String, Object?> json) => decodeEnvelopeEmpty(json).data,
  );

  /// `PUT /shopping/lists/{id}/group` (the owner).
  Future<ShoppingListDetail> shareGroup(String id, String groupId) =>
      _client.send(
        ApiEndpoints.shoppingGroupShare,
        pathParameters: _id(id),
        body: <String, Object?>{'group_id': groupId},
        decode: _detail,
      );

  /// `DELETE /shopping/lists/{id}/group` (the owner).
  Future<ShoppingListDetail> unshareGroup(String id) => _client.send(
    ApiEndpoints.shoppingGroupUnshare,
    pathParameters: _id(id),
    decode: _detail,
  );

  /// `GET /shopping/suggestions?q=`: your Price Book products and items
  /// from earlier lists.
  Future<ShoppingSuggestions> suggestions(String q) => _client.send(
    ApiEndpoints.shoppingSuggestions,
    query: <String, Object?>{'q': q},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeShoppingSuggestions(json).data,
  );
}

/// The Shopping Lists API for the signed-in session.
final Provider<ShoppingApi> shoppingApiProvider = Provider<ShoppingApi>(
  (Ref ref) => ShoppingApi(ref.watch(apiClientProvider)),
);

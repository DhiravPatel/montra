import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart'
    show AsyncNotifierProviderFamily, FutureProviderFamily;
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/shopping/data/shopping_api.dart';

/// How often an open list asks for other people's changes (no websockets).
const Duration shoppingPollInterval = Duration(seconds: 10);

/// Bumped after every Shopping Lists write so the overview is read again.
final NotifierProvider<ShoppingRevision, int> shoppingRevisionProvider =
    NotifierProvider<ShoppingRevision, int>(ShoppingRevision.new);

/// See [shoppingRevisionProvider].
class ShoppingRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks the overview as stale.
  void bump() => state++;
}

/// Lists for one filter: `active`, `done` or `archived`.
final FutureProviderFamily<List<ShoppingList>, String> shoppingListsProvider =
    FutureProvider.autoDispose.family<List<ShoppingList>, String>((
      Ref ref,
      String status,
    ) {
      ref.watch(shoppingRevisionProvider);
      return ref.read(shoppingApiProvider).lists(status: status);
    });

/// Lists of usuals (to start a new list from).
final FutureProvider<List<ShoppingList>> shoppingUsualsProvider =
    FutureProvider.autoDispose<List<ShoppingList>>((Ref ref) {
      ref.watch(shoppingRevisionProvider);
      return ref.read(shoppingApiProvider).lists(status: 'all', usuals: true);
    });

/// Suggestions while an item name is typed.
final FutureProviderFamily<ShoppingSuggestions, String>
shoppingSuggestionsProvider = FutureProvider.autoDispose
    .family<ShoppingSuggestions, String>((Ref ref, String q) {
      return ref.read(shoppingApiProvider).suggestions(q);
    });

/// One list, with the ticks still on their way.
final AsyncNotifierProviderFamily<
  ShoppingListController,
  ShoppingListDetail,
  String
>
shoppingListProvider = AsyncNotifierProvider.autoDispose
    .family<ShoppingListController, ShoppingListDetail, String>(
      ShoppingListController.new,
    );

/// Ticks sent but not answered yet, per list: item ID → the tick shown.
/// They are kept apart from the list so a poll arriving meanwhile never
/// undoes a tick the person just made.
final NotifierProvider<PendingTicks, Map<String, bool>> pendingTicksProvider =
    NotifierProvider<PendingTicks, Map<String, bool>>(PendingTicks.new);

/// See [pendingTicksProvider].
class PendingTicks extends Notifier<Map<String, bool>> {
  @override
  Map<String, bool> build() => const <String, bool>{};

  /// Shows [ticked] for [itemId] until [clear].
  void set(String itemId, {required bool ticked}) =>
      state = <String, bool>{...state, itemId: ticked};

  /// Stops overriding [itemId].
  void clear(String itemId) => state = <String, bool>{...state}..remove(itemId);
}

/// Loads a list and changes it. Every change answers the list as the
/// server now has it (also other people's changes); a tick touches only
/// its own item, then the list is read again.
class ShoppingListController extends AsyncNotifier<ShoppingListDetail> {
  /// Creates the controller for list [id].
  ShoppingListController(this.id);

  /// The list's ID.
  final String id;

  ShoppingApi get _api => ref.read(shoppingApiProvider);

  @override
  Future<ShoppingListDetail> build() => _api.get(id);

  /// Reads the list again without showing a loading state (the poll and
  /// pull-to-refresh). A failure keeps what is shown unless the list is
  /// gone, which is shown as not found.
  Future<void> refresh() async {
    try {
      state = AsyncData<ShoppingListDetail>(await _api.get(id));
    } on Object catch (error, stack) {
      if (!state.hasValue || _isGone(error)) {
        state = AsyncError<ShoppingListDetail>(error, stack);
      }
    }
  }

  static bool _isGone(Object error) =>
      error is ApiException && error.code == ErrorObjectCode.notFound;

  /// Applies a change that answers the whole list.
  Future<ShoppingListDetail> apply(
    Future<ShoppingListDetail> Function(ShoppingApi api) change,
  ) async {
    final ShoppingListDetail next = await change(_api);
    state = AsyncData<ShoppingListDetail>(next);
    ref.read(shoppingRevisionProvider.notifier).bump();
    return next;
  }

  /// Ticks or unticks [itemId]: shown at once, sent, then the list is read
  /// again. On failure the tick shown falls back to the server's and the
  /// error is rethrown for the screen to explain.
  Future<void> tick(String itemId, {required bool ticked}) async {
    final PendingTicks pending = ref.read(pendingTicksProvider.notifier);
    pending.set(itemId, ticked: ticked);
    try {
      await _api.tick(id, itemId, ticked: ticked);
      await refresh();
      ref.read(shoppingRevisionProvider.notifier).bump();
    } finally {
      pending.clear(itemId);
    }
  }
}

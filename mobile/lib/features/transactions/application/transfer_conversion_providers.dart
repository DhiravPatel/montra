import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show FutureProviderFamily;
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/transactions/data/transactions_api.dart';

// Convert to transfer (spec §20B.11): an expense in one of the user's
// accounts and an income of the same amount in another are re-linked into
// one transfer. Bookkeeping only — no money moves and balances do not
// change; every conversion can be undone.

/// Loaded pages of transfer suggestions.
@immutable
class TransferSuggestionsState {
  /// Creates the state.
  const TransferSuggestionsState({
    required this.items,
    this.nextCursor,
    this.loadingMore = false,
    this.loadMoreError,
  });

  /// Suggestions loaded so far, best first.
  final List<TransferPairSuggestion> items;

  /// Cursor of the next page; null after the last page.
  final String? nextCursor;

  /// Whether the next page is being fetched.
  final bool loadingMore;

  /// Why the last "load more" failed (the loaded items stay visible).
  final Object? loadMoreError;

  /// Whether more pages exist.
  bool get hasMore => nextCursor != null && nextCursor!.isNotEmpty;

  TransferSuggestionsState _copy({
    List<TransferPairSuggestion>? items,
    bool keepCursor = true,
    String? nextCursor,
    bool loadingMore = false,
    Object? loadMoreError,
  }) => TransferSuggestionsState(
    items: items ?? this.items,
    nextCursor: keepCursor ? this.nextCursor : nextCursor,
    loadingMore: loadingMore,
    loadMoreError: loadMoreError,
  );
}

/// The id pair of a suggestion (`from` outflow, `to` inflow).
String suggestionKey(TransferPairSuggestion s) =>
    '${s.from.transactionId}:${s.to.transactionId}';

/// Possible transfers among the user's expenses and income, a page at a
/// time. Re-read after any finance write (a conversion included).
final AsyncNotifierProvider<
  TransferSuggestionsController,
  TransferSuggestionsState
>
transferSuggestionsProvider =
    AsyncNotifierProvider.autoDispose<
      TransferSuggestionsController,
      TransferSuggestionsState
    >(TransferSuggestionsController.new);

/// See [transferSuggestionsProvider].
class TransferSuggestionsController
    extends AsyncNotifier<TransferSuggestionsState> {
  TransactionsApi get _api => ref.read(transactionsApiProvider);

  @override
  Future<TransferSuggestionsState> build() async {
    ref.watch(financeRevisionProvider);
    final CursorPage<TransferPairSuggestion> page = await _api
        .transferSuggestions();
    return TransferSuggestionsState(
      items: page.items,
      nextCursor: page.nextCursor,
    );
  }

  /// Loads the next page, if any; failures keep the loaded items.
  Future<void> loadMore() async {
    final TransferSuggestionsState? current = state.value;
    if (current == null ||
        !current.hasMore ||
        current.loadingMore ||
        state.isLoading) {
      return;
    }
    state = AsyncData<TransferSuggestionsState>(
      current._copy(loadingMore: true),
    );
    try {
      final CursorPage<TransferPairSuggestion> page = await _api
          .transferSuggestions(cursor: current.nextCursor);
      if (!ref.mounted) {
        return;
      }
      final Set<String> seen = <String>{
        for (final TransferPairSuggestion s in current.items) suggestionKey(s),
      };
      state = AsyncData<TransferSuggestionsState>(
        current._copy(
          items: <TransferPairSuggestion>[
            ...current.items,
            for (final TransferPairSuggestion s in page.items)
              if (!seen.contains(suggestionKey(s))) s,
          ],
          keepCursor: false,
          nextCursor: page.nextCursor,
        ),
      );
    } on Object catch (error) {
      if (ref.mounted) {
        state = AsyncData<TransferSuggestionsState>(
          current._copy(loadMoreError: error),
        );
      }
    }
  }

  /// Dismisses [s] for good; it leaves the list at once.
  Future<void> dismiss(TransferPairSuggestion s) async {
    await ref
        .read(transferConversionActionsProvider)
        .dismiss(s.from.transactionId, s.to.transactionId);
    final TransferSuggestionsState? current = state.value;
    if (ref.mounted && current != null) {
      final String key = suggestionKey(s);
      state = AsyncData<TransferSuggestionsState>(
        current._copy(
          items: <TransferPairSuggestion>[
            for (final TransferPairSuggestion x in current.items)
              if (suggestionKey(x) != key) x,
          ],
        ),
      );
    }
  }

  /// Reloads from the first page.
  Future<void> refresh() async {
    ref.invalidateSelf();
    try {
      await future;
    } on Object {
      // Exposed through `state`.
    }
  }
}

/// The transactions one expense or income could be converted into a
/// transfer with (picked by hand), best first.
final FutureProviderFamily<List<TransferPairSuggestion>, String>
transferCounterpartsProvider = FutureProvider.autoDispose
    .family<List<TransferPairSuggestion>, String>((Ref ref, String id) {
      ref.watch(financeRevisionProvider);
      return ref.read(transactionsApiProvider).transferCounterparts(id);
    });

/// Convert, undo and dismiss. Convert and undo re-read every finance view
/// afterwards (transactions, transfers, balances, analytics).
final Provider<TransferConversionActions> transferConversionActionsProvider =
    Provider<TransferConversionActions>(TransferConversionActions.new);

/// See [transferConversionActionsProvider].
class TransferConversionActions {
  /// Creates the actions over [_ref].
  TransferConversionActions(this._ref);

  final Ref _ref;

  TransactionsApi get _api => _ref.read(transactionsApiProvider);

  /// The request body converting [s] (from = the expense, to = the income).
  static ConvertTransferInput inputFor(
    TransferPairSuggestion s, {
    required ConvertTransferInputOrigin origin,
  }) => ConvertTransferInput(
    fromTransactionId: s.from.transactionId,
    fromVersion: s.from.version,
    toTransactionId: s.to.transactionId,
    toVersion: s.to.version,
    origin: origin,
  );

  /// Converts the pair with an idempotency [key] (a retry with the same key
  /// replays the first result).
  Future<TransferConversionDto> convert(
    ConvertTransferInput input, {
    required String key,
  }) async {
    final FinanceRevision finance = _ref.read(financeRevisionProvider.notifier);
    final TransferConversionDto result = await _api.convertToTransfer(
      input,
      key: key,
    );
    finance.bump();
    return result;
  }

  /// Undoes the conversion that produced [transferId].
  Future<TransferConversionDto> undo(String transferId) async {
    final FinanceRevision finance = _ref.read(financeRevisionProvider.notifier);
    final TransferConversionDto result = await _api.undoConversion(transferId);
    finance.bump();
    return result;
  }

  /// Dismisses a suggested pair (no finance figure changes).
  Future<void> dismiss(String fromTransactionId, String toTransactionId) =>
      _api.dismissTransferPair(
        fromTransactionId: fromTransactionId,
        toTransactionId: toTransactionId,
      );
}

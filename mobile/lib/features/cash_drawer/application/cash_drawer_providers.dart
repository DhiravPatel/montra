import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart'
    show AsyncNotifierProviderFamily, FutureProviderFamily;
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/labels/application/paged_list.dart';

/// A counter bumped after Cash Drawer writes that do not change balances
/// (envelopes, moves, reminder, denominations). Cash Drawer providers watch
/// it together with [financeRevisionProvider], so every screen re-reads
/// the server's figures after a change instead of patching them.
final NotifierProvider<CashDrawerRevision, int> cashDrawerRevisionProvider =
    NotifierProvider<CashDrawerRevision, int>(CashDrawerRevision.new);

/// See [cashDrawerRevisionProvider].
class CashDrawerRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Cash Drawer data as changed.
  void bump() => state++;
}

void _watchCashData(Ref ref) {
  ref
    ..watch(currentUserIdProvider)
    ..watch(financeRevisionProvider)
    ..watch(cashDrawerRevisionProvider);
}

/// Refreshes Cash Drawer data after a write; [balances] also refreshes
/// every finance figure (accounts, transactions, Home).
void cashDrawerChanged(WidgetRef ref, {bool balances = false}) {
  if (balances) {
    ref.read(financeRevisionProvider.notifier).bump();
  } else {
    ref.read(cashDrawerRevisionProvider.notifier).bump();
  }
}

/// Every active cash account the user owns (the Home widget).
final FutureProvider<List<CashDrawerDto>> cashDrawersProvider =
    FutureProvider.autoDispose<List<CashDrawerDto>>((Ref ref) {
      _watchCashData(ref);
      return ref.read(cashDrawerApiProvider).drawers();
    });

/// One drawer by account ID.
final FutureProviderFamily<CashDrawerDto, String> cashDrawerProvider =
    FutureProvider.autoDispose.family<CashDrawerDto, String>((
      Ref ref,
      String accountId,
    ) {
      _watchCashData(ref);
      return ref.read(cashDrawerApiProvider).drawer(accountId);
    });

/// The envelope board of a drawer.
final FutureProviderFamily<CashEnvelopeBoardDto, String>
cashEnvelopeBoardProvider = FutureProvider.autoDispose
    .family<CashEnvelopeBoardDto, String>((Ref ref, String accountId) {
      _watchCashData(ref);
      return ref.read(cashDrawerApiProvider).board(accountId);
    });

/// The latest cash transactions of a drawer with their envelope.
final FutureProviderFamily<List<CashEnvelopeTransactionDto>, String>
cashEnvelopeTransactionsProvider = FutureProvider.autoDispose
    .family<List<CashEnvelopeTransactionDto>, String>((
      Ref ref,
      String accountId,
    ) {
      _watchCashData(ref);
      return ref.read(cashDrawerApiProvider).envelopeTransactions(accountId);
    });

/// Six months of unexplained cash of one drawer.
final FutureProviderFamily<CashLeakReport, String> cashLeakProvider =
    FutureProvider.autoDispose.family<CashLeakReport, String>((
      Ref ref,
      String accountId,
    ) {
      _watchCashData(ref);
      return ref.read(cashDrawerApiProvider).leak(accountId: accountId);
    });

/// The notes and coins of a currency (with the user's hidden and added
/// ones).
final FutureProviderFamily<CashDenominationSetDto, String>
cashDenominationsProvider = FutureProvider.autoDispose
    .family<CashDenominationSetDto, String>((Ref ref, String currency) {
      ref
        ..watch(currentUserIdProvider)
        ..watch(cashDrawerRevisionProvider);
      return ref.read(cashDrawerApiProvider).denominations(currency);
    });

/// One count by ID (`GET /cash-drawer/counts/{id}`): its lines, figures,
/// resolution and the transactions recorded for it.
final FutureProviderFamily<CashCountDto, String> cashCountProvider =
    FutureProvider.autoDispose.family<CashCountDto, String>((
      Ref ref,
      String countId,
    ) {
      _watchCashData(ref);
      return ref.read(cashDrawerApiProvider).getCount(countId);
    });

/// The count history of a drawer, newest first, page by page.
final AsyncNotifierProviderFamily<
  CashCountHistoryController,
  PagedList<CashCountDto>,
  String
>
cashCountHistoryProvider = AsyncNotifierProvider.autoDispose
    .family<CashCountHistoryController, PagedList<CashCountDto>, String>(
      CashCountHistoryController.new,
    );

/// See [cashCountHistoryProvider].
class CashCountHistoryController extends PagedListController<CashCountDto> {
  /// Creates the controller for [accountId].
  CashCountHistoryController(this.accountId);

  /// The cash account.
  final String accountId;

  @override
  Future<PagedList<CashCountDto>> build() {
    _watchCashData(ref);
    return firstPage();
  }

  @override
  Future<CursorPage<CashCountDto>> fetchPage(String? cursor) =>
      ref.read(cashDrawerApiProvider).counts(accountId, cursor: cursor);

  @override
  String keyOf(CashCountDto item) => item.id;
}

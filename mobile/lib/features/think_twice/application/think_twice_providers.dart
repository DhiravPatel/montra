import 'dart:typed_data';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart'
    show AsyncNotifierProviderFamily, FutureProviderFamily;
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/goals/application/goals_providers.dart';
import 'package:montra_mobile/features/labels/application/paged_list.dart';
import 'package:montra_mobile/features/think_twice/data/think_twice_api.dart';
import 'package:montra_mobile/features/think_twice/domain/think_twice_display.dart';

/// Bumped after every Think Twice write so lists, details, the decision
/// screen, stats and the dashboard widget are read again. Starts over for
/// each signed-in user.
final NotifierProvider<ThinkTwiceRevision, int> thinkTwiceRevisionProvider =
    NotifierProvider<ThinkTwiceRevision, int>(ThinkTwiceRevision.new);

/// See [thinkTwiceRevisionProvider].
class ThinkTwiceRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Think Twice data as stale.
  void bump() => state++;
}

/// The clock countdowns are measured against (overridden in tests).
final Provider<DateTime Function()> thinkTwiceClockProvider =
    Provider<DateTime Function()>((Ref ref) => DateTime.now);

/// One tab of the list, page by page ("Load more").
final AsyncNotifierProviderFamily<
  ThinkTwiceListController,
  PagedList<WishlistItem>,
  ThinkTwiceTab
>
thinkTwiceListProvider = AsyncNotifierProvider.autoDispose
    .family<ThinkTwiceListController, PagedList<WishlistItem>, ThinkTwiceTab>(
      ThinkTwiceListController.new,
    );

/// See [thinkTwiceListProvider].
class ThinkTwiceListController extends PagedListController<WishlistItem> {
  /// Creates the controller for [tab].
  ThinkTwiceListController(this.tab);

  /// The tab.
  final ThinkTwiceTab tab;

  @override
  Future<PagedList<WishlistItem>> build() {
    ref.watch(thinkTwiceRevisionProvider);
    return firstPage();
  }

  @override
  Future<CursorPage<WishlistItem>> fetchPage(String? cursor) =>
      ref.read(thinkTwiceApiProvider).list(tab: tab.wire, cursor: cursor);

  @override
  String keyOf(WishlistItem item) => item.id;
}

/// One item with its price history, and every change to it.
final AsyncNotifierProviderFamily<
  ThinkTwiceItemController,
  WishlistItemDetail,
  String
>
thinkTwiceItemProvider = AsyncNotifierProvider.autoDispose
    .family<ThinkTwiceItemController, WishlistItemDetail, String>(
      ThinkTwiceItemController.new,
    );

/// Loads an item and changes it. Every change sends the displayed
/// `version`, so a change made elsewhere answers `VERSION_CONFLICT`
/// instead of being overwritten (the caller reloads).
class ThinkTwiceItemController extends AsyncNotifier<WishlistItemDetail> {
  /// Creates the controller for [itemId].
  ThinkTwiceItemController(this.itemId);

  /// The item.
  final String itemId;

  ThinkTwiceApi get _api => ref.read(thinkTwiceApiProvider);

  int get _version => state.requireValue.version;

  @override
  Future<WishlistItemDetail> build() {
    ref.watch(thinkTwiceRevisionProvider);
    return _api.get(itemId);
  }

  /// Edits the fields in [patch] (a new price joins the price history).
  Future<WishlistItemDetail> edit(WishlistItemPatch patch) =>
      _apply(() => _api.update(itemId, patch));

  /// Records a new price ([price] is an exact decimal string).
  Future<WishlistItemDetail> updatePrice(String price) =>
      edit(WishlistItemPatch(version: _version, price: price));

  /// Removes the item: it counts nowhere (the history is kept).
  Future<WishlistItemDetail> remove() =>
      _apply(() => _api.remove(itemId, version: _version));

  /// Buys. While the wait is still running, [impulse] must be true (buy
  /// now anyway: the item is marked impulse).
  Future<WishlistItemDetail> buy({bool impulse = false}) => _apply(
    () => _api.buy(
      itemId,
      WishlistBuyInput(
        version: _version,
        confirmImpulse: impulse ? true : null,
      ),
    ),
  );

  /// Skips (the price now counts as Kept), planning it into [goalId] when
  /// set (a planned contribution only).
  Future<WishlistItemDetail> skip({String? goalId}) => _apply(
    () =>
        _api.skip(itemId, WishlistSkipInput(version: _version, goalId: goalId)),
    goals: goalId != null,
  );

  /// Plans a skipped item's kept amount into [goalId].
  Future<WishlistItemDetail> plan(String goalId) => _apply(
    () =>
        _api.plan(itemId, WishlistPlanInput(version: _version, goalId: goalId)),
    goals: true,
  );

  /// Reopens a skipped item (its amount leaves Kept; a still-planned goal
  /// contribution made from it is voided).
  Future<WishlistItemDetail> reopen() =>
      _apply(() => _api.reopen(itemId, version: _version), goals: true);

  /// A new wait of [hours] counted from now; [confirmShorter] when it ends
  /// before the rule's end.
  Future<WishlistItemDetail> wait(int hours, {bool confirmShorter = false}) =>
      _apply(
        () => _api.wait(
          itemId,
          WishlistWaitInput(
            version: _version,
            waitHours: hours,
            confirmShorterWait: confirmShorter ? true : null,
          ),
        ),
      );

  /// Answers the regret check.
  Future<WishlistItemDetail> review(
    WishlistReviewInputAnswer answer, {
    String? note,
  }) => _apply(
    () => _api.review(
      itemId,
      WishlistReviewInput(version: _version, answer: answer, note: note),
    ),
  );

  /// Links one of the user's expenses as the purchase.
  Future<WishlistItemDetail> link(String transactionId) => _apply(
    () => _api.link(
      itemId,
      WishlistLinkInput(version: _version, transactionId: transactionId),
    ),
    finance: true,
  );

  /// Unlinks the purchase (the transaction stays).
  Future<WishlistItemDetail> unlink() =>
      _apply(() => _api.unlink(itemId, version: _version), finance: true);

  /// Records the purchase as a new expense in [accountId] and links it,
  /// with an idempotency [key].
  Future<WishlistItemDetail> recordPurchase({
    required String accountId,
    required String key,
    String? localDate,
  }) => _apply(
    () => _api.recordPurchase(
      itemId,
      WishlistPurchaseInput(
        version: _version,
        accountId: accountId,
        localDate: localDate,
      ),
      key: key,
    ),
    finance: true,
  );

  /// Asks [buddyUserId] (a friend) for a yes/no opinion; with
  /// [shareDecision] they also see whether the item is still waiting,
  /// bought or skipped.
  Future<WishlistItemDetail> askBuddy(
    String buddyUserId, {
    required bool shareReason,
    bool shareDecision = false,
  }) => _apply(
    () => _api.askBuddy(
      itemId,
      WishlistBuddyAskInput(
        version: _version,
        buddyUserId: buddyUserId,
        shareReason: shareReason,
        shareDecision: shareDecision ? true : null,
      ),
    ),
  );

  /// Shares the decision with the buddy (still waiting, bought or skipped,
  /// nothing else), or stops sharing it.
  Future<WishlistItemDetail> shareDecision({required bool share}) => _apply(
    () => _api.shareDecision(
      itemId,
      WishlistShareDecisionInput(version: _version, shareDecision: share),
    ),
  );

  /// Withdraws the buddy question.
  Future<WishlistItemDetail> withdrawBuddy() =>
      _apply(() => _api.withdrawBuddy(itemId, version: _version));

  /// Reads the item again (after a version conflict).
  Future<void> reload() async {
    ref.invalidateSelf();
    try {
      await future;
    } on Object {
      // Shown by the screen state.
    }
  }

  Future<WishlistItemDetail> _apply(
    Future<WishlistItemDetail> Function() request, {
    bool finance = false,
    bool goals = false,
  }) async {
    final ThinkTwiceRevision revision = ref.read(
      thinkTwiceRevisionProvider.notifier,
    );
    final FinanceRevision financeRevision = ref.read(
      financeRevisionProvider.notifier,
    );
    final GoalsRevision goalsRevision = ref.read(
      goalsRevisionProvider.notifier,
    );
    final WishlistItemDetail updated = await request();
    if (ref.mounted) {
      state = AsyncData<WishlistItemDetail>(updated);
    }
    revision.bump();
    if (finance) {
      financeRevision.bump();
    }
    if (goals) {
      goalsRevision.bump();
    }
    return updated;
  }
}

/// The decision screen of an item. Budget and bill figures depend on
/// finance data too, so finance writes re-read it.
final FutureProviderFamily<WishlistDecision, String>
thinkTwiceDecisionProvider = FutureProvider.autoDispose
    .family<WishlistDecision, String>((Ref ref, String itemId) {
      ref
        ..watch(thinkTwiceRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(thinkTwiceApiProvider).decision(itemId);
    });

/// Expenses that look like a bought item's purchase.
final FutureProviderFamily<List<WishlistPurchaseMatch>, String>
purchaseMatchesProvider = FutureProvider.autoDispose
    .family<List<WishlistPurchaseMatch>, String>((Ref ref, String itemId) {
      ref
        ..watch(thinkTwiceRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(thinkTwiceApiProvider).purchaseMatches(itemId);
    });

/// The wait-preview question: a price (exact decimal) in a currency, with
/// an optional category.
typedef WaitPreviewQuery = ({
  String price,
  String currency,
  String? categoryId,
});

/// The wait the rules give a price, before adding it.
final FutureProviderFamily<WishlistWaitPreview, WaitPreviewQuery>
waitPreviewProvider = FutureProvider.autoDispose
    .family<WishlistWaitPreview, WaitPreviewQuery>((
      Ref ref,
      WaitPreviewQuery q,
    ) {
      ref.watch(thinkTwiceRevisionProvider);
      return ref
          .read(thinkTwiceApiProvider)
          .waitPreview(
            price: q.price,
            currency: q.currency,
            categoryId: q.categoryId,
          );
    });

/// Kept, decisions and regret by category.
final FutureProvider<WishlistStats> thinkTwiceStatsProvider =
    FutureProvider.autoDispose<WishlistStats>((Ref ref) {
      ref.watch(thinkTwiceRevisionProvider);
      return ref.read(thinkTwiceApiProvider).stats();
    });

/// The dashboard widget: ready to decide and kept this month.
final FutureProvider<WishlistSummary> thinkTwiceSummaryProvider =
    FutureProvider.autoDispose<WishlistSummary>((Ref ref) {
      ref.watch(thinkTwiceRevisionProvider);
      return ref.read(thinkTwiceApiProvider).summary();
    });

/// The cooling-off rules, and their changes.
final AsyncNotifierProvider<ThinkTwiceSettingsController, WishlistSettings>
thinkTwiceSettingsProvider =
    AsyncNotifierProvider.autoDispose<
      ThinkTwiceSettingsController,
      WishlistSettings
    >(ThinkTwiceSettingsController.new);

/// See [thinkTwiceSettingsProvider].
class ThinkTwiceSettingsController extends AsyncNotifier<WishlistSettings> {
  ThinkTwiceApi get _api => ref.read(thinkTwiceApiProvider);

  @override
  Future<WishlistSettings> build() {
    ref.watch(currentUserIdProvider);
    return _api.settings();
  }

  /// Replaces the tiers and the regret-check delay.
  Future<WishlistSettings> save(WishlistSettingsInput input) =>
      _apply(() => _api.updateSettings(input));

  /// Sets [categoryId]'s minimum wait ([source] `regret_suggestion` when
  /// the person tapped "Make waits longer").
  Future<WishlistSettings> setCategoryWait(
    String categoryId,
    int hours, {
    WishlistCategoryWaitInputSource source =
        WishlistCategoryWaitInputSource.manual,
  }) => _apply(
    () => _api.setCategoryWait(
      categoryId,
      WishlistCategoryWaitInput(minWaitHours: hours, source: source),
    ),
  );

  /// Removes [categoryId]'s minimum wait.
  Future<WishlistSettings> deleteCategoryWait(String categoryId) =>
      _apply(() => _api.deleteCategoryWait(categoryId));

  Future<WishlistSettings> _apply(
    Future<WishlistSettings> Function() request,
  ) async {
    final ThinkTwiceRevision revision = ref.read(
      thinkTwiceRevisionProvider.notifier,
    );
    final WishlistSettings updated = await request();
    if (ref.mounted) {
      state = AsyncData<WishlistSettings>(updated);
    }
    revision.bump();
    return updated;
  }
}

/// Applies "Make waits longer for {category}" from the stats screen (only
/// when tapped): a category minimum with source `regret_suggestion`.
final Provider<Future<WishlistSettings> Function(String, int)>
makeWaitsLongerProvider =
    Provider<Future<WishlistSettings> Function(String, int)>(
      (Ref ref) => (String categoryId, int hours) async {
        final ThinkTwiceRevision revision = ref.read(
          thinkTwiceRevisionProvider.notifier,
        );
        final WishlistSettings s = await ref
            .read(thinkTwiceApiProvider)
            .setCategoryWait(
              categoryId,
              WishlistCategoryWaitInput(
                minWaitHours: hours,
                source: WishlistCategoryWaitInputSource.regretSuggestion,
              ),
            );
        revision.bump();
        return s;
      },
    );

/// Opinions friends asked the user for.
final FutureProvider<List<WishlistBuddyRequest>> buddyRequestsProvider =
    FutureProvider.autoDispose<List<WishlistBuddyRequest>>((Ref ref) {
      ref.watch(thinkTwiceRevisionProvider);
      return ref.read(thinkTwiceApiProvider).buddyRequests();
    });

/// One opinion request addressed to the user, and its answer.
final AsyncNotifierProviderFamily<
  BuddyRequestController,
  WishlistBuddyRequest,
  String
>
buddyRequestProvider = AsyncNotifierProvider.autoDispose
    .family<BuddyRequestController, WishlistBuddyRequest, String>(
      BuddyRequestController.new,
    );

/// See [buddyRequestProvider].
class BuddyRequestController extends AsyncNotifier<WishlistBuddyRequest> {
  /// Creates the controller for [requestId].
  BuddyRequestController(this.requestId);

  /// The request.
  final String requestId;

  @override
  Future<WishlistBuddyRequest> build() {
    ref.watch(thinkTwiceRevisionProvider);
    return ref.read(thinkTwiceApiProvider).buddyRequest(requestId);
  }

  /// Answers 👍 (`yes`) or 👎 (`no`) with an optional [comment].
  Future<WishlistBuddyRequest> answer(
    WishlistBuddyAnswerInputAnswer answer, {
    String? comment,
  }) async {
    final ThinkTwiceRevision revision = ref.read(
      thinkTwiceRevisionProvider.notifier,
    );
    final WishlistBuddyRequest updated = await ref
        .read(thinkTwiceApiProvider)
        .answerBuddy(
          requestId,
          WishlistBuddyAnswerInput(
            version: state.requireValue.version,
            answer: answer,
            comment: comment,
          ),
        );
    if (ref.mounted) {
      state = AsyncData<WishlistBuddyRequest>(updated);
    }
    revision.bump();
    return updated;
  }
}

/// An item's photo (the 1024 px preview, or the original until it is
/// rendered), fetched through a short-lived signed link that is never
/// stored. Invalidating it asks for a new link.
final FutureProviderFamily<Uint8List, String> wishlistPhotoProvider =
    FutureProvider.autoDispose.family<Uint8List, String>((
      Ref ref,
      String fileId,
    ) async {
      final FileDownloader downloader = ref.read(fileDownloaderProvider);
      final DownloadedFile file = await downloader.fetch(
        await downloader.access(fileId, variant: FileVariant.preview),
      );
      if (!file.isImage || file.bytes.isEmpty) {
        throw const FormatException('not an image');
      }
      return file.bytes;
    });

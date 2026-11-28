import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show FutureProviderFamily;
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/labels/application/paged_list.dart';
import 'package:montra_mobile/features/weekly_review/data/weekly_review_api.dart';

/// Bumped after every Weekly Review write (skip, finish, note, settings)
/// so the review, the Home cards and the past reviews are read again.
/// Starts over for each user.
final NotifierProvider<WeeklyReviewRevision, int> weeklyReviewRevisionProvider =
    NotifierProvider<WeeklyReviewRevision, int>(WeeklyReviewRevision.new);

/// See [weeklyReviewRevisionProvider].
class WeeklyReviewRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Weekly Review data as stale.
  void bump() => state++;
}

/// This week's review (`GET /weekly-review`). Every task is computed from
/// the person's records, so any finance write refreshes it too.
final FutureProvider<WeeklyReview> weeklyReviewProvider =
    FutureProvider.autoDispose<WeeklyReview>((Ref ref) {
      ref
        ..watch(weeklyReviewRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(weeklyReviewApiProvider).current();
    });

/// This week's open task count and the streak (the Home cards).
final FutureProvider<WeeklyReviewSummary> weeklyReviewSummaryProvider =
    FutureProvider.autoDispose<WeeklyReviewSummary>((Ref ref) {
      ref
        ..watch(weeklyReviewRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(weeklyReviewApiProvider).summary();
    });

/// One finished review with that week's numbers.
final FutureProviderFamily<WeeklyReviewRecord, String>
weeklyReviewRecordProvider = FutureProvider.autoDispose
    .family<WeeklyReviewRecord, String>((Ref ref, String id) {
      ref.watch(weeklyReviewRevisionProvider);
      return ref.read(weeklyReviewApiProvider).record(id);
    });

/// The reminder settings.
final FutureProvider<WeeklyReviewSettings> weeklyReviewSettingsProvider =
    FutureProvider.autoDispose<WeeklyReviewSettings>((Ref ref) {
      ref.watch(weeklyReviewRevisionProvider);
      return ref.read(weeklyReviewApiProvider).settings();
    });

/// Past reviews, newest week first, page by page ("Load more").
final AsyncNotifierProvider<
  ReviewHistoryController,
  PagedList<WeeklyReviewListItem>
>
weeklyReviewHistoryProvider =
    AsyncNotifierProvider.autoDispose<
      ReviewHistoryController,
      PagedList<WeeklyReviewListItem>
    >(ReviewHistoryController.new);

/// See [weeklyReviewHistoryProvider].
class ReviewHistoryController
    extends PagedListController<WeeklyReviewListItem> {
  @override
  Future<PagedList<WeeklyReviewListItem>> build() async {
    ref.watch(weeklyReviewRevisionProvider);
    return firstPage();
  }

  @override
  Future<CursorPage<WeeklyReviewListItem>> fetchPage(String? cursor) =>
      ref.read(weeklyReviewApiProvider).history(cursor: cursor);

  @override
  String keyOf(WeeklyReviewListItem item) => item.id;
}

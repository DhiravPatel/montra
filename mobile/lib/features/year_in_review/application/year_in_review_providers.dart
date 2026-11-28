import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/year_in_review/data/year_in_review_api.dart';

/// Bumped after a settings change so the overview (and the dashboard card)
/// is read again. Starts over for each signed-in user.
final NotifierProvider<YearInReviewRevision, int> yearInReviewRevisionProvider =
    NotifierProvider<YearInReviewRevision, int>(YearInReviewRevision.new);

/// See [yearInReviewRevisionProvider].
class YearInReviewRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Year in Review data as stale.
  void bump() => state++;
}

/// The recap periods, the featured one, the dashboard card flag and the
/// settings. Finance writes can open a first period, so they re-read it.
final FutureProvider<YearReviewOverview> yearReviewOverviewProvider =
    FutureProvider.autoDispose<YearReviewOverview>((Ref ref) {
      ref
        ..watch(yearInReviewRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(yearInReviewApiProvider).overview();
    });

/// One period's recap (by its key: `2025`, `FY2025` or `2025-10`),
/// computed now from the person's records.
final FutureProviderFamily<YearReviewRecap, String> yearReviewRecapProvider =
    FutureProvider.autoDispose.family<YearReviewRecap, String>((
      Ref ref,
      String period,
    ) {
      ref
        ..watch(yearInReviewRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(yearInReviewApiProvider).recap(period);
    });

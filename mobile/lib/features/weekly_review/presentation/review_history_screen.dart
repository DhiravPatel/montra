import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/labels/application/paged_list.dart';
import 'package:montra_mobile/features/labels/presentation/load_more_footer.dart';
import 'package:montra_mobile/features/weekly_review/application/weekly_review_providers.dart';

/// Past reviews, newest week first, page by page.
class ReviewHistoryScreen extends ConsumerWidget {
  /// Creates the screen.
  const ReviewHistoryScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<PagedList<WeeklyReviewListItem>> history = ref.watch(
      weeklyReviewHistoryProvider,
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.wrHistoryTitle)),
      body: AsyncValueView<PagedList<WeeklyReviewListItem>>(
        value: history,
        onRetry: () => ref.invalidate(weeklyReviewHistoryProvider),
        isEmpty: (PagedList<WeeklyReviewListItem> l) => l.items.isEmpty,
        empty: MessageStateView(
          icon: Icons.history,
          title: l10n.wrHistoryEmptyTitle,
          body: l10n.wrHistoryEmptyBody,
        ),
        data: (PagedList<WeeklyReviewListItem> list) => ListView(
          padding: const EdgeInsets.only(bottom: Insets.xl),
          children: <Widget>[
            for (final WeeklyReviewListItem item in list.items)
              ReviewHistoryTile(item: item),
            LoadMoreFooter(
              list: list,
              onLoadMore: () =>
                  ref.read(weeklyReviewHistoryProvider.notifier).loadMore(),
            ),
          ],
        ),
      ),
    );
  }
}

/// One finished review in the list.
class ReviewHistoryTile extends StatelessWidget {
  /// Creates the tile.
  const ReviewHistoryTile({required this.item, super.key});

  /// The review.
  final WeeklyReviewListItem item;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return ListTile(
      key: ValueKey<String>('review-history-${item.id}'),
      leading: const Icon(Icons.event_available_outlined),
      title: Text(
        l10n.wrWeekOf(
          LocalDates.displayRange(item.weekStart, item.weekEnd, locale: locale),
        ),
      ),
      subtitle: Wrap(
        spacing: Insets.sm,
        runSpacing: Insets.xs,
        children: <Widget>[
          Text(
            l10n.wrHistoryFinishedOn(
              LocalDates.displayDay(item.finishedAt.toLocal(), locale: locale),
            ),
          ),
          StatusLabel(text: l10n.wrHistoryTasks(item.taskCount)),
          if (item.openTasks > 0)
            StatusLabel(text: l10n.wrHistoryOpen(item.openTasks)),
          if (item.hasNote)
            StatusLabel(text: l10n.wrHistoryHasNote, icon: Icons.notes),
        ],
      ),
      trailing: const Icon(Icons.chevron_right),
      onTap: () => context.push(AppRoutes.weeklyReviewRecord(item.id)),
    );
  }
}

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/weekly_review/application/weekly_review_providers.dart';
import 'package:montra_mobile/features/weekly_review/domain/weekly_review_display.dart';

/// The Home widget `weekly_review`: this week's open task count and the
/// weeks finished in a row, with its own loading and error states. Opens
/// the review. Counts only, no amounts.
class WeeklyReviewDashboardCard extends ConsumerWidget {
  /// Creates the card; [title] is the widget's name.
  const WeeklyReviewDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<WeeklyReviewSummary> v = ref.watch(
      weeklyReviewSummaryProvider,
    );
    final WeeklyReviewSummary? data = v.value;
    final List<Widget> children;
    if (data == null) {
      children = <Widget>[
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: v.hasError && !v.isLoading
              ? _ErrorBody(
                  error: v.error!,
                  onRetry: () => ref.invalidate(weeklyReviewSummaryProvider),
                )
              : Semantics(
                  label: l10n.loadingLabel,
                  child: const LinearProgressIndicator(),
                ),
        ),
      ];
    } else {
      children = <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: Insets.md,
            vertical: Insets.xs,
          ),
          child: Text(
            data.openTasks > 0
                ? l10n.wrOpenTasks(data.openTasks)
                : l10n.wrCardNothing,
            style: Theme.of(context).textTheme.titleMedium,
          ),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(l10n.wrStreakWeeks(data.streak.weeks)),
        ),
        if (data.status == WeeklyReviewSummaryStatus.finished)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: StatusLabel(
              text: l10n.wrFinishedBadge,
              tone: StatusTone.positive,
              icon: Icons.check_circle_outline,
            ),
          ),
      ];
    }
    return SectionCard(
      title: title,
      trailing: TextButton(
        onPressed: () => context.push(AppRoutes.weeklyReview),
        child: Text(l10n.wrCardOpen),
      ),
      children: children,
    );
  }
}

/// The Home card shown while this week's review has open tasks (nothing
/// otherwise): the count and a way in.
class WeeklyReviewHomeCard extends ConsumerWidget {
  /// Creates the card.
  const WeeklyReviewHomeCard({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final WeeklyReviewSummary? data = ref
        .watch(weeklyReviewSummaryProvider)
        .value;
    if (data == null ||
        data.openTasks == 0 ||
        data.status == WeeklyReviewSummaryStatus.finished) {
      return const SizedBox.shrink();
    }
    return Card(
      key: const ValueKey<String>('weekly-review-home-card'),
      child: ListTile(
        leading: const Icon(Icons.fact_check_outlined),
        title: Text(l10n.wrHomeCardTitle),
        subtitle: Text(l10n.wrOpenTasks(data.openTasks)),
        trailing: const Icon(Icons.chevron_right),
        onTap: () => context.push(AppRoutes.weeklyReview),
      ),
    );
  }
}

class _ErrorBody extends StatelessWidget {
  const _ErrorBody({required this.error, required this.onRetry});

  final Object error;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final bool denied =
        error is ApiException && (error as ApiException).isPermissionDenied;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        if (denied) ...<Widget>[
          Text(
            l10n.errorPermissionTitle,
            style: Theme.of(context).textTheme.titleSmall,
          ),
          Text(l10n.errorPermissionBody),
        ] else
          Text(weeklyReviewErrorText(l10n, error)),
        TextButton(onPressed: onRetry, child: Text(l10n.actionRetry)),
      ],
    );
  }
}

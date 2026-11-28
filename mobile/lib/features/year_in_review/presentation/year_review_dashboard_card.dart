import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/year_in_review/application/year_in_review_providers.dart';
import 'package:montra_mobile/features/year_in_review/domain/year_in_review_display.dart';

/// The Home card for Year in Review: drawn only when the overview says
/// `dashboard_card` (1 December to 31 January, or all year when pinned)
/// and there is a featured recap, linking to it. It is a standalone card,
/// not a dashboard widget: while the overview loads or fails it takes no
/// space (the Year in Review screen has the full states).
class YearReviewDashboardCard extends ConsumerWidget {
  /// Creates the card; [padding] surrounds it only when it is drawn.
  const YearReviewDashboardCard({
    this.padding = const EdgeInsets.only(bottom: Insets.md),
    super.key,
  });

  /// Space around the card when it is drawn.
  final EdgeInsetsGeometry padding;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final YearReviewOverview? o = ref.watch(yearReviewOverviewProvider).value;
    final YearReviewPeriod? featured = o?.featured;
    if (o == null || !o.dashboardCard || featured == null) {
      return const SizedBox.shrink();
    }
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String period = yearReviewPeriodLabel(
      l10n,
      featured,
      Localizations.localeOf(context).toString(),
    );
    return Padding(
      padding: padding,
      child: Card(
        child: Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Semantics(
                header: true,
                child: Text(
                  l10n.yirCardTitle,
                  style: theme.textTheme.titleMedium,
                ),
              ),
              const SizedBox(height: Insets.xs),
              Text(
                featured.complete
                    ? l10n.yirCardBody(period)
                    : l10n.yirCardBodySoFar(period),
              ),
              const SizedBox(height: Insets.sm),
              OutlinedButton.icon(
                onPressed: () =>
                    context.push(AppRoutes.yearInReviewRecap(featured.key)),
                icon: const Icon(Icons.auto_stories_outlined),
                label: Text(
                  l10n.yirOpenRecap,
                  semanticsLabel: l10n.yirOpenPeriod(period),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

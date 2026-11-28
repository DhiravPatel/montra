import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/think_twice/application/think_twice_providers.dart';
import 'package:montra_mobile/features/think_twice/presentation/think_twice_widgets.dart';

/// The Home widget `think_twice`: items ready to decide, items still
/// waiting (with the next decision) and money kept this month per
/// currency (never added across currencies). Has its own loading, empty
/// and error states.
class ThinkTwiceDashboardCard extends ConsumerWidget {
  /// Creates the card; [title] is the widget's name.
  const ThinkTwiceDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<WishlistSummary> summary = ref.watch(
      thinkTwiceSummaryProvider,
    );
    final WishlistSummary? s = summary.value;
    final Widget body;
    if (s == null) {
      body = summary.hasError && !summary.isLoading
          ? Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(describeError(l10n, summary.error!)),
                  TextButton(
                    onPressed: () => ref.invalidate(thinkTwiceSummaryProvider),
                    child: Text(l10n.actionRetry),
                  ),
                ],
              ),
            )
          : Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Semantics(
                label: l10n.loadingLabel,
                child: const LinearProgressIndicator(),
              ),
            );
    } else if (s.readyToDecide == 0 &&
        s.waiting == 0 &&
        s.possiblePurchases == 0 &&
        s.keptThisMonth.isEmpty) {
      body = Padding(
        padding: const EdgeInsets.fromLTRB(
          Insets.md,
          Insets.xs,
          Insets.md,
          Insets.md,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.ttWidgetEmpty),
            const SizedBox(height: Insets.sm),
            OutlinedButton.icon(
              onPressed: () => context.push(AppRoutes.thinkTwiceNew),
              icon: const Icon(Icons.add),
              label: Text(l10n.ttAdd),
            ),
          ],
        ),
      );
    } else {
      final String locale = Localizations.localeOf(context).toString();
      final DateTime? next = s.nextDecisionAt;
      body = Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          ListTile(
            leading: const ExcludeSemantics(
              child: Icon(Icons.how_to_vote_outlined),
            ),
            title: Text(l10n.ttWidgetReady(s.readyToDecide)),
            onTap: s.readyToDecide == 0
                ? null
                : () => context.push(AppRoutes.thinkTwiceTab('decide')),
          ),
          ListTile(
            leading: const ExcludeSemantics(
              child: Icon(Icons.hourglass_top_outlined),
            ),
            title: Text(l10n.ttWidgetWaiting(s.waiting)),
            subtitle: next == null
                ? null
                : Text(l10n.ttWidgetNext(decideAtText(next, locale))),
            onTap: s.waiting == 0
                ? null
                : () => context.push(AppRoutes.thinkTwiceTab('waiting')),
          ),
          if (s.possiblePurchases > 0)
            ListTile(
              leading: const ExcludeSemantics(child: Icon(Icons.manage_search)),
              title: Text(l10n.ttWidgetPossiblePurchases(s.possiblePurchases)),
              trailing: const ExcludeSemantics(
                child: Icon(Icons.chevron_right),
              ),
              onTap: () => context.push(AppRoutes.thinkTwiceTab('bought')),
            ),
          if (s.keptThisMonth.isEmpty)
            Padding(
              padding: const EdgeInsets.fromLTRB(
                Insets.md,
                0,
                Insets.md,
                Insets.sm,
              ),
              child: Text(l10n.ttWidgetKeptNone),
            )
          else
            for (final Money m in s.keptThisMonth)
              DetailRow(label: l10n.ttWidgetKept, child: MoneyText(m)),
        ],
      );
    }
    return SectionCard(
      title: title,
      trailing: TextButton(
        onPressed: () => context.push(AppRoutes.thinkTwice),
        child: Text(l10n.actionSeeAll, semanticsLabel: l10n.ttWidgetOpen),
      ),
      children: <Widget>[body],
    );
  }
}

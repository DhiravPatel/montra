import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/think_twice/application/think_twice_providers.dart';
import 'package:montra_mobile/features/think_twice/domain/think_twice_display.dart';

/// Think Twice stats: money kept per currency (this month, this year, all
/// time; never added across currencies), decisions, average wait, the
/// share of items whose price dropped, and regret by category with the
/// "Make waits longer" suggestion (applied only when tapped).
class ThinkTwiceStatsScreen extends ConsumerWidget {
  /// Creates the screen.
  const ThinkTwiceStatsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<WishlistStats> stats = ref.watch(thinkTwiceStatsProvider);
    Future<void> refresh() async {
      ref.invalidate(thinkTwiceStatsProvider);
      try {
        await ref.read(thinkTwiceStatsProvider.future);
      } on Object {
        // Shown by the screen state.
      }
    }

    return Scaffold(
      appBar: AppBar(title: Text(l10n.ttStatsTitle)),
      body: AsyncValueView<WishlistStats>(
        value: stats,
        onRetry: refresh,
        data: (WishlistStats s) => RefreshIndicator(
          onRefresh: refresh,
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.only(bottom: Insets.xl),
            children: <Widget>[
              _Kept(stats: s),
              _Decisions(stats: s),
              _Regret(stats: s),
            ],
          ),
        ),
      ),
    );
  }
}

class _Kept extends StatelessWidget {
  const _Kept({required this.stats});

  final WishlistStats stats;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    return ContentFrame(
      child: SectionCard(
        title: l10n.ttKeptTitle,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              // Localized by code; the server's English note is the fallback.
              stats.keptNoteCode ==
                      WishlistStatsKeptNoteCode.keptIsNotIncomeOrSavings
                  ? l10n.ttKeptNote
                  : stats.keptNote,
              style: theme.textTheme.bodyMedium,
            ),
          ),
          if (stats.kept.isEmpty)
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Text(
                l10n.ttKeptEmpty,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          for (final WishlistKept k in stats.kept) ...<Widget>[
            Padding(
              padding: const EdgeInsets.fromLTRB(
                Insets.md,
                Insets.md,
                Insets.md,
                0,
              ),
              child: Semantics(
                header: true,
                child: Text(
                  l10n.ttKeptCurrency(k.currency, l10n.ttKeptItems(k.items)),
                  style: theme.textTheme.titleSmall,
                ),
              ),
            ),
            DetailRow(
              label: l10n.ttKeptThisMonth,
              child: MoneyText(k.thisMonth),
            ),
            DetailRow(label: l10n.ttKeptThisYear, child: MoneyText(k.thisYear)),
            DetailRow(label: l10n.ttKeptAllTime, child: MoneyText(k.allTime)),
          ],
        ],
      ),
    );
  }
}

class _Decisions extends StatelessWidget {
  const _Decisions({required this.stats});

  final WishlistStats stats;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final int? avg = stats.averageWaitHours;
    return ContentFrame(
      child: SectionCard(
        title: l10n.ttDecisionsTitle,
        children: <Widget>[
          DetailRow(label: l10n.ttStatWaiting, value: '${stats.waiting}'),
          DetailRow(label: l10n.ttStatReady, value: '${stats.readyToDecide}'),
          DetailRow(label: l10n.ttStatBought, value: '${stats.bought}'),
          DetailRow(label: l10n.ttStatSkipped, value: '${stats.skipped}'),
          DetailRow(label: l10n.ttStatImpulse, value: '${stats.impulse}'),
          DetailRow(
            label: l10n.ttStatAverageWait,
            value: avg == null ? l10n.ttStatNone : waitText(l10n, avg),
          ),
          DetailRow(
            label: l10n.ttStatPriceDropped,
            value: stats.decided == 0
                ? l10n.ttStatNone
                : l10n.ttStatPriceDroppedValue(
                    percentOfBp(stats.priceDroppedBp),
                    stats.priceDropped,
                    stats.decided,
                  ),
          ),
        ],
      ),
    );
  }
}

class _Regret extends ConsumerWidget {
  const _Regret({required this.stats});

  final WishlistStats stats;

  Future<void> _makeLonger(
    BuildContext context,
    WidgetRef ref,
    WishlistCategoryRegret c,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final String? id = c.categoryId;
    final int? hours = c.suggestedMinWaitHours;
    final String name = c.categoryName ?? l10n.ttRegretNoCategory;
    if (id == null || hours == null) {
      return;
    }
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.ttMakeWaitsLonger(name),
      body: l10n.ttMakeWaitsLongerBody(name, waitText(l10n, hours)),
      confirmLabel: l10n.ttMakeWaitsLongerConfirm,
    );
    if (!ok || !context.mounted) {
      return;
    }
    try {
      await ref.read(makeWaitsLongerProvider)(id, hours);
      if (context.mounted) {
        showSnack(context, l10n.ttMakeWaitsLongerDone);
      }
    } on ApiException catch (error) {
      if (context.mounted) {
        showSnack(context, thinkTwiceError(l10n, error));
      }
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    return ContentFrame(
      child: SectionCard(
        title: l10n.ttRegretTitle,
        children: <Widget>[
          if (stats.categories.isEmpty)
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Text(
                l10n.ttRegretEmpty,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          for (final WishlistCategoryRegret c in stats.categories)
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    c.categoryName ?? l10n.ttRegretNoCategory,
                    style: theme.textTheme.titleSmall,
                  ),
                  Text(
                    l10n.ttRegretRow(
                      percentOfBp(c.regretRateBp),
                      c.regret,
                      c.reviews,
                    ),
                  ),
                  Text(
                    l10n.ttRegretBreakdown(c.worthIt, c.meh, c.regret),
                    style: theme.textTheme.bodySmall,
                  ),
                  if (c.currentMinWaitHours case final int current)
                    Text(
                      l10n.ttRegretCurrentMin(waitText(l10n, current)),
                      style: theme.textTheme.bodySmall,
                    ),
                  if (c.suggestedMinWaitHours != null &&
                      c.categoryId != null) ...<Widget>[
                    const SizedBox(height: Insets.xs),
                    Text(
                      l10n.ttSuggestionWhy,
                      style: theme.textTheme.bodySmall,
                    ),
                    OutlinedButton.icon(
                      onPressed: () => _makeLonger(context, ref, c),
                      icon: const Icon(Icons.more_time),
                      label: Text(
                        l10n.ttMakeWaitsLonger(
                          c.categoryName ?? l10n.ttRegretNoCategory,
                        ),
                      ),
                    ),
                  ],
                ],
              ),
            ),
        ],
      ),
    );
  }
}

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/tax_saver/application/tax_saver_providers.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_display.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_saver_widgets.dart';

/// One category of a financial year: its bar and calculation, and its
/// entries with their proofs. Entries can be added unless the year is
/// locked.
class TaxCategoryScreen extends ConsumerWidget {
  /// Creates the screen.
  const TaxCategoryScreen({
    required this.year,
    required this.category,
    super.key,
  });

  /// The financial year's start year.
  final int year;

  /// The category's wire value.
  final String category;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    if (!taxCategories.contains(category)) {
      // An address with a category the contract does not have.
      return Scaffold(
        appBar: AppBar(title: Text(l10n.taxTitle)),
        body: MessageStateView(
          icon: Icons.search_off_outlined,
          title: l10n.taxNotFoundTitle,
          body: l10n.taxNotFoundBody,
          action: OutlinedButton.icon(
            onPressed: () => context.go(AppRoutes.taxSaver),
            icon: const Icon(Icons.arrow_back),
            label: Text(l10n.taxBackToOverview),
          ),
        ),
      );
    }
    final TaxEntriesQuery query = (year: year, category: category);
    final AsyncValue<TaxEntryList> entries = ref.watch(
      taxEntriesProvider(query),
    );
    final TaxYearOverview? overview = ref.watch(taxYearProvider(year)).value;
    final TaxCategoryRow? row = overview?.categories
        .where((TaxCategoryRow r) => r.category.json == category)
        .firstOrNull;
    final bool locked = entries.value?.locked ?? overview?.locked ?? false;
    Future<void> refresh() async {
      ref
        ..invalidate(taxEntriesProvider(query))
        ..invalidate(taxYearProvider(year));
      try {
        await ref.read(taxEntriesProvider(query).future);
      } on Object {
        // Shown by the list state.
      }
    }

    return Scaffold(
      appBar: AppBar(title: Text(taxCategoryLabel(l10n, category))),
      floatingActionButton: locked
          ? null
          : FloatingActionButton.extended(
              heroTag: null,
              onPressed: () => context.push(
                AppRoutes.taxSaverEntryNew(year, category: category),
              ),
              icon: const Icon(Icons.add),
              label: Text(l10n.taxAddEntry),
            ),
      body: RefreshIndicator(
        onRefresh: refresh,
        child: TaxAsyncView<TaxEntryList>(
          value: entries,
          onRetry: refresh,
          loadingLabel: l10n.taxLoading,
          data: (TaxEntryList list) => ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.only(bottom: 96),
            children: <Widget>[
              TaxLimitsHeader(limits: list.limits),
              if (list.locked) const TaxLockedNotice(),
              if (row != null)
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
                  child: TaxCategoryCard(row: row),
                ),
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  Insets.md,
                  Insets.md,
                  Insets.md,
                  Insets.xs,
                ),
                child: SectionHeading(l10n.taxEntriesTitle),
              ),
              if (list.entries.isEmpty)
                MessageStateView(
                  icon: taxCategoryIcon(category),
                  title: l10n.taxNoEntriesTitle,
                  body: list.locked
                      ? l10n.taxNoEntriesLockedBody
                      : l10n.taxNoEntriesBody,
                )
              else
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
                  child: SectionCard(
                    children: <Widget>[
                      for (final TaxEntry e in list.entries)
                        TaxEntryTile(
                          entry: e,
                          onTap: () =>
                              context.push(AppRoutes.taxSaverEntry(e.id)),
                        ),
                    ],
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// One entry in a list: description, date, amount, where it came from and
/// how many proofs it has.
class TaxEntryTile extends StatelessWidget {
  /// Creates the tile.
  const TaxEntryTile({required this.entry, this.onTap, super.key});

  /// The entry.
  final TaxEntry entry;

  /// Opens the entry.
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final TaxEntry e = entry;
    return ListTile(
      onTap: onTap,
      title: Text(e.description),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            <String>[
              LocalDates.display(e.date, locale: locale),
              if (e.source == TaxEntrySource.transaction)
                l10n.taxFromTransaction
              else
                l10n.taxByHand,
              l10n.taxProofCount(e.proofs.length),
            ].join(' · '),
          ),
          if (e.removed)
            Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: StatusLabel(
                text: l10n.taxRemovedBadge,
                icon: Icons.history,
              ),
            ),
        ],
      ),
      trailing: ConstrainedBox(
        constraints: BoxConstraints(
          maxWidth: MediaQuery.sizeOf(context).width * 0.4,
        ),
        child: MoneyText(
          e.amount,
          style: Theme.of(context).textTheme.titleMedium,
          textAlign: TextAlign.end,
        ),
      ),
    );
  }
}

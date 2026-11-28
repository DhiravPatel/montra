import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/tax_saver/application/tax_saver_providers.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_codes.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_display.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_saver_widgets.dart';

/// The most categories the card lists.
const int _maxRows = 4;

/// The Home widget `tax_saver` (`GET /tax-saver/summary`): the current
/// financial year's categories against their limits, sources to confirm
/// and the year's FY, Act, review status and disclaimer. Drawn only when
/// the API says `show` (January–March, or pinned all year). Has its own
/// loading, empty and error states.
class TaxSaverDashboardCard extends ConsumerWidget {
  /// Creates the card; [title] is the widget's name.
  const TaxSaverDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = numberLocaleOf(context, ref);
    final AsyncValue<TaxSaverSummary> summary = ref.watch(
      taxSaverSummaryProvider,
    );
    final TaxSaverSummary? s = summary.value;
    if (s != null && !s.showValue) {
      return const SizedBox.shrink();
    }
    final List<Widget> body;
    if (s == null) {
      body = <Widget>[
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: summary.hasError && !summary.isLoading
              ? Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(taxError(l10n, summary.error!)),
                    TextButton(
                      onPressed: () => ref.invalidate(taxSaverSummaryProvider),
                      child: Text(l10n.actionRetry),
                    ),
                  ],
                )
              : Semantics(
                  label: l10n.loadingLabel,
                  child: const LinearProgressIndicator(),
                ),
        ),
      ];
    } else {
      final TaxLimitsInfo? limits = s.limits;
      final List<TaxCategoryRow> rows = s.categories
          .where((TaxCategoryRow r) => r.limit != null || taxPositive(r.total))
          .take(_maxRows)
          .toList(growable: false);
      final bool empty =
          s.entryCount == 0 &&
          s.categories.every((TaxCategoryRow r) => !taxPositive(r.total));
      body = <Widget>[
        if (limits != null) TaxLimitsHeader(limits: limits),
        if (!s.supported || limits == null)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(l10n.taxErrYearNotSupported),
          )
        else ...<Widget>[
          if (s.locked)
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: Insets.md,
                vertical: Insets.xs,
              ),
              child: StatusLabel(
                text: l10n.taxSnapshotBadge,
                icon: Icons.lock_outline,
              ),
            ),
          if (s.pendingSources > 0)
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: Insets.md,
                vertical: Insets.xs,
              ),
              child: Text(l10n.taxSourcesToConfirm(s.pendingSources)),
            ),
          if (empty)
            Padding(
              padding: const EdgeInsets.fromLTRB(
                Insets.md,
                Insets.xs,
                Insets.md,
                Insets.md,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(l10n.taxWidgetEmpty),
                  const SizedBox(height: Insets.sm),
                  OutlinedButton.icon(
                    onPressed: () => context.push(
                      AppRoutes.taxSaverEntryNew(limits.startYear),
                    ),
                    icon: const Icon(Icons.add),
                    label: Text(l10n.taxAddEntry),
                  ),
                ],
              ),
            )
          else
            for (final TaxCategoryRow r in rows) _Row(row: r, locale: locale),
        ],
      ];
    }
    return SectionCard(
      title: title,
      trailing: TextButton(
        onPressed: () => context.push(AppRoutes.taxSaver),
        child: Text(l10n.actionSeeAll, semanticsLabel: l10n.taxWidgetOpen),
      ),
      children: body,
    );
  }
}

class _Row extends StatelessWidget {
  const _Row({required this.row, required this.locale});

  final TaxCategoryRow row;
  final String locale;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String name = taxCategoryLabel(l10n, row.category.json);
    final Money? limit = row.limit;
    final double? fraction = taxBarFraction(row);
    final String value = limit == null
        ? l10n.taxTrackedTotal(formatMoneyText(row.total, locale))
        : l10n.taxCountedOfLimit(
            formatMoneyText(row.counted, locale),
            formatMoneyText(limit, locale),
          );
    // Any excess is told apart from the bar (which stops at the limit).
    final String? excess = taxPositive(row.excess)
        ? l10n.taxExcessIs(formatMoneyText(row.excess, locale))
        : null;
    return Semantics(
      container: true,
      label: <String>[name, value, ?excess].join(', '),
      excludeSemantics: true,
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: Insets.md,
          vertical: Insets.xs,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Text(name),
            if (fraction != null)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: Insets.xs),
                child: LinearProgressIndicator(value: fraction, minHeight: 6),
              ),
            Text(value, style: Theme.of(context).textTheme.bodySmall),
            if (excess != null)
              Text(excess, style: Theme.of(context).textTheme.bodySmall),
          ],
        ),
      ),
    );
  }
}

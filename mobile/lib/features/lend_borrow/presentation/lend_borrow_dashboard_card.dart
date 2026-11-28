import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/lend_borrow/application/lend_borrow_providers.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_display.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/lend_borrow_widgets.dart';

/// The `lend_borrow` Home widget: owed to me and I owe per currency, the
/// next promise date and what waits for the user (`GET
/// /lend-borrow/summary`), with its own loading, empty and error states.
class LendBorrowDashboardCard extends ConsumerWidget {
  /// Creates the card titled [title].
  const LendBorrowDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<LendBorrowSummaryDto> summary = ref.watch(
      lendBorrowSummaryProvider,
    );
    final LendBorrowSummaryDto? s = summary.value;
    final Widget body;
    if (s != null) {
      body = _Body(summary: s);
    } else if (summary.hasError && !summary.isLoading) {
      body = Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(lendBorrowError(l10n, summary.error!)),
            TextButton.icon(
              onPressed: () => ref.invalidate(lendBorrowSummaryProvider),
              icon: const Icon(Icons.refresh),
              label: Text(l10n.actionRetry),
            ),
          ],
        ),
      );
    } else {
      body = Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Center(
          child: Semantics(
            label: l10n.lbLoadingSummary,
            child: const CircularProgressIndicator(),
          ),
        ),
      );
    }
    return SectionCard(
      title: title,
      trailing: TextButton(
        onPressed: () => context.push(AppRoutes.lendBorrow),
        child: Text(l10n.actionSeeAll, semanticsLabel: l10n.lbSeeAll),
      ),
      children: <Widget>[body],
    );
  }
}

class _Body extends StatelessWidget {
  const _Body({required this.summary});

  final LendBorrowSummaryDto summary;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final LendBorrowSummaryDto s = summary;
    final IouNextPromiseDto? next = s.nextPromise;
    if (s.totals.isEmpty &&
        next == null &&
        s.waitingForMe == 0 &&
        s.itemsLentOut == 0 &&
        s.itemsBorrowed == 0) {
      return Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.lbDashEmpty),
            TextButton.icon(
              onPressed: () => context.push(AppRoutes.lendBorrow),
              icon: const Icon(Icons.add),
              label: Text(l10n.lbNew),
            ),
          ],
        ),
      );
    }
    return Padding(
      padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.sm),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          for (final LendBorrowTotalsDto t in s.totals)
            Padding(
              padding: const EdgeInsets.only(bottom: Insets.xs),
              child: Wrap(
                spacing: Insets.md,
                runSpacing: Insets.xs,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  Text('${l10n.lbOwedToMe}:'),
                  MoneyText(t.owedToMe, label: l10n.lbOwedToMe),
                  Text('${l10n.lbIOwe}:'),
                  MoneyText(t.iOwe, label: l10n.lbIOwe),
                  if (t.overdueCount > 0) const OverdueChip(),
                ],
              ),
            ),
          if (next != null)
            InkWell(
              onTap: () => context.push(AppRoutes.lendBorrowIou(next.iouId)),
              child: Padding(
                padding: const EdgeInsets.symmetric(vertical: Insets.xs),
                child: Text(
                  l10n.lbNextPromise(
                    personName(l10n, next.person),
                    LocalDates.display(next.date, locale: locale),
                  ),
                ),
              ),
            ),
          if (s.waitingForMe > 0) Text(l10n.lbWaitingCount(s.waitingForMe)),
          if (s.itemsLentOut + s.itemsBorrowed > 0)
            Text(l10n.lbItemsSummary(s.itemsLentOut, s.itemsBorrowed)),
          const SizedBox(height: Insets.xs),
          Text(l10n.lbRecordedNotGuaranteed, style: theme.textTheme.bodySmall),
        ],
      ),
    );
  }
}

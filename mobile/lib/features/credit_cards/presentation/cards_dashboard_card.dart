import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/credit_cards/application/credit_cards_providers.dart';
import 'package:montra_mobile/features/credit_cards/presentation/cards_widgets.dart';

/// The Home widget `cards` (`GET /cards/summary`): outstanding, limits and
/// utilization per currency (never added across currencies), the soonest
/// due date with its status, and how many cards are overdue, due soon,
/// waiting for a statement or missing their cycle days. Has its own
/// loading, empty and error states.
class CardsDashboardCard extends ConsumerWidget {
  /// Creates the card; [title] is the widget's name.
  const CardsDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final AsyncValue<CardsSummary> summary = ref.watch(cardsSummaryProvider);
    final CardsSummary? s = summary.value;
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
                    onPressed: () => ref.invalidate(cardsSummaryProvider),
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
    } else if (s.count == 0) {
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
            Text(l10n.cardsWidgetEmpty),
            const SizedBox(height: Insets.sm),
            OutlinedButton.icon(
              onPressed: () => context.push(AppRoutes.creditCards),
              icon: const Icon(Icons.credit_card_outlined),
              label: Text(l10n.cardsOpenOverview),
            ),
          ],
        ),
      );
    } else {
      final CardsNextDue? next = s.nextDue;
      body = Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              <String>[
                l10n.cardsWidgetCount(s.count),
                if (s.overdue > 0) l10n.cardsWidgetOverdue(s.overdue),
                if (s.dueSoon > 0) l10n.cardsWidgetDueSoon(s.dueSoon),
                if (s.toRecord > 0) l10n.cardsWidgetToRecord(s.toRecord),
                if (s.needsSetup > 0) l10n.cardsWidgetNeedsSetup(s.needsSetup),
              ].join(' · '),
            ),
          ),
          for (final CardsCurrencyTotal t in s.totals) ...<Widget>[
            DetailRow(
              label: l10n.cardsOutstandingIn(t.currency),
              child: MoneyText(t.outstanding),
            ),
            if (t.utilization != null)
              DetailRow(
                label: l10n.cardsUtilizationLabel,
                value: l10n.cardsUtilizationUsed(t.utilization!),
              ),
            if (t.aboveNote)
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(
                  l10n.cardsUtilizationNote,
                  style: Theme.of(context).textTheme.bodySmall,
                ),
              ),
          ],
          if (next != null)
            DetailRow(
              label: l10n.cardsWidgetNext(next.name),
              child: Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  Text(LocalDates.display(next.dueDate, locale: locale)),
                  CardStatusChip(next.status.json),
                  if (next.estimated) const EstimateLabel(),
                ],
              ),
              onTap: () => context.push(AppRoutes.creditCard(next.cardId)),
            ),
        ],
      );
    }
    return SectionCard(
      title: title,
      trailing: TextButton(
        onPressed: () => context.push(AppRoutes.creditCards),
        child: Text(l10n.actionSeeAll, semanticsLabel: l10n.cardsWidgetOpen),
      ),
      children: <Widget>[body],
    );
  }
}

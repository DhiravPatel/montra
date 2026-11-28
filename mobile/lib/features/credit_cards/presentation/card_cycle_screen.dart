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
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/credit_cards/application/credit_cards_providers.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_display.dart';
import 'package:montra_mobile/features/credit_cards/presentation/card_detail_screen.dart';
import 'package:montra_mobile/features/credit_cards/presentation/cards_widgets.dart';

/// A cycle's statement next to Montra's total, with the transactions on
/// each side: every transaction counted in Montra's total (they add up to
/// it exactly), payments (never counted), transactions just outside the
/// cycle that the bank may have billed differently (with an "explains the
/// difference" badge), what was left of the previous statement, and the
/// fixed reasons in words.
class CardCycleScreen extends ConsumerWidget {
  /// Creates the screen for card [cardId]'s cycle ending [statementDate].
  const CardCycleScreen({
    required this.cardId,
    required this.statementDate,
    super.key,
  });

  /// The card.
  final String cardId;

  /// `YYYY-MM-DD`.
  final String statementDate;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final (String, String) key = (cardId, statementDate);
    final AsyncValue<CardCycleComparison> cycle = ref.watch(
      cardCycleProvider(key),
    );
    return Scaffold(
      appBar: AppBar(
        title: Text(
          l10n.cardsStatementOn(
            LocalDates.display(statementDate, locale: locale),
          ),
        ),
      ),
      body: CardAsyncView<CardCycleComparison>(
        value: cycle,
        onRetry: () => ref.invalidate(cardCycleProvider(key)),
        onBack: () => context.go(AppRoutes.creditCards),
        data: (CardCycleComparison c) => RefreshIndicator(
          onRefresh: () async {
            ref.invalidate(cardCycleProvider(key));
            try {
              await ref.read(cardCycleProvider(key).future);
            } on Object {
              // Shown by the screen state.
            }
          },
          child: CycleComparisonBody(cardId: cardId, comparison: c),
        ),
      ),
    );
  }
}

/// The body of [CardCycleScreen] (also used by tests).
class CycleComparisonBody extends StatelessWidget {
  /// Creates the body.
  const CycleComparisonBody({
    required this.cardId,
    required this.comparison,
    super.key,
  });

  /// The card.
  final String cardId;

  /// The comparison.
  final CardCycleComparison comparison;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final CardCycleComparison c = comparison;
    final CardStatementView s = c.cycle;
    final Money? carried = c.carriedFromPrevious;
    void open(String id) => context.push(AppRoutes.transactionDetail(id));
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(Insets.sm, Insets.sm, Insets.sm, 96),
      children: <Widget>[
        SectionCard(
          title: l10n.cardsBankSide,
          children: <Widget>[
            DetailRow(
              label: l10n.cardsCycleLabel,
              value: LocalDates.displayRange(
                s.cycleStart,
                s.statementDate,
                locale: locale,
              ),
            ),
            StatementFigures(statement: s),
            if (!s.recorded)
              Padding(
                padding: const EdgeInsets.all(Insets.sm),
                child: FilledButton.tonal(
                  onPressed: () => context.push(
                    AppRoutes.creditCardStatement(
                      cardId,
                      statementDate: s.statementDate,
                    ),
                  ),
                  child: Text(l10n.cardsRecordStatement),
                ),
              ),
            if (carried != null)
              DetailRow(
                label: l10n.cardsCarriedFromPrevious,
                child: MoneyText(carried),
              ),
          ],
        ),
        SectionCard(
          title: l10n.cardsWhy,
          children: <Widget>[
            for (final CardCycleComparisonExplanationItem e in c.explanation)
              ListTile(
                leading: const ExcludeSemantics(
                  child: Icon(Icons.info_outline),
                ),
                title: Text(cardExplanationText(l10n, e)),
              ),
          ],
        ),
        SectionCard(
          title: l10n.cardsMontraSide,
          children: <Widget>[
            CycleTotals(totals: s.montra),
            if (c.inCycle.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(
                  l10n.cardsCycleEmpty,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            for (final CardTxn t in c.inCycle)
              CardTxnTile.of(t, onTap: () => open(t.id)),
          ],
        ),
        SectionCard(
          title: l10n.cardsPaymentsTitle,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(l10n.cardsPaymentsNeverCounted),
            ),
            if (c.payments.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(
                  l10n.cardsPaymentsEmpty,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            for (final CardTxn t in c.payments)
              CardTxnTile.of(t, onTap: () => open(t.id)),
          ],
        ),
        _Boundary(
          title: l10n.cardsBeforeStart,
          body: l10n.cardsBeforeStartBody,
          items: c.beforeStart,
          onOpen: open,
        ),
        _Boundary(
          title: l10n.cardsAfterEnd,
          body: l10n.cardsAfterEndBody,
          items: c.afterEnd,
          onOpen: open,
        ),
      ],
    );
  }
}

/// Counted transactions just outside the cycle (within 5 days), which the
/// bank may have billed in this statement.
class _Boundary extends StatelessWidget {
  const _Boundary({
    required this.title,
    required this.body,
    required this.items,
    required this.onOpen,
  });

  final String title;
  final String body;
  final List<CardBoundaryTxn> items;
  final ValueChanged<String> onOpen;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return SectionCard(
      title: title,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(body),
        ),
        if (items.isEmpty)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(
              l10n.cardsBoundaryEmpty,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        for (final CardBoundaryTxn t in items)
          CardTxnTile(
            date: t.localDate,
            kind: t.kind.json,
            amount: t.amount,
            counted: t.counted,
            description: t.description,
            merchant: t.merchant,
            feeKind: t.feeKind?.json,
            pending: t.status == CardBoundaryTxnStatus.pending,
            onTap: () => onOpen(t.id),
            trailing: t.explainsDifference
                ? StatusLabel(
                    text: l10n.cardsExplainsDifference,
                    tone: StatusTone.positive,
                    icon: Icons.check_circle_outline,
                  )
                : null,
          ),
      ],
    );
  }
}

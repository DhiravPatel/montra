import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/credit_cards/application/credit_cards_providers.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_display.dart';
import 'package:montra_mobile/features/credit_cards/presentation/cards_widgets.dart';

/// A card: utilization and next due date, the latest statement (recorded,
/// or Montra's labelled estimate), the current cycle's billed vs unbilled
/// spend with its transactions, the last 12 statements with their status
/// and difference, fees per cycle and card EMIs; and the actions: record a
/// statement or a payment, add a fee, turn a purchase into an EMI (only
/// when available), settings and archive.
class CardDetailScreen extends ConsumerWidget {
  /// Creates the screen for [cardId].
  const CardDetailScreen({required this.cardId, super.key});

  /// The card (its account ID).
  final String cardId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CardDetail> card = ref.watch(cardProvider(cardId));
    final CardDetail? x = card.value;
    return Scaffold(
      appBar: AppBar(
        title: Text(x?.name ?? l10n.cardsDetailTitle),
        actions: <Widget>[if (x != null) _Menu(card: x)],
      ),
      body: CardAsyncView<CardDetail>(
        value: card,
        onRetry: () => ref.invalidate(cardProvider(cardId)),
        onBack: () => context.go(AppRoutes.creditCards),
        data: (CardDetail d) => RefreshIndicator(
          onRefresh: () => ref.read(cardProvider(cardId).notifier).reload(),
          child: CardDetailBody(card: d),
        ),
      ),
    );
  }
}

enum _MenuAction { settings, archive, unarchive }

class _Menu extends ConsumerWidget {
  const _Menu({required this.card});

  final CardDetail card;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return PopupMenuButton<_MenuAction>(
      tooltip: l10n.cardsMoreActions,
      onSelected: (_MenuAction a) => _run(context, ref, a),
      itemBuilder: (BuildContext context) => <PopupMenuEntry<_MenuAction>>[
        if (!card.archived) ...<PopupMenuEntry<_MenuAction>>[
          PopupMenuItem<_MenuAction>(
            value: _MenuAction.settings,
            child: Text(l10n.cardsSettingsTitle),
          ),
          PopupMenuItem<_MenuAction>(
            value: _MenuAction.archive,
            child: Text(l10n.cardsArchive),
          ),
        ] else
          PopupMenuItem<_MenuAction>(
            value: _MenuAction.unarchive,
            child: Text(l10n.cardsRestore),
          ),
      ],
    );
  }

  Future<void> _run(BuildContext context, WidgetRef ref, _MenuAction a) async {
    final AppLocalizations l10n = context.l10n;
    final CardController c = ref.read(cardProvider(card.id).notifier);
    switch (a) {
      case _MenuAction.settings:
        await context.push(AppRoutes.creditCardSettings(card.id));
      case _MenuAction.archive:
        await confirmArchiveCard(context, ref, card.id);
      case _MenuAction.unarchive:
        await runCardAction(
          context,
          ref,
          card.id,
          c.unarchive,
          done: l10n.cardsRestored,
        );
    }
  }
}

/// Asks, then stops managing card [cardId] (history is kept). Returns
/// whether it was archived.
Future<bool> confirmArchiveCard(
  BuildContext context,
  WidgetRef ref,
  String cardId,
) async {
  final AppLocalizations l10n = context.l10n;
  final bool ok = await showConfirmDialog(
    context,
    title: l10n.cardsArchiveTitle,
    body: l10n.cardsArchiveBody,
    confirmLabel: l10n.cardsArchive,
  );
  if (!ok || !context.mounted) {
    return false;
  }
  return runCardAction(
    context,
    ref,
    cardId,
    ref.read(cardProvider(cardId).notifier).archive,
    done: l10n.cardsArchived,
  );
}

/// The body of [CardDetailScreen] (also used by tests).
class CardDetailBody extends ConsumerWidget {
  /// Creates the body.
  const CardDetailBody({required this.card, super.key});

  /// The card.
  final CardDetail card;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final CardDetail x = card;
    final CardNextDue? next = x.nextDue;
    final CardInterestFree? free = x.interestFree;
    final CardStatementView? last = x.lastStatement;
    final CardCurrentCycle? cycle = x.currentCycle;
    const Widget gap = SizedBox(height: Insets.md);
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.sm, Insets.md, 96),
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.only(bottom: Insets.sm),
          child: Text(
            <String>[
              ?cardLast4Text(x.last4),
              ?x.institutionLabel,
              x.currency,
            ].join(' · '),
            style: theme.textTheme.bodyMedium?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ),
        if (x.archived)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: NoticeBanner(
              message: l10n.cardsArchivedNotice,
              action: TextButton(
                onPressed: () => runCardAction(
                  context,
                  ref,
                  x.id,
                  ref.read(cardProvider(x.id).notifier).unarchive,
                  done: l10n.cardsRestored,
                ),
                child: Text(l10n.cardsRestore),
              ),
            ),
          ),
        if (x.needsCycleDays)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: NoticeBanner(
              tone: NoticeTone.warning,
              message: l10n.cardsNeedsCycleDaysBody,
              action: x.archived
                  ? null
                  : TextButton(
                      onPressed: () =>
                          context.push(AppRoutes.creditCardSettings(x.id)),
                      child: Text(l10n.cardsSettingsTitle),
                    ),
            ),
          ),
        HeroSurface(child: _CardHero(card: x)),
        if (next != null || free != null) ...<Widget>[
          gap,
          SectionCard(
            children: <Widget>[
              if (next != null)
                DetailRow(
                  label: l10n.cardsNextDueLabel,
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
                ),
              if (free != null)
                Padding(
                  padding: const EdgeInsets.all(Insets.md),
                  child: InterestFreeText(interestFree: free),
                ),
            ],
          ),
        ],
        if (last != null) ...<Widget>[
          gap,
          _LastStatement(card: x, statement: last),
        ],
        if (cycle != null) ...<Widget>[gap, _CurrentCycle(cycle: cycle)],
        if (!x.archived) ...<Widget>[gap, _Actions(card: x)],
        if (cycle != null || x.statements.isNotEmpty) ...<Widget>[
          gap,
          _Statements(card: x),
        ],
        if (cycle != null || x.fees.isNotEmpty) ...<Widget>[
          gap,
          _Fees(card: x),
        ],
        if (x.voidedStatements.isNotEmpty) ...<Widget>[
          gap,
          _VoidedStatements(card: x),
        ],
        if (x.emiAvailable || x.emis.isNotEmpty) ...<Widget>[
          gap,
          _Emis(card: x),
        ],
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(
            l10n.cardsNotLinked,
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ),
      ],
    );
  }
}

/// The card's balance on the hero surface, with how much of its limit is
/// used. A widget of its own so the theme it reads is the hero's.
class _CardHero extends StatelessWidget {
  const _CardHero({required this.card});

  final CardDetail card;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final CardUtilization? u = card.utilization;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        MergeSemantics(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(l10n.cardsBalance, style: muted),
              const SizedBox(height: Insets.xs),
              MoneyText(card.balance, style: theme.textTheme.headlineLarge),
            ],
          ),
        ),
        const SizedBox(height: Insets.md),
        const Divider(),
        const SizedBox(height: Insets.md),
        if (u != null)
          UtilizationBar(utilization: u)
        else
          Text(l10n.cardsNoLimit, style: muted),
      ],
    );
  }
}

/// The latest closed cycle: the recorded statement with its status, or
/// Montra's estimate (labelled; never a minimum due).
class _LastStatement extends StatelessWidget {
  const _LastStatement({required this.card, required this.statement});

  final CardDetail card;
  final CardStatementView statement;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final CardStatementView s = statement;
    return SectionCard(
      title: l10n.cardsBilledTitle,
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
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
          child: Wrap(
            spacing: Insets.sm,
            children: <Widget>[
              if (s.estimated && !card.archived && !card.needsCycleDays)
                FilledButton.tonal(
                  onPressed: () => context.push(
                    AppRoutes.creditCardStatement(
                      card.id,
                      statementDate: s.statementDate,
                    ),
                  ),
                  child: Text(l10n.cardsRecordStatement),
                ),
              TextButton(
                onPressed: () => context.push(
                  AppRoutes.creditCardCycle(card.id, s.statementDate),
                ),
                child: Text(l10n.cardsCompareCycle),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

/// A closed cycle's figures: recorded (statement amount, minimum due, due
/// date, paid, remaining, difference, status) or estimated (Montra's cycle
/// total labelled as an estimate; no minimum due and no status).
class StatementFigures extends StatelessWidget {
  /// Creates the figures.
  const StatementFigures({required this.statement, super.key});

  /// The cycle.
  final CardStatementView statement;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final CardStatementView s = statement;
    final Money? amount = s.statementAmount;
    final Money? estimate = s.estimateAmount;
    final Money? minimum = s.minimumDue;
    final Money? remaining = s.remaining;
    final Money? difference = s.difference;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        if (s.recorded && amount != null) ...<Widget>[
          DetailRow(label: l10n.cardsStatementAmount, child: MoneyText(amount)),
          if (minimum != null)
            DetailRow(label: l10n.cardsMinimumDue, child: MoneyText(minimum)),
          DetailRow(
            label: l10n.cardsDueDateLabel,
            value: LocalDates.display(s.dueDate, locale: locale),
          ),
          DetailRow(
            label: l10n.cardsPaidOnTime,
            child: MoneyText(s.paidOnTime),
          ),
          if (s.paidAfterDue.amountMinor != 0)
            DetailRow(
              label: l10n.cardsPaidAfterDue,
              child: MoneyText(s.paidAfterDue),
            ),
          if (remaining != null)
            DetailRow(label: l10n.cardsRemaining, child: MoneyText(remaining)),
          DetailRow(
            label: l10n.cardsStatusLabel,
            child: Align(
              alignment: AlignmentDirectional.centerStart,
              child: CardStatusChip(s.status.json),
            ),
          ),
          if (cardStatusNote(l10n, s.status.json) case final String note)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(note, style: Theme.of(context).textTheme.bodySmall),
            ),
          DetailRow(
            label: l10n.cardsMontraTotal,
            child: MoneyText(s.montra.total),
          ),
          if (difference != null)
            DetailRow(
              label: l10n.cardsDifference,
              child: difference.amountMinor == 0
                  ? Text(l10n.cardsNoDifference)
                  : MoneyText(difference),
            ),
        ] else ...<Widget>[
          DetailRow(
            label: l10n.cardsEstimateAmount,
            child: Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.xs,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: <Widget>[
                if (estimate != null) MoneyText(estimate),
                const EstimateLabel(),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              l10n.cardsEstimateNote,
              style: Theme.of(context).textTheme.bodySmall,
            ),
          ),
          DetailRow(
            label: l10n.cardsDueDateLabel,
            value: LocalDates.display(s.dueDate, locale: locale),
          ),
          if (s.paidOnTime.amountMinor != 0)
            DetailRow(
              label: l10n.cardsPaidOnTime,
              child: MoneyText(s.paidOnTime),
            ),
        ],
      ],
    );
  }
}

/// The open cycle: unbilled spend, credits and payments (never counted),
/// with every transaction so far.
class _CurrentCycle extends StatelessWidget {
  const _CurrentCycle({required this.cycle});

  final CardCurrentCycle cycle;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final CardCurrentCycle c = cycle;
    return SectionCard(
      title: l10n.cardsUnbilledTitle,
      children: <Widget>[
        DetailRow(
          label: l10n.cardsCycleLabel,
          value: LocalDates.displayRange(c.start, c.end, locale: locale),
        ),
        DetailRow(
          label: l10n.cardsDueDateLabel,
          child: Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: <Widget>[
              Text(LocalDates.display(c.dueDate, locale: locale)),
              const EstimateLabel(),
            ],
          ),
        ),
        CycleTotals(totals: c.unbilled),
        if (c.transactions.isEmpty)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(
              l10n.cardsCycleEmpty,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        for (final CardTxn t in c.transactions)
          CardTxnTile.of(
            t,
            onTap: () => context.push(AppRoutes.transactionDetail(t.id)),
          ),
      ],
    );
  }
}

/// Montra's figures for a cycle: spends − credits = total; payments shown,
/// never counted.
class CycleTotals extends StatelessWidget {
  /// Creates the totals.
  const CycleTotals({required this.totals, super.key});

  /// The totals.
  final CardCycleTotals totals;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final CardCycleTotals t = totals;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        DetailRow(label: l10n.cardsSpends, child: MoneyText(t.spends)),
        DetailRow(label: l10n.cardsCredits, child: MoneyText(t.credits)),
        DetailRow(
          label: l10n.cardsCycleTotal(t.count),
          child: MoneyText(t.total),
        ),
        DetailRow(
          label: l10n.cardsPaymentsNotCounted,
          child: MoneyText(t.payments),
        ),
      ],
    );
  }
}

class _Actions extends StatelessWidget {
  const _Actions({required this.card});

  final CardDetail card;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final CardDetail x = card;
    final ColorScheme scheme = Theme.of(context).colorScheme;
    Widget tile(IconData icon, String label, String route, {String? sub}) =>
        ListTile(
          leading: ExcludeSemantics(
            child: CircleAvatar(
              backgroundColor: scheme.surfaceContainerHigh,
              foregroundColor: scheme.onSurfaceVariant,
              child: Icon(icon),
            ),
          ),
          title: Text(label),
          subtitle: sub == null ? null : Text(sub),
          trailing: const Icon(Icons.chevron_right),
          onTap: () => context.push(route),
        );
    return SectionCard(
      children: <Widget>[
        if (!x.needsCycleDays)
          tile(
            Icons.edit_note_outlined,
            l10n.cardsRecordStatement,
            AppRoutes.creditCardStatement(x.id),
            sub: l10n.cardsRecordStatementSub,
          ),
        tile(
          Icons.payments_outlined,
          l10n.cardsRecordPayment,
          AppRoutes.creditCardPayment(x.id),
          sub: l10n.cardsRecordPaymentSub,
        ),
        tile(
          Icons.receipt_outlined,
          l10n.cardsAddFee,
          AppRoutes.creditCardFee(x.id),
        ),
        // Card EMIs need Loans on this server: hidden when unavailable.
        if (x.emiAvailable)
          tile(
            Icons.view_timeline_outlined,
            l10n.cardsEmiAction,
            AppRoutes.creditCardEmi(x.id),
            sub: l10n.cardsEmiActionSub,
          ),
        tile(
          Icons.settings_outlined,
          l10n.cardsSettingsTitle,
          AppRoutes.creditCardSettings(x.id),
        ),
      ],
    );
  }
}

/// The last 12 closed cycles, newest first: recorded with status and
/// difference, or Montra's estimate.
class _Statements extends ConsumerWidget {
  const _Statements({required this.card});

  final CardDetail card;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final CardDetail x = card;
    return SectionCard(
      title: l10n.cardsStatementsTitle,
      children: <Widget>[
        if (x.statements.isEmpty)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(
              l10n.cardsStatementsEmpty,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        for (final CardStatementView s in x.statements)
          ListTile(
            title: Text(
              l10n.cardsStatementOn(
                LocalDates.display(s.statementDate, locale: locale),
              ),
            ),
            subtitle: Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  if (s.recorded && s.statementAmount != null)
                    MoneyText(s.statementAmount!)
                  else if (s.estimateAmount != null)
                    MoneyText(s.estimateAmount!),
                  if (s.estimated) const EstimateLabel(),
                  CardStatusChip(s.status.json),
                  if (s.difference != null && s.difference!.amountMinor != 0)
                    Text(
                      l10n.cardsDifferenceShort(
                        formatMoney(context, ref, s.difference!),
                      ),
                    ),
                  if (s.recorded && !x.archived) ...<Widget>[
                    TextButton(
                      onPressed: () => context.push(
                        AppRoutes.creditCardStatement(
                          x.id,
                          statementId: s.statementId,
                          statementDate: s.statementDate,
                        ),
                      ),
                      child: Text(l10n.cardsEditStatement),
                    ),
                  ],
                  if (s.recorded && s.statementId != null)
                    TextButton(
                      onPressed: () => context.push(
                        AppRoutes.creditCardStatementHistory(
                          x.id,
                          s.statementId!,
                        ),
                      ),
                      child: Text(l10n.cardsHistory),
                    ),
                  if (!s.recorded && !x.archived)
                    TextButton(
                      onPressed: () => context.push(
                        AppRoutes.creditCardStatement(
                          x.id,
                          statementDate: s.statementDate,
                        ),
                      ),
                      child: Text(l10n.cardsRecordStatement),
                    ),
                ],
              ),
            ),
            trailing: const Icon(Icons.chevron_right),
            onTap: () =>
                context.push(AppRoutes.creditCardCycle(x.id, s.statementDate)),
          ),
      ],
    );
  }
}

/// Statements voided on this card (kept as history), each opening its
/// revision history. Shown only when there is one.
class _VoidedStatements extends StatelessWidget {
  const _VoidedStatements({required this.card});

  final CardDetail card;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return SectionCard(
      title: l10n.cardsVoidedStatementsTitle,
      children: <Widget>[
        for (final CardVoidedStatement v in card.voidedStatements)
          ListTile(
            leading: const Icon(Icons.block),
            title: Text(
              l10n.cardsStatementOn(
                LocalDates.display(v.statementDate, locale: locale),
              ),
            ),
            subtitle: Text(
              l10n.cardsVoidedOn(
                LocalDates.displayDay(v.voidedAt.toLocal(), locale: locale),
              ),
            ),
            trailing: const Icon(Icons.chevron_right),
            onTap: () => context.push(
              AppRoutes.creditCardStatementHistory(card.id, v.id),
            ),
          ),
      ],
    );
  }
}

/// Fees charged per cycle, by kind, with remove (the tag is kept as
/// history; the transaction stays).
class _Fees extends ConsumerWidget {
  const _Fees({required this.card});

  final CardDetail card;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final CardDetail x = card;
    return SectionCard(
      title: l10n.cardsFeesTitle,
      children: <Widget>[
        if (x.fees.isEmpty)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(
              l10n.cardsFeesEmpty,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        for (final CardCycleFees f in x.fees) ...<Widget>[
          DetailRow(
            label: LocalDates.displayRange(
              f.cycleStart,
              f.statementDate,
              locale: locale,
            ),
            child: MoneyText(f.total),
          ),
          for (final CardFeeKindTotal k in f.byKind)
            DetailRow(
              label: cardFeeKindLabel(l10n, k.kind.json),
              child: MoneyText(k.amount),
            ),
          for (final CardFee fee in f.fees)
            ListTile(
              dense: true,
              title: Text(
                (fee.description ?? '').isNotEmpty
                    ? fee.description!
                    : cardFeeKindLabel(l10n, fee.kind.json),
              ),
              subtitle: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    <String>[
                      LocalDates.display(fee.localDate, locale: locale),
                      cardFeeKindLabel(l10n, fee.kind.json),
                    ].join(' · '),
                  ),
                  if (!x.archived)
                    TextButton(
                      onPressed: () => _remove(context, ref, fee),
                      child: Text(l10n.cardsFeeRemove),
                    ),
                ],
              ),
              trailing: ConstrainedBox(
                constraints: BoxConstraints(
                  maxWidth: MediaQuery.sizeOf(context).width * 0.4,
                ),
                child: MoneyText(
                  fee.amount,
                  style: Theme.of(context).textTheme.titleMedium,
                  textAlign: TextAlign.end,
                ),
              ),
            ),
          const Divider(),
        ],
      ],
    );
  }

  Future<void> _remove(BuildContext context, WidgetRef ref, CardFee fee) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.cardsFeeRemoveTitle,
      body: l10n.cardsFeeRemoveBody,
      confirmLabel: l10n.cardsFeeRemove,
    );
    if (!ok || !context.mounted) {
      return;
    }
    await runCardAction(
      context,
      ref,
      card.id,
      () => ref.read(cardProvider(card.id).notifier).removeFee(fee.id),
      done: l10n.cardsFeeRemoved,
    );
  }
}

/// Card EMIs: purchases turned into loans (Loans & EMI Planner).
class _Emis extends StatelessWidget {
  const _Emis({required this.card});

  final CardDetail card;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return SectionCard(
      title: l10n.cardsEmisTitle,
      children: <Widget>[
        if (card.emis.isEmpty)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(
              l10n.cardsEmisEmpty,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        for (final CardEmi e in card.emis)
          ListTile(
            title: Text(
              (e.description ?? '').isNotEmpty
                  ? e.description!
                  : l10n.cardsEmiPurchase,
            ),
            subtitle: Text(
              <String>[
                LocalDates.display(e.purchaseOn, locale: locale),
                switch (e.kind) {
                  CardEmiKind.noCost => l10n.cardsEmiNoCost,
                  _ => l10n.cardsEmiStandard,
                },
                l10n.cardsEmiMonths(e.tenureMonths),
              ].join(' · '),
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
            onTap: e.loanId == null
                ? null
                : () => context.push(AppRoutes.loan(e.loanId!)),
          ),
      ],
    );
  }
}

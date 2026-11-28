import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/loans/application/loans_providers.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';
import 'package:montra_mobile/features/loans/presentation/explained_figure.dart';
import 'package:montra_mobile/features/loans/presentation/loan_preview_view.dart';
import 'package:montra_mobile/features/loans/presentation/loans_widgets.dart';

/// A loan: what the schedule says is owed, the EMI and next due
/// installment, totals (each expanding to its formula), the schedule
/// versus the account's balance (with the existing balance-adjustment flow
/// when they differ), warnings, events with confirm and void, and the ways
/// in: schedule, what-if, record a change, match past EMIs, financial
/// years, timeline, the lender's table and archive.
class LoanDetailScreen extends ConsumerWidget {
  /// Creates the screen for [loanId].
  const LoanDetailScreen({required this.loanId, super.key});

  /// The loan.
  final String loanId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<LoanDetail> loan = ref.watch(loanProvider(loanId));
    final LoanDetail? x = loan.value;
    return Scaffold(
      appBar: AppBar(
        title: Text(x?.lenderLabel ?? l10n.loansDetailTitle),
        actions: <Widget>[if (x != null) _Menu(loan: x)],
      ),
      body: LoanValueView<LoanDetail>(
        value: loan,
        onRetry: () => ref.invalidate(loanProvider(loanId)),
        loadingLabel: l10n.loansLoadingOne,
        data: (LoanDetail d) => RefreshIndicator(
          onRefresh: () => ref.read(loanProvider(loanId).notifier).reload(),
          child: _Body(loan: d),
        ),
      ),
    );
  }
}

enum _MenuAction { edit, lender, formula, archive, unarchive }

class _Menu extends ConsumerWidget {
  const _Menu({required this.loan});

  final LoanDetail loan;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final bool archived = loan.state == LoanDetailState.archived;
    // A closed loan keeps its terms and lender table (loan_closed).
    final bool closed = loan.state == LoanDetailState.closed;
    final bool lender = loan.method == LoanDetailMethod.lenderSchedule;
    return PopupMenuButton<_MenuAction>(
      tooltip: l10n.loansMoreActions,
      onSelected: (_MenuAction a) => _run(context, ref, a),
      itemBuilder: (BuildContext context) => <PopupMenuEntry<_MenuAction>>[
        if (!archived) ...<PopupMenuEntry<_MenuAction>>[
          if (!closed) ...<PopupMenuEntry<_MenuAction>>[
            PopupMenuItem<_MenuAction>(
              value: _MenuAction.edit,
              child: Text(l10n.loansEditTerms),
            ),
            PopupMenuItem<_MenuAction>(
              value: _MenuAction.lender,
              child: Text(l10n.loansLenderPaste),
            ),
          ],
          if (lender)
            PopupMenuItem<_MenuAction>(
              value: _MenuAction.formula,
              child: Text(l10n.loansUseFormula),
            ),
          PopupMenuItem<_MenuAction>(
            value: _MenuAction.archive,
            child: Text(l10n.loansArchive),
          ),
        ] else
          PopupMenuItem<_MenuAction>(
            value: _MenuAction.unarchive,
            child: Text(l10n.loansUnarchive),
          ),
      ],
    );
  }

  Future<void> _run(BuildContext context, WidgetRef ref, _MenuAction a) async {
    final AppLocalizations l10n = context.l10n;
    final LoanController c = ref.read(loanProvider(loan.id).notifier);
    switch (a) {
      case _MenuAction.edit:
        await context.push(AppRoutes.loanEdit(loan.id));
      case _MenuAction.lender:
        await context.push(AppRoutes.loanLenderSchedule(loan.id));
      case _MenuAction.formula:
        final bool ok = await showConfirmDialog(
          context,
          title: l10n.loansUseFormulaTitle,
          body: l10n.loansUseFormulaBody,
          confirmLabel: l10n.loansUseFormula,
        );
        if (ok && context.mounted) {
          await runLoanAction(
            context,
            ref,
            loan.id,
            c.useFormula,
            done: l10n.loansFormulaUsed,
          );
        }
      case _MenuAction.archive:
        final bool ok = await showConfirmDialog(
          context,
          title: l10n.loansArchiveTitle,
          body: l10n.loansArchiveBody,
          confirmLabel: l10n.loansArchive,
        );
        if (ok && context.mounted) {
          await runLoanAction(
            context,
            ref,
            loan.id,
            c.archive,
            done: l10n.loansArchived,
          );
        }
      case _MenuAction.unarchive:
        await runLoanAction(
          context,
          ref,
          loan.id,
          c.unarchive,
          done: l10n.loansUnarchived,
        );
    }
  }
}

class _Body extends ConsumerWidget {
  const _Body({required this.loan});

  final LoanDetail loan;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final String numbers = numberLocaleOf(context, ref);
    final LoanDetail x = loan;
    final List<LoanExplanation> ex = x.explanations;
    final bool archived = x.state == LoanDetailState.archived;
    final bool closed = x.state == LoanDetailState.closed;
    final LoanNextDue? next = x.nextDue;
    final LoanNoCost? noCost = x.noCost;
    final (String state, StatusTone tone) = loanStateLabel(l10n, x.state.json);
    final List<LoanEvent> events = <LoanEvent>[...x.events]
      ..sort((LoanEvent a, LoanEvent b) => b.createdAt.compareTo(a.createdAt));
    const Widget gap = SizedBox(height: Insets.md);
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.sm, Insets.md, 96),
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.only(bottom: Insets.xs),
          child: Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: <Widget>[
              Text(
                <String>[
                  loanTypeLabel(l10n, x.loanType.json),
                  x.accountName,
                  if ((x.lenderRef ?? '').isNotEmpty)
                    l10n.loansRefShown(x.lenderRef!),
                ].join(' · '),
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
              StatusLabel(
                text: closed
                    ? loanClosedReasonLabel(l10n, x.closedReason?.json)
                    : state,
                tone: tone,
              ),
              if (x.method == LoanDetailMethod.lenderSchedule)
                StatusLabel(
                  text: l10n.loansMethodLender,
                  icon: Icons.table_chart_outlined,
                ),
            ],
          ),
        ),
        const SizedBox(height: Insets.sm),
        if (archived)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: NoticeBanner(
              tone: NoticeTone.info,
              message: l10n.loansArchivedNotice,
              action: TextButton(
                onPressed: () => runLoanAction(
                  context,
                  ref,
                  x.id,
                  ref.read(loanProvider(x.id).notifier).unarchive,
                  done: l10n.loansUnarchived,
                ),
                child: Text(l10n.loansUnarchive),
              ),
            ),
          ),
        for (final LoanDetailWarningsItem w in x.warnings)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: NoticeBanner(
              tone: NoticeTone.warning,
              message: loanWarningText(l10n, w),
              action:
                  w == LoanDetailWarningsItem.unlinkedPastInstallments &&
                      !archived
                  ? TextButton(
                      onPressed: () => context.push(AppRoutes.loanMatch(x.id)),
                      child: Text(l10n.loansMatchPast(x.unlinkedPast)),
                    )
                  : null,
            ),
          ),
        SectionCard(
          title: l10n.loansSummaryTitle,
          children: <Widget>[
            ExplainedFigure(
              label: l10n.loansFigOutstanding,
              money: x.outstanding,
              math: mathOf(l10n, ex, LoanExplanationFigure.outstanding),
            ),
            if (!closed) ...<Widget>[
              ExplainedFigure(
                label: l10n.loansEmiInEffect,
                money: x.emi,
                math: mathOf(l10n, ex, LoanExplanationFigure.emi),
              ),
              ExplainedFigure(
                label: l10n.loansRateInEffect,
                text: ratePercentText(x.annualRate),
              ),
            ],
            if (next != null)
              DetailRow(
                label: l10n.loansNextDueLabel,
                child: Wrap(
                  spacing: Insets.sm,
                  runSpacing: Insets.xs,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: <Widget>[
                    Text(
                      l10n.loansNextDueValue(
                        next.number,
                        LocalDates.display(next.dueOn, locale: locale),
                        formatMoneyText(next.amount, numbers),
                      ),
                    ),
                    InstallmentStatusChip(next.status.json),
                  ],
                ),
              ),
            DetailRow(
              label: l10n.loansInstallmentsLabel,
              value: l10n.loansInstallmentsValue(
                x.paidInstallments,
                x.installments,
              ),
            ),
            if (x.overdueInstallments > 0)
              DetailRow(
                label: l10n.loansStatusOverdue,
                value: l10n.loansOverdueCount(x.overdueInstallments),
              ),
            ExplainedFigure(
              label: l10n.loansDebtFreeLabel,
              text: LocalDates.display(x.endOn, locale: locale),
              math: mathOf(l10n, ex, LoanExplanationFigure.endDate),
            ),
            ExplainedFigure(
              label: l10n.loansPrincipalLabel,
              money: x.principal,
            ),
            ExplainedFigure(label: l10n.loansFirstEmiLabel, money: x.firstEmi),
            ExplainedFigure(
              label: l10n.loansFigTotalInterest,
              money: x.totals.interest,
              math: mathOf(l10n, ex, LoanExplanationFigure.totalInterest),
            ),
            ExplainedFigure(
              label: l10n.loansFigTotalPaid,
              money: x.totals.paid,
              math: mathOf(l10n, ex, LoanExplanationFigure.totalPaid),
            ),
            if (x.totals.prepaid.amountMinor != 0)
              ExplainedFigure(
                label: l10n.loansPrepaidLabel,
                money: x.totals.prepaid,
              ),
            if (x.totals.capitalized.amountMinor != 0)
              ExplainedFigure(
                label: l10n.loansCapitalizedLabel,
                money: x.totals.capitalized,
              ),
            if (x.totals.charges.amountMinor != 0)
              ExplainedFigure(
                label: l10n.loansChargesLabel,
                money: x.totals.charges,
              ),
            ExplainedFigure(
              label: l10n.loansFigRounding,
              money: x.totals.roundingDifference,
              math: mathOf(l10n, ex, LoanExplanationFigure.roundingDifference),
            ),
            if (x.terms.processingFee != null)
              ExplainedFigure(
                label: l10n.loansFeeLabel,
                money: x.terms.processingFee!,
              ),
            if (x.method == LoanDetailMethod.lenderSchedule)
              ExplainedFigure(
                label: l10n.loansFigLenderDifference,
                text: l10n.loansSeeSchedule,
                math: mathOf(l10n, ex, LoanExplanationFigure.lenderDifference),
              ),
          ],
        ),
        if (noCost != null) ...<Widget>[
          gap,
          SectionCard(
            children: <Widget>[NoCostFigures(noCost: noCost, explanations: ex)],
          ),
        ],
        if (x.cardPurchase case final LoanCardPurchase purchase) ...<Widget>[
          gap,
          _CardPurchase(purchase: purchase),
        ],
        gap,
        _AccountCheck(loan: x),
        if (!archived) ...<Widget>[gap, _Actions(loan: x)],
        gap,
        _Events(loan: x, events: events),
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(
            l10n.loansNotAdvice,
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ),
      ],
    );
  }
}

/// A card EMI's purchase (Credit Card Manager): the card (opens it), the
/// purchase date, amount and description, and the kind of EMI.
class _CardPurchase extends StatelessWidget {
  const _CardPurchase({required this.purchase});

  final LoanCardPurchase purchase;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final LoanCardPurchase p = purchase;
    return SectionCard(
      title: l10n.loansCardPurchaseTitle,
      children: <Widget>[
        ListTile(
          leading: ExcludeSemantics(
            child: CircleAvatar(
              backgroundColor: Theme.of(context)
                  .colorScheme
                  .surfaceContainerHigh,
              foregroundColor: Theme.of(context).colorScheme.onSurfaceVariant,
              child: const Icon(Icons.credit_card_outlined),
            ),
          ),
          title: Text(p.cardName),
          subtitle: Text(l10n.loansCardPurchaseCard),
          trailing: const Icon(Icons.chevron_right),
          onTap: () => context.push(AppRoutes.creditCard(p.cardId)),
        ),
        DetailRow(
          label: l10n.loansCardPurchaseDate,
          value: LocalDates.display(p.purchaseOn, locale: locale),
        ),
        DetailRow(
          label: l10n.loansCardPurchaseAmount,
          child: MoneyText(p.amount),
        ),
        if ((p.description ?? '').isNotEmpty)
          DetailRow(label: l10n.descriptionLabel, value: p.description),
        DetailRow(
          label: l10n.loansCardPurchaseKind,
          value: p.kind == LoanCardPurchaseKind.noCost
              ? l10n.cardsEmiNoCost
              : l10n.cardsEmiStandard,
        ),
      ],
    );
  }
}

/// "Schedule says ₹X, account says ₹Y": the ledger is the truth. When they
/// differ, both are shown and the existing balance-adjustment flow is
/// offered with the target balance the API gives (Montra never adjusts by
/// itself). A card EMI is not compared: the card's balance holds other
/// spending too.
class _AccountCheck extends ConsumerWidget {
  const _AccountCheck({required this.loan});

  final LoanDetail loan;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final LoanAccountCheck a = loan.account;
    final List<LoanExplanation> ex = loan.explanations;
    if (loan.cardPurchase != null) {
      return SectionCard(
        title: l10n.loansAccountCheckTitle,
        children: <Widget>[
          ExplainedFigure(
            label: l10n.loansScheduleSays,
            money: a.scheduleOutstanding,
          ),
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(l10n.loansCardAccountNotCompared),
          ),
        ],
      );
    }
    return SectionCard(
      title: l10n.loansAccountCheckTitle,
      children: <Widget>[
        ExplainedFigure(
          label: l10n.loansScheduleSays,
          money: a.scheduleOutstanding,
        ),
        ExplainedFigure(
          label: l10n.loansAccountSays(a.accountName),
          money: a.accountOwed,
        ),
        if (a.loansOnAccount > 1)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(l10n.loansSharedAccount(a.loansOnAccount)),
          ),
        if (a.matches)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(l10n.loansAccountMatches),
          )
        else ...<Widget>[
          ExplainedFigure(
            label: l10n.loansFigAccountDifference,
            money: a.difference,
            math: mathOf(l10n, ex, LoanExplanationFigure.accountDifference),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(l10n.loansAccountDiffersBody),
          ),
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: OutlinedButton.icon(
              onPressed: () => context.push(
                AppRoutes.adjustAccount(
                  a.accountId,
                  target: a.adjustTargetBalance.amount,
                ),
              ),
              icon: const Icon(Icons.tune),
              label: Text(l10n.loansAdjustAccount),
            ),
          ),
        ],
      ],
    );
  }
}

class _Actions extends ConsumerWidget {
  const _Actions({required this.loan});

  final LoanDetail loan;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final LoanDetail x = loan;
    final bool closed = x.state == LoanDetailState.closed;
    Widget tile(IconData icon, String label, String route, {String? sub}) =>
        ListTile(
          leading: ExcludeSemantics(
            child: CircleAvatar(
              backgroundColor: Theme.of(context)
                  .colorScheme
                  .surfaceContainerHigh,
              foregroundColor: Theme.of(context).colorScheme.onSurfaceVariant,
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
        tile(
          Icons.table_rows_outlined,
          l10n.loansScheduleTitle,
          AppRoutes.loanSchedule(x.id),
        ),
        if (!closed)
          tile(
            Icons.science_outlined,
            l10n.loansWhatIfTitle,
            AppRoutes.loanWhatIf(x.id),
            sub: l10n.loansWhatIfSub,
          ),
        if (!closed)
          ListTile(
            leading: ExcludeSemantics(
              child: CircleAvatar(
                backgroundColor: Theme.of(context)
                    .colorScheme
                    .surfaceContainerHigh,
                foregroundColor: Theme.of(context).colorScheme.onSurfaceVariant,
                child: const Icon(Icons.edit_calendar_outlined),
              ),
            ),
            title: Text(l10n.loansRecordChange),
            subtitle: Text(l10n.loansRecordChangeSub),
            trailing: const Icon(Icons.chevron_right),
            onTap: () async {
              final String? kind = await showOptionSheet<String>(
                context,
                title: l10n.loansRecordChange,
                options: <SheetOption<String>>[
                  for (final String k in <String>[
                    'prepayment',
                    'rate_change',
                    'moratorium',
                    'foreclosure',
                  ])
                    SheetOption<String>(
                      value: k,
                      label: eventKindLabel(l10n, k),
                      icon: eventKindIcon(k),
                    ),
                ],
              );
              if (kind != null && context.mounted) {
                await context.push(AppRoutes.loanRecordEvent(x.id, kind));
              }
            },
          ),
        tile(
          Icons.link,
          l10n.loansMatchTitle,
          AppRoutes.loanMatch(x.id),
          sub: x.unlinkedPast > 0 ? l10n.loansMatchPast(x.unlinkedPast) : null,
        ),
        tile(
          Icons.receipt_long_outlined,
          l10n.loansYearsTitle,
          AppRoutes.loanYears(x.id),
        ),
        tile(
          Icons.history,
          l10n.loansTimelineTitle,
          AppRoutes.loanTimeline(x.id),
        ),
        tile(
          Icons.route_outlined,
          l10n.loansPlannerTitle,
          AppRoutes.loansPlanner,
        ),
      ],
    );
  }
}

/// Events: prepayments, rate changes, moratoriums and foreclosures, with
/// confirm (a planned prepayment was made) and void (kept as history).
class _Events extends ConsumerWidget {
  const _Events({required this.loan, required this.events});

  final LoanDetail loan;
  final List<LoanEvent> events;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String numbers = numberLocaleOf(context, ref);
    final bool archived = loan.state == LoanDetailState.archived;
    return SectionCard(
      title: l10n.loansEventsTitle,
      children: <Widget>[
        if (events.isEmpty)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(
              l10n.loansEventsEmpty,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        for (final LoanEvent e in events)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.sm,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Wrap(
                  spacing: Insets.sm,
                  runSpacing: Insets.xs,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: <Widget>[
                    ExcludeSemantics(child: Icon(eventKindIcon(e.kind.json))),
                    Text(
                      eventKindLabel(l10n, e.kind.json),
                      style: Theme.of(context).textTheme.titleSmall,
                    ),
                    Builder(
                      builder: (BuildContext context) {
                        final (String s, StatusTone t) = eventStatusLabel(
                          l10n,
                          e.status.json,
                        );
                        return StatusLabel(text: s, tone: t);
                      },
                    ),
                  ],
                ),
                Text(
                  <String>[
                    if (e.onValue != null)
                      LocalDates.display(e.onValue!, locale: locale),
                    if (e.fromInstallment != null)
                      l10n.loansEventFrom(e.fromInstallment!),
                    if (e.amount != null)
                      e.monthly
                          ? l10n.loansEventMonthly(
                              formatMoneyText(e.amount!, numbers),
                            )
                          : formatMoneyText(e.amount!, numbers),
                    if (e.annualRate != null) ratePercentText(e.annualRate!),
                    if (e.months != null) l10n.loansMonthsCount(e.months!),
                    if (e.mode != null) eventModeLabel(l10n, e.mode!.json),
                    if (e.interest == LoanEventInterest.pay)
                      l10n.loansMoratoriumPay,
                    if (e.interest == LoanEventInterest.capitalize)
                      l10n.loansMoratoriumCapitalize,
                  ].where((String s) => s.isNotEmpty).join(' · '),
                ),
                if ((e.note ?? '').isNotEmpty) Text(e.note!),
                if (e.voidReason != null)
                  Text(l10n.loansVoidReasonShown(e.voidReason!)),
                if (!archived && e.status != LoanEventStatus.voided)
                  Wrap(
                    spacing: Insets.sm,
                    children: <Widget>[
                      if (e.status == LoanEventStatus.planned && !e.monthly)
                        TextButton(
                          onPressed: () => runLoanAction(
                            context,
                            ref,
                            loan.id,
                            () => ref
                                .read(loanProvider(loan.id).notifier)
                                .confirmEvent(e.id),
                            done: l10n.loansEventConfirmed,
                          ),
                          child: Text(l10n.loansEventConfirm),
                        ),
                      TextButton(
                        onPressed: () => _void(context, ref, e),
                        child: Text(l10n.loansEventVoid),
                      ),
                    ],
                  ),
              ],
            ),
          ),
      ],
    );
  }

  Future<void> _void(BuildContext context, WidgetRef ref, LoanEvent e) async {
    final AppLocalizations l10n = context.l10n;
    final String? reason = await showDialog<String>(
      context: context,
      builder: (BuildContext context) => const _VoidDialog(),
    );
    if (reason == null || !context.mounted) {
      return;
    }
    await runLoanAction(
      context,
      ref,
      loan.id,
      () => ref
          .read(loanProvider(loan.id).notifier)
          .voidEvent(e.id, reason: reason.isEmpty ? null : reason),
      done: l10n.loansEventVoided,
    );
  }
}

class _VoidDialog extends StatefulWidget {
  const _VoidDialog();

  @override
  State<_VoidDialog> createState() => _VoidDialogState();
}

class _VoidDialogState extends State<_VoidDialog> {
  final TextEditingController _reason = TextEditingController();

  @override
  void dispose() {
    _reason.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return AlertDialog(
      title: Text(l10n.loansVoidTitle),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.loansVoidBody),
            const SizedBox(height: Insets.md),
            TextField(
              controller: _reason,
              maxLength: 500,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.loansVoidReason),
              ),
            ),
          ],
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.actionCancel),
        ),
        FilledButton(
          onPressed: () => Navigator.of(context).pop(_reason.text.trim()),
          child: Text(l10n.loansEventVoid),
        ),
      ],
    );
  }
}

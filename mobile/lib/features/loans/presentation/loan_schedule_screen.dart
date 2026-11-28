import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/loans/application/loans_providers.dart';
import 'package:montra_mobile/features/loans/presentation/explained_figure.dart';
import 'package:montra_mobile/features/loans/presentation/loans_widgets.dart';
import 'package:montra_mobile/features/loans/presentation/schedule_rows.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_filter.dart';
import 'package:montra_mobile/features/transactions/presentation/transaction_picker.dart';

/// A loan's schedule: every row with its status today (upcoming, due,
/// paid, partly paid, overdue, skipped), linked payments with unlink, and
/// "Link a payment" for rows that ask for one. A lender schedule shows
/// Montra's formula next to each row. Linking never changes a balance.
class LoanScheduleScreen extends ConsumerWidget {
  /// Creates the screen for [loanId].
  const LoanScheduleScreen({required this.loanId, super.key});

  /// The loan.
  final String loanId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<LoanSchedule> schedule = ref.watch(
      loanScheduleProvider(loanId),
    );
    final LoanDetail? loan = ref.watch(loanProvider(loanId)).value;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.loansScheduleTitle)),
      body: LoanValueView<LoanSchedule>(
        value: schedule,
        onRetry: () => ref.invalidate(loanScheduleProvider(loanId)),
        loadingLabel: l10n.loansScheduleLoading,
        isEmpty: (LoanSchedule s) => s.rows.isEmpty,
        empty: MessageStateView(
          icon: Icons.table_rows_outlined,
          title: l10n.loansScheduleEmpty,
        ),
        data: (LoanSchedule s) => RefreshIndicator(
          onRefresh: () async {
            ref.invalidate(loanScheduleProvider(loanId));
            try {
              await ref.read(loanScheduleProvider(loanId).future);
            } on Object {
              // Shown by the state.
            }
          },
          child: ListView.builder(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.fromLTRB(
              Insets.sm,
              Insets.sm,
              Insets.sm,
              Insets.xl,
            ),
            itemCount: s.rows.length + 1,
            itemBuilder: (BuildContext context, int i) {
              if (i == 0) {
                return _Header(schedule: s);
              }
              return _Row(
                loanId: loanId,
                row: s.rows[i - 1],
                currency: s.currency,
                formula: rowInterestFormula(s.explanations),
                canLink:
                    loan != null &&
                    loan.state != LoanDetailState.archived &&
                    loan.state != LoanDetailState.closed,
              );
            },
          ),
        ),
      ),
    );
  }
}

class _Header extends StatelessWidget {
  const _Header({required this.schedule});

  final LoanSchedule schedule;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final LoanSchedule s = schedule;
    final List<LoanExplanation> ex = s.explanations;
    final LoanLenderSummary? lender = s.lender;
    return SectionCard(
      title: s.method == LoanScheduleMethod.lenderSchedule
          ? l10n.loansMethodLender
          : l10n.loansMethodFormula,
      children: <Widget>[
        ExplainedFigure(
          label: l10n.loansFigTotalInterest,
          money: s.totals.interest,
          math: mathOf(l10n, ex, LoanExplanationFigure.totalInterest),
        ),
        ExplainedFigure(
          label: l10n.loansFigTotalPaid,
          money: s.totals.paid,
          math: mathOf(l10n, ex, LoanExplanationFigure.totalPaid),
        ),
        ExplainedFigure(
          label: l10n.loansScheduledPrincipal,
          money: s.totals.principal,
        ),
        ExplainedFigure(
          label: l10n.loansFigRounding,
          money: s.totals.roundingDifference,
          math: mathOf(l10n, ex, LoanExplanationFigure.roundingDifference),
        ),
        if (lender != null) ...<Widget>[
          ExplainedFigure(
            label: l10n.loansInLenderInterest,
            money: lender.lenderInterest,
          ),
          ExplainedFigure(
            label: l10n.loansInFormulaInterest,
            money: lender.formulaInterest,
          ),
          ExplainedFigure(
            label: l10n.loansFigLenderDifference,
            money: lender.difference,
            math: mathOf(l10n, ex, LoanExplanationFigure.lenderDifference),
          ),
          DetailRow(
            label: l10n.loansLenderRowsDiffering,
            value: '${lender.rowsDiffering}',
          ),
          if (lender.principalDifference.amountMinor != 0)
            ExplainedFigure(
              label: l10n.loansLenderPrincipalDifference,
              money: lender.principalDifference,
            ),
        ],
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(
            l10n.loansLinkNeverChangesBalance,
            style: Theme.of(context).textTheme.bodySmall,
          ),
        ),
      ],
    );
  }
}

class _Row extends ConsumerWidget {
  const _Row({
    required this.loanId,
    required this.row,
    required this.currency,
    required this.formula,
    required this.canLink,
  });

  final String loanId;
  final LoanInstallment row;
  final String currency;
  final String? formula;
  final bool canLink;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String numbers = numberLocaleOf(context, ref);
    final LoanInstallment r = row;
    final LoanFormulaRow? f = r.formula;
    final bool payable =
        r.status != LoanInstallmentStatus.skipped &&
        r.status != LoanInstallmentStatus.paid &&
        r.installment.amountMinor > 0;
    return ScheduleRowCard(
      row: RowFigures.ofInstallment(r),
      formula: formula,
      status: InstallmentStatusChip(r.status.json),
      children: <Widget>[
        if (r.paidAmount.amountMinor != 0)
          DetailRow(
            label: l10n.loansPaidAmount,
            child: MoneyText(r.paidAmount),
          ),
        if (r.paidBeforeTracking)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(l10n.loansPaidBeforeTracking),
          ),
        if (f != null)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.xs,
            ),
            child: Text(
              f.missing
                  ? l10n.loansFormulaMissing
                  : l10n.loansFormulaRow(
                      f.installment == null
                          ? '—'
                          : formatMoneyText(f.installment!, numbers),
                      formatMoneyText(f.installmentDiff, numbers),
                      formatMoneyText(f.interestDiff, numbers),
                    ),
            ),
          ),
        for (final LoanLink link in r.links)
          ListTile(
            dense: true,
            leading: ExcludeSemantics(
              child: CircleAvatar(
                backgroundColor: Theme.of(context)
                    .colorScheme
                    .surfaceContainerHigh,
                foregroundColor: Theme.of(context).colorScheme.onSurfaceVariant,
                child: const Icon(Icons.link),
              ),
            ),
            title: Text(
              link.merchantName ?? link.description ?? l10n.loansLinkedPayment,
            ),
            subtitle: Text(
              <String>[
                LocalDates.display(link.localDate, locale: locale),
                formatMoneyText(link.amount, numbers),
                if (!link.counts) l10n.loansLinkNotCounting,
              ].join(' · '),
            ),
            trailing: canLink
                ? IconButton(
                    tooltip: l10n.loansUnlink,
                    icon: const Icon(Icons.link_off),
                    onPressed: () => _unlink(context, ref, link),
                  )
                : null,
          ),
        if (canLink && payable)
          Align(
            alignment: AlignmentDirectional.centerStart,
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
              child: TextButton.icon(
                onPressed: () => _link(context, ref),
                icon: const Icon(Icons.add_link),
                label: Text(l10n.loansLinkPayment(r.number)),
              ),
            ),
          ),
      ],
    );
  }

  Future<void> _unlink(
    BuildContext context,
    WidgetRef ref,
    LoanLink link,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.loansUnlinkTitle,
      body: l10n.loansUnlinkBody(row.number),
      confirmLabel: l10n.loansUnlink,
    );
    if (!ok || !context.mounted) {
      return;
    }
    await ref.read(loanProvider(loanId).future);
    if (!context.mounted) {
      return;
    }
    await runLoanAction(
      context,
      ref,
      loanId,
      () => ref.read(loanProvider(loanId).notifier).unlink(link.id),
      done: l10n.loansUnlinked,
    );
  }

  Future<void> _link(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final TransactionDto? tx = await showTransactionPicker(
      context,
      filter: TransactionFilter(currency: currency),
      title: l10n.loansLinkPickTitle(row.number),
    );
    if (tx == null || !context.mounted) {
      return;
    }
    final String? amount = await showDialog<String>(
      context: context,
      builder: (BuildContext context) =>
          _LinkAmountDialog(number: row.number, currency: currency),
    );
    if (amount == null || !context.mounted) {
      return;
    }
    await ref.read(loanProvider(loanId).future);
    if (!context.mounted) {
      return;
    }
    final LoanLinkInput input = LoanLinkInput(
      installmentNumber: row.number,
      transactionId: tx.id,
      amount: amount.isEmpty ? null : amount,
      source: LoanLinkInputSource.manual,
    );
    await runLoanAction(
      context,
      ref,
      loanId,
      () => ref.read(loanProvider(loanId).notifier).link(<LoanLinkInput>[
        input,
      ], key: Idempotency.generateKey()),
      done: l10n.loansLinked(row.number),
    );
  }
}

/// Asks how much of a payment counts for an EMI (empty: as much as it
/// covers). Returns the exact amount string, '' for the default, or null
/// when cancelled.
class _LinkAmountDialog extends ConsumerStatefulWidget {
  const _LinkAmountDialog({required this.number, required this.currency});

  final int number;
  final String currency;

  @override
  ConsumerState<_LinkAmountDialog> createState() => _LinkAmountDialogState();
}

class _LinkAmountDialogState extends ConsumerState<_LinkAmountDialog> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _amount = TextEditingController();

  @override
  void dispose() {
    _amount.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return AlertDialog(
      title: Text(l10n.loansLinkConfirmTitle(widget.number)),
      content: Form(
        key: _form,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(l10n.loansLinkConfirmBody),
              const SizedBox(height: Insets.md),
              AmountField(
                controller: _amount,
                label: l10n.optionalLabel(l10n.loansLinkAmount),
                helperText: l10n.loansLinkAmountHelp,
                currency: widget.currency,
                isRequired: false,
              ),
            ],
          ),
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.actionCancel),
        ),
        FilledButton(
          onPressed: () {
            if (!(_form.currentState?.validate() ?? false)) {
              return;
            }
            final String text = _amount.text.trim();
            final String? value = text.isEmpty
                ? ''
                : readAmount(
                    context,
                    ref,
                    text,
                    currency: widget.currency,
                  ).value;
            if (value != null) {
              Navigator.of(context).pop(value);
            }
          },
          child: Text(l10n.loansLinkConfirm),
        ),
      ],
    );
  }
}

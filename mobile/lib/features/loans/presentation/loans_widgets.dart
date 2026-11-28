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
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/loans/application/loans_providers.dart';
import 'package:montra_mobile/features/loans/domain/loans_codes.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';
import 'package:montra_mobile/features/loans/presentation/explained_figure.dart';

/// Runs a change of loan [loanId] and tells the person how it went: a
/// stale version reloads the loan and says so, any other failure is shown
/// in a loan's words. Returns whether it succeeded.
Future<bool> runLoanAction(
  BuildContext context,
  WidgetRef ref,
  String loanId,
  Future<Object?> Function() action, {
  String? done,
}) async {
  final AppLocalizations l10n = context.l10n;
  try {
    await action();
    if (context.mounted && done != null) {
      showSnack(context, done);
    }
    return true;
  } on Object catch (error) {
    if (isVersionConflict(error)) {
      await ref.read(loanProvider(loanId).notifier).reload();
    }
    if (context.mounted) {
      showSnack(context, loansError(l10n, error));
    }
    return false;
  }
}

/// [AsyncValueView] for a loan's screens: a 404 (a loan that does not exist
/// or is someone else's) shows [LoanNotFoundView] instead of a retry.
class LoanValueView<T> extends StatelessWidget {
  /// Creates the view.
  const LoanValueView({
    required this.value,
    required this.data,
    required this.onRetry,
    this.isEmpty,
    this.empty,
    this.loadingLabel,
    super.key,
  });

  /// The value to render.
  final AsyncValue<T> value;

  /// Builds the data state.
  final Widget Function(T data) data;

  /// Retries after an error.
  final VoidCallback onRetry;

  /// Whether the data counts as empty.
  final bool Function(T data)? isEmpty;

  /// The empty state.
  final Widget? empty;

  /// Loading label.
  final String? loadingLabel;

  @override
  Widget build(BuildContext context) {
    final AsyncValue<T> v = value;
    if (v is AsyncError<T> && !v.isLoading && isLoanNotFound(v.error)) {
      return const LoanNotFoundView();
    }
    return AsyncValueView<T>(
      value: v,
      data: data,
      onRetry: onRetry,
      isEmpty: isEmpty,
      empty: empty,
      loadingLabel: loadingLabel,
    );
  }
}

/// A loan that does not exist or is someone else's (the API answers 404
/// for both), with the way back to the list.
class LoanNotFoundView extends StatelessWidget {
  /// Creates the view.
  const LoanNotFoundView({super.key});

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return MessageStateView(
      icon: Icons.search_off_outlined,
      title: l10n.loansNotFoundTitle,
      body: l10n.loansNotFoundBody,
      action: FilledButton(
        onPressed: () => context.go(AppRoutes.loans),
        child: Text(l10n.loansBackToList),
      ),
    );
  }
}

/// Leaves the current screen: back when there is a screen to go back to
/// (the usual case), otherwise to [fallback] (opened from a link).
void leaveTo(BuildContext context, String fallback) {
  if (context.canPop()) {
    context.pop();
  } else {
    context.go(fallback);
  }
}

/// An installment's status: icon and text, never color alone.
class InstallmentStatusChip extends StatelessWidget {
  /// Creates the chip for wire [status].
  const InstallmentStatusChip(this.status, {super.key});

  /// `upcoming`, `due`, `paid`, `partially_paid`, `overdue` or `skipped`.
  final String status;

  @override
  Widget build(BuildContext context) {
    final (String text, StatusTone tone, IconData icon) =
        installmentStatusLabel(context.l10n, status);
    return StatusLabel(text: text, tone: tone, icon: icon);
  }
}

/// Amounts in several currencies, one per line: currencies are never added
/// together.
class MoneyLines extends StatelessWidget {
  /// Creates the lines; [empty] shows when there are none.
  const MoneyLines(this.amounts, {this.style, this.empty, super.key});

  /// One amount per currency.
  final List<Money> amounts;

  /// Text style.
  final TextStyle? style;

  /// Text when there is nothing.
  final String? empty;

  @override
  Widget build(BuildContext context) {
    if (amounts.isEmpty) {
      return Text(empty ?? '—', style: style);
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        for (final Money m in amounts) MoneyText(m, style: style),
      ],
    );
  }
}

/// A loan in a list: lender, type, what the schedule says is owed, the EMI,
/// the next due installment and the debt-free date.
class LoanTile extends ConsumerWidget {
  /// Creates the tile.
  const LoanTile({required this.loan, required this.onTap, super.key});

  /// The loan.
  final Loan loan;

  /// Opens it.
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final String numbers = numberLocaleOf(context, ref);
    final LoanNextDue? next = loan.nextDue;
    final TextStyle? detail = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final (String state, StatusTone tone) = loanStateLabel(
      l10n,
      loan.state.json,
    );
    return Card(
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  ExcludeSemantics(
                    child: CircleAvatar(
                      backgroundColor: theme.colorScheme.surfaceContainerHigh,
                      foregroundColor: theme.colorScheme.onSurfaceVariant,
                      child: Icon(loanTypeIcon(loan.loanType.json)),
                    ),
                  ),
                  const SizedBox(width: Insets.sm + Insets.xs),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        Text(
                          loan.lenderLabel,
                          style: theme.textTheme.titleMedium,
                        ),
                        Text(
                          <String>[
                            loanTypeLabel(l10n, loan.loanType.json),
                            loan.accountName,
                          ].join(' · '),
                          style: theme.textTheme.bodyMedium?.copyWith(
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
              const SizedBox(height: Insets.sm + Insets.xs),
              Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                children: <Widget>[
                  if (loan.state != LoanState.active)
                    StatusLabel(text: state, tone: tone),
                  if (loan.overdueInstallments > 0)
                    StatusLabel(
                      text: l10n.loansOverdueCount(loan.overdueInstallments),
                      tone: StatusTone.caution,
                      icon: Icons.warning_amber_outlined,
                    ),
                  if (loan.method == LoanMethod.lenderSchedule)
                    StatusLabel(text: l10n.loansMethodLender),
                ],
              ),
              const SizedBox(height: Insets.sm),
              Text(
                l10n.loansTileOutstanding(
                  formatMoneyText(loan.outstanding, numbers),
                ),
                style: theme.textTheme.titleMedium,
              ),
              if (loan.state != LoanState.closed) ...<Widget>[
                const SizedBox(height: Insets.xs),
                Text(
                  l10n.loansTileEmi(formatMoneyText(loan.emi, numbers)),
                  style: detail,
                ),
                if (next != null)
                  Text(
                    l10n.loansTileNextDue(
                      next.number,
                      LocalDates.display(next.dueOn, locale: locale),
                      formatMoneyText(next.amount, numbers),
                    ),
                    style: detail,
                  ),
                Text(
                  l10n.loansTileDebtFree(
                    LocalDates.display(loan.endOn, locale: locale),
                  ),
                  style: detail,
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

/// Old and new schedules side by side (what-if, an event preview): EMI,
/// end date, installments, remaining and total interest, then the interest
/// saved, months saved and EMI change, each expanding to its formula.
class ComparisonView extends ConsumerWidget {
  /// Creates the view.
  const ComparisonView({required this.comparison, super.key});

  /// The API's comparison (never saved).
  final LoanComparison comparison;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final String numbers = numberLocaleOf(context, ref);
    final LoanComparison c = comparison;
    final List<LoanExplanation> ex = c.explanations;
    String money(Money m) => formatMoneyText(m, numbers);
    TableRow line(String label, String before, String after) => TableRow(
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(vertical: Insets.xs),
          child: Text(label, style: theme.textTheme.bodyMedium),
        ),
        Padding(
          padding: const EdgeInsets.all(Insets.xs),
          child: Text(before, textAlign: TextAlign.end),
        ),
        Padding(
          padding: const EdgeInsets.all(Insets.xs),
          child: Text(
            after,
            textAlign: TextAlign.end,
            style: const TextStyle(fontWeight: FontWeight.w600),
          ),
        ),
      ],
    );
    final String? estimate = c.estimate?.json;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        if (estimate != null)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: NoticeBanner(
              tone: NoticeTone.info,
              title: l10n.loansEstimateBadge,
              message: l10n.loansEstimateBecause(estimateLabel(l10n, estimate)),
            ),
          ),
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Table(
            columnWidths: const <int, TableColumnWidth>{
              0: FlexColumnWidth(1.3),
              1: FlexColumnWidth(),
              2: FlexColumnWidth(),
            },
            defaultVerticalAlignment: TableCellVerticalAlignment.middle,
            children: <TableRow>[
              TableRow(
                children: <Widget>[
                  const SizedBox.shrink(),
                  Text(
                    l10n.loansCompareBefore,
                    textAlign: TextAlign.end,
                    style: theme.textTheme.labelLarge,
                  ),
                  Text(
                    l10n.loansCompareAfter,
                    textAlign: TextAlign.end,
                    style: theme.textTheme.labelLarge,
                  ),
                ],
              ),
              line(l10n.loansFigEmi, money(c.before.emi), money(c.after.emi)),
              line(
                l10n.loansFigEndDate,
                LocalDates.display(c.before.endOn, locale: locale),
                LocalDates.display(c.after.endOn, locale: locale),
              ),
              line(
                l10n.loansCompareInstallments,
                '${c.before.installments}',
                '${c.after.installments}',
              ),
              line(
                l10n.loansCompareRemainingInterest,
                money(c.before.remainingInterest),
                money(c.after.remainingInterest),
              ),
              line(
                l10n.loansFigTotalInterest,
                money(c.before.totalInterest),
                money(c.after.totalInterest),
              ),
              line(
                l10n.loansFigTotalPaid,
                money(c.before.totalPaid),
                money(c.after.totalPaid),
              ),
            ],
          ),
        ),
        ExplainedFigure(
          label: l10n.loansFigInterestSaved,
          money: c.interestSaved,
          math: mathOf(l10n, ex, LoanExplanationFigure.interestSaved),
          estimate: estimate != null,
        ),
        ExplainedFigure(
          label: l10n.loansFigMonthsSaved,
          text: '${c.monthsSaved}',
          math: mathOf(l10n, ex, LoanExplanationFigure.monthsSaved),
          estimate: estimate != null,
        ),
        ExplainedFigure(
          label: l10n.loansFigEmiChange,
          money: c.emiChange,
          math: mathOf(l10n, ex, LoanExplanationFigure.emiChange),
          estimate: estimate != null,
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(
            l10n.loansCompareFrom(c.fromInstallment),
            style: theme.textTheme.bodySmall,
          ),
        ),
      ],
    );
  }
}

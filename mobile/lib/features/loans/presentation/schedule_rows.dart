import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';
import 'package:montra_mobile/features/loans/presentation/explained_figure.dart';

/// The figures of one schedule row, from a preview, a what-if or a stored
/// schedule.
@immutable
class RowFigures {
  /// Creates the figures.
  const RowFigures({
    required this.number,
    required this.dueOn,
    required this.kind,
    required this.opening,
    required this.installment,
    required this.interest,
    required this.interestExact,
    required this.principal,
    required this.prepayment,
    required this.closing,
    required this.annualRate,
    required this.capitalized,
    required this.charge,
  });

  /// A preview or what-if row.
  factory RowFigures.ofRow(LoanRow r) => RowFigures(
    number: r.number,
    dueOn: r.dueOn,
    kind: r.kind.json,
    opening: r.opening,
    installment: r.installment,
    interest: r.interest,
    interestExact: r.interestExact,
    principal: r.principal,
    prepayment: r.prepayment,
    closing: r.closing,
    annualRate: r.annualRate,
    capitalized: r.capitalized,
    charge: r.charge,
  );

  /// A stored schedule row.
  factory RowFigures.ofInstallment(LoanInstallment r) => RowFigures(
    number: r.number,
    dueOn: r.dueOn,
    kind: r.kind.json,
    opening: r.opening,
    installment: r.installment,
    interest: r.interest,
    interestExact: r.interestExact,
    principal: r.principal,
    prepayment: r.prepayment,
    closing: r.closing,
    annualRate: r.annualRate,
    capitalized: r.capitalized,
    charge: r.charge,
  );

  /// Installment number.
  final int number;

  /// Due date (`YYYY-MM-DD`).
  final String dueOn;

  /// Row kind (`installment`, `final`, …).
  final String kind;

  /// Opening balance.
  final Money opening;

  /// What is due.
  final Money installment;

  /// Interest (rounded half away from zero).
  final Money interest;

  /// Interest before rounding (major units, 6 more decimals).
  final String interestExact;

  /// Principal repaid.
  final Money principal;

  /// Prepaid after this installment.
  final Money prepayment;

  /// Closing balance.
  final Money closing;

  /// The rate this row's interest used.
  final String annualRate;

  /// Moratorium interest added to the principal.
  final Money capitalized;

  /// Foreclosure charge.
  final Money charge;
}

/// One schedule row: number, due date, what is due, and a breakdown whose
/// interest expands to its exact value and rounding. [trailing] adds a
/// status chip or link actions.
class ScheduleRowCard extends ConsumerWidget {
  /// Creates the card.
  const ScheduleRowCard({
    required this.row,
    this.formula,
    this.status,
    this.children = const <Widget>[],
    super.key,
  });

  /// The row.
  final RowFigures row;

  /// The schedule's `row_interest` formula, when it sent one.
  final String? formula;

  /// A status chip.
  final Widget? status;

  /// More content (linked payments, the lender's difference, actions).
  final List<Widget> children;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final String numbers = numberLocaleOf(context, ref);
    final String? kind = rowKindLabel(l10n, row.kind);
    String m(Money x) => formatMoneyText(x, numbers);
    final bool hasPrepayment = row.prepayment.amountMinor != 0;
    final bool hasCapitalized = row.capitalized.amountMinor != 0;
    final bool hasCharge = row.charge.amountMinor != 0;
    return Card(
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: Insets.sm),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  Text(
                    l10n.loansRowTitle(
                      row.number,
                      LocalDates.display(row.dueOn, locale: locale),
                    ),
                    style: theme.textTheme.titleSmall,
                  ),
                  ?status,
                  if (kind != null)
                    Text(kind, style: theme.textTheme.bodySmall),
                ],
              ),
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(
                Insets.md,
                Insets.xs,
                Insets.md,
                0,
              ),
              child: Text(
                <String>[
                  l10n.loansRowDue(m(row.installment)),
                  l10n.loansRowPrincipal(m(row.principal)),
                  l10n.loansRowClosing(m(row.closing)),
                  if (hasPrepayment) l10n.loansRowPrepaid(m(row.prepayment)),
                  if (hasCapitalized)
                    l10n.loansRowCapitalized(m(row.capitalized)),
                  if (hasCharge) l10n.loansRowCharge(m(row.charge)),
                ].join(' · '),
              ),
            ),
            ExplainedFigure(
              label: l10n.loansRowInterest,
              money: row.interest,
              math: FigureMath.rowInterest(
                l10n,
                opening: row.opening.amount,
                annualRate: row.annualRate,
                interestExact: row.interestExact,
                interest: row.interest.amount,
                formula: formula,
              ),
            ),
            ...children,
          ],
        ),
      ),
    );
  }
}

/// The schedule's `row_interest` formula, if it sent one.
String? rowInterestFormula(List<LoanExplanation> explanations) =>
    explanationOf(explanations, LoanExplanationFigure.rowInterest)?.formula;

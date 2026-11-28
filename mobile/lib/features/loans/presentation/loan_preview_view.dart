import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/features/loans/presentation/explained_figure.dart';
import 'package:montra_mobile/features/loans/presentation/schedule_rows.dart';

/// The schedule a loan's terms give, before anything is saved: EMI, total
/// interest, total paid, end date, the rounding difference, a no-cost
/// EMI's real cost, and every row. Each figure expands to its formula.
class LoanPreviewView extends StatefulWidget {
  /// Creates the view.
  const LoanPreviewView({required this.preview, super.key});

  /// The API's preview.
  final LoanPreview preview;

  @override
  State<LoanPreviewView> createState() => _LoanPreviewViewState();
}

class _LoanPreviewViewState extends State<LoanPreviewView> {
  static const int _firstRows = 12;
  bool _rows = false;
  bool _allRows = false;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final LoanPreview p = widget.preview;
    final List<LoanExplanation> ex = p.explanations;
    final LoanNoCost? noCost = p.noCost;
    final List<LoanRow> rows = _allRows
        ? p.rows
        : p.rows.take(_firstRows).toList();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        ExplainedFigure(
          label: l10n.loansFigEmi,
          money: p.emi,
          math: mathOf(l10n, ex, LoanExplanationFigure.emi),
        ),
        ExplainedFigure(
          label: l10n.loansTenureLabel,
          text: l10n.loansMonthsCount(p.tenureMonths),
          math: mathOf(l10n, ex, LoanExplanationFigure.tenureFromEmi),
        ),
        ExplainedFigure(
          label: l10n.loansFigTotalInterest,
          money: p.totals.interest,
          math: mathOf(l10n, ex, LoanExplanationFigure.totalInterest),
        ),
        ExplainedFigure(
          label: l10n.loansFigTotalPaid,
          money: p.totals.paid,
          math: mathOf(l10n, ex, LoanExplanationFigure.totalPaid),
        ),
        ExplainedFigure(
          label: l10n.loansFirstDueLabel,
          text: LocalDates.display(p.firstDueOn, locale: locale),
        ),
        ExplainedFigure(
          label: l10n.loansFigEndDate,
          text: LocalDates.display(p.endOn, locale: locale),
          math: mathOf(l10n, ex, LoanExplanationFigure.endDate),
        ),
        ExplainedFigure(
          label: l10n.loansFigRounding,
          money: p.totals.roundingDifference,
          math: mathOf(l10n, ex, LoanExplanationFigure.roundingDifference),
        ),
        if (noCost != null) NoCostFigures(noCost: noCost, explanations: ex),
        if (p.pastDue > 0)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(l10n.loansPastDueNote(p.pastDue)),
          ),
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: TextButton.icon(
            onPressed: () => setState(() => _rows = !_rows),
            icon: Icon(_rows ? Icons.expand_less : Icons.table_rows_outlined),
            label: Text(
              _rows ? l10n.loansHideRows : l10n.loansShowRows(p.rows.length),
            ),
          ),
        ),
        if (_rows) ...<Widget>[
          for (final LoanRow r in rows)
            ScheduleRowCard(
              row: RowFigures.ofRow(r),
              formula: rowInterestFormula(ex),
            ),
          if (!_allRows && p.rows.length > _firstRows)
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton(
                onPressed: () => setState(() => _allRows = true),
                child: Text(l10n.loansShowAllRows(p.rows.length)),
              ),
            ),
        ],
      ],
    );
  }
}

/// A no-cost EMI: the item price, what the lender financed, the upfront
/// discount and the real cost (processing fee plus GST).
class NoCostFigures extends StatelessWidget {
  /// Creates the figures.
  const NoCostFigures({
    required this.noCost,
    required this.explanations,
    super.key,
  });

  /// The no-cost figures.
  final LoanNoCost noCost;

  /// How they are calculated.
  final List<LoanExplanation> explanations;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final List<LoanExplanation> ex = explanations;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            Insets.md,
            Insets.md,
            0,
          ),
          child: Text(
            l10n.loansNoCostTitle,
            style: Theme.of(context).textTheme.titleSmall,
          ),
        ),
        ExplainedFigure(label: l10n.loansNoCostPrice, money: noCost.price),
        ExplainedFigure(
          label: l10n.loansFigFinanced,
          money: noCost.financed,
          math: mathOf(l10n, ex, LoanExplanationFigure.financedAmount),
        ),
        ExplainedFigure(
          label: l10n.loansFigNoCostDiscount,
          money: noCost.discount,
          math: mathOf(l10n, ex, LoanExplanationFigure.noCostDiscount),
        ),
        ExplainedFigure(
          label: l10n.loansFigRealCost,
          money: noCost.realCost,
          math: mathOf(l10n, ex, LoanExplanationFigure.realCost),
        ),
      ],
    );
  }
}

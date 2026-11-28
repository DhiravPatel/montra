import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';

/// One input of a formula: what it is, its symbol and its exact value.
@immutable
class FigureInput {
  /// Creates the input.
  const FigureInput({
    required this.label,
    required this.symbol,
    required this.value,
  });

  /// What the input is, in words.
  final String label;

  /// Its symbol in the formula (`P`, `r`, `n` …).
  final String symbol;

  /// Its exact value as the server sent it (major units, a percent, a date
  /// or a count).
  final String value;
}

/// How a figure is calculated: the formula, its inputs, the exact value
/// before rounding, the result as shown, the rounding rule and, for an
/// estimate, the assumption it rests on. Built from the API's
/// `explanations[]` ([FigureMath.of]) or a schedule row's `interest_exact`
/// ([FigureMath.rowInterest]); nothing is computed on the device.
@immutable
class FigureMath {
  /// Creates the explanation.
  const FigureMath({
    required this.formula,
    required this.inputs,
    required this.result,
    required this.rounding,
    this.exact,
    this.estimate,
  });

  /// The API's explanation of a figure in the person's language.
  factory FigureMath.of(AppLocalizations l10n, LoanExplanation e) => FigureMath(
    formula: e.formula,
    inputs: <FigureInput>[
      for (final LoanExplainInput i in e.inputs)
        FigureInput(
          label: explainInputLabel(l10n, i.key),
          symbol: i.symbol,
          value: i.value,
        ),
    ],
    result: e.result,
    exact: e.exact,
    rounding: roundingLabel(l10n, e.rounding),
    estimate: e.estimate == null ? null : estimateLabel(l10n, e.estimate!.json),
  );

  /// A schedule row's interest: `round(opening × r)` with the row's
  /// unrounded value from the API. [formula] is the schedule's own
  /// `row_interest` formula when it sent one.
  factory FigureMath.rowInterest(
    AppLocalizations l10n, {
    required String opening,
    required String annualRate,
    required String interestExact,
    required String interest,
    String? formula,
  }) => FigureMath(
    formula: formula ?? 'round(B × r), r = R ÷ 12 ÷ 100',
    inputs: <FigureInput>[
      FigureInput(label: l10n.loansInOpening, symbol: 'B', value: opening),
      FigureInput(
        label: l10n.loansInAnnualRate,
        symbol: 'R',
        value: annualRate,
      ),
    ],
    result: interest,
    exact: interestExact,
    rounding: l10n.loansRoundHalfAway,
  );

  /// Symbolic formula.
  final String formula;

  /// Its inputs.
  final List<FigureInput> inputs;

  /// The figure as shown (major units, a date or a count).
  final String result;

  /// The value before rounding, when there is one.
  final String? exact;

  /// The rounding rule, in words.
  final String rounding;

  /// The assumption, when the figure is an estimate.
  final String? estimate;
}

/// A calculated figure that expands to show how it is calculated: its
/// formula, inputs, exact value and rounding (Wave 3 "calculations are
/// shown"). An estimate says so next to the value and names its
/// assumption.
///
/// Accessible: the row is one button for screen readers ("EMI, ₹10,000,
/// show how it is calculated", with its expanded state), every part is
/// text (no color-only meaning), text wraps at 200 % and nothing animates.
class ExplainedFigure extends ConsumerStatefulWidget {
  /// Creates the figure; give either [money] or [text] as its value.
  const ExplainedFigure({
    required this.label,
    this.money,
    this.text,
    this.math,
    this.estimate = false,
    this.initiallyExpanded = false,
    super.key,
  }) : assert(money != null || text != null, 'a value is required');

  /// What the figure is.
  final String label;

  /// The value as money (exact, from the API).
  final Money? money;

  /// The value as text (a date, a count, a percent).
  final String? text;

  /// How it is calculated; without it the row does not expand.
  final FigureMath? math;

  /// Label the value an estimate even when [math] names no assumption.
  final bool estimate;

  /// Start expanded.
  final bool initiallyExpanded;

  @override
  ConsumerState<ExplainedFigure> createState() => _ExplainedFigureState();
}

class _ExplainedFigureState extends ConsumerState<ExplainedFigure> {
  late bool _open = widget.initiallyExpanded;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = numberLocaleOf(context, ref);
    final Money? money = widget.money;
    final String shown = money == null
        ? widget.text!
        : formatMoneyText(money, locale);
    final String spoken = money == null
        ? widget.text!
        : moneySemantics(l10n, money, locale);
    final FigureMath? math = widget.math;
    final bool estimate = widget.estimate || math?.estimate != null;
    final String semantics = <String>[
      widget.label,
      spoken,
      if (estimate) l10n.loansEstimateBadge,
    ].join(', ');
    final Widget row = ConstrainedBox(
      constraints: const BoxConstraints(minHeight: 48),
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: Insets.md,
          vertical: Insets.sm,
        ),
        child: Wrap(
          alignment: WrapAlignment.spaceBetween,
          crossAxisAlignment: WrapCrossAlignment.center,
          spacing: Insets.md,
          runSpacing: Insets.xs,
          children: <Widget>[
            Text(
              widget.label,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            Wrap(
              crossAxisAlignment: WrapCrossAlignment.center,
              spacing: Insets.sm,
              runSpacing: Insets.xs,
              children: <Widget>[
                Text(shown, style: theme.textTheme.bodyLarge),
                if (estimate)
                  StatusLabel(
                    text: l10n.loansEstimateBadge,
                    icon: Icons.info_outline,
                  ),
                if (math != null)
                  Icon(
                    _open ? Icons.expand_less : Icons.calculate_outlined,
                    size: 20,
                  ),
              ],
            ),
          ],
        ),
      ),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        Semantics(
          button: math != null,
          expanded: math == null ? null : _open,
          label: semantics,
          hint: math == null
              ? null
              : _open
              ? l10n.loansExplainHide
              : l10n.loansExplainShow,
          excludeSemantics: true,
          child: math == null
              ? row
              : InkWell(
                  onTap: () => setState(() => _open = !_open),
                  child: row,
                ),
        ),
        if (math != null && _open) _MathPanel(math: math),
      ],
    );
  }
}

class _MathPanel extends StatelessWidget {
  const _MathPanel({required this.math});

  final FigureMath math;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TextStyle? label = theme.textTheme.labelLarge;
    final String? estimate = math.estimate;
    final String? exact = math.exact;
    return Container(
      margin: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.sm),
      padding: const EdgeInsets.all(Insets.md),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(16),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(l10n.loansExplainFormula, style: label),
          SelectableText(math.formula, style: theme.textTheme.bodyMedium),
          if (math.inputs.isNotEmpty) ...<Widget>[
            const SizedBox(height: Insets.sm),
            Text(l10n.loansExplainInputs, style: label),
            for (final FigureInput i in math.inputs)
              Padding(
                padding: const EdgeInsets.only(top: Insets.xs),
                child: Text(
                  l10n.loansExplainInputLine(i.label, i.symbol, i.value),
                ),
              ),
          ],
          if (exact != null) ...<Widget>[
            const SizedBox(height: Insets.sm),
            Text(l10n.loansExplainExact, style: label),
            SelectableText(exact),
          ],
          const SizedBox(height: Insets.sm),
          Text(l10n.loansExplainResult, style: label),
          SelectableText(math.result),
          const SizedBox(height: Insets.sm),
          Text(l10n.loansExplainRounding, style: label),
          Text(math.rounding),
          if (estimate != null) ...<Widget>[
            const SizedBox(height: Insets.sm),
            Text(l10n.loansEstimateBadge, style: label),
            Text(l10n.loansEstimateBecause(estimate)),
          ],
        ],
      ),
    );
  }
}

/// [explanations]' explanation of [figure] as [FigureMath], or null.
FigureMath? mathOf(
  AppLocalizations l10n,
  List<LoanExplanation> explanations,
  LoanExplanationFigure figure,
) {
  final LoanExplanation? e = explanationOf(explanations, figure);
  return e == null ? null : FigureMath.of(l10n, e);
}

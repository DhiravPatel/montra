import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/insights/domain/insight_explanations.dart';
import 'package:montra_mobile/features/insights/domain/insight_messages.dart';
import 'package:montra_mobile/features/insights/presentation/insight_widgets.dart';

/// The savings estimate of an insight (`savings`): what the figure claims,
/// the amounts for 1, 6 and 12 months, how it was calculated (inputs,
/// steps with their operations and ratios, result, rounding), the
/// assumptions and the trade-offs. Every amount is the server's exact
/// Money; nothing is recalculated or rounded on the device.
class InsightSavingsSection extends ConsumerWidget {
  /// Creates the section.
  const InsightSavingsSection(this.savings, {super.key});

  /// The estimate.
  final SavingsDto savings;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final String numberLocale = numberLocaleOf(context, ref);
    final SavingsCalculationDto calc = savings.calculation;
    return SectionCard(
      title: l10n.insightSavingsTitle,
      children: <Widget>[
        _SubHeading(savingsProjectionLabel(l10n, savings.projection)),
        for (final SavingsHorizonDto h in savings.horizon)
          DetailRow(
            label: l10n.insightHorizon(h.months),
            semanticsValue: formatMoneyText(h.amount, numberLocale),
            child: MoneyText(h.amount, style: theme.textTheme.titleMedium),
          ),
        _SubHeading(l10n.insightCalcTitle),
        if (calc.inputs.isNotEmpty) ...<Widget>[
          _Caption(l10n.insightCalcInputs),
          for (final SavingsInputDto input in calc.inputs)
            _InputRow(
              label: savingsInputLabel(l10n, input.code),
              detail: savingsInputDetail(
                l10n,
                input,
                locale: locale,
                numberLocale: numberLocale,
              ),
              amount: input.amount,
            ),
        ],
        if (calc.steps.isNotEmpty) ...<Widget>[
          _Caption(l10n.insightCalcSteps),
          for (final SavingsStepDto step in calc.steps)
            _StepRow(
              label:
                  '${savingsStepLabel(l10n, step.code)} · '
                  '${savingsOpLabel(l10n, step.op)}',
              expression: savingsStepExpression(l10n, step, numberLocale),
              result: step.result,
            ),
        ],
        if (calc.rates.isNotEmpty) ...<Widget>[
          _Caption(l10n.insightCalcRates),
          for (final SavingsRateDto rate in calc.rates)
            _Line(savingsRateExpression(rate, numberLocale)),
        ],
        DetailRow(
          label: l10n.insightCalcResult,
          semanticsValue: formatMoneyText(calc.result, numberLocale),
          child: MoneyText(calc.result, style: theme.textTheme.titleMedium),
        ),
        if (calc.rounding == SavingsCalculationDtoRounding.halfAwayFromZero)
          _Line(l10n.insightCalcRounding, small: true),
        if (savings.assumptions.isNotEmpty) ...<Widget>[
          _SubHeading(l10n.insightAssumptionsTitle),
          for (final CodedNoteDto note in savings.assumptions)
            _Bullet(savingsAssumptionText(l10n, note)),
        ],
        if (savings.tradeOffs.isNotEmpty) ...<Widget>[
          _SubHeading(l10n.insightTradeOffsTitle),
          for (final CodedNoteDto note in savings.tradeOffs)
            _Bullet(savingsTradeOffText(l10n, note, locale: locale)),
        ],
      ],
    );
  }
}

/// "Why you see this": the rule (insight kind and what its `rule_code`
/// checks), the time-of-year check when there is one (`seasonality`), the
/// period, kind and amounts, and every record the insight cites
/// (`evidence_refs`), each opening its screen where the app has one.
class InsightWhySection extends ConsumerWidget {
  /// Creates the section.
  const InsightWhySection(this.insight, {super.key});

  /// The insight.
  final InsightDto insight;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String numberLocale = numberLocaleOf(context, ref);
    final String? rule = insightRuleText(l10n, insight.ruleCode);
    final Object? rawAmounts = insight.evidence['amounts'];
    final Map<String, Money> amounts = InsightParams(
      rawAmounts is Map<String, Object?> ? rawAmounts : null,
    ).amounts;
    final SeasonalityDto? season = insight.seasonality;
    final InsightParams seasonParams = InsightParams(season?.params);
    final String? referenceMonths = season == null
        ? null
        : seasonalityReferenceMonths(season, locale);
    final List<EvidenceRefDto> refs =
        insight.evidenceRefs ?? const <EvidenceRefDto>[];
    final Map<EvidenceRefDtoType, int> seen = <EvidenceRefDtoType, int>{};
    return SectionCard(
      title: l10n.insightWhyTitle,
      children: <Widget>[
        DetailRow(
          label: l10n.insightWhyRuleName,
          value: insightSubtypeLabel(l10n, insight.subtype),
        ),
        _Line(rule ?? l10n.insightRuleUnknown),
        if (season != null) ...<Widget>[
          _SubHeading(l10n.insightSeasonTitle),
          _Line(seasonalityText(l10n, season, numberLocale: numberLocale)),
          if (seasonParams.money('compared') case final Money compared)
            DetailRow(
              label: l10n.insightSeasonCompared,
              semanticsValue: formatMoneyText(compared, numberLocale),
              child: MoneyText(compared),
            ),
          if (seasonParams.money('reference') case final Money reference)
            DetailRow(
              label: l10n.insightSeasonReference,
              semanticsValue: formatMoneyText(reference, numberLocale),
              child: MoneyText(reference),
            ),
          if (referenceMonths != null)
            DetailRow(
              label: l10n.insightSeasonReferenceMonths,
              value: referenceMonths,
            ),
        ],
        if (insight.periodStart case final String from)
          DetailRow(
            label: l10n.insightPeriod,
            value: LocalDates.displayRange(
              from,
              insight.periodEnd ?? from,
              locale: locale,
            ),
          ),
        DetailRow(
          label: l10n.insightKindLabel,
          value: insightKindLabel(l10n, insight.kind),
        ),
        for (final MapEntry<String, Money> e in amounts.entries)
          DetailRow(
            label: insightAmountLabel(l10n, e.key),
            child: MoneyText(e.value),
          ),
        if (refs.isNotEmpty) ...<Widget>[
          _SubHeading(l10n.insightEvidenceTitle),
          for (final EvidenceRefDto r in refs)
            _refRow(
              context,
              l10n,
              r,
              seen.update(r.typeValue, (int n) => n + 1, ifAbsent: () => 1),
            ),
        ],
        _Line(l10n.insightRulesNote, small: true),
      ],
    );
  }

  Widget _refRow(
    BuildContext context,
    AppLocalizations l10n,
    EvidenceRefDto r,
    int number,
  ) {
    final String label = l10n.insightRefNumbered(
      evidenceRefTypeLabel(l10n, r.typeValue),
      number,
    );
    final ({String route, bool tab})? target = evidenceRefRoute(r);
    if (target == null) {
      return DetailRow(label: label, value: l10n.insightRefNoLink);
    }
    return DetailRow(
      label: label,
      value: l10n.insightRefOpen,
      onTap: () => target.tab
          ? context.go(target.route)
          : context.push<Object?>(target.route),
    );
  }
}

class _SubHeading extends StatelessWidget {
  const _SubHeading(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(
      Insets.md,
      Insets.md,
      Insets.md,
      Insets.xs,
    ),
    child: Semantics(
      header: true,
      child: Text(text, style: Theme.of(context).textTheme.titleSmall),
    ),
  );
}

class _Caption extends StatelessWidget {
  const _Caption(this.text);

  final String text;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        Insets.md,
        Insets.sm,
        Insets.md,
        Insets.xs,
      ),
      child: Text(
        text,
        style: theme.textTheme.labelLarge?.copyWith(
          color: theme.colorScheme.onSurfaceVariant,
        ),
      ),
    );
  }
}

class _Line extends StatelessWidget {
  const _Line(this.text, {this.small = false});

  final String text;
  final bool small;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(
      horizontal: Insets.md,
      vertical: Insets.xs,
    ),
    child: Text(
      text,
      style: small ? Theme.of(context).textTheme.bodySmall : null,
    ),
  );
}

class _Bullet extends StatelessWidget {
  const _Bullet(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(
      horizontal: Insets.md,
      vertical: Insets.xs,
    ),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        const ExcludeSemantics(child: Text('•')),
        const SizedBox(width: Insets.sm),
        Expanded(child: Text(text)),
      ],
    ),
  );
}

/// One calculation input: its name, what it is about and its amount.
class _InputRow extends StatelessWidget {
  const _InputRow({
    required this.label,
    required this.detail,
    required this.amount,
  });

  final String label;
  final String? detail;
  final Money amount;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    return MergeSemantics(
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: Insets.md,
          vertical: Insets.xs,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Wrap(
              alignment: WrapAlignment.spaceBetween,
              spacing: Insets.md,
              runSpacing: Insets.xs,
              children: <Widget>[
                Text(label),
                MoneyText(amount, style: theme.textTheme.bodyLarge),
              ],
            ),
            if (detail case final String d)
              Text(
                d,
                style: theme.textTheme.bodySmall?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
          ],
        ),
      ),
    );
  }
}

/// One calculation step: its name and operation, the working with the
/// server's operands and ratio, and its result.
class _StepRow extends StatelessWidget {
  const _StepRow({
    required this.label,
    required this.expression,
    required this.result,
  });

  final String label;
  final String expression;
  final Money result;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    return MergeSemantics(
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: Insets.md,
          vertical: Insets.xs,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(
              label,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            Wrap(
              spacing: Insets.xs,
              runSpacing: Insets.xs,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: <Widget>[
                Text('$expression ='),
                MoneyText(result, style: theme.textTheme.bodyLarge),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/health_check/domain/health_check_display.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';

/// Opens a web path (IDs only) where a measure's input lives, when the app
/// has a screen for it.
void openHealthLink(BuildContext context, String link) {
  final String? route = appRouteForDeepLink(link);
  if (route != null) {
    context.push(route);
  }
}

/// One measure: its band in words, its figure, the thresholds in use and,
/// on demand, exactly how it was worked out. Nothing tells the person what
/// to do: it only links to where the inputs live.
class HealthMeasureCard extends StatelessWidget {
  /// Creates the card.
  const HealthMeasureCard({
    required this.measure,
    this.showHistoryLink = true,
    super.key,
  });

  /// The measure.
  final HealthMeasure measure;

  /// Whether to offer the measure's history.
  final bool showHistoryLink;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final String name = healthMeasureName(l10n, measure.key.json);
    final String? figure = healthMeasureFigure(l10n, measure);
    final bool toSettings = measure.link == AppRoutes.healthCheckSettings;
    return SectionCard(
      title: name,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              healthBandChip(l10n, measure.band.json),
              const SizedBox(height: Insets.sm),
              if (figure != null)
                Text(figure, style: theme.textTheme.headlineSmall)
              else if (measure.reason != null)
                Text(healthReason(l10n, measure.reason!)),
              const SizedBox(height: Insets.xs),
              Text(
                '${healthThresholdsText(l10n, measure.thresholds)} '
                '${measure.thresholds.isDefault ? l10n.hcRuleOfThumb : l10n.hcYourThreshold}',
                style: muted,
              ),
            ],
          ),
        ),
        ExpansionTile(
          title: Text(l10n.hcHowWorkedOut),
          childrenPadding: const EdgeInsets.symmetric(horizontal: Insets.md),
          expandedCrossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[HealthMeasureWorking(measure: measure)],
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
          child: Wrap(
            spacing: Insets.sm,
            children: <Widget>[
              TextButton(
                onPressed: () => toSettings
                    ? context.push(AppRoutes.healthCheckSettings)
                    : openHealthLink(context, measure.link),
                child: Text(
                  toSettings ? l10n.hcChooseEssentials : l10n.hcGoToInputs,
                ),
              ),
              if (showHistoryLink)
                Semantics(
                  label: '${l10n.hcHistory}: $name',
                  excludeSemantics: true,
                  button: true,
                  child: TextButton(
                    onPressed: () =>
                        context.push(AppRoutes.healthMeasure(measure.key.json)),
                    child: Text(l10n.hcHistory),
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }
}

/// How a measure is worked out: formula, rounding, period, inputs with
/// links, the records behind them and the currencies left out.
class HealthMeasureWorking extends StatelessWidget {
  /// Creates the explanation.
  const HealthMeasureWorking({required this.measure, super.key});

  /// The measure.
  final HealthMeasure measure;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final List<HealthPart> parts = measure.parts ?? <HealthPart>[];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(healthFormula(l10n, measure.formulaCode)),
        if (measure.rounding == HealthMeasureRounding.down)
          Text(l10n.hcRoundingDown, style: muted)
        else if (measure.rounding == HealthMeasureRounding.up)
          Text(l10n.hcRoundingUp, style: muted),
        Text(healthPeriod(l10n, measure.period, locale), style: muted),
        const SizedBox(height: Insets.sm),
        for (final HealthInput input in measure.inputs)
          DetailRow(
            label: healthInputLabel(l10n, input.labelCode),
            onTap: () => openHealthLink(context, input.link),
            semanticsValue: _inputText(l10n, input, locale),
            child: _InputValue(input: input),
          ),
        if (parts.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.sm),
          Semantics(
            header: true,
            child: Text(
              l10n.hcCountedRecords,
              style: theme.textTheme.titleSmall,
            ),
          ),
          for (final HealthPart p in parts)
            ListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(p.label),
              subtitle: p.noteCode == null
                  ? null
                  : Text(healthPartNote(l10n, p.noteCode!)),
              trailing: p.amount == null ? null : MoneyText(p.amount!),
              onTap: () => openHealthLink(context, p.link),
            ),
        ],
        if (measure.notIncluded.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(top: Insets.sm),
            child: Text(
              l10n.hcNotIncluded(measure.notIncluded.join(', ')),
              style: muted,
            ),
          ),
        const SizedBox(height: Insets.sm),
      ],
    );
  }

  static String _inputText(
    AppLocalizations l10n,
    HealthInput input,
    String locale,
  ) {
    if (input.amount != null) {
      return '${input.amount!.amount} ${input.amount!.currency}';
    }
    if (input.date != null) {
      return LocalDates.display(input.date!, locale: locale);
    }
    final int count = input.count ?? 0;
    if (input.labelCode == HealthInputLabelCode.healthCoverRecorded ||
        input.labelCode == HealthInputLabelCode.lifeCoverRecorded) {
      return count > 0 ? l10n.hcYes : l10n.hcNo;
    }
    return '$count';
  }
}

class _InputValue extends StatelessWidget {
  const _InputValue({required this.input});

  final HealthInput input;

  @override
  Widget build(BuildContext context) {
    final String locale = Localizations.localeOf(context).toString();
    if (input.amount != null) {
      return MoneyText(input.amount!);
    }
    return Text(HealthMeasureWorking._inputText(context.l10n, input, locale));
  }
}

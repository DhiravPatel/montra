import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/fx/domain/fx_display.dart';
import 'package:montra_mobile/features/investments/domain/investments_display.dart';

/// A value on the hero surface (a currency's portfolio, one holding): the
/// value as the headline, then what was put in and the gain. Place it as
/// the child of a `HeroSurface`: being a widget of its own, the theme it
/// reads is the hero's.
class ValueHero extends StatelessWidget {
  /// Creates the figures.
  const ValueHero({
    required this.value,
    required this.netInvested,
    required this.gain,
    super.key,
  });

  /// Current value.
  final Money value;

  /// Net amount invested.
  final Money netInvested;

  /// Value minus net invested.
  final Money gain;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    Widget figure(String label, Money money, {required bool headline}) =>
        MergeSemantics(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(label, style: muted),
              const SizedBox(height: Insets.xs),
              MoneyText(
                money,
                style: headline
                    ? theme.textTheme.headlineLarge
                    : theme.textTheme.titleMedium,
              ),
            ],
          ),
        );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        figure(l10n.invValue, value, headline: true),
        const SizedBox(height: Insets.md),
        const Divider(),
        const SizedBox(height: Insets.md),
        Wrap(
          spacing: Insets.xl,
          runSpacing: Insets.sm + Insets.xs,
          children: <Widget>[
            figure(l10n.invNetInvested, netInvested, headline: false),
            figure(l10n.invGain, gain, headline: false),
          ],
        ),
      ],
    );
  }
}

/// XIRR: the rate, or "Not enough data" with the reason, and the flows it
/// used (so it can be reproduced).
class XirrView extends StatelessWidget {
  /// Creates the view.
  const XirrView({required this.xirr, super.key});

  /// The XIRR as the server computed it.
  final InvestmentXirr xirr;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(
          xirrText(l10n, xirr),
          style: Theme.of(context).textTheme.titleMedium,
        ),
        if (!xirr.available)
          Text(
            xirrReasonLabel(l10n, xirr.reason?.json),
            style: Theme.of(context).textTheme.bodySmall,
          ),
        if (xirr.flows.isNotEmpty)
          ExpansionTile(
            tilePadding: EdgeInsets.zero,
            title: Text(l10n.invXirrShowFlows),
            expandedCrossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(l10n.invXirrFormula(xirr.formula)),
              for (final InvestmentXirrFlow f in xirr.flows)
                DetailRow(
                  label:
                      '${LocalDates.display(f.date, locale: locale)} · '
                      '${flowKindLabel(l10n, f.kind.json)}',
                  child: MoneyText(f.amount),
                ),
              if (xirr.excludedAfterValue > 0)
                Text(l10n.invXirrExcluded(xirr.excludedAfterValue)),
            ],
          ),
      ],
    );
  }
}

/// A deposit's maturity "as per these terms" or "as per bank", with the
/// calculation (formula, exact value and rounding) one tap away.
class MaturityView extends StatelessWidget {
  /// Creates the view.
  const MaturityView({required this.maturity, super.key});

  /// The maturity.
  final InvestmentMaturity maturity;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final MaturityCalc calc = maturity.calculation;
    final MaturityInputs inputs = calc.inputs;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        MoneyText(
          maturity.value,
          style: Theme.of(context).textTheme.headlineSmall,
        ),
        Text(
          maturity.labelCode == InvestmentMaturityLabelCode.asPerBank
              ? l10n.invAsPerBank
              : l10n.invAsPerTerms,
        ),
        Text(
          l10n.invMaturesOn(LocalDates.display(maturity.date, locale: locale)),
        ),
        ExpansionTile(
          tilePadding: EdgeInsets.zero,
          title: Text(l10n.invShowCalculation),
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(vertical: Insets.xs),
              child: Text(calc.formula),
            ),
            if (inputs.principal != null)
              DetailRow(
                label: l10n.invPrincipal,
                child: MoneyText(inputs.principal!),
              ),
            if (inputs.installment != null)
              DetailRow(
                label: l10n.invInstallment,
                child: MoneyText(inputs.installment!),
              ),
            DetailRow(
              label: l10n.invRatePercent,
              value: '${inputs.ratePercent} %',
            ),
            DetailRow(
              label: l10n.invCompounding,
              value: compoundingLabel(l10n, inputs.compounding.json),
            ),
            DetailRow(
              label: l10n.invMonths,
              value: l10n.invTenureValue(
                inputs.tenureMonths,
                inputs.tenureDays,
              ),
            ),
            DetailRow(
              label: l10n.invPeriods,
              value: calc.perYear > 0
                  ? l10n.invPeriodsValue(calc.periods, calc.perYear)
                  : '${calc.periods}',
            ),
            DetailRow(label: l10n.invInvested, child: MoneyText(calc.invested)),
            DetailRow(label: l10n.invInterest, child: MoneyText(calc.interest)),
            DetailRow(label: l10n.invExactValue, value: calc.exact.decimal),
            DetailRow(
              label: l10n.invRounding,
              value: l10n.invRoundingValue(
                calc.exact.decimal,
                calc.exact.rounded.amount,
                calc.exact.roundingDifference,
              ),
            ),
          ],
        ),
      ],
    );
  }
}

/// A horizontal bar with its value as text (the text carries the meaning).
class ShareBar extends StatelessWidget {
  /// Creates the bar.
  const ShareBar({
    required this.label,
    required this.value,
    required this.fraction,
    super.key,
  });

  /// What it is.
  final String label;

  /// The value as text.
  final Widget value;

  /// Bar length, 0–1.
  final double fraction;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: Insets.xs),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Row(
          children: <Widget>[
            Expanded(child: Text(label)),
            value,
          ],
        ),
        ExcludeSemantics(
          child: LinearProgressIndicator(value: fraction.clamp(0, 1)),
        ),
      ],
    ),
  );
}

/// A simple line of values over time. Screen readers hear [label] (what
/// the chart covers); the list beside it is the table equivalent with
/// every value. It is drawn once, without animation.
class ValueLine extends StatelessWidget {
  /// Creates the line from [points] (minor units, oldest first).
  const ValueLine({required this.points, required this.label, super.key});

  /// The values.
  final List<int> points;

  /// The chart's spoken summary.
  final String label;

  @override
  Widget build(BuildContext context) => Semantics(
    container: true,
    image: true,
    label: label,
    child: ExcludeSemantics(
      child: SizedBox(
        height: 96,
        width: double.infinity,
        child: CustomPaint(
          painter: _LinePainter(points, Theme.of(context).colorScheme.primary),
        ),
      ),
    ),
  );
}

/// The spoken summary of a chart of [dates] (oldest first).
String chartSummary(
  AppLocalizations l10n,
  List<String> dates, {
  required String locale,
}) => dates.isEmpty
    ? l10n.invNoValues
    : l10n.invChartSummary(
        dates.length,
        LocalDates.display(dates.first, locale: locale),
        LocalDates.display(dates.last, locale: locale),
      );

/// A PPF/EPF estimate: "Estimate at {rate} %" with the calculation
/// (formula, inputs, every year and the rounding) one tap away.
class ProjectionView extends StatelessWidget {
  /// Creates the view.
  const ProjectionView({required this.projection, super.key});

  /// The estimate as the server computed it.
  final InvestmentProjection projection;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final InvestmentProjection p = projection;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        DetailRow(
          label: LocalDates.display(p.toDate, locale: locale),
          child: MoneyText(p.value),
        ),
        ExpansionTile(
          title: Text(l10n.invShowCalculation),
          expandedCrossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(p.formula),
            ),
            DetailRow(label: l10n.invProjectionFrom, child: MoneyText(p.from)),
            DetailRow(
              label: l10n.invProjectionContribution,
              child: MoneyText(p.contribution),
            ),
            DetailRow(label: l10n.invRatePercent, value: '${p.ratePercent} %'),
            DetailRow(label: l10n.invProjectionYears, value: '${p.years}'),
            DetailRow(
              label: l10n.invProjectionTo,
              value: LocalDates.display(p.toDate, locale: locale),
            ),
            for (final InvestmentProjectionRow r in p.rows)
              DetailRow(
                label: l10n.invProjectionYear(r.year),
                child: MoneyText(r.closing),
              ),
            DetailRow(label: l10n.invExactValue, value: p.exact.decimal),
            DetailRow(
              label: l10n.invRounding,
              value: l10n.invRoundingValue(
                p.exact.decimal,
                p.exact.rounded.amount,
                p.exact.roundingDifference,
              ),
            ),
          ],
        ),
      ],
    );
  }
}

/// A converted total with every rate it used, the currencies left out and
/// the rate policy (a conversion is never silent).
class ConvertedView extends StatelessWidget {
  /// Creates the view.
  const ConvertedView({required this.converted, super.key});

  /// The converted total.
  final ConvertedTotal converted;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final TextStyle? small = Theme.of(context).textTheme.bodySmall;
    final String? policyDate = converted.ratePolicyParams['date'];
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: Insets.md),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              Expanded(child: Text(l10n.invConvertedTotal(converted.currency))),
              MoneyText(converted.total),
            ],
          ),
          for (final Rate r in converted.rates)
            Text(
              l10n.invConvertedRate(
                r.baseValue,
                displayRate(r.rate),
                r.quote,
                conversionSourceLabel(l10n, r.source),
                LocalDates.display(
                  LocalDates.format(r.asOf.toLocal()),
                  locale: locale,
                ),
              ),
              style: small,
            ),
          if (converted.unconverted.isNotEmpty)
            Text(
              l10n.invUnconverted(converted.unconverted.join(', ')),
              style: small,
            ),
          if (policyDate != null && policyDate.isNotEmpty)
            Text(
              l10n.invRatePolicy(
                LocalDates.display(policyDate, locale: locale),
              ),
              style: small,
            ),
        ],
      ),
    );
  }
}

/// Chooses the currency of an optional converted total (`''` = none).
class DisplayCurrencyTile extends StatelessWidget {
  /// Creates the tile.
  const DisplayCurrencyTile({
    required this.display,
    required this.onChanged,
    super.key,
  });

  /// The chosen currency, `''` for none.
  final String display;

  /// Called with the new choice.
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return ListTile(
      title: Text(l10n.invDisplayCurrency),
      subtitle: Text(display.isEmpty ? l10n.invDisplayNone : display),
      trailing: display.isEmpty
          ? const Icon(Icons.currency_exchange)
          : IconButton(
              tooltip: l10n.invDisplayNone,
              icon: const Icon(Icons.clear),
              onPressed: () => onChanged(''),
            ),
      onTap: () async {
        final String? code = await showCurrencyPicker(
          context,
          selected: display.isEmpty ? null : display,
        );
        if (code != null) {
          onChanged(code);
        }
      },
    );
  }
}

class _LinePainter extends CustomPainter {
  _LinePainter(this.points, this.color);

  final List<int> points;
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    if (points.isEmpty) {
      return;
    }
    final int lo = points.reduce((int a, int b) => a < b ? a : b);
    final int hi = points.reduce((int a, int b) => a > b ? a : b);
    final double span = hi == lo ? 1 : (hi - lo).toDouble();
    final Paint paint = Paint()
      ..color = color
      ..strokeWidth = 2
      ..style = PaintingStyle.stroke;
    final Path path = Path();
    for (int i = 0; i < points.length; i++) {
      final double x = points.length == 1
          ? size.width / 2
          : size.width * i / (points.length - 1);
      final double y = size.height - size.height * (points[i] - lo) / span;
      if (i == 0) {
        path.moveTo(x, y);
      } else {
        path.lineTo(x, y);
      }
      canvas.drawCircle(Offset(x, y), 3, paint..style = PaintingStyle.fill);
      paint.style = PaintingStyle.stroke;
    }
    canvas.drawPath(path, paint);
  }

  @override
  bool shouldRepaint(_LinePainter old) =>
      old.points != points || old.color != color;
}

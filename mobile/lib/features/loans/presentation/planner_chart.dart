import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/charts.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';

/// Series colors in a fixed order (validated categorical palette, light and
/// dark steps). A debt keeps its slot by its place in the plan's debts;
/// beyond [maxSeries] debts the chart draws the first ones and the table
/// lists every debt.
const List<Color> _lightSeries = <Color>[
  Color(0xFF2A78D6),
  Color(0xFFEB6834),
  Color(0xFF1BAF7A),
  Color(0xFFEDA100),
  Color(0xFFE87BA4),
  Color(0xFF008300),
  Color(0xFF6250D6),
  Color(0xFFE34948),
];

const List<Color> _darkSeries = <Color>[
  Color(0xFF3987E5),
  Color(0xFFD95926),
  Color(0xFF199E70),
  Color(0xFFC98500),
  Color(0xFFD55181),
  Color(0xFF0CA30C),
  Color(0xFF9085E9),
  Color(0xFFE66767),
];

/// Dash patterns (on, off) per series, so identity never rests on color.
const List<List<double>> _dashes = <List<double>>[
  <double>[],
  <double>[8, 4],
  <double>[2, 3],
  <double>[12, 4, 2, 4],
  <double>[4, 4],
  <double>[14, 6],
  <double>[2, 6],
  <double>[8, 3, 2, 3, 2, 3],
];

/// How many debts the chart draws.
const int maxSeries = 8;

/// A plain-language summary of the plan's chart (also its screen-reader
/// label).
String plannerChartSummary(
  AppLocalizations l10n,
  LoanPlannerPlan plan,
  String locale,
) {
  final String? on = plan.debtFreeOn;
  if (!plan.finished || on == null) {
    return l10n.loansChartSummaryNever(plan.debts.length, plan.months);
  }
  return l10n.loansChartSummary(
    plan.debts.length,
    plan.months,
    LocalDates.displayMonth('$on-01', locale: locale),
  );
}

/// Each debt's balance month by month (the plan's `balance_minor` series),
/// with a visible summary, a legend that names every line with its dash
/// pattern, and a table of the same values one tap away. Nothing animates.
class PlannerBalanceChart extends ConsumerWidget {
  /// Creates the chart.
  const PlannerBalanceChart({
    required this.plan,
    required this.currency,
    super.key,
  });

  /// The simulated plan.
  final LoanPlannerPlan plan;

  /// Its currency.
  final String currency;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final bool dark = Theme.of(context).brightness == Brightness.dark;
    final List<Color> colors = dark ? _darkSeries : _lightSeries;
    final int series = math.min(plan.debts.length, maxSeries);
    final String summary = plannerChartSummary(l10n, plan, locale);
    // The drawing is hidden from screen readers; the visible summary is
    // its label (AccessibleChart), and the table holds every value.
    return Semantics(
      container: true,
      child: AccessibleChart(
        summary: summary,
        chart: SizedBox(
          height: 180,
          width: double.infinity,
          child: CustomPaint(
            painter: _BalancePainter(
              months: plan.monthsDetail,
              series: series,
              colors: colors,
              axis: Theme.of(context).colorScheme.outline,
            ),
          ),
        ),
        legend: Wrap(
          spacing: Insets.md,
          runSpacing: Insets.xs,
          children: <Widget>[
            for (int i = 0; i < series; i++)
              _LegendLine(
                color: colors[i],
                dash: _dashes[i],
                label: plan.debts[i].label,
              ),
            if (plan.debts.length > maxSeries)
              Text(l10n.loansChartMore(plan.debts.length - maxSeries)),
          ],
        ),
        table: PlannerBalanceTable(plan: plan, currency: currency),
      ),
    );
  }
}

class _LegendLine extends StatelessWidget {
  const _LegendLine({
    required this.color,
    required this.dash,
    required this.label,
  });

  final Color color;
  final List<double> dash;
  final String label;

  @override
  Widget build(BuildContext context) => Row(
    mainAxisSize: MainAxisSize.min,
    children: <Widget>[
      SizedBox(
        width: 28,
        height: 12,
        child: CustomPaint(
          painter: _DashSample(color: color, dash: dash),
        ),
      ),
      const SizedBox(width: Insets.xs + 2),
      Flexible(child: Text(label)),
    ],
  );
}

class _DashSample extends CustomPainter {
  _DashSample({required this.color, required this.dash});

  final Color color;
  final List<double> dash;

  @override
  void paint(Canvas canvas, Size size) {
    final Path p = Path()
      ..moveTo(0, size.height / 2)
      ..lineTo(size.width, size.height / 2);
    canvas.drawPath(
      _dashed(p, dash),
      Paint()
        ..color = color
        ..strokeWidth = 2.5
        ..style = PaintingStyle.stroke,
    );
  }

  @override
  bool shouldRepaint(_DashSample old) => old.color != color;
}

class _BalancePainter extends CustomPainter {
  _BalancePainter({
    required this.months,
    required this.series,
    required this.colors,
    required this.axis,
  });

  final List<LoanPlannerMonth> months;
  final int series;
  final List<Color> colors;
  final Color axis;

  @override
  void paint(Canvas canvas, Size size) {
    if (months.isEmpty || series == 0) {
      return;
    }
    // Positions only: the relative size of integer minor units.
    int top = 0;
    for (final LoanPlannerMonth m in months) {
      for (int s = 0; s < series && s < m.balanceMinor.length; s++) {
        top = math.max(top, m.balanceMinor[s]);
      }
    }
    final Paint axisPaint = Paint()
      ..color = axis
      ..strokeWidth = 1;
    canvas.drawLine(
      Offset(0, size.height - 1),
      Offset(size.width, size.height - 1),
      axisPaint,
    );
    if (top <= 0) {
      return;
    }
    final double stepX = months.length == 1
        ? size.width
        : size.width / (months.length - 1);
    for (int s = 0; s < series; s++) {
      final Path path = Path();
      for (int i = 0; i < months.length; i++) {
        final List<int> b = months[i].balanceMinor;
        final int v = s < b.length ? math.max(0, b[s]) : 0;
        final double x = i * stepX;
        final double y = size.height - 1 - (v / top) * (size.height - 4);
        if (i == 0) {
          path.moveTo(x, y);
        } else {
          path.lineTo(x, y);
        }
      }
      canvas.drawPath(
        _dashed(path, _dashes[s]),
        Paint()
          ..color = colors[s]
          ..strokeWidth = 2
          ..style = PaintingStyle.stroke
          ..strokeJoin = StrokeJoin.round,
      );
    }
  }

  @override
  bool shouldRepaint(_BalancePainter old) =>
      !identical(old.months, months) || old.colors != colors;
}

Path _dashed(Path source, List<double> pattern) {
  if (pattern.isEmpty) {
    return source;
  }
  final Path out = Path();
  for (final ui.PathMetric metric in source.computeMetrics()) {
    double d = 0;
    int i = 0;
    bool draw = true;
    while (d < metric.length) {
      final double len = pattern[i % pattern.length];
      if (draw) {
        out.addPath(metric.extractPath(d, d + len), Offset.zero);
      }
      d += len;
      draw = !draw;
      i++;
    }
  }
  return out;
}

/// The chart's values as a table: each month with every debt's balance
/// (exact, from integer minor units), a page at a time.
class PlannerBalanceTable extends ConsumerStatefulWidget {
  /// Creates the table.
  const PlannerBalanceTable({
    required this.plan,
    required this.currency,
    super.key,
  });

  /// The simulated plan.
  final LoanPlannerPlan plan;

  /// Its currency.
  final String currency;

  @override
  ConsumerState<PlannerBalanceTable> createState() =>
      _PlannerBalanceTableState();
}

class _PlannerBalanceTableState extends ConsumerState<PlannerBalanceTable> {
  static const int _page = 24;
  int _shown = _page;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String numbers = numberLocaleOf(context, ref);
    final LoanPlannerPlan plan = widget.plan;
    final List<LoanPlannerMonth> months = plan.monthsDetail;
    final int shown = math.min(_shown, months.length);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        for (int i = 0; i < shown; i++)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.xs,
            ),
            child: MergeSemantics(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    LocalDates.displayMonth(
                      '${months[i].month}-01',
                      locale: locale,
                    ),
                    style: Theme.of(context).textTheme.titleSmall,
                  ),
                  for (int s = 0; s < plan.debts.length; s++)
                    Text(
                      l10n.loansTableDebtBalance(
                        plan.debts[s].label,
                        formatMoneyText(
                          minorMoney(
                            s < months[i].balanceMinor.length
                                ? months[i].balanceMinor[s]
                                : 0,
                            widget.currency,
                          ),
                          numbers,
                        ),
                      ),
                    ),
                ],
              ),
            ),
          ),
        if (shown < months.length)
          Align(
            alignment: AlignmentDirectional.centerStart,
            child: TextButton(
              onPressed: () => setState(() => _shown += _page),
              child: Text(l10n.loansShowMoreMonths(months.length - shown)),
            ),
          ),
      ],
    );
  }
}

import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/charts.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/notifications/domain/deep_links.dart';

/// The app route of a forecast item's source (`link` is the web path of
/// the bill, loan, card, holding … with IDs only), or null when the app
/// has no screen for it.
String? forecastSourceRoute(String? link) =>
    link == null || link.isEmpty ? null : appRouteForDeepLink(link);

/// Opens a forecast item's source when the app has a screen for it.
void openForecastSource(BuildContext context, String? link) {
  final String? route = forecastSourceRoute(link);
  if (route != null) {
    context.push(route);
  }
}

/// A block of text lines that reflows at large text sizes: a title, any
/// number of detail lines and an optional amount underneath (never squeezed
/// beside the text).
class ForecastInfoLine extends StatelessWidget {
  /// Creates the line.
  const ForecastInfoLine({
    required this.title,
    this.lines = const <String>[],
    this.amount,
    this.flow = MoneyFlow.none,
    this.status,
    super.key,
  });

  /// The first line.
  final String title;

  /// Further lines.
  final List<String> lines;

  /// The amount, if any.
  final Money? amount;

  /// The amount's direction.
  final MoneyFlow flow;

  /// A status shown under the text.
  final Widget? status;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodySmall?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final Money? m = amount;
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.xs,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: <Widget>[
              Text(title, style: theme.textTheme.titleSmall),
              if (m != null) MoneyText(m, flow: flow),
            ],
          ),
          for (final String line in lines) Text(line, style: muted),
          if (status != null) ...<Widget>[
            const SizedBox(height: Insets.xs),
            status!,
          ],
        ],
      ),
    );
  }
}

/// The projected balance of one account (or currency total) drawn as a
/// line, with its buffer as a dashed line and low days marked with
/// triangles, wrapped in [AccessibleChart] whose table is every day with
/// its balance, change and a "Low" label.
class ProjectedBalanceChart extends ConsumerWidget {
  /// Creates the chart.
  const ProjectedBalanceChart({
    required this.name,
    required this.days,
    this.buffer,
    this.initiallyShowTable = false,
    super.key,
  });

  /// The account's name (for the summary).
  final String name;

  /// One entry per day, today first.
  final List<CashForecastDay> days;

  /// The buffer line (absent for cards and loans).
  final Money? buffer;

  /// Start with the table instead of the drawing.
  final bool initiallyShowTable;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    if (days.isEmpty) {
      return const SizedBox.shrink();
    }
    final CashForecastDay first = days.first;
    final CashForecastDay last = days.last;
    CashForecastDay lowest = first;
    int low = 0;
    for (final CashForecastDay d in days) {
      if (d.balance.amountMinor < lowest.balance.amountMinor) {
        lowest = d;
      }
      if (d.low) {
        low++;
      }
    }
    final String summary = l10n.forecastChartSummary(
      name,
      formatMoney(context, ref, first.balance),
      formatMoney(context, ref, last.balance),
      LocalDates.display(last.date, locale: locale),
      formatMoney(context, ref, lowest.balance),
      LocalDates.display(lowest.date, locale: locale),
      low,
    );
    final ColorScheme scheme = Theme.of(context).colorScheme;
    return AccessibleChart(
      summary: summary,
      initiallyShowTable: initiallyShowTable,
      chart: SizedBox(
        height: 160,
        width: double.infinity,
        child: CustomPaint(
          painter: _BalancePainter(
            values: <int>[
              for (final CashForecastDay d in days) d.balance.amountMinor,
            ],
            low: <bool>[for (final CashForecastDay d in days) d.low],
            buffer: buffer?.amountMinor,
            line: scheme.primary,
            bufferColor: scheme.tertiary,
            lowColor: scheme.error,
            zero: scheme.outlineVariant,
          ),
        ),
      ),
      legend: Wrap(
        spacing: Insets.md,
        runSpacing: Insets.xs,
        children: <Widget>[
          _LegendMark(kind: _Mark.line, label: l10n.forecastLegendBalance),
          if (buffer != null)
            _LegendMark(kind: _Mark.dashed, label: l10n.forecastLegendBuffer),
          if (low > 0)
            _LegendMark(kind: _Mark.triangle, label: l10n.forecastLegendLow),
        ],
      ),
      table: ForecastDayTable(days: days),
    );
  }
}

/// Every projected day as text: date, balance, the day's change and a
/// "Low" label on days under the buffer (the chart's equivalent).
class ForecastDayTable extends StatelessWidget {
  /// Creates the table.
  const ForecastDayTable({required this.days, super.key});

  /// The days, today first.
  final List<CashForecastDay> days;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ThemeData theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        for (final CashForecastDay d in days)
          MergeSemantics(
            child: Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: Insets.md,
                vertical: Insets.xs,
              ),
              child: Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  Text(
                    LocalDates.display(d.date, locale: locale),
                    style: theme.textTheme.bodyMedium,
                  ),
                  MoneyText(d.balance),
                  if (d.change.amountMinor != 0)
                    Text(
                      l10n.forecastDayChange(formatMoneyText(d.change, locale)),
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ),
                  if (d.low)
                    StatusLabel(
                      text: l10n.forecastLowLabel,
                      tone: StatusTone.caution,
                      icon: Icons.warning_amber_outlined,
                    ),
                ],
              ),
            ),
          ),
      ],
    );
  }
}

enum _Mark { line, dashed, triangle }

class _LegendMark extends StatelessWidget {
  const _LegendMark({required this.kind, required this.label});

  final _Mark kind;
  final String label;

  @override
  Widget build(BuildContext context) {
    final ColorScheme scheme = Theme.of(context).colorScheme;
    final Color color = switch (kind) {
      _Mark.line => scheme.primary,
      _Mark.dashed => scheme.tertiary,
      _Mark.triangle => scheme.error,
    };
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        ExcludeSemantics(
          child: SizedBox(
            width: 24,
            height: 12,
            child: CustomPaint(painter: _LegendPainter(kind, color)),
          ),
        ),
        const SizedBox(width: Insets.xs),
        Flexible(child: Text(label)),
      ],
    );
  }
}

class _LegendPainter extends CustomPainter {
  _LegendPainter(this.kind, this.color);

  final _Mark kind;
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final Paint p = Paint()
      ..color = color
      ..strokeWidth = 2.5
      ..style = PaintingStyle.stroke;
    final double y = size.height / 2;
    switch (kind) {
      case _Mark.line:
        canvas.drawLine(Offset(0, y), Offset(size.width, y), p);
      case _Mark.dashed:
        _dashed(canvas, Offset(0, y), Offset(size.width, y), p);
      case _Mark.triangle:
        canvas.drawPath(
          _triangle(Offset(size.width / 2, y), 5),
          p..style = PaintingStyle.fill,
        );
    }
  }

  @override
  bool shouldRepaint(_LegendPainter old) =>
      old.kind != kind || old.color != color;
}

void _dashed(Canvas canvas, Offset a, Offset b, Paint p) {
  const double dash = 6;
  const double gap = 4;
  final double length = (b - a).distance;
  if (length == 0) {
    return;
  }
  final Offset unit = (b - a) / length;
  double t = 0;
  while (t < length) {
    final double end = math.min(t + dash, length);
    canvas.drawLine(a + unit * t, a + unit * end, p);
    t = end + gap;
  }
}

Path _triangle(Offset c, double r) => Path()
  ..moveTo(c.dx, c.dy - r)
  ..lineTo(c.dx + r, c.dy + r)
  ..lineTo(c.dx - r, c.dy + r)
  ..close();

/// Draws minor-unit values only for their relative position; amounts are
/// never computed from the drawing.
class _BalancePainter extends CustomPainter {
  _BalancePainter({
    required this.values,
    required this.low,
    required this.buffer,
    required this.line,
    required this.bufferColor,
    required this.lowColor,
    required this.zero,
  });

  final List<int> values;
  final List<bool> low;
  final int? buffer;
  final Color line;
  final Color bufferColor;
  final Color lowColor;
  final Color zero;

  @override
  void paint(Canvas canvas, Size size) {
    if (values.isEmpty) {
      return;
    }
    int lo = values.reduce(math.min);
    int hi = values.reduce(math.max);
    final int? b = buffer;
    if (b != null) {
      lo = math.min(lo, b);
      hi = math.max(hi, b);
    }
    lo = math.min(lo, 0);
    hi = math.max(hi, 0);
    const double pad = 8;
    final double h = size.height - 2 * pad;
    final double span = (hi - lo) == 0 ? 1 : (hi - lo).toDouble();
    double y(int v) => pad + h - ((v - lo) / span) * h;
    final double step = values.length == 1
        ? 0
        : size.width / (values.length - 1);
    if (lo < 0 && hi > 0) {
      canvas.drawLine(
        Offset(0, y(0)),
        Offset(size.width, y(0)),
        Paint()
          ..color = zero
          ..strokeWidth = 1,
      );
    }
    if (b != null) {
      _dashed(
        canvas,
        Offset(0, y(b)),
        Offset(size.width, y(b)),
        Paint()
          ..color = bufferColor
          ..strokeWidth = 2,
      );
    }
    final Path path = Path()..moveTo(0, y(values.first));
    for (int i = 1; i < values.length; i++) {
      path.lineTo(i * step, y(values[i]));
    }
    if (values.length == 1) {
      path.lineTo(size.width, y(values.first));
    }
    canvas.drawPath(
      path,
      Paint()
        ..color = line
        ..style = PaintingStyle.stroke
        ..strokeWidth = 2.5
        ..strokeJoin = StrokeJoin.round,
    );
    final Paint mark = Paint()..color = lowColor;
    for (int i = 0; i < values.length && i < low.length; i++) {
      if (low[i]) {
        canvas.drawPath(_triangle(Offset(i * step, y(values[i])), 4), mark);
      }
    }
  }

  @override
  bool shouldRepaint(_BalancePainter old) =>
      old.values != values ||
      old.low != low ||
      old.buffer != buffer ||
      old.line != line;
}

/// A titled detail row used in forecast sections.
class ForecastMoneyRow extends StatelessWidget {
  /// Creates the row.
  const ForecastMoneyRow({
    required this.label,
    required this.money,
    this.onTap,
    super.key,
  });

  /// Label.
  final String label;

  /// Amount.
  final Money money;

  /// Opens the source.
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) =>
      DetailRow(label: label, onTap: onTap, child: MoneyText(money));
}

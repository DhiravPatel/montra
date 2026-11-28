import 'dart:math' as math;
import 'dart:ui' show PathMetric;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/charts.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/price_book/application/price_book_providers.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_codes.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_display.dart';

/// Renders a Price Book [value] with a not-found state of its own (a
/// record the user may not see answers `NOT_FOUND`, never "forbidden").
class PriceBookValueView<T> extends StatelessWidget {
  /// Creates the view.
  const PriceBookValueView({
    required this.value,
    required this.data,
    required this.onRetry,
    this.loadingLabel,
    super.key,
  });

  /// The value.
  final AsyncValue<T> value;

  /// Builds the data state.
  final Widget Function(T data) data;

  /// Retries after an error.
  final VoidCallback onRetry;

  /// Loading label.
  final String? loadingLabel;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final Object? error = value.error;
    if (value.hasError &&
        !value.isLoading &&
        error is ApiException &&
        error.code == ErrorObjectCode.notFound) {
      return MessageStateView(
        icon: Icons.search_off_outlined,
        title: l10n.pbNotFoundTitle,
        body: l10n.pbNotFoundBody,
      );
    }
    return AsyncValueView<T>(
      value: value,
      data: data,
      onRetry: onRetry,
      loadingLabel: loadingLabel,
    );
  }
}

/// Text for any failure in the Price Book: the fair-use caps in their own
/// words, everything else as [describeError].
String priceBookError(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    for (final Detail d in error.details) {
      final String? limit = priceBookLimitMessage(l10n, d);
      if (limit != null) {
        return limit;
      }
    }
  }
  return describeError(l10n, error);
}

/// [error] mapped onto a form with [fieldMap] (fair-use caps as a
/// form-level message).
ServerFormErrors priceBookFormErrors(
  AppLocalizations l10n,
  Object error, {
  required Map<String, String> fieldMap,
}) {
  final ServerFormErrors mapped = ServerFormErrors.from(
    l10n,
    error,
    fieldMap: fieldMap,
  );
  final bool limit =
      error is ApiException &&
      error.details.any((Detail d) => priceBookLimitMessage(l10n, d) != null);
  return limit
      ? ServerFormErrors(
          general: priceBookError(l10n, error),
          requestId: mapped.requestId,
        )
      : mapped;
}

/// Runs a change of product [productId] and says how it went: [message]
/// on success; a version conflict reloads the product and says so;
/// anything else is shown in words. Returns whether it succeeded.
Future<bool> runPriceBookAction(
  BuildContext context,
  WidgetRef ref,
  String productId,
  Future<Object?> Function() action, {
  String? message,
}) async {
  final AppLocalizations l10n = context.l10n;
  try {
    await action();
    if (context.mounted && message != null) {
      showSnack(context, message);
    }
    return true;
  } on ApiException catch (error) {
    if (!context.mounted) {
      return false;
    }
    if (error.code == ErrorObjectCode.versionConflict) {
      ref.invalidate(trackedProductProvider(productId));
      showSnack(context, l10n.versionConflictReloaded);
    } else {
      showSnack(context, priceBookError(l10n, error));
    }
    return false;
  }
}

/// A per-unit price as the server rounded it, with the rounding made
/// visible when the exact value has more digits ("Rounded from
/// 54.666667 INR").
class PerUnitPriceText extends ConsumerWidget {
  /// Creates the text.
  const PerUnitPriceText({
    required this.amount,
    required this.unit,
    this.style,
    super.key,
  });

  /// The server's exact and rounded value.
  final PriceExactAmount amount;

  /// The product unit (`L`, `kg`, …).
  final String unit;

  /// Style of the rounded value.
  final TextStyle? style;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = numberLocaleOf(context, ref);
    final String shown = perUnitText(l10n, amount, unit, locale: locale);
    final String? exact = exactText(amount);
    final String spoken = exact == null
        ? shown
        : l10n.pbRoundedSemantics(shown, exact);
    return Semantics(
      label: spoken,
      excludeSemantics: true,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Text(shown, style: style),
          if (exact != null)
            Text(
              l10n.pbRoundedFrom(exact),
              style: Theme.of(context).textTheme.bodySmall,
            ),
        ],
      ),
    );
  }
}

/// An exact amount (a total or an average) with its rounding visible.
class ExactAmountText extends ConsumerWidget {
  /// Creates the text.
  const ExactAmountText(this.amount, {this.style, super.key});

  /// The server's exact and rounded value.
  final PriceExactAmount amount;

  /// Style of the rounded value.
  final TextStyle? style;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String shown = formatMoneyText(
      amount.rounded,
      numberLocaleOf(context, ref),
    );
    final String? exact = exactText(amount);
    return Semantics(
      label: exact == null ? shown : l10n.pbRoundedSemantics(shown, exact),
      excludeSemantics: true,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          Text(shown, style: style),
          if (exact != null)
            Text(
              l10n.pbRoundedFrom(exact),
              style: Theme.of(context).textTheme.bodySmall,
            ),
        ],
      ),
    );
  }
}

/// A change as an arrow, a sign and a word, never color alone:
/// "▲ +11.11 % in 12 months".
class ChangeChip extends StatelessWidget {
  /// Creates the chip for [change]; [twelveMonths] adds "in 12 months".
  const ChangeChip(this.change, {this.twelveMonths = true, super.key});

  /// The server's ratio.
  final PriceRatio change;

  /// Whether this is the 12-month change.
  final bool twelveMonths;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String percent = signedPercent(change);
    final ChangeDirection dir = directionOf(change);
    final String text = twelveMonths ? l10n.pbChange12m(percent) : percent;
    final String spoken = switch (dir) {
      ChangeDirection.up => l10n.pbChangeUpSemantics(change.percent),
      ChangeDirection.down => l10n.pbChangeDownSemantics(
        change.percent.replaceFirst('-', ''),
      ),
      ChangeDirection.flat => l10n.pbChangeFlatSemantics,
    };
    return StatusLabel(
      text: text,
      tone: dir == ChangeDirection.up ? StatusTone.caution : StatusTone.neutral,
      icon: switch (dir) {
        ChangeDirection.up => Icons.arrow_upward,
        ChangeDirection.down => Icons.arrow_downward,
        ChangeDirection.flat => Icons.remove,
      },
      semanticsLabel: twelveMonths ? l10n.pbChange12mSemantics(spoken) : spoken,
    );
  }
}

/// The flags of a product: pack got smaller, price above usual.
class ProductFlagLabels extends StatelessWidget {
  /// Creates the labels for [flags] (wire values).
  const ProductFlagLabels(this.flags, {super.key});

  /// `shrinkflation`, `price_above_usual`.
  final Set<String> flags;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Wrap(
      spacing: Insets.sm,
      runSpacing: Insets.xs,
      children: <Widget>[
        if (flags.contains('shrinkflation'))
          StatusLabel(
            text: l10n.pbFlagShrinkflation,
            tone: StatusTone.caution,
            icon: Icons.compress,
          ),
        if (flags.contains('price_above_usual'))
          StatusLabel(
            text: l10n.pbFlagAboveUsual,
            tone: StatusTone.caution,
            icon: Icons.trending_up,
          ),
      ],
    );
  }
}

/// Bought or "seen, not bought": a filled or hollow marker plus words.
class PointKindLabel extends StatelessWidget {
  /// Creates the label.
  const PointKindLabel({required this.seen, super.key});

  /// Whether the point is a price check.
  final bool seen;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return StatusLabel(
      text: seen ? l10n.pbKindSeen : l10n.pbKindBought,
      icon: seen ? Icons.radio_button_unchecked : Icons.circle,
    );
  }
}

/// The usual-price hint of a new or listed point: "You usually pay X/unit.
/// This is Y/unit (+Z %)", with the earlier points it used. A point within
/// the usual range says so, with the same basis.
class UsualPriceHint extends ConsumerWidget {
  /// Creates the hint.
  const UsualPriceHint({
    required this.usual,
    required this.perUnit,
    required this.unit,
    super.key,
  });

  /// The server's hint.
  final UsualPrice usual;

  /// The point's per-unit price.
  final PriceExactAmount perUnit;

  /// The product unit.
  final String unit;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = numberLocaleOf(context, ref);
    final String dateLocale = Localizations.localeOf(context).toString();
    final String usualText = perUnitText(
      l10n,
      usual.usual,
      unit,
      locale: locale,
    );
    final String thisText = perUnitText(l10n, perUnit, unit, locale: locale);
    final String percent = signedPercent(usual.change);
    final StatusColors status = StatusColors.of(context);
    final bool triggered = usual.triggered;
    final Color background = triggered
        ? status.warningContainer
        : theme.colorScheme.surfaceContainerHighest;
    final Color foreground = triggered
        ? status.onWarningContainer
        : theme.colorScheme.onSurfaceVariant;
    final String? usualExact = exactText(usual.usual);
    return Semantics(
      container: true,
      liveRegion: true,
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: background,
          borderRadius: BorderRadius.circular(16),
        ),
        child: Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  ExcludeSemantics(
                    child: Icon(
                      triggered ? Icons.trending_up : Icons.check_circle,
                      color: foreground,
                    ),
                  ),
                  const SizedBox(width: Insets.sm),
                  Expanded(
                    child: Text(
                      triggered
                          ? l10n.pbHintAbove(usualText, thisText, percent)
                          : l10n.pbHintWithin(usualText, thisText, percent),
                      style: theme.textTheme.bodyLarge?.copyWith(
                        color: foreground,
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: Insets.sm),
              Text(
                l10n.pbHintRule(usual.thresholdPct, usual.basis.length),
                style: theme.textTheme.bodySmall?.copyWith(color: foreground),
              ),
              if (usualExact != null)
                Text(
                  l10n.pbRoundedFrom(usualExact),
                  style: theme.textTheme.bodySmall?.copyWith(color: foreground),
                ),
              const SizedBox(height: Insets.xs),
              Text(
                l10n.pbHintBasisTitle,
                style: theme.textTheme.titleSmall?.copyWith(color: foreground),
              ),
              for (final PriceHintBasis b in usual.basis)
                Padding(
                  padding: const EdgeInsets.only(top: Insets.xs),
                  child: Text(
                    <String>[
                      LocalDates.display(b.observedOn, locale: dateLocale),
                      if ((b.store ?? '').isNotEmpty) b.store!,
                      perUnitMoneyText(l10n, b.perUnit, unit, locale: locale),
                    ].join(' · '),
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: foreground,
                    ),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// A pack-size change at one store: "Pack got smaller: 500 g → 450 g at
/// the same price. That's an 11 % per-unit increase."
class PackChangeText extends ConsumerWidget {
  /// Creates the text.
  const PackChangeText({required this.change, super.key});

  /// The server's pack change.
  final PricePackChange change;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = numberLocaleOf(context, ref);
    final String dateLocale = Localizations.localeOf(context).toString();
    final PricePackChange c = change;
    final String from = packText(l10n, c.fromPack);
    final String to = packText(l10n, c.toPack);
    final String perUnit = signedPercent(c.perUnitChange);
    final String headline = c.shrinkflation
        ? l10n.pbShrinkflationLine(from, to, perUnit)
        : l10n.pbPackChangeLine(from, to, perUnit);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        if (c.shrinkflation)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.xs),
            child: StatusLabel(
              text: l10n.pbFlagShrinkflation,
              tone: StatusTone.caution,
              icon: Icons.compress,
            ),
          ),
        Text(headline, style: theme.textTheme.bodyLarge),
        Text(
          l10n.pbPackChangeDetail(
            c.store.name,
            LocalDates.display(c.fromOn, locale: dateLocale),
            formatMoneyText(c.fromPerPack.rounded, locale),
            LocalDates.display(c.toOn, locale: dateLocale),
            formatMoneyText(c.toPerPack.rounded, locale),
            signedPercent(c.perPackChange),
          ),
          style: theme.textTheme.bodySmall,
        ),
      ],
    );
  }
}

/// The per-unit price chart: ONE chart per currency (currencies never share
/// an axis) with a line per store. The x axis is proportional to the date
/// (`observed_on`) with the first, middle and last dates labelled; the y
/// axis is the per-unit price, labelled with the highest and lowest prices
/// the server gave. Bought prices are filled markers, price checks ("seen,
/// not bought") hollow ones. Stores are told apart by colour, dash pattern
/// and marker shape, and by name in the legend and the table; the summary
/// says what the chart shows and the table lists every point.
class StoreSeriesChart extends ConsumerWidget {
  /// Creates the chart.
  const StoreSeriesChart({required this.series, required this.unit, super.key});

  /// One line per store and currency.
  final List<PriceStoreSeries> series;

  /// The product unit.
  final String unit;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final Map<String, List<PriceStoreSeries>> byCurrency =
        <String, List<PriceStoreSeries>>{};
    for (final PriceStoreSeries s in series) {
      if (s.points.isNotEmpty) {
        byCurrency.putIfAbsent(s.currency, () => <PriceStoreSeries>[]).add(s);
      }
    }
    final bool several = byCurrency.length > 1;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        for (final MapEntry<String, List<PriceStoreSeries>> e
            in byCurrency.entries)
          _CurrencyChart(
            currency: e.key,
            series: e.value,
            unit: unit,
            showCurrency: several,
          ),
      ],
    );
  }
}

/// How one store's line is drawn: colour, dash pattern and marker shape.
@immutable
class PriceLineStyle {
  /// Creates the style.
  const PriceLineStyle({
    required this.color,
    required this.dash,
    required this.shape,
  });

  /// Line and marker colour.
  final Color color;

  /// Dash and gap lengths; empty for a solid line.
  final List<double> dash;

  /// Marker shape.
  final PriceMarkerShape shape;
}

/// A marker shape (so lines differ without colour).
enum PriceMarkerShape {
  /// A circle.
  circle,

  /// A square.
  square,

  /// A triangle.
  triangle,
}

/// One point of a [PriceLine]: [day] counted from the first date shown.
@immutable
class PriceLinePoint {
  /// Creates the point.
  const PriceLinePoint({
    required this.day,
    required this.value,
    required this.hollow,
  });

  /// Days since the chart's first date.
  final int day;

  /// Per-unit price in minor units (only compared, never shown).
  final int value;

  /// A price check ("seen, not bought"): drawn hollow.
  final bool hollow;
}

/// One store's line.
@immutable
class PriceLine {
  /// Creates the line.
  const PriceLine({
    required this.label,
    required this.style,
    required this.points,
  });

  /// The store's name.
  final String label;

  /// How it is drawn.
  final PriceLineStyle style;

  /// Its points, oldest first.
  final List<PriceLinePoint> points;
}

/// Day number of a `YYYY-MM-DD` date (UTC, so no daylight-saving gaps).
int _dayNumber(String date) {
  final DateTime? d = LocalDates.parse(date);
  return d == null
      ? 0
      : DateTime.utc(d.year, d.month, d.day).millisecondsSinceEpoch ~/
            Duration.millisecondsPerDay;
}

PriceLineStyle _styleAt(int index, ColorScheme scheme) {
  final List<Color> colors = <Color>[
    scheme.primary,
    scheme.tertiary,
    scheme.secondary,
  ];
  const List<List<double>> dashes = <List<double>>[
    <double>[],
    <double>[6, 4],
    <double>[2, 4],
  ];
  // Colours repeat after three stores; the dash shifts each round so no
  // two lines look the same.
  final int round = index ~/ colors.length;
  return PriceLineStyle(
    color: colors[index % colors.length],
    dash: dashes[(index + round) % dashes.length],
    shape: PriceMarkerShape.values[index % PriceMarkerShape.values.length],
  );
}

class _CurrencyChart extends ConsumerWidget {
  const _CurrencyChart({
    required this.currency,
    required this.series,
    required this.unit,
    required this.showCurrency,
  });

  final String currency;
  final List<PriceStoreSeries> series;
  final String unit;
  final bool showCurrency;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = numberLocaleOf(context, ref);
    final String dateLocale = Localizations.localeOf(context).toString();
    String storeName(PriceStoreSeries s) => s.store?.name ?? l10n.pbNoStore;
    final List<PriceSeriesPoint> all = <PriceSeriesPoint>[
      for (final PriceStoreSeries s in series) ...s.points,
    ];
    final List<String> dates = <String>{
      for (final PriceSeriesPoint p in all) p.observedOn,
    }.toList()..sort();
    final String first = dates.first;
    final String last = dates.last;
    final int start = _dayNumber(first);
    final int span = _dayNumber(last) - start;
    final List<PriceLine> lines = <PriceLine>[
      for (int i = 0; i < series.length; i++)
        PriceLine(
          label: storeName(series[i]),
          style: _styleAt(i, theme.colorScheme),
          points: <PriceLinePoint>[
            for (final PriceSeriesPoint p
                in <PriceSeriesPoint>[...series[i].points]..sort(
                  (PriceSeriesPoint a, PriceSeriesPoint b) =>
                      a.observedOn.compareTo(b.observedOn),
                ))
              PriceLinePoint(
                day: _dayNumber(p.observedOn) - start,
                value: p.perUnit.amountMinor,
                hollow: p.kind == PriceSeriesPointKind.seen,
              ),
          ],
        ),
    ];
    PriceSeriesPoint high = all.first;
    PriceSeriesPoint low = all.first;
    for (final PriceSeriesPoint p in all) {
      if (p.perUnit.amountMinor > high.perUnit.amountMinor) {
        high = p;
      }
      if (p.perUnit.amountMinor < low.perUnit.amountMinor) {
        low = p;
      }
    }
    final String? middle = span >= 2
        ? LocalDates.format(
            DateTime.utc(1970).add(Duration(days: start + span ~/ 2)),
          )
        : null;
    final TextStyle? axis = theme.textTheme.bodySmall;
    final String summary = <String>[
      l10n.pbChartSummary(series.length, all.length),
      l10n.pbChartRange(
        LocalDates.display(first, locale: dateLocale),
        LocalDates.display(last, locale: dateLocale),
      ),
    ].join(' ');
    final List<({PriceStoreSeries series, PriceSeriesPoint point})> rows =
        <({PriceStoreSeries series, PriceSeriesPoint point})>[
          for (final PriceStoreSeries s in series)
            for (final PriceSeriesPoint p in s.points) (series: s, point: p),
        ]..sort(
          (
            ({PriceStoreSeries series, PriceSeriesPoint point}) a,
            ({PriceStoreSeries series, PriceSeriesPoint point}) b,
          ) => b.point.observedOn.compareTo(a.point.observedOn),
        );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        if (showCurrency)
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.sm,
              Insets.md,
              Insets.xs,
            ),
            child: Semantics(
              header: true,
              child: Text(
                l10n.pbChartCurrency(currency),
                style: theme.textTheme.titleSmall,
              ),
            ),
          ),
        AccessibleChart(
          summary: summary,
          legend: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              for (final PriceLine line in lines)
                Padding(
                  padding: const EdgeInsets.only(bottom: Insets.xs),
                  child: Row(
                    children: <Widget>[
                      SizedBox(
                        width: 32,
                        height: 14,
                        child: CustomPaint(
                          painter: _LegendSwatchPainter(
                            style: line.style,
                            fill: theme.colorScheme.surface,
                          ),
                        ),
                      ),
                      const SizedBox(width: Insets.xs),
                      Expanded(child: Text(line.label, style: axis)),
                    ],
                  ),
                ),
              Wrap(
                spacing: Insets.md,
                runSpacing: Insets.xs,
                children: <Widget>[
                  _MarkerLegend(filled: true, label: l10n.pbKindBought),
                  _MarkerLegend(filled: false, label: l10n.pbKindSeen),
                ],
              ),
            ],
          ),
          chart: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Text(
                perUnitMoneyText(l10n, high.perUnit, unit, locale: locale),
                style: axis,
              ),
              const SizedBox(height: Insets.xs),
              SizedBox(
                height: 180,
                child: CustomPaint(
                  painter: PriceLinesPainter(
                    lines: lines,
                    span: span,
                    grid: theme.colorScheme.outlineVariant,
                    fill: theme.colorScheme.surface,
                  ),
                ),
              ),
              const SizedBox(height: Insets.xs),
              Text(
                perUnitMoneyText(l10n, low.perUnit, unit, locale: locale),
                style: axis,
              ),
              const SizedBox(height: Insets.xs),
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Expanded(
                    child: Text(
                      LocalDates.displayShort(first, locale: dateLocale),
                      style: axis,
                    ),
                  ),
                  if (middle != null)
                    Expanded(
                      child: Text(
                        LocalDates.displayShort(middle, locale: dateLocale),
                        style: axis,
                        textAlign: TextAlign.center,
                      ),
                    ),
                  if (last != first)
                    Expanded(
                      child: Text(
                        LocalDates.displayShort(last, locale: dateLocale),
                        style: axis,
                        textAlign: TextAlign.end,
                      ),
                    ),
                ],
              ),
            ],
          ),
          table: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              for (final ({PriceStoreSeries series, PriceSeriesPoint point}) r
                  in rows)
                MergeSemantics(
                  child: ListTile(
                    dense: true,
                    leading: Icon(
                      r.point.kind == PriceSeriesPointKind.seen
                          ? Icons.radio_button_unchecked
                          : Icons.circle,
                      size: 16,
                    ),
                    title: Text(
                      perUnitMoneyText(
                        l10n,
                        r.point.perUnit,
                        unit,
                        locale: locale,
                      ),
                    ),
                    subtitle: Text(
                      <String>[
                        LocalDates.display(
                          r.point.observedOn,
                          locale: dateLocale,
                        ),
                        storeName(r.series),
                        if (r.point.kind == PriceSeriesPointKind.seen)
                          l10n.pbKindSeen
                        else
                          l10n.pbKindBought,
                      ].join(' · '),
                    ),
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }
}

class _MarkerLegend extends StatelessWidget {
  const _MarkerLegend({required this.filled, required this.label});

  final bool filled;
  final String label;

  @override
  Widget build(BuildContext context) => Row(
    mainAxisSize: MainAxisSize.min,
    children: <Widget>[
      ExcludeSemantics(
        child: Icon(
          filled ? Icons.circle : Icons.radio_button_unchecked,
          size: 14,
        ),
      ),
      const SizedBox(width: Insets.xs),
      Flexible(
        child: Text(label, style: Theme.of(context).textTheme.bodySmall),
      ),
    ],
  );
}

/// Draws a marker of [shape] at [c]: filled, or hollow (a ring on the
/// surface colour) for a price check.
void _drawMarker(
  Canvas canvas,
  Offset c,
  PriceMarkerShape shape, {
  required Color color,
  required Color fill,
  required bool hollow,
  double r = 4.5,
}) {
  final Path path = switch (shape) {
    PriceMarkerShape.circle =>
      Path()..addOval(Rect.fromCircle(center: c, radius: r)),
    PriceMarkerShape.square =>
      Path()..addRect(Rect.fromCircle(center: c, radius: r * 0.9)),
    PriceMarkerShape.triangle =>
      Path()
        ..moveTo(c.dx, c.dy - r * 1.1)
        ..lineTo(c.dx + r * 1.1, c.dy + r * 0.9)
        ..lineTo(c.dx - r * 1.1, c.dy + r * 0.9)
        ..close(),
  };
  if (hollow) {
    canvas
      ..drawPath(path, Paint()..color = fill)
      ..drawPath(
        path,
        Paint()
          ..color = color
          ..style = PaintingStyle.stroke
          ..strokeWidth = 2,
      );
  } else {
    canvas.drawPath(path, Paint()..color = color);
  }
}

/// Draws [path] dashed with [dash] (solid when empty).
void _drawDashed(Canvas canvas, Path path, Paint paint, List<double> dash) {
  if (dash.isEmpty) {
    canvas.drawPath(path, paint);
    return;
  }
  for (final PathMetric metric in path.computeMetrics()) {
    double at = 0;
    int i = 0;
    while (at < metric.length) {
      final double length = dash[i % dash.length];
      if (i.isEven) {
        canvas.drawPath(metric.extractPath(at, at + length), paint);
      }
      at += length;
      i++;
    }
  }
}

/// Paints the per-unit price lines of one currency on one time axis (public
/// so tests can read what is drawn).
class PriceLinesPainter extends CustomPainter {
  /// Creates the painter.
  PriceLinesPainter({
    required this.lines,
    required this.span,
    required this.grid,
    required this.fill,
  });

  /// One line per store.
  final List<PriceLine> lines;

  /// Days from the first date to the last (0 for a single date).
  final int span;

  /// Guide line colour.
  final Color grid;

  /// Surface colour (inside hollow markers).
  final Color fill;

  @override
  void paint(Canvas canvas, Size size) {
    const double r = 6;
    final List<int> values = <int>[
      for (final PriceLine l in lines)
        for (final PriceLinePoint p in l.points) p.value,
    ];
    final Paint guide = Paint()
      ..color = grid
      ..strokeWidth = 1;
    canvas
      ..drawLine(const Offset(0, r), Offset(size.width, r), guide)
      ..drawLine(
        Offset(0, size.height - r),
        Offset(size.width, size.height - r),
        guide,
      );
    if (values.isEmpty) {
      return;
    }
    final int lo = values.reduce(math.min);
    final int hi = values.reduce(math.max);
    final double h = size.height - 2 * r;
    final double w = size.width - 2 * r;
    double x(int day) => span == 0 ? size.width / 2 : r + day / span * w;
    double y(int v) =>
        hi == lo ? size.height / 2 : r + h - ((v - lo) / (hi - lo)) * h;
    for (final PriceLine l in lines) {
      final Paint stroke = Paint()
        ..color = l.style.color
        ..style = PaintingStyle.stroke
        ..strokeWidth = 2
        ..strokeJoin = StrokeJoin.round
        ..strokeCap = StrokeCap.round;
      if (l.points.length > 1) {
        final Path path = Path()
          ..moveTo(x(l.points.first.day), y(l.points.first.value));
        for (final PriceLinePoint p in l.points.skip(1)) {
          path.lineTo(x(p.day), y(p.value));
        }
        _drawDashed(canvas, path, stroke, l.style.dash);
      }
      for (final PriceLinePoint p in l.points) {
        _drawMarker(
          canvas,
          Offset(x(p.day), y(p.value)),
          l.style.shape,
          color: l.style.color,
          fill: fill,
          hollow: p.hollow,
        );
      }
    }
  }

  @override
  bool shouldRepaint(PriceLinesPainter old) =>
      old.lines != lines ||
      old.span != span ||
      old.grid != grid ||
      old.fill != fill;
}

/// A legend sample of one store's line: its dash pattern and marker.
class _LegendSwatchPainter extends CustomPainter {
  _LegendSwatchPainter({required this.style, required this.fill});

  final PriceLineStyle style;
  final Color fill;

  @override
  void paint(Canvas canvas, Size size) {
    final double mid = size.height / 2;
    _drawDashed(
      canvas,
      Path()
        ..moveTo(0, mid)
        ..lineTo(size.width, mid),
      Paint()
        ..color = style.color
        ..style = PaintingStyle.stroke
        ..strokeWidth = 2,
      style.dash,
    );
    _drawMarker(
      canvas,
      Offset(size.width / 2, mid),
      style.shape,
      color: style.color,
      fill: fill,
      hollow: false,
    );
  }

  @override
  bool shouldRepaint(_LegendSwatchPainter old) =>
      old.style != style || old.fill != fill;
}

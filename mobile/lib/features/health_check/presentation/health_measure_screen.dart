import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/charts.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/health_check/application/health_check_providers.dart';
import 'package:montra_mobile/features/health_check/domain/health_check_display.dart';
import 'package:montra_mobile/features/health_check/presentation/health_check_widgets.dart';

/// One measure today and in every saved snapshot: a line with its list
/// equivalent (date, how it was saved, the figure, the band and the
/// thresholds then).
class HealthMeasureScreen extends ConsumerWidget {
  /// Creates the screen for [measureKey].
  const HealthMeasureScreen({required this.measureKey, super.key});

  /// The measure's wire key.
  final String measureKey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final bool known = healthMeasureKeys.contains(measureKey);
    return Scaffold(
      appBar: AppBar(title: Text(healthMeasureName(l10n, measureKey))),
      body: !known
          ? MessageStateView(
              icon: Icons.search_off,
              title: l10n.hcMeasureUnknown,
              body: l10n.hcReasonSourceUnavailable,
            )
          : AsyncValueView<HealthMeasureHistory>(
              value: ref.watch(healthHistoryProvider(measureKey)),
              loadingLabel: l10n.hcHistoryLoading,
              onRetry: () => ref.invalidate(healthHistoryProvider(measureKey)),
              data: (HealthMeasureHistory h) => _Body(history: h),
            ),
    );
  }
}

/// The figure of a history point (geometry only), or null without one.
int? _chartValue(HealthHistoryPoint p) {
  if (p.valueBp != null) {
    return p.valueBp;
  }
  if (p.valueMonths != null) {
    final List<String> parts = p.valueMonths!.replaceFirst('-', '').split('.');
    final int v =
        int.parse(parts[0]) * 100 +
        int.parse(parts.length > 1 ? parts[1] : '0');
    return p.valueMonths!.startsWith('-') ? -v : v;
  }
  return p.valueDays ?? p.valueCount;
}

class _Body extends StatelessWidget {
  const _Body({required this.history});

  final HealthMeasureHistory history;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final List<HealthHistoryPoint> points = history.points;
    final List<int> values = <int>[
      for (final HealthHistoryPoint p in points)
        if (_chartValue(p) != null) _chartValue(p)!,
    ];
    String figure(HealthHistoryPoint p) =>
        healthFigure(
          l10n,
          valueBp: p.valueBp,
          valueMonths: p.valueMonths,
          valueDays: p.valueDays,
          uncategorizedBp: p.uncategorizedBp,
          valueCount: p.valueCount,
          valueOf: p.valueOf,
        ) ??
        l10n.hcHistoryNoFigure;
    String kind(HealthHistoryPoint p) =>
        p.kind == HealthHistoryPointKind.monthly
        ? l10n.hcHistoryMonthly
        : l10n.hcHistoryManual;
    final Widget list = Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        for (final HealthHistoryPoint p in points.reversed)
          ListTile(
            title: Text(figure(p)),
            subtitle: Text(
              '${LocalDates.display(p.takenOn, locale: locale)} · ${kind(p)}\n'
              '${healthThresholdsText(l10n, p.thresholds)}',
            ),
            trailing: healthBandChip(l10n, p.band.json),
          ),
      ],
    );
    return ScrollableContent(
      children: <Widget>[
        HealthMeasureCard(measure: history.current, showHistoryLink: false),
        const SizedBox(height: Insets.md),
        SectionCard(
          title: l10n.hcHistoryTitle,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(l10n.hcHistoryHelp, style: muted),
            ),
            if (points.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(
                      l10n.hcHistoryEmpty,
                      style: theme.textTheme.titleSmall,
                    ),
                    Text(l10n.hcHistoryEmptyBody),
                  ],
                ),
              )
            else if (values.length > 1)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: AccessibleChart(
                  summary: l10n.hcHistorySummary(
                    points.length,
                    LocalDates.display(points.first.takenOn, locale: locale),
                    LocalDates.display(points.last.takenOn, locale: locale),
                  ),
                  chart: Sparkline(values: values),
                  table: list,
                ),
              )
            else
              list,
          ],
        ),
      ],
    );
  }
}

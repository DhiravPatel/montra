import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/charts.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/price_book/application/price_book_providers.dart';
import 'package:montra_mobile/features/price_book/presentation/price_book_widgets.dart';
import 'package:montra_mobile/features/price_book/presentation/price_point_sheets.dart';

/// A vehicle's fuel: mileage measured only between two full-tank fills
/// (partial fills carried into the next one), the km/L trend, cost per km
/// per currency, monthly fuel spend, every fill-up and the fills still
/// waiting for the next full tank.
class VehicleFuelScreen extends ConsumerWidget {
  /// Creates the screen for the Things I Own item [vehicleItemId].
  const VehicleFuelScreen({required this.vehicleItemId, super.key});

  /// The vehicle.
  final String vehicleItemId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<VehicleFuel> fuel = ref.watch(
      vehicleFuelProvider(vehicleItemId),
    );
    final VehicleFuel? v = fuel.value;
    final List<String> products = v?.vehicle.fuelProducts ?? const <String>[];
    return Scaffold(
      appBar: AppBar(title: Text(v?.vehicle.name ?? l10n.pbVehicleFuelTitle)),
      floatingActionButton: v == null || products.isEmpty || !v.vehicle.eligible
          ? null
          : FloatingActionButton.extended(
              heroTag: null,
              onPressed: () => _addFill(context, ref, products),
              icon: const Icon(Icons.local_gas_station_outlined),
              label: Text(l10n.pbAddFill),
            ),
      body: PriceBookValueView<VehicleFuel>(
        value: fuel,
        loadingLabel: l10n.pbLoadingFuel,
        onRetry: () => ref.invalidate(vehicleFuelProvider(vehicleItemId)),
        data: (VehicleFuel f) => RefreshIndicator(
          onRefresh: () async {
            ref.invalidate(vehicleFuelProvider(vehicleItemId));
            try {
              await ref.read(vehicleFuelProvider(vehicleItemId).future);
            } on Object {
              // Shown by the screen state.
            }
          },
          child: _Body(fuel: f),
        ),
      ),
    );
  }

  /// Opens the fill-up sheet for the vehicle's fuel product (asks which one
  /// when several are linked).
  Future<void> _addFill(
    BuildContext context,
    WidgetRef ref,
    List<String> productIds,
  ) async {
    final AppLocalizations l10n = context.l10n;
    String productId = productIds.first;
    if (productIds.length > 1) {
      final List<TrackedProduct> all = await ref.read(
        activeProductsProvider.future,
      );
      if (!context.mounted) {
        return;
      }
      final String? chosen = await showOptionSheet<String>(
        context,
        title: l10n.pbChooseFuel,
        options: <SheetOption<String>>[
          for (final TrackedProduct p in all)
            if (productIds.contains(p.id))
              SheetOption<String>(value: p.id, label: p.name),
        ],
      );
      if (chosen == null) {
        return;
      }
      productId = chosen;
    }
    try {
      final TrackedProductDetail product = await ref.read(
        trackedProductProvider(productId).future,
      );
      if (context.mounted) {
        await showFuelFillSheet(context, product: product);
      }
    } on Object catch (error) {
      if (context.mounted) {
        showSnack(context, priceBookError(l10n, error));
      }
    }
  }
}

class _Body extends ConsumerWidget {
  const _Body({required this.fuel});

  final VehicleFuel fuel;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = numberLocaleOf(context, ref);
    final String dateLocale = Localizations.localeOf(context).toString();
    final VehicleFuel f = fuel;
    final PriceDecimalRatio? kmpl = f.kmPerLitre;
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.md, Insets.md, 96),
      children: <Widget>[
        if (!f.vehicle.eligible) ...<Widget>[
          NoticeBanner(
            tone: NoticeTone.warning,
            message: l10n.pbVehicleNotEligibleLong,
          ),
          const SizedBox(height: Insets.md),
        ],
        Text(l10n.pbMileageMethod, style: theme.textTheme.bodyMedium),
        const SizedBox(height: Insets.md),
        SectionCard(
          title: l10n.pbFuelSummary,
          children: <Widget>[
            DetailRow(
              label: l10n.pbKmPerLitre,
              value: kmpl == null
                  ? l10n.pbMileageNotYet
                  : l10n.pbKmPerLitreValue(kmpl.value),
            ),
            if (kmpl != null)
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(
                  l10n.pbKmPerLitreFormula(f.distanceKm, f.litres, kmpl.value),
                  style: theme.textTheme.bodySmall,
                ),
              ),
            DetailRow(
              label: l10n.pbDistance,
              value: l10n.pbKmValue(f.distanceKm),
            ),
            DetailRow(label: l10n.pbLitresMeasured, value: f.litres),
            for (final FuelCostTotal c in f.costPerKm) ...<Widget>[
              DetailRow(
                label: l10n.pbCostPerKmIn(c.currency),
                semanticsValue: c.costPerKm.rounded.amount,
                child: PerUnitPriceText(amount: c.costPerKm, unit: 'km'),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(
                  l10n.pbCostPerKmFormula(
                    formatMoneyText(c.cost.rounded, locale),
                    c.distanceKm,
                    c.costPerKm.decimal,
                  ),
                  style: theme.textTheme.bodySmall,
                ),
              ),
            ],
          ],
        ),
        if (f.pendingPointIds.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          NoticeBanner(message: l10n.pbPendingFills(f.pendingPointIds.length)),
        ],
        const SizedBox(height: Insets.md),
        SectionCard(
          title: l10n.pbMileageTrend,
          children: <Widget>[
            if (f.segments.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(l10n.pbMileageNotYet),
              )
            else ...<Widget>[
              if (f.segments.length > 1)
                AccessibleChart(
                  summary: l10n.pbMileageChartSummary(f.segments.length),
                  chart: Sparkline(
                    values: <int>[
                      for (final FuelMileageSegment s in f.segments)
                        _hundredths(s.kmPerLitre.value),
                    ],
                  ),
                  table: Column(
                    children: <Widget>[
                      for (final FuelMileageSegment s in f.segments)
                        ListTile(
                          dense: true,
                          title: Text(
                            l10n.pbKmPerLitreValue(s.kmPerLitre.value),
                          ),
                          subtitle: Text(
                            LocalDates.displayRange(
                              s.fromOn,
                              s.toOn,
                              locale: dateLocale,
                            ),
                          ),
                        ),
                    ],
                  ),
                ),
              for (final FuelMileageSegment s in f.segments)
                FuelSegmentView(segment: s),
            ],
          ],
        ),
        if (f.monthly.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.pbMonthlyFuel,
            children: <Widget>[
              for (final FuelMonth m in f.monthly)
                DetailRow(
                  label: LocalDates.displayMonth(
                    '${m.month}-01',
                    locale: dateLocale,
                  ),
                  value: l10n.pbMonthLine(
                    formatMoneyText(m.spent, locale),
                    m.litres,
                    m.fills,
                  ),
                ),
            ],
          ),
        ],
        const SizedBox(height: Insets.md),
        SectionCard(
          title: l10n.pbFillsTitle,
          children: <Widget>[
            if (f.fills.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(
                  l10n.pbFillsEmpty,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            for (final PricePoint p in f.fills)
              ListTile(
                leading: Icon(
                  p.fuel?.fullTank ?? false
                      ? Icons.battery_full
                      : Icons.battery_3_bar,
                ),
                title: Text(
                  <String>[
                    LocalDates.display(p.observedOn, locale: dateLocale),
                    l10n.pbLitresValue(p.pack.size),
                    formatMoneyText(p.paid, locale),
                  ].join(' · '),
                ),
                subtitle: Text(
                  <String>[
                    if (p.fuel != null)
                      l10n.pbOdometerValue(p.fuel!.odometerKm),
                    if (p.fuel?.fullTank ?? false)
                      l10n.pbFullTank
                    else
                      l10n.pbPartialFill,
                    if (f.pendingPointIds.contains(p.id)) l10n.pbFillPending,
                    if (p.store != null) p.store!.name,
                  ].join(' · '),
                ),
                onTap: () =>
                    context.push(AppRoutes.priceBookProduct(p.productId)),
              ),
          ],
        ),
      ],
    );
  }

  /// A 2-decimal km/L value as hundredths, only to draw the trend line
  /// (relative heights); never shown.
  static int _hundredths(String value) {
    final List<String> parts = value.split('.');
    final int whole = int.tryParse(parts.first) ?? 0;
    final String frac = parts.length > 1
        ? parts[1].padRight(2, '0').substring(0, 2)
        : '00';
    return whole * 100 + (int.tryParse(frac) ?? 0);
  }
}

/// One full-to-full mileage measurement: dates and odometer readings,
/// distance, litres (partial fills carried in), km/L and cost per km.
class FuelSegmentView extends ConsumerWidget {
  /// Creates the view.
  const FuelSegmentView({required this.segment, super.key});

  /// The server's segment.
  final FuelMileageSegment segment;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = numberLocaleOf(context, ref);
    final String dateLocale = Localizations.localeOf(context).toString();
    final FuelMileageSegment s = segment;
    final PriceExactAmount? cost = s.cost;
    final PriceExactAmount? perKm = s.costPerKm;
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.sm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            LocalDates.displayRange(s.fromOn, s.toOn, locale: dateLocale),
            style: theme.textTheme.titleSmall,
          ),
          Text(
            l10n.pbKmPerLitreValue(s.kmPerLitre.value),
            style: theme.textTheme.titleMedium,
          ),
          Text(
            l10n.pbSegmentOdometer(s.fromKm, s.toKm, s.distanceKm),
            style: theme.textTheme.bodySmall,
          ),
          Text(
            l10n.pbSegmentLitres(s.litres, s.pointIds.length),
            style: theme.textTheme.bodySmall,
          ),
          Text(
            l10n.pbKmPerLitreFormula(
              s.distanceKm,
              s.litres,
              s.kmPerLitre.value,
            ),
            style: theme.textTheme.bodySmall,
          ),
          if (s.mixedCurrency)
            Text(l10n.pbSegmentMixed, style: theme.textTheme.bodySmall)
          else if (cost != null && perKm != null) ...<Widget>[
            Text(
              l10n.pbSegmentCost(formatMoneyText(cost.rounded, locale)),
              style: theme.textTheme.bodySmall,
            ),
            PerUnitPriceText(amount: perKm, unit: 'km'),
          ],
          const Divider(),
        ],
      ),
    );
  }
}

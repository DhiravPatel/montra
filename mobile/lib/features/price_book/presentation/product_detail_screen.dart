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
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/price_book/application/price_book_providers.dart';
import 'package:montra_mobile/features/price_book/data/price_book_api.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_codes.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_display.dart';
import 'package:montra_mobile/features/price_book/presentation/price_book_widgets.dart';
import 'package:montra_mobile/features/price_book/presentation/price_point_sheets.dart';

enum _ProductAction { edit, archive, restore, vehicle }

/// One tracked product: its latest per-unit price, the 12-month change
/// per currency (old and new averages shown), a per-unit chart with a line
/// per store (price checks hollow), the cheapest store in 90 days, pack-
/// size changes (shrinkflation flagged) and every point with what its
/// per-unit price is computed from and the usual-price hint it got.
class ProductDetailScreen extends ConsumerWidget {
  /// Creates the screen for [productId].
  const ProductDetailScreen({
    required this.productId,
    this.openFill = false,
    super.key,
  });

  /// The product.
  final String productId;

  /// Open the fill-up form once the product is shown (`?fill=1`: a
  /// receipt's fuel line), when it is fuel linked to a vehicle.
  final bool openFill;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<TrackedProductDetail> product = ref.watch(
      trackedProductProvider(productId),
    );
    final TrackedProductDetail? d = product.value;
    return Scaffold(
      appBar: AppBar(
        title: Text(d?.name ?? l10n.pbProductTitle),
        bottom: product.isLoading && product.hasValue
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
        actions: <Widget>[if (d != null) _Menu(product: d)],
      ),
      floatingActionButton: d == null || d.archived
          ? null
          : FloatingActionButton.extended(
              heroTag: null,
              onPressed: () => takesFillsOnly(d)
                  ? showFuelFillSheet(context, product: d)
                  : showPricePointSheet(context, product: d),
              icon: Icon(
                d.isFuel ? Icons.local_gas_station_outlined : Icons.add,
              ),
              label: Text(
                d.isFuel && d.vehicleItemId != null
                    ? l10n.pbAddFill
                    : l10n.pbAddPrice,
              ),
            ),
      body: PriceBookValueView<TrackedProductDetail>(
        value: product,
        loadingLabel: l10n.pbLoadingProduct,
        onRetry: () => ref.invalidate(trackedProductProvider(productId)),
        data: (TrackedProductDetail p) => _OpenFillOnce(
          open: openFill,
          product: p,
          child: RefreshIndicator(
            onRefresh: () =>
                ref.read(trackedProductProvider(productId).notifier).reload(),
            child: _Body(product: p),
          ),
        ),
      ),
    );
  }
}

/// Opens the fill-up sheet once, after the first frame that shows a fuel
/// product linked to a vehicle (anything else ignores the request).
class _OpenFillOnce extends StatefulWidget {
  const _OpenFillOnce({
    required this.open,
    required this.product,
    required this.child,
  });

  final bool open;
  final TrackedProductDetail product;
  final Widget child;

  @override
  State<_OpenFillOnce> createState() => _OpenFillOnceState();
}

class _OpenFillOnceState extends State<_OpenFillOnce> {
  bool _done = false;

  @override
  Widget build(BuildContext context) {
    if (!_done && widget.open) {
      _done = true;
      final TrackedProductDetail p = widget.product;
      if (!p.archived && takesFillsOnly(p)) {
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) {
            showFuelFillSheet(context, product: p);
          }
        });
      }
    }
    return widget.child;
  }
}

class _Menu extends ConsumerWidget {
  const _Menu({required this.product});

  final TrackedProductDetail product;

  Future<void> _run(
    BuildContext context,
    WidgetRef ref,
    _ProductAction action,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final TrackedProductController c = ref.read(
      trackedProductProvider(product.id).notifier,
    );
    switch (action) {
      case _ProductAction.edit:
        await context.push(AppRoutes.priceBookEdit(product.id));
      case _ProductAction.vehicle:
        await context.push(AppRoutes.priceBookVehicle(product.vehicleItemId!));
      case _ProductAction.archive:
        final bool ok = await showConfirmDialog(
          context,
          title: l10n.pbArchiveConfirmTitle,
          body: l10n.pbArchiveConfirmBody,
          confirmLabel: l10n.pbArchive,
        );
        if (ok && context.mounted) {
          await runPriceBookAction(
            context,
            ref,
            product.id,
            c.archive,
            message: l10n.pbArchivedDone,
          );
        }
      case _ProductAction.restore:
        await runPriceBookAction(
          context,
          ref,
          product.id,
          c.restore,
          message: l10n.pbRestoredDone,
        );
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return PopupMenuButton<_ProductAction>(
      tooltip: l10n.actionMore,
      onSelected: (_ProductAction a) => _run(context, ref, a),
      itemBuilder: (BuildContext context) => <PopupMenuEntry<_ProductAction>>[
        PopupMenuItem<_ProductAction>(
          value: _ProductAction.edit,
          child: Text(l10n.actionEdit),
        ),
        if (product.isFuel && product.vehicleItemId != null)
          PopupMenuItem<_ProductAction>(
            value: _ProductAction.vehicle,
            child: Text(l10n.pbVehicleFuelOpen),
          ),
        if (product.archived)
          PopupMenuItem<_ProductAction>(
            value: _ProductAction.restore,
            child: Text(l10n.pbRestore),
          )
        else
          PopupMenuItem<_ProductAction>(
            value: _ProductAction.archive,
            child: Text(l10n.pbArchive),
          ),
      ],
    );
  }
}

class _Body extends ConsumerWidget {
  const _Body({required this.product});

  final TrackedProductDetail product;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TrackedProductDetail p = product;
    final String unit = p.unit.json;
    final LatestPrice? latest = p.latest;
    final Set<String> flags = detailFlags(p);
    final String dateLocale = Localizations.localeOf(context).toString();
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.md, Insets.md, 96),
      children: <Widget>[
        if (p.archived) ...<Widget>[
          NoticeBanner(
            tone: NoticeTone.warning,
            message: l10n.pbArchivedNotice,
            action: OutlinedButton.icon(
              onPressed: () => runPriceBookAction(
                context,
                ref,
                p.id,
                ref.read(trackedProductProvider(p.id).notifier).restore,
                message: l10n.pbRestoredDone,
              ),
              icon: const Icon(Icons.unarchive_outlined),
              label: Text(l10n.pbRestore),
            ),
          ),
          const SizedBox(height: Insets.md),
        ],
        SectionCard(
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    l10n.pbLatestPerUnit(priceUnitWord(l10n, unit)),
                    style: theme.textTheme.labelLarge,
                  ),
                  if (latest == null)
                    Text(l10n.pbNoPricesYet(priceUnitWord(l10n, unit)))
                  else ...<Widget>[
                    PerUnitPriceText(
                      amount: latest.perUnit,
                      unit: unit,
                      style: theme.textTheme.headlineMedium,
                    ),
                    Text(
                      <String>[
                        LocalDates.display(
                          latest.observedOn,
                          locale: dateLocale,
                        ),
                        if (latest.store != null) latest.store!.name,
                        if (latest.kind == LatestPriceKind.seen)
                          l10n.pbKindSeen,
                      ].join(' · '),
                      style: theme.textTheme.bodySmall,
                    ),
                  ],
                  if (flags.isNotEmpty) ...<Widget>[
                    const SizedBox(height: Insets.sm),
                    ProductFlagLabels(flags),
                  ],
                ],
              ),
            ),
            DetailRow(
              label: l10n.pbUnitLabel,
              value: priceUnitWord(l10n, unit),
            ),
            DetailRow(
              label: l10n.pbDefaultPackLabel,
              value: packText(l10n, p.defaultPack),
            ),
            if ((p.group ?? '').isNotEmpty)
              DetailRow(label: l10n.pbGroupLabel, value: p.group),
            if (p.isFuel)
              DetailRow(
                label: l10n.pbVehicleLabel,
                value: p.vehicleName ?? l10n.pbVehicleMissing,
                onTap: p.vehicleItemId == null
                    ? null
                    : () => context.push(
                        AppRoutes.priceBookVehicle(p.vehicleItemId!),
                      ),
              ),
            DetailRow(label: l10n.pbPointCount, value: '${p.pointCount}'),
            if ((p.notes ?? '').isNotEmpty)
              DetailRow(label: l10n.pbNotesLabel, value: p.notes),
          ],
        ),
        if (!p.archived) ...<Widget>[
          const SizedBox(height: Insets.sm),
          Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.sm,
            children: <Widget>[
              // Fuel linked to a vehicle is bought only as a fill-up (the
              // button below the app bar); by hand it takes price checks.
              OutlinedButton.icon(
                onPressed: () => showPricePointSheet(
                  context,
                  product: p,
                  seen: true,
                  onRecordFill: takesFillsOnly(p)
                      ? () => showFuelFillSheet(context, product: p)
                      : null,
                ),
                icon: const Icon(Icons.radio_button_unchecked),
                label: Text(l10n.pbPriceCheck),
              ),
            ],
          ),
          if (p.isFuel && p.vehicleItemId == null) ...<Widget>[
            const SizedBox(height: Insets.sm),
            NoticeBanner(
              tone: NoticeTone.warning,
              message: l10n.pbErrFuelVehicleRequired,
            ),
          ],
        ],
        if (p.changes.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          _Changes(product: p),
        ],
        if (p.series.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.pbChartTitle,
            children: <Widget>[StoreSeriesChart(series: p.series, unit: unit)],
          ),
        ],
        if (p.cheapest90d.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.pbCheapestTitle,
            children: <Widget>[
              for (final CheapestStore c in p.cheapest90d)
                Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: Insets.md,
                    vertical: Insets.sm,
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(c.store.name, style: theme.textTheme.titleSmall),
                      PerUnitPriceText(amount: c.perUnit, unit: unit),
                      Text(
                        l10n.pbCheapestDetail(
                          LocalDates.display(c.observedOn, locale: dateLocale),
                          c.considered,
                          c.stores,
                        ),
                        style: theme.textTheme.bodySmall,
                      ),
                    ],
                  ),
                ),
            ],
          ),
        ],
        if (p.packChanges.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.pbPackChangesTitle,
            children: <Widget>[
              for (final PricePackChange c in p.packChanges)
                Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: Insets.md,
                    vertical: Insets.sm,
                  ),
                  child: PackChangeText(change: c),
                ),
            ],
          ),
        ],
        const SizedBox(height: Insets.md),
        SectionCard(
          title: l10n.pbPointsTitle,
          children: <Widget>[
            if (p.points.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(
                  l10n.pbPointsEmpty,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            _PointsList(product: p),
          ],
        ),
        if (p.captureRules.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.pbRulesSection,
            children: <Widget>[
              for (final PriceCaptureRule r in p.captureRules)
                ListTile(
                  leading: const Icon(Icons.rule),
                  title: Text(
                    l10n.pbRuleLine(
                      matchTypeWord(l10n, r.matchType.json),
                      r.pattern,
                    ),
                  ),
                  subtitle: Text(
                    r.merchantNames.isEmpty
                        ? l10n.pbRuleAnyStore
                        : r.merchantNames.join(', '),
                  ),
                ),
            ],
          ),
        ],
      ],
    );
  }
}

class _Changes extends ConsumerWidget {
  const _Changes({required this.product});

  final TrackedProductDetail product;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String unit = product.unit.json;
    return SectionCard(
      title: l10n.pbChangesTitle,
      children: <Widget>[
        for (final PriceChange c in product.changes)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.sm,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(c.currency, style: theme.textTheme.titleSmall),
                const SizedBox(height: Insets.xs),
                ChangeChip(c.change),
                const SizedBox(height: Insets.xs),
                Text(
                  l10n.pbChangeEarlier(c.earlierPoints),
                  style: theme.textTheme.bodySmall,
                ),
                PerUnitPriceText(amount: c.oldAverage, unit: unit),
                Text(
                  l10n.pbChangeRecent(c.recentPoints),
                  style: theme.textTheme.bodySmall,
                ),
                PerUnitPriceText(amount: c.newAverage, unit: unit),
                Text(
                  l10n.pbChangeFormula(c.change.percent),
                  style: theme.textTheme.bodySmall,
                ),
              ],
            ),
          ),
      ],
    );
  }
}

/// One price point: date, store, bought or "seen, not bought" (hollow),
/// what was paid for how much, the per-unit price with its formula and
/// rounding, any discount, fill-up details and the usual-price hint. Tap
/// to change or delete it.
class PricePointTile extends ConsumerWidget {
  /// Creates the tile.
  const PricePointTile({required this.point, required this.product, super.key});

  /// The point.
  final PricePoint point;

  /// Its product.
  final TrackedProductDetail product;

  Future<void> _options(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final String? choice = await showOptionSheet<String>(
      context,
      title: l10n.pbPointOptions,
      options: <SheetOption<String>>[
        SheetOption<String>(
          value: 'edit',
          label: l10n.pbEditPoint,
          icon: Icons.edit_outlined,
        ),
        SheetOption<String>(
          value: 'delete',
          label: l10n.pbDeletePoint,
          icon: Icons.delete_outline,
          destructive: true,
        ),
      ],
    );
    if (!context.mounted) {
      return;
    }
    switch (choice) {
      case 'edit':
        await showPricePointSheet(context, product: product, point: point);
      case 'delete':
        final bool ok = await showConfirmDialog(
          context,
          title: l10n.pbDeletePointTitle,
          body: point.fuel != null
              ? l10n.pbDeleteFillBody
              : l10n.pbDeletePointBody,
          confirmLabel: l10n.actionDelete,
          destructive: true,
        );
        if (ok && context.mounted) {
          await runPriceBookAction(
            context,
            ref,
            product.id,
            () => ref
                .read(trackedProductProvider(product.id).notifier)
                .deletePoint(point),
            message: l10n.pbPointDeleted,
          );
        }
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = numberLocaleOf(context, ref);
    final String dateLocale = Localizations.localeOf(context).toString();
    final PricePoint pt = point;
    final String unit = product.unit.json;
    final bool seen = pt.kind == PricePointKind.seen;
    final UsualPrice? usual = pt.usual;
    final FuelDetails? fuel = pt.fuel;
    return Semantics(
      button: true,
      onTapHint: l10n.pbPointTapHint,
      child: InkWell(
        onTap: () => _options(context, ref),
        child: Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: Insets.md,
            vertical: Insets.sm,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  Text(
                    LocalDates.display(pt.observedOn, locale: dateLocale),
                    style: theme.textTheme.titleSmall,
                  ),
                  PointKindLabel(seen: seen),
                  Text(
                    pointSourceWord(l10n, pt.source.json),
                    style: theme.textTheme.bodySmall,
                  ),
                ],
              ),
              if (pt.store != null) Text(pt.store!.name),
              PerUnitPriceText(
                amount: pt.perUnit,
                unit: unit,
                style: theme.textTheme.titleMedium,
              ),
              Text(
                l10n.pbPaidLine(
                  formatMoneyText(pt.paid, locale),
                  pt.quantity,
                  packText(l10n, pt.pack),
                ),
              ),
              Text(
                perUnitFormula(l10n, pt, unit, locale: locale),
                style: theme.textTheme.bodySmall,
              ),
              if (pt.mrp != null && pt.discount != null)
                Text(
                  l10n.pbDiscountLine(
                    formatMoneyText(pt.mrp!, locale),
                    formatMoneyText(pt.discount!, locale),
                  ),
                  style: theme.textTheme.bodySmall,
                ),
              if (fuel != null)
                Text(
                  <String>[
                    l10n.pbOdometerValue(fuel.odometerKm),
                    if (fuel.fullTank) l10n.pbFullTank else l10n.pbPartialFill,
                    if (fuel.pricePerLitre != null)
                      l10n.pbPerLitreValue(
                        formatMoneyText(fuel.pricePerLitre!, locale),
                      ),
                  ].join(' · '),
                  style: theme.textTheme.bodySmall,
                ),
              if ((pt.note ?? '').isNotEmpty)
                Text(pt.note!, style: theme.textTheme.bodySmall),
              if (usual != null && usual.triggered) ...<Widget>[
                const SizedBox(height: Insets.sm),
                UsualPriceHint(usual: usual, perUnit: pt.perUnit, unit: unit),
              ],
              const Divider(),
            ],
          ),
        ),
      ),
    );
  }
}

/// Every price of a product: the newest 200 come with the product page;
/// older ones are read a page at a time when the person asks.
class _PointsList extends ConsumerStatefulWidget {
  const _PointsList({required this.product});

  final TrackedProductDetail product;

  @override
  ConsumerState<_PointsList> createState() => _PointsListState();
}

class _PointsListState extends ConsumerState<_PointsList> {
  List<PricePoint>? _all;
  String? _cursor;
  bool _loading = false;

  @override
  void didUpdateWidget(_PointsList old) {
    super.didUpdateWidget(old);
    if (old.product.version != widget.product.version) {
      _all = null;
      _cursor = null;
    }
  }

  Future<void> _more() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _loading = true);
    try {
      final PriceBookApi api = ref.read(priceBookApiProvider);
      final List<PricePoint> all = <PricePoint>[...?_all];
      String? cursor = _cursor;
      do {
        final page = await api.points(widget.product.id, cursor: cursor);
        all.addAll(page.items);
        cursor = page.nextCursor;
      } while (all.length <= widget.product.points.length && cursor != null);
      if (!mounted) return;
      setState(() {
        _all = all;
        _cursor = cursor;
      });
    } on Object catch (error) {
      if (mounted) showSnack(context, priceBookError(l10n, error));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final TrackedProductDetail p = widget.product;
    final List<PricePoint> points = _all ?? p.points;
    final bool more = _all == null
        ? p.pointCount > p.points.length
        : _cursor != null;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        for (final PricePoint point in points)
          PricePointTile(point: point, product: p),
        if (more)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: OutlinedButton(
              onPressed: _loading ? null : _more,
              child: Text(l10n.pbPointsOlder(points.length, p.pointCount)),
            ),
          ),
      ],
    );
  }
}

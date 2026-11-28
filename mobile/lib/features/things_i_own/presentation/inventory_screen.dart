import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/files/file_widgets.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/things_i_own/application/things_i_own_providers.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_codes.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_display.dart';
import 'package:montra_mobile/features/things_i_own/presentation/owned_item_sheets.dart';
import 'package:montra_mobile/features/things_i_own/presentation/things_i_own_widgets.dart';

/// The home inventory for insurance: items grouped by room or category,
/// valued at the value (the current value entered, or straight-line
/// depreciation, always "estimated") or the purchase price, with totals per
/// currency (never added across currencies), and a PDF or CSV export
/// shared through the share sheet.
class InventoryScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const InventoryScreen({super.key});

  @override
  ConsumerState<InventoryScreen> createState() => _InventoryScreenState();
}

class _InventoryScreenState extends ConsumerState<InventoryScreen> {
  String _groupBy = 'room';
  String _valuation = 'value';
  bool _photos = false;
  bool _exporting = false;

  InventoryQuery get _query => (groupBy: _groupBy, valuation: _valuation);

  Future<void> _export(String format) async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _exporting = true);
    try {
      final ThingsIOwnApi api = ref.read(thingsIOwnApiProvider);
      final InventoryExport export = await api.exportInventory(
        InventoryExportInput(
          format: InventoryExportInputFormat.fromJson(format),
          groupBy: InventoryExportInputGroupBy.fromJson(_groupBy),
          valuation: InventoryExportInputValuation.fromJson(_valuation),
          photos: format == 'pdf' ? _photos : null,
        ),
        key: Idempotency.generateKey(),
      );
      final Access access = await api.exportAccess(export.fileId);
      final DownloadedFile file = await ref
          .read(fileDownloaderProvider)
          .fetch(access);
      if (mounted) {
        await shareDownloadedFile(context, ref, file);
      }
    } on ApiException catch (error) {
      if (mounted) {
        showSnack(context, thingsIOwnError(l10n, error));
      }
    } finally {
      if (mounted) {
        setState(() => _exporting = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<Inventory> inv = ref.watch(inventoryProvider(_query));
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.tioInventoryTitle),
        bottom: _exporting
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
      ),
      body: AsyncValueView<Inventory>(
        value: inv,
        loadingLabel: l10n.tioLoadingInventory,
        onRetry: () => ref.invalidate(inventoryProvider(_query)),
        data: (Inventory data) => RefreshIndicator(
          onRefresh: () async {
            ref.invalidate(inventoryProvider(_query));
            try {
              await ref.read(inventoryProvider(_query).future);
            } on Object {
              // Shown by the screen state.
            }
          },
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.only(bottom: Insets.xl),
            children: <Widget>[
              ContentFrame(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: <Widget>[
                    ChoiceRow<String>(
                      label: l10n.tioInventoryGroupBy,
                      options: <(String, String)>[
                        ('room', l10n.tioInventoryByRoom),
                        ('category', l10n.tioInventoryByCategory),
                      ],
                      selected: _groupBy,
                      onSelected: (String v) => setState(() => _groupBy = v),
                    ),
                    const SizedBox(height: Insets.md),
                    ChoiceRow<String>(
                      label: l10n.tioInventoryValuation,
                      options: <(String, String)>[
                        ('value', l10n.tioInventoryValueNow),
                        ('purchase', l10n.tioInventoryPurchasePrice),
                      ],
                      selected: _valuation,
                      onSelected: (String v) => setState(() => _valuation = v),
                    ),
                    const SizedBox(height: Insets.sm),
                    Text(
                      l10n.tioInventoryValueHelp,
                      style: Theme.of(context).textTheme.bodySmall?.copyWith(
                        color: Theme.of(context).colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
              if (data.count == 0)
                MessageStateView(
                  icon: Icons.home_work_outlined,
                  title: l10n.tioInventoryEmptyTitle,
                  body: l10n.tioInventoryEmptyBody,
                  action: FilledButton.icon(
                    onPressed: () => context.push(AppRoutes.thingsIOwnNew),
                    icon: const Icon(Icons.add),
                    label: Text(l10n.tioAddFirst),
                  ),
                )
              else ...<Widget>[
                ContentFrame(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: <Widget>[
                      SectionHeading(l10n.tioInventoryTotals(data.count)),
                      // One hero per currency: totals are never added
                      // together.
                      for (final InventoryTotal t in data.totals) ...<Widget>[
                        const SizedBox(height: Insets.sm + Insets.xs),
                        HeroSurface(child: _TotalHero(total: t)),
                      ],
                      if (data.totals.length > 1) ...<Widget>[
                        const SizedBox(height: Insets.sm),
                        Text(
                          l10n.tioCostPerCurrencyNote,
                          style: Theme.of(context).textTheme.bodySmall
                              ?.copyWith(
                                color: Theme.of(context)
                                    .colorScheme
                                    .onSurfaceVariant,
                              ),
                        ),
                      ],
                    ],
                  ),
                ),
                ContentFrame(
                  child: SectionCard(
                    title: l10n.tioInventoryExport,
                    children: <Widget>[
                      SwitchListTile(
                        title: Text(l10n.tioInventoryPhotos),
                        value: _photos,
                        onChanged: (bool v) => setState(() => _photos = v),
                      ),
                      Padding(
                        padding: const EdgeInsets.all(Insets.md),
                        child: Wrap(
                          spacing: Insets.sm,
                          runSpacing: Insets.sm,
                          children: <Widget>[
                            FilledButton.icon(
                              onPressed: _exporting
                                  ? null
                                  : () => _export('pdf'),
                              icon: const Icon(Icons.picture_as_pdf_outlined),
                              label: Text(l10n.tioInventoryExportPdf),
                            ),
                            OutlinedButton.icon(
                              onPressed: _exporting
                                  ? null
                                  : () => _export('csv'),
                              icon: const Icon(Icons.table_chart_outlined),
                              label: Text(l10n.tioInventoryExportCsv),
                            ),
                          ],
                        ),
                      ),
                      Padding(
                        padding: const EdgeInsets.fromLTRB(
                          Insets.md,
                          0,
                          Insets.md,
                          Insets.md,
                        ),
                        child: Text(
                          l10n.tioInventoryExportHelp,
                          style: Theme.of(context).textTheme.bodySmall
                              ?.copyWith(
                                color: Theme.of(context)
                                    .colorScheme
                                    .onSurfaceVariant,
                              ),
                        ),
                      ),
                    ],
                  ),
                ),
                for (final InventoryGroup g in data.groups)
                  ContentFrame(
                    child: SectionCard(
                      title: g.label ?? l10n.tioInventoryUnassigned,
                      children: <Widget>[
                        for (final InventoryTotal t in g.totals)
                          DetailRow(
                            label: l10n.tioInventoryGroupTotal(
                              t.value.currency,
                            ),
                            child: MaybeEstimatedMoney(
                              t.value,
                              estimated: t.estimated,
                            ),
                          ),
                        for (final InventoryItem i in g.items)
                          ListTile(
                            title: Text(i.name),
                            subtitle: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: <Widget>[
                                Text(
                                  <String>[
                                    ?i.model,
                                    if (i.serialNumber case final String s)
                                      l10n.tioSerialValue(s),
                                    if (i.status.json != 'owned')
                                      ownedStatusWord(l10n, i.status.json),
                                  ].join(' · '),
                                ),
                                MaybeEstimatedMoney(
                                  i.value.amount,
                                  estimated: i.value.estimated,
                                  label: l10n.tioValueLabel,
                                ),
                              ],
                            ),
                            onTap: () =>
                                context.push(AppRoutes.ownedItem(i.id)),
                          ),
                      ],
                    ),
                  ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

/// One currency's inventory total as the headline figure on the hero
/// surface ("estimated" stays next to an estimated figure).
class _TotalHero extends StatelessWidget {
  const _TotalHero({required this.total});

  final InventoryTotal total;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    return MergeSemantics(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            context.l10n.tioInventoryTotalIn(total.value.currency),
            style: theme.textTheme.bodyMedium?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: Insets.xs),
          MaybeEstimatedMoney(
            total.value,
            estimated: total.estimated,
            style: theme.textTheme.headlineLarge,
          ),
        ],
      ),
    );
  }
}

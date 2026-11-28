import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/price_book/application/price_book_providers.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_codes.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_display.dart';
import 'package:montra_mobile/features/price_book/presentation/price_book_widgets.dart';

/// My Price Book: the products the user tracks, grouped (so brands of one
/// group sit together), each with its latest per-unit price (rounding
/// shown), the 12-month change chip and its flags. Search covers name and
/// group; archived products have their own filter.
class PriceBookScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const PriceBookScreen({super.key});

  @override
  ConsumerState<PriceBookScreen> createState() => _PriceBookScreenState();
}

class _PriceBookScreenState extends ConsumerState<PriceBookScreen> {
  final TextEditingController _search = TextEditingController();
  Timer? _debounce;
  String _status = 'active';
  String? _q;

  PriceListQuery get _query => PriceListQuery(status: _status, q: _q);

  @override
  void dispose() {
    _debounce?.cancel();
    _search.dispose();
    super.dispose();
  }

  void _onSearch(String text) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 350), () {
      final String t = text.trim();
      if (mounted) {
        setState(() => _q = t.isEmpty ? null : t);
      }
    });
  }

  Future<void> _refresh() async {
    ref.invalidate(priceListProvider(_query));
    try {
      await ref.read(priceListProvider(_query).future);
    } on Object {
      // Shown by the list state.
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<TrackedProduct>> products = ref.watch(
      priceListProvider(_query),
    );
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.pbTitle),
        actions: <Widget>[
          IconButton(
            tooltip: l10n.pbInflationTitle,
            icon: const Icon(Icons.query_stats),
            onPressed: () => context.push(AppRoutes.priceBookInflation),
          ),
          IconButton(
            tooltip: l10n.pbSettingsTitle,
            icon: const Icon(Icons.tune),
            onPressed: () => context.push(AppRoutes.priceBookSettings),
          ),
        ],
      ),
      floatingActionButton: FloatingActionButton.extended(
        heroTag: null,
        onPressed: () => context.push(AppRoutes.priceBookNew),
        icon: const Icon(Icons.add),
        label: Text(l10n.pbAddProduct),
      ),
      body: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.sm,
              Insets.md,
              0,
            ),
            child: TextField(
              controller: _search,
              onChanged: _onSearch,
              textInputAction: TextInputAction.search,
              decoration: InputDecoration(
                labelText: l10n.pbSearchLabel,
                prefixIcon: const Icon(Icons.search),
              ),
            ),
          ),
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.sm,
            ),
            child: Semantics(
              container: true,
              label: l10n.pbFilterLabel,
              child: Row(
                children: <Widget>[
                  for (final (String wire, String label) in <(String, String)>[
                    ('active', l10n.pbFilterActive),
                    ('archived', l10n.pbFilterArchived),
                    ('all', l10n.pbFilterAll),
                  ])
                    Padding(
                      padding: const EdgeInsetsDirectional.only(end: Insets.sm),
                      child: ChoiceChip(
                        label: Text(label),
                        selected: _status == wire,
                        onSelected: (_) => setState(() => _status = wire),
                      ),
                    ),
                ],
              ),
            ),
          ),
          Expanded(
            child: AsyncValueView<List<TrackedProduct>>(
              value: products,
              onRetry: _refresh,
              loadingLabel: l10n.pbLoadingProducts,
              data: (List<TrackedProduct> list) => RefreshIndicator(
                onRefresh: _refresh,
                child: list.isEmpty
                    ? ListView(
                        physics: const AlwaysScrollableScrollPhysics(),
                        children: <Widget>[
                          Padding(
                            padding: const EdgeInsets.only(top: Insets.lg),
                            child: _Empty(
                              status: _status,
                              searching: _q != null,
                            ),
                          ),
                        ],
                      )
                    : _GroupedList(products: list),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _GroupedList extends StatelessWidget {
  const _GroupedList({required this.products});

  final List<TrackedProduct> products;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final List<({String? group, List<TrackedProduct> products})> groups =
        groupProducts(products);
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(Insets.sm, 0, Insets.sm, 96),
      children: <Widget>[
        for (final ({String? group, List<TrackedProduct> products}) g
            in groups) ...<Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.sm,
              Insets.md,
              Insets.sm,
              Insets.xs,
            ),
            child: Semantics(
              header: true,
              child: Text(
                g.group ?? l10n.pbNoGroup,
                style: Theme.of(context).textTheme.titleMedium,
              ),
            ),
          ),
          for (final TrackedProduct p in g.products) TrackedProductTile(p),
        ],
      ],
    );
  }
}

/// A product in the list: name, latest per-unit price, when and where,
/// the 12-month change and flags.
class TrackedProductTile extends ConsumerWidget {
  /// Creates the tile.
  const TrackedProductTile(this.product, {super.key});

  /// The product.
  final TrackedProduct product;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String dateLocale = Localizations.localeOf(context).toString();
    final TrackedProduct p = product;
    final LatestPrice? latest = p.latest;
    final Set<String> flags = productFlags(p);
    final PriceChange? change = p.change12m;
    return Card(
      margin: const EdgeInsets.symmetric(vertical: Insets.xs),
      child: InkWell(
        onTap: () => context.push(AppRoutes.priceBookProduct(p.id)),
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
                      p.isFuel
                          ? Icons.local_gas_station_outlined
                          : Icons.sell_outlined,
                    ),
                  ),
                  const SizedBox(width: Insets.sm),
                  Expanded(
                    child: Text(p.name, style: theme.textTheme.titleMedium),
                  ),
                ],
              ),
              const SizedBox(height: Insets.xs),
              if (latest == null)
                Text(
                  l10n.pbNoPricesYet(priceUnitWord(l10n, p.unit.json)),
                  style: theme.textTheme.bodyMedium,
                )
              else ...<Widget>[
                PerUnitPriceText(
                  amount: latest.perUnit,
                  unit: p.unit.json,
                  style: theme.textTheme.titleLarge,
                ),
                Text(
                  <String>[
                    LocalDates.display(latest.observedOn, locale: dateLocale),
                    if (latest.store != null) latest.store!.name,
                    if (latest.kind == LatestPriceKind.seen) l10n.pbKindSeen,
                  ].join(' · '),
                  style: theme.textTheme.bodySmall,
                ),
              ],
              if (change != null || flags.isNotEmpty || p.archived) ...<Widget>[
                const SizedBox(height: Insets.sm),
                Wrap(
                  spacing: Insets.sm,
                  runSpacing: Insets.xs,
                  children: <Widget>[
                    if (change != null) ChangeChip(change.change),
                    if (flags.isNotEmpty) ProductFlagLabels(flags),
                    if (p.archived)
                      Chip(
                        avatar: const Icon(Icons.archive_outlined, size: 18),
                        label: Text(l10n.pbArchived),
                      ),
                  ],
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _Empty extends StatelessWidget {
  const _Empty({required this.status, required this.searching});

  final String status;
  final bool searching;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    if (searching) {
      return MessageStateView(
        icon: Icons.search_off_outlined,
        title: l10n.pbEmptySearchTitle,
        body: l10n.pbEmptySearchBody,
      );
    }
    if (status == 'archived') {
      return MessageStateView(
        icon: Icons.archive_outlined,
        title: l10n.pbEmptyArchivedTitle,
        body: l10n.pbEmptyArchivedBody,
      );
    }
    return MessageStateView(
      icon: Icons.sell_outlined,
      title: l10n.pbEmptyTitle,
      body: l10n.pbEmptyBody,
      action: FilledButton.icon(
        onPressed: () => context.push(AppRoutes.priceBookNew),
        icon: const Icon(Icons.add),
        label: Text(l10n.pbAddFirst),
      ),
    );
  }
}

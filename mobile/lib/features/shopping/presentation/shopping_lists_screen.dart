import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/shopping/application/shopping_providers.dart';
import 'package:montra_mobile/features/shopping/presentation/shopping_sheets.dart';
import 'package:montra_mobile/features/shopping/presentation/shopping_widgets.dart';

/// Shopping lists (WAVE4 §4): yours and the ones shared with you, active,
/// done or archived, each with its estimated total and how many items it
/// leaves out.
class ShoppingListsScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const ShoppingListsScreen({super.key});

  @override
  ConsumerState<ShoppingListsScreen> createState() =>
      _ShoppingListsScreenState();
}

class _ShoppingListsScreenState extends ConsumerState<ShoppingListsScreen> {
  String _status = 'active';

  Future<void> _refresh() async {
    ref.invalidate(shoppingListsProvider(_status));
    try {
      await ref.read(shoppingListsProvider(_status).future);
    } on Object {
      // Shown by the list state.
    }
  }

  Future<void> _create() async {
    final ShoppingListDetail? created =
        await showShoppingSheet<ShoppingListDetail>(
          context,
          const ShoppingListFormSheet(),
        );
    if (created != null && mounted) {
      await context.push(AppRoutes.shoppingList(created.list.id));
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<ShoppingList>> lists = ref.watch(
      shoppingListsProvider(_status),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.shopTitle)),
      floatingActionButton: FloatingActionButton.extended(
        heroTag: null,
        onPressed: _create,
        icon: const Icon(Icons.add),
        label: Text(l10n.shopNewList),
      ),
      body: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.sm,
            ),
            child: Semantics(
              container: true,
              label: l10n.shopFilterLabel,
              child: Row(
                children: <Widget>[
                  for (final (String wire, String label) in <(String, String)>[
                    ('active', l10n.shopFilterActive),
                    ('done', l10n.shopFilterDone),
                    ('archived', l10n.shopFilterArchived),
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
            child: AsyncValueView<List<ShoppingList>>(
              value: lists,
              onRetry: _refresh,
              loadingLabel: l10n.shopLoading,
              data: (List<ShoppingList> all) => RefreshIndicator(
                onRefresh: _refresh,
                child: ListView(
                  physics: const AlwaysScrollableScrollPhysics(),
                  padding: const EdgeInsets.fromLTRB(
                    Insets.sm,
                    0,
                    Insets.sm,
                    96,
                  ),
                  children: <Widget>[
                    if (all.isEmpty)
                      Padding(
                        padding: const EdgeInsets.only(top: Insets.lg),
                        child: MessageStateView(
                          icon: Icons.checklist,
                          title: switch (_status) {
                            'done' => l10n.shopEmptyDone,
                            'archived' => l10n.shopEmptyArchived,
                            _ => l10n.shopEmptyTitle,
                          },
                          body: _status == 'active' ? l10n.shopEmptyBody : null,
                        ),
                      ),
                    for (final ShoppingList l in all) _ListTile(l),
                    Padding(
                      padding: const EdgeInsets.all(Insets.md),
                      child: Text(
                        l10n.shopNeverBalance,
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _ListTile extends StatelessWidget {
  const _ListTile(this.list);

  final ShoppingList list;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final ShoppingTotals t = list.totals;
    final String locale = Localizations.localeOf(context).toString();
    final List<String> meta = <String>[
      if (list.store case final String store) l10n.shopAtStore(store),
      if (list.plannedOn case final String d)
        l10n.shopPlannedFor(LocalDates.display(d, locale: locale)),
      l10n.shopTickedOf(t.tickedCount, t.itemCount),
    ];
    return Card(
      margin: const EdgeInsets.symmetric(vertical: Insets.xs),
      child: InkWell(
        onTap: () => context.push(AppRoutes.shoppingList(list.id)),
        child: Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(list.name, style: theme.textTheme.titleMedium),
              Text(meta.join(' · '), style: theme.textTheme.bodyMedium),
              const SizedBox(height: Insets.xs),
              MoneyText(t.estimated, style: theme.textTheme.titleLarge),
              Text(
                t.itemsWithoutEstimate > 0
                    ? l10n.shopNoEstimateCount(t.itemsWithoutEstimate)
                    : l10n.shopTotalEstimated,
                style: theme.textTheme.bodySmall,
              ),
              const SizedBox(height: Insets.sm),
              Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                children: <Widget>[
                  ShoppingStatusLabel(list.status),
                  if (list.isUsuals)
                    StatusLabel(text: l10n.shopUsuals, icon: Icons.repeat),
                  if (list.role == ShoppingListRole.member)
                    StatusLabel(
                      text: l10n.shopSharedBy(list.owner.name),
                      icon: Icons.share_outlined,
                    )
                  else if (list.shared)
                    StatusLabel(
                      text: l10n.shopSharedPeople(list.peopleCount),
                      icon: Icons.group_outlined,
                    ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

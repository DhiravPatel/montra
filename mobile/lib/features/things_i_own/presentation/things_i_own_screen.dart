import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/labels/application/paged_list.dart';
import 'package:montra_mobile/features/labels/presentation/load_more_footer.dart';
import 'package:montra_mobile/features/things_i_own/application/things_i_own_providers.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_display.dart';
import 'package:montra_mobile/features/things_i_own/presentation/things_i_own_widgets.dart';

/// Things I Own: everything the user tracks, with filters (Returnable now,
/// Warranty ending in 60 days, Service due, Ended), a room filter and a
/// search over name, model and serial number. [initialFilter] is a
/// `filter` value (`/things-i-own?filter=`).
class ThingsIOwnScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const ThingsIOwnScreen({this.initialFilter, super.key});

  /// The filter to open.
  final String? initialFilter;

  @override
  ConsumerState<ThingsIOwnScreen> createState() => _ThingsIOwnScreenState();
}

class _ThingsIOwnScreenState extends ConsumerState<ThingsIOwnScreen> {
  final TextEditingController _search = TextEditingController();
  Timer? _debounce;
  late OwnedFilter _filter =
      OwnedFilter.of(widget.initialFilter) ?? OwnedFilter.active;
  String? _room;
  String? _q;

  @override
  void dispose() {
    _debounce?.cancel();
    _search.dispose();
    super.dispose();
  }

  OwnedListQuery get _query =>
      OwnedListQuery(filter: _filter.wire, room: _room, q: _q);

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
    ref.invalidate(ownedListProvider(_query));
    try {
      await ref.read(ownedListProvider(_query).future);
    } on Object {
      // Shown by the list state.
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<PagedList<OwnedItem>> items = ref.watch(
      ownedListProvider(_query),
    );
    final List<String> rooms =
        ref.watch(ownedRoomsProvider).value ?? const <String>[];
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.tioTitle),
        actions: <Widget>[
          IconButton(
            tooltip: l10n.tioInventoryTitle,
            icon: const Icon(Icons.home_work_outlined),
            onPressed: () => context.push(AppRoutes.thingsIOwnInventory),
          ),
          IconButton(
            tooltip: l10n.tioSettingsTitle,
            icon: const Icon(Icons.tune),
            onPressed: () => context.push(AppRoutes.thingsIOwnSettings),
          ),
        ],
      ),
      floatingActionButton: FloatingActionButton.extended(
        heroTag: null,
        onPressed: () => context.push(AppRoutes.thingsIOwnNew),
        icon: const Icon(Icons.add),
        label: Text(l10n.tioAdd),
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
                labelText: l10n.tioSearchLabel,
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
              label: l10n.tioFilterLabel,
              child: Row(
                children: <Widget>[
                  for (final OwnedFilter f in OwnedFilter.values)
                    Padding(
                      padding: const EdgeInsetsDirectional.only(end: Insets.sm),
                      child: ChoiceChip(
                        label: Text(ownedFilterLabel(l10n, f)),
                        selected: _filter == f,
                        onSelected: (_) => setState(() => _filter = f),
                      ),
                    ),
                ],
              ),
            ),
          ),
          if (rooms.isNotEmpty)
            SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Semantics(
                container: true,
                label: l10n.tioRoomFilterLabel,
                child: Row(
                  children: <Widget>[
                    Padding(
                      padding: const EdgeInsetsDirectional.only(end: Insets.sm),
                      child: FilterChip(
                        label: Text(l10n.tioAllRooms),
                        selected: _room == null,
                        onSelected: (_) => setState(() => _room = null),
                      ),
                    ),
                    for (final String r in rooms)
                      Padding(
                        padding: const EdgeInsetsDirectional.only(
                          end: Insets.sm,
                        ),
                        child: FilterChip(
                          label: Text(r),
                          selected: _room == r,
                          onSelected: (bool on) =>
                              setState(() => _room = on ? r : null),
                        ),
                      ),
                  ],
                ),
              ),
            ),
          Expanded(
            child: AsyncValueView<PagedList<OwnedItem>>(
              value: items,
              onRetry: _refresh,
              loadingLabel: l10n.tioLoadingItems,
              data: (PagedList<OwnedItem> list) => RefreshIndicator(
                onRefresh: _refresh,
                child: list.items.isEmpty
                    ? ListView(
                        physics: const AlwaysScrollableScrollPhysics(),
                        children: <Widget>[
                          Padding(
                            padding: const EdgeInsets.only(top: Insets.lg),
                            child: _Empty(
                              filter: _filter,
                              narrowed: _room != null || _q != null,
                            ),
                          ),
                        ],
                      )
                    : ListView.builder(
                        physics: const AlwaysScrollableScrollPhysics(),
                        padding: const EdgeInsets.fromLTRB(
                          Insets.sm,
                          Insets.sm,
                          Insets.sm,
                          96,
                        ),
                        itemCount: list.items.length + 1,
                        itemBuilder: (BuildContext context, int i) {
                          if (i == list.items.length) {
                            return LoadMoreFooter(
                              list: list,
                              onLoadMore: () => ref
                                  .read(ownedListProvider(_query).notifier)
                                  .loadMore(),
                            );
                          }
                          final OwnedItem item = list.items[i];
                          return OwnedItemTile(
                            item: item,
                            onTap: () =>
                                context.push(AppRoutes.ownedItem(item.id)),
                          );
                        },
                      ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _Empty extends StatelessWidget {
  const _Empty({required this.filter, required this.narrowed});

  final OwnedFilter filter;
  final bool narrowed;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    if (narrowed) {
      return MessageStateView(
        icon: Icons.search_off_outlined,
        title: l10n.tioEmptySearchTitle,
        body: l10n.tioEmptySearchBody,
      );
    }
    final (IconData icon, String title, String body) = switch (filter) {
      OwnedFilter.active || OwnedFilter.all => (
        Icons.inventory_2_outlined,
        l10n.tioEmptyTitle,
        l10n.tioEmptyBody,
      ),
      OwnedFilter.returnable => (
        Icons.assignment_return_outlined,
        l10n.tioEmptyReturnableTitle,
        l10n.tioEmptyReturnableBody,
      ),
      OwnedFilter.warrantyEnding => (
        Icons.verified_outlined,
        l10n.tioEmptyWarrantyTitle,
        l10n.tioEmptyWarrantyBody,
      ),
      OwnedFilter.serviceDue => (
        Icons.build_outlined,
        l10n.tioEmptyServiceTitle,
        l10n.tioEmptyServiceBody,
      ),
      OwnedFilter.ended => (
        Icons.history,
        l10n.tioEmptyEndedTitle,
        l10n.tioEmptyEndedBody,
      ),
    };
    return MessageStateView(
      icon: icon,
      title: title,
      body: body,
      action: filter == OwnedFilter.active || filter == OwnedFilter.all
          ? FilledButton.icon(
              onPressed: () => context.push(AppRoutes.thingsIOwnNew),
              icon: const Icon(Icons.add),
              label: Text(l10n.tioAddFirst),
            )
          : null,
    );
  }
}

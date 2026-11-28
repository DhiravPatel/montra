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
import 'package:montra_mobile/features/think_twice/application/think_twice_providers.dart';
import 'package:montra_mobile/features/think_twice/domain/think_twice_display.dart';
import 'package:montra_mobile/features/think_twice/presentation/think_twice_widgets.dart';

/// Think Twice: items parked before buying, on four tabs (Waiting, Decide,
/// Bought, Skipped). [initialTab] is a `tab` value (`/think-twice?tab=`).
class ThinkTwiceScreen extends StatelessWidget {
  /// Creates the screen.
  const ThinkTwiceScreen({this.initialTab, super.key});

  /// The tab to open.
  final String? initialTab;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThinkTwiceTab first =
        ThinkTwiceTab.of(initialTab) ?? ThinkTwiceTab.waiting;
    return DefaultTabController(
      length: ThinkTwiceTab.values.length,
      initialIndex: first.index,
      child: Scaffold(
        appBar: AppBar(
          title: Text(l10n.ttTitle),
          actions: <Widget>[
            IconButton(
              tooltip: l10n.ttBuddyInboxTitle,
              icon: const Icon(Icons.forum_outlined),
              onPressed: () => context.push(AppRoutes.thinkTwiceBuddyInbox),
            ),
            IconButton(
              tooltip: l10n.ttStatsTitle,
              icon: const Icon(Icons.insights_outlined),
              onPressed: () => context.push(AppRoutes.thinkTwiceStats),
            ),
            IconButton(
              tooltip: l10n.ttSettingsTitle,
              icon: const Icon(Icons.tune),
              onPressed: () => context.push(AppRoutes.thinkTwiceSettings),
            ),
          ],
          bottom: TabBar(
            isScrollable: true,
            tabAlignment: TabAlignment.start,
            tabs: <Widget>[
              for (final ThinkTwiceTab tab in ThinkTwiceTab.values)
                Tab(text: thinkTwiceTabLabel(l10n, tab)),
            ],
          ),
        ),
        floatingActionButton: FloatingActionButton.extended(
          heroTag: null,
          onPressed: () => context.push(AppRoutes.thinkTwiceNew),
          icon: const Icon(Icons.add),
          label: Text(l10n.ttAdd),
        ),
        body: TabBarView(
          children: <Widget>[
            for (final ThinkTwiceTab tab in ThinkTwiceTab.values)
              _TabList(tab: tab),
          ],
        ),
      ),
    );
  }
}

class _TabList extends ConsumerWidget {
  const _TabList({required this.tab});

  final ThinkTwiceTab tab;

  Future<void> _refresh(WidgetRef ref) async {
    ref.invalidate(thinkTwiceListProvider(tab));
    try {
      await ref.read(thinkTwiceListProvider(tab).future);
    } on Object {
      // Shown by the list state.
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<PagedList<WishlistItem>> items = ref.watch(
      thinkTwiceListProvider(tab),
    );
    return AsyncValueView<PagedList<WishlistItem>>(
      value: items,
      onRetry: () => _refresh(ref),
      loadingLabel: l10n.ttLoadingItems,
      data: (PagedList<WishlistItem> list) => RefreshIndicator(
        onRefresh: () => _refresh(ref),
        child: list.items.isEmpty
            ? ListView(
                physics: const AlwaysScrollableScrollPhysics(),
                children: <Widget>[
                  Padding(
                    padding: const EdgeInsets.only(top: Insets.lg),
                    child: _Empty(tab: tab),
                  ),
                ],
              )
            : ListView.builder(
                physics: const AlwaysScrollableScrollPhysics(),
                padding: const EdgeInsets.only(top: Insets.sm, bottom: 96),
                itemCount: list.items.length + 1,
                itemBuilder: (BuildContext context, int i) {
                  if (i == list.items.length) {
                    return LoadMoreFooter(
                      list: list,
                      onLoadMore: () => ref
                          .read(thinkTwiceListProvider(tab).notifier)
                          .loadMore(),
                    );
                  }
                  final WishlistItem item = list.items[i];
                  return ThinkTwiceItemCard(
                    item: item,
                    onTap: () => context.push(
                      tab == ThinkTwiceTab.decide
                          ? AppRoutes.thinkTwiceDecide(item.id)
                          : AppRoutes.thinkTwiceItem(item.id),
                    ),
                  );
                },
              ),
      ),
    );
  }
}

class _Empty extends StatelessWidget {
  const _Empty({required this.tab});

  final ThinkTwiceTab tab;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final (IconData icon, String title, String body) = switch (tab) {
      ThinkTwiceTab.waiting => (
        Icons.hourglass_empty,
        l10n.ttEmptyWaitingTitle,
        l10n.ttEmptyWaitingBody,
      ),
      ThinkTwiceTab.decide => (
        Icons.how_to_vote_outlined,
        l10n.ttEmptyDecideTitle,
        l10n.ttEmptyDecideBody,
      ),
      ThinkTwiceTab.bought => (
        Icons.shopping_bag_outlined,
        l10n.ttEmptyBoughtTitle,
        l10n.ttEmptyBoughtBody,
      ),
      ThinkTwiceTab.skipped => (
        Icons.savings_outlined,
        l10n.ttEmptySkippedTitle,
        l10n.ttEmptySkippedBody,
      ),
    };
    return MessageStateView(
      icon: icon,
      title: title,
      body: body,
      action: tab == ThinkTwiceTab.waiting
          ? FilledButton.icon(
              onPressed: () => context.push(AppRoutes.thinkTwiceNew),
              icon: const Icon(Icons.add),
              label: Text(l10n.ttAddFirst),
            )
          : null,
    );
  }
}

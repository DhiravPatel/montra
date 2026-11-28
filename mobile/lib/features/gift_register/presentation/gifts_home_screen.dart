import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_export_sheet.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_sheet.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_widgets.dart';
import 'package:montra_mobile/features/labels/application/paged_list.dart';
import 'package:montra_mobile/features/labels/presentation/load_more_footer.dart';

/// Gifts home: invitations to co-edit a friend's register (when any are
/// pending), the register switcher (own register, or the one the user
/// co-edits), upcoming events with planned amounts, season budget
/// progress, recent entries (voided ones marked; each opens to edit, void
/// or restore it) and search by family. [registerId] comes from
/// `/gifts?register=` (a co-editor notification).
class GiftsHomeScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const GiftsHomeScreen({this.registerId, super.key});

  /// The register to open (null: the user's own).
  final String? registerId;

  @override
  ConsumerState<GiftsHomeScreen> createState() => _GiftsHomeScreenState();
}

class _GiftsHomeScreenState extends ConsumerState<GiftsHomeScreen> {
  @override
  void initState() {
    super.initState();
    final String? id = widget.registerId;
    if (id != null && id.isNotEmpty) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) {
          ref.read(giftRegisterSelectionProvider.notifier).select(id);
        }
      });
    }
  }

  Future<void> _add() async {
    final AppLocalizations l10n = context.l10n;
    final String? choice = await showOptionSheet<String>(
      context,
      title: l10n.giftAddTitle,
      options: <SheetOption<String>>[
        SheetOption<String>(
          value: 'given',
          label: l10n.giftAddGave,
          icon: Icons.north_east,
        ),
        SheetOption<String>(
          value: 'received',
          label: l10n.giftAddReceived,
          icon: Icons.south_west,
        ),
        SheetOption<String>(
          value: 'event',
          label: l10n.giftAddEvent,
          icon: Icons.event_outlined,
        ),
      ],
    );
    if (!mounted || choice == null) {
      return;
    }
    await context.push(
      choice == 'event'
          ? AppRoutes.giftEventNew()
          : AppRoutes.giftNew(direction: choice),
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<GiftRegister> settings = ref.watch(giftSettingsProvider);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.giftTitle),
        actions: <Widget>[
          IconButton(
            tooltip: l10n.giftFamiliesTitle,
            icon: const Icon(Icons.contacts_outlined),
            onPressed: () => context.push(AppRoutes.giftFamilies),
          ),
          IconButton(
            tooltip: l10n.giftExport,
            icon: const Icon(Icons.ios_share),
            onPressed: () => showGiftExportSheet(
              context,
              ref,
              registerId: ref.read(giftRegisterSelectionProvider),
            ),
          ),
          IconButton(
            tooltip: l10n.giftSettingsTitle,
            icon: const Icon(Icons.tune),
            onPressed: () => context.push(AppRoutes.giftSettings),
          ),
        ],
      ),
      floatingActionButton: FloatingActionButton.extended(
        heroTag: null,
        onPressed: _add,
        icon: const Icon(Icons.add),
        label: Text(l10n.giftAdd),
      ),
      body: GiftValueView<GiftRegister>(
        value: settings,
        onRetry: () => ref.invalidate(giftSettingsProvider),
        data: (GiftRegister r) => RefreshIndicator(
          onRefresh: () async => ref.read(giftRevisionProvider.notifier).bump(),
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.sm,
              Insets.md,
              96,
            ),
            children: <Widget>[
              const _InvitationsEntry(),
              const _RegisterSwitcher(),
              _FamilySearch(),
              const SizedBox(height: Insets.md),
              const _Upcoming(),
              const SizedBox(height: Insets.md),
              const _Seasons(),
              const SizedBox(height: Insets.md),
              const _Recent(),
              const SizedBox(height: Insets.md),
              Text(
                l10n.giftPrivacyNote,
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// The way into the invitations inbox, shown only while invitations to
/// co-edit a friend's register are pending (nothing while loading or on
/// errors: the inbox has its own states).
class _InvitationsEntry extends ConsumerWidget {
  const _InvitationsEntry();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final List<GiftInvitation> pending = <GiftInvitation>[
      for (final GiftInvitation i
          in ref.watch(giftInvitationsProvider).value ?? <GiftInvitation>[])
        if (i.status == GiftInvitationStatus.pending) i,
    ];
    if (pending.isEmpty) {
      return const SizedBox.shrink();
    }
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final ColorScheme scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.only(bottom: Insets.sm),
      child: Card(
        color: scheme.secondaryContainer,
        child: ListTile(
          key: const Key('gift-invitations-entry'),
          leading: ExcludeSemantics(
            child: Icon(Icons.mail_outline, color: scheme.onSecondaryContainer),
          ),
          title: Text(
            l10n.giftInvitationsPending(pending.length),
            style: theme.textTheme.titleSmall?.copyWith(
              color: scheme.onSecondaryContainer,
            ),
          ),
          subtitle: Text(
            l10n.giftInvitationsPendingBody,
            style: theme.textTheme.bodyMedium?.copyWith(
              color: scheme.onSecondaryContainer,
            ),
          ),
          trailing: ExcludeSemantics(
            child: Icon(
              Icons.chevron_right,
              color: scheme.onSecondaryContainer,
            ),
          ),
          onTap: () => context.push(AppRoutes.giftInvitations),
        ),
      ),
    );
  }
}

class _RegisterSwitcher extends ConsumerWidget {
  const _RegisterSwitcher();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final List<GiftRegisterSummary> all =
        ref.watch(giftRegistersProvider).value ?? <GiftRegisterSummary>[];
    if (all.length < 2) {
      return const SizedBox.shrink();
    }
    final String? selected = ref.watch(giftRegisterSelectionProvider);
    String labelOf(GiftRegisterSummary s) => s.role.json == 'owner'
        ? l10n.giftMyRegister
        : l10n.giftTheirRegister(s.owner.displayName ?? l10n.giftSomeoneElse);
    final GiftRegisterSummary current = all.firstWhere(
      (GiftRegisterSummary s) =>
          selected == null ? s.role.json == 'owner' : s.id == selected,
      orElse: () => all.first,
    );
    return Padding(
      padding: const EdgeInsets.only(bottom: Insets.sm),
      child: DropdownButtonFormField<String>(
        initialValue: current.id,
        decoration: InputDecoration(labelText: l10n.giftRegisterLabel),
        items: <DropdownMenuItem<String>>[
          for (final GiftRegisterSummary s in all)
            DropdownMenuItem<String>(value: s.id, child: Text(labelOf(s))),
        ],
        onChanged: (String? id) {
          final GiftRegisterSummary? s = all
              .where((GiftRegisterSummary x) => x.id == id)
              .firstOrNull;
          ref
              .read(giftRegisterSelectionProvider.notifier)
              .select(s == null || s.role.json == 'owner' ? null : s.id);
        },
      ),
    );
  }
}

class _FamilySearch extends StatelessWidget {
  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return TextField(
      textInputAction: TextInputAction.search,
      decoration: InputDecoration(
        labelText: l10n.giftSearchFamilies,
        prefixIcon: const Icon(Icons.search),
      ),
      onSubmitted: (String q) =>
          context.push(AppRoutes.giftFamiliesSearch(q.trim())),
    );
  }
}

class _Upcoming extends ConsumerWidget {
  const _Upcoming();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CursorPage<GiftEvent>> events = ref.watch(
      giftHomeEventsProvider,
    );
    return SectionCard(
      title: l10n.giftUpcomingTitle,
      trailing: TextButton(
        onPressed: () => context.push(AppRoutes.giftEvents),
        child: Text(l10n.actionSeeAll, semanticsLabel: l10n.giftAllEvents),
      ),
      children: <Widget>[
        _section<CursorPage<GiftEvent>>(
          context,
          events,
          onRetry: () => ref.invalidate(giftHomeEventsProvider),
          data: (CursorPage<GiftEvent> page) => page.items.isEmpty
              ? Padding(
                  padding: const EdgeInsets.all(Insets.md),
                  child: Text(
                    l10n.giftUpcomingEmpty,
                    style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                )
              : Column(
                  children: <Widget>[
                    for (final GiftEvent e in page.items)
                      GiftEventTile(
                        event: e,
                        onTap: () => context.push(AppRoutes.giftEvent(e.id)),
                      ),
                  ],
                ),
        ),
      ],
    );
  }
}

class _Seasons extends ConsumerWidget {
  const _Seasons();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<GiftSeason>> seasons = ref.watch(giftSeasonsProvider);
    return SectionCard(
      title: l10n.giftSeasonsTitle,
      trailing: TextButton(
        onPressed: () => context.push(AppRoutes.giftSeasons),
        child: Text(l10n.giftManage, semanticsLabel: l10n.giftManageSeasons),
      ),
      children: <Widget>[
        _section<List<GiftSeason>>(
          context,
          seasons,
          onRetry: () => ref.invalidate(giftSeasonsProvider),
          data: (List<GiftSeason> list) {
            final List<GiftSeason> current = list
                .where((GiftSeason s) => s.current)
                .toList();
            if (current.isEmpty) {
              return Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(
                  l10n.giftSeasonsNoneCurrent,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              );
            }
            return Column(
              children: <Widget>[
                for (final GiftSeason s in current)
                  GiftSeasonProgress(
                    season: s,
                    onTap: () => context.push(AppRoutes.giftSeason(s.id)),
                  ),
              ],
            );
          },
        ),
      ],
    );
  }
}

class _Recent extends ConsumerWidget {
  const _Recent();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CursorPage<Gift>> gifts = ref.watch(giftRecentProvider);
    return SectionCard(
      title: l10n.giftRecentTitle,
      children: <Widget>[
        _section<CursorPage<Gift>>(
          context,
          gifts,
          onRetry: () => ref.invalidate(giftRecentProvider),
          data: (CursorPage<Gift> page) => page.items.isEmpty
              ? Padding(
                  padding: const EdgeInsets.all(Insets.md),
                  child: Text(
                    l10n.giftRecentEmpty,
                    style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                )
              : Column(
                  children: <Widget>[
                    for (final Gift g in page.items)
                      GiftTile(gift: g, onTap: () => showGiftSheet(context, g)),
                  ],
                ),
        ),
      ],
    );
  }
}

/// A section's own loading, error and data states (the rest of the screen
/// stays usable).
Widget _section<T>(
  BuildContext context,
  AsyncValue<T> value, {
  required VoidCallback onRetry,
  required Widget Function(T data) data,
}) {
  final AppLocalizations l10n = context.l10n;
  final T? v = value.value;
  if (v != null) {
    return data(v);
  }
  if (value.hasError && !value.isLoading) {
    return Padding(
      padding: const EdgeInsets.all(Insets.md),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(giftError(l10n, value.error!)),
          TextButton.icon(
            onPressed: onRetry,
            icon: const Icon(Icons.refresh),
            label: Text(l10n.actionRetry),
          ),
        ],
      ),
    );
  }
  return Padding(
    padding: const EdgeInsets.all(Insets.md),
    child: Center(
      child: Semantics(
        label: l10n.giftLoading,
        child: const CircularProgressIndicator(),
      ),
    ),
  );
}

/// All events of the selected register, upcoming or past, page by page.
class GiftEventsScreen extends StatelessWidget {
  /// Creates the screen.
  const GiftEventsScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return DefaultTabController(
      length: 2,
      child: Scaffold(
        appBar: AppBar(
          title: Text(l10n.giftEventsTitle),
          bottom: TabBar(
            tabs: <Widget>[
              Tab(text: l10n.giftTabUpcoming),
              Tab(text: l10n.giftTabPast),
            ],
          ),
        ),
        floatingActionButton: FloatingActionButton.extended(
          heroTag: null,
          onPressed: () => context.push(AppRoutes.giftEventNew()),
          icon: const Icon(Icons.add),
          label: Text(l10n.giftAddEvent),
        ),
        body: const TabBarView(
          children: <Widget>[
            _EventList(tab: 'upcoming'),
            _EventList(tab: 'past'),
          ],
        ),
      ),
    );
  }
}

class _EventList extends ConsumerWidget {
  const _EventList({required this.tab});

  final String tab;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return GiftValueView<PagedList<GiftEvent>>(
      value: ref.watch(giftEventsProvider(tab)),
      onRetry: () => ref.invalidate(giftEventsProvider(tab)),
      data: (PagedList<GiftEvent> list) {
        if (list.items.isEmpty) {
          return MessageStateView(
            icon: Icons.event_outlined,
            title: tab == 'upcoming'
                ? l10n.giftUpcomingEmpty
                : l10n.giftPastEmpty,
            action: FilledButton.icon(
              onPressed: () => context.push(AppRoutes.giftEventNew()),
              icon: const Icon(Icons.add),
              label: Text(l10n.giftAddEvent),
            ),
          );
        }
        return ListView.builder(
          padding: const EdgeInsets.only(bottom: 96),
          itemCount: list.items.length + 1,
          itemBuilder: (BuildContext context, int i) {
            if (i == list.items.length) {
              return LoadMoreFooter(
                list: list,
                onLoadMore: () =>
                    ref.read(giftEventsProvider(tab).notifier).loadMore(),
              );
            }
            final GiftEvent e = list.items[i];
            return GiftEventTile(
              event: e,
              onTap: () => context.push(AppRoutes.giftEvent(e.id)),
            );
          },
        );
      },
    );
  }
}

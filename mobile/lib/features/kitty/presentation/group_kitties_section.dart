import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/kitty/application/kitty_providers.dart';
import 'package:montra_mobile/features/kitty/domain/kitty_display.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_widgets.dart';

/// Whether the user may start a kitty in [group]: an active group, and an
/// admin (or any member when the group allows member invites).
bool canStartKitty(GroupDetail group) =>
    group.status == GroupDetailStatus.active &&
    (group.myRole == GroupDetailMyRole.owner ||
        group.myRole == GroupDetailMyRole.admin ||
        (group.myRole == GroupDetailMyRole.member && group.allowMemberInvites));

/// The kitties of a group on its screen: a card for each open kitty and a
/// way to start one, with its own loading, empty and error states.
class GroupKittiesSection extends ConsumerWidget {
  /// Creates the section for [groupId]; [canCreate] shows "New kitty".
  const GroupKittiesSection({
    required this.groupId,
    required this.canCreate,
    super.key,
  });

  /// The group.
  final String groupId;

  /// Whether the user may start a kitty here.
  final bool canCreate;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final GroupKittiesKey key = (groupId: groupId, state: 'open');
    final AsyncValue<List<KittyDto>> kitties = ref.watch(
      groupKittiesProvider(key),
    );
    final List<KittyDto>? list = kitties.value;
    final List<Widget> body;
    if (list != null) {
      body = <Widget>[
        if (list.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              l10n.ktGroupEmpty,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        for (final KittyDto k in list)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
            child: KittyCard(
              kitty: k,
              nested: true,
              onTap: () => context.push(AppRoutes.groupKitty(groupId, k.id)),
            ),
          ),
      ];
    } else if (kitties.hasError && !kitties.isLoading) {
      body = <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(kittyError(l10n, kitties.error!)),
        ),
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: TextButton.icon(
            onPressed: () => ref.invalidate(groupKittiesProvider(key)),
            icon: const Icon(Icons.refresh),
            label: Text(l10n.actionRetry),
          ),
        ),
      ];
    } else {
      body = <Widget>[
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Center(
            child: Semantics(
              label: l10n.ktLoading,
              child: const CircularProgressIndicator(),
            ),
          ),
        ),
      ];
    }
    return SectionCard(
      title: l10n.ktSectionTitle,
      trailing: TextButton(
        onPressed: () => context.push(AppRoutes.groupKitties(groupId)),
        child: Text(l10n.actionSeeAll, semanticsLabel: l10n.ktSeeAll),
      ),
      children: <Widget>[
        ...body,
        if (canCreate)
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.sm,
              Insets.md,
              0,
            ),
            child: Align(
              alignment: AlignmentDirectional.centerStart,
              child: OutlinedButton.icon(
                onPressed: () => context.push(AppRoutes.newGroupKitty(groupId)),
                icon: const Icon(Icons.add),
                label: Text(l10n.ktNew),
              ),
            ),
          ),
      ],
    );
  }
}

/// Every kitty of a group: open ones and closed or cancelled ones.
class GroupKittiesScreen extends ConsumerStatefulWidget {
  /// Creates the screen for [groupId].
  const GroupKittiesScreen({required this.groupId, super.key});

  /// The group.
  final String groupId;

  @override
  ConsumerState<GroupKittiesScreen> createState() => _GroupKittiesScreenState();
}

class _GroupKittiesScreenState extends ConsumerState<GroupKittiesScreen> {
  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return DefaultTabController(
      length: 2,
      child: Scaffold(
        appBar: AppBar(
          title: Text(l10n.ktSectionTitle),
          bottom: TabBar(
            tabs: <Widget>[
              Tab(text: l10n.ktTabOpen),
              Tab(text: l10n.ktTabClosed),
            ],
          ),
        ),
        floatingActionButton: FloatingActionButton.extended(
          heroTag: null,
          onPressed: () =>
              context.push(AppRoutes.newGroupKitty(widget.groupId)),
          icon: const Icon(Icons.add),
          label: Text(l10n.ktNew),
        ),
        body: TabBarView(
          children: <Widget>[
            _KittyList(groupId: widget.groupId, state: 'open'),
            _KittyList(groupId: widget.groupId, state: 'closed'),
          ],
        ),
      ),
    );
  }
}

class _KittyList extends ConsumerWidget {
  const _KittyList({required this.groupId, required this.state});

  final String groupId;
  final String state;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final GroupKittiesKey key = (groupId: groupId, state: state);
    return AsyncValueView<List<KittyDto>>(
      value: ref.watch(groupKittiesProvider(key)),
      onRetry: () => ref.invalidate(groupKittiesProvider(key)),
      isEmpty: (List<KittyDto> l) => l.isEmpty,
      empty: MessageStateView(
        icon: Icons.savings_outlined,
        title: state == 'open' ? l10n.ktEmptyOpenTitle : l10n.ktEmptyClosed,
        body: state == 'open' ? l10n.ktEmptyOpenBody : null,
      ),
      data: (List<KittyDto> list) => RefreshIndicator(
        onRefresh: () async {
          ref.invalidate(groupKittiesProvider(key));
          try {
            await ref.read(groupKittiesProvider(key).future);
          } on Object {
            // Shown by the list state.
          }
        },
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(
            Insets.sm,
            Insets.sm,
            Insets.sm,
            96,
          ),
          children: <Widget>[
            for (final KittyDto k in list)
              KittyCard(
                kitty: k,
                onTap: () => context.push(AppRoutes.groupKitty(groupId, k.id)),
              ),
          ],
        ),
      ),
    );
  }
}

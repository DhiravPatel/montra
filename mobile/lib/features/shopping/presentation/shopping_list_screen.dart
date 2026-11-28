import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/shopping/application/shopping_providers.dart';
import 'package:montra_mobile/features/shopping/data/shopping_api.dart';
import 'package:montra_mobile/features/shopping/domain/shopping_codes.dart';
import 'package:montra_mobile/features/shopping/presentation/shopping_sheets.dart';
import 'package:montra_mobile/features/shopping/presentation/shopping_widgets.dart';

/// One list, made for the store (WAVE4 §4): every item ticks with one tap
/// on a large target, who ticked what is written out, estimates carry their
/// label, and the totals stay pinned to the bottom. Other people's changes
/// arrive by a short poll while the screen is open; the poll stops when
/// the screen closes and pauses while the app is in the background (it
/// reads again on return). A tick shows at once and never waits for, or is
/// undone by, a poll.
class ShoppingListScreen extends ConsumerStatefulWidget {
  /// Creates the screen for list [listId].
  const ShoppingListScreen({
    required this.listId,
    this.pollInterval = shoppingPollInterval,
    super.key,
  });

  /// The list.
  final String listId;

  /// How often the list is read again while open.
  final Duration pollInterval;

  @override
  ConsumerState<ShoppingListScreen> createState() => _ShoppingListScreenState();
}

class _ShoppingListScreenState extends ConsumerState<ShoppingListScreen>
    with WidgetsBindingObserver {
  Timer? _poll;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _startPolling();
  }

  @override
  void dispose() {
    _poll?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      unawaited(_controller.refresh());
      _startPolling();
    } else if (state == AppLifecycleState.paused ||
        state == AppLifecycleState.hidden ||
        state == AppLifecycleState.inactive) {
      _poll?.cancel();
      _poll = null;
    }
  }

  void _startPolling() {
    _poll?.cancel();
    _poll = Timer.periodic(widget.pollInterval, (_) {
      if (mounted) {
        unawaited(_controller.refresh());
      }
    });
  }

  ShoppingListController get _controller =>
      ref.read(shoppingListProvider(widget.listId).notifier);

  Future<void> _tick(ShoppingItem item, bool ticked) async {
    try {
      await _controller.tick(item.id, ticked: ticked);
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, describeError(context.l10n, error));
      }
    }
  }

  Future<void> _act(
    Future<ShoppingListDetail> Function(ShoppingApi api) change, {
    String? done,
  }) async {
    try {
      await _controller.apply(change);
      if (mounted && done != null) {
        showSnack(context, done);
      }
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      if (isShoppingConflict(error)) {
        unawaited(_controller.refresh());
        showSnack(context, context.l10n.shopErrChangedElsewhere);
      } else {
        showSnack(context, describeError(context.l10n, error));
      }
    }
  }

  Future<void> _copy(ShoppingListDetail d, String mode) async {
    final AppLocalizations l10n = context.l10n;
    try {
      final ShoppingListDetail created = await ref
          .read(shoppingApiProvider)
          .create(<String, Object?>{
            'from_list_id': d.list.id,
            'from_mode': mode,
          }, key: Idempotency.generateKey());
      ref.read(shoppingRevisionProvider.notifier).bump();
      if (!mounted) {
        return;
      }
      showSnack(
        context,
        mode == 'duplicate' ? l10n.shopDuplicated : l10n.shopCarried,
      );
      await context.push(AppRoutes.shoppingList(created.list.id));
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, describeError(l10n, error));
      }
    }
  }

  Future<void> _delete(ShoppingListDetail d) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.shopDeleteTitle,
      body: l10n.shopDeleteBody,
      confirmLabel: l10n.shopDelete,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    try {
      await ref.read(shoppingApiProvider).delete(d.list.id);
      ref.read(shoppingRevisionProvider.notifier).bump();
      if (mounted) {
        showSnack(context, l10n.shopDeleted);
        context.pop();
      }
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, describeError(l10n, error));
      }
    }
  }

  Future<void> _leave(ShoppingListDetail d) async {
    final AppLocalizations l10n = context.l10n;
    final ShoppingMember? me = d.people
        .where((ShoppingMember m) => m.isYou)
        .firstOrNull;
    if (me == null) {
      return;
    }
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.shopLeaveTitle,
      body: l10n.shopLeaveBody,
      confirmLabel: l10n.shopLeave,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    try {
      await ref.read(shoppingApiProvider).removeMember(d.list.id, me.userId);
      ref.read(shoppingRevisionProvider.notifier).bump();
      if (mounted) {
        showSnack(context, l10n.shopLeft);
        context.pop();
      }
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, describeError(l10n, error));
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<ShoppingListDetail> value = ref.watch(
      shoppingListProvider(widget.listId),
    );
    final ShoppingListDetail? d = value.value;
    if (d == null) {
      final Object? error = value.error;
      return Scaffold(
        appBar: AppBar(title: Text(l10n.shopTitle)),
        body: error == null
            ? LoadingStateView(label: l10n.shopListLoading)
            : error is ApiException && error.code == ErrorObjectCode.notFound
            ? MessageStateView(
                icon: Icons.search_off,
                title: l10n.shopNotFoundTitle,
                body: l10n.shopNotFoundBody,
              )
            : ErrorStateView(
                error: error,
                onRetry: () =>
                    ref.invalidate(shoppingListProvider(widget.listId)),
              ),
      );
    }
    final Object? error = value.error;
    if (error is ApiException && error.code == ErrorObjectCode.notFound) {
      return Scaffold(
        appBar: AppBar(title: Text(l10n.shopTitle)),
        body: MessageStateView(
          icon: Icons.search_off,
          title: l10n.shopNotFoundTitle,
          body: l10n.shopNotFoundBody,
        ),
      );
    }
    final ShoppingList list = d.list;
    final ShoppingCan can = d.can;
    final Map<String, bool> pending = ref.watch(pendingTicksProvider);
    bool shown(ShoppingItem i) => pending[i.id] ?? i.ticked;
    final List<ShoppingItem> toGet = <ShoppingItem>[
      for (final ShoppingItem i in d.items)
        if (!shown(i)) i,
    ];
    final List<ShoppingItem> got = <ShoppingItem>[
      for (final ShoppingItem i in d.items)
        if (shown(i)) i,
    ];
    final int unticked = d.items.where((ShoppingItem i) => !i.ticked).length;
    final bool owner = list.role == ShoppingListRole.owner;
    final String locale = Localizations.localeOf(context).toString();

    Widget tile(ShoppingItem i) => ShoppingItemTile(
      key: ValueKey<String>('item-${i.id}'),
      item: i,
      ticked: shown(i),
      pending: pending.containsKey(i.id),
      enabled: can.editItems,
      onTick: (bool v) => _tick(i, v),
      onEdit: () => showShoppingSheet<void>(
        context,
        ShoppingEditItemSheet(
          listId: list.id,
          currency: list.currency,
          item: i,
        ),
      ),
    );

    return Scaffold(
      appBar: AppBar(
        title: Text(list.name),
        actions: <Widget>[
          PopupMenuButton<String>(
            tooltip: l10n.shopMoreActions,
            onSelected: (String action) {
              switch (action) {
                case 'settings':
                  unawaited(
                    showShoppingSheet<ShoppingListDetail>(
                      context,
                      ShoppingListFormSheet(list: list),
                    ).then((ShoppingListDetail? _) => _controller.refresh()),
                  );
                case 'share':
                  unawaited(
                    showShoppingSheet<void>(
                      context,
                      ShoppingShareSheet(detail: d),
                    ),
                  );
                case 'duplicate':
                  unawaited(_copy(d, 'duplicate'));
                case 'reopen':
                  unawaited(
                    _act(
                      (ShoppingApi a) =>
                          a.status(list.id, 'reopen', list.version),
                    ),
                  );
                case 'archive':
                  unawaited(
                    _act(
                      (ShoppingApi a) =>
                          a.status(list.id, 'archive', list.version),
                    ),
                  );
                case 'restore':
                  unawaited(
                    _act(
                      (ShoppingApi a) =>
                          a.status(list.id, 'restore', list.version),
                    ),
                  );
                case 'leave':
                  unawaited(_leave(d));
                case 'delete':
                  unawaited(_delete(d));
              }
            },
            itemBuilder: (BuildContext context) => <PopupMenuEntry<String>>[
              if (can.editList)
                PopupMenuItem<String>(
                  value: 'settings',
                  child: Text(l10n.shopSettings),
                ),
              if (can.manageMembers)
                PopupMenuItem<String>(
                  value: 'share',
                  child: Text(l10n.shopShare),
                ),
              PopupMenuItem<String>(
                value: 'duplicate',
                child: Text(l10n.shopDuplicate),
              ),
              if (can.reopen)
                PopupMenuItem<String>(
                  value: 'reopen',
                  child: Text(l10n.shopReopen),
                ),
              if (owner && list.status != ShoppingListStatus.archived)
                PopupMenuItem<String>(
                  value: 'archive',
                  child: Text(l10n.shopArchive),
                ),
              if (owner && list.status == ShoppingListStatus.archived)
                PopupMenuItem<String>(
                  value: 'restore',
                  child: Text(l10n.shopRestore),
                ),
              if (can.leave)
                PopupMenuItem<String>(
                  value: 'leave',
                  child: Text(l10n.shopLeave),
                ),
              if (owner)
                PopupMenuItem<String>(
                  value: 'delete',
                  child: Text(l10n.shopDelete),
                ),
            ],
          ),
        ],
      ),
      floatingActionButton: can.editItems
          ? FloatingActionButton.extended(
              heroTag: null,
              onPressed: () => showShoppingSheet<void>(
                context,
                ShoppingAddItemSheet(listId: list.id, currency: list.currency),
              ),
              icon: const Icon(Icons.add),
              label: Text(l10n.shopAddItem),
            )
          : null,
      bottomNavigationBar: ShoppingTotalsBar(
        totals: list.totals,
        budget: d.budget,
      ),
      body: RefreshIndicator(
        onRefresh: _controller.refresh,
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            Insets.sm,
            Insets.md,
            96,
          ),
          children: <Widget>[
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
                  ),
              ],
            ),
            if (list.store != null || list.plannedOn != null)
              Padding(
                padding: const EdgeInsets.only(top: Insets.xs),
                child: Text(
                  <String>[
                    if (list.store case final String s) l10n.shopAtStore(s),
                    if (list.plannedOn case final String p)
                      l10n.shopPlannedFor(
                        LocalDates.display(p, locale: locale),
                      ),
                  ].join(' · '),
                ),
              ),
            const SizedBox(height: Insets.sm),
            if (can.start)
              OutlinedButton.icon(
                onPressed: () => _act(
                  (ShoppingApi a) => a.status(list.id, 'start', list.version),
                ),
                icon: const Icon(Icons.shopping_cart_outlined),
                label: Text(l10n.shopStart),
              ),
            if (can.finish)
              FilledButton.icon(
                onPressed: () =>
                    context.push(AppRoutes.shoppingFinish(list.id)),
                icon: const Icon(Icons.receipt_long_outlined),
                label: Text(l10n.shopRecordPurchase),
              ),
            if (list.status == ShoppingListStatus.done && list.purchase != null)
              _DoneCard(
                list: list,
                unticked: unticked,
                canCarry: can.carryOver,
                onCarry: () => _copy(d, 'carry_over'),
              ),
            const SizedBox(height: Insets.sm),
            if (d.items.isEmpty)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: Insets.lg),
                child: Text(l10n.shopItemsEmpty),
              ),
            if (toGet.isNotEmpty) ...<Widget>[
              SectionHeading(l10n.shopToGet),
              for (final ShoppingItem i in toGet) tile(i),
            ],
            if (got.isNotEmpty) ...<Widget>[
              SectionHeading(l10n.shopInBasket),
              for (final ShoppingItem i in got) tile(i),
            ],
            const SizedBox(height: Insets.md),
            SectionCard(
              title: l10n.shopPeopleTitle,
              children: <Widget>[
                for (final ShoppingMember m in d.people)
                  ListTile(
                    contentPadding: EdgeInsets.zero,
                    leading: Icon(
                      m.role == ShoppingMemberRole.group
                          ? Icons.groups_outlined
                          : Icons.person_outline,
                    ),
                    title: Text(m.isYou ? l10n.shopPersonYou(m.name) : m.name),
                    subtitle: Text(shoppingRoleWord(l10n, m.role)),
                    trailing:
                        can.manageMembers && m.role == ShoppingMemberRole.friend
                        ? IconButton(
                            tooltip: l10n.shopRemovePerson(m.name),
                            icon: const Icon(Icons.person_remove_outlined),
                            onPressed: () async {
                              try {
                                await ref
                                    .read(shoppingApiProvider)
                                    .removeMember(list.id, m.userId);
                                await _controller.refresh();
                                if (context.mounted) {
                                  showSnack(
                                    context,
                                    l10n.shopRemovedPerson(m.name),
                                  );
                                }
                              } on Object catch (error) {
                                if (context.mounted) {
                                  showSnack(
                                    context,
                                    describeError(l10n, error),
                                  );
                                }
                              }
                            },
                          )
                        : null,
                  ),
                if (list.group case final ShoppingGroupRef g)
                  Text(l10n.shopSharedWithGroup(g.name ?? l10n.shopAGroup)),
                if (!can.manageMembers) Text(l10n.shopOwnerManages),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _DoneCard extends StatelessWidget {
  const _DoneCard({
    required this.list,
    required this.unticked,
    required this.canCarry,
    required this.onCarry,
  });

  final ShoppingList list;
  final int unticked;
  final bool canCarry;
  final VoidCallback onCarry;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ShoppingPurchase p = list.purchase!;
    final String when = list.doneAt == null
        ? ''
        : formatDateTime(
            list.doneAt!,
            locale: Localizations.localeOf(context).toString(),
          );
    final ShoppingPerson? by = p.recordedBy;
    return SectionCard(
      title: l10n.shopDoneTitle,
      children: <Widget>[
        if (by != null)
          Text(
            by.kind == ShoppingPersonKind.you
                ? l10n.shopFinishedByYou(when)
                : l10n.shopFinishedBy(by.name, when),
          ),
        if (!p.recorded) Text(l10n.shopNoPurchase),
        if (p.transactionId case final String tx)
          TextButton(
            onPressed: () => context.push(AppRoutes.transactionDetail(tx)),
            child: Text(l10n.shopViewExpense),
          ),
        if ((p.groupId, p.groupExpenseId) case (final String g, final String e))
          TextButton(
            onPressed: () => context.push(AppRoutes.groupExpenseDetail(g, e)),
            child: Text(l10n.shopViewGroupExpense),
          ),
        if (canCarry)
          OutlinedButton(
            onPressed: onCarry,
            child: Text(l10n.shopCarry(unticked)),
          ),
      ],
    );
  }
}

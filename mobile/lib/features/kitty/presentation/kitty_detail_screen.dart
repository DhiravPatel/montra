import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/accounts/presentation/account_picker.dart';
import 'package:montra_mobile/features/kitty/application/kitty_providers.dart';
import 'package:montra_mobile/features/kitty/data/kitty_api.dart';
import 'package:montra_mobile/features/kitty/domain/kitty_display.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_detail_tabs.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_paths.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_widgets.dart';
import 'package:montra_mobile/features/people/application/people_providers.dart';

enum _Menu {
  settings,
  handOver,
  replaceHolder,
  count,
  topUp,
  account,
  addMember,
  cancel,
}

/// One kitty with tabs Overview, Contributions, Expenses, Members and
/// History. Every button comes from the server's `permissions`, so the user
/// only sees what they may do now; a stale change reloads. A kitty the user
/// may not see answers "not found".
class KittyDetailScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const KittyDetailScreen({
    required this.groupId,
    required this.kittyId,
    super.key,
  });

  /// The group.
  final String groupId;

  /// The kitty.
  final String kittyId;

  @override
  ConsumerState<KittyDetailScreen> createState() => _KittyDetailScreenState();
}

class _KittyDetailScreenState extends ConsumerState<KittyDetailScreen> {
  bool _busy = false;

  KittyDetailController get _controller =>
      ref.read(kittyDetailProvider(widget.kittyId).notifier);

  Future<void> _run(
    Future<void> Function() task, {
    required String success,
  }) async {
    if (_busy) {
      return;
    }
    setState(() => _busy = true);
    await runKittyAction(context, ref, widget.kittyId, task, success: success);
    if (mounted) {
      setState(() => _busy = false);
    }
  }

  Future<void> _refresh() async {
    ref.invalidate(kittyDetailProvider(widget.kittyId));
    try {
      await ref.read(kittyDetailProvider(widget.kittyId).future);
    } on Object {
      // Shown by the screen state.
    }
  }

  Future<void> _step(KittyStep step, String success) =>
      _run(() => _controller.step(step), success: success);

  /// Moves the caller's position into group balances: from a kitty in
  /// another currency than the group, at a rate the member confirms.
  Future<void> _movePosition(KittyDetailDto x) async {
    final AppLocalizations l10n = context.l10n;
    final bool closing = x.state.json == 'closing';
    if (!x.permissions.moveNeedsRate) {
      await _confirmStep(
        KittyStep.movePosition,
        title: l10n.ktMovePositionTitle,
        body: closing ? l10n.ktMoveClosingBody : l10n.ktMovePositionBody,
        confirm: l10n.ktMovePosition,
        success: l10n.ktMovedDone,
      );
      return;
    }
    final String? rate = await showKittyRateDialog(
      context,
      title: l10n.ktMovePositionTitle,
      body:
          '${closing ? l10n.ktMoveClosingBody : l10n.ktMovePositionBody} '
          '${l10n.ktMoveRateBody(x.groupCurrency)}',
      confirmLabel: l10n.ktMovePosition,
      from: x.currency,
      to: x.groupCurrency,
    );
    if (rate == null || !mounted) {
      return;
    }
    await _run(
      () => _controller.step(KittyStep.movePosition, fxRate: rate),
      success: l10n.ktMovedDone,
    );
  }

  Future<void> _confirmStep(
    KittyStep step, {
    required String title,
    required String body,
    required String confirm,
    required String success,
    bool destructive = false,
  }) async {
    final bool ok = await showConfirmDialog(
      context,
      title: title,
      body: body,
      confirmLabel: confirm,
      destructive: destructive,
    );
    if (ok && mounted) {
      await _step(step, success);
    }
  }

  Future<void> _confirmContribution(
    KittyDetailDto x,
    KittyContributionDto c,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final bool? withAccount = await showOptionSheet<bool>(
      context,
      title: l10n.ktConfirmReceived,
      options: <SheetOption<bool>>[
        SheetOption<bool>(
          value: false,
          label: l10n.ktConfirmOnly,
          icon: Icons.check,
        ),
        SheetOption<bool>(
          value: true,
          label: l10n.ktConfirmWithAccount,
          subtitle: l10n.ktAccountTransferHelp,
          icon: Icons.account_balance_wallet_outlined,
        ),
      ],
    );
    if (withAccount == null || !mounted) {
      return;
    }
    String? accountId;
    if (withAccount) {
      final AccountDto? account = await showAccountPicker(
        context,
        currency: x.currency,
      );
      if (account == null || !mounted) {
        return;
      }
      accountId = account.id;
    }
    await _run(
      () => _controller.answerContribution(
        c,
        KittyContributionAnswer.confirm,
        accountId: accountId,
      ),
      success: l10n.ktConfirmedDone,
    );
  }

  Future<void> _disputeContribution(KittyContributionDto c) async {
    final AppLocalizations l10n = context.l10n;
    final String? note = await showKittyTextDialog(
      context,
      title: l10n.ktNotReceived,
      body: l10n.ktDisputeBody,
      label: l10n.optionalLabel(l10n.ktNoteLabel),
      confirmLabel: l10n.ktNotReceived,
      destructive: true,
    );
    if (note == null || !mounted) {
      return;
    }
    await _run(
      () => _controller.answerContribution(
        c,
        KittyContributionAnswer.dispute,
        note: note.isEmpty ? null : note,
      ),
      success: l10n.ktDisputedDone,
    );
  }

  Future<void> _voidContribution(KittyContributionDto c) async {
    final AppLocalizations l10n = context.l10n;
    final bool confirmed = c.status == KittyContributionDtoStatus.confirmed;
    final String? reason = await showKittyTextDialog(
      context,
      title: confirmed ? l10n.ktVoidTitle : l10n.ktWithdrawTitle,
      body: confirmed ? l10n.ktVoidBody : l10n.ktWithdrawBody,
      label: confirmed
          ? l10n.ktVoidReason
          : l10n.optionalLabel(l10n.ktVoidReason),
      confirmLabel: confirmed ? l10n.ktVoid : l10n.ktWithdraw,
      required: confirmed,
      destructive: true,
    );
    if (reason == null || !mounted) {
      return;
    }
    await _run(
      () => _controller.answerContribution(
        c,
        KittyContributionAnswer.voidIt,
        reason: reason.isEmpty ? null : reason,
      ),
      success: l10n.ktVoidedDone,
    );
  }

  Future<List<GroupMemberDto>> _groupMembers() async {
    final GroupDetail g = await ref.read(
      groupDetailProvider(widget.groupId).future,
    );
    return <GroupMemberDto>[
      for (final GroupMemberDto m in g.members)
        if (m.status == GroupMemberDtoStatus.active) m,
    ];
  }

  /// Asks a member to take over: the holder hands over, or (with
  /// [replacement]) a group admin replaces a holder who deleted their
  /// account. Either way the new holder must accept.
  Future<void> _handOver(KittyDetailDto x, {bool replacement = false}) async {
    final AppLocalizations l10n = context.l10n;
    final List<GroupMemberDto> members;
    try {
      members = await _groupMembers();
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, kittyError(l10n, error));
      }
      return;
    }
    if (!mounted) {
      return;
    }
    final String? to = await showOptionSheet<String>(
      context,
      title: replacement ? l10n.ktReplaceHolder : l10n.ktHandOverTitle,
      options: <SheetOption<String>>[
        for (final GroupMemberDto m in members)
          if (m.userId != x.holder.userId)
            SheetOption<String>(
              value: m.userId,
              label: m.displayName,
              icon: Icons.person_outline,
            ),
      ],
    );
    if (to == null || !mounted) {
      return;
    }
    await _run(
      () => _controller.handOver(to),
      success: replacement ? l10n.ktReplaceHolderSent : l10n.ktHandOverSent,
    );
  }

  Future<void> _acceptHandover(KittyDetailDto x, KittyHandoverDto h) async {
    final AppLocalizations l10n = context.l10n;
    if (h.replacement) {
      // Nothing can be received from a deleted holder: the server records
      // the cash on hand as a difference attributed to them.
      final bool ok = await showConfirmDialog(
        context,
        title: l10n.ktAcceptReplacementTitle,
        body: l10n.ktReplacementToYouBody(
          formatMoney(context, ref, x.cashOnHand),
        ),
        confirmLabel: l10n.ktAccept,
      );
      if (!ok || !mounted) {
        return;
      }
      await _run(
        () => _controller.answerHandover(h, KittyHandoverAnswer.accept),
        success: l10n.ktHandoverAcceptedDone,
      );
      return;
    }
    final String? received = await showDialog<String>(
      context: context,
      builder: (BuildContext dialogContext) => KittyAmountDialog(
        title: l10n.ktAcceptHandoverTitle,
        body: l10n.ktAcceptHandoverBody(
          formatMoney(context, ref, x.cashOnHand),
        ),
        label: l10n.ktAmountReceived,
        currency: x.currency,
        initial: x.cashOnHand.amount,
        confirmLabel: l10n.ktAccept,
        allowZero: true,
      ),
    );
    if (received == null || !mounted) {
      return;
    }
    await _run(
      () => _controller.answerHandover(
        h,
        KittyHandoverAnswer.accept,
        received: received,
      ),
      success: l10n.ktHandoverAcceptedDone,
    );
  }

  Future<void> _holderAccount(KittyDetailDto x) async {
    final AppLocalizations l10n = context.l10n;
    final AccountDto? account = await showAccountPicker(
      context,
      selectedId: x.myAccountId,
      currency: x.currency,
      title: l10n.ktHolderAccountTitle,
    );
    if (account == null || !mounted) {
      return;
    }
    await _run(
      () => _controller.setHolderAccount(account.id),
      success: l10n.ktHolderAccountSaved,
    );
  }

  Future<void> _addMember(KittyDetailDto x) async {
    final AppLocalizations l10n = context.l10n;
    final List<GroupMemberDto> members;
    try {
      members = await _groupMembers();
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, kittyError(l10n, error));
      }
      return;
    }
    if (!mounted) {
      return;
    }
    final Set<String> inKitty = <String>{
      for (final KittyMemberDto m in x.members)
        if (m.inKitty) m.person.userId,
    };
    final List<GroupMemberDto> candidates = <GroupMemberDto>[
      for (final GroupMemberDto m in members)
        if (!inKitty.contains(m.userId)) m,
    ];
    if (candidates.isEmpty) {
      showSnack(context, l10n.ktEveryoneIn);
      return;
    }
    final String? who = await showOptionSheet<String>(
      context,
      title: l10n.ktAddMember,
      options: <SheetOption<String>>[
        for (final GroupMemberDto m in candidates)
          SheetOption<String>(
            value: m.userId,
            label: m.displayName,
            icon: Icons.person_add_alt,
          ),
      ],
    );
    if (who == null || !mounted) {
      return;
    }
    final String? pledge = await showDialog<String>(
      context: context,
      builder: (BuildContext dialogContext) => KittyAmountDialog(
        title: l10n.ktAddMember,
        body: l10n.ktLateJoinerBody,
        label: l10n.ktPledge,
        currency: x.currency,
        initial: '',
        confirmLabel: l10n.ktAddMember,
        allowZero: true,
        optional: true,
      ),
    );
    if (pledge == null || !mounted) {
      return;
    }
    await _run(
      () => _controller.addMember(who, pledge: pledge.isEmpty ? null : pledge),
      success: l10n.ktMemberAdded,
    );
  }

  void _onMenu(_Menu item, KittyDetailDto x) {
    final AppLocalizations l10n = context.l10n;
    final String gid = widget.groupId;
    switch (item) {
      case _Menu.settings:
        context.push(KittyPaths.settings(gid, x.id));
      case _Menu.handOver:
        _handOver(x);
      case _Menu.replaceHolder:
        _handOver(x, replacement: true);
      case _Menu.count:
        context.push(KittyPaths.count(gid, x.id));
      case _Menu.topUp:
        context.push(KittyPaths.topUp(gid, x.id));
      case _Menu.account:
        _holderAccount(x);
      case _Menu.addMember:
        _addMember(x);
      case _Menu.cancel:
        _confirmStep(
          KittyStep.cancel,
          title: l10n.ktCancelTitle,
          body: l10n.ktCancelBody,
          confirm: l10n.ktCancelKitty,
          success: l10n.ktCancelledDone,
          destructive: true,
        );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<KittyDetailDto> kitty = ref.watch(
      kittyDetailProvider(widget.kittyId),
    );
    final KittyDetailDto? loaded = kitty.value;
    final KittyPermissions? p = loaded?.permissions;
    return DefaultTabController(
      length: 5,
      child: Scaffold(
        appBar: AppBar(
          title: Text(loaded?.name ?? l10n.ktTitle),
          actions: <Widget>[
            if (loaded != null && p != null)
              PopupMenuButton<_Menu>(
                tooltip: l10n.ktMoreActions,
                enabled: !_busy,
                onSelected: (_Menu item) => _onMenu(item, loaded),
                itemBuilder: (BuildContext context) => <PopupMenuEntry<_Menu>>[
                  if (p.canEdit)
                    PopupMenuItem<_Menu>(
                      value: _Menu.settings,
                      child: Text(l10n.ktSettingsTitle),
                    ),
                  if (p.canHandOver)
                    PopupMenuItem<_Menu>(
                      value: _Menu.handOver,
                      child: Text(l10n.ktHandOver),
                    ),
                  if (p.canReplaceHolder)
                    PopupMenuItem<_Menu>(
                      value: _Menu.replaceHolder,
                      child: Text(l10n.ktReplaceHolder),
                    ),
                  if (p.canCount)
                    PopupMenuItem<_Menu>(
                      value: _Menu.count,
                      child: Text(l10n.ktCountCash),
                    ),
                  if (p.canRequestTopUp)
                    PopupMenuItem<_Menu>(
                      value: _Menu.topUp,
                      child: Text(l10n.ktRequestTopUp),
                    ),
                  if (p.canSetAccount)
                    PopupMenuItem<_Menu>(
                      value: _Menu.account,
                      child: Text(l10n.ktHolderAccountTitle),
                    ),
                  if (p.canAddMember)
                    PopupMenuItem<_Menu>(
                      value: _Menu.addMember,
                      child: Text(l10n.ktAddMember),
                    ),
                  if (p.canCancel)
                    PopupMenuItem<_Menu>(
                      value: _Menu.cancel,
                      child: Text(l10n.ktCancelKitty),
                    ),
                ],
              ),
          ],
          bottom: loaded == null
              ? null
              : TabBar(
                  isScrollable: true,
                  tabAlignment: TabAlignment.start,
                  tabs: <Widget>[
                    Tab(text: l10n.ktTabOverview),
                    Tab(text: l10n.ktTabContributions),
                    Tab(text: l10n.ktTabExpenses),
                    Tab(text: l10n.ktTabMembers),
                    Tab(text: l10n.ktTabHistory),
                  ],
                ),
        ),
        body: Column(
          children: <Widget>[
            if (_busy || (kitty.isLoading && kitty.hasValue))
              const LinearProgressIndicator(),
            Expanded(
              child: KittyAsyncView(
                value: kitty,
                groupId: widget.groupId,
                onRetry: () =>
                    ref.invalidate(kittyDetailProvider(widget.kittyId)),
                data: (KittyDetailDto x) => TabBarView(
                  children: <Widget>[
                    RefreshIndicator(
                      onRefresh: _refresh,
                      child: _Overview(
                        kitty: x,
                        busy: _busy,
                        groupId: widget.groupId,
                        onStep: _step,
                        onConfirmStep: _confirmStep,
                        onAcceptHandover: (KittyHandoverDto h) =>
                            _acceptHandover(x, h),
                        onAnswerHandover:
                            (KittyHandoverDto h, KittyHandoverAnswer a) => _run(
                              () => _controller.answerHandover(h, a),
                              success: a == KittyHandoverAnswer.decline
                                  ? l10n.ktHandoverDeclinedDone
                                  : l10n.ktHandoverCancelledDone,
                            ),
                        onHandOver: () => _handOver(x),
                        onMovePosition: () => _movePosition(x),
                        onReplaceHolder: () => _handOver(x, replacement: true),
                        onHolderAccount: () => _holderAccount(x),
                      ),
                    ),
                    RefreshIndicator(
                      onRefresh: _refresh,
                      child: KittyContributionsTab(
                        kitty: x,
                        busy: _busy,
                        onConfirm: (KittyContributionDto c) =>
                            _confirmContribution(x, c),
                        onDispute: _disputeContribution,
                        onVoid: _voidContribution,
                        onPay: () => context.push(
                          KittyPaths.contribute(widget.groupId, x.id),
                        ),
                        onRecord: () => context.push(
                          KittyPaths.contribute(
                            widget.groupId,
                            x.id,
                            record: true,
                          ),
                        ),
                      ),
                    ),
                    RefreshIndicator(
                      onRefresh: _refresh,
                      child: KittyExpensesTab(
                        kitty: x,
                        onAdd: x.permissions.canAddExpense
                            ? () => context.push(
                                KittyPaths.addExpense(widget.groupId, x.id),
                              )
                            : null,
                      ),
                    ),
                    RefreshIndicator(
                      onRefresh: _refresh,
                      child: KittyMembersTab(kitty: x),
                    ),
                    RefreshIndicator(
                      onRefresh: _refresh,
                      child: KittyHistoryTab(kitty: x),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

typedef _ConfirmStep = Future<void> Function(
  KittyStep step, {
  required String title,
  required String body,
  required String confirm,
  required String success,
  bool destructive,
});

class _Overview extends ConsumerWidget {
  const _Overview({
    required this.kitty,
    required this.busy,
    required this.groupId,
    required this.onStep,
    required this.onConfirmStep,
    required this.onAcceptHandover,
    required this.onAnswerHandover,
    required this.onHandOver,
    required this.onMovePosition,
    required this.onReplaceHolder,
    required this.onHolderAccount,
  });

  final KittyDetailDto kitty;
  final bool busy;
  final String groupId;
  final Future<void> Function(KittyStep step, String success) onStep;
  final _ConfirmStep onConfirmStep;
  final void Function(KittyHandoverDto h) onAcceptHandover;
  final void Function(KittyHandoverDto h, KittyHandoverAnswer a)
  onAnswerHandover;
  final VoidCallback onHandOver;
  final VoidCallback onMovePosition;
  final VoidCallback onReplaceHolder;
  final VoidCallback onHolderAccount;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final String? me = ref.watch(currentUserIdProvider);
    final KittyDetailDto x = kitty;
    final KittyPermissions p = x.permissions;
    final String holder = kittyPersonName(l10n, x.holder);
    final bool iHold = x.myRole == KittyDetailDtoMyRole.holder;
    final KittyHandoverDto? handover = x.pendingHandover;
    final String state = x.state.json;
    final List<Widget> banners = <Widget>[
      if (state == 'draft' && p.canAcceptHolding)
        NoticeBanner(
          title: l10n.ktAskedToHoldTitle,
          message: l10n.ktAskedToHoldBody,
          action: Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            children: <Widget>[
              FilledButton(
                onPressed: busy
                    ? null
                    : () => onStep(
                        KittyStep.acceptHolding,
                        l10n.ktAcceptedHoldingDone,
                      ),
                child: Text(l10n.ktAcceptHolding),
              ),
              TextButton(
                onPressed: busy
                    ? null
                    : () => onConfirmStep(
                        KittyStep.declineHolding,
                        title: l10n.ktDeclineHoldingTitle,
                        body: l10n.ktDeclineHoldingBody,
                        confirm: l10n.ktDeclineHolding,
                        success: l10n.ktDeclinedHoldingDone,
                        destructive: true,
                      ),
                child: Text(l10n.ktDeclineHolding),
              ),
            ],
          ),
        )
      else if (state == 'draft' && x.holderDeclined)
        NoticeBanner(
          tone: NoticeTone.warning,
          message: l10n.ktHolderDeclinedBanner(holder),
        )
      else if (state == 'draft' && !x.holderAccepted)
        NoticeBanner(message: l10n.ktWaitingForHolder(holder)),
      if (p.canReplaceHolder && handover == null)
        NoticeBanner(
          tone: NoticeTone.warning,
          title: l10n.ktReplaceHolderTitle,
          message: l10n.ktReplaceHolderBody,
          action: FilledButton.tonal(
            onPressed: busy ? null : onReplaceHolder,
            child: Text(l10n.ktReplaceHolder),
          ),
        ),
      if (handover != null && handover.to.userId == me)
        NoticeBanner(
          title: handover.replacement
              ? l10n.ktReplacementToYouTitle
              : l10n.ktHandoverToYouTitle,
          message: handover.replacement
              ? l10n.ktReplacementToYouBody(
                  formatMoney(context, ref, x.cashOnHand),
                )
              : l10n.ktHandoverToYouBody(kittyPersonName(l10n, handover.from)),
          action: Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            children: <Widget>[
              FilledButton(
                onPressed: busy ? null : () => onAcceptHandover(handover),
                child: Text(l10n.ktAccept),
              ),
              TextButton(
                onPressed: busy
                    ? null
                    : () => onAnswerHandover(
                        handover,
                        KittyHandoverAnswer.decline,
                      ),
                child: Text(l10n.ktDecline),
              ),
            ],
          ),
        )
      else if (handover != null && p.canCancelHandover)
        NoticeBanner(
          message: handover.replacement
              ? l10n.ktReplacementWaiting(kittyPersonName(l10n, handover.to))
              : l10n.ktHandoverWaiting(kittyPersonName(l10n, handover.to)),
          action: TextButton(
            onPressed: busy
                ? null
                : () => onAnswerHandover(handover, KittyHandoverAnswer.cancel),
            child: Text(l10n.ktCancelHandover),
          ),
        )
      else if (handover != null)
        NoticeBanner(
          message: handover.replacement
              ? l10n.ktReplacementWaiting(kittyPersonName(l10n, handover.to))
              : l10n.ktHandoverInProgress(
                  kittyPersonName(l10n, handover.from),
                  kittyPersonName(l10n, handover.to),
                ),
        ),
      if (x.lowBalance)
        NoticeBanner(tone: NoticeTone.warning, message: l10n.ktLowBalanceBody),
      if (state == 'closing' && x.closeAwaitingRule)
        NoticeBanner(
          tone: NoticeTone.warning,
          title: l10n.ktAwaitingRuleTitle,
          message: p.canClose
              ? l10n.ktAwaitingRuleManager
              : l10n.ktAwaitingRuleMember,
          action: FilledButton.tonal(
            onPressed: () => context.push(KittyPaths.close(groupId, x.id)),
            child: Text(l10n.ktOpenSettleUp),
          ),
        )
      else if (state == 'closing')
        NoticeBanner(
          title: l10n.ktClosingTitle,
          message: l10n.ktClosingBody,
          action: FilledButton.tonal(
            onPressed: () => context.push(KittyPaths.close(groupId, x.id)),
            child: Text(l10n.ktOpenSettleUp),
          ),
        ),
      if (x.myRole == KittyDetailDtoMyRole.viewer)
        NoticeBanner(message: l10n.ktViewerBanner),
    ];
    final List<Widget> actions = <Widget>[
      if (p.canStart)
        FilledButton.icon(
          onPressed: busy
              ? null
              : () => onStep(KittyStep.start, l10n.ktStartedDone),
          icon: const Icon(Icons.play_arrow),
          label: Text(l10n.ktStartCollecting),
        ),
      if (p.canContribute)
        FilledButton.icon(
          onPressed: busy
              ? null
              : () => context.push(KittyPaths.contribute(groupId, x.id)),
          icon: const Icon(Icons.savings_outlined),
          label: Text(l10n.ktIvePaid),
        ),
      if (p.canRecordForOthers)
        OutlinedButton.icon(
          onPressed: busy
              ? null
              : () => context.push(
                  KittyPaths.contribute(groupId, x.id, record: true),
                ),
          icon: const Icon(Icons.add_card_outlined),
          label: Text(l10n.ktRecordContribution),
        ),
      if (p.canAddExpense)
        OutlinedButton.icon(
          onPressed: busy
              ? null
              : () => context.push(KittyPaths.addExpense(groupId, x.id)),
          icon: const Icon(Icons.receipt_long_outlined),
          label: Text(l10n.ktAddExpense),
        ),
      if (p.canStartSpending)
        OutlinedButton.icon(
          onPressed: busy
              ? null
              : () => onStep(KittyStep.startSpending, l10n.ktSpendingDone),
          icon: const Icon(Icons.shopping_cart_outlined),
          label: Text(l10n.ktStartSpending),
        ),
      if (p.canCount)
        OutlinedButton.icon(
          onPressed: busy
              ? null
              : () => context.push(KittyPaths.count(groupId, x.id)),
          icon: const Icon(Icons.payments_outlined),
          label: Text(l10n.ktCountCash),
        ),
      if (p.canRequestTopUp)
        OutlinedButton.icon(
          onPressed: busy
              ? null
              : () => context.push(KittyPaths.topUp(groupId, x.id)),
          icon: const Icon(Icons.trending_up),
          label: Text(l10n.ktRequestTopUp),
        ),
      if (p.canHandOver)
        OutlinedButton.icon(
          onPressed: busy ? null : onHandOver,
          icon: const Icon(Icons.swap_horiz),
          label: Text(l10n.ktHandOver),
        ),
      if (p.canMovePosition)
        OutlinedButton.icon(
          onPressed: busy ? null : onMovePosition,
          icon: const Icon(Icons.groups_outlined),
          label: Text(l10n.ktMovePosition),
        ),
      if (p.canClose || state == 'closing' || state == 'closed')
        OutlinedButton.icon(
          onPressed: () => context.push(KittyPaths.close(groupId, x.id)),
          icon: const Icon(Icons.flag_outlined),
          label: Text(
            state == 'closing' || state == 'closed'
                ? l10n.ktViewClosePlan
                : l10n.ktCloseKitty,
          ),
        ),
    ];
    final String? period = x.repeat == KittyDetailDtoRepeat.monthly
        ? switch ((x.periodStart, x.periodEnd)) {
            (final String s, final String e) => l10n.ktPeriodLine(
              x.periodNumber,
              LocalDates.displayRange(s, e, locale: locale),
            ),
            _ => null,
          }
        : null;
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.md, Insets.md, 96),
      children: <Widget>[
        Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.xs,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: <Widget>[
            KittyStateChip(state),
            Text(
              x.groupName,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ],
        ),
        if (period != null) ...<Widget>[
          const SizedBox(height: Insets.xs),
          Text(
            period,
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ],
        for (final Widget b in banners) ...<Widget>[
          const SizedBox(height: Insets.sm),
          b,
        ],
        const SizedBox(height: Insets.md),
        _CashCard(kitty: x),
        if (x.myRole != KittyDetailDtoMyRole.viewer) ...<Widget>[
          const SizedBox(height: Insets.md),
          _MyPositionCard(kitty: x),
        ],
        const SizedBox(height: Insets.md),
        SectionCard(
          title: l10n.ktCollectionTitle,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: KittyProgress(
                confirmed: x.confirmed,
                pledged: x.pledged,
                paidCount: x.paidCount,
                pledgedCount: x.pledgedCount,
              ),
            ),
            DetailRow(
              label: l10n.ktHolderLabel,
              value: iHold ? l10n.ktHeldByYou : holder,
            ),
            DetailRow(
              label: l10n.ktCloseRuleLabel,
              value: closeRuleLabel(l10n, x.closeRule.json),
            ),
            if (x.alertLevel case final Money a)
              DetailRow(
                label: l10n.ktAlertLabel,
                semanticsValue: formatMoney(context, ref, a),
                child: MoneyText(a),
              ),
            if (iHold && p.canSetAccount)
              ListTile(
                leading: const ExcludeSemantics(
                  child: CircleAvatar(
                    child: Icon(
                      Icons.account_balance_wallet_outlined,
                      size: 20,
                    ),
                  ),
                ),
                title: Text(l10n.ktHolderAccountTitle),
                subtitle: Text(
                  x.myAccountId == null
                      ? l10n.ktHolderAccountNone
                      : l10n.ktHolderAccountChosen,
                ),
                trailing: const Icon(Icons.chevron_right),
                onTap: busy ? null : onHolderAccount,
              ),
          ],
        ),
        if (actions.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          Wrap(spacing: Insets.sm, runSpacing: Insets.sm, children: actions),
        ],
        if (x.nextKittyId case final String next) ...<Widget>[
          const SizedBox(height: Insets.md),
          TextButton.icon(
            onPressed: () => context.push(AppRoutes.groupKitty(groupId, next)),
            icon: const Icon(Icons.arrow_forward),
            label: Text(l10n.ktNextPeriod),
          ),
        ],
        const SizedBox(height: Insets.md),
        Text(
          l10n.ktNeverMovesMoney,
          style: theme.textTheme.bodySmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }
}

class _CashCard extends ConsumerWidget {
  const _CashCard({required this.kitty});

  final KittyDetailDto kitty;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final KittyCashBreakdown c = kitty.cash;
    Widget row(String label, Money m) => DetailRow(
      label: label,
      semanticsValue: formatMoney(context, ref, m),
      child: MoneyText(m),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        HeroSurface(child: _CashHero(kitty: kitty)),
        const SizedBox(height: Insets.sm),
        SectionCard(
          padding: EdgeInsets.zero,
          children: <Widget>[
            ExpansionTile(
              title: Text(l10n.ktHowWorkedOut),
              children: <Widget>[
                row(l10n.ktBreakContributions, c.contributions),
                row(l10n.ktBreakExpenses, c.expenses),
                if (c.advances.amountMinor != 0)
                  row(l10n.ktBreakAdvances, c.advances),
                if (c.refunds.amountMinor != 0)
                  row(l10n.ktBreakRefunds, c.refunds),
                if (c.topUps.amountMinor != 0)
                  row(l10n.ktBreakTopUps, c.topUps),
                if (c.discrepancies.amountMinor != 0)
                  row(l10n.ktBreakDiscrepancies, c.discrepancies),
                if (c.carry.amountMinor != 0) row(l10n.ktBreakCarry, c.carry),
                row(l10n.ktBreakTotal, c.total),
                const SizedBox(height: Insets.sm),
              ],
            ),
          ],
        ),
      ],
    );
  }
}

/// The kitty's cash on hand as the headline figure on the hero surface.
class _CashHero extends StatelessWidget {
  const _CashHero({required this.kitty});

  final KittyDetailDto kitty;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final Color muted = theme.colorScheme.onSurfaceVariant;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Semantics(
          header: true,
          child: Text(
            l10n.ktCashOnHand,
            style: theme.textTheme.bodyMedium?.copyWith(color: muted),
          ),
        ),
        const SizedBox(height: Insets.xs),
        MoneyText(
          kitty.cashOnHand,
          label: l10n.ktCashOnHand,
          style: theme.textTheme.headlineLarge,
        ),
        const SizedBox(height: Insets.sm),
        Text(
          l10n.ktCashOnHandHelp,
          style: theme.textTheme.bodySmall?.copyWith(color: muted),
        ),
      ],
    );
  }
}

class _MyPositionCard extends ConsumerWidget {
  const _MyPositionCard({required this.kitty});

  final KittyDetailDto kitty;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final KittyDetailDto x = kitty;
    final String position = formatMoney(
      context,
      ref,
      unsignedMoney(x.myPosition),
    );
    return SectionCard(
      title: l10n.ktMyPositionTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(
            l10n.ktPledgeSummary(
              formatMoney(context, ref, x.myPledge),
              formatMoney(context, ref, x.myConfirmed),
            ),
            style: theme.textTheme.titleSmall,
          ),
        ),
        if (x.myPending.amountMinor != 0)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              l10n.ktPendingLine(formatMoney(context, ref, x.myPending)),
            ),
          ),
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: Insets.md,
            vertical: Insets.xs,
          ),
          child: Text(myPositionText(l10n, position, x.myPosition.amountMinor)),
        ),
        if (x.myAdvances.amountMinor != 0)
          DetailRow(
            label: l10n.ktAdvances,
            semanticsValue: formatMoney(context, ref, x.myAdvances),
            child: MoneyText(x.myAdvances),
          ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(
            l10n.ktPositionHelp,
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ),
      ],
    );
  }
}

/// Asks for an amount in [currency]; returns the exact decimal ("" when
/// [optional] and left empty), or null when cancelled.
class KittyAmountDialog extends ConsumerStatefulWidget {
  /// Creates the dialog.
  const KittyAmountDialog({
    required this.title,
    required this.label,
    required this.currency,
    required this.initial,
    required this.confirmLabel,
    this.body,
    this.allowZero = false,
    this.optional = false,
    super.key,
  });

  /// Title.
  final String title;

  /// Explanation.
  final String? body;

  /// Field label.
  final String label;

  /// Currency of the amount.
  final String currency;

  /// Initial text.
  final String initial;

  /// Confirm button.
  final String confirmLabel;

  /// Whether zero is accepted.
  final bool allowZero;

  /// Whether an empty value is accepted.
  final bool optional;

  @override
  ConsumerState<KittyAmountDialog> createState() => _KittyAmountDialogState();
}

class _KittyAmountDialogState extends ConsumerState<KittyAmountDialog> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final TextEditingController _amount = TextEditingController(
    text: widget.initial,
  );

  @override
  void dispose() {
    _amount.dispose();
    super.dispose();
  }

  void _submit() {
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    if (widget.optional && _amount.text.trim().isEmpty) {
      Navigator.of(context).pop('');
      return;
    }
    final String? value = readAmount(
      context,
      ref,
      _amount.text,
      currency: widget.currency,
      allowZero: widget.allowZero,
    ).value;
    if (value != null) {
      Navigator.of(context).pop(value);
    }
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(widget.title),
    scrollable: true,
    content: Form(
      key: _form,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          if (widget.body case final String body) ...<Widget>[
            Text(body),
            const SizedBox(height: Insets.md),
          ],
          AmountField(
            controller: _amount,
            label: widget.optional
                ? context.l10n.optionalLabel(widget.label)
                : widget.label,
            currency: widget.currency,
            isRequired: !widget.optional,
            allowZero: widget.allowZero,
            autofocus: true,
          ),
        ],
      ),
    ),
    actions: <Widget>[
      TextButton(
        onPressed: () => Navigator.of(context).pop(),
        child: Text(context.l10n.actionCancel),
      ),
      FilledButton(onPressed: _submit, child: Text(widget.confirmLabel)),
    ],
  );
}

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/kitty/application/kitty_providers.dart';
import 'package:montra_mobile/features/kitty/data/kitty_api.dart';
import 'package:montra_mobile/features/kitty/domain/kitty_display.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_widgets.dart';

/// The close plan: who returns what to whom, the rule used and the
/// arithmetic, expandable per person. Before closing, another rule can be
/// previewed and the holder or an admin starts closing; afterwards the
/// frozen plan shows with its kitty settlements (report, confirm, dispute,
/// waive or move into group balances) and, for a treat, every member's
/// approval.
class KittyCloseScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const KittyCloseScreen({
    required this.groupId,
    required this.kittyId,
    super.key,
  });

  /// The group.
  final String groupId;

  /// The kitty.
  final String kittyId;

  @override
  ConsumerState<KittyCloseScreen> createState() => _KittyCloseScreenState();
}

class _KittyCloseScreenState extends ConsumerState<KittyCloseScreen> {
  String? _rule;
  String? _rolloverTarget;
  // The holder or an admin chose "Choose another rule" while a treat waits.
  bool _changingRule = false;
  final TextEditingController _treat = TextEditingController();
  bool _busy = false;

  KittyDetailController get _controller =>
      ref.read(kittyDetailProvider(widget.kittyId).notifier);

  @override
  void dispose() {
    _treat.dispose();
    super.dispose();
  }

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

  Future<void> _close(KittyDetailDto x, String rule) async {
    final AppLocalizations l10n = context.l10n;
    if (rule == 'roll_over' &&
        x.repeat != KittyDetailDtoRepeat.monthly &&
        _rolloverTarget == null) {
      showSnack(context, l10n.ktChooseRolloverTarget);
      return;
    }
    if (rule == 'donate' && _treat.text.trim().isEmpty) {
      showSnack(context, l10n.ktTreatNeeded);
      return;
    }
    // Donate from a kitty in another currency: the treat is a group expense
    // in the group currency at a rate the closer confirms (members see it).
    String? rate;
    if (rule == 'donate' && x.currency != x.groupCurrency) {
      rate = await showKittyRateDialog(
        context,
        title: l10n.ktTreatTitle,
        body: l10n.ktMoveRateBody(x.groupCurrency),
        confirmLabel: l10n.actionContinue,
        from: x.currency,
        to: x.groupCurrency,
      );
      if (rate == null || !mounted) {
        return;
      }
    }
    final bool again = x.state.json == 'closing';
    final bool ok = await showConfirmDialog(
      context,
      title: again ? l10n.ktCloseWithRuleTitle : l10n.ktCloseTitle,
      body: l10n.ktCloseBody(closeRuleLabel(l10n, rule)),
      confirmLabel: l10n.ktCloseKitty,
    );
    if (!ok || !mounted) {
      return;
    }
    await _run(
      () => _controller.close(
        rule: rule,
        rolloverTargetKittyId: rule == 'roll_over' ? _rolloverTarget : null,
        treatDescription: rule == 'donate' ? _treat.text.trim() : null,
        fxRate: rate,
      ),
      success: again ? l10n.ktCloseRuleChangedDone : l10n.ktCloseStarted,
    );
    if (mounted) {
      setState(() => _changingRule = false);
    }
  }

  Future<void> _declineTreat() async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.ktDeclineTreatTitle,
      body: l10n.ktDeclineTreatBody,
      confirmLabel: l10n.ktDeclineTreat,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    await _run(
      () => _controller.step(KittyStep.declineTreat),
      success: l10n.ktTreatDeclinedDone,
    );
  }

  Future<void> _settle(
    KittySettlementDto s,
    KittySettlementAnswer answer,
  ) async {
    final AppLocalizations l10n = context.l10n;
    String? method;
    String? reason;
    String? fxRate;
    switch (answer) {
      case KittySettlementAnswer.report:
        method = await showOptionSheet<String>(
          context,
          title: l10n.ktHowPaid,
          options: <SheetOption<String>>[
            for (final String m in kittyMethods)
              SheetOption<String>(value: m, label: kittyMethodLabel(l10n, m)),
          ],
        );
        if (method == null) {
          return;
        }
      case KittySettlementAnswer.dispute:
        reason = await showKittyTextDialog(
          context,
          title: l10n.ktSettleDispute,
          label: l10n.optionalLabel(l10n.ktNoteLabel),
          confirmLabel: l10n.ktSettleDispute,
          destructive: true,
        );
        if (reason == null) {
          return;
        }
      case KittySettlementAnswer.waive:
        if (!await showConfirmDialog(
          context,
          title: l10n.ktSettleWaive,
          body: l10n.ktWaiveBody,
          confirmLabel: l10n.ktSettleWaive,
        )) {
          return;
        }
      case KittySettlementAnswer.move:
        if (s.moveNeedsRate) {
          final KittyDetailDto? k = ref
              .read(kittyDetailProvider(widget.kittyId))
              .value;
          if (k == null) {
            return;
          }
          fxRate = await showKittyRateDialog(
            context,
            title: l10n.ktSettleMove,
            body:
                '${l10n.ktMoveSettlementBody} '
                '${l10n.ktMoveRateBody(k.groupCurrency)}',
            confirmLabel: l10n.ktSettleMove,
            from: k.currency,
            to: k.groupCurrency,
          );
          if (fxRate == null) {
            return;
          }
        } else if (!await showConfirmDialog(
          context,
          title: l10n.ktSettleMove,
          body: l10n.ktMoveSettlementBody,
          confirmLabel: l10n.ktSettleMove,
        )) {
          return;
        }
      case KittySettlementAnswer.confirm:
        break;
    }
    if (!mounted) {
      return;
    }
    await _run(
      () => _controller.answerSettlement(
        s,
        answer,
        method: method,
        reason: reason == null || reason.isEmpty ? null : reason,
        fxRate: fxRate,
      ),
      success: l10n.ktSettleDone,
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<KittyDetailDto> kitty = ref.watch(
      kittyDetailProvider(widget.kittyId),
    );
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.ktClosePlanTitle),
        bottom: _busy
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
      ),
      body: KittyAsyncView(
        value: kitty,
        groupId: widget.groupId,
        onRetry: () => ref.invalidate(kittyDetailProvider(widget.kittyId)),
        data: _body,
      ),
    );
  }

  Widget _body(KittyDetailDto x) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String state = x.state.json;
    // Closing without a plan (a declined treat, a replaced holder), or the
    // holder or an admin choosing another rule while a treat waits: the
    // rule is chosen again (a new close round).
    final bool awaiting = state == 'closing' && x.closeAwaitingRule;
    final bool choosing =
        awaiting || (_changingRule && x.permissions.canChangeCloseRule);
    final bool frozen =
        !choosing &&
        (state == 'closing' ||
            state == 'closed' ||
            state == 'cancelled' ||
            (x.closePlan?.frozen ?? false));
    final String rule = frozen
        ? (x.closePlan?.rule.json ?? x.closeRule.json)
        : (_rule ?? x.closeRule.json);
    final KittyClosePlanDto? frozenPlan = frozen ? x.closePlan : null;
    final ClosePlanKey key = (
      kittyId: x.id,
      rule: frozen || rule == x.closeRule.json ? null : rule,
    );
    final AsyncValue<KittyClosePlanDto>? preview = frozenPlan == null
        ? ref.watch(closePlanProvider(key))
        : null;
    final KittyClosePlanDto? plan = frozenPlan ?? preview?.value;
    return ListView(
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.md, Insets.md, 96),
      children: <Widget>[
        Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.xs,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: <Widget>[
            Text(x.name, style: theme.textTheme.titleMedium),
            KittyStateChip(state),
          ],
        ),
        if (awaiting) ...<Widget>[
          const SizedBox(height: Insets.sm),
          NoticeBanner(
            tone: NoticeTone.warning,
            title: l10n.ktAwaitingRuleTitle,
            message: x.permissions.canClose
                ? l10n.ktAwaitingRuleManager
                : l10n.ktAwaitingRuleMember,
          ),
        ],
        const SizedBox(height: Insets.sm),
        Text(
          frozen ? l10n.ktPlanFrozen : l10n.ktPlanPreview,
          style: theme.textTheme.bodySmall,
        ),
        if (!frozen) ...<Widget>[
          const SizedBox(height: Insets.md),
          Text(l10n.ktCloseRuleLabel, style: theme.textTheme.titleSmall),
          Wrap(
            spacing: Insets.xs,
            runSpacing: Insets.xs,
            children: <Widget>[
              for (final String r in kittyCloseRules)
                ChoiceChip(
                  label: Text(closeRuleLabel(l10n, r)),
                  selected: rule == r,
                  onSelected: (_) => setState(() => _rule = r),
                ),
            ],
          ),
          Text(closeRuleHelp(l10n, rule), style: theme.textTheme.bodySmall),
        ] else
          DetailRow(
            label: l10n.ktCloseRuleLabel,
            value: closeRuleLabel(l10n, rule),
          ),
        const SizedBox(height: Insets.md),
        if (plan != null)
          _PlanView(plan: plan)
        else if (preview != null && preview.hasError && !preview.isLoading)
          ErrorStateView(
            error: preview.error!,
            onRetry: () => ref.invalidate(closePlanProvider(key)),
          )
        else
          const LoadingStateView(),
        if (!frozen &&
            (x.permissions.canClose ||
                x.permissions.canChangeCloseRule)) ...<Widget>[
          const SizedBox(height: Insets.md),
          if (rule == 'roll_over' && x.repeat != KittyDetailDtoRepeat.monthly)
            _RolloverPicker(
              kitty: x,
              selected: _rolloverTarget,
              onChanged: (String? id) => setState(() => _rolloverTarget = id),
            ),
          if (rule == 'donate')
            TextField(
              controller: _treat,
              maxLength: 200,
              decoration: InputDecoration(
                labelText: l10n.ktTreatLabel,
                helperText: l10n.ktTreatHelp,
              ),
            ),
          const SizedBox(height: Insets.sm),
          FilledButton.icon(
            onPressed: _busy ? null : () => _close(x, rule),
            icon: const Icon(Icons.flag_outlined),
            label: Text(l10n.ktStartClosing),
          ),
        ],
        if (x.treatDescription case final String treat
            when !choosing) ...<Widget>[
          const SizedBox(height: Insets.md),
          _TreatCard(
            kitty: x,
            treat: treat,
            busy: _busy,
            onApprove: () => _run(
              () => _controller.step(KittyStep.approveTreat),
              success: l10n.ktTreatApprovedDone,
            ),
            onDecline: _declineTreat,
            onChangeRule: () => setState(() {
              _changingRule = true;
              _rule = null;
            }),
          ),
        ],
        if (x.settlements.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.ktSettlementsTitle,
            children: <Widget>[
              for (final KittySettlementDto s in x.settlements)
                _SettlementTile(
                  settlement: s,
                  busy: _busy,
                  onAnswer: (KittySettlementAnswer a) => _settle(s, a),
                ),
            ],
          ),
        ],
        const SizedBox(height: Insets.md),
        Text(l10n.ktNeverMovesMoney, style: theme.textTheme.bodySmall),
      ],
    );
  }
}

class _RolloverPicker extends ConsumerWidget {
  const _RolloverPicker({
    required this.kitty,
    required this.selected,
    required this.onChanged,
  });

  final KittyDetailDto kitty;
  final String? selected;
  final ValueChanged<String?> onChanged;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<KittyDto>> list = ref.watch(
      groupKittiesProvider((groupId: kitty.groupId, state: 'open')),
    );
    final List<KittyDto> targets = <KittyDto>[
      for (final KittyDto k in list.value ?? const <KittyDto>[])
        if (k.id != kitty.id &&
            k.currency == kitty.currency &&
            k.holder.userId == kitty.holder.userId &&
            kittyIsOpen(k.state.json))
          k,
    ];
    if (list.value == null) {
      return const SizedBox.shrink();
    }
    if (targets.isEmpty) {
      return NoticeBanner(
        tone: NoticeTone.warning,
        message: l10n.ktNoRolloverTarget,
      );
    }
    return RadioGroup<String>(
      groupValue: selected,
      onChanged: onChanged,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(l10n.ktRolloverInto),
          for (final KittyDto k in targets)
            RadioListTile<String>(
              contentPadding: EdgeInsets.zero,
              value: k.id,
              title: Text(k.name),
            ),
        ],
      ),
    );
  }
}

class _PlanView extends ConsumerWidget {
  const _PlanView({required this.plan});

  final KittyClosePlanDto plan;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    Widget row(String label, Money m) => DetailRow(
      label: label,
      semanticsValue: formatMoney(context, ref, m),
      child: MoneyText(m),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        SectionCard(
          title: l10n.ktPlanSummary,
          children: <Widget>[
            row(l10n.ktCashOnHand, plan.cashOnHand),
            if (plan.advances.amountMinor != 0)
              row(l10n.ktAdvances, plan.advances),
            row(l10n.ktLeftover, plan.leftover),
            if (plan.treat.amountMinor != 0)
              row(l10n.ktTreatAmount, plan.treat),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(
                plan.sum.amountMinor == 0
                    ? l10n.ktPlanSumsToZero
                    : l10n.ktPlanSumOff(formatMoney(context, ref, plan.sum)),
                style: theme.textTheme.bodySmall,
              ),
            ),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(
                l10n.ktPlanComputed(
                  formatDateTime(plan.computedAt, locale: locale),
                ),
                style: theme.textTheme.bodySmall,
              ),
            ),
          ],
        ),
        const SizedBox(height: Insets.md),
        SectionCard(
          title: l10n.ktWhoPaysWhom,
          children: <Widget>[
            if (plan.transfers.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(
                  l10n.ktNoTransfers,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            for (final KittyPlanTransfer t in plan.transfers)
              ListTile(
                leading: ExcludeSemantics(
                  child: Icon(
                    t.kind == KittyPlanTransferKind.refund
                        ? Icons.call_made
                        : Icons.call_received,
                  ),
                ),
                title: Text(
                  l10n.ktTransferLine(
                    kittyPersonName(l10n, t.from),
                    kittyPersonName(l10n, t.to),
                    formatMoney(context, ref, t.amount),
                  ),
                ),
                subtitle: Text(
                  t.kind == KittyPlanTransferKind.refund
                      ? l10n.ktRefund
                      : l10n.ktTopUpKind,
                ),
              ),
          ],
        ),
        const SizedBox(height: Insets.md),
        SectionCard(
          title: l10n.ktPerPerson,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(
                l10n.ktPerPersonHelp,
                style: theme.textTheme.bodySmall,
              ),
            ),
            for (final KittyPlanLineDto line in plan.lines)
              _PlanLine(line: line),
          ],
        ),
      ],
    );
  }
}

class _PlanLine extends ConsumerWidget {
  const _PlanLine({required this.line});

  final KittyPlanLineDto line;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final KittyPlanLineDto l = line;
    final String name = kittyPersonName(l10n, l.person);
    final String settle = formatMoney(context, ref, unsignedMoney(l.settle));
    final String headline = l.holder
        ? l10n.ktLineHolder
        : l.settle.amountMinor > 0
        ? l10n.ktLineGetsBack(settle)
        : l.settle.amountMinor < 0
        ? l10n.ktLinePays(settle)
        : l10n.ktLineNothing;
    Widget row(String label, Money? m) => m == null
        ? DetailRow(label: label, value: l10n.ktHiddenValue)
        : DetailRow(
            label: label,
            semanticsValue: formatMoney(context, ref, m),
            child: MoneyText(m),
          );
    return ExpansionTile(
      title: Text(name),
      subtitle: Text(headline),
      children: <Widget>[
        row(l10n.ktArContributed, l.contributed),
        row(l10n.ktArShares, l.shares),
        row(l10n.ktArAdjustments, l.adjustments),
        row(l10n.ktArPosition, l.position),
        row(l10n.ktArAdvances, l.advances),
        row(l10n.ktArNet, l.net),
        if (l.ruleAdjustment.amountMinor != 0)
          row(l10n.ktArRule, l.ruleAdjustment),
        if (l.treatShare.amountMinor != 0) row(l10n.ktArTreat, l.treatShare),
        if (l.remainder.amountMinor != 0) row(l10n.ktArRemainder, l.remainder),
        row(l10n.ktArEntitlement, l.entitlement),
        row(l10n.ktArSettle, l.settle),
      ],
    );
  }
}

class _SettlementTile extends ConsumerWidget {
  const _SettlementTile({
    required this.settlement,
    required this.busy,
    required this.onAnswer,
  });

  final KittySettlementDto settlement;
  final bool busy;
  final ValueChanged<KittySettlementAnswer> onAnswer;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final KittySettlementDto s = settlement;
    final (String status, StatusTone tone, IconData icon) =
        settlementStatusLabel(l10n, s.status.json);
    final bool reported = s.status == KittySettlementDtoStatus.userReportedPaid;
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.xs,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            l10n.ktTransferLine(
              kittyPersonName(l10n, s.payer),
              kittyPersonName(l10n, s.payee),
              formatMoney(context, ref, s.amount),
            ),
            style: theme.textTheme.titleSmall,
          ),
          Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            children: <Widget>[
              StatusLabel(text: status, tone: tone, icon: icon),
              if (reported) Text(kittyMethodLabel(l10n, s.method.json)),
            ],
          ),
          if (s.resolution != null)
            Text(
              s.status == KittySettlementDtoStatus.confirmed
                  ? l10n.ktResolvedConfirmed
                  : l10n.ktResolvedWaived,
              style: theme.textTheme.bodySmall,
            ),
          if (s.disputeReason case final String r when r.isNotEmpty)
            Text(l10n.ktDisputeNoteShown(r), style: theme.textTheme.bodySmall),
          Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            children: <Widget>[
              if (s.canReport)
                FilledButton.tonal(
                  onPressed: busy
                      ? null
                      : () => onAnswer(KittySettlementAnswer.report),
                  child: Text(l10n.ktSettleReport),
                ),
              if (s.canConfirm)
                FilledButton.tonal(
                  onPressed: busy
                      ? null
                      : () => onAnswer(KittySettlementAnswer.confirm),
                  child: Text(l10n.ktSettleConfirm),
                ),
              if (s.canConfirm && reported)
                TextButton(
                  onPressed: busy
                      ? null
                      : () => onAnswer(KittySettlementAnswer.dispute),
                  child: Text(l10n.ktSettleDispute),
                ),
              if (s.canWaive)
                TextButton(
                  onPressed: busy
                      ? null
                      : () => onAnswer(KittySettlementAnswer.waive),
                  child: Text(l10n.ktSettleWaive),
                ),
              if (s.canMove)
                TextButton(
                  onPressed: busy
                      ? null
                      : () => onAnswer(KittySettlementAnswer.move),
                  child: Text(l10n.ktSettleMove),
                ),
            ],
          ),
          const Divider(height: Insets.md),
        ],
      ),
    );
  }
}

class _TreatCard extends ConsumerWidget {
  const _TreatCard({
    required this.kitty,
    required this.treat,
    required this.busy,
    required this.onApprove,
    required this.onDecline,
    required this.onChangeRule,
  });

  final KittyDetailDto kitty;
  final String treat;
  final bool busy;
  final VoidCallback onApprove;
  final VoidCallback onDecline;
  final VoidCallback onChangeRule;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String? me = ref.watch(currentUserIdProvider);
    final KittyDetailDto x = kitty;
    final KittyPermissions p = x.permissions;
    final bool approved = x.treatApprovals.any(
      (KittyPersonRef person) => person.userId == me,
    );
    final int members = x.members.where((KittyMemberDto m) => m.inKitty).length;
    return SectionCard(
      title: l10n.ktTreatTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(treat),
        ),
        if (x.treatFx case final KittyTreatFxdto fx)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.xs,
            ),
            child: Text(
              l10n.ktTreatRate(
                fx.rate,
                x.groupCurrency,
                x.currency,
                formatMoney(context, ref, fx.groupAmount),
              ),
            ),
          ),
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: Insets.md,
            vertical: Insets.xs,
          ),
          child: Text(l10n.ktTreatApprovals(x.treatApprovals.length, members)),
        ),
        if (approved && !p.canApproveTreat)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(l10n.ktTreatYouApproved),
          ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            children: <Widget>[
              if (p.canApproveTreat)
                FilledButton(
                  onPressed: busy ? null : onApprove,
                  child: Text(l10n.ktApproveTreat),
                ),
              if (p.canDeclineTreat)
                OutlinedButton(
                  onPressed: busy ? null : onDecline,
                  child: Text(l10n.ktDeclineTreat),
                ),
              if (p.canChangeCloseRule)
                TextButton(
                  onPressed: busy ? null : onChangeRule,
                  child: Text(l10n.ktChangeCloseRule),
                ),
            ],
          ),
        ),
      ],
    );
  }
}

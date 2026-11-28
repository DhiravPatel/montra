import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/accounts/presentation/account_picker.dart';
import 'package:montra_mobile/features/lend_borrow/application/lend_borrow_providers.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_display.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/iou_calculation_card.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/lend_borrow_paths.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/lend_borrow_widgets.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/link_target_picker.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/note_dialog.dart';

/// One money IOU: what remains, the full interest calculation, the
/// repayments (interest first), forgiven amounts, proposals, the timeline
/// and the private note. The buttons come from the server's `actions`, so
/// the user only sees what they may do now; a stale change reloads.
class IouDetailScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const IouDetailScreen({required this.iouId, super.key});

  /// The IOU.
  final String iouId;

  @override
  ConsumerState<IouDetailScreen> createState() => _IouDetailScreenState();
}

class _IouDetailScreenState extends ConsumerState<IouDetailScreen> {
  bool _busy = false;

  IouDetailController get _controller =>
      ref.read(iouDetailProvider(widget.iouId).notifier);

  Future<void> _refresh() async {
    ref.invalidate(iouDetailProvider(widget.iouId));
    try {
      await ref.read(iouDetailProvider(widget.iouId).future);
    } on Object {
      // Shown by the screen state.
    }
  }

  /// Runs [task] with the busy indicator and reports [success] or the
  /// error; a stale version reloads the IOU.
  Future<void> _guard(
    Future<void> Function() task, {
    required String success,
  }) async {
    if (_busy) {
      return;
    }
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy = true);
    try {
      await task();
      if (mounted) {
        showSnack(context, success);
      }
    } on ApiException catch (error) {
      final bool stale =
          error.code == ErrorObjectCode.versionConflict ||
          error.code == ErrorObjectCode.conflict ||
          error.code == ErrorObjectCode.notFound;
      if (stale) {
        ref.invalidate(iouDetailProvider(widget.iouId));
      }
      if (mounted) {
        showSnack(
          context,
          error.code == ErrorObjectCode.versionConflict
              ? l10n.versionConflictReloaded
              : lendBorrowError(l10n, error),
        );
      }
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, lendBorrowError(l10n, error));
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _confirm(IouDetailDto x) async {
    final AppLocalizations l10n = context.l10n;
    final _ConfirmChoice? choice = await showOptionSheet<_ConfirmChoice>(
      context,
      title: l10n.lbConfirmTitle,
      options: <SheetOption<_ConfirmChoice>>[
        SheetOption<_ConfirmChoice>(
          value: _ConfirmChoice.only,
          label: l10n.lbConfirmOnly,
          icon: Icons.check,
        ),
        SheetOption<_ConfirmChoice>(
          value: _ConfirmChoice.withAccount,
          label: l10n.lbConfirmWithAccount,
          subtitle: x.myRole == IouDetailDtoMyRole.borrower
              ? l10n.lbAccountHelpBorrowed
              : l10n.lbAccountHelpLent,
          icon: Icons.account_balance_wallet_outlined,
        ),
        SheetOption<_ConfirmChoice>(
          value: _ConfirmChoice.withTransaction,
          label: l10n.lbConfirmWithExisting,
          subtitle: l10n.lbLinkExistingHelp,
          icon: Icons.receipt_long_outlined,
        ),
      ],
    );
    if (choice == null || !mounted) {
      return;
    }
    String? accountId;
    String? transactionId;
    switch (choice) {
      case _ConfirmChoice.only:
        break;
      case _ConfirmChoice.withAccount:
        final AccountDto? account = await showAccountPicker(
          context,
          currency: x.currency,
        );
        if (account == null || !mounted) {
          return;
        }
        accountId = account.id;
      case _ConfirmChoice.withTransaction:
        transactionId = await Navigator.of(context).push<String>(
          MaterialPageRoute<String>(
            fullscreenDialog: true,
            builder: (BuildContext _) => LinkCandidatesScreen(iouId: x.id),
          ),
        );
        if (transactionId == null || !mounted) {
          return;
        }
    }
    await _guard(
      () => _controller.confirm(
        accountId: accountId,
        transactionId: transactionId,
      ),
      success: l10n.lbConfirmedDone,
    );
  }

  Future<void> _decline() async {
    final AppLocalizations l10n = context.l10n;
    final String? reason = await showTextDialog(
      context,
      title: l10n.lbDeclineTitle,
      body: l10n.lbDeclineBody,
      label: l10n.optionalLabel(l10n.lbDeclineReasonLabel),
      confirmLabel: l10n.lbDecline,
      maxLength: 500,
      destructive: true,
    );
    if (reason == null || !mounted) {
      return;
    }
    await _guard(
      () => _controller.decline(reason: reason.isEmpty ? null : reason),
      success: l10n.lbDeclinedDone,
    );
  }

  Future<void> _remind() async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.lbRemindTitle,
      body: l10n.lbRemindBody,
      confirmLabel: l10n.lbRemindSend,
    );
    if (ok && mounted) {
      await _guard(_controller.remind, success: l10n.lbRemindedDone);
    }
  }

  Future<void> _linkAccount(IouDetailDto x) async {
    final AppLocalizations l10n = context.l10n;
    final LinkTarget? to = await showLinkTargetPicker(context, iou: x);
    if (to != null && mounted) {
      await _guard(
        () => _controller.linkAccount(
          accountId: to.accountId,
          transactionId: to.transactionId,
        ),
        success: to.transactionId == null
            ? l10n.lbLinkedDone
            : l10n.lbLinkedExistingDone,
      );
    }
  }

  Future<void> _linkRepayment(IouDetailDto x, IouRepaymentDto r) async {
    final AppLocalizations l10n = context.l10n;
    final LinkTarget? to = await showLinkTargetPicker(
      context,
      iou: x,
      repaymentId: r.id,
    );
    if (to != null && mounted) {
      await _guard(
        () => _controller.linkRepaymentAccount(
          r.id,
          accountId: to.accountId,
          transactionId: to.transactionId,
        ),
        success: to.transactionId == null
            ? l10n.lbLinkedDone
            : l10n.lbLinkedExistingDone,
      );
    }
  }

  Future<void> _resolveDeclinedTransfer(
    IouDeclinedTransferInputAction action,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final bool voiding = action == IouDeclinedTransferInputAction.voidValue;
    final bool ok = await showConfirmDialog(
      context,
      title: voiding
          ? l10n.lbDeclinedTransferVoidTitle
          : l10n.lbDeclinedTransferKeepTitle,
      body: voiding
          ? l10n.lbDeclinedTransferVoidBody
          : l10n.lbDeclinedTransferKeepBody,
      confirmLabel: voiding
          ? l10n.lbDeclinedTransferVoid
          : l10n.lbDeclinedTransferKeep,
      destructive: voiding,
    );
    if (ok && mounted) {
      await _guard(
        () => _controller.resolveDeclinedTransfer(action),
        success: voiding
            ? l10n.lbDeclinedTransferVoidedDone
            : l10n.lbDeclinedTransferKeptDone,
      );
    }
  }

  Future<void> _answerRepayment(IouRepaymentDto r, {required bool ok}) async {
    final AppLocalizations l10n = context.l10n;
    if (ok) {
      await _guard(
        () => _controller.answerRepayment(r, confirm: true),
        success: l10n.lbRepaymentConfirmedDone,
      );
      return;
    }
    final String? reason = await showTextDialog(
      context,
      title: l10n.lbRepaymentRejectTitle,
      body: l10n.lbRepaymentRejectBody,
      label: l10n.optionalLabel(l10n.lbDeclineReasonLabel),
      confirmLabel: l10n.lbReject,
      maxLength: 500,
      destructive: true,
    );
    if (reason != null && mounted) {
      await _guard(
        () => _controller.answerRepayment(
          r,
          confirm: false,
          reason: reason.isEmpty ? null : reason,
        ),
        success: l10n.lbRepaymentRejectedDone,
      );
    }
  }

  Future<void> _answerProposal(IouProposalDto p, String action) async {
    final AppLocalizations l10n = context.l10n;
    await _guard(
      () => _controller.answerProposal(p.id, action),
      success: switch (action) {
        'accept' => l10n.lbProposalAcceptedDone,
        'reject' => l10n.lbProposalRejectedDone,
        _ => l10n.lbProposalWithdrawnDone,
      },
    );
  }

  Future<void> _editNote(IouDetailDto x) async {
    final AppLocalizations l10n = context.l10n;
    final String? body = await showTextDialog(
      context,
      title: l10n.lbNoteTitle,
      body: l10n.lbPrivateNoteHelp,
      label: l10n.lbPrivateNoteLabel,
      confirmLabel: l10n.actionSave,
      initial: x.myNote ?? '',
      maxLength: 1000,
      multiline: true,
    );
    if (body != null && mounted) {
      await _guard(() => _controller.saveNote(body), success: l10n.lbNoteSaved);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<IouDetailDto> iou = ref.watch(
      iouDetailProvider(widget.iouId),
    );
    final IouDetailDto? loaded = iou.value;
    return Scaffold(
      appBar: AppBar(
        title: Text(
          loaded == null ? l10n.lbIouTitle : personName(l10n, loaded.person),
        ),
        bottom: _busy || (iou.isLoading && iou.hasValue)
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
        actions: <Widget>[
          if (loaded != null && loaded.actions.edit)
            IconButton(
              tooltip: l10n.lbEditTitle,
              icon: const Icon(Icons.edit_outlined),
              onPressed: _busy
                  ? null
                  : () => context.push(AppRoutes.editLendBorrowIou(loaded.id)),
            ),
        ],
      ),
      body: AsyncValueView<IouDetailDto>(
        value: iou,
        onRetry: () => ref.invalidate(iouDetailProvider(widget.iouId)),
        data: (IouDetailDto x) => RefreshIndicator(
          onRefresh: _refresh,
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.md,
              Insets.md,
              Insets.xl,
            ),
            children: <Widget>[
              _Header(iou: x),
              for (final String w in x.warnings) ...<Widget>[
                const SizedBox(height: Insets.sm),
                if (w == 'declined_transfer_open')
                  NoticeBanner(
                    tone: NoticeTone.warning,
                    title: l10n.lbDeclinedTransferTitle,
                    message: warningLabel(l10n, w),
                    action: x.actions.resolveDeclinedTransfer
                        ? Wrap(
                            spacing: Insets.sm,
                            runSpacing: Insets.xs,
                            children: <Widget>[
                              OutlinedButton(
                                onPressed: _busy
                                    ? null
                                    : () => _resolveDeclinedTransfer(
                                        IouDeclinedTransferInputAction
                                            .voidValue,
                                      ),
                                child: Text(l10n.lbDeclinedTransferVoid),
                              ),
                              TextButton(
                                onPressed: _busy
                                    ? null
                                    : () => _resolveDeclinedTransfer(
                                        IouDeclinedTransferInputAction.keep,
                                      ),
                                child: Text(l10n.lbDeclinedTransferKeep),
                              ),
                            ],
                          )
                        : null,
                  )
                else
                  NoticeBanner(
                    tone: NoticeTone.warning,
                    message: warningLabel(l10n, w),
                  ),
              ],
              if (x.pendingConversion case final GroupConversionRef g)
                Padding(
                  padding: const EdgeInsets.only(top: Insets.sm),
                  child: NoticeBanner(
                    message: l10n.lbPendingConversion(g.groupName),
                  ),
                ),
              if (x.declineReason case final String r when r.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: Insets.sm),
                  child: NoticeBanner(message: l10n.lbDeclineReasonShown(r)),
                ),
              const SizedBox(height: Insets.md),
              _Actions(
                iou: x,
                busy: _busy,
                onSend: () =>
                    _guard(_controller.send, success: l10n.lbSentDone),
                onKeepPrivate: () => _guard(
                  _controller.keepPrivate,
                  success: l10n.lbKeptPrivateDone,
                ),
                onConfirm: () => _confirm(x),
                onDecline: _decline,
                onPropose: () => context.push(LendBorrowPaths.propose(x.id)),
                onRepay: () => context.push(LendBorrowPaths.repay(x.id)),
                onRemind: _remind,
                onForgive: () => context.push(LendBorrowPaths.forgive(x.id)),
                onLinkAccount: () => _linkAccount(x),
                onMute: (bool muted) => _guard(
                  () => _controller.setMuted(muted),
                  success: muted ? l10n.lbMutedDone : l10n.lbUnmutedDone,
                ),
              ),
              if (x.proposals.isNotEmpty) ...<Widget>[
                const SizedBox(height: Insets.md),
                _Proposals(iou: x, busy: _busy, onAnswer: _answerProposal),
              ],
              const SizedBox(height: Insets.md),
              IouCalculationCard(iou: x),
              const SizedBox(height: Insets.md),
              _Repayments(
                iou: x,
                busy: _busy,
                onAnswer: _answerRepayment,
                onLink: (IouRepaymentDto r) => _linkRepayment(x, r),
              ),
              if (x.forgiven.isNotEmpty) ...<Widget>[
                const SizedBox(height: Insets.md),
                _Forgiven(iou: x),
              ],
              const SizedBox(height: Insets.md),
              _Note(
                note: x.myNote,
                onEdit: _busy || x.readOnly ? null : () => _editNote(x),
              ),
              const SizedBox(height: Insets.md),
              SectionCard(
                title: l10n.lbTimelineTitle,
                children: <Widget>[
                  if (x.timeline.isEmpty)
                    Padding(
                      padding: const EdgeInsets.all(Insets.md),
                      child: Text(
                        l10n.lbTimelineEmpty,
                        style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                          color: Theme.of(context).colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                  for (final LendBorrowTimelineEntryDto e in x.timeline)
                    TimelineTile(entry: e),
                ],
              ),
              const SizedBox(height: Insets.md),
              Text(
                l10n.lbNeverMovesMoney,
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ],
          ),
        ),
      ),
    );
  }
}

enum _ConfirmChoice { only, withAccount, withTransaction }

class _Header extends ConsumerWidget {
  const _Header({required this.iou});

  final IouDetailDto iou;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final IouDetailDto x = iou;
    final bool lender = x.myRole == IouDetailDtoMyRole.lender;
    final (String status, StatusTone tone, IconData icon) = iouStatusLabel(
      l10n,
      x.status.json,
    );
    final String name = personName(l10n, x.person);
    final String? origin = originLabel(l10n, x.origin.json);
    final String? promise = x.promiseDate;
    final String? closed = x.closedOn;
    final String? tx = x.myTransactionId;
    return SectionCard(
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            Insets.sm,
            Insets.md,
            Insets.sm,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(
                roleLabel(l10n, lender: lender),
                style: theme.textTheme.titleMedium,
              ),
              MoneyText(
                x.remaining,
                label: l10n.lbRemaining,
                style: theme.textTheme.headlineMedium,
              ),
              const SizedBox(height: Insets.xs),
              Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                children: <Widget>[
                  StatusLabel(text: status, tone: tone, icon: icon),
                  if (x.overdue) const OverdueChip(),
                  StatusLabel(
                    text: visibilityLabel(
                      l10n,
                      shared: x.visibility == IouDetailDtoVisibility.shared,
                    ),
                    tone: StatusTone.neutral,
                    icon: x.visibility == IouDetailDtoVisibility.shared
                        ? Icons.people_outline
                        : Icons.lock_outline,
                  ),
                  if (x.readOnly)
                    StatusLabel(
                      text: l10n.lbReadOnly,
                      tone: StatusTone.neutral,
                      icon: Icons.visibility_outlined,
                    ),
                ],
              ),
              if (closed != null &&
                  x.status == IouDetailDtoStatus.settled) ...<Widget>[
                const SizedBox(height: Insets.xs),
                Text(
                  l10n.lbSettledOn(LocalDates.display(closed, locale: locale)),
                ),
              ],
              if (closed != null &&
                  x.status == IouDetailDtoStatus.forgiven) ...<Widget>[
                const SizedBox(height: Insets.xs),
                Text(
                  l10n.lbForgivenOn(LocalDates.display(closed, locale: locale)),
                ),
              ],
            ],
          ),
        ),
        DetailRow(
          label: l10n.lbPersonLabel,
          value: name,
          onTap: x.person.userId == null && x.person.name == null
              ? null
              : () => context.push(
                  x.person.userId != null
                      ? AppRoutes.lendBorrowPerson(userId: x.person.userId)
                      : AppRoutes.lendBorrowPerson(name: x.person.name),
                ),
        ),
        DetailRow(
          label: l10n.lbPrincipalLabel,
          value: formatMoney(context, ref, x.principal),
        ),
        DetailRow(
          label: l10n.lbGivenOnLabel,
          value: LocalDates.display(x.givenOn, locale: locale),
        ),
        DetailRow(
          label: l10n.lbPromiseDateLabel,
          value: promise == null
              ? l10n.notSetLabel
              : LocalDates.display(promise, locale: locale),
        ),
        DetailRow(
          label: l10n.lbRateLabel,
          value: x.interestRateBp == null
              ? l10n.lbNoInterest
              : l10n.lbRateYearly(ratePercent(x.interestRateBp!)),
        ),
        if (x.sharedTerms case final String terms when terms.isNotEmpty)
          DetailRow(label: l10n.lbSharedTermsLabel, value: terms),
        if (origin != null) DetailRow(label: l10n.lbOriginLabel, value: origin),
        if (tx != null)
          DetailRow(
            label: l10n.lbTransactionLabel,
            value: l10n.lbTransactionView,
            onTap: () => context.push(AppRoutes.transactionDetail(tx)),
          ),
      ],
    );
  }
}

class _Actions extends StatelessWidget {
  const _Actions({
    required this.iou,
    required this.busy,
    required this.onSend,
    required this.onKeepPrivate,
    required this.onConfirm,
    required this.onDecline,
    required this.onPropose,
    required this.onRepay,
    required this.onRemind,
    required this.onForgive,
    required this.onLinkAccount,
    required this.onMute,
  });

  final IouDetailDto iou;
  final bool busy;
  final VoidCallback onSend;
  final VoidCallback onKeepPrivate;
  final VoidCallback onConfirm;
  final VoidCallback onDecline;
  final VoidCallback onPropose;
  final VoidCallback onRepay;
  final VoidCallback onRemind;
  final VoidCallback onForgive;
  final VoidCallback onLinkAccount;
  final ValueChanged<bool> onMute;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final IouActions a = iou.actions;
    final bool lender = iou.myRole == IouDetailDtoMyRole.lender;
    final bool pendingForMe = a.confirm;
    VoidCallback? on(VoidCallback f) => busy ? null : f;
    final DateTime? next = iou.nextReminderAt;
    final List<Widget> buttons = <Widget>[
      if (a.confirm)
        FilledButton.icon(
          onPressed: on(onConfirm),
          icon: const Icon(Icons.check),
          label: Text(l10n.lbConfirm),
        ),
      if (a.decline)
        OutlinedButton.icon(
          onPressed: on(onDecline),
          icon: const Icon(Icons.close),
          label: Text(l10n.lbDecline),
        ),
      if (a.send)
        FilledButton.icon(
          onPressed: on(onSend),
          icon: const Icon(Icons.send_outlined),
          label: Text(l10n.lbSend),
        ),
      if (a.keepPrivate)
        OutlinedButton.icon(
          onPressed: on(onKeepPrivate),
          icon: const Icon(Icons.lock_outline),
          label: Text(l10n.lbKeepPrivate),
        ),
      if (a.recordRepayment)
        FilledButton.icon(
          onPressed: on(onRepay),
          icon: const Icon(Icons.payments_outlined),
          label: Text(l10n.lbRecordRepayment),
        ),
      if (a.proposeChange)
        OutlinedButton.icon(
          onPressed: on(onPropose),
          icon: const Icon(Icons.compare_arrows),
          label: Text(
            pendingForMe ? l10n.lbSuggestChange : l10n.lbProposeChange,
          ),
        ),
      if (a.sendReminder)
        OutlinedButton.icon(
          onPressed: on(onRemind),
          icon: const Icon(Icons.notifications_outlined),
          label: Text(l10n.lbSendReminder),
        ),
      if (a.forgive)
        OutlinedButton.icon(
          onPressed: on(onForgive),
          icon: const Icon(Icons.volunteer_activism_outlined),
          label: Text(l10n.lbForgive),
        ),
      if (a.linkAccount)
        OutlinedButton.icon(
          onPressed: on(onLinkAccount),
          icon: const Icon(Icons.account_balance_wallet_outlined),
          label: Text(l10n.lbLinkAccount),
        ),
    ];
    final List<Widget> notes = <Widget>[
      if (a.confirm) Text(l10n.lbConfirmHelp),
      if (lender && iou.remindersMuted) Text(l10n.lbTheyMuted),
      if (lender &&
          !a.sendReminder &&
          !iou.remindersMuted &&
          next != null &&
          next.isAfter(DateTime.now()))
        Text(l10n.lbNextReminderAt(formatDateTime(next, locale: locale))),
    ];
    if (buttons.isEmpty && notes.isEmpty && !a.muteReminders) {
      return const SizedBox.shrink();
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        for (final Widget n in notes)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: n,
          ),
        Wrap(spacing: Insets.sm, runSpacing: Insets.sm, children: buttons),
        if (a.muteReminders)
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.lbMuteLabel),
            subtitle: Text(l10n.lbMuteHelp),
            value: iou.remindersMuted,
            onChanged: busy ? null : onMute,
          ),
      ],
    );
  }
}

class _Proposals extends ConsumerWidget {
  const _Proposals({
    required this.iou,
    required this.busy,
    required this.onAnswer,
  });

  final IouDetailDto iou;
  final bool busy;
  final void Function(IouProposalDto p, String action) onAnswer;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return SectionCard(
      title: l10n.lbProposalsTitle,
      children: <Widget>[
        for (final IouProposalDto p in iou.proposals)
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.sm,
              Insets.md,
              Insets.sm,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Wrap(
                  spacing: Insets.sm,
                  runSpacing: Insets.xs,
                  children: <Widget>[
                    Text(
                      p.proposedByMe
                          ? l10n.lbProposalByYou
                          : l10n.lbProposalByThem(personName(l10n, iou.person)),
                      style: Theme.of(context).textTheme.titleSmall,
                    ),
                    StatusLabel(
                      text: _proposalStatus(l10n, p.status),
                      tone: p.status == IouProposalDtoStatus.pending
                          ? StatusTone.caution
                          : StatusTone.neutral,
                    ),
                  ],
                ),
                for (final String line in _changeLines(
                  context,
                  ref,
                  p.changes,
                  locale,
                ))
                  Text('• $line'),
                if (p.message case final String m when m.isNotEmpty)
                  Text(l10n.lbProposalMessage(m)),
                Text(
                  formatDateTime(p.createdAt, locale: locale),
                  style: Theme.of(context).textTheme.bodySmall,
                ),
                if (p.status == IouProposalDtoStatus.pending)
                  Padding(
                    padding: const EdgeInsets.only(top: Insets.sm),
                    child: Wrap(
                      spacing: Insets.sm,
                      runSpacing: Insets.sm,
                      children: p.proposedByMe
                          ? <Widget>[
                              OutlinedButton(
                                onPressed: busy || iou.readOnly
                                    ? null
                                    : () => onAnswer(p, 'withdraw'),
                                child: Text(l10n.lbWithdraw),
                              ),
                            ]
                          : <Widget>[
                              FilledButton(
                                onPressed: busy || iou.readOnly
                                    ? null
                                    : () => onAnswer(p, 'accept'),
                                child: Text(l10n.lbAccept),
                              ),
                              OutlinedButton(
                                onPressed: busy || iou.readOnly
                                    ? null
                                    : () => onAnswer(p, 'reject'),
                                child: Text(l10n.lbReject),
                              ),
                            ],
                    ),
                  ),
              ],
            ),
          ),
      ],
    );
  }

  static String _proposalStatus(
    AppLocalizations l10n,
    IouProposalDtoStatus s,
  ) => switch (s) {
    IouProposalDtoStatus.pending => l10n.lbProposalPending,
    IouProposalDtoStatus.accepted => l10n.lbProposalAccepted,
    IouProposalDtoStatus.rejected => l10n.lbProposalRejected,
    IouProposalDtoStatus.withdrawn => l10n.lbProposalWithdrawn,
    IouProposalDtoStatus.unrecognized => l10n.lbStatusUnknown,
  };

  static List<String> _changeLines(
    BuildContext context,
    WidgetRef ref,
    IouProposalChanges c,
    String locale,
  ) {
    final AppLocalizations l10n = context.l10n;
    return <String>[
      if (c.amount case final Money m)
        l10n.lbChangeAmount(formatMoney(context, ref, m)),
      if (c.givenOn case final String d)
        l10n.lbChangeGivenOn(LocalDates.display(d, locale: locale)),
      if (c.promiseDate case final String d)
        l10n.lbChangePromiseDate(LocalDates.display(d, locale: locale)),
      if (c.clearPromiseDate) l10n.lbChangeNoPromiseDate,
      if (c.interestRateBp case final int bp)
        l10n.lbChangeRate(ratePercent(bp)),
      if (c.clearInterest) l10n.lbChangeNoInterest,
      if (c.sharedTerms case final String t when t.isNotEmpty)
        l10n.lbChangeTerms(t),
      if (c.clearSharedTerms) l10n.lbChangeNoTerms,
    ];
  }
}

class _Repayments extends ConsumerWidget {
  const _Repayments({
    required this.iou,
    required this.busy,
    required this.onAnswer,
    required this.onLink,
  });

  final IouDetailDto iou;
  final bool busy;
  final void Function(IouRepaymentDto r, {required bool ok}) onAnswer;
  final ValueChanged<IouRepaymentDto> onLink;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final bool lender = iou.myRole == IouDetailDtoMyRole.lender;
    String money(Money m) => formatMoney(context, ref, m);
    return SectionCard(
      title: l10n.lbRepaymentsTitle,
      children: <Widget>[
        if (iou.repayments.isEmpty)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(
              l10n.lbRepaymentsEmpty,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        for (final IouRepaymentDto r in iou.repayments)
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.sm,
              Insets.md,
              Insets.sm,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Wrap(
                  spacing: Insets.sm,
                  runSpacing: Insets.xs,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: <Widget>[
                    MoneyText(
                      r.amount,
                      label: l10n.lbRepaymentLabel,
                      style: Theme.of(context).textTheme.titleMedium,
                    ),
                    _repaymentStatus(l10n, r.status),
                  ],
                ),
                Text(
                  <String>[
                    LocalDates.display(r.paidOn, locale: locale),
                    if (r.methodLabel case final String m when m.isNotEmpty) m,
                    if (r.recordedByMe) l10n.lbRecordedByYou,
                  ].join(' · '),
                ),
                if (r.originalAmount case final Money o)
                  Text(
                    l10n.lbPaidInOtherCurrency(
                      money(o),
                      r.fxRate ?? '',
                      o.currency,
                      iou.currency,
                    ),
                  ),
                if (r.toInterest case final Money ti)
                  Text(l10n.lbToInterest(money(ti))),
                if (r.toPrincipal case final Money tp)
                  Text(l10n.lbToPrincipal(money(tp))),
                if (r.remainingAfter case final Money ra)
                  Text(l10n.lbRemainingAfterValue(money(ra))),
                if (r.rejectReason case final String reason
                    when reason.isNotEmpty)
                  Text(l10n.lbRejectReasonShown(reason)),
                if (r.myTransactionVoided)
                  Padding(
                    padding: const EdgeInsets.only(top: Insets.xs),
                    child: NoticeBanner(
                      tone: NoticeTone.warning,
                      message: l10n.lbWarnLinkedVoided,
                    ),
                  ),
                if (r.myTransactionId case final String tx)
                  TextButton(
                    onPressed: () =>
                        context.push(AppRoutes.transactionDetail(tx)),
                    child: Text(l10n.lbTransactionView),
                  ),
                if (r.status == IouRepaymentDtoStatus.reported &&
                    lender &&
                    !r.recordedByMe &&
                    !iou.readOnly)
                  Wrap(
                    spacing: Insets.sm,
                    runSpacing: Insets.sm,
                    children: <Widget>[
                      FilledButton(
                        onPressed: busy ? null : () => onAnswer(r, ok: true),
                        child: Text(l10n.lbConfirm),
                      ),
                      OutlinedButton(
                        onPressed: busy ? null : () => onAnswer(r, ok: false),
                        child: Text(l10n.lbReject),
                      ),
                    ],
                  ),
                if (r.status == IouRepaymentDtoStatus.confirmed &&
                    r.myTransactionId == null &&
                    !iou.readOnly)
                  TextButton.icon(
                    onPressed: busy ? null : () => onLink(r),
                    icon: const Icon(Icons.account_balance_wallet_outlined),
                    label: Text(l10n.lbLinkAccount),
                  ),
              ],
            ),
          ),
      ],
    );
  }

  static Widget _repaymentStatus(
    AppLocalizations l10n,
    IouRepaymentDtoStatus s,
  ) => switch (s) {
    IouRepaymentDtoStatus.reported => StatusLabel(
      text: l10n.lbRepaymentReported,
      tone: StatusTone.caution,
      icon: Icons.hourglass_top,
    ),
    IouRepaymentDtoStatus.confirmed => StatusLabel(
      text: l10n.lbRepaymentConfirmed,
      tone: StatusTone.positive,
      icon: Icons.check,
    ),
    IouRepaymentDtoStatus.rejected => StatusLabel(
      text: l10n.lbRepaymentRejected,
      tone: StatusTone.neutral,
      icon: Icons.block,
    ),
    IouRepaymentDtoStatus.unrecognized => StatusLabel(
      text: l10n.lbStatusUnknown,
      tone: StatusTone.neutral,
    ),
  };
}

class _Forgiven extends ConsumerWidget {
  const _Forgiven({required this.iou});

  final IouDetailDto iou;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    String money(Money m) => formatMoney(context, ref, m);
    return SectionCard(
      title: l10n.lbForgivenTitle,
      children: <Widget>[
        for (final IouForgivenessDto f in iou.forgiven)
          ListTile(
            leading: const ExcludeSemantics(
              child: Icon(Icons.volunteer_activism_outlined),
            ),
            title: Text(
              f.whole
                  ? l10n.lbForgivenWhole(money(f.amount))
                  : l10n.lbForgivenPart(money(f.amount)),
            ),
            subtitle: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(LocalDates.display(f.forgivenOn, locale: locale)),
                if (f.countsAsGiftGiven) Text(l10n.lbRecordedAsGift),
                if (f.toInterest case final Money ti)
                  Text(l10n.lbToInterest(money(ti))),
                if (f.toPrincipal case final Money tp)
                  Text(l10n.lbToPrincipal(money(tp))),
              ],
            ),
          ),
      ],
    );
  }
}

class _Note extends StatelessWidget {
  const _Note({required this.note, required this.onEdit});

  final String? note;
  final VoidCallback? onEdit;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? text = note;
    return SectionCard(
      title: l10n.lbPrivateNoteLabel,
      trailing: TextButton(
        onPressed: onEdit,
        child: Text(
          text == null || text.isEmpty ? l10n.lbNoteAdd : l10n.lbNoteEdit,
        ),
      ),
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            0,
            Insets.md,
            Insets.sm,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(text == null || text.isEmpty ? l10n.lbNoteEmpty : text),
              const SizedBox(height: Insets.xs),
              Text(
                l10n.lbPrivateNoteHelp,
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ],
          ),
        ),
      ],
    );
  }
}

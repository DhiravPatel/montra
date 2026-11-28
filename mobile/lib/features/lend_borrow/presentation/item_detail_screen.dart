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
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/lend_borrow/application/lend_borrow_providers.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_display.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/lend_borrow_paths.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/lend_borrow_widgets.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/note_dialog.dart';

/// One thing lent or borrowed: the photo, the condition when lent (and
/// returned), the due-back date, whether the borrower confirmed having it,
/// the timeline and the private note. The buttons come from the server's
/// `actions`.
class ItemDetailScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const ItemDetailScreen({required this.itemId, super.key});

  /// The item loan.
  final String itemId;

  @override
  ConsumerState<ItemDetailScreen> createState() => _ItemDetailScreenState();
}

class _ItemDetailScreenState extends ConsumerState<ItemDetailScreen> {
  bool _busy = false;

  ItemLoanController get _controller =>
      ref.read(itemLoanDetailProvider(widget.itemId).notifier);

  Future<void> _refresh() async {
    ref.invalidate(itemLoanDetailProvider(widget.itemId));
    try {
      await ref.read(itemLoanDetailProvider(widget.itemId).future);
    } on Object {
      // Shown by the screen state.
    }
  }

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
      if (error.code == ErrorObjectCode.versionConflict ||
          error.code == ErrorObjectCode.conflict ||
          error.code == ErrorObjectCode.notFound) {
        ref.invalidate(itemLoanDetailProvider(widget.itemId));
      }
      if (mounted) {
        showSnack(
          context,
          error.code == ErrorObjectCode.versionConflict
              ? l10n.versionConflictReloaded
              : lendBorrowError(l10n, error),
        );
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _acknowledge(ItemLoanDto x, {required bool accept}) async {
    final AppLocalizations l10n = context.l10n;
    final words = acknowledgeWords(l10n, x);
    if (!accept) {
      final bool ok = await showConfirmDialog(
        context,
        title: words.declineTitle,
        body: words.declineBody,
        confirmLabel: words.decline,
        destructive: true,
      );
      if (!ok || !mounted) {
        return;
      }
    }
    await _guard(
      () => _controller.acknowledge(accept: accept),
      success: accept ? words.confirmedDone : words.declinedDone,
    );
  }

  Future<void> _answerProposal(ItemLoanProposalDto p, String action) async {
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

  Future<void> _giveAway() async {
    final AppLocalizations l10n = context.l10n;
    final String? note = await showTextDialog(
      context,
      title: l10n.lbGiveAwayTitle,
      body: '${l10n.lbGiveAwayBody} ${l10n.lbCloseNoteHelp}',
      label: l10n.optionalLabel(l10n.lbSharedNoteLabel),
      confirmLabel: l10n.lbGiveAway,
      maxLength: 500,
    );
    if (note != null && mounted) {
      await _guard(
        () => _controller.giveAway(note: note.isEmpty ? null : note),
        success: l10n.lbGivenAwayDone,
      );
    }
  }

  Future<void> _editNote(ItemLoanDto x) async {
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
    final AsyncValue<ItemLoanDto> item = ref.watch(
      itemLoanDetailProvider(widget.itemId),
    );
    final ItemLoanDto? loaded = item.value;
    return Scaffold(
      appBar: AppBar(
        title: Text(loaded?.itemName ?? l10n.lbItemTitle),
        bottom: _busy || (item.isLoading && item.hasValue)
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
        actions: <Widget>[
          if (loaded != null && loaded.actions.edit)
            IconButton(
              tooltip: l10n.lbItemEditTitle,
              icon: const Icon(Icons.edit_outlined),
              onPressed: _busy
                  ? null
                  : () => context.push(AppRoutes.editLendBorrowItem(loaded.id)),
            ),
        ],
      ),
      body: AsyncValueView<ItemLoanDto>(
        value: item,
        onRetry: () => ref.invalidate(itemLoanDetailProvider(widget.itemId)),
        data: (ItemLoanDto x) => RefreshIndicator(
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
              if (x.photoFileId case final String photo) ...<Widget>[
                ItemLoanPhoto(fileId: photo),
                const SizedBox(height: Insets.md),
              ],
              _ItemHeader(item: x),
              if (x.readOnly) ...<Widget>[
                const SizedBox(height: Insets.sm),
                NoticeBanner(
                  tone: NoticeTone.warning,
                  message: l10n.lbWarnReadOnly,
                ),
              ],
              if (x.person.deleted) ...<Widget>[
                const SizedBox(height: Insets.sm),
                NoticeBanner(
                  tone: NoticeTone.warning,
                  message: l10n.lbWarnCounterpartDeleted,
                ),
              ],
              const SizedBox(height: Insets.md),
              Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.sm,
                children: <Widget>[
                  if (x.actions.acknowledge) ...<Widget>[
                    FilledButton.icon(
                      onPressed: _busy
                          ? null
                          : () => _acknowledge(x, accept: true),
                      icon: const Icon(Icons.check),
                      label: Text(acknowledgeWords(l10n, x).confirm),
                    ),
                    OutlinedButton.icon(
                      onPressed: _busy
                          ? null
                          : () => _acknowledge(x, accept: false),
                      icon: const Icon(Icons.close),
                      label: Text(acknowledgeWords(l10n, x).decline),
                    ),
                  ],
                  if (x.actions.proposeChange)
                    OutlinedButton.icon(
                      onPressed: _busy
                          ? null
                          : () =>
                                context.push(LendBorrowPaths.proposeItem(x.id)),
                      icon: const Icon(Icons.compare_arrows),
                      label: Text(l10n.lbProposeChange),
                    ),
                  if (x.actions.markReturned)
                    FilledButton.icon(
                      onPressed: _busy
                          ? null
                          : () =>
                                context.push(LendBorrowPaths.returnItem(x.id)),
                      icon: const Icon(Icons.assignment_return_outlined),
                      label: Text(l10n.lbMarkReturned),
                    ),
                  if (x.actions.close)
                    OutlinedButton.icon(
                      onPressed: _busy
                          ? null
                          : () => context.push(LendBorrowPaths.closeItem(x.id)),
                      icon: const Icon(Icons.report_outlined),
                      label: Text(l10n.lbCloseItem),
                    ),
                  if (x.actions.giveAway)
                    OutlinedButton.icon(
                      onPressed: _busy ? null : _giveAway,
                      icon: const Icon(Icons.redeem_outlined),
                      label: Text(l10n.lbGiveAway),
                    ),
                ],
              ),
              if ((x.proposals ?? const <ItemLoanProposalDto>[])
                  .isNotEmpty) ...<Widget>[
                const SizedBox(height: Insets.md),
                _ItemProposals(item: x, busy: _busy, onAnswer: _answerProposal),
              ],
              const SizedBox(height: Insets.md),
              SectionCard(
                title: l10n.lbPrivateNoteLabel,
                trailing: TextButton(
                  onPressed: _busy || x.readOnly ? null : () => _editNote(x),
                  child: Text(
                    (x.myNote ?? '').isEmpty ? l10n.lbNoteAdd : l10n.lbNoteEdit,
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
                    child: Text(
                      (x.myNote ?? '').isEmpty ? l10n.lbNoteEmpty : x.myNote!,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: Insets.md),
              SectionCard(
                title: l10n.lbTimelineTitle,
                children: <Widget>[
                  if ((x.timeline ?? const <LendBorrowTimelineEntryDto>[])
                      .isEmpty)
                    Padding(
                      padding: const EdgeInsets.all(Insets.md),
                      child: Text(
                        l10n.lbTimelineEmpty,
                        style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                          color: Theme.of(context).colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                  for (final LendBorrowTimelineEntryDto e
                      in x.timeline ?? const <LendBorrowTimelineEntryDto>[])
                    TimelineTile(entry: e),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _ItemProposals extends StatelessWidget {
  const _ItemProposals({
    required this.item,
    required this.busy,
    required this.onAnswer,
  });

  final ItemLoanDto item;
  final bool busy;
  final void Function(ItemLoanProposalDto p, String action) onAnswer;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final bool disabled = busy || item.readOnly;
    return SectionCard(
      title: l10n.lbProposalsTitle,
      children: <Widget>[
        for (final ItemLoanProposalDto p
            in item.proposals ?? const <ItemLoanProposalDto>[])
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
                          : l10n.lbProposalByThem(
                              personName(l10n, item.person),
                            ),
                      style: Theme.of(context).textTheme.titleSmall,
                    ),
                    StatusLabel(
                      text: itemProposalStatusLabel(l10n, p.status),
                      tone: p.status == ItemLoanProposalDtoStatus.pending
                          ? StatusTone.caution
                          : StatusTone.neutral,
                    ),
                  ],
                ),
                for (final String line in itemChangeLines(
                  l10n,
                  p.changes,
                  locale,
                ))
                  Text('• $line'),
                if (p.changes.photoFileId case final String photo)
                  Padding(
                    padding: const EdgeInsets.only(top: Insets.xs),
                    child: ItemLoanPhoto(fileId: photo),
                  ),
                if (p.message case final String m when m.isNotEmpty)
                  Text(l10n.lbProposalMessage(m)),
                Text(
                  formatDateTime(p.createdAt, locale: locale),
                  style: Theme.of(context).textTheme.bodySmall,
                ),
                if (p.status == ItemLoanProposalDtoStatus.pending)
                  Padding(
                    padding: const EdgeInsets.only(top: Insets.sm),
                    child: Wrap(
                      spacing: Insets.sm,
                      runSpacing: Insets.sm,
                      children: p.proposedByMe
                          ? <Widget>[
                              OutlinedButton(
                                onPressed: disabled
                                    ? null
                                    : () => onAnswer(p, 'withdraw'),
                                child: Text(l10n.lbWithdraw),
                              ),
                            ]
                          : <Widget>[
                              FilledButton(
                                onPressed: disabled
                                    ? null
                                    : () => onAnswer(p, 'accept'),
                                child: Text(l10n.lbAccept),
                              ),
                              OutlinedButton(
                                onPressed: disabled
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
}

class _ItemHeader extends StatelessWidget {
  const _ItemHeader({required this.item});

  final ItemLoanDto item;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ItemLoanDto x = item;
    final String name = personName(l10n, x.person);
    final bool lender = x.myRole == ItemLoanDtoMyRole.lender;
    final (String status, StatusTone tone, IconData icon) = itemStatusLabel(
      l10n,
      x,
    );
    final String? ack = acknowledgementLabel(l10n, x);
    String date(String d) => LocalDates.display(d, locale: locale);
    return SectionCard(
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            Insets.sm,
            Insets.md,
            Insets.sm,
          ),
          child: Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            children: <Widget>[
              StatusLabel(text: status, tone: tone, icon: icon),
              if (x.overdue) const OverdueChip(),
              StatusLabel(
                text: visibilityLabel(
                  l10n,
                  shared: x.visibility == ItemLoanDtoVisibility.shared,
                ),
                tone: StatusTone.neutral,
                icon: x.visibility == ItemLoanDtoVisibility.shared
                    ? Icons.people_outline
                    : Icons.lock_outline,
              ),
              if (ack != null)
                StatusLabel(
                  text: ack,
                  tone:
                      x.acknowledgement == ItemLoanDtoAcknowledgement.confirmed
                      ? StatusTone.positive
                      : StatusTone.caution,
                ),
            ],
          ),
        ),
        DetailRow(
          label: lender ? l10n.lbLentToLabel : l10n.lbBorrowedFromLabel,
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
          label: lender ? l10n.lbLentOnLabel : l10n.lbBorrowedOnLabel,
          value: date(x.lentOn),
        ),
        DetailRow(
          label: l10n.lbDueBackLabel,
          value: x.dueBackOn == null ? l10n.notSetLabel : date(x.dueBackOn!),
        ),
        DetailRow(
          label: l10n.lbConditionLentLabel,
          value: <String>[
            conditionLabel(l10n, x.conditionLent.json),
            if (x.conditionLentNote case final String n when n.isNotEmpty) n,
          ].join(' · '),
        ),
        if (x.returnedOn case final String d)
          DetailRow(label: l10n.lbReturnedOnLabel, value: date(d)),
        if (x.conditionReturned case final ItemLoanDtoConditionReturned c)
          DetailRow(
            label: l10n.lbConditionReturnedLabel,
            value: <String>[
              conditionLabel(l10n, c.json),
              if (x.conditionReturnedNote case final String n when n.isNotEmpty)
                n,
            ].join(' · '),
          ),
        if (x.closeOutcome case final ItemLoanDtoCloseOutcome o)
          DetailRow(
            label: l10n.lbOutcomeLabel,
            value: closeOutcomeLabel(l10n, o.json),
          ),
        if (x.closeNote case final String n when n.isNotEmpty)
          DetailRow(label: l10n.lbCloseNoteLabel, value: n),
        if (x.compensationIouId case final String iou)
          DetailRow(
            label: l10n.lbCompensationLabel,
            value: l10n.lbCompensationView,
            onTap: () => context.push(AppRoutes.lendBorrowIou(iou)),
          ),
      ],
    );
  }
}

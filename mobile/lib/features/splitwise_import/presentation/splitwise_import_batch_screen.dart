import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/people/application/people_providers.dart';
import 'package:montra_mobile/features/splitwise_import/application/splitwise_import_providers.dart';
import 'package:montra_mobile/features/splitwise_import/domain/splitwise_import_codes.dart';
import 'package:montra_mobile/features/splitwise_import/domain/splitwise_import_display.dart';
import 'package:montra_mobile/features/splitwise_import/presentation/splitwise_load_error.dart';
import 'package:montra_mobile/features/splitwise_import/presentation/splitwise_preview.dart';

/// One import (`/groups/{id}/splitwise-import/{batchId}`).
///
/// A draft opened by an admin of an active group is a wizard: match each
/// Splitwise name to a member, enter rates for other currencies (only when
/// the file has some), then check the preview and confirm (disabled while
/// anything blocks it). Every change is saved on the server, which
/// recomputes the preview; a change made elsewhere reloads the import.
/// Anything else (an imported, undone or discarded import, or a draft seen
/// by a member) shows its status, figures and, for admins, "Undo" while it
/// can still be undone.
class SplitwiseImportBatchScreen extends ConsumerStatefulWidget {
  /// Creates the screen for import [batchId] of group [groupId].
  const SplitwiseImportBatchScreen({
    required this.groupId,
    required this.batchId,
    super.key,
  });

  /// The group.
  final String groupId;

  /// The import.
  final String batchId;

  @override
  ConsumerState<SplitwiseImportBatchScreen> createState() =>
      _SplitwiseImportBatchScreenState();
}

class _SplitwiseImportBatchScreenState
    extends ConsumerState<SplitwiseImportBatchScreen> {
  int _step = 0;
  bool _busy = false;

  /// Bumped after every refused change, so the fields show the server's
  /// values again instead of the refused choice.
  int _attempt = 0;

  SplitwiseBatchKey get _key =>
      (groupId: widget.groupId, batchId: widget.batchId);

  SplitwiseBatchController get _controller =>
      ref.read(splitwiseBatchProvider(_key).notifier);

  void _reload() {
    ref
      ..invalidate(splitwiseBatchProvider(_key))
      ..invalidate(groupDetailProvider(widget.groupId));
  }

  /// Runs [action]; a stale version reloads the import, other refusals
  /// are shown, and the import is read again either way (its status,
  /// preview or blockers may have changed). Returns whether it succeeded.
  Future<bool> _run(Future<void> Function() action, {String? done}) async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy = true);
    try {
      await action();
      if (mounted && done != null) {
        showSnack(context, done);
      }
      return true;
    } on ApiException catch (error) {
      if (!mounted) {
        return false;
      }
      _attempt++;
      ref.invalidate(splitwiseBatchProvider(_key));
      showSnack(
        context,
        error.code == ErrorObjectCode.versionConflict
            ? l10n.versionConflictReloaded
            : describeSplitwiseError(l10n, error),
      );
      return false;
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _confirm(SplitwiseBatchDto batch) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.swiConfirmTitle,
      body: l10n.swiConfirmBody,
      confirmLabel: l10n.swiConfirm,
    );
    if (!ok || !mounted) {
      return;
    }
    await _run(_controller.confirm);
  }

  Future<void> _discard() async {
    final AppLocalizations l10n = context.l10n;
    final GoRouter router = GoRouter.of(context);
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.swiDiscardTitle,
      body: l10n.swiDiscardBody,
      confirmLabel: l10n.swiDiscard,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    final bool discarded = await _run(
      _controller.discard,
      done: l10n.swiDiscardedSnack,
    );
    if (discarded && mounted) {
      if (router.canPop()) {
        router.pop();
      } else {
        router.go(AppRoutes.groupSplitwiseImport(widget.groupId));
      }
    }
  }

  Future<void> _undo(SplitwiseBatchDto batch) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.swiUndoTitle,
      body: l10n.swiUndoBody(batch.importedCount),
      confirmLabel: l10n.swiUndo,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    await _run(_controller.undo, done: l10n.swiUndoneSnack);
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<SplitwiseBatchDto> batch = ref.watch(
      splitwiseBatchProvider(_key),
    );
    final AsyncValue<GroupDetail> group = ref.watch(
      groupDetailProvider(widget.groupId),
    );
    final GroupDetail? g = group.value;
    final SplitwiseBatchDto? b = batch.value;
    final bool wizard =
        b != null &&
        g != null &&
        b.status == SplitwiseBatchDtoStatus.draft &&
        canImportSplitwise(g);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.swiTitle),
        actions: <Widget>[
          if (wizard)
            IconButton(
              tooltip: l10n.swiDiscard,
              icon: const Icon(Icons.delete_outline),
              onPressed: _busy ? null : _discard,
            ),
        ],
      ),
      body: group.hasError && g == null
          ? SplitwiseLoadError(
              error: group.error!,
              onRetry: _reload,
              groupId: widget.groupId,
            )
          : batch.hasError && !batch.isLoading
          ? SplitwiseLoadError(
              error: batch.error!,
              onRetry: _reload,
              groupId: widget.groupId,
              missing: SplitwiseMissing.batch,
            )
          : AsyncValueView<SplitwiseBatchDto>(
              value: batch,
              onRetry: _reload,
              data: (SplitwiseBatchDto b) {
                if (g == null) {
                  return const LoadingStateView();
                }
                return b.status == SplitwiseBatchDtoStatus.draft &&
                        canImportSplitwise(g)
                    ? _wizard(context, b, g)
                    : _result(context, b, g);
              },
            ),
    );
  }

  Map<String, String> _names(GroupDetail g) => <String, String>{
    for (final GroupMemberDto m in g.members) m.userId: m.displayName,
  };

  Widget _wizard(BuildContext context, SplitwiseBatchDto b, GroupDetail g) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final List<SplitwiseWizardStep> steps = splitwiseSteps(b);
    final int index = _step.clamp(0, steps.length - 1);
    final SplitwiseWizardStep step = steps[index];
    void go(int to) => setState(() => _step = to);
    final Widget back = OutlinedButton.icon(
      onPressed: _busy ? null : () => go(index - 1),
      icon: const Icon(Icons.arrow_back),
      label: Text(l10n.actionBack),
    );
    return ScrollableContent(
      // Each step starts at its top.
      key: ValueKey<SplitwiseWizardStep>(step),
      children: <Widget>[
        Semantics(
          header: true,
          child: Text(
            l10n.swiStepOf(
              index + 1,
              steps.length,
              splitwiseStepName(l10n, step),
            ),
            style: theme.textTheme.titleLarge,
          ),
        ),
        if (b.fileName case final String name) ...<Widget>[
          const SizedBox(height: Insets.xs),
          Text(name, style: theme.textTheme.bodySmall),
        ],
        const SizedBox(height: Insets.md),
        ...switch (step) {
          SplitwiseWizardStep.mapping => <Widget>[
            _MappingStep(
              batch: b,
              group: g,
              attempt: _attempt,
              busy: _busy,
              onMap: (String name, String? userId) =>
                  _run(() => _controller.mapMember(name, userId)),
            ),
            const SizedBox(height: Insets.lg),
            SubmitButton(
              label: l10n.actionNext,
              icon: Icons.arrow_forward,
              busy: _busy,
              onPressed: splitwiseAllMapped(b)
                  ? () async => go(index + 1)
                  : null,
            ),
          ],
          SplitwiseWizardStep.rates => <Widget>[
            _RatesStep(
              key: ValueKey<int>(b.version),
              batch: b,
              busy: _busy,
              onSave: (Map<String, String> changed) async {
                final bool saved =
                    changed.isEmpty ||
                    await _run(() => _controller.setRates(changed));
                if (saved && mounted) {
                  final SplitwiseBatchDto? now = ref
                      .read(splitwiseBatchProvider(_key))
                      .value;
                  if (now != null && splitwiseAllRates(now)) {
                    go(index + 1);
                  }
                }
              },
            ),
            const SizedBox(height: Insets.sm),
            back,
          ],
          SplitwiseWizardStep.preview => <Widget>[
            Text(l10n.swiPreviewIntro),
            const SizedBox(height: Insets.md),
            ..._duplicateAndBlockers(context, b),
            SplitwisePreviewView(preview: b.preview, names: _names(g)),
            const SizedBox(height: Insets.lg),
            SubmitButton(
              label: l10n.swiConfirm,
              icon: Icons.check,
              busy: _busy,
              // The dialog is not progress: [_busy] shows the request.
              onPressed: b.blockers.isEmpty
                  ? () async => unawaited(_confirm(b))
                  : null,
            ),
            const SizedBox(height: Insets.sm),
            back,
          ],
        },
        const SizedBox(height: Insets.sm),
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: TextButton.icon(
            onPressed: _busy ? null : _discard,
            icon: const Icon(Icons.delete_outline),
            label: Text(l10n.swiDiscard),
          ),
        ),
        const SizedBox(height: Insets.lg),
      ],
    );
  }

  List<Widget> _duplicateAndBlockers(
    BuildContext context,
    SplitwiseBatchDto b,
  ) {
    final AppLocalizations l10n = context.l10n;
    final String? duplicate = b.duplicateOf;
    return <Widget>[
      if (duplicate != null) ...<Widget>[
        NoticeBanner(
          tone: NoticeTone.warning,
          message: l10n.swiDuplicate,
          action: TextButton(
            onPressed: () => context.push(
              AppRoutes.groupSplitwiseImportBatch(widget.groupId, duplicate),
            ),
            child: Text(l10n.swiOpenDuplicate),
          ),
        ),
        const SizedBox(height: Insets.md),
      ],
      if (b.blockers.isNotEmpty) ...<Widget>[
        NoticeBanner(
          tone: NoticeTone.warning,
          title: l10n.swiBlockersTitle,
          message: <String>[
            for (final SplitwiseBatchDtoBlockersItem x in b.blockers)
              '• ${splitwiseBlocker(l10n, x)}',
          ].join('\n'),
        ),
        const SizedBox(height: Insets.md),
      ],
    ];
  }

  Widget _result(BuildContext context, SplitwiseBatchDto b, GroupDetail g) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final Map<String, String> names = _names(g);
    final (String status, StatusTone tone, IconData icon) =
        splitwiseStatusLabel(l10n, b.status.json);
    final bool admin = isSplitwiseAdmin(g);
    final DateTime? importedAt = b.importedAt;
    final DateTime? undoneAt = b.undoneAt;
    String day(DateTime d) =>
        LocalDates.displayDay(d.toLocal(), locale: locale);
    String who(String? id) => names[id] ?? l10n.groupActivitySomeone;
    return ScrollableContent(
      children: <Widget>[
        Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.xs,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: <Widget>[
            Text(
              b.fileName ?? l10n.swiUntitledFile,
              style: theme.textTheme.titleLarge,
            ),
            StatusLabel(text: status, tone: tone, icon: icon),
          ],
        ),
        const SizedBox(height: Insets.md),
        switch (b.status) {
          SplitwiseBatchDtoStatus.imported => NoticeBanner(
            tone: NoticeTone.success,
            title: l10n.swiImportedTitle,
            message: <String>[
              l10n.swiImportedBody(b.importedCount),
              if (importedAt != null) l10n.swiImportedOn(day(importedAt)),
              if (b.importedBy != null) l10n.swiImportedBy(who(b.importedBy)),
            ].join('\n'),
          ),
          SplitwiseBatchDtoStatus.undone => NoticeBanner(
            title: l10n.swiUndoneTitle,
            message: <String>[
              l10n.swiUndoneBody,
              if (undoneAt != null) l10n.swiUndoneOn(day(undoneAt)),
              if (b.undoneBy != null) l10n.swiImportedBy(who(b.undoneBy)),
            ].join('\n'),
          ),
          SplitwiseBatchDtoStatus.discarded => NoticeBanner(
            message: l10n.swiDiscardedBody,
          ),
          _ => NoticeBanner(
            message: g.status == GroupDetailStatus.archived
                ? l10n.swiArchivedNote
                : l10n.swiDraftReadOnly,
          ),
        },
        if (b.status == SplitwiseBatchDtoStatus.imported && admin) ...<Widget>[
          const SizedBox(height: Insets.md),
          if (b.canUndo)
            SubmitButton(
              label: l10n.swiUndo,
              icon: Icons.undo,
              kind: SubmitButtonKind.outlined,
              busy: _busy,
              onPressed: () async => unawaited(_undo(b)),
            )
          else if (b.undoBlocked case final SplitwiseBatchDtoUndoBlocked x)
            NoticeBanner(
              message: l10n.swiUndoBlocked(
                splitwiseUndoBlockedReason(l10n, x.json),
              ),
            ),
        ],
        if (b.status == SplitwiseBatchDtoStatus.imported) ...<Widget>[
          const SizedBox(height: Insets.sm),
          Align(
            alignment: AlignmentDirectional.centerStart,
            child: TextButton.icon(
              onPressed: () =>
                  context.push(AppRoutes.groupExpenses(widget.groupId)),
              icon: const Icon(Icons.receipt_long_outlined),
              label: Text(l10n.swiSeeExpenses),
            ),
          ),
        ],
        if (b.status == SplitwiseBatchDtoStatus.draft) ...<Widget>[
          const SizedBox(height: Insets.md),
          ..._duplicateAndBlockers(context, b),
        ],
        if (b.status != SplitwiseBatchDtoStatus.discarded) ...<Widget>[
          const SizedBox(height: Insets.md),
          SplitwisePreviewView(preview: b.preview, names: names),
        ],
        const SizedBox(height: Insets.md),
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: TextButton.icon(
            onPressed: () {
              final GoRouter router = GoRouter.of(context);
              if (router.canPop()) {
                router.pop();
              } else {
                router.go(AppRoutes.groupSplitwiseImport(widget.groupId));
              }
            },
            icon: const Icon(Icons.history),
            label: Text(l10n.swiHistory),
          ),
        ),
        const SizedBox(height: Insets.lg),
      ],
    );
  }
}

class _MappingStep extends StatelessWidget {
  const _MappingStep({
    required this.batch,
    required this.group,
    required this.attempt,
    required this.busy,
    required this.onMap,
  });

  final SplitwiseBatchDto batch;
  final GroupDetail group;
  final int attempt;
  final bool busy;
  final Future<void> Function(String name, String? userId) onMap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final GoRouter router = GoRouter.of(context);
    final List<GroupMemberDto> active = <GroupMemberDto>[
      for (final GroupMemberDto m in group.members)
        if (m.status == GroupMemberDtoStatus.active) m,
    ];
    final Map<String, String> names = <String, String>{
      for (final GroupMemberDto m in group.members) m.userId: m.displayName,
    };
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Text(l10n.swiMapIntro),
        const SizedBox(height: Insets.md),
        if (batch.unmapped.isNotEmpty) ...<Widget>[
          NoticeBanner(
            tone: NoticeTone.warning,
            title: l10n.swiUnmappedTitle,
            message: l10n.swiUnmappedBody(batch.unmapped.join(', ')),
            action: TextButton(
              onPressed: () => router.push(AppRoutes.groupSettings(group.id)),
              child: Text(l10n.swiInviteMembers),
            ),
          ),
          const SizedBox(height: Insets.md),
        ],
        for (final SplitwiseMemberMapDto m in batch.members) ...<Widget>[
          _MemberDropdown(
            key: ValueKey<String>('map-${m.name}-${batch.version}-$attempt'),
            member: m,
            options: <GroupMemberDto>[
              for (final GroupMemberDto a in active)
                if (a.userId == m.userId ||
                    !batch.members.any(
                      (SplitwiseMemberMapDto o) =>
                          o.name != m.name && o.userId == a.userId,
                    ))
                  a,
            ],
            currentName: names[m.userId],
            enabled: !busy,
            onChanged: (String? userId) => onMap(m.name, userId),
          ),
          const SizedBox(height: Insets.md),
        ],
      ],
    );
  }
}

class _MemberDropdown extends StatelessWidget {
  const _MemberDropdown({
    required this.member,
    required this.options,
    required this.currentName,
    required this.enabled,
    required this.onChanged,
    super.key,
  });

  final SplitwiseMemberMapDto member;
  final List<GroupMemberDto> options;
  final String? currentName;
  final bool enabled;
  final ValueChanged<String?> onChanged;

  static const String _none = '';

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? current = member.userId;
    final bool listed =
        current == null ||
        options.any((GroupMemberDto o) => o.userId == current);
    return DropdownButtonFormField<String>(
      initialValue: current ?? _none,
      isExpanded: true,
      decoration: InputDecoration(
        labelText: l10n.swiMapLabel(member.name),
        helperText: member.suggested && current != null
            ? l10n.swiSuggested
            : null,
        helperMaxLines: 2,
        prefixIcon: Icon(
          current == null ? Icons.person_off_outlined : Icons.person_outline,
        ),
      ),
      items: <DropdownMenuItem<String>>[
        DropdownMenuItem<String>(value: _none, child: Text(l10n.swiNotMapped)),
        if (!listed)
          DropdownMenuItem<String>(
            value: current,
            child: Text(currentName ?? current),
          ),
        for (final GroupMemberDto o in options)
          DropdownMenuItem<String>(value: o.userId, child: Text(o.displayName)),
      ],
      onChanged: enabled
          ? (String? value) {
              final String? next = value == null || value == _none
                  ? null
                  : value;
              if (next != current) {
                onChanged(next);
              }
            }
          : null,
    );
  }
}

class _RatesStep extends StatefulWidget {
  const _RatesStep({
    required this.batch,
    required this.busy,
    required this.onSave,
    super.key,
  });

  final SplitwiseBatchDto batch;
  final bool busy;

  /// Saves the rates that differ from the server's (may be empty) and
  /// moves on once every rate is set.
  final Future<void> Function(Map<String, String> changed) onSave;

  @override
  State<_RatesStep> createState() => _RatesStepState();
}

class _RatesStepState extends State<_RatesStep> {
  late final Map<String, TextEditingController> _controllers =
      <String, TextEditingController>{
        for (final SplitwiseRateDto r in widget.batch.rates)
          r.currency: TextEditingController(text: r.rate ?? ''),
      };
  final Map<String, String?> _errors = <String, String?>{};

  @override
  void dispose() {
    for (final TextEditingController c in _controllers.values) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _next() async {
    final AppLocalizations l10n = context.l10n;
    final Map<String, String> changed = <String, String>{};
    final Map<String, String?> errors = <String, String?>{};
    for (final SplitwiseRateDto r in widget.batch.rates) {
      final String text = _controllers[r.currency]!.text.trim();
      if (text.isEmpty) {
        errors[r.currency] = l10n.swiRateRequired;
      } else if (!isValidSplitwiseRate(text)) {
        errors[r.currency] = l10n.swiRateInvalid;
      } else if (text != (r.rate ?? '')) {
        changed[r.currency] = text;
      }
    }
    setState(() {
      _errors
        ..clear()
        ..addAll(errors);
    });
    if (errors.isNotEmpty) {
      return;
    }
    await widget.onSave(changed);
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String group = widget.batch.preview.groupCurrency;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Text(l10n.swiRatesIntro(group)),
        const SizedBox(height: Insets.md),
        for (final SplitwiseRateDto r in widget.batch.rates) ...<Widget>[
          TextField(
            controller: _controllers[r.currency],
            enabled: !widget.busy,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            inputFormatters: <TextInputFormatter>[
              FilteringTextInputFormatter.allow(RegExp(r'[0-9.]')),
            ],
            decoration: InputDecoration(
              labelText: l10n.swiRateLabel(r.currency, group),
              helperText: l10n.swiRateHelp,
              helperMaxLines: 2,
              errorText: _errors[r.currency],
            ),
          ),
          const SizedBox(height: Insets.md),
        ],
        SubmitButton(
          label: l10n.actionNext,
          icon: Icons.arrow_forward,
          busy: widget.busy,
          onPressed: _next,
        ),
      ],
    );
  }
}

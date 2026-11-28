import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/automation/application/automation_providers.dart';
import 'package:montra_mobile/features/automation/data/automation_api.dart';
import 'package:montra_mobile/features/automation/domain/automation_display.dart';
import 'package:montra_mobile/features/automation/presentation/automation_widgets.dart';

/// How often a working run (or its undo) is read again.
const Duration runPollInterval = Duration(seconds: 2);

/// An apply-to-past run: progress while it works (polled), Cancel, then
/// the summary and "Undo this run" with the undo's progress and result.
class AutomationRunScreen extends ConsumerStatefulWidget {
  /// Creates the screen for the run [runId].
  const AutomationRunScreen({required this.runId, super.key});

  /// The run.
  final String runId;

  @override
  ConsumerState<AutomationRunScreen> createState() =>
      _AutomationRunScreenState();
}

class _AutomationRunScreenState extends ConsumerState<AutomationRunScreen> {
  Timer? _poll;
  bool _busy = false;
  bool? _wasActive;

  @override
  void initState() {
    super.initState();
    ref.listenManual<AsyncValue<AutomationRunDto>>(
      automationRunProvider(widget.runId),
      (_, AsyncValue<AutomationRunDto> next) => _schedule(next.value),
      fireImmediately: true,
    );
  }

  @override
  void dispose() {
    _poll?.cancel();
    super.dispose();
  }

  void _schedule(AutomationRunDto? run) {
    if (run == null) {
      return;
    }
    final bool active = runIsActive(run);
    if (_wasActive == true && !active) {
      // Finished (or undone): lists and transactions changed.
      Future<void>.microtask(() {
        if (mounted) {
          ref
            ..invalidate(automationRunsProvider)
            ..invalidate(automationRulesProvider);
        }
      });
    }
    _wasActive = active;
    _poll?.cancel();
    _poll = active
        ? Timer(runPollInterval, () {
            if (mounted) {
              ref.invalidate(automationRunProvider(widget.runId));
            }
          })
        : null;
  }

  Future<void> _cancel(AutomationRunDto run) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.autoRunCancelTitle,
      body: l10n.autoRunCancelBody,
      confirmLabel: l10n.autoRunCancel,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    await _act(
      () => ref
          .read(automationApiProvider)
          .cancelRun(run.id, version: run.version),
    );
  }

  Future<void> _undo(AutomationRunDto run) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.autoRunUndoTitle,
      body: l10n.autoRunUndoBody(run.changed),
      confirmLabel: l10n.autoRunUndo,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    await _act(
      () =>
          ref.read(automationApiProvider).undoRun(run.id, version: run.version),
    );
  }

  Future<void> _act(Future<AutomationRunDto> Function() call) async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy = true);
    try {
      await call();
      if (!mounted) {
        return;
      }
      automationChanged(ref, transactions: true);
      ref.invalidate(automationRunProvider(widget.runId));
    } on Object catch (e) {
      if (!mounted) {
        return;
      }
      showSnack(context, automationError(l10n, e));
      ref.invalidate(automationRunProvider(widget.runId));
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<AutomationRunDto> value = ref.watch(
      automationRunProvider(widget.runId),
    );
    final AutomationRunDto? run = value.value;
    final Widget body;
    if (run != null) {
      body = RefreshIndicator(
        onRefresh: () async {
          ref.invalidate(automationRunProvider(widget.runId));
          try {
            await ref.read(automationRunProvider(widget.runId).future);
          } on Object {
            // Shown by the screen state.
          }
        },
        child: ListView(
          padding: const EdgeInsets.all(Insets.md),
          physics: const AlwaysScrollableScrollPhysics(),
          children: <Widget>[
            _RunBody(run: run, busy: _busy, onCancel: _cancel, onUndo: _undo),
          ],
        ),
      );
    } else if (value.hasError && !value.isLoading) {
      body = AutomationErrorState(
        error: value.error!,
        notFoundTitle: l10n.autoRunNotFound,
        onRetry: () => ref.invalidate(automationRunProvider(widget.runId)),
      );
    } else {
      body = LoadingStateView(label: l10n.autoLoadingRun);
    }
    return Scaffold(
      appBar: AppBar(title: Text(l10n.autoRunTitle)),
      body: body,
    );
  }
}

class _RunBody extends StatelessWidget {
  const _RunBody({
    required this.run,
    required this.busy,
    required this.onCancel,
    required this.onUndo,
  });

  final AutomationRunDto run;
  final bool busy;
  final ValueChanged<AutomationRunDto> onCancel;
  final ValueChanged<AutomationRunDto> onUndo;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ThemeData theme = Theme.of(context);
    final bool working = runIsWorking(run);
    final bool undoing =
        run.undoStatus == AutomationRunDtoUndoStatus.queued ||
        run.undoStatus == AutomationRunDtoUndoStatus.running;
    final bool reduceMotion = MediaQuery.disableAnimationsOf(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Semantics(
          header: true,
          child: Text(run.ruleName, style: theme.textTheme.titleLarge),
        ),
        const SizedBox(height: Insets.xs),
        Text(
          l10n.autoRunRange(
            LocalDates.displayRange(run.from, run.to, locale: locale),
          ),
        ),
        const SizedBox(height: Insets.sm),
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: StatusLabel(
            text: runStatusLabel(l10n, run.status),
            tone: runStatusTone(run.status),
          ),
        ),
        const SizedBox(height: Insets.md),
        if (working) ...<Widget>[
          _Progress(
            label: l10n.autoRunProgressLabel,
            value: runProgress(run),
            text: l10n.autoRunProgress(run.processed, run.total),
            reduceMotion: reduceMotion,
          ),
          const SizedBox(height: Insets.sm),
          Text(l10n.autoRunWorkingHint),
          const SizedBox(height: Insets.md),
          OutlinedButton.icon(
            style: OutlinedButton.styleFrom(minimumSize: const Size(48, 48)),
            onPressed: busy ? null : () => onCancel(run),
            icon: const Icon(Icons.stop_circle_outlined),
            label: Text(l10n.autoRunCancel),
          ),
        ],
        SectionCard(
          title: l10n.autoRunSummary,
          children: <Widget>[
            DetailRow(
              label: l10n.autoRunChecked,
              value: l10n.autoRunProgress(run.processed, run.total),
            ),
            DetailRow(label: l10n.autoRunMatched, value: '${run.matched}'),
            DetailRow(label: l10n.autoRunChanged, value: '${run.changed}'),
            DetailRow(
              label: l10n.autoRunStarted,
              value: formatDateTime(
                (run.startedAt ?? run.createdAt).toLocal(),
                locale: locale,
              ),
            ),
            if (run.finishedAt != null)
              DetailRow(
                label: l10n.autoRunFinished,
                value: formatDateTime(
                  run.finishedAt!.toLocal(),
                  locale: locale,
                ),
              ),
          ],
        ),
        const SizedBox(height: Insets.md),
        if (run.status == AutomationRunDtoStatus.failed)
          NoticeBanner(
            tone: NoticeTone.warning,
            message: l10n.autoRunFailedBody,
          ),
        if (run.status == AutomationRunDtoStatus.cancelled)
          NoticeBanner(
            message: l10n.autoRunCancelledBody(run.processed, run.total),
          ),
        if (undoing) ...<Widget>[
          const SizedBox(height: Insets.md),
          _Progress(
            label: l10n.autoUndoProgressLabel,
            value: run.changed <= 0
                ? null
                : ((run.undone + run.undoSkipped) / run.changed)
                      .clamp(0, 1)
                      .toDouble(),
            text: l10n.autoUndoProgress(
              run.undone + run.undoSkipped,
              run.changed,
            ),
            reduceMotion: reduceMotion,
          ),
        ],
        if (run.undoStatus == AutomationRunDtoUndoStatus.completed) ...<Widget>[
          const SizedBox(height: Insets.md),
          NoticeBanner(
            tone: NoticeTone.success,
            message: l10n.autoUndoDone(run.undone, run.undoSkipped),
          ),
        ],
        if (run.undoStatus == AutomationRunDtoUndoStatus.failed) ...<Widget>[
          const SizedBox(height: Insets.md),
          NoticeBanner(
            tone: NoticeTone.warning,
            message: l10n.autoUndoFailedBody,
          ),
        ],
        if (!working &&
            run.status == AutomationRunDtoStatus.completed &&
            run.changed == 0) ...<Widget>[
          const SizedBox(height: Insets.md),
          Text(
            l10n.autoRunNothingChanged,
            style: Theme.of(context).textTheme.bodyMedium?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ],
        if (runCanUndo(run)) ...<Widget>[
          const SizedBox(height: Insets.md),
          FilledButton.icon(
            style: FilledButton.styleFrom(minimumSize: const Size(48, 52)),
            onPressed: busy ? null : () => onUndo(run),
            icon: const Icon(Icons.undo),
            label: Text(l10n.autoRunUndo),
          ),
          const SizedBox(height: Insets.xs),
          Text(l10n.autoRunUndoHint, style: theme.textTheme.bodySmall),
        ],
        const SizedBox(height: Insets.md),
        TextButton(
          style: TextButton.styleFrom(minimumSize: const Size(48, 48)),
          onPressed: () => context.push(AppRoutes.automationRule(run.ruleId)),
          child: Text(l10n.autoOpenRule),
        ),
      ],
    );
  }
}

class _Progress extends StatelessWidget {
  const _Progress({
    required this.label,
    required this.value,
    required this.text,
    required this.reduceMotion,
  });

  final String label;
  final double? value;
  final String text;
  final bool reduceMotion;

  @override
  Widget build(BuildContext context) => Semantics(
    container: true,
    label: label,
    value: text,
    liveRegion: true,
    child: ExcludeSemantics(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          LinearProgressIndicator(
            // Without a total yet, reduced motion shows an empty bar
            // instead of an animation.
            value: value ?? (reduceMotion ? 0 : null),
            minHeight: 8,
          ),
          const SizedBox(height: Insets.xs),
          Text(text),
        ],
      ),
    ),
  );
}

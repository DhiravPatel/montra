import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/features/automation/application/automation_providers.dart';
import 'package:montra_mobile/features/automation/data/automation_api.dart';
import 'package:montra_mobile/features/automation/domain/automation_display.dart';

/// Reads the automation history of [transactionId] again (pull to
/// refresh on the transaction).
void refreshAutomationHistory(WidgetRef ref, String transactionId) =>
    ref.invalidate(automationHistoryProvider(transactionId));

/// The "Automation" section of a transaction: what each rule changed
/// ("Changed by rule {name}: category Food → Groceries"), its proposals and
/// notifications, what was undone or kept, with Undo per rule and Undo
/// all. Hidden while loading, when nothing acted on the transaction and
/// when it is not the user's (404).
class AutomationHistorySection extends ConsumerStatefulWidget {
  /// Creates the section for [transactionId].
  const AutomationHistorySection({required this.transactionId, super.key});

  /// The transaction.
  final String transactionId;

  @override
  ConsumerState<AutomationHistorySection> createState() =>
      _AutomationHistorySectionState();
}

class _AutomationHistorySectionState
    extends ConsumerState<AutomationHistorySection> {
  bool _busy = false;

  Future<void> _undo({String? applicationId, required String title}) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: title,
      body: l10n.autoHistoryUndoBody,
      confirmLabel: l10n.autoHistoryUndo,
    );
    if (!ok || !mounted) {
      return;
    }
    setState(() => _busy = true);
    try {
      final AutomationUndoResultDto result = await ref
          .read(automationApiProvider)
          .undoTransaction(widget.transactionId, applicationId: applicationId);
      if (!mounted) {
        return;
      }
      automationChanged(ref, transactions: true);
      showSnack(context, l10n.autoHistoryUndone(result.undone, result.skipped));
    } on Object catch (e) {
      if (!mounted) {
        return;
      }
      showSnack(context, automationError(l10n, e));
      ref.invalidate(automationHistoryProvider(widget.transactionId));
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<AutomationHistoryEntryDto>> value = ref.watch(
      automationHistoryProvider(widget.transactionId),
    );
    if (value.hasError && !value.isLoading) {
      final Object error = value.error!;
      if (isAutomationNotFound(error)) {
        return const SizedBox.shrink();
      }
      return Padding(
        padding: const EdgeInsets.only(bottom: Insets.md),
        child: SectionCard(
          title: l10n.autoHistoryTitle,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(automationError(l10n, error)),
            ),
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton(
                onPressed: () => ref.invalidate(
                  automationHistoryProvider(widget.transactionId),
                ),
                child: Text(l10n.actionRetry),
              ),
            ),
          ],
        ),
      );
    }
    final List<AutomationHistoryEntryDto>? entries = value.value;
    if (entries == null || entries.isEmpty) {
      return const SizedBox.shrink();
    }
    final bool anyUndoable = entries.any(
      (AutomationHistoryEntryDto e) => e.undoable,
    );
    return Padding(
      padding: const EdgeInsets.only(bottom: Insets.md),
      child: SectionCard(
        title: l10n.autoHistoryTitle,
        trailing: anyUndoable
            ? TextButton(
                style: TextButton.styleFrom(minimumSize: const Size(48, 48)),
                onPressed: _busy
                    ? null
                    : () => _undo(title: l10n.autoHistoryUndoAllTitle),
                child: Text(l10n.autoHistoryUndoAll),
              )
            : null,
        children: <Widget>[
          for (final AutomationHistoryEntryDto e in entries)
            _Entry(
              entry: e,
              busy: _busy,
              onUndo: () => _undo(
                applicationId: e.applicationId,
                title: l10n.autoHistoryUndoTitle(e.ruleName),
              ),
            ),
        ],
      ),
    );
  }
}

class _Entry extends StatelessWidget {
  const _Entry({required this.entry, required this.busy, required this.onUndo});

  final AutomationHistoryEntryDto entry;
  final bool busy;
  final VoidCallback onUndo;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ThemeData theme = Theme.of(context);
    final AutomationHistoryEntryDto e = entry;
    final List<String> lines = <String>[
      for (final AutomationHistoryChangeDto c in e.changes)
        <String>[
          historyChangeText(l10n, c),
          if (c.undoneAt != null) l10n.autoHistoryChangeUndone,
          if (c.undoSkippedReason
              case final AutomationHistoryChangeDtoUndoSkippedReason r)
            l10n.autoHistoryChangeKept(undoSkippedLabel(l10n, r)),
        ].join(' · '),
      for (final AutomationSuggestionRefDto p in e.proposals)
        l10n.autoHistoryProposal(
          p.groupName ?? l10n.autoGroupUnknown,
          suggestionStatusLabel(l10n, p.status.json),
        ),
      if (e.notified) l10n.autoHistoryNotified,
      if (e.stopped) l10n.autoHistoryStopped,
    ];
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.sm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          MergeSemantics(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                Text(
                  e.ruleDeleted
                      ? l10n.autoHistoryByDeletedRule(e.ruleName)
                      : l10n.autoHistoryByRule(e.ruleName),
                  style: theme.textTheme.titleSmall,
                ),
                Text(
                  l10n.autoHistoryWhen(
                    historyTriggerLabel(l10n, e.trigger),
                    formatDateTime(e.createdAt.toLocal(), locale: locale),
                  ),
                  style: theme.textTheme.bodySmall,
                ),
                for (final String line in lines) Text(line),
              ],
            ),
          ),
          if (e.undoable)
            Align(
              alignment: AlignmentDirectional.centerEnd,
              child: TextButton.icon(
                style: TextButton.styleFrom(minimumSize: const Size(48, 48)),
                onPressed: busy ? null : onUndo,
                icon: const Icon(Icons.undo),
                label: Text(l10n.autoHistoryUndo),
              ),
            ),
          const Divider(height: Insets.md),
        ],
      ),
    );
  }
}

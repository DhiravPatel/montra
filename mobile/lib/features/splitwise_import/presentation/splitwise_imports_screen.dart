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
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/people/application/people_providers.dart';
import 'package:montra_mobile/features/splitwise_import/application/splitwise_import_providers.dart';
import 'package:montra_mobile/features/splitwise_import/domain/splitwise_import_codes.dart';
import 'package:montra_mobile/features/splitwise_import/domain/splitwise_import_display.dart';
import 'package:montra_mobile/features/splitwise_import/presentation/splitwise_load_error.dart';

/// A group's Splitwise imports (`/groups/{id}/splitwise-import`): each
/// with its status, counts and dates, "Undo" while it can still be undone
/// (admins), and "New import" for admins of an active group. Members see
/// the history read-only.
class SplitwiseImportsScreen extends ConsumerWidget {
  /// Creates the screen for group [groupId].
  const SplitwiseImportsScreen({required this.groupId, super.key});

  /// The group.
  final String groupId;

  void _retry(WidgetRef ref) {
    ref
      ..invalidate(groupDetailProvider(groupId))
      ..invalidate(splitwiseImportsProvider(groupId));
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<GroupDetail> group = ref.watch(
      groupDetailProvider(groupId),
    );
    final AsyncValue<List<SplitwiseBatchSummaryDto>> imports = ref.watch(
      splitwiseImportsProvider(groupId),
    );
    final GroupDetail? g = group.value;
    final bool canImport = g != null && canImportSplitwise(g);
    void startNew() => context.push(AppRoutes.newGroupSplitwiseImport(groupId));
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.swiTitle),
        actions: <Widget>[
          if (canImport)
            IconButton(
              tooltip: l10n.swiNewImport,
              icon: const Icon(Icons.add),
              onPressed: startNew,
            ),
        ],
      ),
      body: group.hasError && g == null
          ? SplitwiseLoadError(
              error: group.error!,
              onRetry: () => _retry(ref),
              groupId: groupId,
            )
          : imports.hasError && !imports.isLoading
          ? SplitwiseLoadError(
              error: imports.error!,
              onRetry: () => _retry(ref),
              groupId: groupId,
            )
          : AsyncValueView<List<SplitwiseBatchSummaryDto>>(
              value: imports,
              onRetry: () => _retry(ref),
              data: (List<SplitwiseBatchSummaryDto> list) {
                if (g == null) {
                  return const LoadingStateView();
                }
                return RefreshIndicator(
                  onRefresh: () async {
                    _retry(ref);
                    try {
                      await ref.read(splitwiseImportsProvider(groupId).future);
                    } on Object {
                      // Shown by the screen state.
                    }
                  },
                  child: ListView(
                    physics: const AlwaysScrollableScrollPhysics(),
                    padding: const EdgeInsets.all(Insets.md),
                    children: <Widget>[
                      Text(l10n.swiHistoryIntro),
                      const SizedBox(height: Insets.md),
                      if (g.status == GroupDetailStatus.archived) ...<Widget>[
                        NoticeBanner(
                          tone: NoticeTone.warning,
                          message: l10n.swiArchivedNote,
                        ),
                        const SizedBox(height: Insets.md),
                      ] else if (!isSplitwiseAdmin(g)) ...<Widget>[
                        NoticeBanner(message: l10n.swiAdminsOnly),
                        const SizedBox(height: Insets.md),
                      ],
                      if (canImport) ...<Widget>[
                        Align(
                          alignment: AlignmentDirectional.centerStart,
                          child: FilledButton.icon(
                            onPressed: startNew,
                            icon: const Icon(Icons.upload_file_outlined),
                            label: Text(l10n.swiNewImport),
                          ),
                        ),
                        const SizedBox(height: Insets.md),
                      ],
                      if (list.isEmpty)
                        MessageStateView(
                          icon: Icons.move_down_outlined,
                          title: l10n.swiHistoryEmpty,
                          body: canImport ? l10n.swiHistoryEmptyAdmin : null,
                        )
                      else
                        for (final SplitwiseBatchSummaryDto b in list)
                          SplitwiseBatchCard(
                            groupId: groupId,
                            batch: b,
                            group: g,
                          ),
                    ],
                  ),
                );
              },
            ),
    );
  }
}

/// One import in the history.
class SplitwiseBatchCard extends ConsumerWidget {
  /// Creates the card.
  const SplitwiseBatchCard({
    required this.groupId,
    required this.batch,
    required this.group,
    super.key,
  });

  /// The group.
  final String groupId;

  /// The import.
  final SplitwiseBatchSummaryDto batch;

  /// The group (member names and the user's role).
  final GroupDetail group;

  Future<void> _undo(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.swiUndoTitle,
      body: l10n.swiUndoBody(batch.importedCount),
      confirmLabel: l10n.swiUndo,
      destructive: true,
    );
    if (!ok || !context.mounted) {
      return;
    }
    try {
      await undoSplitwiseImport(ref, groupId, batch);
      if (context.mounted) {
        showSnack(context, l10n.swiUndoneSnack);
      }
    } on ApiException catch (error) {
      if (!context.mounted) {
        return;
      }
      // The import may have changed meanwhile: read the history again.
      ref.invalidate(splitwiseImportsProvider(groupId));
      showSnack(
        context,
        error.code == ErrorObjectCode.versionConflict
            ? l10n.versionConflictReloaded
            : describeSplitwiseError(l10n, error),
      );
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final (String status, StatusTone tone, IconData icon) =
        splitwiseStatusLabel(l10n, batch.status.json);
    final Map<String, String> names = <String, String>{
      for (final GroupMemberDto m in group.members) m.userId: m.displayName,
    };
    final String by = names[batch.createdBy] ?? l10n.groupActivitySomeone;
    final bool admin = isSplitwiseAdmin(group);
    final bool draft = batch.status == SplitwiseBatchSummaryDtoStatus.draft;
    final String? blocked =
        batch.status == SplitwiseBatchSummaryDtoStatus.imported &&
            !batch.canUndo &&
            batch.undoBlocked != null
        ? l10n.swiUndoBlocked(
            splitwiseUndoBlockedReason(l10n, batch.undoBlocked!.json),
          )
        : null;
    final DateTime? importedAt = batch.importedAt;
    final DateTime? undoneAt = batch.undoneAt;
    final String location = AppRoutes.groupSplitwiseImportBatch(
      groupId,
      batch.id,
    );
    return Card(
      margin: const EdgeInsets.symmetric(vertical: Insets.xs),
      child: Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.xs,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: <Widget>[
                Text(
                  batch.fileName ?? l10n.swiUntitledFile,
                  style: theme.textTheme.titleMedium,
                ),
                StatusLabel(text: status, tone: tone, icon: icon),
              ],
            ),
            const SizedBox(height: Insets.xs),
            Text(l10n.swiCounts(batch.expenses, batch.payments, batch.skipped)),
            if (batch.importedCount > 0 &&
                batch.status != SplitwiseBatchSummaryDtoStatus.draft)
              Text(l10n.swiImportedCount(batch.importedCount)),
            Text(
              l10n.swiStartedOn(
                LocalDates.displayDay(
                  batch.createdAt.toLocal(),
                  locale: locale,
                ),
                by,
              ),
            ),
            if (importedAt != null)
              Text(
                l10n.swiImportedOn(
                  LocalDates.displayDay(importedAt.toLocal(), locale: locale),
                ),
              ),
            if (undoneAt != null)
              Text(
                l10n.swiUndoneOn(
                  LocalDates.displayDay(undoneAt.toLocal(), locale: locale),
                ),
              ),
            if (blocked != null && admin) ...<Widget>[
              const SizedBox(height: Insets.xs),
              Text(blocked, style: theme.textTheme.bodySmall),
            ],
            const SizedBox(height: Insets.sm),
            Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.xs,
              children: <Widget>[
                if (draft && admin)
                  FilledButton.tonal(
                    onPressed: () => context.push(location),
                    child: Text(l10n.swiContinueDraft),
                  )
                else
                  OutlinedButton(
                    onPressed: () => context.push(location),
                    child: Text(l10n.swiOpenImport),
                  ),
                if (batch.canUndo && admin)
                  OutlinedButton.icon(
                    onPressed: () => _undo(context, ref),
                    icon: const Icon(Icons.undo),
                    label: Text(l10n.swiUndo),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

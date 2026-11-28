import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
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

enum _RuleAction { edit, duplicate, apply, moveUp, moveDown, delete }

/// The rules list: every rule in the order it runs, with its switch,
/// stats and actions; reorder by dragging or with Move up / Move down;
/// the cap; the proposals inbox and the latest apply-to-past runs.
class AutomationRulesScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const AutomationRulesScreen({super.key});

  @override
  ConsumerState<AutomationRulesScreen> createState() =>
      _AutomationRulesScreenState();
}

class _AutomationRulesScreenState extends ConsumerState<AutomationRulesScreen> {
  /// The order shown while a reorder is being saved.
  List<AutomationRuleDto>? _pendingOrder;
  final Set<String> _busy = <String>{};
  final Map<String, String> _duplicateKeys = <String, String>{};

  void _refresh() {
    ref
      ..invalidate(automationRulesProvider)
      ..invalidate(automationRunsProvider)
      ..invalidate(automationSuggestionsProvider);
  }

  Future<void> _reorder(List<AutomationRuleDto> rules, int from, int to) async {
    if (_pendingOrder != null ||
        from == to ||
        from < 0 ||
        to < 0 ||
        from >= rules.length) {
      return;
    }
    final AppLocalizations l10n = context.l10n;
    final List<AutomationRuleDto> next = <AutomationRuleDto>[...rules];
    final AutomationRuleDto moved = next.removeAt(from);
    next.insert(to.clamp(0, next.length), moved);
    setState(() => _pendingOrder = next);
    // Screen readers hear the move at once (drag, menu or the list's
    // Move up / Move down accessibility actions); a failure is read too.
    unawaited(
      SemanticsService.sendAnnouncement(
        View.of(context),
        l10n.autoReordered(moved.name, to + 1),
        Directionality.of(context),
      ),
    );
    try {
      await ref.read(automationApiProvider).reorder(<String>[
        for (final AutomationRuleDto r in next) r.id,
      ]);
      if (!mounted) {
        return;
      }
      automationChanged(ref);
    } on Object catch (e) {
      if (!mounted) {
        return;
      }
      showSnack(
        context,
        automationErrorCode(e) == 'rules_changed'
            ? l10n.autoErrRulesChanged
            : automationError(l10n, e),
      );
      ref.invalidate(automationRulesProvider);
    } finally {
      if (mounted) {
        setState(() => _pendingOrder = null);
      }
    }
  }

  Future<void> _toggle(AutomationRuleDto rule, bool enabled) async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy.add(rule.id));
    try {
      await ref
          .read(automationApiProvider)
          .update(
            rule.id,
            AutomationRulePatch(version: rule.version, enabled: enabled),
          );
      if (!mounted) {
        return;
      }
      automationChanged(ref);
      showSnack(
        context,
        enabled
            ? l10n.autoRuleEnabled(rule.name)
            : l10n.autoRuleDisabled(rule.name),
      );
    } on Object catch (e) {
      if (!mounted) {
        return;
      }
      showSnack(context, automationError(l10n, e));
      ref.invalidate(automationRulesProvider);
    } finally {
      if (mounted) {
        setState(() => _busy.remove(rule.id));
      }
    }
  }

  Future<void> _duplicate(AutomationRuleDto rule) async {
    final AppLocalizations l10n = context.l10n;
    final String key = _duplicateKeys.putIfAbsent(
      rule.id,
      Idempotency.generateKey,
    );
    setState(() => _busy.add(rule.id));
    try {
      final AutomationRuleDto copy = await ref
          .read(automationApiProvider)
          .duplicate(rule.id, key: key);
      _duplicateKeys.remove(rule.id);
      if (!mounted) {
        return;
      }
      automationChanged(ref);
      showSnack(context, l10n.autoDuplicated(copy.name));
    } on Object catch (e) {
      if (mounted) {
        showSnack(context, automationError(l10n, e));
      }
    } finally {
      if (mounted) {
        setState(() => _busy.remove(rule.id));
      }
    }
  }

  Future<void> _delete(AutomationRuleDto rule) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.autoDeleteTitle(rule.name),
      body: l10n.autoDeleteBody,
      confirmLabel: l10n.actionDelete,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    setState(() => _busy.add(rule.id));
    try {
      await ref
          .read(automationApiProvider)
          .delete(rule.id, version: rule.version);
      if (!mounted) {
        return;
      }
      automationChanged(ref);
      showSnack(context, l10n.autoDeleted(rule.name));
    } on Object catch (e) {
      if (!mounted) {
        return;
      }
      showSnack(context, automationError(l10n, e));
      if (isVersionConflict(e)) {
        ref.invalidate(automationRulesProvider);
      }
    } finally {
      if (mounted) {
        setState(() => _busy.remove(rule.id));
      }
    }
  }

  void _onAction(_RuleAction action, List<AutomationRuleDto> rules, int index) {
    final AutomationRuleDto rule = rules[index];
    switch (action) {
      case _RuleAction.edit:
        context.push(AppRoutes.automationRule(rule.id));
      case _RuleAction.duplicate:
        _duplicate(rule);
      case _RuleAction.apply:
        context.push(AppRoutes.automationApply(rule.id));
      case _RuleAction.moveUp:
        _reorder(rules, index, index - 1);
      case _RuleAction.moveDown:
        _reorder(rules, index, index + 1);
      case _RuleAction.delete:
        _delete(rule);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<AutomationRulesDto> value = ref.watch(
      automationRulesProvider,
    );
    final AutomationRulesDto? data = value.value;
    final bool atCap = data != null && data.rules.length >= data.maxRules;
    final Widget body;
    if (data != null) {
      final List<AutomationRuleDto> rules = _pendingOrder ?? data.rules;
      body = RefreshIndicator(
        onRefresh: () async {
          _refresh();
          try {
            await ref.read(automationRulesProvider.future);
          } on Object {
            // Shown by the screen state.
          }
        },
        child: ListView(
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            Insets.md,
            Insets.md,
            96,
          ),
          physics: const AlwaysScrollableScrollPhysics(),
          children: <Widget>[
            Text(l10n.autoIntro),
            const SizedBox(height: Insets.md),
            const _SuggestionsEntry(),
            const SizedBox(height: Insets.md),
            Text(
              l10n.autoRuleCount(rules.length, data.maxRules),
              style: Theme.of(context).textTheme.bodySmall,
            ),
            if (atCap) ...<Widget>[
              const SizedBox(height: Insets.sm),
              NoticeBanner(
                tone: NoticeTone.warning,
                message: l10n.autoErrRuleLimit('${data.maxRules}'),
              ),
            ],
            const SizedBox(height: Insets.sm),
            if (rules.isEmpty)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: Insets.lg),
                child: MessageStateView(
                  icon: Icons.auto_fix_high_outlined,
                  title: l10n.autoEmptyTitle,
                  body: l10n.autoEmptyBody,
                  action: FilledButton.icon(
                    onPressed: () => context.push(AppRoutes.newAutomationRule),
                    icon: const Icon(Icons.add),
                    label: Text(l10n.autoNewRule),
                  ),
                ),
              )
            else ...<Widget>[
              Text(
                l10n.autoOrderHint,
                style: Theme.of(context).textTheme.bodySmall,
              ),
              const SizedBox(height: Insets.sm),
              ReorderableListView.builder(
                shrinkWrap: true,
                physics: const NeverScrollableScrollPhysics(),
                buildDefaultDragHandles: false,
                itemCount: rules.length,
                onReorderItem: (int from, int to) => _reorder(rules, from, to),
                itemBuilder: (BuildContext context, int i) => _RuleCard(
                  key: ValueKey<String>(rules[i].id),
                  rule: rules[i],
                  index: i,
                  count: rules.length,
                  busy: _busy.contains(rules[i].id) || _pendingOrder != null,
                  onToggle: (bool v) => _toggle(rules[i], v),
                  onAction: (_RuleAction a) => _onAction(a, rules, i),
                ),
              ),
            ],
            const SizedBox(height: Insets.md),
            const _RecentRuns(),
          ],
        ),
      );
    } else if (value.hasError && !value.isLoading) {
      body = AutomationErrorState(
        error: value.error!,
        onRetry: () => ref.invalidate(automationRulesProvider),
      );
    } else {
      body = LoadingStateView(label: l10n.autoLoading);
    }
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.autoTitle),
        bottom: value.isLoading && value.hasValue
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
      ),
      floatingActionButton: data == null
          ? null
          : FloatingActionButton.extended(
              heroTag: null,
              onPressed: atCap
                  ? () => showSnack(
                      context,
                      l10n.autoErrRuleLimit('${data.maxRules}'),
                    )
                  : () => context.push(AppRoutes.newAutomationRule),
              icon: const Icon(Icons.add),
              label: Text(l10n.autoNewRule),
            ),
      body: body,
    );
  }
}

class _RuleCard extends StatelessWidget {
  const _RuleCard({
    required this.rule,
    required this.index,
    required this.count,
    required this.busy,
    required this.onToggle,
    required this.onAction,
    super.key,
  });

  final AutomationRuleDto rule;
  final int index;
  final int count;
  final bool busy;
  final ValueChanged<bool> onToggle;
  final ValueChanged<_RuleAction> onAction;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ThemeData theme = Theme.of(context);
    final DateTime? last = rule.stats.lastMatchedAt;
    final String stats = <String>[
      l10n.autoStatsMatches(rule.stats.matches30d),
      if (last == null)
        l10n.autoStatsNeverMatched
      else
        l10n.autoStatsLastMatched(
          formatDateTime(last.toLocal(), locale: locale),
        ),
    ].join(' · ');
    final bool canUp = index > 0;
    final bool canDown = index < count - 1;
    return Padding(
      padding: const EdgeInsets.only(bottom: Insets.sm),
      // ReorderableListView adds Move up / Move down (and to the start or
      // end) as accessibility actions; the menu offers them as buttons.
      child: Card(
        margin: EdgeInsets.zero,
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: Insets.xs),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              ReorderableDragStartListener(
                index: index,
                enabled: !busy,
                child: Tooltip(
                  message: l10n.autoDragHandle,
                  excludeFromSemantics: true,
                  child: const SizedBox(
                    width: 48,
                    height: 48,
                    child: ExcludeSemantics(child: Icon(Icons.drag_indicator)),
                  ),
                ),
              ),
              Expanded(
                child: InkWell(
                  onTap: busy ? null : () => onAction(_RuleAction.edit),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(vertical: Insets.sm),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        Text(
                          l10n.autoRulePosition(index + 1, rule.name),
                          style: theme.textTheme.titleMedium,
                        ),
                        const SizedBox(height: Insets.xs),
                        Text(
                          ruleSummary(l10n, rule),
                          style: theme.textTheme.bodySmall,
                        ),
                        Text(stats, style: theme.textTheme.bodySmall),
                        if (!rule.enabled) ...<Widget>[
                          const SizedBox(height: Insets.xs),
                          StatusLabel(
                            text: l10n.autoRuleOff,
                            icon: Icons.pause_circle_outline,
                          ),
                        ],
                      ],
                    ),
                  ),
                ),
              ),
              Semantics(
                label: l10n.autoEnableRule(rule.name),
                child: Switch(
                  value: rule.enabled,
                  onChanged: busy ? null : onToggle,
                ),
              ),
              PopupMenuButton<_RuleAction>(
                tooltip: l10n.autoRuleActions(rule.name),
                enabled: !busy,
                onSelected: onAction,
                itemBuilder: (BuildContext context) =>
                    <PopupMenuEntry<_RuleAction>>[
                      PopupMenuItem<_RuleAction>(
                        value: _RuleAction.edit,
                        child: Text(l10n.actionEdit),
                      ),
                      PopupMenuItem<_RuleAction>(
                        value: _RuleAction.duplicate,
                        child: Text(l10n.autoDuplicate),
                      ),
                      PopupMenuItem<_RuleAction>(
                        value: _RuleAction.apply,
                        child: Text(l10n.autoApplyToPast),
                      ),
                      if (canUp)
                        PopupMenuItem<_RuleAction>(
                          value: _RuleAction.moveUp,
                          child: Text(l10n.autoMoveUp),
                        ),
                      if (canDown)
                        PopupMenuItem<_RuleAction>(
                          value: _RuleAction.moveDown,
                          child: Text(l10n.autoMoveDown),
                        ),
                      PopupMenuItem<_RuleAction>(
                        value: _RuleAction.delete,
                        child: Text(l10n.actionDelete),
                      ),
                    ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _SuggestionsEntry extends ConsumerWidget {
  const _SuggestionsEntry();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final int? pending = ref.watch(automationSuggestionsProvider).value?.length;
    return Card(
      margin: EdgeInsets.zero,
      child: ListTile(
        minTileHeight: 56,
        leading: const ExcludeSemantics(
          child: CircleAvatar(child: Icon(Icons.inbox_outlined, size: 20)),
        ),
        title: Text(l10n.autoSuggestionsTitle),
        subtitle: Text(
          pending == null
              ? l10n.autoSuggestionsEntryHint
              : l10n.autoSuggestionsPendingCount(pending),
        ),
        trailing: const Icon(Icons.chevron_right),
        onTap: () => context.push(AppRoutes.automationSuggestions),
      ),
    );
  }
}

class _RecentRuns extends ConsumerWidget {
  const _RecentRuns();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final AsyncValue<List<AutomationRunDto>> runs = ref.watch(
      automationRunsProvider,
    );
    return SectionCard(
      title: l10n.autoRecentRuns,
      children: <Widget>[
        if (runs.hasError && !runs.isLoading)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(automationError(l10n, runs.error!)),
                TextButton(
                  onPressed: () => ref.invalidate(automationRunsProvider),
                  child: Text(l10n.actionRetry),
                ),
              ],
            ),
          )
        else if (runs.value case final List<AutomationRunDto> list)
          if (list.isEmpty)
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Text(
                l10n.autoRunsEmpty,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            )
          else
            for (final AutomationRunDto r in list.take(10))
              ListTile(
                minTileHeight: 56,
                title: Text(r.ruleName),
                subtitle: Text(
                  <String>[
                    LocalDates.displayRange(r.from, r.to, locale: locale),
                    l10n.autoRunChangedCount(r.changed),
                    formatDateTime(r.createdAt.toLocal(), locale: locale),
                  ].join(' · '),
                ),
                trailing: StatusLabel(
                  text: runStatusLabel(l10n, r.status),
                  tone: runStatusTone(r.status),
                ),
                onTap: () => context.push(AppRoutes.automationRun(r.id)),
              )
        else
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Semantics(
              label: l10n.loadingLabel,
              // Reduced motion: a still bar instead of the moving one.
              child: LinearProgressIndicator(
                value: MediaQuery.disableAnimationsOf(context) ? 0 : null,
              ),
            ),
          ),
      ],
    );
  }
}

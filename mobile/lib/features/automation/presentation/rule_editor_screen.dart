import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/automation/application/automation_providers.dart';
import 'package:montra_mobile/features/automation/data/automation_api.dart';
import 'package:montra_mobile/features/automation/domain/automation_display.dart';
import 'package:montra_mobile/features/automation/domain/automation_rule_draft.dart';
import 'package:montra_mobile/features/automation/presentation/automation_widgets.dart';
import 'package:montra_mobile/features/automation/presentation/rule_builders.dart';

/// How long the editor waits after the last change before it previews the
/// draft.
const Duration previewDebounce = Duration(milliseconds: 600);

/// Creates a rule ([ruleId] null) or edits one: name, on/off, ALL/ANY,
/// the condition and action builders, sources, "also run when I edit a
/// transaction", "change values I set by hand", and a live preview of the
/// last 90 days.
class RuleEditorScreen extends ConsumerWidget {
  /// Creates the editor.
  const RuleEditorScreen({this.ruleId, super.key});

  /// The rule to edit, or null for a new rule.
  final String? ruleId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String? id = ruleId;
    if (id == null) {
      return const _RuleForm(rule: null);
    }
    final AsyncValue<AutomationRuleDto> rule = ref.watch(
      automationRuleProvider(id),
    );
    if (rule.value case final AutomationRuleDto r) {
      return _RuleForm(key: ValueKey<String>('${r.id}-${r.version}'), rule: r);
    }
    return Scaffold(
      appBar: AppBar(title: Text(l10n.autoEditRule)),
      body: rule.hasError && !rule.isLoading
          ? AutomationErrorState(
              error: rule.error!,
              notFoundTitle: l10n.autoRuleNotFound,
              onRetry: () => ref.invalidate(automationRuleProvider(id)),
            )
          : LoadingStateView(label: l10n.autoLoadingRule),
    );
  }
}

class _RuleForm extends ConsumerStatefulWidget {
  const _RuleForm({required this.rule, super.key});

  final AutomationRuleDto? rule;

  @override
  ConsumerState<_RuleForm> createState() => _RuleFormState();
}

class _RuleFormState extends ConsumerState<_RuleForm> {
  late RuleDraft _draft;
  late final TextEditingController _name;
  final IdempotentSubmission _submission = IdempotentSubmission();
  // Stable keys of the builder rows (rows move and are removed).
  final List<int> _conditionKeys = <int>[];
  final List<int> _actionKeys = <int>[];
  int _nextKey = 0;
  bool _saving = false;
  Map<String, String> _errors = const <String, String>{};
  String? _general;
  // Focus targets of invalid inputs: the name, and each condition, action
  // and the sources by their [ruleErrorKey].
  final FocusNode _nameFocus = FocusNode(debugLabel: 'name');
  final Map<String, FocusNode> _focus = <String, FocusNode>{};

  FocusNode _focusFor(String key) =>
      _focus.putIfAbsent(key, () => FocusNode(debugLabel: key));

  Timer? _debounce;
  int _previewSeq = 0;
  bool _previewLoading = false;
  AutomationPreviewDto? _preview;
  Object? _previewError;

  String? get _currency {
    final AuthState auth = ref.read(authControllerProvider);
    return auth is SignedIn ? auth.user.baseCurrency : null;
  }

  @override
  void initState() {
    super.initState();
    final AutomationRuleDto? r = widget.rule;
    _draft = r == null
        ? RuleDraft.initial(currency: _currency)
        : RuleDraft.fromDto(r);
    _name = TextEditingController(text: _draft.name);
    _conditionKeys.addAll(<int>[for (final _ in _draft.conditions) _nextKey++]);
    _actionKeys.addAll(<int>[for (final _ in _draft.actions) _nextKey++]);
    _schedulePreview(immediate: true);
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _name.dispose();
    _nameFocus.dispose();
    for (final FocusNode n in _focus.values) {
      n.dispose();
    }
    super.dispose();
  }

  void _update(RuleDraft next) {
    setState(() => _draft = next);
    _schedulePreview();
  }

  void _schedulePreview({bool immediate = false}) {
    _debounce?.cancel();
    _debounce = Timer(
      immediate ? const Duration(milliseconds: 1) : previewDebounce,
      _runPreview,
    );
  }

  Future<void> _runPreview() async {
    if (!mounted) {
      return;
    }
    final int seq = ++_previewSeq;
    final AppLocalizations l10n = context.l10n;
    final RuleDraft d = _draft.name.trim().isEmpty
        ? _draft.copyWith(name: l10n.autoUntitledRule)
        : _draft;
    setState(() => _previewLoading = true);
    try {
      final AutomationPreviewDto p = await ref
          .read(automationApiProvider)
          .preview(AutomationPreviewInput(rule: d.toInput()));
      if (!mounted || seq != _previewSeq) {
        return;
      }
      setState(() {
        _preview = p;
        _previewError = null;
        _previewLoading = false;
      });
    } on Object catch (e) {
      if (!mounted || seq != _previewSeq) {
        return;
      }
      setState(() {
        _previewError = e;
        _previewLoading = false;
      });
    }
  }

  /// Moves focus to the first invalid input in form order, scrolls it into
  /// view and reads its message to screen readers.
  void _focusFirstError() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) {
        return;
      }
      final List<String> order = <String>[
        'name',
        'match_mode',
        for (int i = 0; i < _draft.conditions.length; i++) 'conditions.$i',
        'conditions',
        for (int i = 0; i < _draft.actions.length; i++) 'actions.$i',
        'actions',
        'sources',
      ];
      final String? key = order.where(_errors.containsKey).firstOrNull;
      if (key == null) {
        return;
      }
      final FocusNode? group = key == 'name' ? _nameFocus : _focus[key];
      final FocusNode? target = key == 'name'
          ? group
          : (group?.traversalDescendants.firstOrNull ?? group);
      target?.requestFocus();
      final BuildContext? at = target?.context ?? group?.context;
      if (at != null && at.mounted) {
        Scrollable.ensureVisible(
          at,
          alignment: 0.2,
          duration: MediaQuery.disableAnimationsOf(context)
              ? Duration.zero
              : const Duration(milliseconds: 200),
        );
      }
      SemanticsService.sendAnnouncement(
        View.of(context),
        _errors[key]!,
        Directionality.of(context),
        assertiveness: Assertiveness.assertive,
      );
    });
  }

  /// The form's own message for a [RuleDraft.validate] issue.
  String _issueText(AppLocalizations l10n, String key, String code) =>
      switch (code) {
        'range_order' => l10n.autoErrRangeOrder,
        _ when key == 'sources' => l10n.autoSourcesRequired,
        _ => l10n.fieldRequired,
      };

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final AutomationRuleDto? existing = widget.rule;
    final Map<String, String> issues = _draft.validate();
    if (issues.isNotEmpty) {
      setState(() {
        _errors = <String, String>{
          for (final MapEntry<String, String> e in issues.entries)
            e.key: _issueText(l10n, e.key, e.value),
        };
        _general = null;
      });
      _focusFirstError();
      return;
    }
    setState(() {
      _saving = true;
      _errors = const <String, String>{};
      _general = null;
    });
    try {
      final AutomationApi api = ref.read(automationApiProvider);
      final AutomationRuleDto saved;
      if (existing == null) {
        final AutomationRuleInput input = _draft.toInput();
        saved = await api.create(
          input,
          key: _submission.keyFor(input.toJson()),
        );
        _submission.reset();
      } else {
        saved = await api.update(existing.id, _draft.toPatch(existing.version));
      }
      if (!mounted) {
        return;
      }
      automationChanged(ref);
      showSnack(context, l10n.autoSaved(saved.name));
      if (context.canPop()) {
        context.pop();
      } else {
        context.go(AppRoutes.automationRules);
      }
    } on Object catch (e) {
      if (!mounted) {
        return;
      }
      if (e is ApiException && e.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (existing != null && isVersionConflict(e)) {
        showSnack(context, l10n.autoErrVersionConflict);
        ref.invalidate(automationRuleProvider(existing.id));
        setState(() => _saving = false);
        return;
      }
      final ({Map<String, String> fields, String? general}) errors =
          ruleFormErrors(l10n, e);
      setState(() {
        _errors = errors.fields;
        _general = errors.general;
      });
      _focusFirstError();
    } finally {
      if (mounted) {
        setState(() => _saving = false);
      }
    }
  }

  Future<void> _addAction(
    List<AutomationRulesDtoUnavailableActionsItem> unavailable,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final Set<String> used = _draft.usedActionKinds;
    final String? kind = await showModalBottomSheet<String>(
      context: context,
      useSafeArea: true,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (BuildContext context) => SafeArea(
        child: ListView(
          shrinkWrap: true,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Semantics(
                header: true,
                child: Text(
                  l10n.autoAddAction,
                  style: Theme.of(context).textTheme.titleMedium,
                ),
              ),
            ),
            for (final String k in actionKinds)
              if (!used.contains(k))
                ListTile(
                  minTileHeight: 56,
                  title: Text(actionKindLabel(l10n, k)),
                  subtitle: actionUnavailable(k, unavailable)
                      ? Text(l10n.autoNotAvailableHere)
                      : null,
                  enabled: !actionUnavailable(k, unavailable),
                  onTap: () => Navigator.of(context).pop(k),
                ),
          ],
        ),
      ),
    );
    if (kind == null || !mounted) {
      return;
    }
    final List<ActionDraft> next = <ActionDraft>[..._draft.actions];
    // Stop processing stays last.
    final int stop = next.indexWhere(
      (ActionDraft a) => a.kind == 'stop_processing',
    );
    final int at = kind != 'stop_processing' && stop >= 0 ? stop : next.length;
    next.insert(at, ActionDraft(kind: kind));
    _actionKeys.insert(at, _nextKey++);
    _update(_draft.copyWith(actions: next));
  }

  void _rowAction(int i, BuilderRowAction a) {
    final List<ActionDraft> next = <ActionDraft>[..._draft.actions];
    switch (a) {
      case BuilderRowAction.remove:
        next.removeAt(i);
        _actionKeys.removeAt(i);
      case BuilderRowAction.moveUp:
        if (i > 0) {
          next.insert(i - 1, next.removeAt(i));
          _actionKeys.insert(i - 1, _actionKeys.removeAt(i));
        }
      case BuilderRowAction.moveDown:
        if (i < next.length - 1) {
          next.insert(i + 1, next.removeAt(i));
          _actionKeys.insert(i + 1, _actionKeys.removeAt(i));
        }
    }
    _update(_draft.copyWith(actions: next));
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AutomationRuleDto? existing = widget.rule;
    final List<AutomationRulesDtoUnavailableActionsItem> unavailable =
        ref.watch(automationRulesProvider).value?.unavailableActions ??
        const <AutomationRulesDtoUnavailableActionsItem>[];
    final RuleDraft d = _draft;
    return Scaffold(
      appBar: AppBar(
        title: Text(existing == null ? l10n.autoNewRule : l10n.autoEditRule),
      ),
      bottomNavigationBar: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: FilledButton(
            style: FilledButton.styleFrom(minimumSize: const Size(48, 52)),
            onPressed: _saving ? null : _save,
            child: Text(_saving ? l10n.autoSaving : l10n.autoSave),
          ),
        ),
      ),
      // Every row is built (not lazily), so focus can move to any invalid
      // input.
      body: SingleChildScrollView(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            if (_general != null) ...<Widget>[
              NoticeBanner(tone: NoticeTone.warning, message: _general!),
              const SizedBox(height: Insets.md),
            ],
            TextField(
              key: const Key('automation.name'),
              controller: _name,
              focusNode: _nameFocus,
              maxLength: maxRuleNameLength,
              textCapitalization: TextCapitalization.sentences,
              decoration: InputDecoration(
                labelText: l10n.autoRuleName,
                errorText: _errors['name'],
              ),
              onChanged: (String v) => _update(d.copyWith(name: v)),
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.autoRuleOn),
              value: d.enabled,
              onChanged: (bool v) => _update(d.copyWith(enabled: v)),
            ),
            const SizedBox(height: Insets.sm),
            Semantics(
              header: true,
              child: Text(
                l10n.autoWhenTitle,
                style: Theme.of(context).textTheme.titleMedium,
              ),
            ),
            const SizedBox(height: Insets.sm),
            Text(l10n.autoMatchLabel),
            const SizedBox(height: Insets.xs),
            SegmentedButton<String>(
              segments: <ButtonSegment<String>>[
                ButtonSegment<String>(
                  value: 'all',
                  label: Text(l10n.autoMatchAll),
                ),
                ButtonSegment<String>(
                  value: 'any',
                  label: Text(l10n.autoMatchAny),
                ),
              ],
              selected: <String>{d.matchMode},
              onSelectionChanged: (Set<String> s) =>
                  _update(d.copyWith(matchMode: s.first)),
            ),
            if (_errors['match_mode'] != null)
              Text(
                _errors['match_mode']!,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            const SizedBox(height: Insets.sm),
            for (int i = 0; i < d.conditions.length; i++)
              ConditionRow(
                key: ValueKey<String>(
                  'cond-${_conditionKeys[i]}-${d.conditions[i].field}',
                ),
                condition: d.conditions[i],
                index: i,
                count: d.conditions.length,
                defaultCurrency: _currency,
                errorText: _errors['conditions.$i'],
                focusNode: _focusFor('conditions.$i'),
                onChanged: (ConditionDraft c) {
                  final List<ConditionDraft> next = <ConditionDraft>[
                    ..._draft.conditions,
                  ];
                  next[i] = c;
                  _update(_draft.copyWith(conditions: next));
                },
                onRemove: d.conditions.length <= 1
                    ? null
                    : () {
                        final List<ConditionDraft> next = <ConditionDraft>[
                          ..._draft.conditions,
                        ]..removeAt(i);
                        _conditionKeys.removeAt(i);
                        _update(_draft.copyWith(conditions: next));
                      },
              ),
            if (_errors['conditions'] != null)
              Text(
                _errors['conditions']!,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: OutlinedButton.icon(
                style: OutlinedButton.styleFrom(
                  minimumSize: const Size(48, 48),
                ),
                onPressed: d.conditions.length >= maxRuleConditions
                    ? null
                    : () {
                        _conditionKeys.add(_nextKey++);
                        _update(
                          d.copyWith(
                            conditions: <ConditionDraft>[
                              ...d.conditions,
                              ConditionDraft.initial(
                                'description',
                                currency: _currency,
                              ),
                            ],
                          ),
                        );
                      },
                icon: const Icon(Icons.add),
                label: Text(
                  l10n.autoAddCondition(d.conditions.length, maxRuleConditions),
                ),
              ),
            ),
            const SizedBox(height: Insets.lg),
            Semantics(
              header: true,
              child: Text(
                l10n.autoThenTitle,
                style: Theme.of(context).textTheme.titleMedium,
              ),
            ),
            const SizedBox(height: Insets.xs),
            Text(
              l10n.autoActionsOrderHint,
              style: Theme.of(context).textTheme.bodySmall,
            ),
            const SizedBox(height: Insets.sm),
            for (int i = 0; i < d.actions.length; i++)
              ActionRow(
                key: ValueKey<String>('action-${_actionKeys[i]}'),
                action: d.actions[i],
                index: i,
                count: d.actions.length,
                available:
                    d.actions[i].available &&
                    !actionUnavailable(d.actions[i].kind, unavailable),
                errorText: _errors['actions.$i'],
                focusNode: _focusFor('actions.$i'),
                onChanged: (ActionDraft a) {
                  final List<ActionDraft> next = <ActionDraft>[
                    ..._draft.actions,
                  ];
                  next[i] = a;
                  _update(_draft.copyWith(actions: next));
                },
                onRowAction: (BuilderRowAction a) => _rowAction(i, a),
              ),
            if (_errors['actions'] != null)
              Text(
                _errors['actions']!,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: OutlinedButton.icon(
                style: OutlinedButton.styleFrom(
                  minimumSize: const Size(48, 48),
                ),
                onPressed:
                    d.actions.length >= maxRuleActions ||
                        d.usedActionKinds.length >= actionKinds.length
                    ? null
                    : () => _addAction(unavailable),
                icon: const Icon(Icons.add),
                label: Text(
                  l10n.autoAddActionCount(d.actions.length, maxRuleActions),
                ),
              ),
            ),
            const SizedBox(height: Insets.lg),
            Semantics(
              header: true,
              child: Text(
                l10n.autoSourcesTitle,
                style: Theme.of(context).textTheme.titleMedium,
              ),
            ),
            Focus(
              focusNode: _focusFor('sources'),
              skipTraversal: true,
              child: Column(
                children: <Widget>[
                  for (final String s in ruleSources)
                    CheckboxListTile(
                      contentPadding: EdgeInsets.zero,
                      title: Text(ruleSourceLabel(l10n, s)),
                      value: d.sources.contains(s),
                      onChanged: (bool? v) {
                        final Set<String> next = <String>{...d.sources};
                        if (v ?? false) {
                          next.add(s);
                        } else {
                          next.remove(s);
                        }
                        _update(d.copyWith(sources: next));
                      },
                    ),
                ],
              ),
            ),
            if (_errors['sources'] != null || d.sources.isEmpty)
              Text(
                _errors['sources'] ?? l10n.autoSourcesRequired,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.autoRunOnEdit),
              value: d.runOnEdit,
              onChanged: (bool v) => _update(d.copyWith(runOnEdit: v)),
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.autoOverwriteManual),
              subtitle: Text(l10n.autoOverwriteManualHelp),
              value: d.overwriteManual,
              onChanged: (bool v) => _update(d.copyWith(overwriteManual: v)),
            ),
            const SizedBox(height: Insets.md),
            _PreviewSection(
              loading: _previewLoading,
              preview: _preview,
              error: _previewError,
              onRetry: _runPreview,
            ),
            if (existing != null) ...<Widget>[
              const SizedBox(height: Insets.md),
              OutlinedButton.icon(
                style: OutlinedButton.styleFrom(
                  minimumSize: const Size(48, 48),
                ),
                onPressed: () =>
                    context.push(AppRoutes.automationApply(existing.id)),
                icon: const Icon(Icons.history),
                label: Text(l10n.autoApplyToPast),
              ),
              const SizedBox(height: Insets.xs),
              Text(
                l10n.autoApplySavedHint,
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ],
            const SizedBox(height: Insets.lg),
          ],
        ),
      ),
    );
  }
}

class _PreviewSection extends StatelessWidget {
  const _PreviewSection({
    required this.loading,
    required this.preview,
    required this.error,
    required this.onRetry,
  });

  final bool loading;
  final AutomationPreviewDto? preview;
  final Object? error;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final Object? e = error;
    final AutomationPreviewDto? p = preview;
    return SectionCard(
      title: l10n.autoPreviewTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Text(
                l10n.autoPreviewHint,
                style: Theme.of(context).textTheme.bodySmall,
              ),
              const SizedBox(height: Insets.sm),
              if (loading)
                Semantics(
                  label: l10n.autoPreviewLoading,
                  liveRegion: true,
                  // Reduced motion: a still bar instead of the moving one.
                  child: LinearProgressIndicator(
                    value: MediaQuery.disableAnimationsOf(context) ? 0 : null,
                  ),
                ),
              if (e != null && !loading)
                _PreviewError(error: e, onRetry: onRetry)
              else if (p != null)
                AutomationPreviewView(preview: p),
              const SizedBox(height: Insets.sm),
            ],
          ),
        ),
      ],
    );
  }
}

class _PreviewError extends StatelessWidget {
  const _PreviewError({required this.error, required this.onRetry});

  final Object error;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final Object e = error;
    if (e is ApiException && e.code == ErrorObjectCode.validationError) {
      final ({Map<String, String> fields, String? general}) errors =
          ruleFormErrors(l10n, e);
      return Text(
        <String>[
          l10n.autoPreviewIncomplete,
          ...errors.fields.values.toSet(),
          ?errors.general,
        ].join('\n'),
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(automationError(l10n, e)),
        TextButton(onPressed: onRetry, child: Text(l10n.actionRetry)),
      ],
    );
  }
}

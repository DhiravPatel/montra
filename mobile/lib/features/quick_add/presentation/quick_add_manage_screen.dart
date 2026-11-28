import 'dart:async';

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
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/quick_add/application/quick_add_providers.dart';
import 'package:montra_mobile/features/quick_add/data/quick_add_api.dart';
import 'package:montra_mobile/features/quick_add/domain/quick_add_display.dart';
import 'package:montra_mobile/features/quick_add/presentation/quick_add_use.dart';

enum _TemplateAction { use, pin, unpin, moveUp, moveDown, edit, delete }

/// Manage Quick Add templates (WAVE4 §3): every template with how often
/// and when it was last used, whether it is a favourite and where, and
/// whether it needs fixing (and why). Pin and unpin (up to 8), move a
/// favourite up or down, edit, delete, or add one from scratch.
///
/// Pin, unpin and reorder send the pinned list's version: when it changed
/// on another device the list is read again and says so, and nothing is
/// overwritten.
class QuickAddManageScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const QuickAddManageScreen({super.key});

  @override
  ConsumerState<QuickAddManageScreen> createState() =>
      _QuickAddManageScreenState();
}

class _QuickAddManageScreenState extends ConsumerState<QuickAddManageScreen> {
  String _sort = quickAddSorts.first;
  bool _busy = false;

  /// Shown above the list after a refused change (a stale version, the pin
  /// limit); cleared by the next change that succeeds.
  String? _notice;

  /// Runs one change of the pinned list or of a template, then reads the
  /// list again. A refusal is said in words and never leaves the screen
  /// showing a state the server does not have.
  Future<void> _change(Future<void> Function(QuickAddApi api) change) async {
    final AppLocalizations l10n = context.l10n;
    final QuickAddApi api = ref.read(quickAddApiProvider);
    final QuickAddRevision revision = ref.read(
      quickAddRevisionProvider.notifier,
    );
    if (_busy) {
      return;
    }
    setState(() => _busy = true);
    String? notice;
    try {
      await change(api);
    } on Object catch (error) {
      notice = quickAddErrorText(l10n, error);
      if (error is ApiException &&
          error.kind != ApiErrorKind.server &&
          mounted) {
        // Offline or timed out: nothing to reload; say it briefly.
        showSnack(context, notice);
        notice = null;
      }
    }
    revision.bump();
    if (mounted) {
      setState(() {
        _busy = false;
        _notice = notice;
      });
    }
  }

  List<String> _pinnedIds(QuickAddTemplateList list) {
    final List<QuickAddTemplate> pinned =
        list.templates.where((QuickAddTemplate t) => t.pinned).toList()..sort(
          (QuickAddTemplate a, QuickAddTemplate b) =>
              (a.pinnedPosition ?? 0).compareTo(b.pinnedPosition ?? 0),
        );
    return <String>[for (final QuickAddTemplate t in pinned) t.id];
  }

  Future<void> _move(QuickAddTemplateList list, QuickAddTemplate t, int by) {
    final List<String> ids = _pinnedIds(list);
    final int from = ids.indexOf(t.id);
    final int to = from + by;
    if (from < 0 || to < 0 || to >= ids.length) {
      return Future<void>.value();
    }
    ids
      ..removeAt(from)
      ..insert(to, t.id);
    return _change(
      (QuickAddApi api) => api.setPins(ids, pinsVersion: list.pinsVersion),
    );
  }

  Future<void> _delete(QuickAddTemplate t) async {
    final AppLocalizations l10n = context.l10n;
    final bool confirmed = await showConfirmDialog(
      context,
      title: l10n.qaddDeleteTitle,
      body: l10n.qaddDeleteBody(t.name),
      confirmLabel: l10n.actionDelete,
      destructive: true,
    );
    if (!confirmed || !mounted) {
      return;
    }
    await _change((QuickAddApi api) => api.delete(t.id));
    if (mounted && _notice == null) {
      showSnack(context, l10n.qaddDeleted);
    }
  }

  Future<void> _run(
    _TemplateAction action,
    QuickAddTemplateList list,
    QuickAddTemplate t,
  ) async {
    switch (action) {
      case _TemplateAction.use:
        await startQuickAdd(context, ref, t);
      case _TemplateAction.pin:
        await _change(
          (QuickAddApi api) =>
              api.pin(t.id, pinsVersion: list.pinsVersion, pinned: true),
        );
      case _TemplateAction.unpin:
        await _change(
          (QuickAddApi api) =>
              api.pin(t.id, pinsVersion: list.pinsVersion, pinned: false),
        );
      case _TemplateAction.moveUp:
        await _move(list, t, -1);
      case _TemplateAction.moveDown:
        await _move(list, t, 1);
      case _TemplateAction.edit:
        await context.push(AppRoutes.quickAddEdit(t.id));
      case _TemplateAction.delete:
        await _delete(t);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<QuickAddTemplateList> list = ref.watch(
      quickAddTemplatesProvider(_sort),
    );
    final QuickAddTemplateList? data = list.value;
    final bool full =
        data != null && data.templates.length >= data.maxTemplates;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.qaddTitle)),
      floatingActionButton: data == null || data.templates.isEmpty || full
          ? null
          : FloatingActionButton.extended(
              key: const Key('quickAdd.new'),
              onPressed: () => context.push(AppRoutes.quickAddNew),
              icon: const Icon(Icons.add),
              label: Text(l10n.qaddNew),
            ),
      body: AsyncValueView<QuickAddTemplateList>(
        value: list,
        onRetry: () => ref.invalidate(quickAddTemplatesProvider(_sort)),
        loadingLabel: l10n.qaddLoading,
        isEmpty: (QuickAddTemplateList d) => d.templates.isEmpty,
        empty: MessageStateView(
          icon: Icons.bolt_outlined,
          title: l10n.qaddEmptyTitle,
          body: l10n.qaddEmptyBody,
          action: FilledButton.icon(
            key: const Key('quickAdd.empty.new'),
            onPressed: () => context.push(AppRoutes.quickAddNew),
            icon: const Icon(Icons.add),
            label: Text(l10n.qaddNew),
          ),
        ),
        data: (QuickAddTemplateList d) => _list(context, d),
      ),
    );
  }

  Widget _list(BuildContext context, QuickAddTemplateList d) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final int pinned = d.templates
        .where((QuickAddTemplate t) => t.pinned)
        .length;
    final String? notice = _notice;
    return RefreshIndicator(
      onRefresh: () async {
        ref.invalidate(quickAddTemplatesProvider(_sort));
        await ref.read(quickAddTemplatesProvider(_sort).future);
      },
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.fromLTRB(Insets.md, Insets.sm, Insets.md, 96),
        children: <Widget>[
          Text(l10n.qaddIntro, style: theme.textTheme.bodyMedium),
          const SizedBox(height: Insets.sm),
          Semantics(
            liveRegion: true,
            child: Text(
              '${l10n.qaddCountTemplates(d.templates.length, d.maxTemplates)}'
              ' · ${l10n.qaddCountFavourites(pinned, d.maxPins)}',
              key: const Key('quickAdd.counts'),
              style: theme.textTheme.bodySmall,
            ),
          ),
          const SizedBox(height: Insets.sm),
          if (notice != null) ...<Widget>[
            NoticeBanner(
              key: const Key('quickAdd.notice'),
              tone: NoticeTone.warning,
              message: notice,
            ),
            const SizedBox(height: Insets.sm),
          ],
          if (d.templates.length >= d.maxTemplates) ...<Widget>[
            NoticeBanner(message: l10n.qaddErrRecordLimit('${d.maxTemplates}')),
            const SizedBox(height: Insets.sm),
          ],
          DropdownButtonFormField<String>(
            key: const Key('quickAdd.sort'),
            initialValue: _sort,
            isExpanded: true,
            decoration: InputDecoration(labelText: l10n.qaddSortLabel),
            items: <DropdownMenuItem<String>>[
              for (final String s in quickAddSorts)
                DropdownMenuItem<String>(
                  value: s,
                  child: Text(quickAddSortLabel(l10n, s)),
                ),
            ],
            onChanged: (String? s) => setState(() => _sort = s ?? _sort),
          ),
          const SizedBox(height: Insets.md),
          for (final QuickAddTemplate t in d.templates) ...<Widget>[
            _TemplateCard(
              key: Key('quickAdd.template.${t.id}'),
              template: t,
              pinnedCount: pinned,
              enabled: !_busy,
              onAction: (_TemplateAction a) => _run(a, d, t),
            ),
            const SizedBox(height: Insets.sm),
          ],
        ],
      ),
    );
  }
}

class _TemplateCard extends ConsumerWidget {
  const _TemplateCard({
    required this.template,
    required this.pinnedCount,
    required this.enabled,
    required this.onAction,
    super.key,
  });

  final QuickAddTemplate template;
  final int pinnedCount;
  final bool enabled;
  final ValueChanged<_TemplateAction> onAction;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final QuickAddTemplate t = template;
    final String locale = Localizations.localeOf(context).toString();
    final Money? amount = t.amount;
    final DateTime? lastUsed = t.lastUsedAt;
    final int? position = t.pinnedPosition;
    final bool needsFixing = t.state != QuickAddTemplateState.ready;
    final TextStyle? meta = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(
          Insets.md,
          Insets.sm,
          Insets.xs,
          Insets.md,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Padding(
                  padding: const EdgeInsets.only(top: Insets.sm + 2),
                  child: ExcludeSemantics(
                    child: Icon(quickAddTypeIcon(t.typeValue)),
                  ),
                ),
                const SizedBox(width: Insets.sm),
                Expanded(
                  child: Padding(
                    padding: const EdgeInsets.only(top: Insets.sm),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        Semantics(
                          header: true,
                          child: Text(
                            t.name,
                            style: theme.textTheme.titleMedium,
                          ),
                        ),
                        Text(
                          '${quickAddTypeLabel(l10n, t.typeValue)} · '
                          '${quickAddAccountsLine(t)}',
                          style: meta,
                        ),
                      ],
                    ),
                  ),
                ),
                PopupMenuButton<_TemplateAction>(
                  key: Key('quickAdd.menu.${t.id}'),
                  tooltip: l10n.qaddActionsFor(t.name),
                  enabled: enabled,
                  onSelected: onAction,
                  itemBuilder: (BuildContext context) =>
                      <PopupMenuEntry<_TemplateAction>>[
                        PopupMenuItem<_TemplateAction>(
                          value: _TemplateAction.use,
                          child: Text(l10n.qaddUseNow),
                        ),
                        if (t.pinned) ...<PopupMenuEntry<_TemplateAction>>[
                          if ((position ?? 1) > 1)
                            PopupMenuItem<_TemplateAction>(
                              value: _TemplateAction.moveUp,
                              child: Text(l10n.qaddMoveUp),
                            ),
                          if ((position ?? pinnedCount) < pinnedCount)
                            PopupMenuItem<_TemplateAction>(
                              value: _TemplateAction.moveDown,
                              child: Text(l10n.qaddMoveDown),
                            ),
                          PopupMenuItem<_TemplateAction>(
                            value: _TemplateAction.unpin,
                            child: Text(l10n.qaddUnpin),
                          ),
                        ] else
                          PopupMenuItem<_TemplateAction>(
                            value: _TemplateAction.pin,
                            child: Text(l10n.qaddPin),
                          ),
                        PopupMenuItem<_TemplateAction>(
                          value: _TemplateAction.edit,
                          child: Text(l10n.actionEdit),
                        ),
                        PopupMenuItem<_TemplateAction>(
                          value: _TemplateAction.delete,
                          child: Text(l10n.actionDelete),
                        ),
                      ],
                ),
              ],
            ),
            const SizedBox(height: Insets.xs),
            Padding(
              padding: const EdgeInsetsDirectional.only(end: Insets.sm),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  if (amount != null)
                    MoneyText(amount, style: theme.textTheme.titleMedium)
                  else
                    Text(l10n.qaddAmountAsked, style: meta),
                  if (quickAddNeedsToAmount(t))
                    Text(l10n.qaddReceivedAsked, style: meta),
                  Text(
                    <String>[
                      l10n.qaddUsage(t.usageCount),
                      if (lastUsed != null)
                        l10n.qaddLastUsed(
                          LocalDates.displayDay(
                            lastUsed.toLocal(),
                            locale: locale,
                          ),
                        ),
                    ].join(' · '),
                    style: meta,
                  ),
                  if (t.pinned || needsFixing) ...<Widget>[
                    const SizedBox(height: Insets.sm),
                    Wrap(
                      spacing: Insets.sm,
                      runSpacing: Insets.xs,
                      children: <Widget>[
                        if (t.pinned)
                          StatusLabel(
                            text: l10n.qaddFavouriteAt(position ?? 0),
                            icon: Icons.push_pin,
                          ),
                        if (needsFixing)
                          StatusLabel(
                            text: l10n.qaddNeedsFixing,
                            tone: StatusTone.caution,
                          ),
                      ],
                    ),
                  ],
                  if (needsFixing) ...<Widget>[
                    const SizedBox(height: Insets.sm),
                    QuickAddProblemList(problems: t.problems),
                    Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: OutlinedButton(
                        key: Key('quickAdd.fix.${t.id}'),
                        onPressed: enabled
                            ? () => onAction(_TemplateAction.edit)
                            : null,
                        child: Text(l10n.qaddFixNow),
                      ),
                    ),
                  ],
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

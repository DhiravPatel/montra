import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/labels/domain/label_display.dart';
import 'package:montra_mobile/features/quick_add/application/quick_add_providers.dart';
import 'package:montra_mobile/features/quick_add/data/quick_add_api.dart';
import 'package:montra_mobile/features/quick_add/domain/quick_add_display.dart';
import 'package:montra_mobile/features/quick_add/presentation/quick_add_use.dart';

/// The favourites row (WAVE4 §3): the pinned templates as pill buttons in
/// the person's order, then "Save as a favourite?" suggestions, then a way
/// to the manage screen. It scrolls sideways and stays one row high, so it
/// never pushes the screen's headline below the fold.
///
/// It is not a dashboard widget: while it loads or fails, and when there
/// are no favourites and no suggestions, it takes no space at all (the
/// manage screen has the full loading, empty and error states).
class QuickAddFavouritesRow extends ConsumerStatefulWidget {
  /// Creates the row; [padding] surrounds it only when it is drawn and
  /// [onUsed] runs after a favourite recorded a transaction.
  const QuickAddFavouritesRow({
    this.padding = const EdgeInsets.only(bottom: Insets.sm),
    this.onUsed,
    super.key,
  });

  /// Space around the row when it is drawn.
  final EdgeInsetsGeometry padding;

  /// Called after a use recorded a transaction.
  final VoidCallback? onUsed;

  @override
  ConsumerState<QuickAddFavouritesRow> createState() =>
      _QuickAddFavouritesRowState();
}

class _QuickAddFavouritesRowState extends ConsumerState<QuickAddFavouritesRow> {
  /// One-tap templates with a use in flight: a second tap does nothing.
  /// (Templates that open a sheet are guarded by the sheet's barrier.)
  final Set<String> _pending = <String>{};

  Future<void> _tap(QuickAddTemplate template) async {
    if (_pending.contains(template.id)) {
      return;
    }
    if (!template.oneTap) {
      await startQuickAdd(context, ref, template, onUsed: widget.onUsed);
      return;
    }
    setState(() => _pending.add(template.id));
    try {
      await startQuickAdd(context, ref, template, onUsed: widget.onUsed);
    } finally {
      if (mounted) {
        setState(() => _pending.remove(template.id));
      }
    }
  }

  Future<void> _suggest(
    QuickAddSuggestion suggestion,
    QuickAddFavourites data,
  ) async {
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (BuildContext context) => QuickAddSuggestionSheet(
        suggestion: suggestion,
        canPin: data.favourites.length < data.maxPins,
      ),
    );
  }

  String _semantics(AppLocalizations l10n, QuickAddTemplate t) {
    if (t.state != QuickAddTemplateState.ready) {
      return l10n.qaddPillNeedsFixing(t.name);
    }
    final Money? amount = t.amount;
    if (t.oneTap && amount != null) {
      return l10n.qaddPillOneTap(t.name, formatMoney(context, ref, amount));
    }
    return l10n.qaddPillAskAmount(t.name);
  }

  @override
  Widget build(BuildContext context) {
    final QuickAddFavourites? data = ref
        .watch(quickAddFavouritesProvider)
        .value;
    if (data == null || (data.favourites.isEmpty && data.suggestions.isEmpty)) {
      return const SizedBox.shrink();
    }
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    const BoxConstraints labelWidth = BoxConstraints(maxWidth: 220);
    const ButtonStyle pill = ButtonStyle(
      shape: WidgetStatePropertyAll<OutlinedBorder>(StadiumBorder()),
      minimumSize: WidgetStatePropertyAll<Size>(Size(48, 48)),
      padding: WidgetStatePropertyAll<EdgeInsetsGeometry>(
        EdgeInsets.symmetric(horizontal: Insets.md, vertical: Insets.sm),
      ),
      tapTargetSize: MaterialTapTargetSize.padded,
    );
    Widget label(String text, {String? semanticsLabel}) => ConstrainedBox(
      constraints: labelWidth,
      child: Text(
        text,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        semanticsLabel: semanticsLabel,
      ),
    );
    return Padding(
      padding: widget.padding,
      child: Semantics(
        container: true,
        label: l10n.qaddRowLabel,
        child: SingleChildScrollView(
          key: const Key('quickAdd.row'),
          scrollDirection: Axis.horizontal,
          child: Row(
            children: <Widget>[
              for (final QuickAddTemplate t in data.favourites) ...<Widget>[
                FilledButton.tonalIcon(
                  key: Key('quickAdd.pill.${t.id}'),
                  style: pill,
                  onPressed: _pending.contains(t.id) ? null : () => _tap(t),
                  icon: _pending.contains(t.id)
                      ? const SizedBox.square(
                          dimension: 18,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : Icon(
                          t.state == QuickAddTemplateState.ready
                              ? quickAddTypeIcon(t.typeValue)
                              : Icons.error_outline,
                          size: 18,
                        ),
                  label: label(t.name, semanticsLabel: _semantics(l10n, t)),
                ),
                const SizedBox(width: Insets.sm),
              ],
              for (final QuickAddSuggestion s in data.suggestions) ...<Widget>[
                OutlinedButton.icon(
                  key: Key(
                    'quickAdd.suggestion.${s.merchant.id}.${s.amount.amountMinor}',
                  ),
                  style: pill,
                  onPressed: () => _suggest(s, data),
                  icon: const Icon(Icons.push_pin_outlined, size: 18),
                  label: label(
                    l10n.qaddSuggestionPill(s.merchant.name),
                    semanticsLabel: l10n.qaddSuggestionSemantics(
                      s.merchant.name,
                      formatMoney(context, ref, s.amount),
                    ),
                  ),
                ),
                const SizedBox(width: Insets.sm),
              ],
              TextButton.icon(
                key: const Key('quickAdd.manage'),
                style: pill.copyWith(
                  foregroundColor: WidgetStatePropertyAll<Color>(
                    theme.colorScheme.primary,
                  ),
                ),
                onPressed: () => context.push(AppRoutes.quickAdd),
                icon: const Icon(Icons.tune, size: 18),
                label: Text(
                  l10n.qaddManage,
                  semanticsLabel: l10n.qaddManageSemantics,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// "Save as a favourite?": why Montra offers it (the rule's own numbers),
/// what it would save, and the two answers. Saving creates the template
/// (pinned while there is room); "Don't suggest this again" hides it for
/// good.
class QuickAddSuggestionSheet extends ConsumerStatefulWidget {
  /// Creates the sheet; [canPin] is whether a favourite slot is free.
  const QuickAddSuggestionSheet({
    required this.suggestion,
    required this.canPin,
    super.key,
  });

  /// The suggestion.
  final QuickAddSuggestion suggestion;

  /// Whether fewer than the maximum favourites are pinned.
  final bool canPin;

  @override
  ConsumerState<QuickAddSuggestionSheet> createState() =>
      _QuickAddSuggestionSheetState();
}

class _QuickAddSuggestionSheetState
    extends ConsumerState<QuickAddSuggestionSheet> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  String? _error;
  bool _busy = false;

  Future<void> _run(Future<String> Function() action) async {
    final AppLocalizations l10n = context.l10n;
    final QuickAddRevision revision = ref.read(
      quickAddRevisionProvider.notifier,
    );
    if (_busy) {
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final String done = await action();
      revision.bump();
      if (mounted) {
        showSnack(context, done);
        Navigator.of(context).pop();
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() => _error = quickAddErrorText(l10n, error));
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _save() {
    final AppLocalizations l10n = context.l10n;
    final QuickAddApi api = ref.read(quickAddApiProvider);
    final QuickAddSuggestion s = widget.suggestion;
    final QuickAddTemplateInput input = QuickAddTemplateInput(
      name: quickAddClipName(s.merchant.name),
      typeValue: QuickAddTemplateInputType.fromJson(s.typeValue.json),
      accountId: s.account.id,
      categoryId: s.category.id,
      merchantId: s.merchant.id,
      amount: s.amount.amount,
      pin: widget.canPin,
    );
    return _run(() async {
      await api.create(input, key: _submission.keyFor(input.toJson()));
      _submission.reset();
      return widget.canPin ? l10n.qaddSavedFavourite : l10n.qaddSavedTemplate;
    });
  }

  Future<void> _dismiss() {
    final AppLocalizations l10n = context.l10n;
    final QuickAddApi api = ref.read(quickAddApiProvider);
    return _run(() async {
      await api.dismiss(widget.suggestion);
      return l10n.qaddSuggestionDismissed;
    });
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final QuickAddSuggestion s = widget.suggestion;
    final String amount = formatMoney(context, ref, s.amount);
    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.md),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Semantics(
            header: true,
            child: Text(
              l10n.qaddSuggestionTitle,
              style: theme.textTheme.titleLarge,
            ),
          ),
          const SizedBox(height: Insets.sm),
          Text(
            l10n.qaddSuggestionBody(
              s.merchant.name,
              amount,
              s.times,
              s.windowDays,
            ),
          ),
          const SizedBox(height: Insets.sm),
          Text(
            l10n.qaddSuggestionWould(
              categoryRefDisplay(l10n, s.category),
              s.account.name,
            ),
            style: theme.textTheme.bodyMedium?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
          if (!widget.canPin) ...<Widget>[
            const SizedBox(height: Insets.sm),
            Text(
              l10n.qaddSuggestionPinsFull,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ],
          const SizedBox(height: Insets.md),
          if (_error != null) ...<Widget>[
            Semantics(
              liveRegion: true,
              child: Text(
                _error!,
                style: TextStyle(color: theme.colorScheme.error),
              ),
            ),
            const SizedBox(height: Insets.sm),
          ],
          SubmitButton(
            key: const Key('quickAdd.suggestion.save'),
            label: widget.canPin
                ? l10n.qaddSuggestionSave
                : l10n.qaddSuggestionSaveTemplate,
            busy: _busy,
            onPressed: _save,
          ),
          const SizedBox(height: Insets.sm),
          OutlinedButton(
            key: const Key('quickAdd.suggestion.dismiss'),
            onPressed: _busy ? null : _dismiss,
            child: Text(l10n.qaddSuggestionDismiss),
          ),
          const SizedBox(height: Insets.sm),
          TextButton(
            onPressed: _busy ? null : () => Navigator.of(context).pop(),
            child: Text(l10n.qaddSuggestionLater),
          ),
        ],
      ),
    );
  }
}

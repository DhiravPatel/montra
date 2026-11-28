import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/automation/application/automation_providers.dart';
import 'package:montra_mobile/features/automation/data/automation_api.dart';
import 'package:montra_mobile/features/automation/domain/automation_display.dart';
import 'package:montra_mobile/features/automation/presentation/automation_widgets.dart';

/// The proposals inbox: transactions a rule proposed adding to a group.
/// Nothing is shared until the person confirms one.
class AutomationSuggestionsScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const AutomationSuggestionsScreen({super.key});

  @override
  ConsumerState<AutomationSuggestionsScreen> createState() =>
      _AutomationSuggestionsScreenState();
}

class _AutomationSuggestionsScreenState
    extends ConsumerState<AutomationSuggestionsScreen> {
  final Set<String> _busy = <String>{};

  String _what(AppLocalizations l10n, AutomationSuggestionDto s) {
    final String? d = s.transaction.description;
    return d == null || d.isEmpty
        ? conditionTypeLabel(l10n, s.transaction.typeValue.json)
        : d;
  }

  Future<void> _confirm(AutomationSuggestionDto s) async {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String group = s.groupName ?? l10n.autoGroupUnknown;
    final String body = <String>[
      l10n.autoConfirmBody(
        _what(l10n, s),
        formatMoney(context, ref, s.transaction.amount),
        LocalDates.display(s.transaction.localDate, locale: locale),
        group,
        s.memberCount,
      ),
      if (s.converted) l10n.autoConvertedNote(s.groupCurrency ?? ''),
    ].join('\n\n');
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.autoConfirmTitle(group),
      body: body,
      confirmLabel: l10n.autoConfirmShare,
    );
    if (!ok || !mounted) {
      return;
    }
    await _act(
      s,
      () => ref
          .read(automationApiProvider)
          .confirmSuggestion(s.id, version: s.version),
      l10n.autoConfirmed(group),
    );
  }

  Future<void> _dismiss(AutomationSuggestionDto s) async {
    final AppLocalizations l10n = context.l10n;
    await _act(
      s,
      () => ref
          .read(automationApiProvider)
          .dismissSuggestion(s.id, version: s.version),
      l10n.autoDismissed,
    );
  }

  Future<void> _act(
    AutomationSuggestionDto s,
    Future<AutomationSuggestionDto> Function() call,
    String done,
  ) async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy.add(s.id));
    try {
      await call();
      if (!mounted) {
        return;
      }
      automationChanged(ref, transactions: true);
      showSnack(context, done);
    } on Object catch (e) {
      if (!mounted) {
        return;
      }
      showSnack(context, automationError(l10n, e));
      ref.invalidate(automationSuggestionsProvider);
    } finally {
      if (mounted) {
        setState(() => _busy.remove(s.id));
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<AutomationSuggestionDto>> value = ref.watch(
      automationSuggestionsProvider,
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.autoSuggestionsTitle)),
      body: AsyncValueView<List<AutomationSuggestionDto>>(
        value: value,
        loadingLabel: l10n.autoLoadingSuggestions,
        onRetry: () => ref.invalidate(automationSuggestionsProvider),
        isEmpty: (List<AutomationSuggestionDto> l) => l.isEmpty,
        empty: MessageStateView(
          icon: Icons.inbox_outlined,
          title: l10n.autoSuggestionsEmpty,
          body: l10n.autoSuggestionsEmptyBody,
        ),
        data: (List<AutomationSuggestionDto> list) => RefreshIndicator(
          onRefresh: () async {
            ref.invalidate(automationSuggestionsProvider);
            try {
              await ref.read(automationSuggestionsProvider.future);
            } on Object {
              // Shown by the screen state.
            }
          },
          child: ListView(
            padding: const EdgeInsets.all(Insets.md),
            physics: const AlwaysScrollableScrollPhysics(),
            children: <Widget>[
              Text(l10n.autoSuggestionsIntro),
              const SizedBox(height: Insets.md),
              for (final AutomationSuggestionDto s in list)
                _SuggestionCard(
                  key: ValueKey<String>(s.id),
                  suggestion: s,
                  busy: _busy.contains(s.id),
                  onConfirm: () => _confirm(s),
                  onDismiss: () => _dismiss(s),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

class _SuggestionCard extends StatelessWidget {
  const _SuggestionCard({
    required this.suggestion,
    required this.busy,
    required this.onConfirm,
    required this.onDismiss,
    super.key,
  });

  final AutomationSuggestionDto suggestion;
  final bool busy;
  final VoidCallback onConfirm;
  final VoidCallback onDismiss;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AutomationSuggestionDto s = suggestion;
    final ThemeData theme = Theme.of(context);
    final String group = s.groupName ?? l10n.autoGroupUnknown;
    return Card(
      margin: const EdgeInsets.only(bottom: Insets.sm),
      child: Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            AutomationTransactionLine(transaction: s.transaction),
            const SizedBox(height: Insets.sm),
            Text(
              l10n.autoSuggestionGroup(group),
              style: theme.textTheme.titleSmall,
            ),
            Text(l10n.autoSuggestionSplit(s.memberCount)),
            if (s.converted)
              Text(
                l10n.autoConvertedNote(s.groupCurrency ?? ''),
                style: theme.textTheme.bodySmall,
              ),
            if (s.ruleName != null)
              Text(
                l10n.autoSuggestionByRule(s.ruleName!),
                style: theme.textTheme.bodySmall,
              ),
            const SizedBox(height: Insets.sm),
            Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.sm,
              alignment: WrapAlignment.end,
              children: <Widget>[
                OutlinedButton(
                  style: OutlinedButton.styleFrom(
                    minimumSize: const Size(48, 48),
                  ),
                  onPressed: busy ? null : onDismiss,
                  child: Text(l10n.autoDismiss),
                ),
                FilledButton(
                  style: FilledButton.styleFrom(
                    minimumSize: const Size(48, 48),
                  ),
                  onPressed: busy ? null : onConfirm,
                  child: Text(l10n.autoConfirm),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

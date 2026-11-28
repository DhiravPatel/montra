import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/automation/domain/automation_display.dart';

/// The not-found (also someone else's record) and failure states of an
/// Automation screen.
class AutomationErrorState extends StatelessWidget {
  /// Creates the state for [error].
  const AutomationErrorState({
    required this.error,
    required this.onRetry,
    this.notFoundTitle,
    super.key,
  });

  /// The failure.
  final Object error;

  /// Loads again.
  final VoidCallback onRetry;

  /// Heading of the not-found state.
  final String? notFoundTitle;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    if (isAutomationNotFound(error)) {
      return MessageStateView(
        icon: Icons.search_off_outlined,
        title: notFoundTitle ?? l10n.autoNotFound,
        body: l10n.autoNotFoundBody,
        action: FilledButton(
          onPressed: () => context.go(AppRoutes.automationRules),
          child: Text(l10n.autoBackToRules),
        ),
      );
    }
    return ErrorStateView(error: error, onRetry: onRetry);
  }
}

/// A transaction a rule matched: description (or type), account, date and
/// amount.
class AutomationTransactionLine extends ConsumerWidget {
  /// Creates the line for [transaction].
  const AutomationTransactionLine({required this.transaction, super.key});

  /// The transaction.
  final AutomationTransactionRefDto transaction;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final AutomationTransactionRefDto t = transaction;
    final String title = t.description == null || t.description!.isEmpty
        ? conditionTypeLabel(l10n, t.typeValue.json)
        : t.description!;
    final String date = LocalDates.display(t.localDate, locale: locale);
    final String amount = formatMoney(context, ref, t.amount);
    return MergeSemantics(
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(title, style: Theme.of(context).textTheme.titleSmall),
                Text(
                  l10n.autoTransactionMeta(t.accountName, date),
                  style: Theme.of(context).textTheme.bodySmall,
                ),
              ],
            ),
          ),
          const SizedBox(width: Insets.sm),
          Text(amount, style: Theme.of(context).textTheme.titleSmall),
        ],
      ),
    );
  }
}

/// The result of a preview: counts, then each matched transaction with
/// what would change, other effects and why some actions would be skipped.
class AutomationPreviewView extends StatelessWidget {
  /// Creates the view for [preview].
  const AutomationPreviewView({required this.preview, super.key});

  /// The preview.
  final AutomationPreviewDto preview;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final AutomationPreviewDto p = preview;
    final ThemeData theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Semantics(
          liveRegion: true,
          child: Text(
            l10n.autoPreviewCounts(p.scanned, p.matched, p.changed),
            style: theme.textTheme.titleSmall,
          ),
        ),
        const SizedBox(height: Insets.xs),
        Text(
          l10n.autoPreviewRange(
            LocalDates.displayRange(p.from, p.to, locale: locale),
          ),
          style: theme.textTheme.bodySmall,
        ),
        if (p.proposals > 0) ...<Widget>[
          const SizedBox(height: Insets.xs),
          Text(l10n.autoPreviewProposals(p.proposals)),
        ],
        if (p.matched == 0) ...<Widget>[
          const SizedBox(height: Insets.sm),
          Text(
            l10n.autoPreviewNoMatches,
            style: Theme.of(context).textTheme.bodyMedium?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ],
        for (final AutomationPreviewItemDto item in p.items)
          Padding(
            padding: const EdgeInsets.only(top: Insets.sm),
            child: Card(
              margin: EdgeInsets.zero,
              child: Padding(
                padding: const EdgeInsets.all(Insets.sm),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: <Widget>[
                    AutomationTransactionLine(transaction: item.transaction),
                    if (item.changes.isEmpty &&
                        item.effects.isEmpty &&
                        item.skipped.isEmpty)
                      _Line(
                        icon: Icons.remove_circle_outline,
                        text: l10n.autoPreviewNothingChanges,
                      ),
                    for (final AutomationChangeDto c in item.changes)
                      _Line(
                        icon: Icons.edit_outlined,
                        text: previewChangeText(l10n, c),
                      ),
                    for (final AutomationEffectDto e in item.effects)
                      _Line(
                        icon: Icons.outbox_outlined,
                        text: effectText(l10n, e),
                      ),
                    for (final AutomationSkipDto s in item.skipped)
                      _Line(
                        icon: Icons.block_outlined,
                        text: skipText(l10n, s),
                      ),
                  ],
                ),
              ),
            ),
          ),
        if (p.truncated) ...<Widget>[
          const SizedBox(height: Insets.sm),
          NoticeBanner(message: l10n.autoPreviewTruncated(p.items.length)),
        ],
      ],
    );
  }
}

class _Line extends StatelessWidget {
  const _Line({required this.icon, required this.text});

  final IconData icon;
  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: Insets.xs),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        ExcludeSemantics(child: Icon(icon, size: 18)),
        const SizedBox(width: Insets.sm),
        Expanded(child: Text(text)),
      ],
    ),
  );
}

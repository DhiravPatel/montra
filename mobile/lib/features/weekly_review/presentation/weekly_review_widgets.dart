import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_filter.dart';
import 'package:montra_mobile/features/weekly_review/domain/weekly_review_display.dart';

/// Opens a task's screen with its filter (the same as its web link).
void openReviewTask(BuildContext context, WeeklyReviewTask task) {
  final ({String location, ReviewNavigation how}) route = reviewTaskRoute(task);
  if (route.how == ReviewNavigation.go) {
    context.go(route.location);
  } else {
    context.push(route.location);
  }
}

/// One task: its name, live count and status in words, a link to the
/// screen and filter the count comes from, and "Not this week" (or undo).
/// A done task is ticked, with nothing to act on.
class ReviewTaskTile extends StatelessWidget {
  /// Creates the tile.
  const ReviewTaskTile({
    required this.task,
    required this.busy,
    required this.onSkip,
    required this.onUnskip,
    super.key,
  });

  /// The task.
  final WeeklyReviewTask task;

  /// Whether a change is being saved (buttons are disabled).
  final bool busy;

  /// Marks it "not this week".
  final VoidCallback onSkip;

  /// Undoes "not this week".
  final VoidCallback onUnskip;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final bool done = task.status == WeeklyReviewTaskStatus.done;
    final String title = reviewTaskTitle(l10n, task.code);
    final ({String text, StatusTone tone, IconData icon}) look =
        reviewStatusLook(l10n, task.status.json);
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.xs,
      ),
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: theme.colorScheme.surfaceContainerHighest,
          borderRadius: BorderRadius.circular(12),
        ),
        child: Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Icon(
                    done
                        ? Icons.check_circle_outline
                        : reviewTaskIcon(task.code),
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                  const SizedBox(width: Insets.sm),
                  Expanded(
                    child: Semantics(
                      header: true,
                      child: Text(title, style: theme.textTheme.titleSmall),
                    ),
                  ),
                  if (!done)
                    ExcludeSemantics(
                      child: Text(
                        '${task.count}',
                        style: theme.textTheme.titleLarge,
                      ),
                    ),
                ],
              ),
              const SizedBox(height: Insets.xs),
              Text(
                done
                    ? l10n.wrTaskDoneBody
                    : reviewTaskBody(l10n, task.code, task.count),
              ),
              const SizedBox(height: Insets.xs),
              StatusLabel(text: look.text, tone: look.tone, icon: look.icon),
              if (!done) ...<Widget>[
                const SizedBox(height: Insets.xs),
                Wrap(
                  spacing: Insets.sm,
                  runSpacing: Insets.xs,
                  children: <Widget>[
                    OutlinedButton.icon(
                      onPressed: () => openReviewTask(context, task),
                      icon: const Icon(Icons.arrow_forward),
                      label: Semantics(
                        label: l10n.wrTaskOpenFor(title),
                        excludeSemantics: true,
                        child: Text(l10n.wrTaskOpen),
                      ),
                    ),
                    if (task.status == WeeklyReviewTaskStatus.skipped)
                      TextButton(
                        onPressed: busy ? null : onUnskip,
                        child: Text(l10n.wrTaskUnskip),
                      )
                    else
                      TextButton(
                        onPressed: busy ? null : onSkip,
                        child: Text(l10n.wrTaskSkip),
                      ),
                  ],
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

/// "The week in numbers": per currency, spending and income against the
/// week before, the three largest categories and the largest transaction.
/// Shown in the app only, never in a notification.
class WeekNumbersSection extends StatelessWidget {
  /// Creates the section.
  const WeekNumbersSection({required this.numbers, super.key});

  /// The figures, exactly as sent.
  final WeekNumbers numbers;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodySmall?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    return SectionCard(
      title: l10n.wrNumbersTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(
            l10n.wrNumbersRange(
              LocalDates.displayRange(numbers.from, numbers.to, locale: locale),
              LocalDates.displayRange(
                numbers.previousFrom,
                numbers.previousTo,
                locale: locale,
              ),
            ),
            style: muted,
          ),
        ),
        if (numbers.currencies.isEmpty)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(l10n.wrNumbersEmpty),
          ),
        for (final WeekCurrencyNumbers c in numbers.currencies)
          _CurrencyNumbers(numbers: c),
        for (final WeekNumbersNoteCodesItem code in numbers.noteCodes)
          if (code != WeekNumbersNoteCodesItem.unrecognized)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text('• ${_note(l10n, code)}', style: muted),
            ),
      ],
    );
  }

  String _note(
    AppLocalizations l10n,
    WeekNumbersNoteCodesItem code,
  ) => switch (code) {
    WeekNumbersNoteCodesItem.postedOnly => l10n.wrNumbersNotePosted,
    WeekNumbersNoteCodesItem.excludesTransfersAdjustments =>
      l10n.wrNumbersNoteTransfers,
    WeekNumbersNoteCodesItem.refundsReduceSpending => l10n.wrNumbersNoteRefunds,
    WeekNumbersNoteCodesItem.currenciesSeparate => l10n.wrNumbersNoteCurrencies,
    WeekNumbersNoteCodesItem.unrecognized => '',
  };
}

class _CurrencyNumbers extends StatelessWidget {
  const _CurrencyNumbers({required this.numbers});

  final WeekCurrencyNumbers numbers;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ThemeData theme = Theme.of(context);
    final WeekLargestTransaction? largest = numbers.largestTransaction;
    Widget row(String label, Money money) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 2),
      child: Wrap(
        alignment: WrapAlignment.spaceBetween,
        spacing: Insets.sm,
        children: <Widget>[
          Text(label),
          MoneyText(money, label: label),
        ],
      ),
    );
    return Padding(
      padding: const EdgeInsets.all(Insets.md),
      child: DecoratedBox(
        key: ValueKey<String>('week-numbers-${numbers.currency}'),
        decoration: BoxDecoration(
          color: theme.colorScheme.surfaceContainerHighest,
          borderRadius: BorderRadius.circular(12),
        ),
        child: Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Semantics(
                header: true,
                child: Text(
                  numbers.currency,
                  style: theme.textTheme.labelLarge,
                ),
              ),
              row(l10n.wrNumbersSpending, numbers.spending),
              row(l10n.wrNumbersPreviousSpending, numbers.previousSpending),
              row(l10n.wrNumbersChange, numbers.spendingChange),
              row(l10n.wrNumbersIncome, numbers.income),
              row(l10n.wrNumbersPreviousIncome, numbers.previousIncome),
              row(l10n.wrNumbersChange, numbers.incomeChange),
              const SizedBox(height: Insets.sm),
              Semantics(
                header: true,
                child: Text(
                  l10n.wrNumbersTopCategories,
                  style: theme.textTheme.titleSmall,
                ),
              ),
              if (numbers.topCategories.isEmpty) Text(l10n.wrNumbersNoSpending),
              for (final WeekCategoryNumbers cat in numbers.topCategories)
                InkWell(
                  onTap: () => _openTransactions(context, cat.link),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(vertical: Insets.xs),
                    child: Wrap(
                      alignment: WrapAlignment.spaceBetween,
                      spacing: Insets.sm,
                      children: <Widget>[
                        Text(
                          cat.categoryId == null
                              ? l10n.wrNumbersUncategorized
                              : cat.name,
                          style: TextStyle(
                            decoration: TextDecoration.underline,
                            color: theme.colorScheme.primary,
                          ),
                        ),
                        MoneyText(cat.amount),
                      ],
                    ),
                  ),
                ),
              if (largest != null) ...<Widget>[
                const SizedBox(height: Insets.sm),
                Semantics(
                  header: true,
                  child: Text(
                    l10n.wrNumbersLargest,
                    style: theme.textTheme.titleSmall,
                  ),
                ),
                InkWell(
                  onTap: () => context.push(
                    AppRoutes.transactionDetail(largest.transactionId),
                  ),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(vertical: Insets.xs),
                    child: Wrap(
                      alignment: WrapAlignment.spaceBetween,
                      spacing: Insets.sm,
                      children: <Widget>[
                        Text(
                          largest.merchantName ??
                              largest.description ??
                              largest.categoryName ??
                              l10n.wrNumbersATransaction,
                          style: TextStyle(
                            decoration: TextDecoration.underline,
                            color: theme.colorScheme.primary,
                          ),
                        ),
                        MoneyText(largest.amount),
                        Text(
                          LocalDates.display(largest.localDate, locale: locale),
                        ),
                      ],
                    ),
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }

  void _openTransactions(BuildContext context, String link) {
    final Uri? uri = Uri.tryParse(link);
    if (uri == null || uri.path != AppRoutes.transactions) {
      return;
    }
    context.go(TransactionFilter.fromQuery(uri.queryParameters).toLocation());
  }
}

/// The optional private note (at most 1000 characters).
class ReviewNoteField extends StatelessWidget {
  /// Creates the field.
  const ReviewNoteField({
    required this.controller,
    this.errorText,
    this.enabled = true,
    super.key,
  });

  /// The text.
  final TextEditingController controller;

  /// The server's problem with the note, if any.
  final String? errorText;

  /// Whether it can be edited.
  final bool enabled;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return TextField(
      controller: controller,
      enabled: enabled,
      minLines: 3,
      maxLines: 6,
      maxLength: reviewNoteMax,
      decoration: InputDecoration(
        labelText: l10n.wrNoteLabel,
        helperText: l10n.wrNoteHelp,
        helperMaxLines: 3,
        errorText: errorText,
        errorMaxLines: 3,
      ),
    );
  }
}

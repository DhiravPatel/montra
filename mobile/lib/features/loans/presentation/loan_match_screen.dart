import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/loans/application/loans_providers.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';
import 'package:montra_mobile/features/loans/presentation/loans_widgets.dart';

/// "Match past EMIs": for installments not paid yet, the person's
/// transactions that look like the EMI (paid into the loan's account or
/// naming the lender, within ±1 % and ±5 days), each with why it is
/// suggested. The person confirms "This is EMI #n"; nothing is linked
/// without that, and no balance ever changes.
class LoanMatchScreen extends ConsumerWidget {
  /// Creates the screen for [loanId].
  const LoanMatchScreen({required this.loanId, super.key});

  /// The loan.
  final String loanId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<LoanSuggestions> value = ref.watch(
      loanSuggestionsProvider(loanId),
    );
    // Kept alive so links send the loan's displayed version.
    ref.watch(loanProvider(loanId));
    return Scaffold(
      appBar: AppBar(title: Text(l10n.loansMatchTitle)),
      body: LoanValueView<LoanSuggestions>(
        value: value,
        onRetry: () => ref.invalidate(loanSuggestionsProvider(loanId)),
        loadingLabel: l10n.loansMatchLoading,
        data: (LoanSuggestions s) {
          final List<LoanSuggestion> withCandidates = <LoanSuggestion>[
            for (final LoanSuggestion x in s.suggestions)
              if (x.candidates.isNotEmpty) x,
          ];
          return ListView(
            padding: const EdgeInsets.fromLTRB(
              Insets.sm,
              Insets.sm,
              Insets.sm,
              Insets.xl,
            ),
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.all(Insets.sm),
                child: Text(
                  s.ruleCode ==
                          LoanSuggestionsRuleCode.sameAccountOrPayee1pct5days
                      ? l10n.loansMatchRule
                      : s.rule,
                ),
              ),
              if (withCandidates.isEmpty)
                MessageStateView(
                  icon: Icons.search_off_outlined,
                  title: l10n.loansMatchEmptyTitle,
                  body: l10n.loansMatchEmptyBody,
                ),
              for (final LoanSuggestion x in withCandidates)
                _Suggestion(loanId: loanId, suggestion: x),
            ],
          );
        },
      ),
    );
  }
}

class _Suggestion extends ConsumerWidget {
  const _Suggestion({required this.loanId, required this.suggestion});

  final String loanId;
  final LoanSuggestion suggestion;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String numbers = numberLocaleOf(context, ref);
    final LoanSuggestion x = suggestion;
    return SectionCard(
      title: l10n.loansRowTitle(
        x.installmentNumber,
        LocalDates.display(x.dueOn, locale: locale),
      ),
      trailing: InstallmentStatusChip(x.status.json),
      children: <Widget>[
        DetailRow(label: l10n.loansMatchDue, child: MoneyText(x.amount)),
        if (x.remaining.amountMinor != x.amount.amountMinor)
          DetailRow(
            label: l10n.loansMatchRemaining,
            child: MoneyText(x.remaining),
          ),
        for (final LoanCandidate c in x.candidates)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.sm,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(
                  c.merchantName ?? c.description ?? l10n.loansLinkedPayment,
                  style: Theme.of(context).textTheme.titleSmall,
                ),
                Text(
                  <String>[
                    LocalDates.display(c.localDate, locale: locale),
                    formatMoneyText(c.amount, numbers),
                    c.accountName,
                  ].join(' · '),
                ),
                Text(
                  l10n.loansMatchWhy(
                    c.reasons
                        .map(
                          (LoanCandidateReasonsItem r) =>
                              candidateReasonLabel(l10n, r),
                        )
                        .join(', '),
                    _days(l10n, c.daysOff),
                    _bp(c.amountOffBp),
                  ),
                  style: Theme.of(context).textTheme.bodySmall,
                ),
                const SizedBox(height: Insets.xs),
                FilledButton.tonal(
                  onPressed: () => _confirm(context, ref, c),
                  child: Text(l10n.loansThisIsEmi(x.installmentNumber)),
                ),
              ],
            ),
          ),
      ],
    );
  }

  static String _days(AppLocalizations l10n, int days) => days == 0
      ? l10n.loansMatchOnDay
      : days < 0
      ? l10n.loansMatchDaysBefore(-days)
      : l10n.loansMatchDaysAfter(days);

  /// Basis points as a percent with two decimals (integer arithmetic).
  static String _bp(int bp) {
    final int v = bp.abs();
    return '${v ~/ 100}.${(v % 100).toString().padLeft(2, '0')} %';
  }

  Future<void> _confirm(
    BuildContext context,
    WidgetRef ref,
    LoanCandidate c,
  ) async {
    final AppLocalizations l10n = context.l10n;
    await ref.read(loanProvider(loanId).future);
    if (!context.mounted) {
      return;
    }
    await runLoanAction(
      context,
      ref,
      loanId,
      () => ref.read(loanProvider(loanId).notifier).link(<LoanLinkInput>[
        LoanLinkInput(
          installmentNumber: suggestion.installmentNumber,
          transactionId: c.transactionId,
          source: LoanLinkInputSource.suggestion,
        ),
      ], key: Idempotency.generateKey()),
      done: l10n.loansLinked(suggestion.installmentNumber),
    );
  }
}

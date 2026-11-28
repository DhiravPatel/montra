import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/formatting/money_formatter.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart' show exponentFor;
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/claims/application/claims_providers.dart';
import 'package:montra_mobile/features/claims/domain/claims_display.dart';

/// "Owed by employers": approved and unpaid plus submitted claims per payer
/// and currency (never added across currencies). Recorded, not guaranteed.
class OwedByEmployersCard extends ConsumerWidget {
  /// Creates the card; [title] overrides the heading (the dashboard widget).
  const OwedByEmployersCard({this.title, this.trailing, super.key});

  /// Heading.
  final String? title;

  /// Widget next to the heading.
  final Widget? trailing;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<ClaimsSummaryDto> summary = ref.watch(
      claimsSummaryProvider,
    );
    final ClaimsSummaryDto? s = summary.value;
    final List<Widget> children;
    if (s == null) {
      children = <Widget>[
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: summary.hasError && !summary.isLoading
              ? Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(describeError(l10n, summary.error!)),
                    TextButton(
                      onPressed: () => ref.invalidate(claimsSummaryProvider),
                      child: Text(l10n.actionRetry),
                    ),
                  ],
                )
              : Semantics(
                  label: l10n.loadingLabel,
                  child: const LinearProgressIndicator(),
                ),
        ),
      ];
    } else {
      children = <Widget>[
        if (s.owed.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              l10n.claimsOwedEmpty,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        for (final ClaimOwedByPayer o in s.owed) ...<Widget>[
          DetailRow(
            label: '${o.payerName} · ${l10n.claimsOwedApproved}',
            child: MoneyText(o.approvedUnpaid),
          ),
          DetailRow(
            label: '${o.payerName} · ${l10n.claimsOwedSubmitted}',
            child: MoneyText(o.submitted),
          ),
          DetailRow(
            label: '${o.payerName} · ${l10n.claimsOwedTotal}',
            child: MoneyText(
              o.total,
              style: Theme.of(context).textTheme.titleMedium,
            ),
          ),
        ],
        // Per currency (never added across currencies); the per-payer
        // total already says it when there is one payer and currency.
        if (s.owed.length > 1)
          for (final ClaimOwedTotal t in s.totals)
            DetailRow(
              label: '${l10n.claimsOwedTotal} · ${t.currency}',
              child: MoneyText(
                t.total,
                style: Theme.of(context).textTheme.titleMedium,
              ),
            ),
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: Insets.md,
            vertical: Insets.xs,
          ),
          child: Text(
            <String>[
              l10n.claimsOpenCount(s.counts.open),
              if (s.oldestWaitingDays != null)
                l10n.claimsOldest(s.oldestWaitingDays!),
              l10n.claimsOwedLabel,
            ].join(' · '),
            style: Theme.of(context).textTheme.bodySmall?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ),
      ];
    }
    return SectionCard(
      title: title ?? l10n.claimsOwedTitle,
      trailing: trailing,
      children: children,
    );
  }
}

/// "≈ 830.00 INR at 83.00" for an expense in another currency once its
/// [rate] is valid (a preview: the server stores and shows the result).
String? claimRatePreview(
  BuildContext context,
  WidgetRef ref,
  ReimbursableExpenseDto e,
  String currency,
  String rate,
) {
  final String r = rate.trim();
  if (!RegExp(r'^[A-Z]{3}$').hasMatch(currency)) {
    return null;
  }
  final String? amount = previewClaimAmount(
    e.amount.amount,
    r,
    exponentFor(currency),
  );
  if (amount == null) {
    return null;
  }
  String text;
  try {
    text = MoneyFormatter.formatAmount(
      amount,
      currency,
      locale: numberLocaleOf(context, ref),
    );
  } on FormatException {
    text = '$amount $currency';
  }
  return context.l10n.claimsRateConverted(text, r);
}

/// One unclaimed reimbursable expense in the builder and the add-expenses
/// screen: a checkbox by hand, a plain row in a date-range preview.
class ClaimExpenseRow extends StatelessWidget {
  /// Creates the row.
  const ClaimExpenseRow({
    required this.expense,
    required this.locale,
    required this.selectable,
    required this.selected,
    required this.converted,
    required this.onChanged,
    super.key,
  });

  /// The expense.
  final ReimbursableExpenseDto expense;

  /// Locale for the date.
  final String locale;

  /// Whether it can be ticked (by hand) or is only listed (date range).
  final bool selectable;

  /// Whether it is ticked.
  final bool selected;

  /// The converted preview for another currency, if any.
  final String? converted;

  /// Ticked or unticked.
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    final ReimbursableExpenseDto e = expense;
    final String date = LocalDates.display(e.localDate, locale: locale);
    final Widget subtitle = Text(
      <String>[
        date,
        if (e.category != null) e.category!.name,
        if (e.merchantName != null && e.description != null) e.merchantName!,
        ?converted,
      ].join(' · '),
    );
    final Widget title = Text(e.description ?? e.merchantName ?? date);
    if (!selectable) {
      return ListTile(
        title: title,
        subtitle: subtitle,
        trailing: ConstrainedBox(
          constraints: BoxConstraints(
            maxWidth: MediaQuery.sizeOf(context).width * 0.4,
          ),
          child: MoneyText(
            e.amount,
            style: Theme.of(context).textTheme.titleMedium,
            textAlign: TextAlign.end,
          ),
        ),
      );
    }
    return CheckboxListTile(
      value: selected,
      title: title,
      subtitle: subtitle,
      secondary: MoneyText(e.amount),
      onChanged: (bool? v) => onChanged(v ?? false),
    );
  }
}

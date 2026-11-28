import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/loans/application/loans_providers.dart';
import 'package:montra_mobile/features/loans/presentation/loans_widgets.dart';

/// The Home widget `loans` (`GET /loans/summary`): what the schedules say
/// is owed and the monthly EMIs per currency (never added together), the
/// next EMI, overdue and due-soon counts and the debt-free date by
/// schedule. Has its own loading, empty and error states.
class LoansDashboardCard extends ConsumerWidget {
  /// Creates the card; [title] is the widget's name.
  const LoansDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final AsyncValue<LoansSummary> summary = ref.watch(loansSummaryProvider);
    final LoansSummary? s = summary.value;
    final Widget body;
    if (s == null) {
      body = summary.hasError && !summary.isLoading
          ? Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(describeError(l10n, summary.error!)),
                  TextButton(
                    onPressed: () => ref.invalidate(loansSummaryProvider),
                    child: Text(l10n.actionRetry),
                  ),
                ],
              ),
            )
          : Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Semantics(
                label: l10n.loadingLabel,
                child: const LinearProgressIndicator(),
              ),
            );
    } else if (s.activeCount == 0) {
      body = Padding(
        padding: const EdgeInsets.fromLTRB(
          Insets.md,
          Insets.xs,
          Insets.md,
          Insets.md,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.loansWidgetEmpty),
            const SizedBox(height: Insets.sm),
            OutlinedButton.icon(
              onPressed: () => context.push(AppRoutes.loansNew),
              icon: const Icon(Icons.add),
              label: Text(l10n.loansAdd),
            ),
          ],
        ),
      );
    } else {
      final LoansNextEmi? next = s.nextEmi;
      body = Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              <String>[
                l10n.loansWidgetActive(s.activeCount),
                if (s.overdueCount > 0) l10n.loansWidgetOverdue(s.overdueCount),
                if (s.dueSoonCount > 0) l10n.loansWidgetDueSoon(s.dueSoonCount),
              ].join(' · '),
            ),
          ),
          DetailRow(
            label: l10n.loansOutstandingLabel,
            child: MoneyLines(s.outstanding),
          ),
          DetailRow(
            label: l10n.loansMonthlyEmiLabel,
            child: MoneyLines(s.monthlyEmi),
          ),
          if (next != null)
            DetailRow(
              label: l10n.loansWidgetNext(next.lenderLabel, next.number),
              child: Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  Text(LocalDates.display(next.dueOn, locale: locale)),
                  MoneyText(next.amount),
                  InstallmentStatusChip(next.status.json),
                ],
              ),
              onTap: () => context.push(AppRoutes.loan(next.loanId)),
            ),
          for (final LoansDebtFree d in s.debtFree)
            DetailRow(
              label: l10n.loansDebtFreeIn(d.currency),
              value: LocalDates.display(d.endOn, locale: locale),
            ),
        ],
      );
    }
    return SectionCard(
      title: title,
      trailing: TextButton(
        onPressed: () => context.push(AppRoutes.loans),
        child: Text(l10n.actionSeeAll, semanticsLabel: l10n.loansWidgetOpen),
      ),
      children: <Widget>[body],
    );
  }
}

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/loans/application/loans_providers.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';
import 'package:montra_mobile/features/loans/presentation/explained_figure.dart';
import 'package:montra_mobile/features/loans/presentation/loans_widgets.dart';

/// A loan's timeline, newest first: created, terms changed, events
/// recorded, planned, confirmed and voided, payments linked and unlinked,
/// lender tables, archived, closed and reopened.
class LoanTimelineScreen extends ConsumerWidget {
  /// Creates the screen for [loanId].
  const LoanTimelineScreen({required this.loanId, super.key});

  /// The loan.
  final String loanId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return Scaffold(
      appBar: AppBar(title: Text(l10n.loansTimelineTitle)),
      body: LoanValueView<List<LoanTimelineEntry>>(
        value: ref.watch(loanTimelineProvider(loanId)),
        onRetry: () => ref.invalidate(loanTimelineProvider(loanId)),
        loadingLabel: l10n.loansTimelineLoading,
        isEmpty: (List<LoanTimelineEntry> list) => list.isEmpty,
        empty: MessageStateView(
          icon: Icons.history,
          title: l10n.loansTimelineEmpty,
        ),
        data: (List<LoanTimelineEntry> list) => ListView.separated(
          padding: const EdgeInsets.symmetric(vertical: Insets.sm),
          itemCount: list.length,
          separatorBuilder: (_, _) => const Divider(height: 1),
          itemBuilder: (BuildContext context, int i) {
            final LoanTimelineEntry e = list[i];
            return ListTile(
              leading: const ExcludeSemantics(
                child: Icon(Icons.circle, size: 10),
              ),
              title: Text(timelineText(l10n, e)),
              subtitle: Text(
                formatDateTime(e.createdAt.toLocal(), locale: locale),
              ),
            );
          },
        ),
      ),
    );
  }
}

/// Interest and principal per Indian financial year (April–March),
/// scheduled and paid. The Tax Saver reads the same figures; Montra makes
/// no claim about what is deductible.
class LoanYearsScreen extends ConsumerWidget {
  /// Creates the screen for [loanId].
  const LoanYearsScreen({required this.loanId, super.key});

  /// The loan.
  final String loanId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return Scaffold(
      appBar: AppBar(title: Text(l10n.loansYearsTitle)),
      body: LoanValueView<LoanFinancialYears>(
        value: ref.watch(loanFinancialYearsProvider(loanId)),
        onRetry: () => ref.invalidate(loanFinancialYearsProvider(loanId)),
        loadingLabel: l10n.loansYearsLoading,
        isEmpty: (LoanFinancialYears y) => y.years.isEmpty,
        empty: MessageStateView(
          icon: Icons.receipt_long_outlined,
          title: l10n.loansYearsEmpty,
        ),
        data: (LoanFinancialYears y) => ListView(
          padding: const EdgeInsets.fromLTRB(
            Insets.sm,
            Insets.sm,
            Insets.sm,
            Insets.xl,
          ),
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.all(Insets.sm),
              child: Text(l10n.loansYearsIntro),
            ),
            for (final LoanFinancialYear f in y.years)
              SectionCard(
                title: l10n.loansYearTitle(f.fy),
                children: <Widget>[
                  DetailRow(
                    label: l10n.loansYearRange,
                    value: LocalDates.displayRange(
                      f.from,
                      f.to,
                      locale: locale,
                    ),
                  ),
                  DetailRow(
                    label: l10n.loansInstallmentsLabel,
                    value: l10n.loansInstallmentsValue(
                      f.paidInstallments,
                      f.installments,
                    ),
                  ),
                  ExplainedFigure(
                    label: l10n.loansYearInterestPaid,
                    money: f.interestPaid,
                    math: mathOf(
                      l10n,
                      y.explanations,
                      LoanExplanationFigure.fyInterest,
                    ),
                  ),
                  ExplainedFigure(
                    label: l10n.loansYearPrincipalPaid,
                    money: f.principalPaid,
                    math: mathOf(
                      l10n,
                      y.explanations,
                      LoanExplanationFigure.fyPrincipal,
                    ),
                  ),
                  ExplainedFigure(
                    label: l10n.loansYearInterestScheduled,
                    money: f.interestScheduled,
                  ),
                  ExplainedFigure(
                    label: l10n.loansYearPrincipalScheduled,
                    money: f.principalScheduled,
                  ),
                  if (f.charges.amountMinor != 0)
                    ExplainedFigure(
                      label: l10n.loansChargesLabel,
                      money: f.charges,
                    ),
                ],
              ),
            Padding(
              padding: const EdgeInsets.all(Insets.sm),
              child: Text(
                l10n.loansYearsNotTaxAdvice,
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

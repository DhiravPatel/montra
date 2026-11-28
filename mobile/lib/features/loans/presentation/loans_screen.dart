import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/loans/application/loans_providers.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';
import 'package:montra_mobile/features/loans/presentation/loans_widgets.dart';

/// Loans: what the schedules say is owed per currency (never added
/// together), the monthly EMIs, the debt-free date by schedule, and every
/// loan with its next EMI. Filters: active, closed, archived, all.
/// [initialFilter] is a `status` value (`/loans?status=`).
class LoansScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const LoansScreen({this.initialFilter, super.key});

  /// The filter to open.
  final String? initialFilter;

  @override
  ConsumerState<LoansScreen> createState() => _LoansScreenState();
}

class _LoansScreenState extends ConsumerState<LoansScreen> {
  late LoansFilter _filter =
      LoansFilter.of(widget.initialFilter) ?? LoansFilter.active;

  Future<void> _refresh() async {
    ref
      ..invalidate(loansListProvider(_filter.wire))
      ..invalidate(loansSummaryProvider);
    try {
      await ref.read(loansListProvider(_filter.wire).future);
    } on Object {
      // Shown by the list state.
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<Loan>> loans = ref.watch(
      loansListProvider(_filter.wire),
    );
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.loansTitle),
        actions: <Widget>[
          IconButton(
            tooltip: l10n.loansPlannerTitle,
            icon: const Icon(Icons.route_outlined),
            onPressed: () => context.push(AppRoutes.loansPlanner),
          ),
        ],
      ),
      floatingActionButton: FloatingActionButton.extended(
        heroTag: null,
        onPressed: () => context.push(AppRoutes.loansNew),
        icon: const Icon(Icons.add),
        label: Text(l10n.loansAdd),
      ),
      body: RefreshIndicator(
        onRefresh: _refresh,
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.only(bottom: 96),
          children: <Widget>[
            const _SummaryHeader(),
            SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(
                horizontal: Insets.md,
                vertical: Insets.sm,
              ),
              child: Semantics(
                container: true,
                label: l10n.loansFilterLabel,
                child: Row(
                  children: <Widget>[
                    for (final LoansFilter f in LoansFilter.values)
                      Padding(
                        padding: const EdgeInsetsDirectional.only(
                          end: Insets.sm,
                        ),
                        child: ChoiceChip(
                          label: Text(loansFilterLabel(l10n, f)),
                          selected: _filter == f,
                          onSelected: (_) => setState(() => _filter = f),
                        ),
                      ),
                  ],
                ),
              ),
            ),
            AsyncValueView<List<Loan>>(
              value: loans,
              onRetry: _refresh,
              loadingLabel: l10n.loansLoading,
              isEmpty: (List<Loan> list) => list.isEmpty,
              empty: Padding(
                padding: const EdgeInsets.only(top: Insets.lg),
                child: _Empty(filter: _filter),
              ),
              data: (List<Loan> list) => Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: <Widget>[
                    for (final Loan loan in list)
                      Padding(
                        padding: const EdgeInsets.only(
                          bottom: Insets.sm + Insets.xs,
                        ),
                        child: LoanTile(
                          loan: loan,
                          onTap: () => context.push(AppRoutes.loan(loan.id)),
                        ),
                      ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Outstanding and monthly EMIs per currency and the debt-free date by
/// schedule (from the dashboard widget's answer). Hidden while it loads or
/// when there are no open loans; its failure never blocks the list.
class _SummaryHeader extends ConsumerWidget {
  const _SummaryHeader();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final LoansSummary? s = ref.watch(loansSummaryProvider).value;
    if (s == null || s.activeCount == 0) {
      return const SizedBox.shrink();
    }
    final ThemeData theme = Theme.of(context);
    final Set<String> shown = <String>{
      for (final Money m in s.outstanding) m.currency,
    };
    // Figures in a currency with nothing outstanding keep their plain rows.
    final List<Money> otherEmis = <Money>[
      for (final Money m in s.monthlyEmi)
        if (!shown.contains(m.currency)) m,
    ];
    final List<LoansDebtFree> otherDebtFree = <LoansDebtFree>[
      for (final LoansDebtFree d in s.debtFree)
        if (!shown.contains(d.currency)) d,
    ];
    return Padding(
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.sm, Insets.md, 0),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          for (final Money owed in s.outstanding)
            Padding(
              padding: const EdgeInsets.only(bottom: Insets.sm + Insets.xs),
              child: HeroSurface(
                child: _OutstandingHero(
                  outstanding: owed,
                  monthlyEmi: <Money>[
                    for (final Money m in s.monthlyEmi)
                      if (m.currency == owed.currency) m,
                  ],
                  debtFree: <LoansDebtFree>[
                    for (final LoansDebtFree d in s.debtFree)
                      if (d.currency == owed.currency) d,
                  ],
                ),
              ),
            ),
          if (s.outstanding.isEmpty ||
              otherEmis.isNotEmpty ||
              otherDebtFree.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(bottom: Insets.sm + Insets.xs),
              child: SectionCard(
                children: <Widget>[
                  if (s.outstanding.isEmpty)
                    DetailRow(
                      label: l10n.loansOutstandingLabel,
                      child: MoneyLines(s.outstanding),
                    ),
                  if (s.outstanding.isEmpty || otherEmis.isNotEmpty)
                    DetailRow(
                      label: l10n.loansMonthlyEmiLabel,
                      child: MoneyLines(otherEmis),
                    ),
                  for (final LoansDebtFree d in otherDebtFree)
                    DetailRow(
                      label: l10n.loansDebtFreeIn(d.currency),
                      value: LocalDates.display(d.endOn, locale: locale),
                    ),
                ],
              ),
            ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.xs),
            child: Text(
              l10n.loansNeverAdded,
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// One currency's schedules on the hero surface: what is owed as the
/// headline, then the monthly EMIs and the debt-free date by schedule. A
/// widget of its own so the theme it reads is the hero's.
class _OutstandingHero extends StatelessWidget {
  const _OutstandingHero({
    required this.outstanding,
    required this.monthlyEmi,
    required this.debtFree,
  });

  final Money outstanding;
  final List<Money> monthlyEmi;
  final List<LoansDebtFree> debtFree;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        MergeSemantics(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(l10n.loansOutstandingLabel, style: muted),
              const SizedBox(height: Insets.xs),
              MoneyText(outstanding, style: theme.textTheme.headlineLarge),
            ],
          ),
        ),
        if (monthlyEmi.isNotEmpty || debtFree.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          const Divider(),
          const SizedBox(height: Insets.md),
          Wrap(
            spacing: Insets.xl,
            runSpacing: Insets.sm + Insets.xs,
            children: <Widget>[
              for (final Money emi in monthlyEmi)
                MergeSemantics(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(l10n.loansMonthlyEmiLabel, style: muted),
                      const SizedBox(height: Insets.xs),
                      MoneyText(emi, style: theme.textTheme.titleMedium),
                    ],
                  ),
                ),
              for (final LoansDebtFree d in debtFree)
                Semantics(
                  label:
                      '${l10n.loansDebtFreeIn(d.currency)}: '
                      '${LocalDates.display(d.endOn, locale: locale)}',
                  excludeSemantics: true,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(l10n.loansDebtFreeIn(d.currency), style: muted),
                      const SizedBox(height: Insets.xs),
                      Text(
                        LocalDates.display(d.endOn, locale: locale),
                        style: theme.textTheme.titleMedium,
                      ),
                    ],
                  ),
                ),
            ],
          ),
        ],
      ],
    );
  }
}

class _Empty extends StatelessWidget {
  const _Empty({required this.filter});

  final LoansFilter filter;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final (String title, String body) = switch (filter) {
      LoansFilter.active ||
      LoansFilter.all => (l10n.loansEmptyTitle, l10n.loansEmptyBody),
      LoansFilter.closed => (
        l10n.loansEmptyClosedTitle,
        l10n.loansEmptyClosedBody,
      ),
      LoansFilter.archived => (
        l10n.loansEmptyArchivedTitle,
        l10n.loansEmptyArchivedBody,
      ),
    };
    return MessageStateView(
      icon: Icons.account_balance_outlined,
      title: title,
      body: body,
      action: filter == LoansFilter.active || filter == LoansFilter.all
          ? FilledButton.icon(
              onPressed: () => context.push(AppRoutes.loansNew),
              icon: const Icon(Icons.add),
              label: Text(l10n.loansAddFirst),
            )
          : null,
    );
  }
}

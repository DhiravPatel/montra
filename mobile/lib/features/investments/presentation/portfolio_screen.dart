import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/investments/application/investments_providers.dart';
import 'package:montra_mobile/features/investments/data/investments_api.dart';
import 'package:montra_mobile/features/investments/domain/investments_display.dart';
import 'package:montra_mobile/features/investments/presentation/investments_widgets.dart';

/// Portfolio overview (WAVE3 §3.5): value, gain and XIRR per currency
/// (never added together), allocation by type and by currency as text
/// with bars, stale values, maturities and the holdings. Values are the
/// ones the person entered; there are no feeds. Not advice.
class PortfolioScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const PortfolioScreen({super.key});

  @override
  ConsumerState<PortfolioScreen> createState() => _PortfolioScreenState();
}

class _PortfolioScreenState extends ConsumerState<PortfolioScreen> {
  /// The converted total's currency (`''` = none).
  String _display = '';

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<Portfolio> portfolio = ref.watch(
      portfolioProvider(_display),
    );
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.invTitle),
        actions: <Widget>[
          IconButton(
            tooltip: l10n.invNetWorthTitle,
            icon: const Icon(Icons.show_chart),
            onPressed: () => context.push(AppRoutes.netWorth),
          ),
        ],
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () => context.push(AppRoutes.investmentsNew),
        icon: const Icon(Icons.add),
        label: Text(l10n.invAdd),
      ),
      body: AsyncValueView<Portfolio>(
        value: portfolio,
        onRetry: () => ref.invalidate(portfolioProvider(_display)),
        isEmpty: (Portfolio p) => p.holdings.isEmpty,
        empty: MessageStateView(
          icon: Icons.show_chart,
          title: l10n.invEmptyTitle,
          body: l10n.invEmptyBody,
        ),
        data: (Portfolio p) => _PortfolioBody(
          portfolio: p,
          display: _display,
          onDisplay: (String code) => setState(() => _display = code),
        ),
      ),
    );
  }
}

class _PortfolioBody extends ConsumerWidget {
  const _PortfolioBody({
    required this.portfolio,
    required this.display,
    required this.onDisplay,
  });

  final Portfolio portfolio;
  final String display;
  final ValueChanged<String> onDisplay;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ThemeData theme = Theme.of(context);
    final TextStyle? note = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    const Widget gap = SizedBox(height: Insets.md);
    return ScrollableContent(
      children: <Widget>[
        for (final PortfolioCurrency c in portfolio.currencies) ...<Widget>[
          SectionCard(
            title: l10n.invInCurrency(c.currency),
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  Insets.md,
                  Insets.sm,
                  Insets.md,
                  Insets.md,
                ),
                child: HeroSurface(
                  child: ValueHero(
                    value: c.value,
                    netInvested: c.netInvested,
                    gain: c.gain,
                  ),
                ),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: XirrView(xirr: c.xirr),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  Insets.md,
                  Insets.sm,
                  Insets.md,
                  Insets.sm,
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: <Widget>[
                    SectionHeading(l10n.invAllocationByType),
                    const SizedBox(height: Insets.xs),
                    for (final PortfolioTypeShare s in c.byType)
                      if (s.value.amountMinor > 0)
                        ShareBar(
                          label: holdingTypeLabel(l10n, s.holdingType.json),
                          value: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: <Widget>[
                              MoneyText(s.value),
                              Text(' · ${s.sharePercent} %'),
                            ],
                          ),
                          fraction: s.shareBasisPoints / 10000,
                        ),
                  ],
                ),
              ),
            ],
          ),
          gap,
        ],
        SectionCard(
          title: l10n.invAllocationByCurrency,
          children: <Widget>[
            for (final PortfolioCurrencyShare s in portfolio.byCurrency)
              DetailRow(
                label: s.currency,
                child: MoneyText(s.value, style: theme.textTheme.titleMedium),
              ),
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: Insets.md,
                vertical: Insets.xs,
              ),
              child: Text(l10n.invCurrenciesSeparate, style: note),
            ),
            DisplayCurrencyTile(display: display, onChanged: onDisplay),
            if (display.isNotEmpty && portfolio.converted != null)
              ConvertedView(converted: portfolio.converted!),
          ],
        ),
        gap,
        if (portfolio.maturities.isNotEmpty) ...<Widget>[
          SectionCard(
            title: l10n.invMaturities,
            children: <Widget>[
              for (final PortfolioMaturity m in portfolio.maturities)
                ListTile(
                  title: Text(m.label),
                  subtitle: Text(
                    <String>[
                      holdingTypeLabel(l10n, m.holdingType.json),
                      if (m.daysLeft <= 0)
                        '${l10n.invMaturityDueNow} '
                            '(${LocalDates.display(m.date, locale: locale)})'
                      else
                        l10n.invMaturityInDays(
                          m.daysLeft,
                          LocalDates.display(m.date, locale: locale),
                        ),
                      if (m.basis == PortfolioMaturityBasis.bank)
                        l10n.invAsPerBank
                      else if (m.basis == PortfolioMaturityBasis.terms)
                        l10n.invAsPerTerms,
                    ].join(' · '),
                  ),
                  trailing: m.value == null
                      ? null
                      : ConstrainedBox(
                          constraints: BoxConstraints(
                            maxWidth: MediaQuery.sizeOf(context).width * 0.4,
                          ),
                          child: MoneyText(
                            m.value!,
                            style: theme.textTheme.titleMedium,
                            textAlign: TextAlign.end,
                          ),
                        ),
                  onTap: () => context.push(AppRoutes.holding(m.holdingId)),
                ),
            ],
          ),
          gap,
        ],
        if (portfolio.stale.isNotEmpty) ...<Widget>[
          SectionCard(
            title: l10n.invStaleTitle,
            children: <Widget>[
              for (final PortfolioStale s in portfolio.stale)
                ListTile(
                  title: Text(s.label),
                  subtitle: Text(
                    l10n.invStaleLine(
                      LocalDates.display(s.asOf, locale: locale),
                      s.daysOld,
                    ),
                  ),
                  onTap: () => context.push(AppRoutes.holding(s.holdingId)),
                ),
            ],
          ),
          gap,
        ],
        SectionCard(
          title: l10n.invHoldingsTitle,
          children: <Widget>[
            for (final HoldingDto h in portfolio.holdings)
              HoldingTile(holding: h),
          ],
        ),
        const _ReminderSetting(),
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(l10n.invNotAdvice, style: note),
        ),
      ],
    );
  }
}

/// One holding in a list: label, type, value with its date or "at cost",
/// a stale badge, and the gain.
class HoldingTile extends StatelessWidget {
  /// Creates the tile.
  const HoldingTile({required this.holding, super.key});

  /// The holding.
  final HoldingDto holding;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final HoldingValueDto v = holding.value;
    final String valueNote =
        v.source == HoldingValueDtoSource.recorded && v.asOf != null
        ? l10n.invValueAsOf(LocalDates.display(v.asOf!, locale: locale))
        : l10n.invValueAtCost;
    return ListTile(
      title: Text(holding.label),
      subtitle: Text(
        <String>[
          holdingTypeLabel(l10n, holding.holdingType.json),
          valueNote,
          if (v.stale) l10n.invStale,
        ].join(' · '),
      ),
      trailing: ConstrainedBox(
        constraints: BoxConstraints(
          maxWidth: MediaQuery.sizeOf(context).width * 0.4,
        ),
        child: MoneyText(
          v.amount,
          style: Theme.of(context).textTheme.titleMedium,
          textAlign: TextAlign.end,
        ),
      ),
      onTap: () => context.push(AppRoutes.holding(holding.id)),
    );
  }
}

class _ReminderSetting extends ConsumerWidget {
  const _ReminderSetting();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final InvestmentSettings? s = ref.watch(investmentSettingsProvider).value;
    if (s == null) {
      return const SizedBox.shrink();
    }
    return SwitchListTile(
      title: Text(l10n.invReminderSetting),
      subtitle: Text(l10n.invReminderHelp),
      value: s.valueReminder,
      onChanged: (bool on) async {
        try {
          await ref
              .read(investmentsApiProvider)
              .saveSettings(valueReminder: on, version: s.version);
        } on Object catch (error) {
          if (context.mounted) {
            showSnack(context, investmentsErrorText(l10n, error));
          }
        }
        ref.invalidate(investmentSettingsProvider);
      },
    );
  }
}

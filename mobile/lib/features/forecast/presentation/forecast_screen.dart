import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/forecast/application/forecast_providers.dart';
import 'package:montra_mobile/features/forecast/domain/forecast_display.dart';
import 'package:montra_mobile/features/forecast/presentation/forecast_widgets.dart';
import 'package:montra_mobile/features/forecast/presentation/what_if_item_sheet.dart';

/// Cash-flow forecast (WAVE4 §1): safe to spend per currency with its
/// formula, the projected balance of each account with its buffer (chart
/// and day-by-day table), low days and stretches, every counted item by
/// week (each can be switched off in a what-if that is never saved), the
/// excluded items with their reasons and how the forecast is built.
class ForecastScreen extends ConsumerWidget {
  /// Creates the screen.
  const ForecastScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CashForecast> forecast = ref.watch(forecastProvider);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.forecastTitle),
        actions: <Widget>[
          IconButton(
            tooltip: l10n.forecastPlannedTitle,
            icon: const Icon(Icons.event_note_outlined),
            onPressed: () => context.push(AppRoutes.forecastPlanned),
          ),
          IconButton(
            tooltip: l10n.forecastSettingsTitle,
            icon: const Icon(Icons.tune),
            onPressed: () => context.push(AppRoutes.forecastSettings),
          ),
        ],
      ),
      body: AsyncValueView<CashForecast>(
        value: forecast,
        onRetry: () => ref.invalidate(forecastProvider),
        isEmpty: (CashForecast f) => !f.hasAccounts,
        empty: MessageStateView(
          icon: Icons.account_balance_wallet_outlined,
          title: l10n.forecastEmptyTitle,
          body: l10n.forecastEmptyBody,
          action: FilledButton(
            onPressed: () => context.push(AppRoutes.accounts),
            child: Text(l10n.forecastEmptyAction),
          ),
        ),
        data: (CashForecast f) => _ForecastBody(forecast: f),
      ),
    );
  }
}

class _ForecastBody extends ConsumerStatefulWidget {
  const _ForecastBody({required this.forecast});

  final CashForecast forecast;

  @override
  ConsumerState<_ForecastBody> createState() => _ForecastBodyState();
}

class _ForecastBodyState extends ConsumerState<_ForecastBody> {
  String? _account;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final CashForecast f = widget.forecast;
    final ForecastView view = ref.watch(forecastViewProvider);
    final ForecastViewController controller = ref.read(
      forecastViewProvider.notifier,
    );
    const Widget gap = SizedBox(height: Insets.md);
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    return ScrollableContent(
      children: <Widget>[
        _Controls(forecast: f),
        if (view.isWhatIf || f.whatIf) ...<Widget>[
          gap,
          _WhatIfBanner(view: view, forecast: f, onReset: controller.reset),
        ],
        if (f.spendingSource ==
            CashForecastSpendingSource.defaultValue) ...<Widget>[
          gap,
          NoticeBanner(
            message: l10n.forecastSpendingDefault,
            action: TextButton(
              onPressed: () => context.push(AppRoutes.forecastSettings),
              child: Text(l10n.forecastChooseSpending),
            ),
          ),
        ],
        gap,
        _SafeToSpendSection(forecast: f),
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: Insets.md,
            vertical: Insets.sm,
          ),
          child: Text(l10n.forecastNoteOnlyScheduled, style: muted),
        ),
        gap,
        _LowSection(forecast: f),
        gap,
        _ChartSection(
          forecast: f,
          selected: _account,
          onSelect: (String id) => setState(() => _account = id),
        ),
        if (f.currencies.isNotEmpty) ...<Widget>[
          gap,
          _CurrencySection(forecast: f),
        ],
        gap,
        _ItemsSection(forecast: f, view: view),
        gap,
        _ExcludedSection(forecast: f),
        gap,
        _NotesSection(forecast: f),
        gap,
      ],
    );
  }
}

/// The horizon switch and the pending toggle.
class _Controls extends ConsumerWidget {
  const _Controls({required this.forecast});

  final CashForecast forecast;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ForecastViewController c = ref.read(forecastViewProvider.notifier);
    return SectionCard(
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(
            l10n.forecastHorizonLabel,
            style: Theme.of(context).textTheme.titleSmall,
          ),
        ),
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: SegmentedButton<int>(
            showSelectedIcon: false,
            segments: <ButtonSegment<int>>[
              for (final int d in const <int>[30, 60, 90])
                ButtonSegment<int>(value: d, label: Text(l10n.forecastDays(d))),
            ],
            selected: <int>{forecast.horizonDays},
            onSelectionChanged: (Set<int> s) => c.setHorizon(s.first),
          ),
        ),
        SwitchListTile(
          title: Text(l10n.forecastIncludePending),
          subtitle: Text(l10n.forecastPendingCount(forecast.pendingCount)),
          value: forecast.includePending,
          onChanged: c.setIncludePending,
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(
            l10n.forecastRange(
              LocalDates.displayRange(
                forecast.today,
                forecast.to,
                locale: Localizations.localeOf(context).toString(),
              ),
            ),
          ),
        ),
      ],
    );
  }
}

/// "What-if: nothing is saved", the hypothetical items and Reset.
class _WhatIfBanner extends ConsumerWidget {
  const _WhatIfBanner({
    required this.view,
    required this.forecast,
    required this.onReset,
  });

  final ForecastView view;
  final CashForecast forecast;
  final VoidCallback onReset;

  /// The entered decimal with its account's currency code.
  String _amountText(CashForecastWhatIfItem item) {
    for (final CashForecastAccount a in forecast.accounts) {
      if (a.accountId == item.accountId) {
        return '${item.amount} ${a.currency}';
      }
    }
    return item.amount;
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        NoticeBanner(
          tone: NoticeTone.warning,
          title: l10n.forecastWhatIfTitle,
          message: l10n.forecastWhatIfBody(view.off.length, view.add.length),
          action: OutlinedButton.icon(
            onPressed: onReset,
            icon: const Icon(Icons.restart_alt),
            label: Text(l10n.forecastWhatIfReset),
          ),
        ),
        for (int i = 0; i < view.add.length; i++)
          ListTile(
            leading: const Icon(Icons.science_outlined),
            title: Text(view.add[i].label),
            subtitle: Text(
              l10n.forecastWhatIfAdded(
                view.add[i].direction == CashForecastWhatIfItemDirection.inValue
                    ? l10n.forecastDirectionIn
                    : l10n.forecastDirectionOut,
                _amountText(view.add[i]),
                LocalDates.display(view.add[i].date, locale: locale),
              ),
            ),
            trailing: IconButton(
              tooltip: l10n.forecastWhatIfRemove(view.add[i].label),
              icon: const Icon(Icons.close),
              onPressed: () =>
                  ref.read(forecastViewProvider.notifier).removeItem(i),
            ),
          ),
      ],
    );
  }
}

/// The headline: safe to spend per currency in one hero surface, each with
/// its formula, window and counted items one tap away.
class _SafeToSpendSection extends ConsumerWidget {
  const _SafeToSpendSection({required this.forecast});

  final CashForecast forecast;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final List<SafeToSpend> all = forecast.safeToSpend;
    return SectionCard(
      title: l10n.forecastSafeTitle,
      children: <Widget>[
        if (all.isEmpty)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(l10n.forecastSafeNone),
          )
        else ...<Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.sm,
              Insets.md,
              Insets.md,
            ),
            child: HeroSurface(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  for (int i = 0; i < all.length; i++) ...<Widget>[
                    if (i > 0) const Divider(height: Insets.lg),
                    SafeToSpendHeadline(
                      safe: all[i],
                      horizonDays: forecast.horizonDays,
                    ),
                  ],
                ],
              ),
            ),
          ),
          for (final SafeToSpend s in all) SafeToSpendFormula(safe: s),
        ],
      ],
    );
  }
}

/// One currency's safe-to-spend figure: the amount until the day before
/// the next income, or "Short by X before a date" (never a negative
/// allowance), and what the window is.
class SafeToSpendHeadline extends ConsumerWidget {
  /// Creates the headline.
  const SafeToSpendHeadline({
    required this.safe,
    required this.horizonDays,
    this.compact = false,
    super.key,
  });

  /// The figure as the server computed it.
  final SafeToSpend safe;

  /// The forecast's horizon (for the no-income sentence).
  final int horizonDays;

  /// Smaller type (the Home card).
  final bool compact;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ThemeData theme = Theme.of(context);
    final SafeToSpend s = safe;
    final TextStyle? big = compact
        ? theme.textTheme.titleLarge
        : theme.textTheme.headlineMedium;
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final Money? shortBy = s.shortBy;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Text(l10n.forecastSafeCurrency(s.currency), style: muted),
        if (s.short && shortBy != null) ...<Widget>[
          const SizedBox(height: Insets.xs),
          StatusLabel(
            text: l10n.forecastShortLabel,
            tone: StatusTone.caution,
            icon: Icons.warning_amber_outlined,
          ),
          const SizedBox(height: Insets.xs),
          Text(
            l10n.forecastShortBy(
              formatMoney(context, ref, shortBy),
              LocalDates.display(s.before, locale: locale),
            ),
            style: big,
          ),
        ] else ...<Widget>[
          MoneyText(s.amount, style: big),
          Text(
            l10n.forecastSafeUntil(
              LocalDates.display(s.windowTo, locale: locale),
            ),
            style: muted,
          ),
        ],
        if (s.noIncomeInHorizon)
          Text(
            l10n.forecastNoIncome(
              horizonDays,
              LocalDates.display(s.windowTo, locale: locale),
            ),
            style: muted,
          )
        else if (s.nextIncomeOn != null)
          Text(
            l10n.forecastNextIncome(
              LocalDates.display(s.nextIncomeOn!, locale: locale),
            ),
            style: muted,
          ),
      ],
    );
  }
}

/// The formula with the actual figures, the window, the spending accounts,
/// every counted outflow and the income not counted yet (collapsed).
class SafeToSpendFormula extends ConsumerWidget {
  /// Creates the formula.
  const SafeToSpendFormula({required this.safe, super.key});

  /// The figure as the server computed it.
  final SafeToSpend safe;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final SafeToSpend s = safe;
    final Money? shortBy = s.shortBy;
    String day(String d) => LocalDates.display(d, locale: locale);
    return ExpansionTile(
      title: Text(l10n.forecastShowFormula(s.currency)),
      expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(
            l10n.forecastFormula,
            style: Theme.of(context).textTheme.titleSmall,
          ),
        ),
        ForecastMoneyRow(label: l10n.forecastFormulaBalance, money: s.balance),
        ForecastMoneyRow(
          label: l10n.forecastFormulaOutflows,
          money: s.outflows,
        ),
        ForecastMoneyRow(label: l10n.forecastFormulaBuffers, money: s.buffers),
        if (s.short && shortBy != null)
          ForecastMoneyRow(label: l10n.forecastFormulaShort, money: shortBy)
        else
          ForecastMoneyRow(label: l10n.forecastFormulaResult, money: s.amount),
        DetailRow(
          label: l10n.forecastWindow,
          value: LocalDates.displayRange(
            s.windowFrom,
            s.windowTo,
            locale: locale,
          ),
        ),
        FormSectionTitle(l10n.forecastFormulaAccounts),
        for (final SafeToSpendAccount a in s.accounts)
          ForecastInfoLine(
            title: a.name,
            amount: a.balance,
            lines: <String>[
              l10n.forecastBufferOf(formatMoney(context, ref, a.buffer)),
            ],
          ),
        FormSectionTitle(l10n.forecastFormulaItems(s.items.length)),
        if (s.items.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(l10n.forecastFormulaNoItems),
          ),
        for (final SafeToSpendItem i in s.items)
          ForecastMoneyRow(
            label: l10n.forecastItemOn(
              i.label,
              forecastSourceLabel(l10n, i.sourceKind.json),
              day(i.date),
            ),
            money: i.amount,
            onTap: forecastSourceRoute(i.link) == null
                ? null
                : () => openForecastSource(context, i.link),
          ),
        if (s.incomeNotCounted.isNotEmpty) ...<Widget>[
          FormSectionTitle(l10n.forecastIncomeNotCounted),
          for (final SafeToSpendItem i in s.incomeNotCounted)
            ForecastMoneyRow(
              label: l10n.forecastItemOn(
                i.label,
                forecastSourceLabel(l10n, i.sourceKind.json),
                day(i.date),
              ),
              money: i.amount,
              onTap: forecastSourceRoute(i.link) == null
                  ? null
                  : () => openForecastSource(context, i.link),
            ),
        ],
        const SizedBox(height: Insets.sm),
      ],
    );
  }
}

/// A small heading inside an expanded section.
class FormSectionTitle extends StatelessWidget {
  /// Creates the heading.
  const FormSectionTitle(this.text, {super.key});

  /// Heading text.
  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(Insets.md, Insets.md, Insets.md, 0),
    child: Semantics(
      header: true,
      child: Text(text, style: Theme.of(context).textTheme.titleSmall),
    ),
  );
}

/// Low days: how many, the first one, and every low stretch per account.
class _LowSection extends ConsumerWidget {
  const _LowSection({required this.forecast});

  final CashForecast forecast;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final CashForecast f = forecast;
    return SectionCard(
      title: l10n.forecastLowTitle,
      children: <Widget>[
        if (f.lowDays == 0)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: StatusLabel(
              text: l10n.forecastNoLowDays,
              tone: StatusTone.positive,
            ),
          )
        else ...<Widget>[
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: StatusLabel(
              text: l10n.forecastLowDaysSummary(
                f.lowDays,
                f.firstLowOn == null
                    ? ''
                    : LocalDates.display(f.firstLowOn!, locale: locale),
              ),
              tone: StatusTone.caution,
              icon: Icons.warning_amber_outlined,
            ),
          ),
          for (final CashForecastAccount a in f.accounts)
            for (final CashForecastLowStretch st in a.lowStretches)
              ForecastInfoLine(
                title: a.name,
                lines: <String>[
                  l10n.forecastStretch(
                    LocalDates.displayRange(st.from, st.to, locale: locale),
                    st.days,
                  ),
                  l10n.forecastStretchLowest(
                    formatMoney(context, ref, st.lowest),
                    LocalDates.display(st.lowestOn, locale: locale),
                  ),
                ],
              ),
        ],
      ],
    );
  }
}

/// The projected balance of the chosen account (chart + table), its
/// opening, closing, lowest point and buffer.
class _ChartSection extends ConsumerWidget {
  const _ChartSection({
    required this.forecast,
    required this.selected,
    required this.onSelect,
  });

  final CashForecast forecast;
  final String? selected;
  final ValueChanged<String> onSelect;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final List<CashForecastAccount> accounts = forecast.accounts;
    if (accounts.isEmpty) {
      return const SizedBox.shrink();
    }
    final CashForecastAccount a = accounts.firstWhere(
      (CashForecastAccount x) => x.accountId == selected,
      orElse: () => accounts.firstWhere(
        (CashForecastAccount x) => !x.isLiability,
        orElse: () => accounts.first,
      ),
    );
    final Money? buffer = a.buffer;
    return SectionCard(
      title: l10n.forecastChartTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            children: <Widget>[
              for (final CashForecastAccount x in accounts)
                ChoiceChip(
                  label: Text('${x.name} · ${x.currency}'),
                  selected: x.accountId == a.accountId,
                  onSelected: (_) => onSelect(x.accountId),
                ),
            ],
          ),
        ),
        const SizedBox(height: Insets.sm),
        ProjectedBalanceChart(
          key: ValueKey<String>('chart-${a.accountId}'),
          name: a.name,
          days: a.days,
          buffer: buffer,
        ),
        ForecastMoneyRow(label: l10n.forecastOpening, money: a.opening),
        if (forecast.pendingCount > 0 && a.pendingNet.amountMinor != 0)
          ForecastMoneyRow(label: l10n.forecastPendingNet, money: a.pendingNet),
        ForecastMoneyRow(
          label: l10n.forecastClosing(
            LocalDates.display(forecast.to, locale: locale),
          ),
          money: a.closing,
        ),
        ForecastMoneyRow(
          label: l10n.forecastLowestOn(
            LocalDates.display(a.lowest.date, locale: locale),
          ),
          money: a.lowest.balance,
        ),
        if (buffer != null)
          ForecastMoneyRow(label: l10n.forecastBuffer, money: buffer)
        else
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(l10n.forecastLiabilityNote),
          ),
        if (a.lowDays > 0)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: StatusLabel(
              text: l10n.forecastAccountLowDays(a.lowDays),
              tone: StatusTone.caution,
              icon: Icons.warning_amber_outlined,
            ),
          ),
      ],
    );
  }
}

/// Each currency's asset accounts added together (never across
/// currencies).
class _CurrencySection extends StatelessWidget {
  const _CurrencySection({required this.forecast});

  final CashForecast forecast;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return SectionCard(
      title: l10n.forecastCurrencyTitle,
      children: <Widget>[
        for (final CashForecastCurrency c in forecast.currencies) ...<Widget>[
          FormSectionTitle(
            l10n.forecastCurrencyAccounts(c.currency, c.accounts),
          ),
          ForecastMoneyRow(label: l10n.forecastOpening, money: c.opening),
          ForecastMoneyRow(
            label: l10n.forecastLowestOn(
              LocalDates.display(c.lowest.date, locale: locale),
            ),
            money: c.lowest.balance,
          ),
          ForecastMoneyRow(
            label: l10n.forecastClosing(
              LocalDates.display(forecast.to, locale: locale),
            ),
            money: c.closing,
          ),
        ],
      ],
    );
  }
}

/// Every counted item, grouped by week; each opens its source and can be
/// switched off (what-if); a hypothetical item can be added.
class _ItemsSection extends ConsumerWidget {
  const _ItemsSection({required this.forecast, required this.view});

  final CashForecast forecast;
  final ForecastView view;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final List<({String weekOf, List<CashForecastItem> items})> weeks =
        itemsByWeek(forecast.items);
    return SectionCard(
      title: l10n.forecastItemsTitle(forecast.items.length),
      children: <Widget>[
        if (forecast.items.isEmpty)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(l10n.forecastNoItems),
          ),
        for (final ({String weekOf, List<CashForecastItem> items}) w
            in weeks) ...<Widget>[
          FormSectionTitle(
            l10n.forecastWeekOf(LocalDates.display(w.weekOf, locale: locale)),
          ),
          for (final CashForecastItem i in w.items)
            CountedItemTile(item: i, off: view.off.contains(i.key)),
        ],
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: OutlinedButton.icon(
            onPressed: view.add.length >= 20
                ? null
                : () => showWhatIfItemSheet(context, forecast),
            icon: const Icon(Icons.add),
            label: Text(l10n.forecastWhatIfAdd),
          ),
        ),
      ],
    );
  }
}

/// One counted item: label, kind, date (overdue counts today), estimate
/// label, account (and where the default account was used), amount, a
/// link to the source and the what-if switch.
class CountedItemTile extends ConsumerWidget {
  /// Creates the tile.
  const CountedItemTile({required this.item, required this.off, super.key});

  /// The item.
  final CashForecastItem item;

  /// Switched off in the what-if.
  final bool off;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final CashForecastItem i = item;
    final String? basis = forecastBasisLabel(l10n, i.amountBasis.json);
    final String account = switch (i.direction) {
      CashForecastItemDirection.inValue => l10n.forecastIntoAccount(
        i.accountName,
      ),
      CashForecastItemDirection.transfer => l10n.forecastTransferAccounts(
        i.accountName,
        i.toAccountName ?? '',
      ),
      _ => l10n.forecastFromAccount(i.accountName),
    };
    final MoneyFlow flow = switch (i.direction) {
      CashForecastItemDirection.inValue => MoneyFlow.inflow,
      CashForecastItemDirection.out => MoneyFlow.outflow,
      _ => MoneyFlow.none,
    };
    final bool whatIf = i.sourceKind == CashForecastItemSourceKind.whatIf;
    final String? route = forecastSourceRoute(i.link);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        ForecastInfoLine(
          title: i.label,
          amount: i.amount,
          flow: flow,
          lines: <String>[
            l10n.forecastKindOn(
              forecastSourceLabel(l10n, i.sourceKind.json),
              LocalDates.display(i.date, locale: locale),
            ),
            account,
            if (i.accountSource != CashForecastItemAccountSource.item)
              l10n.forecastAccountFromDefault,
            ?basis,
          ],
          status: i.overdue
              ? StatusLabel(
                  text: l10n.forecastOverdue(
                    LocalDates.display(i.dueOn, locale: locale),
                  ),
                  tone: StatusTone.caution,
                  icon: Icons.schedule,
                )
              : null,
        ),
        Wrap(
          crossAxisAlignment: WrapCrossAlignment.center,
          children: <Widget>[
            if (route != null)
              TextButton(
                onPressed: () => context.push(route),
                child: Text(
                  l10n.forecastOpenSource,
                  semanticsLabel: l10n.forecastOpenSourceOf(i.label),
                ),
              ),
            if (!whatIf)
              Semantics(
                label: l10n.forecastCountItem(i.label),
                toggled: !off,
                excludeSemantics: true,
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: <Widget>[
                    Switch(
                      value: !off,
                      onChanged: (_) =>
                          ref.read(forecastViewProvider.notifier).toggle(i.key),
                    ),
                    Text(l10n.forecastCounted),
                  ],
                ),
              ),
          ],
        ),
        const Divider(height: 1),
      ],
    );
  }
}

/// Items left out of the totals: how many and why, each with its reason
/// (switched-off ones can be counted again).
class _ExcludedSection extends ConsumerWidget {
  const _ExcludedSection({required this.forecast});

  final CashForecast forecast;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final CashForecast f = forecast;
    return SectionCard(
      title: l10n.forecastExcludedTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(l10n.forecastExcludedCount(f.excludedCounts.total)),
        ),
        for (final CashForecastExcludedItem x in f.excluded)
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              ForecastInfoLine(
                title: x.label,
                amount: x.amount,
                lines: <String>[
                  l10n.forecastKindOn(
                    forecastSourceLabel(l10n, x.sourceKind.json),
                    LocalDates.display(x.dueOn, locale: locale),
                  ),
                  if (x.accountName != null)
                    l10n.forecastAccountLine(x.accountName!),
                ],
                status: StatusLabel(
                  text: forecastReasonLabel(l10n, x.reason),
                  tone: x.reason == CashForecastExcludedItemReason.switchedOff
                      ? StatusTone.neutral
                      : StatusTone.caution,
                  icon: Icons.remove_circle_outline,
                ),
              ),
              Wrap(
                children: <Widget>[
                  if (x.reason == CashForecastExcludedItemReason.switchedOff)
                    TextButton(
                      onPressed: () =>
                          ref.read(forecastViewProvider.notifier).toggle(x.key),
                      child: Text(
                        l10n.forecastCountAgain,
                        semanticsLabel: l10n.forecastCountItem(x.label),
                      ),
                    ),
                  if (x.reason == CashForecastExcludedItemReason.noAccount)
                    TextButton(
                      onPressed: () => context.push(AppRoutes.forecastSettings),
                      child: Text(l10n.forecastSettingsTitle),
                    ),
                  if (forecastSourceRoute(x.link) != null)
                    TextButton(
                      onPressed: () => openForecastSource(context, x.link),
                      child: Text(
                        l10n.forecastOpenSource,
                        semanticsLabel: l10n.forecastOpenSourceOf(x.label),
                      ),
                    ),
                ],
              ),
              const Divider(height: 1),
            ],
          ),
      ],
    );
  }
}

/// How the forecast is built, by note code (the "only scheduled" sentence
/// is shown under the headline on every forecast).
class _NotesSection extends StatelessWidget {
  const _NotesSection({required this.forecast});

  final CashForecast forecast;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final List<String> notes = <String>[
      for (int i = 0; i < forecast.noteCodes.length; i++)
        if (forecast.noteCodes[i] !=
            CashForecastNoteCodesItem.onlyScheduledCounted)
          forecastNoteText(l10n, forecast.noteCodes[i]) ??
              (i < forecast.notes.length ? forecast.notes[i] : ''),
      if (forecast.defaultAccountNote != null) l10n.forecastDefaultAccountNote,
    ]..removeWhere((String n) => n.isEmpty);
    if (notes.isEmpty) {
      return const SizedBox.shrink();
    }
    return SectionCard(
      title: l10n.forecastNotesTitle,
      children: <Widget>[
        for (final String n in notes)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.xs,
            ),
            child: Text(n),
          ),
      ],
    );
  }
}

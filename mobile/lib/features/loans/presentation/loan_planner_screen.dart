import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/amount_input.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/loans/application/loans_providers.dart';
import 'package:montra_mobile/features/loans/data/loans_api.dart';
import 'package:montra_mobile/features/loans/domain/loans_codes.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';
import 'package:montra_mobile/features/loans/presentation/explained_figure.dart';
import 'package:montra_mobile/features/loans/presentation/planner_chart.dart';

/// A `YYYY-MM` month for display.
String _month(String yyyyMm, String locale) =>
    LocalDates.displayMonth('$yyyyMm-01', locale: locale);

/// The debt-free planner: every open loan and card balance in one
/// currency, a strategy (avalanche, snowball or the person's own order),
/// an extra monthly amount, then the plan month by month with total
/// interest, the debt-free date, strategies side by side and each debt's
/// balance over time (chart with a table). Every run is an estimate whose
/// assumptions are listed; nothing is saved except the settings, on Save.
class LoanPlannerScreen extends ConsumerWidget {
  /// Creates the screen.
  const LoanPlannerScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.loansPlannerTitle)),
      body: AsyncValueView<LoanPlannerSetup>(
        value: ref.watch(loanPlannerSetupProvider),
        onRetry: () => ref.invalidate(loanPlannerSetupProvider),
        loadingLabel: l10n.loansPlannerLoading,
        isEmpty: (LoanPlannerSetup s) => s.debts.isEmpty,
        empty: MessageStateView(
          icon: Icons.celebration_outlined,
          title: l10n.loansPlannerEmptyTitle,
          body: l10n.loansPlannerEmptyBody,
        ),
        data: (LoanPlannerSetup s) => PlannerView(setup: s),
      ),
    );
  }
}

class _CardTerms {
  _CardTerms(LoanCardTerms? saved)
    : apr = TextEditingController(text: saved?.apr ?? ''),
      minPercent = TextEditingController(text: saved?.minDuePercent ?? ''),
      floor = TextEditingController(text: saved?.minDueFloor?.amount ?? '');

  final TextEditingController apr;
  final TextEditingController minPercent;
  final TextEditingController floor;

  void dispose() {
    apr.dispose();
    minPercent.dispose();
    floor.dispose();
  }
}

/// The planner for a loaded setup (exposed for tests).
class PlannerView extends ConsumerStatefulWidget {
  /// Creates the view.
  const PlannerView({required this.setup, super.key});

  /// Saved settings and debts.
  final LoanPlannerSetup setup;

  @override
  ConsumerState<PlannerView> createState() => _PlannerViewState();
}

class _PlannerViewState extends ConsumerState<PlannerView> {
  late String? _currency;
  late String _strategy;
  late final TextEditingController _extra;
  late Set<String> _excluded;
  late List<String> _order;
  final Map<String, _CardTerms> _cards = <String, _CardTerms>{};
  LoanPlannerResult? _result;
  Object? _error;
  bool _running = false;
  bool _stale = false;
  int _shownMonths = 24;

  @override
  void initState() {
    super.initState();
    final LoanPlannerSetup s = widget.setup;
    final LoanPlannerPreset p = s.preset;
    _currency =
        p.currency ?? (s.currencies.isEmpty ? null : s.currencies.first);
    _strategy = p.strategy == LoanPlannerPresetStrategy.unrecognized
        ? 'avalanche'
        : p.strategy.json;
    _extra = TextEditingController(text: p.extraMonthly?.amount ?? '');
    _excluded = <String>{...p.excluded};
    _order = <String>[
      for (final String id in p.customOrder)
        if (s.debts.any((LoanPlannerDebt d) => d.id == id)) id,
      for (final LoanPlannerDebt d in s.debts)
        if (!p.customOrder.contains(d.id)) d.id,
    ];
    for (final LoanPlannerDebt d in s.debts) {
      if (d.kind == LoanPlannerDebtKind.card) {
        _cards[d.id] = _CardTerms(
          p.cards.where((LoanCardTerms c) => c.accountId == d.id).firstOrNull,
        );
      }
    }
    WidgetsBinding.instance.addPostFrameCallback((_) => _run());
  }

  @override
  void dispose() {
    _extra.dispose();
    for (final _CardTerms c in _cards.values) {
      c.dispose();
    }
    super.dispose();
  }

  List<LoanPlannerDebt> get _debts => <LoanPlannerDebt>[
    for (final LoanPlannerDebt d in widget.setup.debts)
      if (_currency == null || d.currency == _currency) d,
  ];

  void _changed() => setState(() => _stale = _result != null);

  LoanPlannerInput _input() {
    final String? currency = _currency;
    final String? extra = _extra.text.trim().isEmpty
        ? null
        : AmountInput.parseForLocale(
            _extra.text,
            exponent: exponentFor(currency),
            locale: numberLocaleOf(context, ref),
            allowZero: true,
          ).value;
    final List<LoanCardTermsInput> cards = <LoanCardTermsInput>[];
    for (final MapEntry<String, _CardTerms> e in _cards.entries) {
      final String? apr = readRate(e.value.apr.text);
      final String? pct = readRate(e.value.minPercent.text, allowZero: false);
      if (apr == null || pct == null) {
        continue;
      }
      final String? floor = e.value.floor.text.trim().isEmpty
          ? null
          : AmountInput.parseForLocale(
              e.value.floor.text,
              exponent: exponentFor(currency),
              locale: numberLocaleOf(context, ref),
              allowZero: true,
            ).value;
      cards.add(
        LoanCardTermsInput(
          accountId: e.key,
          apr: apr,
          minDuePercent: pct,
          minDueFloor: floor,
        ),
      );
    }
    final Set<String> ids = <String>{
      for (final LoanPlannerDebt d in widget.setup.debts) d.id,
    };
    return LoanPlannerInput(
      strategy: LoanPlannerInputStrategy.fromJson(_strategy),
      currency: currency,
      extraMonthly: extra,
      customOrder: _strategy == 'custom'
          ? <String>[
              for (final String id in _order)
                if (!_excluded.contains(id)) id,
            ]
          : null,
      excluded: <String>[
        for (final String id in _excluded)
          if (ids.contains(id)) id,
      ],
      cards: cards,
    );
  }

  Future<void> _run() async {
    if (!mounted) {
      return;
    }
    setState(() => _running = true);
    final LoansApi api = ref.read(loansApiProvider);
    try {
      final LoanPlannerResult r = await api.simulate(_input());
      if (mounted) {
        setState(() {
          _result = r;
          _error = null;
          _running = false;
          _stale = false;
          _shownMonths = 24;
        });
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _error = error;
          _running = false;
        });
      }
    }
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    try {
      await ref.read(loansApiProvider).savePreset(_input());
      if (mounted) {
        showSnack(context, l10n.loansPlannerSaved);
      }
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, loansError(l10n, error));
      }
    }
  }

  void _move(String id, int by) {
    final int i = _order.indexOf(id);
    final int j = i + by;
    if (i < 0 || j < 0 || j >= _order.length) {
      return;
    }
    setState(() {
      _order
        ..removeAt(i)
        ..insert(j, id);
      _stale = _result != null;
    });
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final List<LoanPlannerDebt> debts = _debts;
    final LoanPlannerResult? r = _result;
    final Object? e = _error;
    final Map<String, LoanPlannerDebt> byId = <String, LoanPlannerDebt>{
      for (final LoanPlannerDebt d in debts) d.id: d,
    };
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
          child: Text(l10n.loansPlannerIntro),
        ),
        if (widget.setup.currencies.length > 1)
          Padding(
            padding: const EdgeInsets.all(Insets.sm),
            child: DropdownButtonFormField<String>(
              initialValue: _currency,
              isExpanded: true,
              decoration: InputDecoration(
                labelText: l10n.loansPlannerCurrency,
                helperText: l10n.loansPlannerCurrencyHelp,
                helperMaxLines: 3,
              ),
              items: <DropdownMenuItem<String>>[
                for (final String c in widget.setup.currencies)
                  DropdownMenuItem<String>(value: c, child: Text(c)),
              ],
              onChanged: (String? v) {
                setState(() => _currency = v);
                _changed();
              },
            ),
          ),
        SectionCard(
          title: l10n.loansPlannerDebts,
          children: <Widget>[
            for (final LoanPlannerDebt d in debts) ...<Widget>[
              SwitchListTile(
                value: !_excluded.contains(d.id),
                title: Text(d.label),
                subtitle: Text(
                  <String>[
                    if (d.kind == LoanPlannerDebtKind.card)
                      l10n.loansDebtCard
                    else
                      l10n.loansDebtLoan,
                    formatMoney(context, ref, d.balance),
                    if (d.annualRate != null) ratePercentText(d.annualRate!),
                    if (d.minPayment != null)
                      l10n.loansDebtMinimum(
                        formatMoney(context, ref, d.minPayment!),
                      ),
                  ].join(' · '),
                ),
                onChanged: (bool on) {
                  setState(() {
                    on ? _excluded.remove(d.id) : _excluded.add(d.id);
                  });
                  _changed();
                },
              ),
              if (d.kind == LoanPlannerDebtKind.card &&
                  d.inLoans != null &&
                  d.inLoans!.amountMinor != 0)
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                  child: Text(
                    l10n.loansPlannerInLoans(
                      formatMoney(context, ref, d.inLoans!),
                    ),
                    style: theme.textTheme.bodySmall,
                  ),
                ),
              if (d.kind == LoanPlannerDebtKind.card &&
                  !_excluded.contains(d.id))
                _CardTermsFields(
                  terms: _cards[d.id]!,
                  currency: d.currency,
                  needsTerms: d.needsTerms,
                  onChanged: _changed,
                ),
            ],
          ],
        ),
        SectionCard(
          title: l10n.loansPlannerStrategy,
          children: <Widget>[
            RadioGroup<String>(
              groupValue: _strategy,
              onChanged: (String? v) {
                if (v != null) {
                  setState(() => _strategy = v);
                  _changed();
                }
              },
              child: Column(
                children: <Widget>[
                  for (final String s in <String>[
                    'avalanche',
                    'snowball',
                    'custom',
                  ])
                    RadioListTile<String>(
                      value: s,
                      title: Text(strategyLabel(l10n, s)),
                      subtitle: Text(strategyHelp(l10n, s)),
                    ),
                ],
              ),
            ),
            if (_strategy == 'custom') ...<Widget>[
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(l10n.loansCustomOrderHelp),
              ),
              for (final String id in _order)
                if (byId[id] != null && !_excluded.contains(id))
                  ListTile(
                    title: Text(byId[id]!.label),
                    leading: Text('${_order.indexOf(id) + 1}'),
                    trailing: Wrap(
                      children: <Widget>[
                        IconButton(
                          tooltip: l10n.loansMoveUp(byId[id]!.label),
                          icon: const Icon(Icons.arrow_upward),
                          onPressed: () => _move(id, -1),
                        ),
                        IconButton(
                          tooltip: l10n.loansMoveDown(byId[id]!.label),
                          icon: const Icon(Icons.arrow_downward),
                          onPressed: () => _move(id, 1),
                        ),
                      ],
                    ),
                  ),
            ],
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: AmountField(
                controller: _extra,
                label: l10n.optionalLabel(l10n.loansExtraMonthlyLabel),
                helperText: l10n.loansExtraMonthlyHelp,
                currency: _currency,
                isRequired: false,
                allowZero: true,
                onChanged: (_) => _changed(),
              ),
            ),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.sm,
                children: <Widget>[
                  FilledButton.icon(
                    onPressed: _running ? null : _run,
                    icon: const Icon(Icons.route_outlined),
                    label: Text(l10n.loansPlannerRun),
                  ),
                  OutlinedButton.icon(
                    onPressed: _save,
                    icon: const Icon(Icons.save_outlined),
                    label: Text(l10n.loansPlannerSave),
                  ),
                ],
              ),
            ),
          ],
        ),
        if (_running)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Semantics(
              label: l10n.loansPlannerRunning,
              child: const LinearProgressIndicator(),
            ),
          ),
        if (e != null)
          Padding(
            padding: const EdgeInsets.all(Insets.sm),
            child: NoticeBanner(
              tone: NoticeTone.error,
              message: loansError(l10n, e),
            ),
          ),
        if (_stale)
          Padding(
            padding: const EdgeInsets.all(Insets.sm),
            child: NoticeBanner(
              tone: NoticeTone.info,
              message: l10n.loansPlannerStale,
            ),
          ),
        if (r != null) ..._results(context, r),
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(l10n.loansNotAdvice, style: theme.textTheme.bodySmall),
        ),
      ],
    );
  }

  List<Widget> _results(BuildContext context, LoanPlannerResult r) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String numbers = numberLocaleOf(context, ref);
    final LoanPlannerPlan plan = r.plan;
    final List<LoanExplanation> ex = r.explanations;
    final String? debtFree = plan.debtFreeOn;
    final int shown = plan.monthsDetail.length < _shownMonths
        ? plan.monthsDetail.length
        : _shownMonths;
    return <Widget>[
      Padding(
        padding: const EdgeInsets.all(Insets.sm),
        child: NoticeBanner(
          tone: NoticeTone.info,
          title: l10n.loansEstimateBadge,
          message: <String>[
            l10n.loansPlannerAssumptions,
            for (final LoanPlannerResultAssumptionsItem a in r.assumptions)
              '• ${assumptionLabel(l10n, a)}',
          ].join('\n'),
        ),
      ),
      if (!plan.finished)
        Padding(
          padding: const EdgeInsets.all(Insets.sm),
          child: NoticeBanner(
            tone: NoticeTone.warning,
            title: l10n.loansNeverFinishesTitle,
            message: plan.diverging
                ? l10n.loansNeverFinishesDiverging
                : l10n.loansNeverFinishesBody(plan.months),
          ),
        ),
      SectionCard(
        title: l10n.loansPlanTitle(strategyLabel(l10n, plan.strategy.json)),
        children: <Widget>[
          ExplainedFigure(
            label: l10n.loansFigPlannerBudget,
            money: plan.monthlyBudget,
            math: mathOf(l10n, ex, LoanExplanationFigure.plannerBudget),
            estimate: true,
          ),
          ExplainedFigure(
            label: l10n.loansFigDebtFreeDate,
            text: debtFree == null
                ? l10n.loansNeverFinishesShort
                : _month(debtFree, locale),
            math: mathOf(l10n, ex, LoanExplanationFigure.debtFreeDate),
            estimate: true,
          ),
          ExplainedFigure(
            label: l10n.loansPlanMonths,
            text: l10n.loansMonthsCount(plan.months),
            estimate: true,
          ),
          ExplainedFigure(
            label: l10n.loansFigPlannerTotalInterest,
            money: plan.totalInterest,
            math: mathOf(l10n, ex, LoanExplanationFigure.plannerTotalInterest),
            estimate: true,
          ),
          ExplainedFigure(
            label: l10n.loansFigTotalPaid,
            money: plan.totalPaid,
            estimate: true,
          ),
        ],
      ),
      SectionCard(
        title: l10n.loansCompareStrategies,
        children: <Widget>[
          for (final LoanPlannerStrategy s in r.comparison)
            DetailRow(
              label: strategyLabel(l10n, s.strategy.json),
              value: <String>[
                if (s.debtFreeOn != null)
                  l10n.loansCompareDebtFree(_month(s.debtFreeOn!, locale))
                else
                  l10n.loansNeverFinishesShort,
                l10n.loansCompareInterest(
                  formatMoneyText(s.totalInterest, numbers),
                ),
                if (s.interestSaved != null)
                  l10n.loansCompareSaved(
                    formatMoneyText(s.interestSaved!, numbers),
                  ),
              ].join('\n'),
            ),
        ],
      ),
      SectionCard(
        title: l10n.loansPlanDebts,
        children: <Widget>[
          for (final LoanPlannerDebtRow d in plan.debts)
            DetailRow(
              label: d.label,
              value: <String>[
                ratePercentText(d.annualRate),
                l10n.loansDebtStart(formatMoneyText(d.balance, numbers)),
                l10n.loansDebtInterest(formatMoneyText(d.interest, numbers)),
                if (d.payoffOn != null)
                  l10n.loansDebtPaidOff(_month(d.payoffOn!, locale))
                else
                  l10n.loansNeverFinishesShort,
              ].join('\n'),
            ),
        ],
      ),
      if (r.excluded.isNotEmpty)
        SectionCard(
          title: l10n.loansExcludedTitle,
          children: <Widget>[
            for (final LoanPlannerExcluded x in r.excluded)
              DetailRow(
                label: x.label,
                value: excludedReasonLabel(l10n, x.reason),
              ),
          ],
        ),
      SectionCard(
        title: l10n.loansChartTitle,
        children: <Widget>[
          PlannerBalanceChart(plan: plan, currency: r.currency),
        ],
      ),
      SectionCard(
        title: l10n.loansMonthTableTitle,
        children: <Widget>[
          for (int i = 0; i < shown; i++)
            DetailRow(
              label: _month(plan.monthsDetail[i].month, locale),
              value: l10n.loansMonthRow(
                formatMoneyText(plan.monthsDetail[i].opening, numbers),
                formatMoneyText(plan.monthsDetail[i].interest, numbers),
                formatMoneyText(plan.monthsDetail[i].payment, numbers),
                formatMoneyText(plan.monthsDetail[i].closing, numbers),
              ),
            ),
          if (shown < plan.monthsDetail.length)
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton(
                onPressed: () => setState(() => _shownMonths += 24),
                child: Text(
                  l10n.loansShowMoreMonths(plan.monthsDetail.length - shown),
                ),
              ),
            ),
        ],
      ),
    ];
  }
}

class _CardTermsFields extends StatelessWidget {
  const _CardTermsFields({
    required this.terms,
    required this.currency,
    required this.needsTerms,
    required this.onChanged,
  });

  final _CardTerms terms;
  final String currency;
  final bool needsTerms;
  final VoidCallback onChanged;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Padding(
      padding: const EdgeInsets.fromLTRB(Insets.lg, 0, Insets.md, Insets.md),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          if (needsTerms && terms.apr.text.isEmpty)
            Padding(
              padding: const EdgeInsets.only(bottom: Insets.sm),
              child: Text(l10n.loansCardTermsNeeded),
            ),
          TextField(
            controller: terms.apr,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            decoration: InputDecoration(
              labelText: l10n.loansCardApr,
              suffixText: '%',
            ),
            onChanged: (_) => onChanged(),
          ),
          const SizedBox(height: Insets.sm),
          TextField(
            controller: terms.minPercent,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            decoration: InputDecoration(
              labelText: l10n.loansCardMinPercent,
              suffixText: '%',
            ),
            onChanged: (_) => onChanged(),
          ),
          const SizedBox(height: Insets.sm),
          AmountField(
            controller: terms.floor,
            label: l10n.optionalLabel(l10n.loansCardMinFloor),
            currency: currency,
            isRequired: false,
            allowZero: true,
            onChanged: (_) => onChanged(),
          ),
        ],
      ),
    );
  }
}

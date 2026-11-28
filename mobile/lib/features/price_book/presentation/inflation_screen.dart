import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/price_book/application/price_book_providers.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_codes.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_display.dart';
import 'package:montra_mobile/features/price_book/presentation/price_book_widgets.dart';
import 'package:montra_mobile/features/price_book/presentation/price_point_sheets.dart';

/// My inflation: per currency (never mixed), the rate with the full table
/// it comes from (each product's earlier spend, weight, old and new average
/// per-unit price, change and contribution), the coverage of the user's
/// spending, an official figure the user typed in to compare (Montra never
/// fetches one), products not in the basket and why, and saved snapshots.
class InflationScreen extends ConsumerWidget {
  /// Creates the screen.
  const InflationScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<MyInflation> inflation = ref.watch(myInflationProvider);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.pbInflationTitle)),
      body: AsyncValueView<MyInflation>(
        value: inflation,
        loadingLabel: l10n.pbLoadingInflation,
        onRetry: () => ref.invalidate(myInflationProvider),
        data: (MyInflation m) => RefreshIndicator(
          onRefresh: () async {
            ref
              ..invalidate(myInflationProvider)
              ..invalidate(inflationSnapshotsProvider);
            try {
              await ref.read(myInflationProvider.future);
            } on Object {
              // Shown by the screen state.
            }
          },
          child: _Body(inflation: m),
        ),
      ),
    );
  }
}

class _Body extends ConsumerWidget {
  const _Body({required this.inflation});

  final MyInflation inflation;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String dateLocale = Localizations.localeOf(context).toString();
    final MyInflation m = inflation;
    final String recent = LocalDates.displayRange(
      m.recent.from,
      m.recent.to,
      locale: dateLocale,
    );
    final String earlier = LocalDates.displayRange(
      m.earlier.from,
      m.earlier.to,
      locale: dateLocale,
    );
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.all(Insets.md),
      children: <Widget>[
        Text(l10n.pbInflationIntro, style: theme.textTheme.bodyMedium),
        const SizedBox(height: Insets.sm),
        Text(
          l10n.pbInflationPeriods(recent, earlier),
          style: theme.textTheme.bodySmall,
        ),
        const SizedBox(height: Insets.md),
        if (m.currencies.isEmpty)
          MessageStateView(
            icon: Icons.query_stats,
            title: l10n.pbInflationEmptyTitle,
            body: l10n.pbInflationEmptyBody,
            action: OutlinedButton(
              onPressed: () => context.push(AppRoutes.priceBook),
              child: Text(l10n.pbTitle),
            ),
          ),
        for (final InflationCurrency c in m.currencies) ...<Widget>[
          InflationCurrencyCard(currency: c),
          const SizedBox(height: Insets.md),
        ],
        if (m.notInBasket.isNotEmpty) ...<Widget>[
          SectionCard(
            title: l10n.pbNotInBasketTitle,
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(
                  l10n.pbNotInBasketHelp,
                  style: theme.textTheme.bodySmall,
                ),
              ),
              for (final InflationNotInBasket n in m.notInBasket)
                ListTile(
                  title: Text(n.name),
                  subtitle: Text(notInBasketReason(l10n, n.reason.json)),
                  onTap: () =>
                      context.push(AppRoutes.priceBookProduct(n.productId)),
                ),
            ],
          ),
          const SizedBox(height: Insets.md),
        ],
        const _History(),
      ],
    );
  }
}

/// My inflation in one currency, with the table it is computed from.
class InflationCurrencyCard extends ConsumerStatefulWidget {
  /// Creates the card; [snapshot] hides the actions (a saved table).
  const InflationCurrencyCard({
    required this.currency,
    this.snapshot = false,
    super.key,
  });

  /// The server's figures.
  final InflationCurrency currency;

  /// Whether this is a saved snapshot.
  final bool snapshot;

  @override
  ConsumerState<InflationCurrencyCard> createState() =>
      _InflationCurrencyCardState();
}

class _InflationCurrencyCardState extends ConsumerState<InflationCurrencyCard> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  bool _busy = false;

  Future<void> _saveSnapshot() async {
    final AppLocalizations l10n = context.l10n;
    final String code = widget.currency.currency;
    setState(() => _busy = true);
    try {
      await ref
          .read(priceBookActionsProvider)
          .saveSnapshot(
            code,
            key: _submission.keyFor(<String, Object?>{'currency': code}),
          );
      _submission.reset();
      if (mounted) {
        showSnack(context, l10n.pbSnapshotSaved);
      }
    } on ApiException catch (error) {
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (mounted) {
        showSnack(context, priceBookError(l10n, error));
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _removeBenchmark(InflationBenchmark b) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.pbBenchmarkRemoveTitle,
      body: l10n.pbBenchmarkRemoveBody,
      confirmLabel: l10n.pbBenchmarkRemove,
      destructive: true,
    );
    if (!ok || !mounted) {
      return;
    }
    try {
      await ref
          .read(priceBookActionsProvider)
          .deleteBenchmark(b.currency, version: b.version);
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref.invalidate(myInflationProvider);
        showSnack(context, l10n.versionConflictReloaded);
      } else {
        showSnack(context, priceBookError(l10n, error));
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final InflationCurrency c = widget.currency;
    final PriceRatio? rate = c.rate;
    final PriceRatio? coverage = c.coverage;
    final InflationBenchmark? benchmark = c.benchmark;
    return SectionCard(
      title: l10n.pbInflationCurrency(c.currency),
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              if (rate == null)
                Text(l10n.pbInflationNoRate, style: theme.textTheme.titleMedium)
              else
                Semantics(
                  label: l10n.pbInflationRateSemantics(
                    c.currency,
                    signedPercent(rate),
                  ),
                  excludeSemantics: true,
                  child: Text(
                    signedPercent(rate),
                    style: theme.textTheme.displaySmall,
                  ),
                ),
              const SizedBox(height: Insets.xs),
              Text(
                coverage == null
                    ? l10n.pbCoverageNoSpending(c.productCount)
                    : l10n.pbCoverageLine(c.productCount, coverage.percent),
              ),
              if (c.lowCoverage) ...<Widget>[
                const SizedBox(height: Insets.sm),
                NoticeBanner(
                  tone: NoticeTone.warning,
                  message: l10n.pbLowCoverage,
                ),
              ],
            ],
          ),
        ),
        DetailRow(
          label: l10n.pbBasketEarlierTotal,
          semanticsValue: c.earlierTotal.amount,
          child: MoneyText(c.earlierTotal),
        ),
        DetailRow(
          label: l10n.pbBasketRecentTotal,
          semanticsValue: c.recentTotal.amount,
          child: MoneyText(c.recentTotal),
        ),
        DetailRow(
          label: l10n.pbSpendingTotal,
          semanticsValue: c.spending.amount,
          child: MoneyText(c.spending),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(l10n.pbInflationMethod, style: theme.textTheme.bodySmall),
        ),
        if (c.rows.isNotEmpty) ...<Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.md,
              Insets.md,
              0,
            ),
            child: Semantics(
              header: true,
              child: Text(
                l10n.pbInflationTable,
                style: theme.textTheme.titleSmall,
              ),
            ),
          ),
          for (final InflationRow r in c.rows) InflationRowView(row: r),
          if (rate != null)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(
                l10n.pbInflationSum(signedPercent(rate)),
                style: theme.textTheme.bodySmall,
              ),
            ),
        ],
        const SizedBox(height: Insets.sm),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: benchmark == null
              ? Text(l10n.pbBenchmarkNone, style: theme.textTheme.bodySmall)
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(
                      l10n.pbBenchmarkLine(
                        benchmark.label,
                        signedPercent(benchmark.rate),
                      ),
                    ),
                    if (benchmark.notedOn case final String on)
                      Text(
                        l10n.pbBenchmarkNotedLine(
                          LocalDates.display(
                            on,
                            locale: Localizations.localeOf(context).toString(),
                          ),
                        ),
                        style: theme.textTheme.bodySmall,
                      ),
                  ],
                ),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(
            l10n.pbBenchmarkNeverFetched,
            style: theme.textTheme.bodySmall,
          ),
        ),
        if (!widget.snapshot)
          Padding(
            padding: const EdgeInsets.all(Insets.sm),
            child: Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.xs,
              children: <Widget>[
                TextButton.icon(
                  onPressed: () => showBenchmarkSheet(
                    context,
                    currency: c.currency,
                    original: benchmark,
                  ),
                  icon: const Icon(Icons.edit_note),
                  label: Text(
                    benchmark == null
                        ? l10n.pbBenchmarkAdd
                        : l10n.pbBenchmarkEdit,
                  ),
                ),
                if (benchmark != null)
                  TextButton.icon(
                    onPressed: () => _removeBenchmark(benchmark),
                    icon: const Icon(Icons.delete_outline),
                    label: Text(l10n.pbBenchmarkRemove),
                  ),
                if (rate != null)
                  FilledButton.tonalIcon(
                    onPressed: _busy ? null : _saveSnapshot,
                    icon: const Icon(Icons.bookmark_add_outlined),
                    label: Text(l10n.pbSnapshotSave),
                  ),
              ],
            ),
          ),
      ],
    );
  }
}

/// One row of the My inflation table: earlier spend, weight, old and new
/// average per-unit price, change and contribution (weight × change).
class InflationRowView extends ConsumerWidget {
  /// Creates the row.
  const InflationRowView({required this.row, super.key});

  /// The server's row.
  final InflationRow row;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = numberLocaleOf(context, ref);
    final InflationRow r = row;
    final String unit = r.unit.json;
    Widget line(String label, String value) => MergeSemantics(
      child: Wrap(
        spacing: Insets.sm,
        children: <Widget>[
          Text(label, style: theme.textTheme.bodySmall),
          Text(value, style: theme.textTheme.bodyMedium),
        ],
      ),
    );
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.sm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            <String>[
              r.name,
              if ((r.group ?? '').isNotEmpty) r.group!,
            ].join(' · '),
            style: theme.textTheme.titleSmall,
          ),
          line(
            l10n.pbRowEarlierSpend,
            l10n.pbRowSpendPoints(
              formatMoneyText(r.earlierSpend, locale),
              r.earlierPoints,
            ),
          ),
          line(l10n.pbRowWeight, plainPercent(r.weight)),
          line(
            l10n.pbRowOldAverage,
            perUnitText(l10n, r.oldAverage, unit, locale: locale),
          ),
          if (exactText(r.oldAverage) case final String e)
            Text(l10n.pbRoundedFrom(e), style: theme.textTheme.bodySmall),
          line(
            l10n.pbRowNewAverage,
            perUnitText(l10n, r.newAverage, unit, locale: locale),
          ),
          if (exactText(r.newAverage) case final String e)
            Text(l10n.pbRoundedFrom(e), style: theme.textTheme.bodySmall),
          line(
            l10n.pbRowRecentSpend,
            l10n.pbRowSpendPoints(
              formatMoneyText(r.recentSpend, locale),
              r.recentPoints,
            ),
          ),
          line(l10n.pbRowChange, signedPercent(r.change)),
          line(l10n.pbRowContribution, signedPercent(r.contribution)),
          const Divider(),
        ],
      ),
    );
  }
}

class _History extends ConsumerWidget {
  const _History();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<InflationSnapshot>> snapshots = ref.watch(
      inflationSnapshotsProvider,
    );
    final String dateLocale = Localizations.localeOf(context).toString();
    return SectionCard(
      title: l10n.pbHistoryTitle,
      children: <Widget>[
        switch (snapshots) {
          AsyncData<List<InflationSnapshot>>(
            value: final List<InflationSnapshot> list,
          )
              when list.isEmpty =>
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Text(
                l10n.pbHistoryEmpty,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          AsyncData<List<InflationSnapshot>>(
            value: final List<InflationSnapshot> list,
          ) =>
            Column(
              children: <Widget>[
                for (final InflationSnapshot s in list)
                  ExpansionTile(
                    title: Text(
                      l10n.pbHistoryLine(
                        LocalDates.display(s.asOf, locale: dateLocale),
                        s.currency,
                      ),
                    ),
                    subtitle: Text(
                      s.result.rate == null
                          ? l10n.pbInflationNoRate
                          : l10n.pbHistoryRate(
                              signedPercent(s.result.rate!),
                              s.productCount,
                            ),
                    ),
                    children: <Widget>[
                      InflationCurrencyCard(currency: s.result, snapshot: true),
                    ],
                  ),
              ],
            ),
          AsyncError<List<InflationSnapshot>>(:final Object error) => Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: NoticeBanner(
              tone: NoticeTone.error,
              message: priceBookError(l10n, error),
              action: TextButton(
                onPressed: () => ref.invalidate(inflationSnapshotsProvider),
                child: Text(l10n.actionRetry),
              ),
            ),
          ),
          _ => const Padding(
            padding: EdgeInsets.all(Insets.md),
            child: LoadingStateView(),
          ),
        },
      ],
    );
  }
}

/// Adds or changes the official figure of [currency] (typed in by hand;
/// Montra never fetches one).
Future<void> showBenchmarkSheet(
  BuildContext context, {
  required String currency,
  InflationBenchmark? original,
}) => showPriceBookSheet<void>(
  context,
  _BenchmarkSheet(currency: currency, original: original),
);

final RegExp _ratePattern = RegExp(r'^-?[0-9]{1,4}(\.[0-9]{1,2})?$');

class _BenchmarkSheet extends ConsumerStatefulWidget {
  const _BenchmarkSheet({required this.currency, this.original});

  final String currency;
  final InflationBenchmark? original;

  @override
  ConsumerState<_BenchmarkSheet> createState() => _BenchmarkSheetState();
}

class _BenchmarkSheetState extends ConsumerState<_BenchmarkSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final TextEditingController _label = TextEditingController(
    text: widget.original?.label ?? '',
  );
  late final TextEditingController _rate = TextEditingController(
    text: widget.original?.rate.percent ?? '',
  );
  late String? _notedOn = widget.original?.notedOn;
  String? _error;
  bool _busy = false;

  @override
  void dispose() {
    _label.dispose();
    _rate.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref
          .read(priceBookActionsProvider)
          .setBenchmark(
            widget.currency,
            InflationBenchmarkInput(
              version: widget.original?.version ?? 0,
              label: _label.text.trim(),
              rate: _rate.text.trim(),
              notedOn: _notedOn,
            ),
          );
      if (mounted) {
        Navigator.of(context).pop();
        showSnack(context, l10n.pbBenchmarkSaved);
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref.invalidate(myInflationProvider);
      }
      setState(
        () => _error = error.code == ErrorObjectCode.versionConflict
            ? l10n.versionConflictReloaded
            : priceBookError(l10n, error),
      );
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? error = _error;
    return Form(
      key: _form,
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.lg),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              header: true,
              child: Text(
                l10n.pbBenchmarkTitle(widget.currency),
                style: Theme.of(context).textTheme.titleLarge,
              ),
            ),
            const SizedBox(height: Insets.sm),
            Text(l10n.pbBenchmarkNeverFetched),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _label,
              maxLength: 60,
              decoration: InputDecoration(
                labelText: l10n.pbBenchmarkLabel,
                hintText: l10n.pbBenchmarkLabelHint,
              ),
              validator: (String? v) =>
                  (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
            ),
            const SizedBox(height: Insets.sm),
            TextFormField(
              controller: _rate,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
                signed: true,
              ),
              decoration: InputDecoration(
                labelText: l10n.pbBenchmarkRate,
                suffixText: '%',
              ),
              validator: (String? v) => _ratePattern.hasMatch((v ?? '').trim())
                  ? null
                  : l10n.pbBenchmarkRateInvalid,
            ),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.pbBenchmarkNotedOn,
              value: _notedOn,
              clearable: true,
              lastDate: DateTime.now(),
              onChanged: (String? d) => setState(() => _notedOn = d),
            ),
            if (error != null) ...<Widget>[
              const SizedBox(height: Insets.md),
              NoticeBanner(tone: NoticeTone.error, message: error),
            ],
            const SizedBox(height: Insets.md),
            FilledButton(
              onPressed: _busy ? null : _save,
              child: Text(l10n.pbSave),
            ),
            TextButton(
              onPressed: () => Navigator.of(context).pop(),
              child: Text(l10n.actionCancel),
            ),
          ],
        ),
      ),
    );
  }
}

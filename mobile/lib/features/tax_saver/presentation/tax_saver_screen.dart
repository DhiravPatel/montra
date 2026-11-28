import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/relative_time.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/tax_saver/application/tax_saver_providers.dart';
import 'package:montra_mobile/features/tax_saver/data/tax_saver_api.dart';
import 'package:montra_mobile/features/tax_saver/domain/tax_saver_codes.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_saver_widgets.dart';

/// Tax Saver: a financial year's categories against the year's limits
/// table, the sources pulled from Loans and Investments (confirmed once
/// before they count), the senior-citizen choices, lock and unlock, and
/// the reminder and dashboard settings. A tracker, not tax advice: it never
/// computes tax or recommends a regime. [initialYear] is a start year
/// (`/tax-saver?year=2025`).
class TaxSaverScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const TaxSaverScreen({this.initialYear, super.key});

  /// The financial year to open (its start year); the current one when
  /// null.
  final int? initialYear;

  @override
  ConsumerState<TaxSaverScreen> createState() => _TaxSaverScreenState();
}

class _TaxSaverScreenState extends ConsumerState<TaxSaverScreen> {
  late int? _year = widget.initialYear;

  Future<void> _refresh() async {
    ref.invalidate(taxYearsProvider);
    final int? year = _year;
    if (year != null) {
      ref.invalidate(taxYearProvider(year));
    }
    try {
      await ref.read(taxYearsProvider.future);
    } on Object {
      // Shown by the screen state.
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<TaxYears> years = ref.watch(taxYearsProvider);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.taxTitle)),
      body: RefreshIndicator(
        onRefresh: _refresh,
        child: AsyncValueView<TaxYears>(
          value: years,
          onRetry: _refresh,
          loadingLabel: l10n.taxLoading,
          isEmpty: (TaxYears y) => y.years.isEmpty,
          empty: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            children: <Widget>[
              MessageStateView(
                icon: Icons.receipt_long_outlined,
                title: l10n.taxNoYearsTitle,
                body: l10n.taxNoYearsBody,
              ),
            ],
          ),
          data: (TaxYears y) {
            final bool known = y.years.any(
              (TaxYearListItem i) => i.limits.startYear == _year,
            );
            final int year = known
                ? _year!
                : y.years.any(
                    (TaxYearListItem i) =>
                        i.limits.startYear == y.currentStartYear,
                  )
                ? y.currentStartYear
                : y.years.last.limits.startYear;
            return _YearView(
              years: y,
              year: year,
              onYear: (int v) => setState(() => _year = v),
            );
          },
        ),
      ),
    );
  }
}

class _YearView extends ConsumerWidget {
  const _YearView({
    required this.years,
    required this.year,
    required this.onYear,
  });

  final TaxYears years;
  final int year;
  final ValueChanged<int> onYear;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<TaxYearOverview> overview = ref.watch(
      taxYearProvider(year),
    );
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.only(bottom: Insets.xl),
      children: <Widget>[
        SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          padding: const EdgeInsets.symmetric(
            horizontal: Insets.md,
            vertical: Insets.sm,
          ),
          child: Semantics(
            container: true,
            label: l10n.taxYearPicker,
            child: Row(
              children: <Widget>[
                for (final TaxYearListItem i in years.years)
                  Padding(
                    padding: const EdgeInsetsDirectional.only(end: Insets.sm),
                    child: ChoiceChip(
                      label: Text(
                        i.current
                            ? l10n.taxFyCurrent(i.limits.fy)
                            : l10n.taxFy(i.limits.fy),
                      ),
                      selected: i.limits.startYear == year,
                      onSelected: (_) => onYear(i.limits.startYear),
                    ),
                  ),
              ],
            ),
          ),
        ),
        TaxAsyncView<TaxYearOverview>(
          value: overview,
          onRetry: () => ref.invalidate(taxYearProvider(year)),
          loadingLabel: l10n.taxLoading,
          // The year picker above already leads to another year.
          showBack: false,
          data: (TaxYearOverview o) => _Overview(overview: o, year: year),
        ),
        const _SettingsCard(),
      ],
    );
  }
}

class _Overview extends ConsumerWidget {
  const _Overview({required this.overview, required this.year});

  final TaxYearOverview overview;
  final int year;

  Future<void> _run(
    BuildContext context,
    WidgetRef ref,
    Future<Object?> Function(TaxYearController c) action, {
    String? done,
  }) async {
    final TaxYearController c = ref.read(taxYearProvider(year).notifier);
    try {
      await action(c);
      if (context.mounted && done != null) {
        showSnack(context, done);
      }
    } on Object catch (e) {
      if (isTaxStale(e)) {
        await c.reload();
      }
      if (context.mounted) {
        showSnack(context, taxError(context.l10n, e));
      }
    }
  }

  Future<void> _lock(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.taxLockTitle(overview.limits.fy),
      body: l10n.taxLockBody,
      confirmLabel: l10n.taxLock,
    );
    if (ok && context.mounted) {
      await _run(
        context,
        ref,
        (TaxYearController c) => c.lock(),
        done: l10n.taxLockedDone,
      );
    }
  }

  Future<void> _unlock(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.taxUnlockTitle(overview.limits.fy),
      body: l10n.taxUnlockBody,
      confirmLabel: l10n.taxUnlock,
      destructive: true,
    );
    if (ok && context.mounted) {
      await _run(
        context,
        ref,
        (TaxYearController c) => c.unlock(),
        done: l10n.taxUnlockedDone,
      );
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final TaxYearOverview o = overview;
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final bool locked = o.locked;
    final DateTime? lockedAt = o.lockedAt;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        TaxLimitsHeader(limits: o.limits),
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: Insets.md,
            vertical: Insets.xs,
          ),
          child: Text(
            l10n.taxNotAdvice,
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ),
        if (locked) ...<Widget>[
          const TaxLockedNotice(),
          if (lockedAt != null)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(
                l10n.taxLockedOn(formatShortDate(lockedAt, locale: locale)),
                style: theme.textTheme.bodySmall,
              ),
            ),
        ] else
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.xs,
            ),
            child: Text(l10n.taxLiveNote, style: muted),
          ),
        if (!o.investmentsConnected)
          _Note(icon: Icons.link_off, text: l10n.taxInvestmentsNotConnected),
        if (o.warnings.contains(
          TaxYearOverviewWarningsItem.nonInrSourcesSkipped,
        ))
          _Note(icon: Icons.currency_rupee, text: l10n.taxWarnNonInr),
        if (o.pendingSources > 0 && !locked)
          _Note(
            icon: Icons.help_outline,
            text: l10n.taxSourcesToConfirm(o.pendingSources),
          ),
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: Insets.md,
            vertical: Insets.sm,
          ),
          child: Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.sm,
            children: <Widget>[
              FilledButton.icon(
                onPressed: locked
                    ? null
                    : () => context.push(AppRoutes.taxSaverEntryNew(year)),
                icon: const Icon(Icons.add),
                label: Text(l10n.taxAddEntry),
              ),
              OutlinedButton.icon(
                onPressed: () =>
                    context.push(AppRoutes.taxSaverRentReceipts(year)),
                icon: const Icon(Icons.key_outlined),
                label: Text(l10n.taxRentTitle),
              ),
              OutlinedButton.icon(
                onPressed: () =>
                    context.push(AppRoutes.taxSaverDocuments(year)),
                icon: const Icon(Icons.picture_as_pdf_outlined),
                label: Text(l10n.taxDocsTitle),
              ),
            ],
          ),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(
            l10n.taxEntriesOfMax(o.entryCount, o.maxEntries),
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            Insets.md,
            Insets.md,
            Insets.xs,
          ),
          child: SectionHeading(l10n.taxCategoriesTitle),
        ),
        if (o.categories.isEmpty)
          MessageStateView(
            icon: Icons.receipt_long_outlined,
            title: l10n.taxNothingTrackedTitle,
            body: l10n.taxNothingTrackedBody,
          )
        else
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                for (final TaxCategoryRow row in o.categories)
                  Padding(
                    padding: const EdgeInsets.only(
                      bottom: Insets.sm + Insets.xs,
                    ),
                    child: TaxCategoryCard(
                      row: row,
                      onTap: () => context.push(
                        AppRoutes.taxSaverCategory(year, row.category.json),
                      ),
                    ),
                  ),
              ],
            ),
          ),
        Padding(
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            Insets.md,
            Insets.md,
            Insets.xs,
          ),
          child: SectionHeading(l10n.taxSourcesTitle),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(
            locked ? l10n.taxSourcesSnapshot : l10n.taxSourcesHint,
            style: muted,
          ),
        ),
        if (o.sources.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.sm,
            ),
            child: Text(l10n.taxSourcesEmpty, style: muted),
          )
        else
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.sm,
              Insets.md,
              0,
            ),
            child: SectionCard(
              children: <Widget>[
                for (final TaxSource s in o.sources)
                  TaxSourceTile(
                    key: ValueKey<String>(
                      '${s.kind.json}/${s.id}/${s.version}',
                    ),
                    source: s,
                    enabled: !locked,
                    onDecide:
                        (bool confirm, TaxSourceDecisionCategory? category) =>
                            _run(
                              context,
                              ref,
                              (TaxYearController c) => c.decide(
                                s,
                                confirm: confirm,
                                category: category,
                              ),
                              done: confirm
                                  ? l10n.taxSourceConfirmedDone
                                  : l10n.taxSourceIgnoredDone,
                            ),
                  ),
              ],
            ),
          ),
        Padding(
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            Insets.md,
            Insets.md,
            0,
          ),
          child: SectionCard(
            title: l10n.taxSeniorsTitle,
            children: <Widget>[
              SwitchListTile(
                value: o.selfSenior,
                title: Text(l10n.taxSelfSenior),
                subtitle: Text(l10n.taxSelfSeniorHint),
                onChanged: locked
                    ? null
                    : (bool v) => _run(
                        context,
                        ref,
                        (TaxYearController c) =>
                            c.setSeniors(self: v, parents: o.parentsSenior),
                        done: l10n.taxSaved,
                      ),
              ),
              SwitchListTile(
                value: o.parentsSenior,
                title: Text(l10n.taxParentsSenior),
                subtitle: Text(l10n.taxParentsSeniorHint),
                onChanged: locked
                    ? null
                    : (bool v) => _run(
                        context,
                        ref,
                        (TaxYearController c) =>
                            c.setSeniors(self: o.selfSenior, parents: v),
                        done: l10n.taxSaved,
                      ),
              ),
            ],
          ),
        ),
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: locked
              ? OutlinedButton.icon(
                  onPressed: () => _unlock(context, ref),
                  icon: const Icon(Icons.lock_open_outlined),
                  label: Text(l10n.taxUnlock),
                )
              : OutlinedButton.icon(
                  onPressed: () => _lock(context, ref),
                  icon: const Icon(Icons.lock_outline),
                  label: Text(l10n.taxLock),
                ),
        ),
      ],
    );
  }
}

class _Note extends StatelessWidget {
  const _Note({required this.icon, required this.text});

  final IconData icon;
  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(
      horizontal: Insets.md,
      vertical: Insets.xs,
    ),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        ExcludeSemantics(
          child: Icon(
            icon,
            size: 20,
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(width: Insets.sm),
        Expanded(child: Text(text)),
      ],
    ),
  );
}

/// Reminders and "keep on the dashboard all year" (`/tax-saver/settings`).
/// Hidden while it loads; its failure never blocks the year.
class _SettingsCard extends ConsumerStatefulWidget {
  const _SettingsCard();

  @override
  ConsumerState<_SettingsCard> createState() => _SettingsCardState();
}

class _SettingsCardState extends ConsumerState<_SettingsCard> {
  bool _busy = false;

  Future<void> _save(
    TaxSaverSettings s, {
    bool? reminders,
    bool? pinned,
  }) async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy = true);
    try {
      await ref
          .read(taxSaverApiProvider)
          .updateSettings(
            TaxSaverSettingsInput(
              version: s.version,
              remindersEnabled: reminders ?? s.remindersEnabled,
              widgetPinned: pinned ?? s.widgetPinned,
            ),
          );
      ref.read(taxSaverRevisionProvider.notifier).bump();
      if (mounted) {
        showSnack(context, l10n.taxSaved);
      }
    } on Object catch (e) {
      if (isTaxVersionConflict(e)) {
        ref.invalidate(taxSaverSettingsProvider);
      }
      if (mounted) {
        showSnack(context, taxError(l10n, e));
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<TaxSaverSettings> settings = ref.watch(
      taxSaverSettingsProvider,
    );
    final TaxSaverSettings? s = settings.value;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: Insets.md),
      child: SectionCard(
        title: l10n.taxSettingsTitle,
        children: <Widget>[
          if (s == null && settings.hasError && !settings.isLoading)
            ListTile(
              title: Text(taxError(l10n, settings.error!)),
              trailing: TextButton(
                onPressed: () => ref.invalidate(taxSaverSettingsProvider),
                child: Text(l10n.actionRetry),
              ),
            )
          else if (s == null)
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Semantics(
                label: l10n.loadingLabel,
                child: const LinearProgressIndicator(),
              ),
            )
          else ...<Widget>[
            SwitchListTile(
              value: s.remindersEnabled,
              title: Text(l10n.taxRemindersSetting),
              subtitle: Text(l10n.taxRemindersHint),
              onChanged: _busy ? null : (bool v) => _save(s, reminders: v),
            ),
            SwitchListTile(
              value: s.widgetPinned,
              title: Text(l10n.taxPinnedSetting),
              subtitle: Text(l10n.taxPinnedHint),
              onChanged: _busy ? null : (bool v) => _save(s, pinned: v),
            ),
          ],
        ],
      ),
    );
  }
}

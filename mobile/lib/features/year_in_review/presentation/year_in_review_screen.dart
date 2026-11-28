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
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/year_in_review/application/year_in_review_providers.dart';
import 'package:montra_mobile/features/year_in_review/data/year_in_review_api.dart';
import 'package:montra_mobile/features/year_in_review/domain/year_in_review_codes.dart';
import 'package:montra_mobile/features/year_in_review/domain/year_in_review_display.dart';

/// Year in Review: the recap to lead with, every period that can be
/// recapped (calendar years, financial years and the last months), when
/// this year's recap opens, and the settings (yearly notification, the
/// opt-in monthly one and keeping the Home card all year). Without any
/// records it says so instead of showing sample figures.
class YearInReviewScreen extends ConsumerWidget {
  /// Creates the screen.
  const YearInReviewScreen({super.key});

  Future<void> _refresh(WidgetRef ref) async {
    ref.invalidate(yearReviewOverviewProvider);
    try {
      await ref.read(yearReviewOverviewProvider.future);
    } on Object {
      // Shown by the screen state.
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<YearReviewOverview> overview = ref.watch(
      yearReviewOverviewProvider,
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.yirTitle)),
      body: RefreshIndicator(
        onRefresh: () => _refresh(ref),
        child: AsyncValueView<YearReviewOverview>(
          value: overview,
          onRetry: () => ref.invalidate(yearReviewOverviewProvider),
          loadingLabel: l10n.yirLoading,
          data: (YearReviewOverview o) => _Overview(overview: o),
        ),
      ),
    );
  }
}

class _Overview extends StatelessWidget {
  const _Overview({required this.overview});

  final YearReviewOverview overview;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final YearReviewOverview o = overview;
    final YearReviewPeriod? featured = o.featured;
    final bool empty =
        !o.hasData ||
        (o.years.isEmpty && o.financialYears.isEmpty && o.months.isEmpty);
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(
        Insets.md,
        Insets.sm,
        Insets.md,
        Insets.xl,
      ),
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(vertical: Insets.xs),
          child: Text(
            l10n.yirIntro,
            style: Theme.of(context).textTheme.bodyMedium?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ),
        if (empty)
          MessageStateView(
            icon: Icons.auto_stories_outlined,
            title: l10n.yirEmptyTitle,
            body: l10n.yirEmptyBody,
          )
        else ...<Widget>[
          if (featured != null) _Featured(period: featured),
          if (o.nextYearOpensOn.isNotEmpty &&
              o.nextYearOpensOn.compareTo(o.today) > 0)
            Padding(
              padding: const EdgeInsets.only(top: Insets.sm + Insets.xs),
              child: Text(
                l10n.yirNextYearOpens(
                  LocalDates.display(o.nextYearOpensOn, locale: locale),
                ),
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          _PeriodGroup(title: l10n.yirYearsTitle, periods: o.years),
          _PeriodGroup(
            title: l10n.yirFinancialYearsTitle,
            periods: o.financialYears,
          ),
          _PeriodGroup(title: l10n.yirMonthsTitle, periods: o.months),
        ],
        const SizedBox(height: Insets.md),
        _SettingsCard(settings: o.settings),
      ],
    );
  }
}

class _Featured extends StatelessWidget {
  const _Featured({required this.period});

  final YearReviewPeriod period;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: Insets.sm),
    child: HeroSurface(child: _FeaturedBody(period: period)),
  );
}

/// The featured recap on the hero surface: its name as the headline and
/// the one action that opens it.
class _FeaturedBody extends StatelessWidget {
  const _FeaturedBody({required this.period});

  final YearReviewPeriod period;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final String title = yearReviewPeriodTitle(l10n, period, locale);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Semantics(
          header: true,
          child: Text(
            l10n.yirFeaturedTitle,
            style: theme.textTheme.bodyMedium?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ),
        const SizedBox(height: Insets.xs),
        Text(l10n.yirIntroTitle(title), style: theme.textTheme.headlineMedium),
        const SizedBox(height: Insets.md + Insets.xs),
        FilledButton.icon(
          onPressed: () =>
              context.push(AppRoutes.yearInReviewRecap(period.key)),
          icon: const Icon(Icons.auto_stories_outlined),
          label: Text(
            l10n.yirOpenRecap,
            semanticsLabel: l10n.yirOpenPeriod(title),
          ),
        ),
      ],
    );
  }
}

class _PeriodGroup extends StatelessWidget {
  const _PeriodGroup({required this.title, required this.periods});

  final String title;
  final List<YearReviewPeriod> periods;

  @override
  Widget build(BuildContext context) {
    if (periods.isEmpty) {
      return const SizedBox.shrink();
    }
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return Padding(
      padding: const EdgeInsets.only(top: Insets.md),
      child: SectionCard(
        title: title,
        children: <Widget>[
          for (final YearReviewPeriod p in periods)
            ListTile(
              title: Text(yearReviewPeriodTitle(l10n, p, locale)),
              subtitle: Text(
                l10n.yirRange(
                  LocalDates.display(p.from, locale: locale),
                  LocalDates.display(p.to, locale: locale),
                ),
              ),
              trailing: const Icon(Icons.chevron_right),
              onTap: () => context.push(AppRoutes.yearInReviewRecap(p.key)),
            ),
        ],
      ),
    );
  }
}

class _SettingsCard extends ConsumerStatefulWidget {
  const _SettingsCard({required this.settings});

  final YearReviewSettings settings;

  @override
  ConsumerState<_SettingsCard> createState() => _SettingsCardState();
}

class _SettingsCardState extends ConsumerState<_SettingsCard> {
  bool _busy = false;

  Future<void> _save({bool? yearly, bool? monthly, bool? pinned}) async {
    final AppLocalizations l10n = context.l10n;
    final YearReviewSettings s = widget.settings;
    setState(() => _busy = true);
    try {
      await ref
          .read(yearInReviewApiProvider)
          .updateSettings(
            YearReviewSettingsInput(
              version: s.version,
              yearlyNotification: yearly ?? s.yearlyNotification,
              monthlyNotification: monthly ?? s.monthlyNotification,
              dashboardPinned: pinned ?? s.dashboardPinned,
            ),
          );
      ref.read(yearInReviewRevisionProvider.notifier).bump();
      if (mounted) {
        showSnack(context, l10n.yirSaved);
      }
    } on Object catch (e) {
      if (isYearReviewVersionConflict(e)) {
        ref.invalidate(yearReviewOverviewProvider);
      }
      if (mounted) {
        showSnack(context, yearReviewError(l10n, e));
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
    final YearReviewSettings s = widget.settings;
    return SectionCard(
      title: l10n.yirSettingsTitle,
      children: <Widget>[
        SwitchListTile(
          value: s.yearlyNotification,
          title: Text(l10n.yirYearlyNotification),
          subtitle: Text(l10n.yirYearlyNotificationHint),
          onChanged: _busy ? null : (bool v) => _save(yearly: v),
        ),
        SwitchListTile(
          value: s.monthlyNotification,
          title: Text(l10n.yirMonthlyNotification),
          subtitle: Text(l10n.yirMonthlyNotificationHint),
          onChanged: _busy ? null : (bool v) => _save(monthly: v),
        ),
        SwitchListTile(
          value: s.dashboardPinned,
          title: Text(l10n.yirPinned),
          subtitle: Text(l10n.yirPinnedHint),
          onChanged: _busy ? null : (bool v) => _save(pinned: v),
        ),
      ],
    );
  }
}

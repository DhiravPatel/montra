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
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/insurance/application/insurance_providers.dart';
import 'package:montra_mobile/features/insurance/domain/insurance_display.dart';
import 'package:montra_mobile/features/insurance/presentation/insurance_widgets.dart';

/// The Insurance home (WAVE4 §2): premiums coming up (the headline), cover
/// on record per currency against the person's own targets (never added
/// across currencies; no target, no judgement), premiums per year with
/// their formula and parts, policies ending soon, the policies (open,
/// ended or all), the reminder settings and the disclaimer. Montra never
/// recommends a product or an amount of cover.
class InsuranceScreen extends ConsumerWidget {
  /// Creates the screen.
  const InsuranceScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<InsuranceOverview> overview = ref.watch(
      insuranceOverviewProvider,
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.insTitle)),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () => context.push(AppRoutes.insuranceNew),
        icon: const Icon(Icons.add),
        label: Text(l10n.insAddPolicy),
      ),
      body: AsyncValueView<InsuranceOverview>(
        value: overview,
        loadingLabel: l10n.insLoading,
        onRetry: () => ref.invalidate(insuranceOverviewProvider),
        isEmpty: (InsuranceOverview o) =>
            _total(o.counts) == 0 && o.cover.isEmpty,
        empty: MessageStateView(
          icon: Icons.shield_outlined,
          title: l10n.insEmptyTitle,
          body: l10n.insEmptyBody,
          action: FilledButton.icon(
            onPressed: () => context.push(AppRoutes.insuranceNew),
            icon: const Icon(Icons.add),
            label: Text(l10n.insAddPolicy),
          ),
        ),
        data: (InsuranceOverview o) => _Body(overview: o),
      ),
    );
  }

  static int _total(InsuranceCounts c) =>
      c.active + c.inGrace + c.lapsed + c.ended;
}

class _Body extends ConsumerWidget {
  const _Body({required this.overview});

  final InsuranceOverview overview;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    const Widget gap = SizedBox(height: Insets.md);
    return ScrollableContent(
      children: <Widget>[
        _Hero(overview: overview),
        gap,
        if (overview.upcoming.isNotEmpty) ...<Widget>[
          SectionCard(
            title: l10n.insUpcomingTitle,
            children: <Widget>[
              for (final InsuranceUpcomingPremium u in overview.upcoming)
                UpcomingPremiumTile(premium: u),
            ],
          ),
          gap,
        ],
        for (final InsuranceCover c in overview.cover) ...<Widget>[
          SectionCard(
            title: l10n.insCoverTitle(c.currency),
            children: <Widget>[
              CoverFigureView(
                title: l10n.insLifeCover,
                figure: c.life,
                formula: c.lifeFormula,
                onSetTarget: () =>
                    _targetSheet(context, 'life', c.currency, c.life.target),
              ),
              CoverFigureView(
                title: l10n.insHealthCover,
                figure: c.health,
                formula: c.healthFormula,
                onSetTarget: () => _targetSheet(
                  context,
                  'health',
                  c.currency,
                  c.health.target,
                ),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(l10n.insCurrenciesSeparate, style: muted),
              ),
            ],
          ),
          gap,
        ],
        for (final InsurancePremiumsPerYear p
            in overview.premiumsPerYear) ...<Widget>[
          _PremiumsPerYear(premiums: p),
          gap,
        ],
        if (overview.endingSoon.isNotEmpty) ...<Widget>[
          SectionCard(
            title: l10n.insEndingSoonTitle,
            children: <Widget>[
              for (final InsuranceEndingPolicy e in overview.endingSoon)
                ListTile(
                  leading: Icon(insuranceKindIcon(e.kind.json)),
                  title: Text(e.label),
                  subtitle: Text(
                    <String>[
                      insuranceKindLabel(l10n, e.kind.json),
                      endsInText(l10n, e.daysLeft),
                      if (e.renewable && e.daysLeft <= 0) l10n.insRenewHint,
                    ].join(' · '),
                  ),
                  onTap: () =>
                      context.push(AppRoutes.insurancePolicy(e.policyId)),
                ),
            ],
          ),
          gap,
        ],
        const _PolicyList(),
        gap,
        const _Settings(),
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(overview.disclaimer, style: muted),
        ),
      ],
    );
  }

  Future<void> _targetSheet(
    BuildContext context,
    String kind,
    String currency,
    Money? current,
  ) => showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    showDragHandle: true,
    builder: (BuildContext _) =>
        TargetSheet(coverKind: kind, currency: currency, current: current),
  );
}

/// The headline: the next premium waiting (or that none is due soon) and
/// how many policies are in grace or lapsed.
class _Hero extends StatelessWidget {
  const _Hero({required this.overview});

  final InsuranceOverview overview;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final InsuranceUpcomingPremium? next = overview.upcoming.isEmpty
        ? null
        : overview.upcoming.first;
    final InsuranceCounts c = overview.counts;
    return HeroSurface(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(l10n.insUpcomingTitle, style: theme.textTheme.titleMedium),
          const SizedBox(height: Insets.sm),
          if (next == null)
            Text(l10n.insNothingDue, style: theme.textTheme.bodyLarge)
          else ...<Widget>[
            MoneyText(next.amount, style: theme.textTheme.headlineMedium),
            const SizedBox(height: Insets.xs),
            Text(
              <String>[
                next.label,
                LocalDates.display(next.dueOn, locale: locale),
                dueInText(l10n, next.daysLeft),
              ].join(' · '),
              style: theme.textTheme.bodyLarge,
            ),
          ],
          const SizedBox(height: Insets.sm),
          Text(
            l10n.insCountsLine(c.active, c.inGrace, c.lapsed),
            style: theme.textTheme.bodyMedium,
          ),
        ],
      ),
    );
  }
}

/// A premium waiting to be paid: the policy, the amount, the date and its
/// state (icon and words).
class UpcomingPremiumTile extends StatelessWidget {
  /// Creates the tile.
  const UpcomingPremiumTile({required this.premium, super.key});

  /// The premium.
  final InsuranceUpcomingPremium premium;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final InsuranceUpcomingPremium u = premium;
    final (String state, StatusTone tone, IconData icon) = dueStateLabel(
      l10n,
      u.state.json,
    );
    return ListTile(
      leading: Icon(insuranceKindIcon(u.kind.json)),
      title: Text(u.label),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            <String>[
              if ((u.insurerLabel ?? '').isNotEmpty) u.insurerLabel!,
              LocalDates.display(u.dueOn, locale: locale),
              dueInText(l10n, u.daysLeft),
            ].join(' · '),
          ),
          const SizedBox(height: Insets.xs),
          StatusLabel(text: state, tone: tone, icon: icon),
        ],
      ),
      trailing: ConstrainedBox(
        constraints: BoxConstraints(
          maxWidth: MediaQuery.sizeOf(context).width * 0.35,
        ),
        child: MoneyText(
          u.amount,
          style: Theme.of(context).textTheme.titleMedium,
          textAlign: TextAlign.end,
        ),
      ),
      onTap: () => context.push(AppRoutes.insurancePolicy(u.policyId)),
    );
  }
}

/// Premiums per year of one currency with every part and the formula (R6).
class _PremiumsPerYear extends StatelessWidget {
  const _PremiumsPerYear({required this.premiums});

  final InsurancePremiumsPerYear premiums;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final TextStyle? muted = theme.textTheme.bodySmall?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final InsurancePremiumsPerYear p = premiums;
    return SectionCard(
      title: l10n.insPremiumsPerYearTitle(p.currency),
      children: <Widget>[
        DetailRow(
          label: l10n.insPremiumsPerYearTotal,
          child: MoneyText(p.total, style: theme.textTheme.titleMedium),
        ),
        for (final InsurancePremiumYearPart part in p.parts)
          DetailRow(
            label: part.label,
            value: l10n.insPremiumTimes(
              formatMoneyText(part.premium, locale),
              formatMoneyText(part.perYear, locale),
              part.timesPerYear,
            ),
          ),
        if (p.singlePremiums > 0)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(l10n.insSinglePremiumsLeftOut(p.singlePremiums)),
          ),
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(p.formula, style: muted),
        ),
      ],
    );
  }
}

class _PolicyList extends ConsumerStatefulWidget {
  const _PolicyList();

  @override
  ConsumerState<_PolicyList> createState() => _PolicyListState();
}

class _PolicyListState extends ConsumerState<_PolicyList> {
  String _status = 'open';

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<InsurancePolicy>> list = ref.watch(
      insurancePoliciesProvider(_status),
    );
    return SectionCard(
      title: l10n.insPoliciesTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: SegmentedButton<String>(
            segments: <ButtonSegment<String>>[
              ButtonSegment<String>(
                value: 'open',
                label: Text(l10n.insFilterOpen),
              ),
              ButtonSegment<String>(
                value: 'ended',
                label: Text(l10n.insFilterEnded),
              ),
              ButtonSegment<String>(
                value: 'all',
                label: Text(l10n.insFilterAll),
              ),
            ],
            selected: <String>{_status},
            onSelectionChanged: (Set<String> s) =>
                setState(() => _status = s.first),
          ),
        ),
        const SizedBox(height: Insets.sm),
        switch (list) {
          AsyncData<List<InsurancePolicy>>(:final List<InsurancePolicy> value)
              when value.isEmpty =>
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Text(
                _status == 'ended' ? l10n.insNoEnded : l10n.insNoPolicies,
              ),
            ),
          AsyncData<List<InsurancePolicy>>(
            :final List<InsurancePolicy> value,
          ) =>
            Column(
              children: <Widget>[
                for (final InsurancePolicy p in value) PolicyTile(policy: p),
              ],
            ),
          AsyncError<List<InsurancePolicy>>(:final Object error) => Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: ErrorStateView(
              error: error,
              onRetry: () => ref.invalidate(insurancePoliciesProvider(_status)),
            ),
          ),
          _ => Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Semantics(
              label: l10n.loadingLabel,
              child: const LinearProgressIndicator(),
            ),
          ),
        },
      ],
    );
  }
}

/// A policy in a list: its label, kind, insurer, the next premium and its
/// status (icon and words).
class PolicyTile extends StatelessWidget {
  /// Creates the tile.
  const PolicyTile({required this.policy, super.key});

  /// The policy.
  final InsurancePolicy policy;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final InsurancePolicy p = policy;
    final String? next = p.nextDueOn;
    return ListTile(
      leading: Icon(insuranceKindIcon(p.kind.json)),
      title: Text(p.label),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            <String>[
              insuranceKindLabel(l10n, p.kind.json),
              if ((p.insurerLabel ?? '').isNotEmpty) p.insurerLabel!,
              if (next != null)
                l10n.insNextPremium(LocalDates.display(next, locale: locale)),
              if (p.termEnded) l10n.insTermEnded,
            ].join(' · '),
          ),
          const SizedBox(height: Insets.xs),
          policyStatusChip(l10n, p.status.json),
        ],
      ),
      trailing: p.term.premium == null
          ? null
          : ConstrainedBox(
              constraints: BoxConstraints(
                maxWidth: MediaQuery.sizeOf(context).width * 0.35,
              ),
              child: MoneyText(
                p.term.premium!,
                style: Theme.of(context).textTheme.titleMedium,
                textAlign: TextAlign.end,
              ),
            ),
      onTap: () => context.push(AppRoutes.insurancePolicy(p.id)),
    );
  }
}

/// The three reminder switches (each can be turned off).
class _Settings extends ConsumerStatefulWidget {
  const _Settings();

  @override
  ConsumerState<_Settings> createState() => _SettingsState();
}

class _SettingsState extends ConsumerState<_Settings> {
  bool _busy = false;

  Future<void> _save(InsuranceSettings s, InsuranceSettingsInput input) async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy = true);
    try {
      await ref
          .read(insuranceControllerProvider)
          .run((api) => api.saveSettings(input));
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, insuranceErrorText(l10n, error));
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
    final AsyncValue<InsuranceSettings> settings = ref.watch(
      insuranceSettingsProvider,
    );
    final InsuranceSettings? s = settings.value;
    if (s == null) {
      return settings.hasError
          ? SectionCard(
              title: l10n.insRemindersTitle,
              children: <Widget>[
                Padding(
                  padding: const EdgeInsets.all(Insets.md),
                  child: ErrorStateView(
                    error: settings.error!,
                    onRetry: () => ref.invalidate(insuranceSettingsProvider),
                  ),
                ),
              ],
            )
          : const SizedBox.shrink();
    }
    InsuranceSettingsInput input({bool? due, bool? grace, bool? ends}) =>
        InsuranceSettingsInput(
          remindPremiumDue: due ?? s.remindPremiumDue,
          remindInGrace: grace ?? s.remindInGrace,
          remindPolicyEnds: ends ?? s.remindPolicyEnds,
          version: s.version,
        );
    return SectionCard(
      title: l10n.insRemindersTitle,
      children: <Widget>[
        SwitchListTile(
          title: Text(l10n.insRemindDue),
          subtitle: Text(l10n.insRemindDueHelp),
          value: s.remindPremiumDue,
          onChanged: _busy ? null : (bool on) => _save(s, input(due: on)),
        ),
        SwitchListTile(
          title: Text(l10n.insRemindGrace),
          subtitle: Text(l10n.insRemindGraceHelp),
          value: s.remindInGrace,
          onChanged: _busy ? null : (bool on) => _save(s, input(grace: on)),
        ),
        SwitchListTile(
          title: Text(l10n.insRemindEnds),
          subtitle: Text(l10n.insRemindEndsHelp),
          value: s.remindPolicyEnds,
          onChanged: _busy ? null : (bool on) => _save(s, input(ends: on)),
        ),
      ],
    );
  }
}

/// Sets or removes the person's own cover target for a kind and currency.
class TargetSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const TargetSheet({
    required this.coverKind,
    required this.currency,
    required this.current,
    super.key,
  });

  /// life or health.
  final String coverKind;

  /// The currency.
  final String currency;

  /// The target now, if one is set.
  final Money? current;

  @override
  ConsumerState<TargetSheet> createState() => _TargetSheetState();
}

class _TargetSheetState extends ConsumerState<TargetSheet> {
  late final TextEditingController _amount = TextEditingController(
    text: widget.current?.amount ?? '',
  );
  String? _error;
  bool _busy = false;

  @override
  void dispose() {
    _amount.dispose();
    super.dispose();
  }

  Future<void> _save(String target) async {
    final AppLocalizations l10n = context.l10n;
    if (target.isNotEmpty && double.tryParse(target) == null) {
      setState(() => _error = l10n.insAmountInvalid);
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref
          .read(insuranceControllerProvider)
          .run(
            (api) => api.setTarget(
              InsuranceCoverTargetInput(
                coverKind: InsuranceCoverTargetInputCoverKind.fromJson(
                  widget.coverKind,
                ),
                currency: widget.currency,
                target: target,
              ),
            ),
          );
      if (mounted) {
        Navigator.of(context).pop();
      }
    } on Object catch (e) {
      if (mounted) {
        setState(() => _error = insuranceErrorText(l10n, e));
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
    final bool life = widget.coverKind == 'life';
    return InsuranceSheetFrame(
      title: life ? l10n.insTargetLifeTitle : l10n.insTargetHealthTitle,
      error: _error,
      busy: _busy,
      saveLabel: l10n.insSave,
      onSave: () => _save(_amount.text.trim()),
      children: <Widget>[
        Text(l10n.insTargetHelp),
        const SizedBox(height: Insets.sm),
        TextField(
          controller: _amount,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          decoration: InputDecoration(
            labelText: l10n.insTargetAmount(widget.currency),
          ),
        ),
        if (widget.current != null)
          Align(
            alignment: AlignmentDirectional.centerStart,
            child: TextButton(
              onPressed: _busy ? null : () => _save(''),
              child: Text(l10n.insRemoveTarget),
            ),
          ),
      ],
    );
  }
}

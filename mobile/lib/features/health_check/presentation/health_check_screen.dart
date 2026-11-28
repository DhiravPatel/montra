import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/health_check/application/health_check_providers.dart';
import 'package:montra_mobile/features/health_check/data/health_check_api.dart';
import 'package:montra_mobile/features/health_check/domain/health_check_display.dart';
import 'package:montra_mobile/features/health_check/presentation/health_check_widgets.dart';

/// The Money Health Check (WAVE4 §5): "x of y measures in the good band"
/// (no score), each measure with its figure, band in words, thresholds,
/// formula and inputs with links, and "Save snapshot" (at most once a
/// day). Nothing here is advice.
class HealthCheckScreen extends ConsumerWidget {
  /// Creates the screen.
  const HealthCheckScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.hcTitle),
        actions: <Widget>[
          IconButton(
            tooltip: l10n.hcSettingsTooltip,
            icon: const Icon(Icons.tune),
            onPressed: () => context.push(AppRoutes.healthCheckSettings),
          ),
        ],
      ),
      body: AsyncValueView<HealthCheck>(
        value: ref.watch(healthCheckProvider),
        loadingLabel: l10n.hcLoading,
        onRetry: () => ref.invalidate(healthCheckProvider),
        data: (HealthCheck c) => _Body(check: c),
      ),
    );
  }
}

class _Body extends StatelessWidget {
  const _Body({required this.check});

  final HealthCheck check;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final List<HealthMeasure> shown = <HealthMeasure>[
      for (final HealthMeasure m in check.measures)
        if (m.band != HealthMeasureBand.hidden) m,
    ];
    final List<HealthMeasure> hidden = <HealthMeasure>[
      for (final HealthMeasure m in check.measures)
        if (m.band == HealthMeasureBand.hidden) m,
    ];
    final HealthHeadline h = check.headline;
    const Widget gap = SizedBox(height: Insets.md);
    return ScrollableContent(
      children: <Widget>[
        HeroSurface(
          child: Semantics(
            container: true,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(l10n.hcHeroTitle, style: theme.textTheme.titleMedium),
                const SizedBox(height: Insets.sm),
                Text(
                  l10n.hcHeadline(h.good, h.shown),
                  style: theme.textTheme.headlineMedium,
                ),
                const SizedBox(height: Insets.xs),
                Text(l10n.hcHeroCounts(h.watch, h.attention, h.notEnoughData)),
              ],
            ),
          ),
        ),
        gap,
        _SnapshotBar(check: check),
        gap,
        Text(l10n.hcNoteRules, style: muted),
        const SizedBox(height: Insets.xs),
        Text(l10n.hcNoteBase(check.baseCurrency), style: muted),
        if (check.liquidSource ==
            HealthCheckLiquidSource.defaultValue) ...<Widget>[
          const SizedBox(height: Insets.xs),
          Text(l10n.hcLiquidDefault, style: muted),
        ],
        if (h.shown > 0 && h.notEnoughData >= h.shown - 1) ...<Widget>[
          gap,
          Text(l10n.hcEmptyHint),
        ],
        gap,
        if (shown.isEmpty)
          Text(l10n.hcAllHidden)
        else
          for (final HealthMeasure m in shown) ...<Widget>[
            HealthMeasureCard(measure: m),
            gap,
          ],
        if (hidden.isNotEmpty)
          SectionCard(
            title: l10n.hcHiddenTitle,
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(
                  hidden
                      .map(
                        (HealthMeasure m) =>
                            healthMeasureName(l10n, m.key.json),
                      )
                      .join(', '),
                ),
              ),
            ],
          ),
      ],
    );
  }
}

/// The snapshot status and "Save snapshot" (disabled once one was saved
/// today; a retry reuses its idempotency key).
class _SnapshotBar extends ConsumerStatefulWidget {
  const _SnapshotBar({required this.check});

  final HealthCheck check;

  @override
  ConsumerState<_SnapshotBar> createState() => _SnapshotBarState();
}

class _SnapshotBarState extends ConsumerState<_SnapshotBar> {
  bool _busy = false;
  String? _key;

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy = true);
    final String key = _key ??= Idempotency.generateKey();
    try {
      await ref.read(healthCheckApiProvider).saveSnapshot(key: key);
      _key = null;
      ref.read(healthCheckRevisionProvider.notifier).bump();
      if (mounted) {
        showSnack(context, l10n.hcSnapshotSaved);
      }
    } on Object catch (error) {
      if (mounted) {
        showSnack(context, healthErrorText(l10n, error));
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
    final String locale = Localizations.localeOf(context).toString();
    final HealthSnapshotStatus s = widget.check.snapshots;
    final String? last = s.lastSnapshotOn;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        FilledButton.tonalIcon(
          onPressed: _busy || s.savedToday ? null : _save,
          icon: const Icon(Icons.save_outlined),
          label: Text(l10n.hcSaveSnapshot),
        ),
        const SizedBox(height: Insets.xs),
        if (s.savedToday) Text(l10n.hcSavedToday),
        Text(
          last == null
              ? l10n.hcNoSnapshot
              : l10n.hcLastSnapshot(LocalDates.display(last, locale: locale)),
        ),
        Text(
          l10n.hcNextMonthly(
            LocalDates.display(s.nextMonthlyOn, locale: locale),
          ),
        ),
      ],
    );
  }
}

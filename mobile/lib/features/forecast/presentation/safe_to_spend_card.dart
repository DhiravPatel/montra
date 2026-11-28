import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/forecast/application/forecast_providers.dart';
import 'package:montra_mobile/features/forecast/domain/forecast_display.dart';
import 'package:montra_mobile/features/forecast/presentation/forecast_screen.dart';

/// The Home widget `safe_to_spend`: what is safe to spend per currency
/// until the next income ("Short by X before a date" when the scheduled
/// outflows and buffers are more than the balance), low days ahead, with
/// its own loading, empty and error states. Opens the forecast.
class SafeToSpendDashboardCard extends ConsumerWidget {
  /// Creates the card; [title] is the widget's name.
  const SafeToSpendDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final AsyncValue<SafeToSpendSummary> v = ref.watch(safeToSpendProvider);
    final SafeToSpendSummary? data = v.value;
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final List<Widget> children;
    if (data == null) {
      children = <Widget>[
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: v.hasError && !v.isLoading
              ? _ErrorBody(
                  error: v.error!,
                  onRetry: () => ref.invalidate(safeToSpendProvider),
                )
              : Semantics(
                  label: l10n.loadingLabel,
                  child: const LinearProgressIndicator(),
                ),
        ),
      ];
    } else if (!data.hasAccounts) {
      children = <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(l10n.forecastCardNoAccounts, style: muted),
        ),
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
            child: TextButton(
              onPressed: () => context.push(AppRoutes.accounts),
              child: Text(l10n.forecastEmptyAction),
            ),
          ),
        ),
      ];
    } else if (data.safeToSpend.isEmpty) {
      children = <Widget>[
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(l10n.forecastSafeNone, style: muted),
        ),
      ];
    } else {
      children = <Widget>[
        for (final SafeToSpend s in data.safeToSpend)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.xs,
            ),
            child: SafeToSpendHeadline(
              safe: s,
              horizonDays: data.horizonDays,
              compact: true,
            ),
          ),
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: Insets.md,
            vertical: Insets.xs,
          ),
          child: data.lowDays > 0
              ? StatusLabel(
                  text: l10n.forecastLowDaysSummary(
                    data.lowDays,
                    data.firstLowOn == null
                        ? ''
                        : LocalDates.display(data.firstLowOn!, locale: locale),
                  ),
                  tone: StatusTone.caution,
                  icon: Icons.warning_amber_outlined,
                )
              : Text(l10n.forecastNoLowDays, style: muted),
        ),
        if (data.excludedCount > 0)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              l10n.forecastExcludedCount(data.excludedCount),
              style: muted,
            ),
          ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(l10n.forecastNoteOnlyScheduled, style: muted),
        ),
      ];
    }
    return SectionCard(
      title: title,
      trailing: TextButton(
        onPressed: () => context.push(AppRoutes.forecast),
        child: Text(l10n.forecastOpen),
      ),
      children: children,
    );
  }
}

/// The card's failed load: permission denied, or the error with a retry.
class _ErrorBody extends StatelessWidget {
  const _ErrorBody({required this.error, required this.onRetry});

  final Object error;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final bool denied =
        error is ApiException && (error as ApiException).isPermissionDenied;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        if (denied) ...<Widget>[
          Text(
            l10n.errorPermissionTitle,
            style: Theme.of(context).textTheme.titleSmall,
          ),
          Text(l10n.errorPermissionBody),
        ] else
          Text(forecastErrorText(l10n, error)),
        TextButton(onPressed: onRetry, child: Text(l10n.actionRetry)),
      ],
    );
  }
}

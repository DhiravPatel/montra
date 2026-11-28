import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/features/insurance/application/insurance_providers.dart';
import 'package:montra_mobile/features/insurance/domain/insurance_display.dart';
import 'package:montra_mobile/features/insurance/presentation/insurance_screen.dart';

/// The Home widget `insurance` ("Premiums coming up", `GET
/// /insurance/summary`): each open policy's next premium due within 30
/// days or already past due, with its own loading, empty and error
/// states.
class InsuranceDashboardCard extends ConsumerWidget {
  /// Creates the card; [title] is the widget's name.
  const InsuranceDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<InsuranceSummary> s = ref.watch(insuranceSummaryProvider);
    final InsuranceSummary? data = s.value;
    final TextStyle? muted = Theme.of(context).textTheme.bodyMedium
        ?.copyWith(color: Theme.of(context).colorScheme.onSurfaceVariant);
    final List<Widget> children;
    if (data == null) {
      children = <Widget>[
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: s.hasError && !s.isLoading
              ? _ErrorBody(
                  error: s.error!,
                  onRetry: () => ref.invalidate(insuranceSummaryProvider),
                )
              : Semantics(
                  label: l10n.loadingLabel,
                  child: const LinearProgressIndicator(),
                ),
        ),
      ];
    } else if (!data.hasPolicies) {
      children = <Widget>[
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(l10n.insCardEmpty, style: muted),
        ),
      ];
    } else if (data.upcoming.isEmpty) {
      children = <Widget>[
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(l10n.insCardNothingDue, style: muted),
        ),
      ];
    } else {
      children = <Widget>[
        for (final InsuranceUpcomingPremium u in data.upcoming)
          UpcomingPremiumTile(premium: u),
        if (data.more > 0)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(l10n.insCardMore(data.more), style: muted),
          ),
      ];
    }
    return SectionCard(
      title: title,
      children: <Widget>[
        ...children,
        // Under the content rather than next to the heading: at 200 % text
        // the label is wider than the heading row and would overflow.
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
          child: Align(
            alignment: AlignmentDirectional.centerStart,
            child: TextButton(
              onPressed: () => context.push(AppRoutes.insurance),
              child: Text(l10n.insOpen),
            ),
          ),
        ),
      ],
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
          Text(insuranceErrorText(l10n, error)),
        TextButton(onPressed: onRetry, child: Text(l10n.actionRetry)),
      ],
    );
  }
}

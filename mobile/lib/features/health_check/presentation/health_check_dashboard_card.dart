import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/features/health_check/application/health_check_providers.dart';
import 'package:montra_mobile/features/health_check/domain/health_check_display.dart';

/// The Home widget `health_check` (`GET /health-check/summary`): "x of y
/// in the good band" and the measures in the attention band by name, with
/// its own loading and error states. No score.
class HealthCheckDashboardCard extends ConsumerWidget {
  /// Creates the card; [title] is the widget's name.
  const HealthCheckDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final AsyncValue<HealthCheckSummary> s = ref.watch(healthSummaryProvider);
    final HealthCheckSummary? data = s.value;
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final Widget body;
    if (data == null) {
      body = s.hasError && !s.isLoading
          ? _ErrorBody(
              error: s.error!,
              onRetry: () => ref.invalidate(healthSummaryProvider),
            )
          : Semantics(
              label: l10n.loadingLabel,
              child: const LinearProgressIndicator(),
            );
    } else if (data.headline.shown == 0) {
      body = Text(l10n.hcAllHidden, style: muted);
    } else {
      body = Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            l10n.hcHeadline(data.headline.good, data.headline.shown),
            style: theme.textTheme.titleLarge,
          ),
          const SizedBox(height: Insets.xs),
          Text(
            data.attention.isEmpty
                ? l10n.hcCardNoAttention
                : l10n.hcCardAttention(
                    data.attention
                        .map(
                          (HealthCheckSummaryAttentionItem k) =>
                              healthMeasureName(l10n, k.json),
                        )
                        .join(', '),
                  ),
          ),
          const SizedBox(height: Insets.xs),
          Text(l10n.hcCardNote, style: muted),
        ],
      );
    }
    return SectionCard(
      title: title,
      children: <Widget>[
        Padding(padding: const EdgeInsets.all(Insets.md), child: body),
        // Under the content: at 200 % text the label is wider than the
        // heading row and would overflow.
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
          child: Align(
            alignment: AlignmentDirectional.centerStart,
            child: TextButton(
              onPressed: () => context.push(AppRoutes.healthCheck),
              child: Text(l10n.hcCardOpen),
            ),
          ),
        ),
      ],
    );
  }
}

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
          Text(healthErrorText(l10n, error)),
        TextButton(onPressed: onRetry, child: Text(l10n.actionRetry)),
      ],
    );
  }
}

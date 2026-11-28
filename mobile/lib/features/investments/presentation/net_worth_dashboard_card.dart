import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/investments/application/investments_providers.dart';
import 'package:montra_mobile/features/investments/domain/investments_display.dart';

/// The Home widget `net_worth`: today's net worth per currency (never
/// added together), with its own loading, empty and error states.
class NetWorthDashboardCard extends ConsumerWidget {
  /// Creates the card; [title] is the widget's name.
  const NetWorthDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    const NetWorthQuery query = (days: 30, display: '');
    final AsyncValue<NetWorthTimeline> t = ref.watch(netWorthProvider(query));
    final NetWorthTimeline? data = t.value;
    final List<Widget> children;
    if (data == null) {
      children = <Widget>[
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: t.hasError && !t.isLoading
              ? _ErrorBody(
                  error: t.error!,
                  onRetry: () => ref.invalidate(netWorthProvider(query)),
                )
              : Semantics(
                  label: l10n.loadingLabel,
                  child: const LinearProgressIndicator(),
                ),
        ),
      ];
    } else if (data.current.currencies.isEmpty) {
      children = <Widget>[
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(
            l10n.invNetWorthEmpty,
            style: Theme.of(context).textTheme.bodyMedium?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ),
      ];
    } else {
      children = <Widget>[
        for (final NetWorthParts p in data.current.currencies)
          DetailRow(label: p.currency, child: MoneyText(p.total)),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(l10n.invRecordedNote),
        ),
      ];
    }
    return SectionCard(
      title: title,
      trailing: TextButton(
        onPressed: () => context.push(AppRoutes.netWorth),
        child: Text(l10n.invOpenNetWorth),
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
          Text(investmentsErrorText(l10n, error)),
        TextButton(onPressed: onRetry, child: Text(l10n.actionRetry)),
      ],
    );
  }
}

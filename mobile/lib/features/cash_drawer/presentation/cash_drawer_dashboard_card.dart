import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/cash_drawer/application/cash_drawer_providers.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/cash_drawer_widgets.dart';

/// Envelopes shown per drawer on the card (the drawer screen lists all).
const int dashboardEnvelopesShown = 4;

/// The Home widget `cash_drawer`: each cash account's balance, when it was
/// last counted and its first envelopes with Unassigned, and a Count
/// button. Loads its own data (`GET /cash-drawer`) with its own loading,
/// empty and error states.
class CashDrawerDashboardCard extends ConsumerWidget {
  /// Creates the card titled [title].
  const CashDrawerDashboardCard({required this.title, super.key});

  /// The widget's name.
  final String title;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final AsyncValue<List<CashDrawerDto>> drawers = ref.watch(
      cashDrawersProvider,
    );
    final List<Widget> body;
    if (drawers.hasError && !drawers.isLoading) {
      final Object error = drawers.error!;
      final bool denied = error is ApiException && error.isPermissionDenied;
      body = <Widget>[
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: NoticeBanner(
            tone: NoticeTone.error,
            title: denied
                ? l10n.errorPermissionTitle
                : l10n.dashboardCashDrawerError,
            message: denied
                ? l10n.errorPermissionBody
                : describeSectionError(context, error),
            action: OutlinedButton(
              onPressed: () => ref.invalidate(cashDrawersProvider),
              child: Text(l10n.actionRetry),
            ),
          ),
        ),
      ];
    } else if (drawers.value case final List<CashDrawerDto> list) {
      body = list.isEmpty
          ? <Widget>[
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(
                      l10n.dashboardCashDrawerEmpty,
                      style: theme.textTheme.titleSmall,
                    ),
                    const SizedBox(height: Insets.xs),
                    Text(l10n.dashboardCashDrawerEmptyBody),
                    const SizedBox(height: Insets.sm),
                    OutlinedButton.icon(
                      style: OutlinedButton.styleFrom(
                        minimumSize: const Size(48, 48),
                      ),
                      onPressed: () => context.push(AppRoutes.newAccount),
                      icon: const Icon(Icons.add),
                      label: Text(l10n.dashboardCashDrawerAdd),
                    ),
                  ],
                ),
              ),
            ]
          : <Widget>[
              for (int i = 0; i < list.length; i++) ...<Widget>[
                if (i > 0) const Divider(height: 1),
                _DrawerEntry(drawer: list[i]),
              ],
            ];
    } else {
      body = <Widget>[CompactLoading(label: l10n.dashboardCashDrawerLoading)];
    }
    return SectionCard(
      title: title,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(
            l10n.dashboardCashDrawerScope,
            style: theme.textTheme.bodySmall,
          ),
        ),
        ...body,
      ],
    );
  }
}

class _DrawerEntry extends ConsumerWidget {
  const _DrawerEntry({required this.drawer});

  final CashDrawerDto drawer;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final DateTime? last = drawer.lastCountedAt;
    final List<CashEnvelopeBriefDto> shown = drawer.envelopes
        .take(dashboardEnvelopesShown)
        .toList();
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.sm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          InkWell(
            onTap: () => context.push(AppRoutes.cashDrawer(drawer.accountId)),
            child: ConstrainedBox(
              constraints: const BoxConstraints(minHeight: 48),
              child: MergeSemantics(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(
                      drawer.accountName,
                      style: theme.textTheme.titleMedium,
                    ),
                    MoneyText(
                      drawer.balance,
                      style: theme.textTheme.titleLarge,
                    ),
                    Text(
                      last == null
                          ? l10n.dashboardCashDrawerNeverCounted
                          : l10n.dashboardCashDrawerLastCounted(
                              formatDateTime(last, locale: locale),
                            ),
                      style: theme.textTheme.bodySmall,
                    ),
                  ],
                ),
              ),
            ),
          ),
          if (shown.isNotEmpty) ...<Widget>[
            const SizedBox(height: Insets.xs),
            Semantics(
              container: true,
              label: l10n.dashboardCashDrawerEnvelopes(drawer.accountName),
              explicitChildNodes: true,
              child: Column(
                children: <Widget>[
                  for (final CashEnvelopeBriefDto e in shown)
                    _EnvelopeLine(
                      name: e.name,
                      color: e.color,
                      balance: e.balance,
                    ),
                  _EnvelopeLine(
                    name: l10n.dashboardCashDrawerUnassigned,
                    balance: drawer.unassigned,
                  ),
                ],
              ),
            ),
          ],
          if (drawer.envelopes.length > dashboardEnvelopesShown)
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton(
                style: TextButton.styleFrom(minimumSize: const Size(48, 48)),
                onPressed: () =>
                    context.push(AppRoutes.cashDrawer(drawer.accountId)),
                child: Text(
                  l10n.dashboardCashDrawerAllEnvelopes(drawer.envelopes.length),
                ),
              ),
            ),
          const SizedBox(height: Insets.xs),
          Align(
            alignment: AlignmentDirectional.centerStart,
            child: OutlinedButton.icon(
              style: OutlinedButton.styleFrom(minimumSize: const Size(48, 48)),
              onPressed: drawer.status == CashDrawerDtoStatus.active
                  ? () => context.push(AppRoutes.cashCount(drawer.accountId))
                  : null,
              icon: const Icon(Icons.calculate_outlined),
              label: Text(l10n.dashboardCashDrawerCount(drawer.accountName)),
            ),
          ),
        ],
      ),
    );
  }
}

class _EnvelopeLine extends ConsumerWidget {
  const _EnvelopeLine({required this.name, required this.balance, this.color});

  final String name;
  final String? color;
  final Money balance;

  @override
  Widget build(BuildContext context, WidgetRef ref) => MergeSemantics(
    child: Padding(
      padding: const EdgeInsets.symmetric(vertical: Insets.xs),
      child: Row(
        children: <Widget>[
          if (color != null)
            EnvelopeSwatch(color!, size: 12)
          else
            const SizedBox(width: 12),
          const SizedBox(width: Insets.sm),
          Expanded(child: Text(name)),
          const SizedBox(width: Insets.sm),
          Flexible(child: MoneyText(balance, textAlign: TextAlign.end)),
        ],
      ),
    ),
  );
}

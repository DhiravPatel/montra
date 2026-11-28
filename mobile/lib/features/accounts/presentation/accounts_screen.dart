import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/help/help_guide.dart';
import 'package:montra_mobile/core/help/help_guide_button.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/accounts/domain/account_types.dart';
import 'package:montra_mobile/features/accounts/presentation/account_widgets.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_held_line.dart';

/// Accounts list: grouped by type with ledger balances, server totals per
/// currency, and an option to include archived and closed accounts.
class AccountsScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const AccountsScreen({super.key});

  @override
  ConsumerState<AccountsScreen> createState() => _AccountsScreenState();
}

class _AccountsScreenState extends ConsumerState<AccountsScreen> {
  bool _showArchived = false;

  Future<void> _refresh() async {
    ref
      ..invalidate(accountsProvider(_showArchived))
      ..invalidate(accountTotalsProvider);
    try {
      await ref.read(accountsProvider(_showArchived).future);
    } on Object {
      // Shown by the list state.
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<AccountDto>> accounts = ref.watch(
      accountsProvider(_showArchived),
    );
    return Scaffold(
      appBar: AppBar(
        actions: const <Widget>[HelpGuideButton(HelpGuide.balances)],
        title: Text(l10n.accountsTitle),
        bottom: accounts.isLoading && accounts.hasValue
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
      ),
      floatingActionButton: FloatingActionButton.extended(
        heroTag: null,
        onPressed: () => context.push(AppRoutes.newAccount),
        icon: const Icon(Icons.add),
        label: Text(l10n.accountAdd),
      ),
      body: AsyncValueView<List<AccountDto>>(
        value: accounts,
        onRetry: _refresh,
        data: (List<AccountDto> list) => RefreshIndicator(
          onRefresh: _refresh,
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.only(bottom: 96),
            children: <Widget>[
              SwitchListTile(
                title: Text(l10n.accountsShowArchived),
                value: _showArchived,
                onChanged: (bool value) =>
                    setState(() => _showArchived = value),
              ),
              if (list.isEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: Insets.lg),
                  child: MessageStateView(
                    icon: Icons.account_balance_wallet_outlined,
                    title: l10n.accountsEmptyTitle,
                    body: l10n.accountsEmptyBody,
                    action: FilledButton.icon(
                      onPressed: () => context.push(AppRoutes.newAccount),
                      icon: const Icon(Icons.add),
                      label: Text(l10n.accountAddFirst),
                    ),
                  ),
                )
              else ...<Widget>[
                const _TotalsCard(),
                const KittyHeldLine(accountId: null),
                for (final AccountGroup group in groupAccounts(
                  list,
                )) ...<Widget>[
                  Padding(
                    padding: const EdgeInsets.fromLTRB(
                      Insets.md,
                      Insets.lg,
                      Insets.md,
                      Insets.xs,
                    ),
                    child: Semantics(
                      header: true,
                      child: Text(
                        l10n.accountGroupHeading(
                          accountTypeLabel(l10n, group.type),
                          group.accounts.length,
                        ),
                        style: Theme.of(context).textTheme.titleMedium,
                      ),
                    ),
                  ),
                  for (final AccountDto account in group.accounts) ...<Widget>[
                    AccountTile(
                      account: account,
                      onTap: () =>
                          context.push(AppRoutes.accountDetail(account.id)),
                    ),
                    // Kitty money kept here is not the user's own.
                    KittyHeldLine(accountId: account.id),
                  ],
                ],
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _TotalsCard extends ConsumerWidget {
  const _TotalsCard();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<BalanceTotals>> totals = ref.watch(
      accountTotalsProvider,
    );
    final List<BalanceTotals>? data = totals.value;
    if (data == null || data.isEmpty) {
      return const SizedBox.shrink();
    }
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: Insets.md),
      child: SectionCard(
        title: l10n.accountsTotalsTitle,
        children: <Widget>[
          for (final BalanceTotals t in data) ...<Widget>[
            if (data.length > 1)
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  Insets.md,
                  Insets.sm,
                  Insets.md,
                  0,
                ),
                child: Text(
                  l10n.currencyHeading(t.currency),
                  style: Theme.of(context).textTheme.labelLarge,
                ),
              ),
            Padding(
              padding: const EdgeInsets.fromLTRB(
                Insets.md,
                Insets.sm,
                Insets.md,
                Insets.sm,
              ),
              child: HeroSurface(child: _TotalsHero(totals: t)),
            ),
          ],
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.xs,
              Insets.md,
              Insets.sm,
            ),
            child: Text(
              l10n.trackedBalanceNote,
              style: Theme.of(context).textTheme.bodySmall?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// One currency's totals on the hero surface: net worth as the headline,
/// then what you have and what you owe. A widget of its own so the theme it
/// reads is the hero's.
class _TotalsHero extends ConsumerWidget {
  const _TotalsHero({required this.totals});

  final BalanceTotals totals;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    Widget figure(String label, Money money, {required bool headline}) =>
        MergeSemantics(
          child: Semantics(
            label: '$label: ${formatMoney(context, ref, money)}',
            excludeSemantics: true,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(label, style: muted),
                const SizedBox(height: Insets.xs),
                MoneyText(
                  money,
                  style: headline
                      ? theme.textTheme.headlineLarge
                      : theme.textTheme.titleMedium,
                ),
              ],
            ),
          ),
        );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        figure(l10n.netWorthLabel, totals.netWorth, headline: true),
        const SizedBox(height: Insets.md),
        const Divider(),
        const SizedBox(height: Insets.md),
        Wrap(
          spacing: Insets.xl,
          runSpacing: Insets.sm + Insets.xs,
          children: <Widget>[
            figure(l10n.assetsLabel, totals.assets, headline: false),
            figure(l10n.liabilitiesLabel, totals.liabilities, headline: false),
          ],
        ),
      ],
    );
  }
}

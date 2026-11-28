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
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/credit_cards/application/credit_cards_providers.dart';
import 'package:montra_mobile/features/credit_cards/data/credit_cards_api.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_codes.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_display.dart';
import 'package:montra_mobile/features/credit_cards/presentation/card_manage_sheet.dart';
import 'package:montra_mobile/features/credit_cards/presentation/cards_widgets.dart';

/// Credit cards: every managed card with its utilization, next due date
/// and status and interest-free days; credit-card accounts that can be
/// managed here; and archived cards to restore. Everything comes from the
/// person's own statements and transactions: nothing is linked to a bank.
class CardsScreen extends ConsumerWidget {
  /// Creates the screen.
  const CardsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CardsOverview> overview = ref.watch(cardsOverviewProvider);
    Future<void> refresh() async {
      ref.invalidate(cardsOverviewProvider);
      try {
        await ref.read(cardsOverviewProvider.future);
      } on Object {
        // Shown by the screen state.
      }
    }

    return Scaffold(
      appBar: AppBar(title: Text(l10n.cardsTitle)),
      body: AsyncValueView<CardsOverview>(
        value: overview,
        onRetry: refresh,
        loadingLabel: l10n.cardsLoading,
        isEmpty: (CardsOverview o) =>
            o.cards.isEmpty &&
            o.archivedCards.isEmpty &&
            o.availableAccounts.isEmpty,
        empty: MessageStateView(
          icon: Icons.credit_card_outlined,
          title: l10n.cardsEmptyTitle,
          body: l10n.cardsEmptyBody,
          action: FilledButton.icon(
            onPressed: () => context.push(AppRoutes.newAccount),
            icon: const Icon(Icons.add),
            label: Text(l10n.cardsAddAccount),
          ),
        ),
        data: (CardsOverview o) => RefreshIndicator(
          onRefresh: refresh,
          child: _Body(overview: o),
        ),
      ),
    );
  }
}

class _Body extends StatelessWidget {
  const _Body({required this.overview});

  final CardsOverview overview;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final CardsOverview o = overview;
    final ColorScheme scheme = theme.colorScheme;
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: scheme.onSurfaceVariant,
    );
    const EdgeInsets gap = EdgeInsets.only(bottom: Insets.sm + Insets.xs);
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.sm, Insets.md, 96),
      children: <Widget>[
        if (o.cards.isEmpty)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(l10n.cardsNoneManaged, style: muted),
          ),
        for (final CardModel c in o.cards)
          Padding(
            padding: gap,
            child: CardTile(card: c),
          ),
        if (o.availableAccounts.isNotEmpty)
          Padding(
            padding: gap,
            child: SectionCard(
              title: l10n.cardsManageTitle,
              children: <Widget>[
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                  child: Text(l10n.cardsManageIntro, style: muted),
                ),
                for (final CardAccountOption a in o.availableAccounts)
                  ListTile(
                    leading: ExcludeSemantics(
                      child: CircleAvatar(
                        backgroundColor: scheme.primaryContainer,
                        foregroundColor: scheme.onPrimaryContainer,
                        child: const Icon(Icons.add_card_outlined),
                      ),
                    ),
                    title: Text(a.name),
                    subtitle: Text(
                      <String>[a.currency, ?cardLast4Text(a.last4)].join(' · '),
                    ),
                    trailing: const Icon(Icons.chevron_right),
                    onTap: () => showManageCardSheet(context, account: a),
                  ),
              ],
            ),
          ),
        if (o.archivedCards.isNotEmpty)
          SectionCard(
            title: l10n.cardsArchivedTitle,
            children: <Widget>[
              for (final CardModel c in o.archivedCards) _ArchivedRow(card: c),
            ],
          ),
        Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Text(
            '${l10n.cardsFairUse(o.cards.length, o.maxCards)}\n'
            '${l10n.cardsNotLinked}',
            style: theme.textTheme.bodySmall?.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
        ),
      ],
    );
  }
}

/// A managed card: name, last 4 digits, utilization, next due date with
/// its status and interest-free days.
class CardTile extends StatelessWidget {
  /// Creates the tile.
  const CardTile({required this.card, super.key});

  /// The card.
  final CardModel card;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final CardModel c = card;
    final CardNextDue? next = c.nextDue;
    final CardUtilization? u = c.utilization;
    final CardInterestFree? free = c.interestFree;
    return Card(
      child: InkWell(
        onTap: () => context.push(AppRoutes.creditCard(c.id)),
        child: Padding(
          padding: const EdgeInsets.all(Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  ExcludeSemantics(
                    child: CircleAvatar(
                      backgroundColor: theme.colorScheme.surfaceContainerHigh,
                      foregroundColor: theme.colorScheme.onSurfaceVariant,
                      child: const Icon(Icons.credit_card_outlined),
                    ),
                  ),
                  const SizedBox(width: Insets.sm + Insets.xs),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        Text(c.name, style: theme.textTheme.titleMedium),
                        Text(
                          <String>[
                            ?cardLast4Text(c.last4),
                            ?c.institutionLabel,
                            c.currency,
                          ].join(' · '),
                          style: theme.textTheme.bodyMedium?.copyWith(
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
              const SizedBox(height: Insets.sm + Insets.xs),
              if (c.needsCycleDays)
                StatusLabel(
                  text: l10n.cardsNeedsCycleDays,
                  tone: StatusTone.caution,
                  icon: Icons.event_busy_outlined,
                ),
              if (u != null)
                UtilizationBar(utilization: u)
              else ...<Widget>[
                Wrap(
                  spacing: Insets.xs,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: <Widget>[
                    Text(l10n.cardsBalance),
                    MoneyText(c.balance, style: theme.textTheme.titleMedium),
                  ],
                ),
                Text(
                  l10n.cardsNoLimit,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
              if (next != null) ...<Widget>[
                const SizedBox(height: Insets.sm),
                Wrap(
                  spacing: Insets.sm,
                  runSpacing: Insets.xs,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: <Widget>[
                    Text(
                      l10n.cardsNextDue(
                        LocalDates.display(next.dueDate, locale: locale),
                      ),
                    ),
                    CardStatusChip(next.status.json),
                    if (next.estimated) const EstimateLabel(),
                  ],
                ),
              ],
              if (free != null) ...<Widget>[
                const SizedBox(height: Insets.sm),
                InterestFreeText(interestFree: free),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _ArchivedRow extends ConsumerWidget {
  const _ArchivedRow({required this.card});

  final CardModel card;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ColorScheme scheme = Theme.of(context).colorScheme;
    return ListTile(
      leading: ExcludeSemantics(
        child: CircleAvatar(
          backgroundColor: scheme.surfaceContainerHigh,
          foregroundColor: scheme.onSurfaceVariant,
          child: const Icon(Icons.inventory_2_outlined),
        ),
      ),
      title: Text(card.name),
      subtitle: Text(
        <String>[
          ?cardLast4Text(card.last4),
          l10n.cardsArchivedLabel,
        ].join(' · '),
      ),
      onTap: () => context.push(AppRoutes.creditCard(card.id)),
      trailing: TextButton(
        onPressed: () => _restore(context, ref),
        child: Text(
          l10n.cardsRestore,
          semanticsLabel: l10n.cardsRestoreNamed(card.name),
        ),
      ),
    );
  }

  Future<void> _restore(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final CardsRevision revision = ref.read(cardsRevisionProvider.notifier);
    try {
      await ref
          .read(creditCardsApiProvider)
          .unarchive(card.id, version: card.version);
      revision.bump();
      if (context.mounted) {
        showSnack(context, l10n.cardsRestored);
      }
    } on Object catch (error) {
      if (isCardVersionConflict(error)) {
        ref.invalidate(cardsOverviewProvider);
      }
      if (context.mounted) {
        showSnack(context, cardsError(l10n, error));
      }
    }
  }
}

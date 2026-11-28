import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/intl.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/description_code.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/charts.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/cash_drawer/application/cash_drawer_providers.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/cash_drawer/domain/cash_drawer_display.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/atm_sheet.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/cash_drawer_widgets.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/envelope_sheets.dart';
import 'package:montra_mobile/features/labels/application/paged_list.dart';
import 'package:montra_mobile/features/labels/presentation/load_more_footer.dart';

/// A cash account's drawer: the tracked balance and last count, Count
/// cash, the ATM and deposit shortcuts, envelopes, recent cash
/// transactions with their envelope, the count history, the cash leak and
/// the count reminder.
class CashDrawerScreen extends ConsumerWidget {
  /// Creates the screen for the cash account [accountId].
  const CashDrawerScreen({required this.accountId, super.key});

  /// The cash account.
  final String accountId;

  void _refresh(WidgetRef ref) {
    ref
      ..invalidate(cashDrawerProvider(accountId))
      ..invalidate(cashEnvelopeBoardProvider(accountId))
      ..invalidate(cashEnvelopeTransactionsProvider(accountId))
      ..invalidate(cashCountHistoryProvider(accountId))
      ..invalidate(cashLeakProvider(accountId));
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CashDrawerDto> drawer = ref.watch(
      cashDrawerProvider(accountId),
    );
    final CashDrawerDto? loaded = drawer.value;
    final Widget body;
    if (loaded != null) {
      final bool active = loaded.status == CashDrawerDtoStatus.active;
      body = RefreshIndicator(
        onRefresh: () async {
          _refresh(ref);
          try {
            await ref.read(cashDrawerProvider(accountId).future);
          } on Object {
            // Shown by the screen state.
          }
        },
        child: ListView(
          padding: const EdgeInsets.all(Insets.md),
          physics: const AlwaysScrollableScrollPhysics(),
          children: <Widget>[
            Text(
              l10n.cashDrawerDescription,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: Insets.md),
            if (!active) ...<Widget>[
              const InactiveDrawerNotice(),
              const SizedBox(height: Insets.md),
            ],
            _SummaryCard(drawer: loaded),
            const SizedBox(height: Insets.md),
            _EnvelopeBoardSection(drawer: loaded),
            const SizedBox(height: Insets.md),
            _TransactionsSection(drawer: loaded),
            _HistorySection(accountId: accountId),
            const SizedBox(height: Insets.md),
            _LeakSection(accountId: accountId),
            const SizedBox(height: Insets.md),
            _ReminderSection(drawer: loaded),
            const SizedBox(height: Insets.lg),
          ],
        ),
      );
    } else if (drawer.hasError && !drawer.isLoading) {
      body = CashDrawerErrorState(
        error: drawer.error!,
        accountId: accountId,
        onRetry: () => ref.invalidate(cashDrawerProvider(accountId)),
      );
    } else {
      body = LoadingStateView(label: l10n.cashDrawerLoading);
    }
    return Scaffold(
      appBar: AppBar(
        title: Text(
          loaded == null
              ? l10n.cashDrawerAccountAction
              : l10n.cashDrawerTitle(loaded.accountName),
        ),
        bottom: drawer.isLoading && drawer.hasValue
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
      ),
      body: body,
    );
  }
}

class _SummaryCard extends StatelessWidget {
  const _SummaryCard({required this.drawer});

  final CashDrawerDto drawer;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final bool active = drawer.status == CashDrawerDtoStatus.active;
    return SectionCard(
      title: l10n.cashDrawerSummaryTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            Insets.sm,
            Insets.md,
            Insets.sm,
          ),
          child: HeroSurface(child: _DrawerHero(drawer: drawer)),
        ),
        if (active)
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                FilledButton.icon(
                  style: FilledButton.styleFrom(
                    minimumSize: const Size(48, 56),
                  ),
                  onPressed: () =>
                      context.push(AppRoutes.cashCount(drawer.accountId)),
                  icon: const Icon(Icons.calculate_outlined),
                  label: Text(l10n.cashDrawerCountCash),
                ),
                const SizedBox(height: Insets.sm),
                OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                    minimumSize: const Size(48, 52),
                  ),
                  onPressed: () => showAtmSheet(
                    context,
                    drawer: drawer,
                    mode: AtmMode.withdraw,
                  ),
                  icon: const Icon(Icons.local_atm_outlined),
                  label: Text(l10n.cashDrawerAtmWithdrawAction),
                ),
                const SizedBox(height: Insets.sm),
                OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                    minimumSize: const Size(48, 52),
                  ),
                  onPressed: () => showAtmSheet(
                    context,
                    drawer: drawer,
                    mode: AtmMode.deposit,
                  ),
                  icon: const Icon(Icons.account_balance_outlined),
                  label: Text(l10n.cashDrawerAtmDepositAction),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

/// The drawer's tracked balance on the hero surface, then when it was last
/// counted and what that count was off by. A widget of its own so the theme
/// it reads is the hero's.
class _DrawerHero extends ConsumerWidget {
  const _DrawerHero({required this.drawer});

  final CashDrawerDto drawer;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final DateTime? last = drawer.lastCountedAt;
    final CashLastCountDto? lastCount = drawer.lastCount;
    final String lastText = last == null
        ? l10n.cashDrawerSummaryNever
        : formatDateTime(last, locale: locale);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        MergeSemantics(
          child: Semantics(
            label:
                '${l10n.cashDrawerSummaryBalance}: '
                '${formatMoney(context, ref, drawer.balance)}',
            excludeSemantics: true,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text(l10n.cashDrawerSummaryBalance, style: muted),
                const SizedBox(height: Insets.xs),
                MoneyText(drawer.balance, style: theme.textTheme.headlineLarge),
              ],
            ),
          ),
        ),
        const SizedBox(height: Insets.md),
        const Divider(),
        const SizedBox(height: Insets.md),
        Wrap(
          spacing: Insets.xl,
          runSpacing: Insets.sm + Insets.xs,
          children: <Widget>[
            MergeSemantics(
              child: Semantics(
                label: '${l10n.cashDrawerSummaryLastCounted}: $lastText',
                excludeSemantics: true,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(l10n.cashDrawerSummaryLastCounted, style: muted),
                    const SizedBox(height: Insets.xs),
                    Text(lastText, style: theme.textTheme.titleMedium),
                  ],
                ),
              ),
            ),
            if (lastCount != null &&
                lastCount.status != CashLastCountDtoStatus.matched)
              MergeSemantics(
                child: Semantics(
                  label:
                      '${l10n.cashDrawerSummaryLastDifference}: '
                      '${formatMoney(context, ref, lastCount.difference)}, '
                      '${countStatusLabel(l10n, lastCount.status.json)}',
                  excludeSemantics: true,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(l10n.cashDrawerSummaryLastDifference, style: muted),
                      const SizedBox(height: Insets.xs),
                      Wrap(
                        spacing: Insets.sm,
                        runSpacing: Insets.xs,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        children: <Widget>[
                          MoneyText(
                            lastCount.difference,
                            style: theme.textTheme.titleMedium,
                          ),
                          StatusLabel(
                            text: countStatusLabel(l10n, lastCount.status.json),
                            tone: countStatusTone(lastCount.status.json),
                          ),
                        ],
                      ),
                    ],
                  ),
                ),
              ),
          ],
        ),
      ],
    );
  }
}

enum _EnvelopeAction { edit, archive }

class _EnvelopeBoardSection extends ConsumerWidget {
  const _EnvelopeBoardSection({required this.drawer});

  final CashDrawerDto drawer;

  Future<void> _archive(
    BuildContext context,
    WidgetRef ref,
    CashEnvelopeDto e,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final bool confirmed = await showConfirmDialog(
      context,
      title: l10n.cashDrawerEnvelopesArchiveTitle(e.name),
      body: l10n.cashDrawerEnvelopesArchiveBody,
      confirmLabel: l10n.cashDrawerEnvelopesArchiveConfirm,
    );
    if (!confirmed || !context.mounted) {
      return;
    }
    try {
      await ref
          .read(cashDrawerApiProvider)
          .archiveEnvelope(e.id, version: e.version);
      if (context.mounted) {
        cashDrawerChanged(ref);
        showSnack(context, l10n.cashDrawerEnvelopesArchived);
      }
    } on ApiException catch (error) {
      if (isStaleCashData(error)) {
        cashDrawerChanged(ref);
      }
      if (context.mounted) {
        showSnack(
          context,
          error.code == ErrorObjectCode.versionConflict
              ? l10n.cashDrawerEnvelopesArchiveReloaded
              : cashDrawerErrorMessage(
                  l10n,
                  error,
                  locale: locale,
                  currency: drawer.currency,
                ),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final bool active = drawer.status == CashDrawerDtoStatus.active;
    return SectionState<CashEnvelopeBoardDto>(
      title: l10n.cashDrawerEnvelopesTitle,
      description: l10n.cashDrawerEnvelopesDescription,
      errorTitle: l10n.cashDrawerEnvelopesError,
      value: ref.watch(cashEnvelopeBoardProvider(drawer.accountId)),
      onRetry: () =>
          ref.invalidate(cashEnvelopeBoardProvider(drawer.accountId)),
      builder: (CashEnvelopeBoardDto board) {
        final List<CashEnvelopeDto> envelopes = activeEnvelopes(board);
        return <Widget>[
          if (envelopes.isEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: Insets.md,
                vertical: Insets.sm,
              ),
              child: Text(
                l10n.cashDrawerEnvelopesEmpty,
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          for (final CashEnvelopeDto e in envelopes)
            _EnvelopeTile(
              envelope: e,
              active: active,
              onCount: () => context.push(
                AppRoutes.cashCount(drawer.accountId, envelopeId: e.id),
              ),
              onAction: (_EnvelopeAction action) => switch (action) {
                _EnvelopeAction.edit => showEnvelopeForm(
                  context,
                  board: board,
                  envelope: e,
                ),
                _EnvelopeAction.archive => _archive(context, ref, e),
              },
            ),
          if (envelopes.isNotEmpty) const Divider(height: 1),
          EnvelopeBalanceRow(
            name: l10n.cashDrawerEnvelopesUnassigned,
            balance: board.unassigned,
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              l10n.cashDrawerEnvelopesSumLabel(
                formatMoney(context, ref, board.balance),
              ),
              style: theme.textTheme.bodySmall,
            ),
          ),
          if (active)
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.sm,
                children: <Widget>[
                  FilledButton.tonalIcon(
                    style: FilledButton.styleFrom(
                      minimumSize: const Size(48, 48),
                    ),
                    onPressed: () => showEnvelopeForm(context, board: board),
                    icon: const Icon(Icons.add),
                    label: Text(l10n.cashDrawerEnvelopesAdd),
                  ),
                  if (envelopes.isNotEmpty) ...<Widget>[
                    OutlinedButton.icon(
                      style: OutlinedButton.styleFrom(
                        minimumSize: const Size(48, 48),
                      ),
                      onPressed: () => showSplitSheet(context, board: board),
                      icon: const Icon(Icons.call_split),
                      label: Text(l10n.cashDrawerEnvelopesFill),
                    ),
                    OutlinedButton.icon(
                      style: OutlinedButton.styleFrom(
                        minimumSize: const Size(48, 48),
                      ),
                      onPressed: () => showMoveSheet(context, board: board),
                      icon: const Icon(Icons.swap_horiz),
                      label: Text(l10n.cashDrawerEnvelopesMove),
                    ),
                  ],
                  OutlinedButton.icon(
                    style: OutlinedButton.styleFrom(
                      minimumSize: const Size(48, 48),
                    ),
                    onPressed: () =>
                        showCashExpenseSheet(context, board: board),
                    icon: const Icon(Icons.remove_circle_outline),
                    label: Text(l10n.cashDrawerExpenseOpen),
                  ),
                ],
              ),
            ),
        ];
      },
    );
  }
}

class _EnvelopeTile extends ConsumerWidget {
  const _EnvelopeTile({
    required this.envelope,
    required this.active,
    required this.onCount,
    required this.onAction,
  });

  final CashEnvelopeDto envelope;
  final bool active;
  final VoidCallback onCount;
  final ValueChanged<_EnvelopeAction> onAction;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final CashEnvelopeDto e = envelope;
    final Money? target = e.monthlyTarget;
    final String? category = e.categoryName;
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        Insets.md,
        Insets.sm,
        Insets.xs,
        Insets.sm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.only(top: Insets.xs),
                child: EnvelopeSwatch(e.color),
              ),
              const SizedBox(width: Insets.sm),
              Expanded(
                child: MergeSemantics(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(e.name, style: theme.textTheme.titleMedium),
                      MoneyText(e.balance, style: theme.textTheme.titleMedium),
                      if (target != null)
                        Text(
                          '${l10n.cashDrawerEnvelopesTargetOf}: '
                          '${formatMoney(context, ref, target)}',
                          style: theme.textTheme.bodySmall,
                        ),
                      if (category != null)
                        Text(
                          l10n.cashDrawerEnvelopesLinkedTo(category),
                          style: theme.textTheme.bodySmall,
                        ),
                      if (e.negative)
                        Padding(
                          padding: const EdgeInsets.only(top: Insets.xs),
                          child: StatusLabel(
                            text: l10n.cashDrawerEnvelopesNegative,
                            tone: StatusTone.caution,
                            icon: Icons.warning_amber_outlined,
                          ),
                        ),
                    ],
                  ),
                ),
              ),
              if (active)
                PopupMenuButton<_EnvelopeAction>(
                  tooltip: l10n.cashDrawerEnvelopesActions(e.name),
                  onSelected: onAction,
                  itemBuilder: (BuildContext context) =>
                      <PopupMenuEntry<_EnvelopeAction>>[
                        PopupMenuItem<_EnvelopeAction>(
                          value: _EnvelopeAction.edit,
                          child: Text(l10n.cashDrawerEnvelopesEdit(e.name)),
                        ),
                        PopupMenuItem<_EnvelopeAction>(
                          value: _EnvelopeAction.archive,
                          child: Text(l10n.cashDrawerEnvelopesArchive(e.name)),
                        ),
                      ],
                ),
            ],
          ),
          if (active)
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton.icon(
                style: TextButton.styleFrom(minimumSize: const Size(48, 48)),
                onPressed: onCount,
                icon: const Icon(Icons.calculate_outlined),
                label: Text(l10n.cashDrawerEnvelopesCount(e.name)),
              ),
            ),
        ],
      ),
    );
  }
}

class _TransactionsSection extends ConsumerWidget {
  const _TransactionsSection({required this.drawer});

  final CashDrawerDto drawer;

  Future<void> _assign(
    BuildContext context,
    WidgetRef ref,
    CashEnvelopeBoardDto board,
    CashEnvelopeTransactionDto t,
    String label,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final Picked<String>? picked = await pickEnvelope(
      context,
      board: board,
      title: l10n.cashDrawerTransactionsEnvelopeFor(label),
      selected: t.envelopeId,
    );
    if (picked == null || !context.mounted || picked.value == t.envelopeId) {
      return;
    }
    final String? id = picked.value;
    final CashEnvelopeChoice envelope = id == null
        ? const CashEnvelopeChoice(mode: CashEnvelopeChoiceMode.unassigned)
        : CashEnvelopeChoice(
            mode: CashEnvelopeChoiceMode.envelope,
            envelopeId: id,
          );
    final CashDrawerApi api = ref.read(cashDrawerApiProvider);
    NegativeEnvelopeChoice choice = (cover: null, allowNegative: false);
    // At most twice: as picked, then (after the below-zero warning) with
    // the person's choice.
    for (int attempt = 0; attempt < 2; attempt++) {
      try {
        await api.assignEnvelope(
          t.transactionId,
          CashEnvelopeAssignInput(
            envelope: envelope,
            cover: choice.cover,
            allowNegative: choice.allowNegative ? true : null,
          ),
        );
        if (context.mounted) {
          cashDrawerChanged(ref);
          showSnack(context, l10n.cashDrawerTransactionsMoved);
        }
        return;
      } on ApiException catch (error) {
        if (!context.mounted) {
          return;
        }
        final ({String available, String shortfall})? warning = negativeWarning(
          error,
        );
        if (warning != null && attempt == 0) {
          unawaited(HapticFeedback.heavyImpact());
          final NegativeEnvelopeChoice? decided =
              await showNegativeEnvelopeSheet(
                context,
                board: board,
                paidFrom: id,
                warning: warning,
                intro: l10n.cashDrawerTransactionsWarningIntro(
                  envelopeNameOf(l10n, board, id),
                ),
              );
          if (decided == null || !context.mounted) {
            return;
          }
          choice = decided;
          continue;
        }
        if (isStaleCashData(error)) {
          cashDrawerChanged(ref);
        }
        showSnack(
          context,
          cashDrawerErrorMessage(
            l10n,
            error,
            locale: locale,
            currency: drawer.currency,
          ),
        );
        return;
      }
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final CashEnvelopeBoardDto? board = ref
        .watch(cashEnvelopeBoardProvider(drawer.accountId))
        .value;
    // Without envelopes there is nothing to choose between.
    if (board == null || activeEnvelopes(board).isEmpty) {
      return const SizedBox.shrink();
    }
    final bool active = drawer.status == CashDrawerDtoStatus.active;
    return Padding(
      padding: const EdgeInsets.only(bottom: Insets.md),
      child: SectionState<List<CashEnvelopeTransactionDto>>(
        title: l10n.cashDrawerTransactionsTitle,
        description: l10n.cashDrawerTransactionsDescription,
        errorTitle: l10n.cashDrawerTransactionsError,
        value: ref.watch(cashEnvelopeTransactionsProvider(drawer.accountId)),
        onRetry: () =>
            ref.invalidate(cashEnvelopeTransactionsProvider(drawer.accountId)),
        builder: (List<CashEnvelopeTransactionDto> list) => <Widget>[
          if (list.isEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: Insets.md,
                vertical: Insets.sm,
              ),
              child: Text(
                l10n.cashDrawerTransactionsEmpty,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          for (final CashEnvelopeTransactionDto t in list)
            _transactionTile(context, ref, board, t, active, locale),
        ],
      ),
    );
  }

  Widget _transactionTile(
    BuildContext context,
    WidgetRef ref,
    CashEnvelopeBoardDto board,
    CashEnvelopeTransactionDto t,
    bool active,
    String locale,
  ) {
    final AppLocalizations l10n = context.l10n;
    final String label =
        t.description ??
        descriptionCodeLabel(l10n, t.descriptionCode?.json) ??
        t.categoryName ??
        switch (t.typeValue) {
          CashEnvelopeTransactionDtoType.expense =>
            l10n.cashDrawerTransactionsTypeExpense,
          CashEnvelopeTransactionDtoType.income =>
            l10n.cashDrawerTransactionsTypeIncome,
          _ => l10n.cashDrawerTransactionsTypeOther,
        };
    final bool changeable =
        active &&
        (t.typeValue == CashEnvelopeTransactionDtoType.expense ||
            t.typeValue == CashEnvelopeTransactionDtoType.income);
    final String envelope = l10n.cashDrawerTransactionsEnvelopeValue(
      t.envelopeName ?? l10n.cashDrawerEnvelopesUnassigned,
    );
    return ListTile(
      minTileHeight: 56,
      title: Text(label),
      subtitle: Text(
        '${LocalDates.display(t.localDate, locale: locale)} · $envelope',
      ),
      trailing: ConstrainedBox(
        constraints: BoxConstraints(
          maxWidth: MediaQuery.sizeOf(context).width * 0.4,
        ),
        child: MoneyText(
          t.amount,
          flow: t.direction == CashEnvelopeTransactionDtoDirection.outflow
              ? MoneyFlow.outflow
              : MoneyFlow.inflow,
          style: Theme.of(context).textTheme.titleMedium,
          textAlign: TextAlign.end,
        ),
      ),
      onTap: changeable ? () => _assign(context, ref, board, t, label) : null,
    );
  }
}

class _HistorySection extends ConsumerWidget {
  const _HistorySection({required this.accountId});

  final String accountId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ThemeData theme = Theme.of(context);
    return SectionState<PagedList<CashCountDto>>(
      title: l10n.cashDrawerHistoryTitle,
      errorTitle: l10n.cashDrawerHistoryError,
      value: ref.watch(cashCountHistoryProvider(accountId)),
      onRetry: () => ref.invalidate(cashCountHistoryProvider(accountId)),
      builder: (PagedList<CashCountDto> list) => <Widget>[
        if (list.items.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.sm,
            ),
            child: Text(
              l10n.cashDrawerHistoryEmpty,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        for (final CashCountDto c in list.items)
          MergeSemantics(
            key: ValueKey<String>('count-${c.id}'),
            child: Semantics(
              button: true,
              onTapHint: l10n.cashDrawerHistoryOpenHint,
              child: InkWell(
                onTap: () =>
                    context.push(AppRoutes.cashCountDetail(accountId, c.id)),
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: Insets.md,
                    vertical: Insets.sm,
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(
                        <String>[
                          formatDateTime(c.countedAt, locale: locale),
                          ?c.envelopeName,
                        ].join(' · '),
                        style: theme.textTheme.titleSmall,
                      ),
                      Text(
                        '${l10n.cashDrawerHistoryCounted} '
                        '${formatMoney(context, ref, c.total)} · '
                        '${l10n.cashDrawerHistoryDifference} '
                        '${formatMoney(context, ref, c.difference)}',
                      ),
                      const SizedBox(height: Insets.xs),
                      StatusLabel(
                        text: countStatusLabel(l10n, c.status.json),
                        tone: countStatusTone(c.status.json),
                      ),
                      if (c.balanceChangedSince)
                        Padding(
                          padding: const EdgeInsets.only(top: Insets.xs),
                          child: Text(
                            <String>[
                              l10n.cashDrawerHistoryChangedSince,
                              if (c.changedBy case final Money by)
                                l10n.cashDrawerHistoryChangedBy(
                                  formatMoney(context, ref, by),
                                ),
                            ].join(' '),
                            style: theme.textTheme.bodySmall,
                          ),
                        ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        LoadMoreFooter(
          list: list,
          onLoadMore: () =>
              ref.read(cashCountHistoryProvider(accountId).notifier).loadMore(),
        ),
      ],
    );
  }
}

/// A month bucket (`YYYY-MM` or `YYYY-MM-DD`) as `Nov 2026`.
String leakMonthLabel(String month, String locale) => LocalDates.displayMonth(
  month.length == 7 ? '$month-01' : month,
  locale: locale,
);

/// Basis points as a percentage (display only), or a dash when unknown.
String leakShare(AppLocalizations l10n, int? bp, String locale) {
  if (bp == null) {
    return l10n.cashDrawerLeakNoShare;
  }
  try {
    return NumberFormat.decimalPercentPattern(
      locale: locale.replaceAll('-', '_'),
      decimalDigits: 1,
    ).format(bp / 10000);
  } on Object {
    return '${bp ~/ 100}.${bp % 100 ~/ 10}%';
  }
}

class _LeakSection extends ConsumerWidget {
  const _LeakSection({required this.accountId});

  final String accountId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return SectionState<CashLeakReport>(
      title: l10n.cashDrawerLeakTitle,
      description: l10n.cashDrawerLeakDescription,
      errorTitle: l10n.cashDrawerLeakError,
      value: ref.watch(cashLeakProvider(accountId)),
      onRetry: () => ref.invalidate(cashLeakProvider(accountId)),
      builder: (CashLeakReport report) {
        final CashLeakAccountDto? account = report.accounts.firstOrNull;
        if (account == null || account.months.isEmpty) {
          return <Widget>[
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Text(
                l10n.cashDrawerLeakEmpty,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          ];
        }
        final List<CashLeakMonthDto> months = account.months;
        final bool hasLeak = months.any(
          (CashLeakMonthDto m) => m.unexplained.amountMinor != 0,
        );
        // Bar heights only: the amounts themselves are the server's.
        int max = 0;
        for (final CashLeakMonthDto m in months) {
          final int v = m.unexplained.amountMinor.abs();
          if (v > max) {
            max = v;
          }
        }
        return <Widget>[
          AccessibleChart(
            summary: hasLeak
                ? l10n.cashDrawerLeakSummary(
                    formatMoney(context, ref, account.unexplained),
                    leakShare(l10n, account.unexplainedShareBp, locale),
                  )
                : l10n.cashDrawerLeakNone,
            legend: LegendItem(
              style: BarStyle.filled,
              label: l10n.cashDrawerLeakUnexplained,
            ),
            chart: GroupedColumns(
              styles: const <BarStyle>[BarStyle.filled],
              groups: <ColumnGroup>[
                for (final CashLeakMonthDto m in months)
                  ColumnGroup(
                    label: leakMonthLabel(m.month, locale),
                    fractions: <double>[
                      if (max == 0)
                        0
                      else
                        m.unexplained.amountMinor.abs() / max,
                    ],
                  ),
              ],
            ),
            table: Column(
              children: <Widget>[
                for (final CashLeakMonthDto m in months)
                  _LeakRow(month: m, locale: locale),
              ],
            ),
          ),
        ];
      },
    );
  }
}

class _LeakRow extends ConsumerWidget {
  const _LeakRow({required this.month, required this.locale});

  final CashLeakMonthDto month;
  final String locale;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String label = leakMonthLabel(month.month, locale);
    final String unexplained = formatMoney(context, ref, month.unexplained);
    final String spending = formatMoney(context, ref, month.cashSpending);
    final String share = leakShare(l10n, month.unexplainedShareBp, locale);
    return Semantics(
      label: l10n.cashDrawerLeakRow(label, unexplained, spending, share),
      excludeSemantics: true,
      child: ListTile(
        title: Text(label),
        subtitle: Text(
          '${l10n.cashDrawerLeakUnexplained}: $unexplained\n'
          '${l10n.cashDrawerLeakSpending}: $spending\n'
          '${l10n.cashDrawerLeakShare}: $share',
        ),
      ),
    );
  }
}

class _ReminderSection extends ConsumerStatefulWidget {
  const _ReminderSection({required this.drawer});

  final CashDrawerDto drawer;

  @override
  ConsumerState<_ReminderSection> createState() => _ReminderSectionState();
}

class _ReminderSectionState extends ConsumerState<_ReminderSection> {
  bool _saving = false;

  Future<void> _choose() async {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final CashDrawerSettingsPatchReminderFrequency? chosen =
        await showOptionSheet<CashDrawerSettingsPatchReminderFrequency>(
          context,
          title: l10n.cashDrawerReminderFrequency,
          selected: CashDrawerSettingsPatchReminderFrequency.fromJson(
            widget.drawer.reminderFrequency.json,
          ),
          options: <SheetOption<CashDrawerSettingsPatchReminderFrequency>>[
            for (final CashDrawerSettingsPatchReminderFrequency f
                in reminderChoices)
              SheetOption<CashDrawerSettingsPatchReminderFrequency>(
                value: f,
                label: reminderLabel(l10n, f.json),
              ),
          ],
        );
    if (chosen == null ||
        !mounted ||
        chosen.json == widget.drawer.reminderFrequency.json) {
      return;
    }
    setState(() => _saving = true);
    try {
      await ref
          .read(cashDrawerApiProvider)
          .updateSettings(
            widget.drawer.accountId,
            CashDrawerSettingsPatch(
              version: widget.drawer.settingsVersion,
              reminderFrequency: chosen,
            ),
          );
      if (mounted) {
        cashDrawerChanged(ref);
        showSnack(context, l10n.cashDrawerReminderSaved);
      }
    } on ApiException catch (error) {
      if (isStaleCashData(error)) {
        cashDrawerChanged(ref);
      }
      if (mounted) {
        showSnack(context, cashDrawerErrorMessage(l10n, error, locale: locale));
      }
    } finally {
      if (mounted) {
        setState(() => _saving = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final DateTime? next = widget.drawer.nextReminderAt;
    final bool active = widget.drawer.status == CashDrawerDtoStatus.active;
    return SectionCard(
      title: l10n.cashDrawerReminderTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Text(
                l10n.cashDrawerReminderDescription,
                style: Theme.of(context).textTheme.bodySmall,
              ),
              const SizedBox(height: Insets.sm),
              SelectorField(
                label: l10n.cashDrawerReminderFrequency,
                value: reminderLabel(
                  l10n,
                  widget.drawer.reminderFrequency.json,
                ),
                icon: Icons.notifications_outlined,
                enabled: active && !_saving,
                onTap: active && !_saving ? _choose : null,
              ),
              if (next != null) ...<Widget>[
                const SizedBox(height: Insets.sm),
                Text(
                  l10n.cashDrawerReminderNext(
                    formatDateTime(next, locale: locale),
                  ),
                ),
              ],
              const SizedBox(height: Insets.sm),
            ],
          ),
        ),
      ],
    );
  }
}

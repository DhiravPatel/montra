import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/think_twice/application/think_twice_providers.dart';
import 'package:montra_mobile/features/think_twice/domain/think_twice_display.dart';
import 'package:montra_mobile/features/think_twice/presentation/item_detail_screen.dart';
import 'package:montra_mobile/features/think_twice/presentation/think_twice_sheets.dart';
import 'package:montra_mobile/features/think_twice/presentation/think_twice_widgets.dart';

/// The decision screen: the price now and when added, the buddy's answer,
/// the related budget, what is due before the next income and the
/// person's regret history, then Buy, Skip (optionally planned into a
/// goal) or Wait longer. Figures are the server's, exactly as the Budgets
/// and Calendar screens show them; currencies are never added together.
class ThinkTwiceDecisionScreen extends ConsumerWidget {
  /// Creates the screen.
  const ThinkTwiceDecisionScreen({required this.itemId, super.key});

  /// The item.
  final String itemId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<WishlistDecision> decision = ref.watch(
      thinkTwiceDecisionProvider(itemId),
    );
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.ttDecisionTitle),
        bottom: decision.isLoading && decision.hasValue
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
      ),
      body: ThinkTwiceValueView<WishlistDecision>(
        value: decision,
        loadingLabel: l10n.ttDecisionLoading,
        onRetry: () => ref.invalidate(thinkTwiceDecisionProvider(itemId)),
        data: (WishlistDecision d) => RefreshIndicator(
          onRefresh: () async {
            ref.invalidate(thinkTwiceDecisionProvider(itemId));
            try {
              await ref.read(thinkTwiceDecisionProvider(itemId).future);
            } on Object {
              // Shown by the screen state.
            }
          },
          child: _DecisionBody(decision: d),
        ),
      ),
    );
  }
}

class _DecisionBody extends ConsumerWidget {
  const _DecisionBody({required this.decision});

  final WishlistDecision decision;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final WishlistItem item = decision.item;
    final ThinkTwiceStatus status = ThinkTwiceStatus.of(item.status.json);
    final WishlistBuddy? buddy = item.buddy;
    final WishlistHistory? history = decision.history;
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.only(bottom: Insets.xl),
      children: <Widget>[
        ContentFrame(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Semantics(
                header: true,
                child: Text(item.name, style: theme.textTheme.headlineSmall),
              ),
              const SizedBox(height: Insets.sm),
              if (status == ThinkTwiceStatus.waiting) ...<Widget>[
                NoticeBanner(message: l10n.ttDecisionNotReady),
                const SizedBox(height: Insets.sm),
              ] else if (status != ThinkTwiceStatus.readyToDecide) ...<Widget>[
                NoticeBanner(
                  message: l10n.ttDecisionAlready(
                    thinkTwiceStatusLabel(l10n, status),
                  ),
                  action: TextButton(
                    onPressed: () => context.pushReplacement(
                      AppRoutes.thinkTwiceItem(item.id),
                    ),
                    child: Text(l10n.ttViewItem),
                  ),
                ),
                const SizedBox(height: Insets.sm),
              ],
            ],
          ),
        ),
        ContentFrame(
          child: SectionCard(
            title: l10n.ttPriceSection,
            children: <Widget>[
              DetailRow(
                label: l10n.ttPriceNow,
                child: MoneyText(
                  decision.priceNow,
                  style: theme.textTheme.titleMedium,
                ),
              ),
              DetailRow(
                label: l10n.ttDecisionPriceAdded,
                child: MoneyText(decision.priceAdded),
              ),
              Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: Insets.md,
                  vertical: Insets.xs,
                ),
                child: PriceChangeText(decision.priceChange, showSame: true),
              ),
            ],
          ),
        ),
        if (buddy != null)
          ContentFrame(
            child: SectionCard(
              title: l10n.ttDecisionBuddy,
              children: <Widget>[BuddyAnswerView(buddy: buddy)],
            ),
          ),
        _BudgetCheck(check: decision.budgetCheck),
        _BeforeIncome(before: decision.beforeIncome),
        if (history != null)
          ContentFrame(
            child: SectionCard(
              title: l10n.ttHistory,
              children: <Widget>[
                Padding(
                  padding: const EdgeInsets.all(Insets.md),
                  child: Text(
                    l10n.ttHistoryText(
                      history.regret,
                      history.reviews,
                      history.categoryName,
                    ),
                  ),
                ),
              ],
            ),
          ),
        if (decision.noteCodes.isNotEmpty)
          ContentFrame(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                for (final WishlistDecisionNoteCodesItem code
                    in decision.noteCodes)
                  if (_note(l10n, code) case final String text)
                    Padding(
                      padding: const EdgeInsets.only(bottom: Insets.xs),
                      child: Text(text, style: theme.textTheme.bodySmall),
                    ),
              ],
            ),
          ),
        if (status == ThinkTwiceStatus.readyToDecide ||
            status == ThinkTwiceStatus.waiting)
          _DecisionActions(item: item, status: status),
      ],
    );
  }

  static String? _note(
    AppLocalizations l10n,
    WishlistDecisionNoteCodesItem code,
  ) => switch (code) {
    WishlistDecisionNoteCodesItem.budgetSameAsBudgetsScreen =>
      l10n.ttNoteBudgetSame,
    WishlistDecisionNoteCodesItem.billsSameAsCalendar => l10n.ttNoteBillsSame,
    WishlistDecisionNoteCodesItem.currenciesSeparate => l10n.ttNoteCurrencies,
    WishlistDecisionNoteCodesItem.unrecognized => null,
  };
}

class _BudgetCheck extends StatelessWidget {
  const _BudgetCheck({required this.check});

  final WishlistBudgetCheck check;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final WishlistBudgetFigures? now = check.now;
    final WishlistBudgetFigures? after = check.after;
    final String? budgetId = check.budgetId;
    final String? start = check.periodStart;
    final String? end = check.periodEnd;
    final String? name = check.allocationName ?? check.budgetName;
    final List<Widget> rows = switch (check.status) {
      WishlistBudgetCheckStatus.noCategory => <Widget>[
        _Line(l10n.ttBudgetNoCategory),
      ],
      WishlistBudgetCheckStatus.noBudget => <Widget>[_Line(l10n.ttBudgetNone)],
      WishlistBudgetCheckStatus.ok ||
      WishlistBudgetCheckStatus.differentCurrency ||
      WishlistBudgetCheckStatus.unrecognized => <Widget>[
        if (name != null)
          DetailRow(
            label: l10n.ttBudgetName,
            value: check.budgetName != null && check.allocationName != null
                ? '${check.budgetName} · ${check.allocationName}'
                : name,
          ),
        if (start != null && end != null)
          DetailRow(
            label: l10n.ttBudgetPeriod,
            value: LocalDates.displayRange(start, end, locale: locale),
          ),
        if (now != null) ...<Widget>[
          DetailRow(
            label: l10n.ttBudgetRemaining,
            child: MoneyText(now.remaining),
          ),
          if (now.overspent.amountMinor > 0)
            DetailRow(
              label: l10n.ttBudgetOverspent,
              child: MoneyText(now.overspent),
            ),
          _PaceRow(label: l10n.ttBudgetPaceNow, pace: now.pace.json),
        ],
        if (after != null) ...<Widget>[
          DetailRow(
            label: l10n.ttBudgetAfter,
            child: MoneyText(after.remaining),
          ),
          if (after.overspent.amountMinor > 0)
            DetailRow(
              label: l10n.ttBudgetOverspentAfter,
              child: MoneyText(after.overspent),
            ),
          _PaceRow(label: l10n.ttBudgetPaceAfter, pace: after.pace.json),
        ],
        if (check.status == WishlistBudgetCheckStatus.differentCurrency)
          _Line(l10n.ttBudgetOtherCurrency),
        if (budgetId != null)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
            child: Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton(
                onPressed: () => context.push(AppRoutes.budgetDetail(budgetId)),
                child: Text(l10n.ttBudgetView),
              ),
            ),
          ),
      ],
    };
    return ContentFrame(
      child: SectionCard(title: l10n.ttBudgetCheck, children: rows),
    );
  }
}

class _PaceRow extends StatelessWidget {
  const _PaceRow({required this.label, required this.pace});

  final String label;
  final String pace;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return DetailRow(
      label: label,
      child: Align(
        alignment: AlignmentDirectional.centerEnd,
        child: StatusLabel(
          text: budgetPaceText(l10n, pace),
          tone: budgetPaceToneOf(pace),
        ),
      ),
    );
  }
}

class _BeforeIncome extends StatelessWidget {
  const _BeforeIncome({required this.before});

  final WishlistBeforeIncome before;

  static String? _route(WishlistUpcomingItem i) => switch (i.entityType) {
    'bill' => AppRoutes.billDetail(i.entityId),
    'recurring_rule' => AppRoutes.recurringDetail(i.entityId),
    'subscription' => AppRoutes.subscriptionDetail(i.entityId),
    _ => null,
  };

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String? date = before.nextIncomeDate;
    final String name = before.nextIncomeName ?? l10n.ttIncomeFallback;
    if (before.status == WishlistBeforeIncomeStatus.noRecurringIncome ||
        date == null) {
      return ContentFrame(
        child: SectionCard(
          title: l10n.ttBeforeIncome,
          children: <Widget>[_Line(l10n.ttBeforeIncomeNoIncome)],
        ),
      );
    }
    final String when = LocalDates.display(date, locale: locale);
    return ContentFrame(
      child: SectionCard(
        title: l10n.ttBeforeIncome,
        children: <Widget>[
          if (before.items.isEmpty)
            _Line(l10n.ttBeforeIncomeNone(name, when))
          else ...<Widget>[
            for (final Money total in before.totals)
              _Line(
                l10n.ttBeforeIncomeSummary(
                  formatMoneyText(total, locale),
                  name,
                  when,
                ),
              ),
            if (before.withoutAmount > 0)
              _Line(l10n.ttBeforeIncomeWithoutAmount(before.withoutAmount)),
            for (final WishlistUpcomingItem i in before.items)
              ListTile(
                onTap: _route(i) == null
                    ? null
                    : () => context.push(_route(i)!),
                title: Text(i.title),
                subtitle: Text(
                  '${LocalDates.display(i.date, locale: locale)} · '
                  '${upcomingKindLabel(l10n, i.kind)}',
                ),
                trailing: i.amount == null
                    ? Text(l10n.ttAmountVaries)
                    : MoneyText(i.amount!),
              ),
          ],
        ],
      ),
    );
  }
}

class _Line extends StatelessWidget {
  const _Line(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(
      horizontal: Insets.md,
      vertical: Insets.xs,
    ),
    child: Text(text),
  );
}

class _DecisionActions extends ConsumerWidget {
  const _DecisionActions({required this.item, required this.status});

  final WishlistItem item;
  final ThinkTwiceStatus status;

  Future<void> _buy(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    if (status == ThinkTwiceStatus.waiting) {
      final bool ok = await buyNowAnyway(
        context,
        ref,
        item.id,
        waitHours: item.wait.hours,
      );
      if (ok && context.mounted) {
        context.pushReplacement(AppRoutes.thinkTwiceItem(item.id));
      }
      return;
    }
    final String price = formatMoney(context, ref, item.price);
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.ttBuyConfirmTitle,
      body: l10n.ttBuyConfirmBody(price),
      confirmLabel: l10n.ttBuy,
    );
    if (!ok || !context.mounted) {
      return;
    }
    final bool done = await runItemAction(
      context,
      ref,
      item.id,
      () => ref.read(thinkTwiceItemProvider(item.id).notifier).buy(),
      message: l10n.ttBoughtDone,
    );
    if (done && context.mounted) {
      context.pushReplacement(AppRoutes.thinkTwiceItem(item.id));
    }
  }

  Future<void> _skip(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final ({bool confirmed, GoalDto? goal})? choice = await showDialog(
      context: context,
      builder: (BuildContext dialogContext) => _SkipDialog(
        price: formatMoney(context, ref, item.price),
        currency: item.price.currency,
      ),
    );
    if (choice == null || !choice.confirmed || !context.mounted) {
      return;
    }
    final bool done = await runItemAction(
      context,
      ref,
      item.id,
      () => ref
          .read(thinkTwiceItemProvider(item.id).notifier)
          .skip(goalId: choice.goal?.id),
      message: choice.goal == null ? l10n.ttSkippedDone : l10n.ttSkippedPlanned,
    );
    if (done && context.mounted) {
      context.pushReplacement(AppRoutes.thinkTwiceItem(item.id));
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    // The item controller holds the version every decision sends.
    final AsyncValue<WishlistItemDetail> loaded = ref.watch(
      thinkTwiceItemProvider(item.id),
    );
    final bool ready = loaded.hasValue;
    return ContentFrame(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          const SizedBox(height: Insets.md),
          FilledButton.icon(
            onPressed: ready ? () => _buy(context, ref) : null,
            icon: const Icon(Icons.shopping_bag_outlined),
            label: Text(
              status == ThinkTwiceStatus.waiting
                  ? l10n.ttBuyNowAnyway
                  : l10n.ttBuy,
            ),
          ),
          const SizedBox(height: Insets.sm),
          if (status == ThinkTwiceStatus.readyToDecide) ...<Widget>[
            FilledButton.tonalIcon(
              onPressed: ready ? () => _skip(context, ref) : null,
              icon: const Icon(Icons.savings_outlined),
              label: Text(l10n.ttSkip),
            ),
            const SizedBox(height: Insets.sm),
          ],
          OutlinedButton.icon(
            onPressed: ready
                ? () => changeWait(context, ref, item, title: l10n.ttWaitLonger)
                : null,
            icon: const Icon(Icons.schedule),
            label: Text(l10n.ttWaitLonger),
          ),
          if (loaded.hasError && !loaded.isLoading)
            Padding(
              padding: const EdgeInsets.only(top: Insets.sm),
              child: NoticeBanner(
                tone: NoticeTone.warning,
                message: thinkTwiceError(l10n, loaded.error!),
                action: TextButton(
                  onPressed: () =>
                      ref.invalidate(thinkTwiceItemProvider(item.id)),
                  child: Text(l10n.actionRetry),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

/// Skip, with the honest Kept wording and an optional goal to plan the
/// amount into (a planned contribution only).
class _SkipDialog extends StatefulWidget {
  const _SkipDialog({required this.price, required this.currency});

  final String price;
  final String currency;

  @override
  State<_SkipDialog> createState() => _SkipDialogState();
}

class _SkipDialogState extends State<_SkipDialog> {
  GoalDto? _goal;

  Future<void> _pickGoal() async {
    final GoalDto? g = await showGoalPickerFor(
      context,
      currency: widget.currency,
    );
    if (g != null && mounted) {
      setState(() => _goal = g);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final GoalDto? goal = _goal;
    return AlertDialog(
      title: Text(l10n.ttSkipTitle),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.ttSkipBody(widget.price)),
            const SizedBox(height: Insets.md),
            if (goal == null)
              OutlinedButton.icon(
                onPressed: _pickGoal,
                icon: const Icon(Icons.flag_outlined),
                label: Text(l10n.ttPlanIntoGoal),
              )
            else
              InputChip(
                label: Text(l10n.ttPlanInto(goal.name)),
                onDeleted: () => setState(() => _goal = null),
                deleteButtonTooltipMessage: l10n.ttPlanRemoveGoal,
              ),
            const SizedBox(height: Insets.xs),
            Text(l10n.ttPlanHelp, style: Theme.of(context).textTheme.bodySmall),
          ],
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.actionCancel),
        ),
        FilledButton(
          onPressed: () => Navigator.of(context)
              .pop<({bool confirmed, GoalDto? goal})>((
                confirmed: true,
                goal: goal,
              )),
          child: Text(l10n.ttSkipConfirm),
        ),
      ],
    );
  }
}

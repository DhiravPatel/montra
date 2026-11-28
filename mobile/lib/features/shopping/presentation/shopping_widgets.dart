import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/shopping/domain/shopping_codes.dart';

/// A list's status as a label (icon + words).
class ShoppingStatusLabel extends StatelessWidget {
  /// Creates the label.
  const ShoppingStatusLabel(this.status, {super.key});

  /// The status.
  final ShoppingListStatus status;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return StatusLabel(
      text: shoppingStatusWord(l10n, status),
      tone: switch (status) {
        ShoppingListStatus.done => StatusTone.positive,
        ShoppingListStatus.shopping => StatusTone.caution,
        _ => StatusTone.neutral,
      },
      icon: switch (status) {
        ShoppingListStatus.shopping => Icons.shopping_cart_outlined,
        ShoppingListStatus.done => Icons.check_circle_outline,
        ShoppingListStatus.archived => Icons.archive_outlined,
        _ => Icons.checklist,
      },
    );
  }
}

/// An item's estimate with its label, or why it has none.
class ShoppingEstimateText extends StatelessWidget {
  /// Creates the text.
  const ShoppingEstimateText(this.item, {super.key});

  /// The item.
  final ShoppingItem item;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final ShoppingEstimate? e = item.estimate;
    if (e == null) {
      return Text(
        shoppingNoEstimate(l10n, item.noEstimateReason),
        style: theme.textTheme.bodySmall,
      );
    }
    final String label =
        e.source == ShoppingEstimateSource.lastPrice && e.priceDate != null
        ? l10n.shopEstimateLastPrice(
            LocalDates.display(
              e.priceDate!,
              locale: Localizations.localeOf(context).toString(),
            ),
          )
        : l10n.shopEstimateTyped;
    return Wrap(
      spacing: Insets.sm,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: <Widget>[
        MoneyText(e.amount, style: theme.textTheme.titleSmall),
        Text(label, style: theme.textTheme.bodySmall),
      ],
    );
  }
}

/// One item, built for the store: the whole row ticks it (at least 56 dp
/// high, the box itself 48 × 48 dp), the state is a box AND words (never
/// colour alone), who ticked it is written out, and nothing is cut off at
/// large text sizes (the texts wrap below each other).
class ShoppingItemTile extends StatelessWidget {
  /// Creates the tile.
  const ShoppingItemTile({
    required this.item,
    required this.ticked,
    required this.pending,
    required this.enabled,
    required this.onTick,
    required this.onEdit,
    super.key,
  });

  /// The item.
  final ShoppingItem item;

  /// The tick shown (the server's, or one on its way).
  final bool ticked;

  /// Whether a tick is on its way.
  final bool pending;

  /// Whether items can be ticked and edited (open or shopping).
  final bool enabled;

  /// Called with the new tick.
  final ValueChanged<bool> onTick;

  /// Opens the item's sheet.
  final VoidCallback onEdit;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String qty = shoppingQuantity(l10n, item);
    final ShoppingPerson? by = item.tickedBy;
    final String? added = item.addedBy == null
        ? null
        : shoppingAddedBy(l10n, item.addedBy!);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: <Widget>[
        Expanded(
          child: Semantics(
            checked: ticked,
            button: true,
            enabled: enabled,
            excludeSemantics: true,
            label: ticked
                ? l10n.shopUntickItem(item.name)
                : l10n.shopTickItem(item.name),
            child: InkWell(
              onTap: enabled ? () => onTick(!ticked) : null,
              child: ConstrainedBox(
                constraints: const BoxConstraints(minHeight: 56),
                child: Padding(
                  padding: const EdgeInsets.symmetric(vertical: Insets.sm),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      SizedBox(
                        key: const ValueKey<String>('shopping-tick-target'),
                        width: 48,
                        height: 48,
                        child: pending
                            ? const Padding(
                                padding: EdgeInsets.all(14),
                                child: CircularProgressIndicator(
                                  strokeWidth: 2,
                                ),
                              )
                            : Icon(
                                ticked
                                    ? Icons.check_box
                                    : Icons.check_box_outline_blank,
                                size: 32,
                                color: ticked
                                    ? theme.colorScheme.primary
                                    : theme.colorScheme.outline,
                              ),
                      ),
                      const SizedBox(width: Insets.sm),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: <Widget>[
                            Text(
                              qty.isEmpty ? item.name : '${item.name} · $qty',
                              style: theme.textTheme.titleMedium?.copyWith(
                                decoration: ticked
                                    ? TextDecoration.lineThrough
                                    : null,
                              ),
                            ),
                            if (item.note case final String note)
                              Text(note, style: theme.textTheme.bodyMedium),
                            if (ticked && by != null)
                              Text(
                                shoppingTickedBy(l10n, by),
                                style: theme.textTheme.bodySmall,
                              ),
                            if (added != null)
                              Text(added, style: theme.textTheme.bodySmall),
                            const SizedBox(height: Insets.xs),
                            ShoppingEstimateText(item),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
        if (enabled)
          IconButton(
            tooltip: l10n.shopEditItem(item.name),
            icon: const Icon(Icons.edit_outlined),
            onPressed: onEdit,
          ),
      ],
    );
  }
}

/// The totals, pinned to the bottom of the in-store screen: the estimated
/// total with how many items it leaves out, what is ticked and what is
/// still to get, and what is left in the linked budget beside it. Every
/// figure is the server's exact sum. At large text sizes it scrolls inside
/// a bounded height instead of covering the list.
class ShoppingTotalsBar extends StatelessWidget {
  /// Creates the bar.
  const ShoppingTotalsBar({required this.totals, this.budget, super.key});

  /// The list's totals.
  final ShoppingTotals totals;

  /// What is left in the linked budget, when there is one.
  final ShoppingBudgetLeft? budget;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final ShoppingBudgetLeft? b = budget;
    Widget figure(String label, Money money, {TextStyle? style}) => Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        Text(label, style: theme.textTheme.bodySmall),
        MoneyText(money, style: style ?? theme.textTheme.titleMedium),
      ],
    );
    return SafeArea(
      top: false,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(Insets.sm, 0, Insets.sm, Insets.sm),
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: MediaQuery.sizeOf(context).height * 0.4,
          ),
          child: HeroSurface(
            padding: const EdgeInsets.all(Insets.md),
            child: Semantics(
              container: true,
              label: l10n.shopTotalsLabel,
              child: SingleChildScrollView(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Wrap(
                      spacing: Insets.lg,
                      runSpacing: Insets.sm,
                      children: <Widget>[
                        figure(
                          l10n.shopTotalEstimated,
                          totals.estimated,
                          style: theme.textTheme.headlineSmall,
                        ),
                        figure(l10n.shopTotalTicked, totals.ticked),
                        figure(l10n.shopTotalRemaining, totals.remaining),
                        if (b != null && b.remaining != null)
                          figure(
                            (b.overspent?.amountMinor ?? 0) > 0
                                ? l10n.shopBudgetOver(b.name)
                                : l10n.shopBudgetLeft(b.name),
                            (b.overspent?.amountMinor ?? 0) > 0
                                ? b.overspent!
                                : b.remaining!,
                          ),
                      ],
                    ),
                    const SizedBox(height: Insets.xs),
                    Text(
                      totals.itemsWithoutEstimate > 0
                          ? l10n.shopNoEstimateCount(
                              totals.itemsWithoutEstimate,
                            )
                          : l10n.shopAllEstimated,
                      style: theme.textTheme.bodySmall,
                    ),
                    if (b != null && b.remaining == null)
                      Text(
                        l10n.shopBudgetPaused(b.name),
                        style: theme.textTheme.bodySmall,
                      ),
                    if (b != null && !b.sameCurrency)
                      Text(
                        l10n.shopBudgetOtherCurrency,
                        style: theme.textTheme.bodySmall,
                      ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

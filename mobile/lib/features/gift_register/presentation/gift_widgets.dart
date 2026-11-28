import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';

/// The locale string widgets format dates and money with.
String giftLocale(BuildContext context) =>
    Localizations.localeOf(context).toString();

/// [AsyncValueView] with the Gift Register's "not found" state: anything
/// outside a register the user owns or co-edits (or a co-editor whose
/// access ended) answers `NOT_FOUND`, never "forbidden".
class GiftValueView<T> extends StatelessWidget {
  /// Creates the view.
  const GiftValueView({
    required this.value,
    required this.data,
    required this.onRetry,
    this.loadingLabel,
    super.key,
  });

  /// The value.
  final AsyncValue<T> value;

  /// Builds the data state.
  final Widget Function(T data) data;

  /// Retries after an error.
  final VoidCallback onRetry;

  /// Loading label.
  final String? loadingLabel;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    if (value.hasError && !value.isLoading && giftNotFound(value.error)) {
      return MessageStateView(
        icon: Icons.lock_outline,
        title: l10n.giftNotFoundTitle,
        body: l10n.giftNotFoundBody,
      );
    }
    return AsyncValueView<T>(
      value: value,
      data: data,
      onRetry: onRetry,
      loadingLabel: loadingLabel ?? l10n.giftLoading,
    );
  }
}

/// One event in a list: its type icon (quiet for condolence), title, date,
/// host family and planned amount.
class GiftEventTile extends StatelessWidget {
  /// Creates the tile.
  const GiftEventTile({required this.event, this.onTap, super.key});

  /// The event.
  final GiftEvent event;

  /// Opens the event.
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = giftLocale(context);
    final String type = event.eventType.json;
    final List<String> parts = <String>[
      LocalDates.display(event.eventDate, locale: locale),
      giftEventTypeLabel(l10n, type),
      if (event.hostFamily != null) event.hostFamily!.name,
      if (event.side.json == 'ours') l10n.giftSideOurs,
    ];
    final Money? planned = event.planned;
    if (planned != null) {
      parts.add(
        l10n.giftPlannedShort(formatMoneyText(planned, giftLocale(context))),
      );
    }
    return ListTile(
      leading: ExcludeSemantics(
        child: CircleAvatar(
          backgroundColor: Theme.of(context)
              .colorScheme
              .surfaceContainerHighest,
          foregroundColor: Theme.of(context).colorScheme.onSurfaceVariant,
          child: Icon(giftEventTypeIcon(type), size: 20),
        ),
      ),
      title: Text(event.title),
      subtitle: Text(parts.join(' · ')),
      onTap: onTap,
    );
  }
}

/// One gift in a list: family, event, amount (marked estimated for items)
/// and who added it. A voided gift stays listed, marked "Voided" with its
/// reason and its amount struck through (it counts in no total). A gift
/// that records an item the user gave away links to it in Things I Own.
class GiftTile extends StatelessWidget {
  /// Creates the tile.
  const GiftTile({
    required this.gift,
    this.onTap,
    this.showFamily = true,
    this.trailing,
    super.key,
  });

  /// The gift.
  final Gift gift;

  /// Opens or edits the gift.
  final VoidCallback? onTap;

  /// Whether the family name is the title (otherwise the event is).
  final bool showFamily;

  /// Optional trailing action.
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = giftLocale(context);
    final ThemeData theme = Theme.of(context);
    final String amount = giftAmountText(
      l10n,
      gift.amount,
      estimated: gift.estimated,
      locale: locale,
    );
    final String title = showFamily
        ? gift.family.name
        : (gift.event?.title ?? giftDirectionLabel(l10n, gift.direction.json));
    final List<String> lines = <String>[
      <String>[
        giftDirectionLabel(l10n, gift.direction.json),
        LocalDates.display(gift.giftDate, locale: locale),
        if (gift.envelopeNumber != null)
          l10n.giftEnvelopeNumberShort(gift.envelopeNumber!),
        if (gift.itemName != null) gift.itemName!,
      ].join(' · '),
      giftAddedByText(l10n, gift.addedBy),
      if (gift.voided) giftVoidedText(l10n, gift),
    ];
    final Widget tile = MergeSemantics(
      child: ListTile(
        leading: ExcludeSemantics(
          child: CircleAvatar(
            backgroundColor: theme.colorScheme.surfaceContainerHighest,
            foregroundColor: theme.colorScheme.onSurfaceVariant,
            child: Icon(
              gift.voided
                  ? Icons.block_outlined
                  : (gift.kind.json == 'item'
                        ? Icons.card_giftcard_outlined
                        : Icons.mail_outline),
              size: 20,
            ),
          ),
        ),
        title: Text(title),
        subtitle: Text(lines.join('\n')),
        isThreeLine: true,
        trailing:
            trailing ??
            ConstrainedBox(
              constraints: BoxConstraints(
                maxWidth: MediaQuery.sizeOf(context).width * 0.4,
              ),
              child: Text(
                amount,
                textAlign: TextAlign.end,
                style: theme.textTheme.titleMedium?.copyWith(
                  decoration: gift.voided ? TextDecoration.lineThrough : null,
                  color: gift.voided
                      ? theme.colorScheme.onSurfaceVariant
                      : null,
                ),
              ),
            ),
        onTap: onTap,
      ),
    );
    final String? owned = gift.ownedItemId;
    if (owned == null || !giftOwnedItemVisible(gift)) {
      return tile;
    }
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        tile,
        Padding(
          padding: const EdgeInsetsDirectional.only(
            start: Insets.xl,
            end: Insets.md,
          ),
          child: Align(
            alignment: AlignmentDirectional.centerStart,
            child: TextButton.icon(
              onPressed: () => context.push(AppRoutes.ownedItem(owned)),
              icon: const Icon(Icons.inventory_2_outlined),
              label: Text(l10n.giftOpenOwnedItem),
            ),
          ),
        ),
      ],
    );
  }
}

/// Totals per currency, both ways (never added across currencies; items
/// labelled estimated).
class GiftTotalsView extends StatelessWidget {
  /// Creates the view.
  const GiftTotalsView({required this.totals, super.key});

  /// Totals per currency.
  final List<GiftTotals> totals;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = giftLocale(context);
    if (totals.isEmpty) {
      return const SizedBox.shrink();
    }
    String side(GiftSideTotals s) {
      final List<String> parts = <String>[
        formatMoneyText(s.cash, locale),
        if (s.itemsEstimated.amountMinor > 0)
          l10n.giftItemsEstimated(formatMoneyText(s.itemsEstimated, locale)),
      ];
      return '${parts.join(' + ')} (${l10n.giftCount(s.count)})';
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        for (final GiftTotals t in totals) ...<Widget>[
          DetailRow(
            label: l10n.giftTheyGaveTotal(t.currency),
            value: side(t.received),
          ),
          DetailRow(
            label: l10n.giftYouGaveTotal(t.currency),
            value: side(t.given),
          ),
        ],
      ],
    );
  }
}

/// The reciprocity card: what the family gave the user and what the user
/// gave them, with dates and events, totals per currency and the plain
/// statement "This is a record, not money owed."
class GiftReciprocityCard extends StatelessWidget {
  /// Creates the card.
  const GiftReciprocityCard({required this.reciprocity, super.key});

  /// The history both ways.
  final GiftReciprocity reciprocity;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = giftLocale(context);
    final ThemeData theme = Theme.of(context);
    String line(GiftHistoryEntry e) {
      final String amount = giftAmountText(
        l10n,
        e.amount,
        estimated: e.estimated,
        locale: locale,
      );
      final String when = LocalDates.display(e.date, locale: locale);
      final String what = e.itemName == null
          ? amount
          : '${e.itemName}, $amount';
      return e.eventTitle == null
          ? l10n.giftHistoryLine(what, when)
          : l10n.giftHistoryLineAt(what, e.eventTitle!, when);
    }

    final GiftReciprocity r = reciprocity;
    return SectionCard(
      title: l10n.giftReciprocityTitle(r.familyName),
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.fromLTRB(
            Insets.md,
            0,
            Insets.md,
            Insets.sm,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Semantics(
                header: true,
                child: Text(
                  l10n.giftTheyGaveYou,
                  style: theme.textTheme.titleSmall,
                ),
              ),
              if (r.received.isEmpty)
                Text(l10n.giftNothingYet, style: theme.textTheme.bodySmall)
              else
                for (final GiftHistoryEntry e in r.received)
                  Padding(
                    padding: const EdgeInsets.only(top: Insets.xs),
                    child: Text(line(e)),
                  ),
              const SizedBox(height: Insets.sm),
              Semantics(
                header: true,
                child: Text(
                  l10n.giftYouGaveThem,
                  style: theme.textTheme.titleSmall,
                ),
              ),
              if (r.given.isEmpty)
                Text(l10n.giftNothingYet, style: theme.textTheme.bodySmall)
              else
                for (final GiftHistoryEntry e in r.given)
                  Padding(
                    padding: const EdgeInsets.only(top: Insets.xs),
                    child: Text(line(e)),
                  ),
              const SizedBox(height: Insets.sm),
              GiftTotalsView(totals: r.totals),
              const SizedBox(height: Insets.sm),
              Text(
                l10n.giftRecordNotice,
                style: theme.textTheme.bodySmall?.copyWith(
                  fontStyle: FontStyle.italic,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

/// The suggested amount with "Why this number" expanded on request; a
/// reason when there is none (condolence events have suggestions off).
class GiftSuggestionCard extends StatelessWidget {
  /// Creates the card.
  const GiftSuggestionCard({required this.suggestion, this.onUse, super.key});

  /// The suggestion.
  final GiftSuggestion suggestion;

  /// Uses the suggested amount (e.g. as the planned amount).
  final ValueChanged<Money>? onUse;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = giftLocale(context);
    final ThemeData theme = Theme.of(context);
    final Money? amount = suggestion.amount;
    // The event's own rule (otherwise the register's) is said plainly.
    final Widget? ownRule =
        suggestion.ruleSource == GiftSuggestionRuleSource.event
        ? Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.xs,
              Insets.md,
              0,
            ),
            child: Text(
              l10n.giftRuleEventOwn(giftRuleText(l10n, suggestion.rule)),
              style: theme.textTheme.bodySmall,
            ),
          )
        : null;
    if (!suggestion.available || amount == null) {
      return SectionCard(
        title: l10n.giftSuggestedTitle,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              0,
              Insets.md,
              Insets.md,
            ),
            child: Text(
              giftSuggestionReason(l10n, suggestion.reasonCode?.json),
            ),
          ),
          ?ownRule,
        ],
      );
    }
    return SectionCard(
      title: l10n.giftSuggestedTitle,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Wrap(
            crossAxisAlignment: WrapCrossAlignment.center,
            spacing: Insets.md,
            children: <Widget>[
              MoneyText(
                amount,
                style: theme.textTheme.headlineSmall,
                label: l10n.giftSuggestedTitle,
              ),
              Text(
                giftRuleLabel(
                  l10n,
                  suggestion.rule.kind.json,
                  percent: suggestion.rule.percent,
                ),
                style: theme.textTheme.bodySmall,
              ),
              if (onUse != null)
                TextButton(
                  onPressed: () => onUse!(amount),
                  child: Text(l10n.giftUseSuggestion),
                ),
            ],
          ),
        ),
        ?ownRule,
        ExpansionTile(
          title: Text(l10n.giftWhyThisNumber),
          children: <Widget>[
            for (final GiftSuggestionStep s in suggestion.steps)
              ListTile(
                dense: true,
                leading: const ExcludeSemantics(
                  child: Icon(Icons.chevron_right),
                ),
                title: Text(giftStepText(l10n, s, locale)),
              ),
          ],
        ),
      ],
    );
  }
}

/// A season's budget use per currency with its 80 % / 100 % state.
class GiftSeasonProgress extends StatelessWidget {
  /// Creates the progress view.
  const GiftSeasonProgress({required this.season, this.onTap, super.key});

  /// The season.
  final GiftSeason season;

  /// Opens the season.
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = giftLocale(context);
    final ThemeData theme = Theme.of(context);
    return InkWell(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(season.name, style: theme.textTheme.titleSmall),
            Text(
              LocalDates.displayRange(
                season.startsOn,
                season.endsOn,
                locale: locale,
              ),
              style: theme.textTheme.bodySmall,
            ),
            if (season.usage.isEmpty)
              Padding(
                padding: const EdgeInsets.only(top: Insets.xs),
                child: Text(
                  l10n.giftSeasonNothingYet,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            for (final GiftSeasonUsage u in season.usage)
              _UsageRow(usage: u, locale: locale),
          ],
        ),
      ),
    );
  }
}

class _UsageRow extends StatelessWidget {
  const _UsageRow({required this.usage, required this.locale});

  final GiftSeasonUsage usage;
  final String locale;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final Money? budget = usage.budget;
    final String used = formatMoneyText(usage.used, locale);
    final int bp = usage.percentBp ?? 0;
    final bool full = usage.reached.contains(100);
    final bool near = usage.reached.contains(80);
    final String text = budget == null
        ? l10n.giftSeasonUsedNoBudget(used)
        : l10n.giftSeasonUsed(used, formatMoneyText(budget, locale));
    final String detail = l10n.giftSeasonSplit(
      formatMoneyText(usage.given, locale),
      formatMoneyText(usage.planned, locale),
    );
    return Padding(
      padding: const EdgeInsets.only(top: Insets.sm),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(text),
          if (budget != null) ...<Widget>[
            const SizedBox(height: Insets.xs),
            Semantics(
              label: l10n.giftSeasonPercent((bp / 100).round()),
              child: LinearProgressIndicator(
                value: (bp / 10000).clamp(0, 1).toDouble(),
                color: full
                    ? theme.colorScheme.error
                    : (near ? theme.colorScheme.tertiary : null),
              ),
            ),
          ],
          Text(detail, style: theme.textTheme.bodySmall),
          if (full)
            Text(
              l10n.giftSeasonAlert100,
              style: TextStyle(color: theme.colorScheme.error),
            )
          else if (near)
            Text(l10n.giftSeasonAlert80),
        ],
      ),
    );
  }
}

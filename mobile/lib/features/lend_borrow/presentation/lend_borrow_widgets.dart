import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/hero_surface.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/lend_borrow/application/lend_borrow_providers.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_display.dart';
import 'package:montra_mobile/features/people/presentation/people_pickers.dart';

/// "Overdue" as a chip with an icon (shown to both people; there are no
/// penalties and no public labels).
class OverdueChip extends StatelessWidget {
  /// Creates the chip.
  const OverdueChip({super.key});

  @override
  Widget build(BuildContext context) => StatusLabel(
    text: context.l10n.lbOverdue,
    tone: StatusTone.caution,
    icon: Icons.schedule,
  );
}

/// The reminder that every figure is recorded by the people involved.
class RecordedNote extends StatelessWidget {
  /// Creates the note.
  const RecordedNote({super.key});

  @override
  Widget build(BuildContext context) => Text(
    context.l10n.lbRecordedNotGuaranteed,
    style: Theme.of(context).textTheme.bodySmall
        ?.copyWith(color: Theme.of(context).colorScheme.onSurfaceVariant),
  );
}

/// Owed to me, I owe and net for each currency (never added together):
/// one hero surface per currency with the net as its headline figure.
class LendBorrowTotalsCard extends StatelessWidget {
  /// Creates the card.
  const LendBorrowTotalsCard({required this.totals, this.title, super.key});

  /// One entry per currency.
  final List<LendBorrowTotalsDto> totals;

  /// Heading (default: none).
  final String? title;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        if (title != null)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: SectionHeading(title!),
          ),
        if (totals.isEmpty)
          Card(
            child: Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Text(
                l10n.lbTotalsEmpty,
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          ),
        for (final (int i, LendBorrowTotalsDto t)
            in totals.indexed) ...<Widget>[
          if (i > 0) const SizedBox(height: Insets.md),
          if (totals.length > 1)
            Padding(
              padding: const EdgeInsets.only(bottom: Insets.sm),
              child: Semantics(
                header: true,
                child: Text(
                  l10n.currencyHeading(t.currency),
                  style: theme.textTheme.labelLarge,
                ),
              ),
            ),
          HeroSurface(child: _TotalsHero(totals: t)),
        ],
      ],
    );
  }
}

/// One currency on the hero surface: the net as the headline, then owed to
/// me and I owe, then how many records are open.
class _TotalsHero extends StatelessWidget {
  const _TotalsHero({required this.totals});

  final LendBorrowTotalsDto totals;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final LendBorrowTotalsDto t = totals;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        ExcludeSemantics(child: Text(l10n.lbNet, style: muted)),
        const SizedBox(height: Insets.xs),
        MoneyText(
          t.net,
          label: l10n.lbNet,
          style: theme.textTheme.headlineLarge,
        ),
        const SizedBox(height: Insets.md),
        const Divider(),
        const SizedBox(height: Insets.md),
        Wrap(
          spacing: Insets.xl,
          runSpacing: Insets.sm + Insets.xs,
          children: <Widget>[
            _BigFigure(label: l10n.lbOwedToMe, money: t.owedToMe),
            _BigFigure(label: l10n.lbIOwe, money: t.iOwe),
          ],
        ),
        const SizedBox(height: Insets.sm + Insets.xs),
        Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.xs,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: <Widget>[
            Text(
              l10n.lbOpenCount(t.openCount),
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            if (t.overdueCount > 0)
              StatusLabel(
                text: l10n.lbOverdueCount(t.overdueCount),
                tone: StatusTone.caution,
                icon: Icons.schedule,
              ),
          ],
        ),
      ],
    );
  }
}

class _BigFigure extends StatelessWidget {
  const _BigFigure({required this.label, required this.money});

  final String label;
  final Money money;

  @override
  Widget build(BuildContext context) {
    final ThemeData theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        ExcludeSemantics(
          child: Text(
            label,
            style: theme.textTheme.bodyMedium?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ),
        const SizedBox(height: 2),
        MoneyText(money, label: label, style: theme.textTheme.titleMedium),
      ],
    );
  }
}

/// One money record: the person, what remains, the promise date and its
/// state. Opens the IOU.
class IouTile extends StatelessWidget {
  /// Creates the tile.
  const IouTile({required this.iou, super.key});

  /// The record.
  final Ioudto iou;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final Ioudto x = iou;
    final String name = personName(l10n, x.person);
    final bool lender = x.myRole == IoudtoMyRole.lender;
    final (String status, StatusTone tone, IconData icon) = iouStatusLabel(
      l10n,
      x.status.json,
    );
    final String? promise = x.promiseDate;
    final String? closed = x.closedOn;
    return ListTile(
      leading: InitialsAvatar(name: name),
      title: Text(name),
      subtitle: Padding(
        padding: const EdgeInsets.only(top: Insets.xs),
        child: Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.xs,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: <Widget>[
            Text(roleLabel(l10n, lender: lender)),
            MoneyText(x.remaining, label: l10n.lbRemaining),
            if (promise != null)
              Text(
                l10n.lbPromisedBy(LocalDates.display(promise, locale: locale)),
              ),
            if (closed != null && x.status == IoudtoStatus.settled)
              Text(
                l10n.lbSettledOn(LocalDates.display(closed, locale: locale)),
              ),
            if (x.overdue) const OverdueChip(),
            StatusLabel(text: status, tone: tone, icon: icon),
            if (x.visibility == IoudtoVisibility.private)
              StatusLabel(
                text: l10n.lbVisibilityPrivate,
                tone: StatusTone.neutral,
                icon: Icons.lock_outline,
              ),
            for (final String w in x.waitingForMe)
              StatusLabel(
                text: waitingLabel(l10n, w),
                tone: StatusTone.caution,
                icon: Icons.pending_actions,
              ),
          ],
        ),
      ),
      isThreeLine: true,
      onTap: () => context.push(AppRoutes.lendBorrowIou(x.id)),
    );
  }
}

/// One thing lent or borrowed: the item, the person, the due-back date
/// and its state. Opens the item loan.
class ItemLoanTile extends StatelessWidget {
  /// Creates the tile.
  const ItemLoanTile({required this.item, super.key});

  /// The item loan.
  final ItemLoanDto item;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ItemLoanDto x = item;
    final String name = personName(l10n, x.person);
    final bool lender = x.myRole == ItemLoanDtoMyRole.lender;
    final (String status, StatusTone tone, IconData icon) = itemStatusLabel(
      l10n,
      x,
    );
    final String? due = x.dueBackOn;
    final String? ack = acknowledgementLabel(l10n, x);
    return ListTile(
      leading: const CircleAvatar(
        child: ExcludeSemantics(
          child: Icon(Icons.inventory_2_outlined, size: 20),
        ),
      ),
      title: Text(x.itemName),
      subtitle: Padding(
        padding: const EdgeInsets.only(top: Insets.xs),
        child: Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.xs,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: <Widget>[
            Text(lender ? l10n.lbLentTo(name) : l10n.lbBorrowedFrom(name)),
            if (due != null && x.status == ItemLoanDtoStatus.lent)
              Text(l10n.lbDueBack(LocalDates.display(due, locale: locale))),
            if (x.overdue) const OverdueChip(),
            StatusLabel(text: status, tone: tone, icon: icon),
            if (ack != null &&
                x.acknowledgement != ItemLoanDtoAcknowledgement.confirmed)
              StatusLabel(
                text: ack,
                tone: StatusTone.caution,
                icon: Icons.pending_actions,
              ),
          ],
        ),
      ),
      isThreeLine: true,
      onTap: () => context.push(AppRoutes.lendBorrowItem(x.id)),
    );
  }
}

/// An item loan's photo, with a retry when it could not be loaded.
class ItemLoanPhoto extends ConsumerWidget {
  /// Creates the photo of file [fileId].
  const ItemLoanPhoto({required this.fileId, this.height = 200, super.key});

  /// The photo's file.
  final String fileId;

  /// Box height.
  final double height;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<Uint8List> bytes = ref.watch(
      itemLoanPhotoProvider(fileId),
    );
    final Uint8List? data = bytes.value;
    return SizedBox(
      height: height,
      width: double.infinity,
      child: data != null
          ? Semantics(
              image: true,
              label: l10n.lbPhotoLabel,
              child: ClipRRect(
                borderRadius: BorderRadius.circular(16),
                child: Image.memory(data, fit: BoxFit.contain),
              ),
            )
          : bytes.hasError
          ? Center(
              child: TextButton.icon(
                onPressed: () => ref.invalidate(itemLoanPhotoProvider(fileId)),
                icon: const Icon(Icons.refresh),
                label: Text(l10n.lbPhotoRetry),
              ),
            )
          : Center(
              child: Semantics(
                label: l10n.lbPhotoLoading,
                child: const CircularProgressIndicator(),
              ),
            ),
    );
  }
}

/// One timeline entry: what happened, who did it and when, with the
/// amount and what remained right after for money events.
class TimelineTile extends StatelessWidget {
  /// Creates the tile.
  const TimelineTile({required this.entry, super.key});

  /// The entry.
  final LendBorrowTimelineEntryDto entry;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final LendBorrowTimelineEntryDto e = entry;
    final Money? amount = e.amount;
    final Money? after = e.remainingAfter;
    return ListTile(
      leading: ExcludeSemantics(
        child: CircleAvatar(
          backgroundColor: Theme.of(context)
              .colorScheme
              .surfaceContainerHighest,
          foregroundColor: Theme.of(context).colorScheme.onSurfaceVariant,
          child: Icon(timelineIcon(e.kind), size: 20),
        ),
      ),
      title: Text(timelineLabel(l10n, e.kind)),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            l10n.lbTimelineBy(
              timelineActorName(l10n, e),
              formatDateTime(e.at, locale: locale),
            ),
          ),
          if (amount != null) MoneyText(amount, label: l10n.amountLabel),
          if (after != null)
            Text.rich(
              TextSpan(
                children: <InlineSpan>[
                  TextSpan(text: '${l10n.lbRemainingAfter}: '),
                  WidgetSpan(
                    alignment: PlaceholderAlignment.baseline,
                    baseline: TextBaseline.alphabetic,
                    child: MoneyText(after, label: l10n.lbRemainingAfter),
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}

/// Two exclusive choices (chips) under a label; they wrap at large text
/// sizes.
class TwoWayChoice extends StatelessWidget {
  /// Creates the choice.
  const TwoWayChoice({
    required this.label,
    required this.first,
    required this.second,
    required this.firstSelected,
    required this.onChanged,
    super.key,
  });

  /// What is chosen.
  final String label;

  /// The first choice.
  final String first;

  /// The second choice.
  final String second;

  /// Whether [first] is selected.
  final bool firstSelected;

  /// Called with true for [first] and false for [second].
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) => Semantics(
    container: true,
    label: label,
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        ExcludeSemantics(
          child: Text(label, style: Theme.of(context).textTheme.labelLarge),
        ),
        const SizedBox(height: Insets.xs),
        Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.xs,
          children: <Widget>[
            ChoiceChip(
              label: Text(first),
              selected: firstSelected,
              onSelected: (_) => onChanged(true),
            ),
            ChoiceChip(
              label: Text(second),
              selected: !firstSelected,
              onSelected: (_) => onChanged(false),
            ),
          ],
        ),
      ],
    ),
  );
}

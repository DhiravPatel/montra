import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/forecast/application/forecast_providers.dart';
import 'package:montra_mobile/features/forecast/data/forecast_api.dart';
import 'package:montra_mobile/features/forecast/domain/forecast_display.dart';

/// Planned items (WAVE4 §1): one-off expected income or expenses. Open
/// items come first, the ones whose date has passed ("Did this happen?")
/// at the top; done items are on their own tab. Each can be edited, marked
/// done (optionally linked to the transaction that happened), reopened or
/// removed.
class PlannedItemsScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const PlannedItemsScreen({super.key});

  @override
  ConsumerState<PlannedItemsScreen> createState() => _PlannedItemsScreenState();
}

class _PlannedItemsScreenState extends ConsumerState<PlannedItemsScreen> {
  bool _done = false;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<PlannedItem>> items = ref.watch(plannedItemsProvider);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.forecastPlannedTitle)),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () => context.push(AppRoutes.forecastPlannedNew),
        icon: const Icon(Icons.add),
        label: Text(l10n.forecastPlannedAdd),
      ),
      body: AsyncValueView<List<PlannedItem>>(
        value: items,
        onRetry: () => ref.invalidate(plannedItemsProvider),
        isEmpty: (List<PlannedItem> all) => all.isEmpty,
        empty: MessageStateView(
          icon: Icons.event_note_outlined,
          title: l10n.forecastPlannedEmptyTitle,
          body: l10n.forecastPlannedEmptyBody,
        ),
        data: (List<PlannedItem> all) {
          final ({List<PlannedItem> open, List<PlannedItem> done}) split =
              splitPlanned(all);
          final List<PlannedItem> shown = _done ? split.done : split.open;
          return ScrollableContent(
            children: <Widget>[
              Text(l10n.forecastPlannedIntro),
              const SizedBox(height: Insets.md),
              SegmentedButton<bool>(
                showSelectedIcon: false,
                segments: <ButtonSegment<bool>>[
                  ButtonSegment<bool>(
                    value: false,
                    label: Text(l10n.forecastPlannedOpenTab(split.open.length)),
                  ),
                  ButtonSegment<bool>(
                    value: true,
                    label: Text(l10n.forecastPlannedDoneTab(split.done.length)),
                  ),
                ],
                selected: <bool>{_done},
                onSelectionChanged: (Set<bool> s) =>
                    setState(() => _done = s.first),
              ),
              const SizedBox(height: Insets.md),
              if (shown.isEmpty)
                Text(
                  _done
                      ? l10n.forecastPlannedNoneDone
                      : l10n.forecastPlannedNoneOpen,
                ),
              for (final PlannedItem p in shown) ...<Widget>[
                PlannedItemCard(item: p),
                const SizedBox(height: Insets.sm),
              ],
              const SizedBox(height: 72),
            ],
          );
        },
      ),
    );
  }
}

/// One planned item with its state and actions.
class PlannedItemCard extends ConsumerStatefulWidget {
  /// Creates the card.
  const PlannedItemCard({required this.item, super.key});

  /// The item.
  final PlannedItem item;

  @override
  ConsumerState<PlannedItemCard> createState() => _PlannedItemCardState();
}

class _PlannedItemCardState extends ConsumerState<PlannedItemCard> {
  bool _busy = false;

  Future<void> _run(
    Future<void> Function(ForecastApi api) action,
    String done,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final ScaffoldMessengerState messenger = ScaffoldMessenger.of(context);
    setState(() => _busy = true);
    try {
      await action(ref.read(forecastApiProvider));
      ref.read(forecastRevisionProvider.notifier).bump();
      messenger.showSnackBar(SnackBar(content: Text(done)));
    } on Object catch (error) {
      if (isStaleForecastError(error)) {
        ref.read(forecastRevisionProvider.notifier).bump();
      }
      messenger.showSnackBar(
        SnackBar(content: Text(forecastErrorText(l10n, error))),
      );
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _markDone({String? transactionId}) => _run(
    (ForecastApi api) => api.markDone(
      widget.item.id,
      version: widget.item.version,
      transactionId: transactionId,
    ),
    transactionId == null
        ? context.l10n.forecastPlannedMarkedDone
        : context.l10n.forecastPlannedLinked,
  );

  Future<void> _link() async {
    final String? id = await showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (BuildContext context) => LinkCandidatesSheet(item: widget.item),
    );
    if (id != null && mounted) {
      await _markDone(transactionId: id);
    }
  }

  Future<void> _remove() async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.forecastPlannedRemoveTitle,
      body: l10n.forecastPlannedRemoveBody(widget.item.label),
      confirmLabel: l10n.forecastPlannedRemove,
      destructive: true,
    );
    if (ok && mounted) {
      await _run(
        (ForecastApi api) =>
            api.remove(widget.item.id, version: widget.item.version),
        l10n.forecastPlannedRemoved,
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final ThemeData theme = Theme.of(context);
    final PlannedItem p = widget.item;
    final bool income = p.direction == PlannedItemDirection.income;
    final bool done = p.status == PlannedItemStatus.done;
    final bool pastDue = p.state == PlannedItemState.pastDue;
    final StatusTone tone = switch (p.state) {
      PlannedItemState.pastDue ||
      PlannedItemState.dueToday => StatusTone.caution,
      PlannedItemState.done => StatusTone.positive,
      _ => StatusTone.neutral,
    };
    final TextStyle? muted = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final List<Widget> actions = <Widget>[
      if (done)
        TextButton(
          onPressed: _busy
              ? null
              : () => _run(
                  (ForecastApi api) => api.reopen(p.id, version: p.version),
                  l10n.forecastPlannedReopened,
                ),
          child: Text(l10n.forecastPlannedReopen),
        )
      else ...<Widget>[
        FilledButton.tonal(
          onPressed: _busy ? null : _markDone,
          child: Text(l10n.forecastPlannedMarkDone),
        ),
        TextButton(
          onPressed: _busy ? null : _link,
          child: Text(l10n.forecastPlannedLink),
        ),
        TextButton(
          onPressed: _busy
              ? null
              : () => context.push(AppRoutes.forecastPlannedEdit(p.id)),
          child: Text(
            l10n.actionEdit,
            semanticsLabel: l10n.forecastPlannedEditOf(p.label),
          ),
        ),
      ],
      TextButton(
        onPressed: _busy ? null : _remove,
        child: Text(
          l10n.forecastPlannedRemove,
          semanticsLabel: l10n.forecastPlannedRemoveOf(p.label),
        ),
      ),
    ];
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.xs,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: <Widget>[
                Text(p.label, style: theme.textTheme.titleMedium),
                StatusLabel(
                  text: plannedStateLabel(l10n, p.state),
                  tone: tone,
                  icon: pastDue ? Icons.help_outline : null,
                ),
              ],
            ),
            const SizedBox(height: Insets.xs),
            MoneyText(
              p.amount,
              flow: income ? MoneyFlow.inflow : MoneyFlow.outflow,
              style: theme.textTheme.titleMedium,
            ),
            Text(
              l10n.forecastPlannedLine(
                income ? l10n.forecastIncome : l10n.forecastExpense,
                LocalDates.display(p.plannedOn, locale: locale),
                p.accountName,
              ),
              style: muted,
            ),
            if (p.notes != null && p.notes!.isNotEmpty)
              Text(p.notes!, style: muted),
            if (done && p.transactionId != null)
              Text(l10n.forecastPlannedLinkedNote, style: muted),
            if (!p.accountActive && !done) ...<Widget>[
              const SizedBox(height: Insets.sm),
              NoticeBanner(
                tone: NoticeTone.warning,
                message: l10n.forecastPlannedAccountInactive,
              ),
            ],
            if (pastDue) ...<Widget>[
              const SizedBox(height: Insets.sm),
              Text(
                l10n.forecastPlannedDidItHappen,
                style: theme.textTheme.titleSmall,
              ),
              Text(l10n.forecastPlannedPastDueBody, style: muted),
            ],
            const SizedBox(height: Insets.sm),
            Wrap(spacing: Insets.sm, runSpacing: Insets.xs, children: actions),
          ],
        ),
      ),
    );
  }
}

/// The transactions that could be the one a planned item became; returns
/// the chosen transaction's ID.
class LinkCandidatesSheet extends ConsumerWidget {
  /// Creates the sheet.
  const LinkCandidatesSheet({required this.item, super.key});

  /// The planned item.
  final PlannedItem item;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final AsyncValue<List<PlannedItemLinkCandidate>> candidates = ref.watch(
      plannedLinkCandidatesProvider(item.id),
    );
    return SafeArea(
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxHeight: MediaQuery.sizeOf(context).height * 0.8,
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(
                l10n.forecastPlannedLinkTitle(item.label),
                style: Theme.of(context).textTheme.titleLarge,
              ),
            ),
            Flexible(
              child: AsyncValueView<List<PlannedItemLinkCandidate>>(
                value: candidates,
                onRetry: () =>
                    ref.invalidate(plannedLinkCandidatesProvider(item.id)),
                isEmpty: (List<PlannedItemLinkCandidate> c) => c.isEmpty,
                empty: Padding(
                  padding: const EdgeInsets.all(Insets.md),
                  child: Text(l10n.forecastPlannedNoCandidates),
                ),
                data: (List<PlannedItemLinkCandidate> c) => ListView(
                  shrinkWrap: true,
                  children: <Widget>[
                    for (final PlannedItemLinkCandidate t in c)
                      ListTile(
                        minVerticalPadding: Insets.sm,
                        title: Text(
                          t.merchantName ??
                              t.description ??
                              l10n.forecastPlannedTransaction,
                        ),
                        subtitle: Text(
                          <String>[
                            LocalDates.display(t.localDate, locale: locale),
                            t.accountName,
                            if (t.sameAmount) l10n.forecastSameAmount,
                            if (t.sameAccount) l10n.forecastSameAccount,
                          ].join(' · '),
                        ),
                        trailing: MoneyText(t.amount),
                        onTap: () => Navigator.of(context).pop(t.transactionId),
                      ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

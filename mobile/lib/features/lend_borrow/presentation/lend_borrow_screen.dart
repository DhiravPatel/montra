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
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/lend_borrow/application/lend_borrow_providers.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_display.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/lend_borrow_widgets.dart';

/// What "New" records.
enum NewLendBorrowKind {
  /// I lent money.
  lentMoney,

  /// I borrowed money.
  borrowedMoney,

  /// I lent something.
  lentThing,

  /// I borrowed something.
  borrowedThing,
}

/// Asks what to record and opens its form.
Future<void> startNewLendBorrow(BuildContext context) async {
  final AppLocalizations l10n = context.l10n;
  final NewLendBorrowKind? kind = await showOptionSheet<NewLendBorrowKind>(
    context,
    title: l10n.lbNewTitle,
    options: <SheetOption<NewLendBorrowKind>>[
      SheetOption<NewLendBorrowKind>(
        value: NewLendBorrowKind.lentMoney,
        label: l10n.lbNewLentMoney,
        icon: Icons.north_east,
      ),
      SheetOption<NewLendBorrowKind>(
        value: NewLendBorrowKind.borrowedMoney,
        label: l10n.lbNewBorrowedMoney,
        icon: Icons.south_west,
      ),
      SheetOption<NewLendBorrowKind>(
        value: NewLendBorrowKind.lentThing,
        label: l10n.lbNewLentThing,
        icon: Icons.outbox_outlined,
      ),
      SheetOption<NewLendBorrowKind>(
        value: NewLendBorrowKind.borrowedThing,
        label: l10n.lbNewBorrowedThing,
        icon: Icons.inbox_outlined,
      ),
    ],
  );
  if (kind == null || !context.mounted) {
    return;
  }
  await context.push(switch (kind) {
    NewLendBorrowKind.lentMoney => AppRoutes.lendBorrowNewMoneyFor(
      direction: 'lent',
    ),
    NewLendBorrowKind.borrowedMoney => AppRoutes.lendBorrowNewMoneyFor(
      direction: 'borrowed',
    ),
    NewLendBorrowKind.lentThing => AppRoutes.lendBorrowNewThingFor(
      direction: 'lent',
    ),
    NewLendBorrowKind.borrowedThing => AppRoutes.lendBorrowNewThingFor(
      direction: 'borrowed',
    ),
  });
}

/// Lend & Borrow home: owed to me and I owe per currency, what waits for
/// the user, the next promise date, and the Money, Things and Settled
/// lists. Every figure is recorded by the people involved; Montra never
/// moves money.
class LendBorrowScreen extends ConsumerStatefulWidget {
  /// Creates the screen, opened on [initialTab] (`money`, `things` or
  /// `settled`).
  const LendBorrowScreen({this.initialTab, super.key});

  /// The tab to open.
  final String? initialTab;

  @override
  ConsumerState<LendBorrowScreen> createState() => _LendBorrowScreenState();
}

class _LendBorrowScreenState extends ConsumerState<LendBorrowScreen> {
  late LendBorrowTab _tab = LendBorrowTab.of(widget.initialTab);

  Future<void> _refresh() async {
    ref
      ..invalidate(lendBorrowSummaryProvider)
      ..invalidate(iousProvider('money'))
      ..invalidate(iousProvider('settled'))
      ..invalidate(itemLoansProvider('open'))
      ..invalidate(itemLoansProvider('closed'));
    try {
      await ref.read(lendBorrowSummaryProvider.future);
    } on Object {
      // Shown by the sections.
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<LendBorrowSummaryDto> summary = ref.watch(
      lendBorrowSummaryProvider,
    );
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.lbTitle),
        bottom: summary.isLoading && summary.hasValue
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
      ),
      floatingActionButton: FloatingActionButton.extended(
        heroTag: null,
        onPressed: () => startNewLendBorrow(context),
        icon: const Icon(Icons.add),
        label: Text(l10n.lbNew),
      ),
      body: RefreshIndicator(
        onRefresh: _refresh,
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.only(bottom: 96),
          children: <Widget>[
            ContentFrame(child: _Summary(summary: summary)),
            _TabChips(
              selected: _tab,
              onChanged: (LendBorrowTab t) => setState(() => _tab = t),
            ),
            ...switch (_tab) {
              LendBorrowTab.money => <Widget>[const _MoneyList(tab: 'money')],
              LendBorrowTab.things => <Widget>[const _ThingsList(tab: 'open')],
              LendBorrowTab.settled => <Widget>[
                const _MoneyList(tab: 'settled'),
                const _ThingsList(tab: 'closed'),
              ],
            },
          ],
        ),
      ),
    );
  }
}

class _Summary extends ConsumerWidget {
  const _Summary({required this.summary});

  final AsyncValue<LendBorrowSummaryDto> summary;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final LendBorrowSummaryDto? s = summary.value;
    if (s == null) {
      if (summary.hasError && !summary.isLoading) {
        return NoticeBanner(
          tone: NoticeTone.error,
          message: lendBorrowError(l10n, summary.error!),
          action: TextButton(
            onPressed: () => ref.invalidate(lendBorrowSummaryProvider),
            child: Text(l10n.actionRetry),
          ),
        );
      }
      return Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: LoadingStateView(label: l10n.lbLoadingSummary),
      );
    }
    final String locale = Localizations.localeOf(context).toString();
    final IouNextPromiseDto? next = s.nextPromise;
    final int items = s.itemsLentOut + s.itemsBorrowed;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        if (s.waitingForMe > 0) ...<Widget>[
          NoticeBanner(
            tone: NoticeTone.warning,
            message: l10n.lbWaitingCount(s.waitingForMe),
          ),
          const SizedBox(height: Insets.sm),
        ],
        LendBorrowTotalsCard(totals: s.totals),
        if (next != null) ...<Widget>[
          const SizedBox(height: Insets.md),
          Card(
            child: ListTile(
              leading: const ExcludeSemantics(
                child: CircleAvatar(child: Icon(Icons.event, size: 20)),
              ),
              title: Text(
                l10n.lbNextPromise(
                  personName(l10n, next.person),
                  LocalDates.display(next.date, locale: locale),
                ),
              ),
              subtitle: Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  Text(
                    roleLabel(
                      l10n,
                      lender: next.myRole == IouNextPromiseDtoMyRole.lender,
                    ),
                  ),
                  MoneyText(next.remaining, label: l10n.lbRemaining),
                  if (next.overdue) const OverdueChip(),
                ],
              ),
              onTap: () => context.push(AppRoutes.lendBorrowIou(next.iouId)),
            ),
          ),
        ],
        if (items > 0 || s.itemsOverdue > 0) ...<Widget>[
          const SizedBox(height: Insets.sm),
          Text(
            l10n.lbItemsSummary(s.itemsLentOut, s.itemsBorrowed),
            style: Theme.of(context).textTheme.bodyMedium?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
          if (s.itemsOverdue > 0)
            Text(
              l10n.lbItemsOverdue(s.itemsOverdue),
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
        ],
        const SizedBox(height: Insets.sm),
        const RecordedNote(),
      ],
    );
  }
}

class _TabChips extends StatelessWidget {
  const _TabChips({required this.selected, required this.onChanged});

  final LendBorrowTab selected;
  final ValueChanged<LendBorrowTab> onChanged;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Semantics(
      container: true,
      label: l10n.lbTabsLabel,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(
          Insets.md,
          Insets.sm,
          Insets.md,
          Insets.xs,
        ),
        child: Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.xs,
          children: <Widget>[
            for (final LendBorrowTab t in LendBorrowTab.values)
              ChoiceChip(
                label: Text(switch (t) {
                  LendBorrowTab.money => l10n.lbTabMoney,
                  LendBorrowTab.things => l10n.lbTabThings,
                  LendBorrowTab.settled => l10n.lbTabSettled,
                }),
                selected: t == selected,
                onSelected: (_) => onChanged(t),
              ),
          ],
        ),
      ),
    );
  }
}

class _MoneyList extends ConsumerWidget {
  const _MoneyList({required this.tab});

  /// `money` or `settled`.
  final String tab;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<Ioudto>> list = ref.watch(iousProvider(tab));
    final bool settled = tab == 'settled';
    return _Section(
      title: settled ? l10n.lbSettledMoney : null,
      value: list,
      onRetry: () => ref.invalidate(iousProvider(tab)),
      empty: settled
          ? MessageStateView(
              icon: Icons.task_alt,
              title: l10n.lbSettledMoneyEmpty,
            )
          : MessageStateView(
              icon: Icons.handshake_outlined,
              title: l10n.lbMoneyEmptyTitle,
              body: l10n.lbMoneyEmptyBody,
              action: FilledButton.icon(
                onPressed: () => startNewLendBorrow(context),
                icon: const Icon(Icons.add),
                label: Text(l10n.lbNew),
              ),
            ),
      tiles: <Widget>[
        for (final Ioudto x in list.value ?? const <Ioudto>[]) IouTile(iou: x),
      ],
    );
  }
}

class _ThingsList extends ConsumerWidget {
  const _ThingsList({required this.tab});

  /// `open` or `closed`.
  final String tab;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<ItemLoanDto>> list = ref.watch(
      itemLoansProvider(tab),
    );
    final bool closed = tab == 'closed';
    return _Section(
      title: closed ? l10n.lbClosedThings : null,
      value: list,
      onRetry: () => ref.invalidate(itemLoansProvider(tab)),
      empty: closed
          ? MessageStateView(
              icon: Icons.task_alt,
              title: l10n.lbClosedThingsEmpty,
            )
          : MessageStateView(
              icon: Icons.inventory_2_outlined,
              title: l10n.lbThingsEmptyTitle,
              body: l10n.lbThingsEmptyBody,
              action: FilledButton.icon(
                onPressed: () => context.push(
                  AppRoutes.lendBorrowNewThingFor(direction: 'lent'),
                ),
                icon: const Icon(Icons.add),
                label: Text(l10n.lbNewLentThing),
              ),
            ),
      tiles: <Widget>[
        for (final ItemLoanDto x in list.value ?? const <ItemLoanDto>[])
          ItemLoanTile(item: x),
      ],
    );
  }
}

/// A list section with its own loading, error and empty states.
class _Section<T> extends StatelessWidget {
  const _Section({
    required this.value,
    required this.onRetry,
    required this.empty,
    required this.tiles,
    this.title,
  });

  final String? title;
  final AsyncValue<List<T>> value;
  final VoidCallback onRetry;
  final Widget empty;
  final List<Widget> tiles;

  @override
  Widget build(BuildContext context) {
    final List<T>? data = value.value;
    final Widget body;
    if (value.hasError && !value.isLoading) {
      body = ErrorStateView(error: value.error!, onRetry: onRetry);
    } else if (data == null) {
      body = const Padding(
        padding: EdgeInsets.all(Insets.lg),
        child: LoadingStateView(),
      );
    } else if (data.isEmpty) {
      body = empty;
    } else {
      body = Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: tiles,
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        if (title != null)
          ContentFrame(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.md,
              Insets.md,
              0,
            ),
            child: SectionHeading(title!),
          ),
        body,
      ],
    );
  }
}

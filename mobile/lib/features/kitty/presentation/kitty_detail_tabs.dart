import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/kitty/domain/kitty_display.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_widgets.dart';

/// Whether the caller sees everyone's contributions (the holder and group
/// admins): the server fills other members' pledged and contributed only
/// for them.
bool kittyPrivileged(KittyDetailDto x, String? me) =>
    x.notYetPaid != null ||
    x.myRole == KittyDetailDtoMyRole.holder ||
    x.members.any(
      (KittyMemberDto m) => m.person.userId != me && m.contributed != null,
    );

/// What a contribution row may do.
typedef ContributionCallback = void Function(KittyContributionDto c);

/// The Contributions tab: what waits for the holder, the user's own
/// contributions, everyone's confirmed totals and top-up requests.
class KittyContributionsTab extends ConsumerWidget {
  /// Creates the tab.
  const KittyContributionsTab({
    required this.kitty,
    required this.busy,
    required this.onConfirm,
    required this.onDispute,
    required this.onVoid,
    required this.onPay,
    required this.onRecord,
    super.key,
  });

  /// The kitty.
  final KittyDetailDto kitty;

  /// Whether an action is running.
  final bool busy;

  /// The holder confirms a reported contribution.
  final ContributionCallback onConfirm;

  /// The holder marks one not received.
  final ContributionCallback onDispute;

  /// The holder voids one, or the contributor withdraws an unconfirmed one.
  final ContributionCallback onVoid;

  /// "I've paid".
  final VoidCallback onPay;

  /// The holder records one received.
  final VoidCallback onRecord;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String? me = ref.watch(currentUserIdProvider);
    final KittyDetailDto x = kitty;
    final KittyPermissions p = x.permissions;
    final List<KittyContributionDto> waiting = <KittyContributionDto>[
      if (p.canConfirm)
        for (final KittyContributionDto c in x.contributions)
          if (c.status == KittyContributionDtoStatus.reported) c,
    ];
    final List<KittyContributionDto> mine = <KittyContributionDto>[
      for (final KittyContributionDto c in x.contributions)
        if (c.contributor.userId == me) c,
    ];
    final List<KittyContributionDto> others = <KittyContributionDto>[
      for (final KittyContributionDto c in x.contributions)
        if (c.contributor.userId != me &&
            !(p.canConfirm && c.status == KittyContributionDtoStatus.reported))
          c,
    ];
    return ListView(
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.md, Insets.md, 96),
      children: <Widget>[
        SectionCard(
          title: l10n.ktEveryoneConfirmed,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: KittyProgress(
                confirmed: x.confirmed,
                pledged: x.pledged,
                paidCount: x.paidCount,
                pledgedCount: x.pledgedCount,
              ),
            ),
          ],
        ),
        if (p.canContribute || p.canRecordForOthers) ...<Widget>[
          const SizedBox(height: Insets.sm),
          Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            children: <Widget>[
              if (p.canContribute)
                FilledButton.icon(
                  onPressed: busy ? null : onPay,
                  icon: const Icon(Icons.savings_outlined),
                  label: Text(l10n.ktIvePaid),
                ),
              if (p.canRecordForOthers)
                OutlinedButton.icon(
                  onPressed: busy ? null : onRecord,
                  icon: const Icon(Icons.add_card_outlined),
                  label: Text(l10n.ktRecordContribution),
                ),
            ],
          ),
        ],
        if (waiting.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.ktToConfirmTitle,
            children: <Widget>[
              for (final KittyContributionDto c in waiting)
                _ContributionTile(
                  contribution: c,
                  actions: <Widget>[
                    FilledButton.tonal(
                      onPressed: busy ? null : () => onConfirm(c),
                      child: Text(l10n.ktConfirmReceived),
                    ),
                    TextButton(
                      onPressed: busy ? null : () => onDispute(c),
                      child: Text(l10n.ktNotReceived),
                    ),
                  ],
                ),
            ],
          ),
        ],
        const SizedBox(height: Insets.md),
        SectionCard(
          title: l10n.ktMyContributions,
          children: <Widget>[
            if (mine.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(
                  l10n.ktMyContributionsEmpty,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            for (final KittyContributionDto c in mine)
              _ContributionTile(
                contribution: c,
                actions: <Widget>[
                  if (c.status == KittyContributionDtoStatus.reported)
                    TextButton(
                      onPressed: busy ? null : () => onVoid(c),
                      child: Text(l10n.ktWithdraw),
                    ),
                  if (p.canConfirm &&
                      c.status == KittyContributionDtoStatus.confirmed)
                    TextButton(
                      onPressed: busy ? null : () => onVoid(c),
                      child: Text(l10n.ktVoid),
                    ),
                ],
              ),
          ],
        ),
        if (others.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.ktAllContributions,
            children: <Widget>[
              for (final KittyContributionDto c in others)
                _ContributionTile(
                  contribution: c,
                  showName: true,
                  actions: <Widget>[
                    if (p.canConfirm &&
                        c.status == KittyContributionDtoStatus.confirmed)
                      TextButton(
                        onPressed: busy ? null : () => onVoid(c),
                        child: Text(l10n.ktVoid),
                      ),
                  ],
                ),
            ],
          ),
        ],
        if (x.topUps.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.ktTopUpsTitle,
            children: <Widget>[
              for (final KittyTopUpDto t in x.topUps) _TopUpTile(topUp: t),
            ],
          ),
        ],
      ],
    );
  }
}

class _ContributionTile extends ConsumerWidget {
  const _ContributionTile({
    required this.contribution,
    required this.actions,
    this.showName = false,
  });

  final KittyContributionDto contribution;
  final List<Widget> actions;
  final bool showName;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final KittyContributionDto c = contribution;
    final (String status, StatusTone tone, IconData icon) =
        contributionStatusLabel(l10n, c.status.json);
    final Money? original = c.originalAmount;
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.xs,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: <Widget>[
              MoneyText(c.amount, style: theme.textTheme.titleMedium),
              StatusLabel(text: status, tone: tone, icon: icon),
            ],
          ),
          Text(
            <String>[
              if (showName) kittyPersonName(l10n, c.contributor),
              kittyMethodLabel(l10n, c.method.json),
              LocalDates.display(c.paidOn, locale: locale),
            ].join(' · '),
          ),
          if (original != null)
            Text(
              l10n.ktPaidInOriginal(
                formatMoney(context, ref, original),
                c.fxRate ?? '',
              ),
              style: theme.textTheme.bodySmall,
            ),
          if (c.disputeNote case final String n when n.isNotEmpty)
            Text(l10n.ktDisputeNoteShown(n), style: theme.textTheme.bodySmall),
          if (c.voidReason case final String r when r.isNotEmpty)
            Text(l10n.ktVoidReasonShown(r), style: theme.textTheme.bodySmall),
          if (actions.isNotEmpty)
            Wrap(spacing: Insets.sm, runSpacing: Insets.xs, children: actions),
          const Divider(height: Insets.md),
        ],
      ),
    );
  }
}

class _TopUpTile extends ConsumerWidget {
  const _TopUpTile({required this.topUp});

  final KittyTopUpDto topUp;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final KittyTopUpDto t = topUp;
    return ExpansionTile(
      title: Text(l10n.ktTopUpLine(formatMoney(context, ref, t.total))),
      subtitle: Text(
        <String>[
          if (t.requestedBy != null) kittyPersonName(l10n, t.requestedBy),
          topUpBasisLabel(l10n, t.basis.json),
          formatDateTime(t.createdAt, locale: locale),
        ].join(' · '),
      ),
      children: <Widget>[
        for (final KittyTopUpShare s in t.shares)
          DetailRow(
            label: kittyPersonName(l10n, s.person),
            semanticsValue: formatMoney(context, ref, s.amount),
            child: MoneyText(s.amount),
          ),
      ],
    );
  }
}

/// The Expenses tab: kitty-paid group expenses only.
class KittyExpensesTab extends ConsumerWidget {
  /// Creates the tab; [onAdd] adds one paid from the kitty (null hides it).
  const KittyExpensesTab({required this.kitty, this.onAdd, super.key});

  /// The kitty.
  final KittyDetailDto kitty;

  /// Adds an expense paid from the kitty.
  final VoidCallback? onAdd;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final KittyDetailDto x = kitty;
    final Widget add = onAdd == null
        ? const SizedBox.shrink()
        : Padding(
            padding: const EdgeInsets.only(bottom: Insets.sm),
            child: Align(
              alignment: AlignmentDirectional.centerStart,
              child: FilledButton.icon(
                onPressed: onAdd,
                icon: const Icon(Icons.add),
                label: Text(l10n.ktAddExpense),
              ),
            ),
          );
    if (x.expenses.isEmpty) {
      return ListView(
        padding: const EdgeInsets.all(Insets.md),
        children: <Widget>[
          add,
          MessageStateView(
            icon: Icons.receipt_long_outlined,
            title: l10n.ktExpensesEmpty,
            body: l10n.ktExpensesEmptyBody,
          ),
        ],
      );
    }
    return ListView(
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.md, Insets.md, 96),
      children: <Widget>[
        add,
        for (final KittyExpenseDto e in x.expenses)
          Card(
            margin: const EdgeInsets.symmetric(vertical: Insets.xs),
            child: ListTile(
              leading: const ExcludeSemantics(
                child: Icon(Icons.receipt_long_outlined),
              ),
              title: Text(e.description),
              isThreeLine: true,
              subtitle: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  MoneyText(e.amount, style: theme.textTheme.titleSmall),
                  Text(LocalDates.display(e.expenseDate, locale: locale)),
                  Text(l10n.ktYourShare(formatMoney(context, ref, e.myShare))),
                  if (e.advance.amountMinor > 0)
                    Text(
                      l10n.ktAdvanceLine(formatMoney(context, ref, e.advance)),
                    ),
                  if (e.status.json != 'active')
                    Text(
                      e.status.json == 'disputed'
                          ? l10n.ktExpenseDisputed
                          : l10n.ktExpenseDeleted,
                    ),
                ],
              ),
              trailing: const Icon(Icons.chevron_right),
              onTap: () => context.push(
                AppRoutes.groupExpenseDetail(x.groupId, e.expenseId),
              ),
            ),
          ),
      ],
    );
  }
}

/// The Members tab: everyone's position; who has not paid only for the
/// holder and group admins.
class KittyMembersTab extends ConsumerWidget {
  /// Creates the tab.
  const KittyMembersTab({required this.kitty, super.key});

  /// The kitty.
  final KittyDetailDto kitty;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String? me = ref.watch(currentUserIdProvider);
    final KittyDetailDto x = kitty;
    final List<KittyPersonRef> notPaid =
        x.notYetPaid ?? const <KittyPersonRef>[];
    return ListView(
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.md, Insets.md, 96),
      children: <Widget>[
        if (notPaid.isNotEmpty) ...<Widget>[
          SectionCard(
            title: l10n.ktNotYetPaid,
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(
                  l10n.ktNotYetPaidHelp,
                  style: theme.textTheme.bodySmall,
                ),
              ),
              for (final KittyPersonRef pr in notPaid)
                ListTile(
                  dense: true,
                  leading: const ExcludeSemantics(
                    child: Icon(Icons.hourglass_empty),
                  ),
                  title: Text(kittyPersonName(l10n, pr)),
                ),
            ],
          ),
          const SizedBox(height: Insets.md),
        ],
        Text(l10n.ktPositionHelp, style: theme.textTheme.bodySmall),
        const SizedBox(height: Insets.sm),
        for (final KittyMemberDto m in x.members)
          Card(
            margin: const EdgeInsets.symmetric(vertical: Insets.xs),
            child: Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: _MemberBody(member: m, isMe: m.person.userId == me),
            ),
          ),
      ],
    );
  }
}

class _MemberBody extends ConsumerWidget {
  const _MemberBody({required this.member, required this.isMe});

  final KittyMemberDto member;
  final bool isMe;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final KittyMemberDto m = member;
    final String name = kittyPersonName(l10n, m.person);
    final String position = formatMoney(
      context,
      ref,
      unsignedMoney(m.position),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.xs,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: <Widget>[
            Text(
              isMe ? l10n.groupMemberYou(name) : name,
              style: theme.textTheme.titleSmall,
            ),
            if (m.holder)
              StatusLabel(
                text: l10n.ktHolderBadge,
                icon: Icons.front_hand_outlined,
              ),
            if (m.memberStatus.json != 'active')
              StatusLabel(text: l10n.ktFormerMember, icon: Icons.logout),
            if (m.paid case final bool paid)
              StatusLabel(
                text: paid ? l10n.ktPaidBadge : l10n.ktNotPaidBadge,
                tone: paid ? StatusTone.positive : StatusTone.caution,
              ),
          ],
        ),
        Text(
          isMe
              ? myPositionText(l10n, position, m.position.amountMinor)
              : memberPositionText(l10n, position, m.position.amountMinor),
        ),
        if (m.pledged case final Money v)
          DetailRow(
            label: l10n.ktPledge,
            semanticsValue: formatMoney(context, ref, v),
            child: MoneyText(v),
          ),
        if (m.contributed case final Money v)
          DetailRow(
            label: l10n.ktContributed,
            semanticsValue: formatMoney(context, ref, v),
            child: MoneyText(v),
          ),
        if (m.pending case final Money v when v.amountMinor != 0)
          DetailRow(
            label: l10n.ktPendingLabel,
            semanticsValue: formatMoney(context, ref, v),
            child: MoneyText(v),
          ),
        DetailRow(
          label: l10n.ktShareOfExpenses,
          semanticsValue: formatMoney(context, ref, m.shares),
          child: MoneyText(m.shares),
        ),
        if (m.advances.amountMinor != 0)
          DetailRow(
            label: l10n.ktAdvances,
            semanticsValue: formatMoney(context, ref, m.advances),
            child: MoneyText(m.advances),
          ),
      ],
    );
  }
}

/// The History tab: holders and their dates, handovers, cash counts,
/// discrepancies (visible to every member) and every change, voids
/// included. Other members' contribution entries are left out for people
/// who may not see who has paid.
class KittyHistoryTab extends ConsumerWidget {
  /// Creates the tab.
  const KittyHistoryTab({required this.kitty, super.key});

  /// The kitty.
  final KittyDetailDto kitty;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final String? me = ref.watch(currentUserIdProvider);
    final KittyDetailDto x = kitty;
    final bool privileged = kittyPrivileged(x, me);
    final List<KittyEventDto> events = <KittyEventDto>[
      for (final KittyEventDto e in x.history)
        if (privileged ||
            !isContributionEvent(e.kind) ||
            e.subject?.userId == me)
          e,
    ];
    String when(DateTime at) => formatDateTime(at, locale: locale);
    return ListView(
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.md, Insets.md, 96),
      children: <Widget>[
        SectionCard(
          title: l10n.ktHoldersTitle,
          children: <Widget>[
            for (final KittyHolderPeriod h in x.holders)
              ListTile(
                dense: true,
                leading: const ExcludeSemantics(
                  child: Icon(Icons.front_hand_outlined),
                ),
                title: Text(kittyPersonName(l10n, h.holder)),
                subtitle: Text(
                  h.to == null
                      ? l10n.ktHolderSince(when(h.from))
                      : l10n.ktHolderFromTo(when(h.from), when(h.to!)),
                ),
              ),
          ],
        ),
        if (x.handovers.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.ktHandoversTitle,
            children: <Widget>[
              for (final KittyHandoverDto h in x.handovers)
                ListTile(
                  dense: true,
                  leading: const ExcludeSemantics(
                    child: Icon(Icons.swap_horiz),
                  ),
                  title: Text(
                    l10n.ktHandoverLine(
                      kittyPersonName(l10n, h.from),
                      kittyPersonName(l10n, h.to),
                    ),
                  ),
                  subtitle: Text(
                    <String>[
                      _handoverStatus(l10n, h.status.json),
                      if (h.expected case final Money e)
                        l10n.ktExpectedAmount(formatMoney(context, ref, e)),
                      if (h.received case final Money r)
                        l10n.ktReceivedAmount(formatMoney(context, ref, r)),
                      when(h.createdAt),
                    ].join(' · '),
                  ),
                ),
            ],
          ),
        ],
        if (x.cashCounts.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.ktCountsTitle,
            children: <Widget>[
              for (final KittyCashCountDto c in x.cashCounts)
                ListTile(
                  dense: true,
                  leading: const ExcludeSemantics(
                    child: Icon(Icons.payments_outlined),
                  ),
                  title: Text(countOutcomeLabel(l10n, c.outcome.json)),
                  subtitle: Text(
                    <String>[
                      l10n.ktCountedLine(
                        formatMoney(context, ref, c.counted),
                        formatMoney(context, ref, c.expected),
                      ),
                      if (c.countedBy != null)
                        kittyPersonName(l10n, c.countedBy),
                      when(c.createdAt),
                    ].join(' · '),
                  ),
                ),
            ],
          ),
        ],
        if (x.discrepancies.isNotEmpty) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.ktDiscrepanciesTitle,
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(
                  l10n.ktDiscrepanciesHelp,
                  style: theme.textTheme.bodySmall,
                ),
              ),
              for (final KittyDiscrepancyDto d in x.discrepancies)
                ListTile(
                  dense: true,
                  leading: const ExcludeSemantics(
                    child: Icon(Icons.report_outlined),
                  ),
                  title: Text(
                    d.amount.amountMinor >= 0
                        ? l10n.ktCashOver(
                            formatMoney(context, ref, unsignedMoney(d.amount)),
                          )
                        : l10n.ktCashShort(
                            formatMoney(context, ref, unsignedMoney(d.amount)),
                          ),
                  ),
                  subtitle: Text(
                    <String>[
                      treatmentLabel(l10n, d.treatment.json),
                      if (d.attributedTo != null)
                        l10n.ktAttributedTo(
                          kittyPersonName(l10n, d.attributedTo),
                        ),
                      if (d.recordedBy != null)
                        l10n.ktRecordedBy(kittyPersonName(l10n, d.recordedBy)),
                      when(d.createdAt),
                    ].join(' · '),
                  ),
                ),
            ],
          ),
        ],
        const SizedBox(height: Insets.md),
        SectionCard(
          title: l10n.ktHistoryTitle,
          children: <Widget>[
            if (events.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(
                  l10n.ktHistoryEmpty,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            for (final KittyEventDto e in events)
              ListTile(
                dense: true,
                leading: ExcludeSemantics(
                  child: CircleAvatar(
                    backgroundColor: Theme.of(context)
                        .colorScheme
                        .surfaceContainerHighest,
                    foregroundColor: Theme.of(context)
                        .colorScheme
                        .onSurfaceVariant,
                    child: Icon(kittyEventIcon(e.kind), size: 20),
                  ),
                ),
                title: Text(kittyEventText(l10n, e)),
                subtitle: Text(
                  <String>[
                    if (e.amount case final Money a)
                      formatMoney(context, ref, a),
                    if (e.params['reason'] case final String r
                        when r.isNotEmpty)
                      l10n.ktVoidReasonShown(r),
                    when(e.createdAt),
                  ].join(' · '),
                ),
              ),
          ],
        ),
      ],
    );
  }

  String _handoverStatus(AppLocalizations l10n, String status) =>
      switch (status) {
        'pending' => l10n.ktHandoverPending,
        'accepted' => l10n.ktHandoverAccepted,
        'declined' => l10n.ktHandoverDeclined,
        _ => l10n.ktHandoverCancelled,
      };
}

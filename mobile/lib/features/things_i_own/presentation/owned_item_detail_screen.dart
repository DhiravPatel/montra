import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/features/things_i_own/application/things_i_own_providers.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_codes.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_display.dart';
import 'package:montra_mobile/features/things_i_own/presentation/owned_item_sections.dart';
import 'package:montra_mobile/features/things_i_own/presentation/owned_item_sheets.dart';
import 'package:montra_mobile/features/things_i_own/presentation/things_i_own_widgets.dart';

enum _ItemAction { edit, repair, back, claimPack, end }

/// One item: coverage badges, "Check it now" before a warranty ends, the
/// cost of ownership per currency (each part itemized), cost per use as a
/// falling curve, the timeline, and its coverages, documents, schedules,
/// services, readings, claims, claim packs and end of life.
class OwnedItemScreen extends ConsumerWidget {
  /// Creates the screen.
  const OwnedItemScreen({required this.itemId, super.key});

  /// The item (`/things-i-own/items/{id}`, also the notification link).
  final String itemId;

  Future<void> _run(
    BuildContext context,
    WidgetRef ref,
    _ItemAction action,
    OwnedItemDetail d,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final OwnedItemController c = ref.read(ownedItemProvider(itemId).notifier);
    switch (action) {
      case _ItemAction.edit:
        await context.push(AppRoutes.editOwnedItem(itemId));
      case _ItemAction.repair:
        await runOwnedAction(
          context,
          ref,
          itemId,
          c.repair,
          message: l10n.tioRepairDone,
        );
      case _ItemAction.back:
        await runOwnedAction(
          context,
          ref,
          itemId,
          c.back,
          message: l10n.tioBackDone,
        );
      case _ItemAction.claimPack:
        await context.push(AppRoutes.ownedItemClaimPack(itemId));
      case _ItemAction.end:
        await endOfLife(context, ref, d);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<OwnedItemDetail> item = ref.watch(
      ownedItemProvider(itemId),
    );
    final OwnedItemDetail? d = item.value;
    final String? status = d?.status.json;
    final bool ended = status != null && isEndedStatus(status);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.tioItemTitle),
        bottom: item.isLoading && item.hasValue
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
        actions: <Widget>[
          if (d != null && !ended) ...<Widget>[
            IconButton(
              tooltip: l10n.tioEditTitle,
              icon: const Icon(Icons.edit_outlined),
              onPressed: () => _run(context, ref, _ItemAction.edit, d),
            ),
            PopupMenuButton<_ItemAction>(
              tooltip: l10n.actionMore,
              onSelected: (_ItemAction a) => _run(context, ref, a, d),
              itemBuilder: (BuildContext context) =>
                  <PopupMenuEntry<_ItemAction>>[
                    PopupMenuItem<_ItemAction>(
                      value: _ItemAction.claimPack,
                      child: Text(l10n.tioClaimPackCreate),
                    ),
                    if (status == 'owned')
                      PopupMenuItem<_ItemAction>(
                        value: _ItemAction.repair,
                        child: Text(l10n.tioRepair),
                      ),
                    if (status == 'in_repair')
                      PopupMenuItem<_ItemAction>(
                        value: _ItemAction.back,
                        child: Text(l10n.tioBack),
                      ),
                    if (status != 'lent')
                      PopupMenuItem<_ItemAction>(
                        value: _ItemAction.end,
                        child: Text(l10n.tioEndTitle),
                      ),
                  ],
            ),
          ],
        ],
      ),
      body: OwnedValueView<OwnedItemDetail>(
        value: item,
        loadingLabel: l10n.tioLoadingItem,
        onRetry: () => ref.invalidate(ownedItemProvider(itemId)),
        data: (OwnedItemDetail d) => RefreshIndicator(
          onRefresh: () =>
              ref.read(ownedItemProvider(itemId).notifier).reload(),
          child: _Body(item: d),
        ),
      ),
    );
  }
}

/// Asks how [d]'s life ended and records it (with an `Idempotency-Key`).
Future<void> endOfLife(
  BuildContext context,
  WidgetRef ref,
  OwnedItemDetail d,
) async {
  final AppLocalizations l10n = context.l10n;
  final EndDraft? draft = await showEndSheet(
    context,
    currency: d.price.currency,
    claims: d.claims,
    price: d.price.amount,
  );
  if (draft == null || !context.mounted) {
    return;
  }
  final String key = Idempotency.generateKey();
  await runOwnedAction(
    context,
    ref,
    d.id,
    () => ref
        .read(ownedItemProvider(d.id).notifier)
        .end(
          (int version) => OwnedEndInput(
            version: version,
            kind: OwnedEndInputKind.fromJson(draft.kind),
            onValue: draft.on,
            salePrice: draft.salePrice,
            saleCurrency: draft.saleCurrency,
            buyerLabel: draft.buyerLabel,
            createIncome: draft.accountId == null
                ? null
                : OwnedEndInputCreateIncomeStruct(accountId: draft.accountId!),
            incomeTransactionId: draft.incomeTransactionId,
            notes: draft.notes,
            insuranceClaimId: draft.insuranceClaimId,
            recordGift: switch (draft.gift) {
              final EndGiftDraft g => OwnedEndGift(
                familyId: g.familyId,
                familyName: g.familyId == null ? g.familyName : null,
                estimatedValue: g.estimatedValue,
                currency: d.price.currency,
                note: g.note,
              ),
              null => null,
            },
          ),
          key: key,
          finance: draft.accountId != null || draft.incomeTransactionId != null,
        ),
    message: l10n.tioEndDone,
  );
}

class _Body extends StatelessWidget {
  const _Body({required this.item});

  final OwnedItemDetail item;

  @override
  Widget build(BuildContext context) {
    final String status = item.status.json;
    final bool ended = isEndedStatus(status);
    final OwnedCostPerUse? cpu = item.costPerUse;
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.only(bottom: Insets.xl),
      children: <Widget>[
        _Header(item: item),
        if (item.checkItNow case final OwnedCheckItNow check when !ended)
          _CheckItNow(check: check),
        if (!ended) _QuickActions(item: item),
        if (item.usageSettings?.unit == OwnedUsageSettingsUnit.km)
          _FuelLink(vehicleItemId: item.id),
        if (item.wishlist case final OwnedWishlistLink link)
          _RegretCheck(item: item, link: link),
        _CostOfOwnership(item: item),
        if (cpu != null)
          ContentFrame(
            child: SectionCard(
              title: context.l10n.tioCostPerUseTitle,
              children: <Widget>[CostPerUseView(cost: cpu)],
            ),
          ),
        _Value(item: item),
        // An accessory can't have accessories of its own: nothing to show
        // or link then.
        if (item.accessories.isNotEmpty ||
            (!ended && item.parentItemId == null))
          _Accessories(item: item, locked: ended),
        CoverageSection(item: item, locked: ended),
        DocumentsSection(item: item, locked: ended),
        SchedulesSection(item: item, locked: ended),
        ServicesSection(item: item, locked: ended),
        UsageSection(item: item, locked: ended),
        ClaimsSection(item: item, locked: ended),
        ClaimPacksSection(item: item),
        if (item.disposal case final OwnedDisposal disposal)
          _Disposal(disposal: disposal),
        _Timeline(item: item),
        _Details(item: item),
      ],
    );
  }
}

class _Header extends StatelessWidget {
  const _Header({required this.item});

  final OwnedItemDetail item;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final String status = item.status.json;
    final OwnedLoanLink? loan = item.loan;
    final OwnedItemRef? replacement = item.replacementItem;
    final OwnedItemRef? replaced = item.replacedItem;
    final OwnedItemRef? parent = item.parent;
    return ContentFrame(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              OwnedPhoto(fileId: item.photoFileId, size: 72),
              const SizedBox(width: Insets.md),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Semantics(
                      header: true,
                      child: Text(
                        item.name,
                        style: theme.textTheme.headlineSmall,
                      ),
                    ),
                    if (item.model case final String model)
                      Text(model, style: theme.textTheme.bodyMedium),
                  ],
                ),
              ),
            ],
          ),
          const SizedBox(height: Insets.sm),
          Wrap(
            spacing: Insets.sm,
            runSpacing: Insets.xs,
            children: <Widget>[
              OwnedStatusChip(status),
              ...badgeChips(l10n, <String>[
                for (final OwnedItemDetailBadgesItem b in item.badges) b.json,
              ]),
            ],
          ),
          const SizedBox(height: Insets.sm),
          MoneyText(
            item.price,
            label: l10n.tioPriceLabel,
            style: theme.textTheme.headlineMedium,
          ),
          Text(
            l10n.tioBoughtOn(
              LocalDates.display(item.purchasedOn, locale: locale),
            ),
          ),
          if (item.returnClosesOn case final String closes
              when item.badges.contains(OwnedItemDetailBadgesItem.returnable))
            Text(
              l10n.tioReturnClosesOn(
                LocalDates.display(closes, locale: locale),
              ),
            ),
          for (final OwnedItemDetailWarningsItem w in item.warnings)
            if (w == OwnedItemDetailWarningsItem.linkedTransactionVoided)
              Padding(
                padding: const EdgeInsets.only(top: Insets.sm),
                child: NoticeBanner(
                  tone: NoticeTone.warning,
                  message: l10n.tioWarningVoided,
                ),
              ),
          if (loan != null && status == 'lent')
            Padding(
              padding: const EdgeInsets.only(top: Insets.sm),
              child: NoticeBanner(
                message: loan.dueBackOn == null
                    ? l10n.tioLentNotice
                    : l10n.tioLentNoticeDue(
                        LocalDates.display(loan.dueBackOn!, locale: locale),
                      ),
                action: OutlinedButton.icon(
                  onPressed: () =>
                      context.push(AppRoutes.lendBorrowItem(loan.itemLoanId)),
                  icon: const Icon(Icons.handshake_outlined),
                  label: Text(l10n.tioOpenLoan),
                ),
              ),
            ),
          if (replacement != null)
            _RefLink(label: l10n.tioReplacedBy, ref: replacement),
          if (replaced != null)
            _RefLink(label: l10n.tioReplaces, ref: replaced),
          if (parent != null) _RefLink(label: l10n.tioAccessoryOf, ref: parent),
        ],
      ),
    );
  }
}

class _RefLink extends StatelessWidget {
  const _RefLink({required this.label, required this.ref});

  final String label;
  final OwnedItemRef ref;

  @override
  Widget build(BuildContext context) => DetailRow(
    label: label,
    value: ref.name,
    onTap: () => context.push(AppRoutes.ownedItem(ref.id)),
  );
}

/// A vehicle (usage measured in km): its fill-ups in My Price Book give
/// the mileage and cost per km, and add odometer readings here.
class _FuelLink extends StatelessWidget {
  const _FuelLink({required this.vehicleItemId});

  final String vehicleItemId;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return ContentFrame(
      child: Card(
        child: ListTile(
          leading: const ExcludeSemantics(
            child: Icon(Icons.local_gas_station_outlined),
          ),
          title: Text(l10n.tioFuelAndMileage),
          subtitle: Text(l10n.tioFuelAndMileageHelp),
          trailing: const ExcludeSemantics(child: Icon(Icons.chevron_right)),
          onTap: () => context.push(AppRoutes.priceBookVehicle(vehicleItemId)),
        ),
      ),
    );
  }
}

/// Accessories linked to this item: their prices count in its cost of
/// ownership. One level only, so an accessory can't have its own. Linking
/// and unlinking change the accessory (with that item's version); both
/// items are read again, and a stale version reloads them.
class _Accessories extends ConsumerWidget {
  const _Accessories({required this.item, required this.locked});

  final OwnedItemDetail item;
  final bool locked;

  Future<void> _write(
    BuildContext context,
    WidgetRef ref,
    String accessoryId,
    Future<Object?> Function() action,
    String message,
  ) async {
    final AppLocalizations l10n = context.l10n;
    try {
      await action();
      if (context.mounted) {
        showSnack(context, message);
      }
    } on ApiException catch (error) {
      if (!context.mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref
          ..invalidate(ownedItemProvider(item.id))
          ..invalidate(ownedItemProvider(accessoryId))
          ..invalidate(accessoryChoicesProvider);
        showSnack(context, l10n.versionConflictReloaded);
      } else {
        // The accessory codes (422 on body.parent_item_id) in their own
        // words, not as a generic validation message.
        final String? coded = error.details
            .map((Detail d) => thingsIOwnDetailMessage(l10n, d))
            .nonNulls
            .firstOrNull;
        showSnack(context, coded ?? thingsIOwnError(l10n, error));
      }
    }
  }

  Future<void> _link(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final Picked<OwnedItem>? picked =
        await showSingleSelection<OwnedItem, OwnedItem>(
          context,
          title: l10n.tioAccessoryLink,
          source: accessoryChoicesProvider,
          onRetry: (WidgetRef ref) => ref.invalidate(accessoryChoicesProvider),
          emptyText: l10n.tioAccessoryNoCandidates,
          items: (BuildContext context, List<OwnedItem> data) =>
              <SelectionItem<OwnedItem>>[
                for (final OwnedItem c in accessoryLinkCandidates(item, data))
                  SelectionItem<OwnedItem>(
                    id: c.id,
                    value: c,
                    label: c.name,
                    subtitle: ownedChoiceSubtitle(c),
                  ),
              ],
        );
    final OwnedItem? chosen = picked?.value;
    if (chosen == null || !context.mounted) {
      return;
    }
    await _write(
      context,
      ref,
      chosen.id,
      () => ref
          .read(ownedItemProvider(item.id).notifier)
          .linkAccessory(chosen.id, chosen.version),
      l10n.tioAccessoryLinked,
    );
  }

  Future<void> _unlink(
    BuildContext context,
    WidgetRef ref,
    OwnedItemRef accessory,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.tioAccessoryUnlinkTitle,
      body: l10n.tioAccessoryUnlinkBody(accessory.name, item.name),
      confirmLabel: l10n.tioAccessoryUnlink,
    );
    if (!ok || !context.mounted) {
      return;
    }
    await _write(
      context,
      ref,
      accessory.id,
      () => ref
          .read(ownedItemProvider(item.id).notifier)
          .unlinkAccessory(accessory),
      l10n.tioAccessoryUnlinked,
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final bool canLink = !locked && item.parentItemId == null;
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioAccessoriesTitle,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              l10n.tioAccessoriesHelp,
              style: theme.textTheme.bodySmall,
            ),
          ),
          if (item.accessories.isEmpty)
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Text(
                l10n.tioAccessoriesEmpty,
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          for (final OwnedItemRef a in item.accessories)
            ListTile(
              title: Text(a.name),
              subtitle: Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: <Widget>[
                  MoneyText(a.price),
                  OwnedStatusChip(a.status.json),
                ],
              ),
              onTap: () => context.push(AppRoutes.ownedItem(a.id)),
              trailing: !locked && !isEndedStatus(a.status.json)
                  ? TextButton(
                      onPressed: () => _unlink(context, ref, a),
                      child: Text(
                        l10n.tioAccessoryUnlink,
                        semanticsLabel: l10n.tioAccessoryUnlinkNamed(a.name),
                      ),
                    )
                  : null,
            ),
          if (canLink)
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  OutlinedButton.icon(
                    onPressed: () => _link(context, ref),
                    icon: const Icon(Icons.link),
                    label: Text(l10n.tioAccessoryLink),
                  ),
                  const SizedBox(height: Insets.xs),
                  Text(
                    l10n.tioAccessoryLinkHelp(item.name),
                    style: theme.textTheme.bodySmall,
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}

class _CheckItNow extends StatelessWidget {
  const _CheckItNow({required this.check});

  final OwnedCheckItNow check;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioCheckItNowTitle,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              l10n.tioCheckItNowBody(
                LocalDates.display(check.endsOn, locale: locale),
              ),
            ),
          ),
          for (final OwnedCheckItNowItemsItem i in check.items)
            ListTile(
              leading: const ExcludeSemantics(
                child: Icon(Icons.check_box_outline_blank),
              ),
              title: Text(checkItNowLabel(l10n, i.json)),
            ),
        ],
      ),
    );
  }
}

class _QuickActions extends ConsumerStatefulWidget {
  const _QuickActions({required this.item});

  final OwnedItemDetail item;

  @override
  ConsumerState<_QuickActions> createState() => _QuickActionsState();
}

class _QuickActionsState extends ConsumerState<_QuickActions> {
  final IdempotentSubmission _checkIn = IdempotentSubmission();
  bool _busy = false;

  OwnedItemDetail get item => widget.item;

  Future<void> _usedIt() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _busy = true);
    final String today = LocalDates.format(LocalDates.today());
    final String key = _checkIn.keyFor(<String, Object?>{
      'item': item.id,
      'on': today,
      'n': item.checkIns,
    });
    final bool ok = await runOwnedAction(
      context,
      ref,
      item.id,
      () => ref
          .read(ownedItemProvider(item.id).notifier)
          .checkIn(recordedOn: today, key: key),
      message: l10n.tioUsedItDone,
    );
    if (ok) {
      _checkIn.reset();
    }
    if (mounted) {
      setState(() => _busy = false);
    }
  }

  Future<void> _reading(String unit) async {
    final AppLocalizations l10n = context.l10n;
    final ({int reading, String? on})? r = await showReadingSheet(
      context,
      unit: unit,
      latest: item.latestReading,
    );
    if (r == null || !mounted) {
      return;
    }
    final String key = Idempotency.generateKey();
    await runOwnedAction(
      context,
      ref,
      item.id,
      () => ref
          .read(ownedItemProvider(item.id).notifier)
          .addReading(r.reading, recordedOn: r.on, key: key),
      message: l10n.tioReadingDone,
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final OwnedUsageSettings? usage = item.usageSettings;
    final String? method = usage?.method.json;
    final String unit = usage?.unit?.json ?? 'km';
    return ContentFrame(
      padding: const EdgeInsets.symmetric(horizontal: Insets.md),
      child: Wrap(
        spacing: Insets.sm,
        runSpacing: Insets.sm,
        children: <Widget>[
          if (method == 'check_ins')
            FilledButton.icon(
              onPressed: _busy ? null : _usedIt,
              icon: const Icon(Icons.touch_app_outlined),
              label: Text(l10n.tioUsedIt),
            ),
          if (method == 'readings')
            FilledButton.tonalIcon(
              onPressed: () => _reading(unit),
              icon: const Icon(Icons.speed_outlined),
              label: Text(l10n.tioReadingAdd),
            ),
          OutlinedButton.icon(
            onPressed: () =>
                context.push(AppRoutes.ownedItemClaimPack(item.id)),
            icon: const Icon(Icons.picture_as_pdf_outlined),
            label: Text(l10n.tioClaimPackCreate),
          ),
        ],
      ),
    );
  }
}

class _RegretCheck extends ConsumerStatefulWidget {
  const _RegretCheck({required this.item, required this.link});

  final OwnedItemDetail item;
  final OwnedWishlistLink link;

  @override
  ConsumerState<_RegretCheck> createState() => _RegretCheckState();
}

class _RegretCheckState extends ConsumerState<_RegretCheck> {
  WishlistReviewInputAnswer? _answer;

  Future<void> _save() async {
    final WishlistReviewInputAnswer? answer = _answer;
    if (answer == null) {
      return;
    }
    await runOwnedAction(
      context,
      ref,
      widget.item.id,
      () => ref
          .read(ownedItemProvider(widget.item.id).notifier)
          .answerRegretCheck(answer),
      message: context.l10n.tioRegretSaved,
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final OwnedWishlistLink link = widget.link;
    final OwnedWishlistLinkRegretAnswer? answer = link.regretAnswer;
    final String? due = link.regretDueOn;
    final List<Widget> body;
    if (answer != null) {
      body = <Widget>[
        DetailRow(
          label: l10n.tioRegretYourAnswer,
          value: switch (answer.json) {
            'worth_it' => l10n.tioRegretWorthIt,
            'regret' => l10n.tioRegretRegret,
            _ => l10n.tioRegretMeh,
          },
        ),
      ];
    } else {
      body = <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Text(l10n.tioRegretPrompt),
              if (due != null)
                Text(
                  l10n.tioRegretDue(LocalDates.display(due, locale: locale)),
                  style: Theme.of(context).textTheme.bodySmall,
                ),
              const SizedBox(height: Insets.sm),
              Semantics(
                container: true,
                label: l10n.tioRegretPrompt,
                child: Wrap(
                  spacing: Insets.sm,
                  runSpacing: Insets.xs,
                  children: <Widget>[
                    for (final (WishlistReviewInputAnswer a, String label)
                        in <(WishlistReviewInputAnswer, String)>[
                          (
                            WishlistReviewInputAnswer.worthIt,
                            l10n.tioRegretWorthIt,
                          ),
                          (WishlistReviewInputAnswer.meh, l10n.tioRegretMeh),
                          (
                            WishlistReviewInputAnswer.regret,
                            l10n.tioRegretRegret,
                          ),
                        ])
                      ChoiceChip(
                        label: Text(label),
                        selected: _answer == a,
                        onSelected: (_) => setState(() => _answer = a),
                      ),
                  ],
                ),
              ),
              const SizedBox(height: Insets.sm),
              FilledButton(
                onPressed: _answer == null ? null : _save,
                child: Text(l10n.tioRegretSave),
              ),
            ],
          ),
        ),
      ];
    }
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioRegretTitle,
        trailing: TextButton(
          onPressed: () =>
              context.push(AppRoutes.thinkTwiceItem(link.wishlistItemId)),
          child: Text(l10n.tioOpenThinkTwice),
        ),
        children: body,
      ),
    );
  }
}

class _CostOfOwnership extends StatelessWidget {
  const _CostOfOwnership({required this.item});

  final OwnedItemDetail item;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioCostTitle,
        children: <Widget>[
          if (item.costOfOwnership.length > 1)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(
                l10n.tioCostPerCurrencyNote,
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ),
          for (final OwnedCostTotal t in item.costOfOwnership)
            CostOfOwnershipView(total: t),
        ],
      ),
    );
  }
}

class _Value extends StatelessWidget {
  const _Value({required this.item});

  final OwnedItemDetail item;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final OwnedValue v = item.value;
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioValueTitle,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: MaybeEstimatedMoney(
              v.amount,
              estimated: v.estimated,
              label: l10n.tioValueLabel,
              style: Theme.of(context).textTheme.titleLarge,
            ),
          ),
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(
              <String>[
                valueBasisLabel(l10n, v),
                if (v.asOf case final String asOf)
                  l10n.tioValueAsOf(LocalDates.display(asOf, locale: locale)),
              ].join(' · '),
              style: Theme.of(context).textTheme.bodySmall,
            ),
          ),
        ],
      ),
    );
  }
}

class _Disposal extends StatelessWidget {
  const _Disposal({required this.disposal});

  final OwnedDisposal disposal;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final Money? sale = disposal.salePrice;
    final String? income = disposal.incomeTransactionId;
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioEndedTitle,
        children: <Widget>[
          DetailRow(
            label: l10n.tioEndKindLabel,
            value: disposalKindLabel(l10n, disposal.kind.json),
          ),
          DetailRow(
            label: l10n.tioEndDate,
            value: LocalDates.display(disposal.onValue, locale: locale),
          ),
          if (sale != null)
            DetailRow(label: l10n.tioEndSalePrice, child: MoneyText(sale)),
          if (disposal.buyerLabel case final String buyer)
            DetailRow(label: l10n.tioEndBuyer, value: buyer),
          if (disposal.notes case final String notes)
            DetailRow(label: l10n.tioNotesLabel, value: notes),
          if (income != null)
            DetailRow(
              label: l10n.tioEndIncome,
              value: l10n.tioOpen,
              onTap: () => context.push(AppRoutes.transactionDetail(income)),
            ),
          if (disposal.giftId != null)
            DetailRow(
              label: l10n.tioEndedGift,
              value: l10n.tioEndedGiftRecorded,
              onTap: () => context.push(AppRoutes.gifts),
            ),
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Text(l10n.tioEndedNote),
          ),
        ],
      ),
    );
  }
}

class _Timeline extends StatelessWidget {
  const _Timeline({required this.item});

  final OwnedItemDetail item;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioTimelineTitle,
        children: <Widget>[
          for (final OwnedTimelineEntry e in item.timeline)
            MergeSemantics(
              child: ListTile(
                dense: true,
                leading: const ExcludeSemantics(
                  child: Icon(Icons.circle, size: 10),
                ),
                title: Text(timelineText(l10n, e)),
                subtitle: Text(LocalDates.display(e.onValue, locale: locale)),
              ),
            ),
        ],
      ),
    );
  }
}

class _Details extends StatelessWidget {
  const _Details({required this.item});

  final OwnedItemDetail item;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? tx = item.transactionId;
    final String? receipt = item.receiptId;
    return ContentFrame(
      child: SectionCard(
        title: l10n.tioDetailsTitle,
        children: <Widget>[
          if (item.serialNumber case final String serial)
            DetailRow(label: l10n.tioSerialLabel, value: serial),
          if (item.room case final String room)
            DetailRow(label: l10n.tioRoomLabel, value: room),
          if (item.categoryName case final String category)
            DetailRow(label: l10n.tioCategoryLabel, value: category),
          if (item.sellerName case final String seller)
            DetailRow(label: l10n.tioSellerLabel, value: seller),
          if (item.notes case final String notes)
            DetailRow(label: l10n.tioNotesLabel, value: notes),
          if (tx != null)
            DetailRow(
              label: l10n.tioLinkedTransaction,
              value: l10n.tioOpen,
              onTap: () => context.push(AppRoutes.transactionDetail(tx)),
            ),
          if (receipt != null)
            DetailRow(
              label: l10n.tioLinkedReceipt,
              value: l10n.tioOpen,
              onTap: () => context.push(AppRoutes.receiptDetail(receipt)),
            ),
          if (item.status.json != 'owned')
            DetailRow(
              label: l10n.tioStatusLabel,
              value: ownedStatusWord(l10n, item.status.json),
            ),
        ],
      ),
    );
  }
}

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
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
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/think_twice/application/think_twice_providers.dart';
import 'package:montra_mobile/features/think_twice/domain/think_twice_display.dart';
import 'package:montra_mobile/features/think_twice/presentation/think_twice_sheets.dart';
import 'package:montra_mobile/features/think_twice/presentation/think_twice_widgets.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_filter.dart';
import 'package:montra_mobile/features/transactions/presentation/transaction_picker.dart';
import 'package:url_launcher/url_launcher.dart';

/// Runs an item change and reports it: a success [message], a stale
/// version (the item is read again), or the server's reason. Returns
/// whether it succeeded.
Future<bool> runItemAction(
  BuildContext context,
  WidgetRef ref,
  String itemId,
  Future<Object?> Function() action, {
  String? message,
}) async {
  final AppLocalizations l10n = context.l10n;
  try {
    await action();
    if (context.mounted && message != null) {
      showSnack(context, message);
    }
    return true;
  } on ApiException catch (error) {
    if (!context.mounted) {
      return false;
    }
    if (error.code == ErrorObjectCode.versionConflict) {
      ref.invalidate(thinkTwiceItemProvider(itemId));
      ref.invalidate(thinkTwiceDecisionProvider(itemId));
      showSnack(context, l10n.versionConflictReloaded);
    } else {
      // The buddy deleted their account meanwhile: show the item as it is.
      if (error.details.any((Detail d) => d.code == 'buddy_account_deleted')) {
        ref.invalidate(thinkTwiceItemProvider(itemId));
      }
      showSnack(context, thinkTwiceError(l10n, error));
    }
    return false;
  }
}

/// Buy now anyway: confirms ("You set a 7-day wait. Buy now?") and marks
/// the item bought and impulse.
Future<bool> buyNowAnyway(
  BuildContext context,
  WidgetRef ref,
  String itemId, {
  required int waitHours,
}) async {
  final AppLocalizations l10n = context.l10n;
  final bool ok = await showConfirmDialog(
    context,
    title: l10n.ttImpulseConfirmTitle,
    body: l10n.ttImpulseConfirmBody(waitAdjectiveText(l10n, waitHours)),
    confirmLabel: l10n.ttImpulseConfirm,
  );
  if (!ok || !context.mounted) {
    return false;
  }
  return runItemAction(
    context,
    ref,
    itemId,
    () => ref.read(thinkTwiceItemProvider(itemId).notifier).buy(impulse: true),
    message: l10n.ttBoughtDone,
  );
}

/// Picks a new wait counted from now and applies it, confirming first when
/// it ends before the rule's end.
Future<bool> changeWait(
  BuildContext context,
  WidgetRef ref,
  WishlistItem item, {
  required String title,
}) async {
  final AppLocalizations l10n = context.l10n;
  final int? hours = await showWaitSheet(
    context,
    title: title,
    initialHours: item.wait.hours,
  );
  if (hours == null || !context.mounted) {
    return false;
  }
  final int? rule = item.wait.ruleHours;
  final DateTime now = ref.read(thinkTwiceClockProvider)();
  bool confirm = false;
  if (rule != null &&
      now
          .add(Duration(hours: hours))
          .isBefore(item.addedAt.add(Duration(hours: rule)))) {
    if (!await confirmShorterWait(
          context,
          chosenHours: hours,
          ruleHours: rule,
        ) ||
        !context.mounted) {
      return false;
    }
    confirm = true;
  }
  final ThinkTwiceItemController c = ref.read(
    thinkTwiceItemProvider(item.id).notifier,
  );
  final String locale = Localizations.localeOf(context).toString();
  try {
    final WishlistItemDetail d = await c.wait(hours, confirmShorter: confirm);
    if (context.mounted) {
      showSnack(
        context,
        l10n.ttWaitChanged(decideAtText(d.waitEndsAt, locale)),
      );
    }
    return true;
  } on ApiException catch (error) {
    if (!context.mounted) {
      return false;
    }
    if (errorDetail(error, 'shorter_wait_needs_confirmation') != null) {
      final bool ok = await showConfirmDialog(
        context,
        title: l10n.ttShorterWaitTitle,
        body: l10n.ttErrShorterWait,
        confirmLabel: l10n.ttShorterWaitConfirm,
      );
      if (!ok || !context.mounted) {
        return false;
      }
      return runItemAction(
        context,
        ref,
        item.id,
        () => c.wait(hours, confirmShorter: true),
        message: l10n.ttWaitChangedPlain,
      );
    }
    if (error.code == ErrorObjectCode.versionConflict) {
      ref.invalidate(thinkTwiceItemProvider(item.id));
      showSnack(context, l10n.versionConflictReloaded);
    } else {
      showSnack(context, thinkTwiceError(l10n, error));
    }
    return false;
  }
}

/// [detail] as the list shape (the shared helpers take a [WishlistItem]).
WishlistItem itemOf(WishlistItemDetail d) => WishlistItem.fromJson(d.toJson());

/// One Think Twice item: its price history, wait, buddy and what can be
/// done with it now.
class ThinkTwiceItemScreen extends ConsumerWidget {
  /// Creates the screen.
  const ThinkTwiceItemScreen({required this.itemId, super.key});

  /// The item.
  final String itemId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<WishlistItemDetail> item = ref.watch(
      thinkTwiceItemProvider(itemId),
    );
    final WishlistItemDetail? d = item.value;
    final ThinkTwiceStatus? status = d == null
        ? null
        : ThinkTwiceStatus.of(d.status.json);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.ttItemTitle),
        bottom: item.isLoading && item.hasValue
            ? const PreferredSize(
                preferredSize: Size.fromHeight(4),
                child: LinearProgressIndicator(),
              )
            : null,
        actions: <Widget>[
          if (d != null && (status?.isOpen ?? false))
            IconButton(
              tooltip: l10n.ttEditTitle,
              icon: const Icon(Icons.edit_outlined),
              onPressed: () =>
                  context.push(AppRoutes.editThinkTwiceItem(itemId)),
            ),
        ],
      ),
      body: ThinkTwiceValueView<WishlistItemDetail>(
        value: item,
        onRetry: () => ref.invalidate(thinkTwiceItemProvider(itemId)),
        data: (WishlistItemDetail d) => RefreshIndicator(
          onRefresh: () =>
              ref.read(thinkTwiceItemProvider(itemId).notifier).reload(),
          child: _Body(item: d),
        ),
      ),
    );
  }
}

class _Body extends ConsumerWidget {
  const _Body({required this.item});

  final WishlistItemDetail item;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final ThinkTwiceStatus status = ThinkTwiceStatus.of(item.status.json);
    final String? photo = item.photoFileId;
    final Money? kept = item.kept;
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.only(bottom: Insets.xl),
      children: <Widget>[
        ContentFrame(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              if (photo != null) ...<Widget>[
                WishlistPhoto(fileId: photo),
                const SizedBox(height: Insets.md),
              ],
              Semantics(
                header: true,
                child: Text(item.name, style: theme.textTheme.headlineSmall),
              ),
              const SizedBox(height: Insets.xs),
              Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.xs,
                children: <Widget>[
                  StatusLabel(
                    text: thinkTwiceStatusLabel(l10n, status),
                    tone: thinkTwiceStatusTone(status),
                    icon: thinkTwiceStatusIcon(status),
                  ),
                  if (item.impulse)
                    StatusLabel(
                      text: l10n.ttImpulse,
                      icon: Icons.bolt_outlined,
                      tone: StatusTone.caution,
                    ),
                  if (item.possiblePurchases > 0 &&
                      item.linkedTransactionId == null)
                    StatusLabel(
                      text: l10n.ttPossiblePurchase(item.possiblePurchases),
                      icon: Icons.manage_search,
                      tone: StatusTone.caution,
                    ),
                ],
              ),
              const SizedBox(height: Insets.sm),
              MoneyText(
                item.price,
                label: l10n.ttPriceNow,
                style: theme.textTheme.headlineMedium,
              ),
              PriceChangeText(item.priceChange),
              const SizedBox(height: Insets.sm),
              if (status == ThinkTwiceStatus.waiting)
                WaitCountdown(
                  endsAt: item.waitEndsAt,
                  style: theme.textTheme.titleMedium,
                ),
              if (status == ThinkTwiceStatus.skipped && kept != null)
                Text(
                  l10n.ttKeptAmount(formatMoneyText(kept, locale)),
                  style: theme.textTheme.titleMedium,
                ),
              if (status == ThinkTwiceStatus.removed)
                NoticeBanner(message: l10n.ttRemovedNotice),
            ],
          ),
        ),
        _Actions(item: item, status: status),
        if (status.isBought) ...<Widget>[
          _PurchaseSection(item: item, status: status),
          _ReviewSection(item: item),
          _ThingsIOwnSection(item: item),
        ],
        if (status == ThinkTwiceStatus.skipped) _SkippedSection(item: item),
        if (status.isOpen || item.buddy != null)
          _BuddySection(item: item, status: status),
        _Details(item: item),
        _PriceHistory(item: item),
      ],
    );
  }
}

class _Actions extends ConsumerWidget {
  const _Actions({required this.item, required this.status});

  final WishlistItemDetail item;
  final ThinkTwiceStatus status;

  Future<void> _updatePrice(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final String? price = await showPriceSheet(
      context,
      currency: item.price.currency,
      initial: item.price.amount,
    );
    if (price == null || !context.mounted) {
      return;
    }
    await runItemAction(
      context,
      ref,
      item.id,
      () =>
          ref.read(thinkTwiceItemProvider(item.id).notifier).updatePrice(price),
      message: l10n.ttPriceUpdatedDone,
    );
  }

  Future<void> _remove(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.ttRemoveTitle,
      body: l10n.ttRemoveBody,
      confirmLabel: l10n.ttRemove,
      destructive: true,
    );
    if (!ok || !context.mounted) {
      return;
    }
    final bool done = await runItemAction(
      context,
      ref,
      item.id,
      () => ref.read(thinkTwiceItemProvider(item.id).notifier).remove(),
      message: l10n.ttRemoved,
    );
    if (done && context.mounted && context.canPop()) {
      context.pop();
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    if (!status.isOpen) {
      return const SizedBox.shrink();
    }
    return ContentFrame(
      child: Wrap(
        spacing: Insets.sm,
        runSpacing: Insets.sm,
        children: <Widget>[
          if (status == ThinkTwiceStatus.readyToDecide)
            FilledButton.icon(
              onPressed: () =>
                  context.push(AppRoutes.thinkTwiceDecide(item.id)),
              icon: const Icon(Icons.how_to_vote_outlined),
              label: Text(l10n.ttDecideNow),
            ),
          if (status == ThinkTwiceStatus.waiting)
            OutlinedButton.icon(
              onPressed: () => buyNowAnyway(
                context,
                ref,
                item.id,
                waitHours: item.wait.hours,
              ),
              icon: const Icon(Icons.bolt_outlined),
              label: Text(l10n.ttBuyNowAnyway),
            ),
          OutlinedButton.icon(
            onPressed: () => changeWait(
              context,
              ref,
              itemOf(item),
              title: status == ThinkTwiceStatus.waiting
                  ? l10n.ttChangeWaitTitle
                  : l10n.ttWaitLonger,
            ),
            icon: const Icon(Icons.schedule),
            label: Text(
              status == ThinkTwiceStatus.waiting
                  ? l10n.ttChangeWait
                  : l10n.ttWaitLonger,
            ),
          ),
          OutlinedButton.icon(
            onPressed: () => _updatePrice(context, ref),
            icon: const Icon(Icons.sell_outlined),
            label: Text(l10n.ttUpdatePrice),
          ),
          TextButton.icon(
            onPressed: () => _remove(context, ref),
            icon: const Icon(Icons.delete_outline),
            label: Text(l10n.ttRemove),
          ),
        ],
      ),
    );
  }
}

class _Details extends StatelessWidget {
  const _Details({required this.item});

  final WishlistItemDetail item;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String? link = item.linkUrl;
    final String? merchant = item.merchantName;
    final String? reason = item.reason;
    final String? category = item.categoryName;
    final DateTime? decided = item.decidedAt;
    final Money? decisionPrice = item.decisionPrice;
    return ContentFrame(
      child: SectionCard(
        title: l10n.ttDetailsTitle,
        children: <Widget>[
          DetailRow(
            label: l10n.ttDetailAddedPrice,
            child: MoneyText(item.addedPrice),
          ),
          DetailRow(
            label: l10n.ttDetailAdded,
            value: formatDateTime(item.addedAt.toLocal(), locale: locale),
          ),
          DetailRow(
            label: l10n.ttDetailWait,
            value:
                '${waitText(l10n, item.wait.hours)} · '
                '${_sourceText(l10n, item.wait.source)}',
          ),
          DetailRow(
            label: l10n.ttDetailWaitEnds,
            value: decideAtText(item.waitEndsAt, locale),
          ),
          if (decided != null)
            DetailRow(
              label: l10n.ttDetailDecided,
              value: formatDateTime(decided.toLocal(), locale: locale),
            ),
          if (decisionPrice != null)
            DetailRow(
              label: l10n.ttDetailDecisionPrice,
              child: MoneyText(decisionPrice),
            ),
          if (category != null)
            DetailRow(label: l10n.ttCategoryLabel, value: category),
          if (merchant != null)
            DetailRow(label: l10n.ttMerchantLabel, value: merchant),
          if (reason != null)
            DetailRow(label: l10n.ttReasonLabel, value: reason),
          if (link != null) _LinkRow(link: link),
        ],
      ),
    );
  }

  static String _sourceText(AppLocalizations l10n, WishlistWaitSource s) =>
      switch (s) {
        WishlistWaitSource.rule => l10n.ttWaitSourceRule,
        WishlistWaitSource.longerThanRule => l10n.ttWaitSourceLonger,
        WishlistWaitSource.shorterThanRule => l10n.ttWaitSourceShorter,
        WishlistWaitSource.chosenNoRate => l10n.ttWaitSourceNoRate,
        WishlistWaitSource.unrecognized => l10n.ttStatusUnknown,
      };
}

/// The item's link: shown, copied, or opened in the browser by the person
/// (Montra itself never fetches it).
class _LinkRow extends StatelessWidget {
  const _LinkRow({required this.link});

  final String link;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.sm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(l10n.ttLinkLabel, style: Theme.of(context).textTheme.labelLarge),
          SelectableText(link),
          Wrap(
            spacing: Insets.sm,
            children: <Widget>[
              TextButton.icon(
                onPressed: () async {
                  final Uri? uri = Uri.tryParse(link);
                  if (uri == null || uri.scheme != 'https') {
                    return;
                  }
                  final bool opened = await launchUrl(
                    uri,
                    mode: LaunchMode.externalApplication,
                  );
                  if (!opened && context.mounted) {
                    showSnack(context, l10n.ttLinkOpenFailed);
                  }
                },
                icon: const Icon(Icons.open_in_new),
                label: Text(l10n.ttLinkOpen),
              ),
              TextButton.icon(
                onPressed: () async {
                  await Clipboard.setData(ClipboardData(text: link));
                  if (context.mounted) {
                    showSnack(context, l10n.ttLinkCopied);
                  }
                },
                icon: const Icon(Icons.copy),
                label: Text(l10n.ttLinkCopy),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _PriceHistory extends StatelessWidget {
  const _PriceHistory({required this.item});

  final WishlistItemDetail item;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    return ContentFrame(
      child: SectionCard(
        title: l10n.ttPriceHistory,
        children: <Widget>[
          for (final WishlistPricePoint p in item.priceHistory.reversed)
            DetailRow(
              label:
                  '${LocalDates.displayDay(p.recordedAt.toLocal(), locale: locale)}'
                  ' · '
                  '${p.source == WishlistPricePointSource.added ? l10n.ttPriceAdded : l10n.ttPriceUpdatedLabel}',
              child: MoneyText(p.price),
            ),
        ],
      ),
    );
  }
}

class _BuddySection extends ConsumerWidget {
  const _BuddySection({required this.item, required this.status});

  final WishlistItemDetail item;
  final ThinkTwiceStatus status;

  Future<void> _ask(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final BuddyChoice? choice = await askBuddyFlow(
      context,
      hasReason: item.reason != null,
    );
    if (choice == null || !context.mounted) {
      return;
    }
    await runItemAction(
      context,
      ref,
      item.id,
      () => ref
          .read(thinkTwiceItemProvider(item.id).notifier)
          .askBuddy(
            choice.person.userId,
            shareReason: choice.shareReason,
            shareDecision: choice.shareDecision,
          ),
      message: l10n.ttBuddyAskedDone,
    );
  }

  Future<void> _withdraw(
    BuildContext context,
    WidgetRef ref,
    String name,
  ) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.ttBuddyWithdrawTitle,
      body: l10n.ttBuddyWithdrawBody(name),
      confirmLabel: l10n.ttBuddyWithdraw,
      destructive: true,
    );
    if (!ok || !context.mounted) {
      return;
    }
    await runItemAction(
      context,
      ref,
      item.id,
      () => ref.read(thinkTwiceItemProvider(item.id).notifier).withdrawBuddy(),
      message: l10n.ttBuddyWithdrawn,
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final WishlistBuddy? buddy = item.buddy;
    return ContentFrame(
      child: SectionCard(
        title: l10n.ttBuddySection,
        children: <Widget>[
          if (buddy == null) ...<Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Text(l10n.ttBuddyHelp),
            ),
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: OutlinedButton.icon(
                onPressed: () => _ask(context, ref),
                icon: const Icon(Icons.person_add_alt_outlined),
                label: Text(l10n.ttBuddyAsk),
              ),
            ),
          ] else ...<Widget>[
            BuddyAnswerView(
              buddy: buddy,
              onWithdraw: status.isOpen
                  ? () => _withdraw(
                      context,
                      ref,
                      buddyPartyName(l10n, buddy.partyKind, buddy.displayName),
                    )
                  : null,
            ),
            // Nobody is left to share the decision with once the buddy
            // deleted their account.
            if (status != ThinkTwiceStatus.removed)
              if (buddy.partyKind == WishlistBuddyPartyKind.deleted)
                Padding(
                  padding: const EdgeInsets.fromLTRB(
                    Insets.md,
                    0,
                    Insets.md,
                    Insets.md,
                  ),
                  child: Text(
                    l10n.ttBuddyDeletedNoShare,
                    style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                )
              else
                _ShareDecision(item: item, buddy: buddy),
          ],
        ],
      ),
    );
  }
}

/// "Share my decision with {buddy}": the buddy then sees only "still
/// waiting", "bought" or "skipped" on their request, nothing else. Saved
/// at once with the item's version (a stale one reloads the item).
class _ShareDecision extends ConsumerStatefulWidget {
  const _ShareDecision({required this.item, required this.buddy});

  final WishlistItemDetail item;
  final WishlistBuddy buddy;

  @override
  ConsumerState<_ShareDecision> createState() => _ShareDecisionState();
}

class _ShareDecisionState extends ConsumerState<_ShareDecision> {
  bool? _pending;

  Future<void> _set(bool share) async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _pending = share);
    await runItemAction(
      context,
      ref,
      widget.item.id,
      () => ref
          .read(thinkTwiceItemProvider(widget.item.id).notifier)
          .shareDecision(share: share),
      message: share
          ? l10n.ttBuddyShareDecisionOn
          : l10n.ttBuddyShareDecisionOff,
    );
    if (mounted) {
      setState(() => _pending = null);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final WishlistBuddy buddy = widget.buddy;
    final String name = buddyPartyName(
      l10n,
      buddy.partyKind,
      buddy.displayName,
    );
    final bool? pending = _pending;
    final String? seen = buddy.shareDecision
        ? sharedDecisionLabel(l10n, buddy.sharedDecision)
        : null;
    return Padding(
      padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.md),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            value: pending ?? buddy.shareDecision,
            title: Text(l10n.ttBuddyShareDecision(name)),
            subtitle: Text(l10n.ttBuddyShareDecisionHelp(name)),
            onChanged: pending != null ? null : _set,
          ),
          if (seen != null)
            Semantics(
              liveRegion: true,
              child: Text(
                l10n.ttBuddyTheySee(name, seen),
                style: theme.textTheme.bodyMedium,
              ),
            ),
        ],
      ),
    );
  }
}

/// The buddy's answer as only the owner sees it (or that it is pending).
class BuddyAnswerView extends StatelessWidget {
  /// Creates the view.
  const BuddyAnswerView({required this.buddy, this.onWithdraw, super.key});

  /// The buddy.
  final WishlistBuddy buddy;

  /// Withdraws the question; hidden when null.
  final VoidCallback? onWithdraw;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String name = buddyPartyName(
      l10n,
      buddy.partyKind,
      buddy.displayName,
    );
    final WishlistBuddyAnswer? answer = buddy.answer;
    final String? comment = buddy.comment;
    final VoidCallback? withdraw = onWithdraw;
    return Padding(
      padding: const EdgeInsets.all(Insets.md),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(l10n.ttBuddyAsked(name), style: theme.textTheme.titleSmall),
          const SizedBox(height: Insets.xs),
          if (answer == null)
            StatusLabel(
              text: l10n.ttBuddyPending,
              icon: Icons.hourglass_top_outlined,
            )
          else
            Text(
              l10n.ttBuddySaid(name, buddyAnswerLabel(l10n, answer.json)),
              semanticsLabel: l10n.ttBuddySaid(
                name,
                answer == WishlistBuddyAnswer.yes
                    ? l10n.ttBuddyYesSemantics
                    : l10n.ttBuddyNoSemantics,
              ),
              style: theme.textTheme.titleMedium,
            ),
          if (comment != null && comment.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: Insets.xs),
              child: Text('“$comment”'),
            ),
          Padding(
            padding: const EdgeInsets.only(top: Insets.xs),
            child: Text(
              buddy.shareReason
                  ? l10n.ttBuddySharedReason
                  : l10n.ttBuddyNotSharedReason,
              style: theme.textTheme.bodySmall,
            ),
          ),
          if (withdraw != null)
            TextButton.icon(
              onPressed: withdraw,
              icon: const Icon(Icons.undo),
              label: Text(l10n.ttBuddyWithdraw),
            ),
        ],
      ),
    );
  }
}

class _PurchaseSection extends ConsumerStatefulWidget {
  const _PurchaseSection({required this.item, required this.status});

  final WishlistItemDetail item;
  final ThinkTwiceStatus status;

  @override
  ConsumerState<_PurchaseSection> createState() => _PurchaseSectionState();
}

class _PurchaseSectionState extends ConsumerState<_PurchaseSection> {
  final IdempotentSubmission _submission = IdempotentSubmission();

  WishlistItemDetail get item => widget.item;

  ThinkTwiceItemController get _controller =>
      ref.read(thinkTwiceItemProvider(item.id).notifier);

  Future<void> _link(String transactionId) => runItemAction(
    context,
    ref,
    item.id,
    () => _controller.link(transactionId),
    message: context.l10n.ttPurchaseLinkedDone,
  );

  Future<void> _choose() async {
    final AppLocalizations l10n = context.l10n;
    final TransactionDto? tx = await showTransactionPicker(
      context,
      filter: TransactionFilter(
        types: const <String>{'expense'},
        currency: item.price.currency,
      ),
      title: l10n.ttPurchaseLinkManual,
    );
    if (tx != null && mounted) {
      await _link(tx.id);
    }
  }

  Future<void> _record() async {
    final AppLocalizations l10n = context.l10n;
    final PurchaseChoice? choice = await showRecordPurchaseSheet(
      context,
      currency: item.price.currency,
      price: item.decisionPrice ?? item.price,
    );
    if (choice == null || !mounted) {
      return;
    }
    final String key = _submission.keyFor(<String, Object?>{
      'item': item.id,
      'account_id': choice.accountId,
      'local_date': choice.localDate,
    });
    final bool ok = await runItemAction(
      context,
      ref,
      item.id,
      () => _controller.recordPurchase(
        accountId: choice.accountId,
        localDate: choice.localDate,
        key: key,
      ),
      message: l10n.ttPurchaseRecorded,
    );
    if (ok) {
      _submission.reset();
    }
  }

  Future<void> _unlink() async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.ttPurchaseUnlinkTitle,
      body: l10n.ttPurchaseUnlinkBody,
      confirmLabel: l10n.ttPurchaseUnlink,
    );
    if (!ok || !mounted) {
      return;
    }
    await runItemAction(
      context,
      ref,
      item.id,
      _controller.unlink,
      message: l10n.ttPurchaseUnlinked,
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? linked = item.linkedTransactionId;
    return ContentFrame(
      child: SectionCard(
        title: l10n.ttPurchaseSection,
        children: <Widget>[
          if (linked != null) ...<Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: StatusLabel(
                text: l10n.ttPurchaseLinked,
                tone: StatusTone.positive,
              ),
            ),
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.sm,
                children: <Widget>[
                  OutlinedButton.icon(
                    onPressed: () =>
                        context.push(AppRoutes.transactionDetail(linked)),
                    icon: const Icon(Icons.receipt_long_outlined),
                    label: Text(l10n.ttPurchaseViewTx),
                  ),
                  TextButton.icon(
                    onPressed: _unlink,
                    icon: const Icon(Icons.link_off),
                    label: Text(l10n.ttPurchaseUnlink),
                  ),
                ],
              ),
            ),
          ] else ...<Widget>[
            if (widget.status == ThinkTwiceStatus.bought)
              _Matches(itemId: item.id, onLink: _link),
            Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Wrap(
                spacing: Insets.sm,
                runSpacing: Insets.sm,
                children: <Widget>[
                  OutlinedButton.icon(
                    onPressed: _choose,
                    icon: const Icon(Icons.manage_search),
                    label: Text(l10n.ttPurchaseLinkManual),
                  ),
                  if (widget.status == ThinkTwiceStatus.bought)
                    OutlinedButton.icon(
                      onPressed: _record,
                      icon: const Icon(Icons.add_card_outlined),
                      label: Text(l10n.ttPurchaseRecord),
                    ),
                ],
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _Matches extends ConsumerWidget {
  const _Matches({required this.itemId, required this.onLink});

  final String itemId;
  final Future<void> Function(String transactionId) onLink;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final AsyncValue<List<WishlistPurchaseMatch>> matches = ref.watch(
      purchaseMatchesProvider(itemId),
    );
    final List<WishlistPurchaseMatch>? list = matches.value;
    if (list == null) {
      if (matches.hasError && !matches.isLoading) {
        return Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: NoticeBanner(
            tone: NoticeTone.warning,
            message: thinkTwiceError(l10n, matches.error!),
            action: TextButton(
              onPressed: () => ref.invalidate(purchaseMatchesProvider(itemId)),
              child: Text(l10n.actionRetry),
            ),
          ),
        );
      }
      return const Padding(
        padding: EdgeInsets.all(Insets.md),
        child: LinearProgressIndicator(),
      );
    }
    if (list.isEmpty) {
      return Padding(
        padding: const EdgeInsets.symmetric(horizontal: Insets.md),
        child: Text(
          l10n.ttPurchaseMatchesEmpty,
          style: Theme.of(context).textTheme.bodyMedium
              ?.copyWith(color: Theme.of(context).colorScheme.onSurfaceVariant),
        ),
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.md),
          child: Text(
            l10n.ttPurchaseMatchesTitle,
            style: Theme.of(context).textTheme.titleSmall,
          ),
        ),
        for (final WishlistPurchaseMatch m in list)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: Insets.md,
              vertical: Insets.xs,
            ),
            child: Card(
              child: Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(
                      <String>[
                        LocalDates.display(m.localDate, locale: locale),
                        ?m.merchantName,
                        ?m.description,
                      ].join(' · '),
                    ),
                    MoneyText(m.amount, flow: MoneyFlow.outflow),
                    const SizedBox(height: Insets.xs),
                    Semantics(
                      label: l10n.ttPurchaseMatchWhy,
                      child: Wrap(
                        spacing: Insets.xs,
                        runSpacing: Insets.xs,
                        children: <Widget>[
                          for (final WishlistPurchaseMatchReasonCodesItem r
                              in m.reasonCodes)
                            Chip(label: Text(matchReasonLabel(l10n, r))),
                        ],
                      ),
                    ),
                    Align(
                      alignment: AlignmentDirectional.centerEnd,
                      child: FilledButton(
                        onPressed: () => onLink(m.transactionId),
                        child: Text(l10n.ttPurchaseLinkThis),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
      ],
    );
  }
}

/// A bought item can become a Things I Own item (warranty, service, cost
/// per use); once tracked, the regret check shows on both.
class _ThingsIOwnSection extends StatelessWidget {
  const _ThingsIOwnSection({required this.item});

  final WishlistItemDetail item;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? owned = item.ownedItemId;
    return ContentFrame(
      child: SectionCard(
        title: l10n.ttThingsIOwnSection,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(
              owned == null ? l10n.ttThingsIOwnHelp : l10n.ttThingsIOwnTracked,
            ),
          ),
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Align(
              alignment: AlignmentDirectional.centerStart,
              child: owned == null
                  ? OutlinedButton.icon(
                      onPressed: () => context.push(
                        AppRoutes.ownedItemNew(wishlistItemId: item.id),
                      ),
                      icon: const Icon(Icons.add_task),
                      label: Text(l10n.tioTrackThisItem),
                    )
                  : OutlinedButton.icon(
                      onPressed: () => context.push(AppRoutes.ownedItem(owned)),
                      icon: const Icon(Icons.inventory_2_outlined),
                      label: Text(l10n.ttViewInThingsIOwn),
                    ),
            ),
          ),
        ],
      ),
    );
  }
}

class _ReviewSection extends ConsumerStatefulWidget {
  const _ReviewSection({required this.item});

  final WishlistItemDetail item;

  @override
  ConsumerState<_ReviewSection> createState() => _ReviewSectionState();
}

class _ReviewSectionState extends ConsumerState<_ReviewSection> {
  final TextEditingController _note = TextEditingController();
  WishlistReviewInputAnswer? _answer;

  @override
  void dispose() {
    _note.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final WishlistReviewInputAnswer? answer = _answer;
    if (answer == null) {
      return;
    }
    final String note = _note.text.trim();
    await runItemAction(
      context,
      ref,
      widget.item.id,
      () => ref
          .read(thinkTwiceItemProvider(widget.item.id).notifier)
          .review(answer, note: note.isEmpty ? null : note),
      message: context.l10n.ttReviewSaved,
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final WishlistReview? review = widget.item.review;
    final String? due = widget.item.regretDueOn;
    if (review != null) {
      final String? note = review.note;
      return ContentFrame(
        child: SectionCard(
          title: l10n.ttReviewSection,
          children: <Widget>[
            DetailRow(
              label: l10n.ttReviewYourAnswer,
              value: reviewAnswerLabel(l10n, review.answer.json),
            ),
            if (note != null && note.isNotEmpty)
              DetailRow(label: l10n.ttReviewNoteLabel, value: note),
          ],
        ),
      );
    }
    return ContentFrame(
      child: SectionCard(
        title: l10n.ttReviewSection,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: <Widget>[
                Text(l10n.ttReviewPrompt),
                if (due != null)
                  Text(
                    l10n.ttReviewDue(LocalDates.display(due, locale: locale)),
                    style: Theme.of(context).textTheme.bodySmall,
                  ),
                const SizedBox(height: Insets.sm),
                Semantics(
                  container: true,
                  label: l10n.ttReviewPrompt,
                  child: Wrap(
                    spacing: Insets.sm,
                    runSpacing: Insets.xs,
                    children: <Widget>[
                      for (final (WishlistReviewInputAnswer a, String label)
                          in <(WishlistReviewInputAnswer, String)>[
                            (
                              WishlistReviewInputAnswer.worthIt,
                              l10n.ttReviewWorthIt,
                            ),
                            (WishlistReviewInputAnswer.meh, l10n.ttReviewMeh),
                            (
                              WishlistReviewInputAnswer.regret,
                              l10n.ttReviewRegret,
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
                TextField(
                  controller: _note,
                  maxLength: 500,
                  maxLines: 3,
                  minLines: 1,
                  decoration: InputDecoration(
                    labelText: l10n.optionalLabel(l10n.ttReviewNoteLabel),
                  ),
                ),
                FilledButton(
                  onPressed: _answer == null ? null : _save,
                  child: Text(l10n.ttReviewSave),
                ),
                const SizedBox(height: Insets.md),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _SkippedSection extends ConsumerWidget {
  const _SkippedSection({required this.item});

  final WishlistItemDetail item;

  Future<void> _plan(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final GoalDto? goal = await showGoalPickerFor(
      context,
      currency: item.price.currency,
    );
    if (goal == null || !context.mounted) {
      return;
    }
    await runItemAction(
      context,
      ref,
      item.id,
      () => ref.read(thinkTwiceItemProvider(item.id).notifier).plan(goal.id),
      message: l10n.ttPlannedDone,
    );
  }

  Future<void> _reopen(BuildContext context, WidgetRef ref) async {
    final AppLocalizations l10n = context.l10n;
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.ttReopenTitle,
      body: l10n.ttReopenBody,
      confirmLabel: l10n.ttReopen,
    );
    if (!ok || !context.mounted) {
      return;
    }
    await runItemAction(
      context,
      ref,
      item.id,
      () => ref.read(thinkTwiceItemProvider(item.id).notifier).reopen(),
      message: l10n.ttReopened,
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String? goalId = item.plannedGoalId;
    return ContentFrame(
      child: SectionCard(
        title: l10n.ttKeptTitle,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Text(l10n.ttKeptNote),
          ),
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.sm,
              children: <Widget>[
                if (goalId != null && item.plannedContributionId != null)
                  OutlinedButton.icon(
                    onPressed: () => context.push(AppRoutes.goalDetail(goalId)),
                    icon: const Icon(Icons.flag_outlined),
                    label: Text(l10n.ttPlanViewGoal),
                  )
                else
                  OutlinedButton.icon(
                    onPressed: () => _plan(context, ref),
                    icon: const Icon(Icons.flag_outlined),
                    label: Text(l10n.ttPlanIntoGoal),
                  ),
                TextButton.icon(
                  onPressed: () => _reopen(context, ref),
                  icon: const Icon(Icons.undo),
                  label: Text(l10n.ttReopen),
                ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              0,
              Insets.md,
              Insets.md,
            ),
            child: Text(
              l10n.ttPlanHelp,
              style: Theme.of(context).textTheme.bodySmall,
            ),
          ),
        ],
      ),
    );
  }
}

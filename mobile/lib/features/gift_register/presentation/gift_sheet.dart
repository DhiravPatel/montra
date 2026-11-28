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
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_widgets.dart';

/// Opens one gift: its details, and Edit, Void or Restore (gifts are voided,
/// never deleted: history is kept), the family card, the event, the linked
/// transaction and, for an item the user gave away, the item in Things I
/// Own.
Future<void> showGiftSheet(BuildContext context, Gift gift) =>
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (BuildContext context) => _GiftSheet(gift: gift),
    );

/// Asks to void [gift] with an optional reason (up to 200 characters), then
/// voids it: it stays in the history, marked voided, and counts nowhere. A
/// stale copy (changed elsewhere meanwhile) is read again and the user is
/// told. Returns whether it was voided.
Future<bool> confirmVoidGift(
  BuildContext context,
  WidgetRef ref,
  Gift gift,
) async {
  final AppLocalizations l10n = context.l10n;
  final String? reason = await showDialog<String>(
    context: context,
    builder: (BuildContext context) => const _VoidDialog(),
  );
  if (reason == null || !context.mounted) {
    return false;
  }
  try {
    await ref
        .read(giftActionsProvider)
        .voidGift(
          gift.id,
          gift.version,
          reason: reason.trim().isEmpty ? null : reason.trim(),
        );
    if (context.mounted) {
      showSnack(context, l10n.giftVoidedDone);
    }
    return true;
  } on Object catch (error) {
    if (context.mounted) {
      _failed(context, ref, error);
    }
    return false;
  }
}

/// Restores a voided [gift] so it counts again. Returns whether it was
/// restored.
Future<bool> restoreVoidedGift(
  BuildContext context,
  WidgetRef ref,
  Gift gift,
) async {
  final AppLocalizations l10n = context.l10n;
  try {
    await ref.read(giftActionsProvider).restoreGift(gift.id, gift.version);
    if (context.mounted) {
      showSnack(context, l10n.giftRestoredDone);
    }
    return true;
  } on Object catch (error) {
    if (context.mounted) {
      _failed(context, ref, error);
    }
    return false;
  }
}

void _failed(BuildContext context, WidgetRef ref, Object error) {
  final AppLocalizations l10n = context.l10n;
  if (giftStale(error)) {
    // Changed elsewhere (by the co-editor, say): read everything again.
    ref.read(giftRevisionProvider.notifier).bump();
    showSnack(context, l10n.versionConflictReloaded);
    return;
  }
  showSnack(context, giftError(l10n, error));
}

class _VoidDialog extends StatefulWidget {
  const _VoidDialog();

  @override
  State<_VoidDialog> createState() => _VoidDialogState();
}

class _VoidDialogState extends State<_VoidDialog> {
  final TextEditingController _reason = TextEditingController();

  @override
  void dispose() {
    _reason.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ColorScheme scheme = Theme.of(context).colorScheme;
    return AlertDialog(
      title: Text(l10n.giftVoidTitle),
      scrollable: true,
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Text(l10n.giftVoidBody),
          const SizedBox(height: Insets.md),
          TextField(
            key: const Key('gift-void-reason'),
            controller: _reason,
            maxLength: GiftVoidInput.reasonMaxLength,
            minLines: 1,
            maxLines: 3,
            decoration: InputDecoration(
              labelText: l10n.optionalLabel(l10n.giftVoidReason),
              hintText: l10n.giftVoidReasonHint,
            ),
          ),
        ],
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.actionCancel),
        ),
        FilledButton(
          style: FilledButton.styleFrom(
            backgroundColor: scheme.error,
            foregroundColor: scheme.onError,
          ),
          onPressed: () => Navigator.of(context).pop(_reason.text),
          child: Text(l10n.giftVoidConfirm),
        ),
      ],
    );
  }
}

class _GiftSheet extends ConsumerStatefulWidget {
  const _GiftSheet({required this.gift});

  final Gift gift;

  @override
  ConsumerState<_GiftSheet> createState() => _GiftSheetState();
}

class _GiftSheetState extends ConsumerState<_GiftSheet> {
  bool _busy = false;

  Future<void> _run(Future<bool> Function() task) async {
    setState(() => _busy = true);
    final bool done = await task();
    if (!mounted) {
      return;
    }
    if (done) {
      Navigator.of(context).pop();
    } else {
      setState(() => _busy = false);
    }
  }

  void _open(String route) {
    final GoRouter router = GoRouter.of(context);
    Navigator.of(context).pop();
    router.push<void>(route);
  }

  String _voidedBy(AppLocalizations l10n, GiftAddedBy by) => switch (by.kind) {
    GiftAddedByKind.you => l10n.giftVoidedByYou,
    GiftAddedByKind.formerEditor ||
    GiftAddedByKind.unrecognized => l10n.giftVoidedByFormer,
    GiftAddedByKind.owner || GiftAddedByKind.coEditor => l10n.giftVoidedByName(
      by.displayName ?? l10n.giftSomeoneElse,
    ),
  };

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = giftLocale(context);
    final Gift g = widget.gift;
    final GiftEventRef? event = g.event;
    final String? owned = g.ownedItemId;
    final String? linked = g.linkedTransactionId;
    final DateTime? voidedAt = g.voidedAt;
    final GiftAddedBy? voidedBy = g.voidedBy;
    final String voidedDetail = <String>[
      giftVoidedText(l10n, g),
      if (voidedAt != null)
        l10n.giftVoidedOn(
          LocalDates.displayDay(voidedAt.toLocal(), locale: locale),
        ),
      if (voidedBy != null) _voidedBy(l10n, voidedBy),
      l10n.giftCountsNowhere,
    ].join(' · ');
    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.md),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Semantics(
            header: true,
            child: Text(g.family.name, style: theme.textTheme.titleLarge),
          ),
          Text(
            giftDirectionLabel(l10n, g.direction.json),
            style: theme.textTheme.bodyMedium,
          ),
          const SizedBox(height: Insets.sm),
          if (g.voided) ...<Widget>[
            NoticeBanner(tone: NoticeTone.warning, message: voidedDetail),
            const SizedBox(height: Insets.sm),
          ],
          DetailRow(
            label: g.estimated ? l10n.giftEstimatedValue : l10n.giftAmount,
            value: giftAmountText(
              l10n,
              g.amount,
              estimated: g.estimated,
              locale: locale,
            ),
          ),
          if (g.itemName != null)
            DetailRow(label: l10n.giftKindItem, value: g.itemName),
          DetailRow(
            label: l10n.giftDate,
            value: LocalDates.display(g.giftDate, locale: locale),
          ),
          if (event != null)
            DetailRow(
              label: l10n.giftEvent,
              value: event.title,
              onTap: () => _open(AppRoutes.giftEvent(event.id)),
            ),
          if (g.envelopeNumber != null)
            DetailRow(
              label: l10n.giftEnvelopeNumber,
              value: '${g.envelopeNumber}',
            ),
          if (g.note != null) DetailRow(label: l10n.giftNote, value: g.note),
          if (linked != null)
            DetailRow(
              label: l10n.giftTransaction,
              value: l10n.giftTransactionLinked,
              onTap: () => _open(AppRoutes.transactionDetail(linked)),
            ),
          DetailRow(
            label: l10n.giftAddedByLabel,
            value: giftAddedByText(l10n, g.addedBy),
          ),
          DetailRow(
            label: l10n.giftFamily,
            value: g.family.name,
            onTap: () => _open(AppRoutes.giftFamily(g.family.id)),
          ),
          if (owned != null && giftOwnedItemVisible(g))
            Padding(
              padding: const EdgeInsets.only(top: Insets.sm),
              child: OutlinedButton.icon(
                onPressed: () => _open(AppRoutes.ownedItem(owned)),
                icon: const Icon(Icons.inventory_2_outlined),
                label: Text(l10n.giftOpenOwnedItem),
              ),
            ),
          const SizedBox(height: Insets.md),
          Wrap(
            alignment: WrapAlignment.end,
            spacing: Insets.sm,
            runSpacing: Insets.sm,
            children: <Widget>[
              if (g.voided)
                FilledButton.icon(
                  onPressed: _busy
                      ? null
                      : () => _run(() => restoreVoidedGift(context, ref, g)),
                  icon: const Icon(Icons.restore),
                  label: Text(l10n.giftRestore),
                )
              else ...<Widget>[
                OutlinedButton.icon(
                  onPressed: _busy
                      ? null
                      : () => _run(() => confirmVoidGift(context, ref, g)),
                  icon: const Icon(Icons.block_outlined),
                  label: Text(l10n.giftVoid),
                ),
                FilledButton.icon(
                  onPressed: _busy
                      ? null
                      : () => _open(AppRoutes.giftEdit(g.id)),
                  icon: const Icon(Icons.edit_outlined),
                  label: Text(l10n.actionEdit),
                ),
              ],
            ],
          ),
        ],
      ),
    );
  }
}

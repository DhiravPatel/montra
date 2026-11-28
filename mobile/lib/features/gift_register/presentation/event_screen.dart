import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/accounts/presentation/account_picker.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_export_sheet.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_payment.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_sheet.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_widgets.dart';

/// An event page. Their events: the reciprocity card with the host family
/// (a record, not money owed), the suggested amount with "Why this number"
/// (worked out with the event's own rule when it has one), the planned
/// amount and Mark given (pre-filled with it). Our events: envelope
/// counting and the saved cash counts. Both: the gifts at the event,
/// voided ones marked and left out of the totals per currency; each opens
/// to edit, void or restore it. Condolence events use a quiet style.
class GiftEventScreen extends ConsumerWidget {
  /// Creates the screen for [eventId].
  const GiftEventScreen({required this.eventId, super.key});

  /// The event.
  final String eventId;

  Future<void> _menu(
    BuildContext context,
    WidgetRef ref,
    GiftEventDetail e,
    String action,
  ) async {
    final AppLocalizations l10n = context.l10n;
    switch (action) {
      case 'edit':
        await context.push(AppRoutes.giftEventEdit(e.id));
      case 'export':
        await showGiftExportSheet(context, ref, eventId: e.id);
      case 'delete':
        final bool ok = await showConfirmDialog(
          context,
          title: l10n.giftEventDeleteTitle,
          body: l10n.giftEventDeleteBody,
          confirmLabel: l10n.actionDelete,
          destructive: true,
        );
        if (!ok || !context.mounted) {
          return;
        }
        try {
          await ref.read(giftActionsProvider).deleteEvent(e.id, e.version);
          if (context.mounted) {
            context.pop();
          }
        } on Object catch (error) {
          if (context.mounted) {
            showSnack(context, giftError(l10n, error));
          }
        }
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<GiftEventDetail> value = ref.watch(
      giftEventProvider(eventId),
    );
    final GiftEventDetail? e = value.value;
    return Scaffold(
      appBar: AppBar(
        title: Text(e?.title ?? l10n.giftEventTitle),
        actions: <Widget>[
          if (e != null)
            PopupMenuButton<String>(
              tooltip: l10n.giftMoreActions,
              onSelected: (String a) => _menu(context, ref, e, a),
              itemBuilder: (BuildContext context) => <PopupMenuEntry<String>>[
                PopupMenuItem<String>(
                  value: 'edit',
                  child: Text(l10n.actionEdit),
                ),
                PopupMenuItem<String>(
                  value: 'export',
                  child: Text(l10n.giftExport),
                ),
                if (e.givenCount + e.receivedCount == 0)
                  PopupMenuItem<String>(
                    value: 'delete',
                    child: Text(l10n.actionDelete),
                  ),
              ],
            ),
        ],
      ),
      body: GiftValueView<GiftEventDetail>(
        value: value,
        onRetry: () => ref.invalidate(giftEventProvider(eventId)),
        data: (GiftEventDetail e) => _EventBody(event: e),
      ),
    );
  }
}

class _EventBody extends ConsumerWidget {
  const _EventBody({required this.event});

  final GiftEventDetail event;

  Future<void> _usePlanned(
    BuildContext context,
    WidgetRef ref,
    Money amount,
  ) async {
    final AppLocalizations l10n = context.l10n;
    try {
      await ref
          .read(giftActionsProvider)
          .updateEvent(
            event.id,
            GiftEventPatch(
              version: event.version,
              plannedAmount: amount.amount,
              plannedCurrency: amount.currency,
            ),
          );
      if (context.mounted) {
        showSnack(context, l10n.giftPlannedSaved);
      }
    } on Object catch (error) {
      if (context.mounted) {
        showSnack(context, giftError(l10n, error));
      }
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String locale = giftLocale(context);
    final ThemeData theme = Theme.of(context);
    final GiftEventDetail e = event;
    final String type = e.eventType.json;
    final bool theirs = e.side.json == 'theirs';
    final GiftSuggestion? suggestion = e.suggestion;
    final GiftReciprocity? reciprocity = e.reciprocity;
    return ListView(
      padding: const EdgeInsets.fromLTRB(Insets.md, Insets.sm, Insets.md, 96),
      children: <Widget>[
        SectionCard(
          children: <Widget>[
            ListTile(
              leading: ExcludeSemantics(child: Icon(giftEventTypeIcon(type))),
              title: Text(giftEventTypeLabel(l10n, type)),
              subtitle: Text(
                <String>[
                  LocalDates.displayLong(e.eventDate, locale: locale),
                  giftSideLabel(l10n, e.side.json),
                ].join(' · '),
              ),
            ),
            if (e.hostFamily != null)
              DetailRow(
                label: l10n.giftHostFamily,
                value: e.hostFamily!.name,
                onTap: () =>
                    context.push(AppRoutes.giftFamily(e.hostFamily!.id)),
              ),
            if (e.notes != null)
              DetailRow(label: l10n.giftNotes, value: e.notes),
            if (e.ruleOverride != null)
              DetailRow(
                label: l10n.giftRuleTitle,
                value: l10n.giftRuleEventOnly(
                  giftRuleText(l10n, e.ruleOverride!),
                ),
              ),
            DetailRow(
              label: l10n.giftAddedByLabel,
              value: giftAddedByText(l10n, e.addedBy),
            ),
          ],
        ),
        if (giftQuiet(type))
          Padding(
            padding: const EdgeInsets.only(top: Insets.sm),
            child: Text(l10n.giftQuietNote, style: theme.textTheme.bodySmall),
          ),
        const SizedBox(height: Insets.md),
        if (theirs) ...<Widget>[
          if (reciprocity != null) ...<Widget>[
            GiftReciprocityCard(reciprocity: reciprocity),
            const SizedBox(height: Insets.md),
          ],
          if (suggestion != null) ...<Widget>[
            GiftSuggestionCard(
              suggestion: suggestion,
              onUse: e.givenCount == 0
                  ? (Money m) => _usePlanned(context, ref, m)
                  : null,
            ),
            const SizedBox(height: Insets.md),
          ],
          SectionCard(
            title: l10n.giftPlanned,
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  Insets.md,
                  0,
                  Insets.md,
                  Insets.md,
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    if (e.planned != null)
                      MoneyText(
                        e.planned!,
                        style: theme.textTheme.titleLarge,
                        label: l10n.giftPlanned,
                      )
                    else
                      Text(
                        l10n.giftNoPlanned,
                        style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                          color: Theme.of(context).colorScheme.onSurfaceVariant,
                        ),
                      ),
                    const SizedBox(height: Insets.sm),
                    if (e.givenCount == 0)
                      FilledButton.icon(
                        onPressed: () => showMarkGivenSheet(context, e),
                        icon: const Icon(Icons.check),
                        label: Text(l10n.giftMarkGiven),
                      )
                    else
                      Text(l10n.giftGivenRecorded(e.givenCount)),
                  ],
                ),
              ),
            ],
          ),
        ] else ...<Widget>[
          SectionCard(
            title: l10n.giftEnvelopesTitle,
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  Insets.md,
                  0,
                  Insets.md,
                  Insets.md,
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(l10n.giftEnvelopesIntro),
                    for (final GiftEnvelopeCount c in e.counts)
                      Padding(
                        padding: const EdgeInsets.only(top: Insets.xs),
                        child: Text(
                          l10n.giftCountSummary(
                            formatMoneyText(c.entries, locale),
                            formatMoneyText(c.counted, locale),
                            formatMoneyText(c.difference, locale),
                          ),
                        ),
                      ),
                    const SizedBox(height: Insets.sm),
                    FilledButton.icon(
                      onPressed: () =>
                          context.push(AppRoutes.giftEnvelopes(e.id)),
                      icon: const Icon(Icons.mail_outline),
                      label: Text(l10n.giftCountEnvelopes),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ],
        const SizedBox(height: Insets.md),
        SectionCard(
          title: l10n.giftAtThisEvent,
          trailing: TextButton(
            onPressed: () => context.push(
              AppRoutes.giftNew(
                direction: theirs ? 'given' : 'received',
                eventId: e.id,
                familyId: e.hostFamily?.id,
              ),
            ),
            child: Text(l10n.giftAdd, semanticsLabel: l10n.giftAddAtEvent),
          ),
          children: <Widget>[
            if (e.gifts.isEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Text(
                  l10n.giftNoneAtEvent,
                  style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            for (final Gift g in e.gifts)
              GiftTile(gift: g, onTap: () => showGiftSheet(context, g)),
            if (e.totals.isNotEmpty)
              Padding(
                padding: const EdgeInsets.all(Insets.sm),
                child: GiftTotalsView(totals: e.totals),
              ),
          ],
        ),
      ],
    );
  }
}

/// Mark given: the gift given at one of their events, pre-filled with the
/// planned amount, optionally linked to an expense the user already
/// recorded or recorded as a new payment from an account.
Future<void> showMarkGivenSheet(BuildContext context, GiftEventDetail event) =>
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (BuildContext context) => _MarkGiven(event: event),
    );

class _MarkGiven extends ConsumerStatefulWidget {
  const _MarkGiven({required this.event});

  final GiftEventDetail event;

  @override
  ConsumerState<_MarkGiven> createState() => _MarkGivenState();
}

class _MarkGivenState extends ConsumerState<_MarkGiven> {
  late final GiftEventDetail _e = widget.event;
  late final TextEditingController _amount = TextEditingController(
    text: _e.planned?.amount ?? _e.suggestion?.amount?.amount ?? '',
  );
  final TextEditingController _note = TextEditingController();
  late final String _currency =
      _e.planned?.currency ?? _e.suggestion?.currency ?? 'INR';
  late final String _key = ref.read(giftActionsProvider).newKey();
  GiftPaymentMode _mode = GiftPaymentMode.none;
  AccountDto? _account;
  TransactionDto? _transaction;
  bool _busy = false;
  String? _error;
  String? _paymentError;

  @override
  void dispose() {
    _amount.dispose();
    _note.dispose();
    super.dispose();
  }

  Future<void> _pickTransaction() async {
    final TransactionDto? t = await showGiftTransactionPicker(
      context,
      direction: 'given',
      currency: _currency,
    );
    if (t != null && mounted) {
      setState(() {
        _transaction = t;
        _paymentError = null;
      });
    }
  }

  Future<void> _pickAccount() async {
    final AccountDto? a = await showAccountPicker(context, currency: _currency);
    if (a != null && mounted) {
      setState(() {
        _account = a;
        _paymentError = null;
      });
    }
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final String? amount = readAmount(
      context,
      ref,
      _amount.text,
      currency: _currency,
    ).value;
    if (amount == null) {
      setState(() => _error = l10n.amountInvalid);
      return;
    }
    final TransactionDto? link = _mode == GiftPaymentMode.link
        ? _transaction
        : null;
    final AccountDto? account = _mode == GiftPaymentMode.record
        ? _account
        : null;
    if (_mode == GiftPaymentMode.link && link == null) {
      setState(() => _paymentError = l10n.giftLinkRequired);
      return;
    }
    if (_mode == GiftPaymentMode.record && account == null) {
      setState(() => _paymentError = l10n.giftAccountRequired);
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref
          .read(giftActionsProvider)
          .markGiven(
            _e.id,
            GiftMarkGivenInput(
              version: _e.version,
              amount: amount,
              currency: _currency,
              note: _note.text.trim().isEmpty ? null : _note.text.trim(),
              linkTransactionId: link?.id,
              payment: account == null
                  ? null
                  : GiftPaymentInput(accountId: account.id),
            ),
            _key,
          );
      if (mounted) {
        Navigator.of(context).pop();
        showSnack(context, l10n.giftMarkedGiven);
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = giftError(l10n, error);
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Padding(
      padding: EdgeInsets.only(
        left: Insets.md,
        right: Insets.md,
        bottom: MediaQuery.viewInsetsOf(context).bottom + Insets.md,
      ),
      child: SingleChildScrollView(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              header: true,
              child: Text(
                l10n.giftMarkGiven,
                style: Theme.of(context).textTheme.titleLarge,
              ),
            ),
            const SizedBox(height: Insets.md),
            AmountField(
              controller: _amount,
              label: l10n.giftAmount,
              currency: _currency,
              autofocus: true,
              helperText: _e.planned == null ? null : l10n.giftPrefilledPlanned,
            ),
            const SizedBox(height: Insets.sm),
            TextField(
              controller: _note,
              maxLength: 500,
              decoration: InputDecoration(labelText: l10n.giftNote),
            ),
            GiftPaymentFields(
              direction: 'given',
              currency: _currency,
              mode: _mode,
              transaction: _transaction,
              account: _account,
              errorText: _paymentError,
              onMode: (GiftPaymentMode m) => setState(() {
                _mode = m;
                _paymentError = null;
              }),
              onPickTransaction: _pickTransaction,
              onPickAccount: _pickAccount,
            ),
            const SizedBox(height: Insets.md),
            if (_error != null)
              Padding(
                padding: const EdgeInsets.only(bottom: Insets.sm),
                child: Text(
                  _error!,
                  style: TextStyle(color: Theme.of(context).colorScheme.error),
                ),
              ),
            FilledButton(
              onPressed: _busy ? null : _save,
              child: Text(l10n.giftMarkGiven),
            ),
          ],
        ),
      ),
    );
  }
}

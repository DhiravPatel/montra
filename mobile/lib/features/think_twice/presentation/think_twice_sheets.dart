import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/features/accounts/presentation/account_picker.dart';
import 'package:montra_mobile/features/goals/application/goals_providers.dart';
import 'package:montra_mobile/features/people/presentation/people_pickers.dart';

/// Picks one of the user's active goals in [currency] (amounts are never
/// converted between currencies). Returns null when dismissed.
Future<GoalDto?> showGoalPickerFor(
  BuildContext context, {
  required String currency,
}) async {
  final AppLocalizations l10n = context.l10n;
  final Picked<GoalDto>? picked = await showSingleSelection<GoalDto, GoalDto>(
    context,
    title: l10n.ttGoalPickerTitle,
    source: goalsProvider('active'),
    onRetry: (WidgetRef ref) => ref.invalidate(goalsProvider('active')),
    items: (BuildContext context, List<GoalDto> data) =>
        <SelectionItem<GoalDto>>[
          for (final GoalDto g in data)
            if (g.target.currency == currency)
              SelectionItem<GoalDto>(
                id: g.id,
                value: g,
                label: g.name,
                subtitle: formatMoneyText(
                  g.target,
                  Localizations.localeOf(context).toString(),
                ),
                leading: const Icon(Icons.flag_outlined),
              ),
        ],
    emptyText: l10n.ttGoalPickerEmpty(currency),
  );
  return picked?.value;
}

/// Asks for a new price in [currency]. Returns the exact decimal string,
/// or null when dismissed.
Future<String?> showPriceSheet(
  BuildContext context, {
  required String currency,
  String? initial,
}) => showModalBottomSheet<String>(
  context: context,
  isScrollControlled: true,
  useSafeArea: true,
  showDragHandle: true,
  builder: (BuildContext context) =>
      _PriceSheet(currency: currency, initial: initial),
);

class _PriceSheet extends ConsumerStatefulWidget {
  const _PriceSheet({required this.currency, this.initial});

  final String currency;
  final String? initial;

  @override
  ConsumerState<_PriceSheet> createState() => _PriceSheetState();
}

class _PriceSheetState extends ConsumerState<_PriceSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final TextEditingController _price = TextEditingController(
    text: widget.initial ?? '',
  );

  @override
  void dispose() {
    _price.dispose();
    super.dispose();
  }

  void _save() {
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final String? value = readAmount(
      context,
      ref,
      _price.text,
      currency: widget.currency,
    ).value;
    if (value != null) {
      Navigator.of(context).pop(value);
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
      child: Form(
        key: _form,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Semantics(
                header: true,
                child: Text(
                  l10n.ttUpdatePriceTitle,
                  style: Theme.of(context).textTheme.titleLarge,
                ),
              ),
              const SizedBox(height: Insets.xs),
              Text(l10n.ttUpdatePriceHelp),
              const SizedBox(height: Insets.md),
              AmountField(
                controller: _price,
                label: l10n.ttPriceLabel,
                currency: widget.currency,
                autofocus: true,
                textInputAction: TextInputAction.done,
              ),
              const SizedBox(height: Insets.md),
              FilledButton(onPressed: _save, child: Text(l10n.ttSave)),
            ],
          ),
        ),
      ),
    );
  }
}

/// What the person chose when recording a purchase.
typedef PurchaseChoice = ({String accountId, String? localDate});

/// Asks for the account (in [currency]) and date of a purchase of
/// [price]. Returns null when dismissed.
Future<PurchaseChoice?> showRecordPurchaseSheet(
  BuildContext context, {
  required String currency,
  required Money price,
}) => showModalBottomSheet<PurchaseChoice>(
  context: context,
  isScrollControlled: true,
  useSafeArea: true,
  showDragHandle: true,
  builder: (BuildContext context) =>
      _RecordPurchaseSheet(currency: currency, price: price),
);

class _RecordPurchaseSheet extends StatefulWidget {
  const _RecordPurchaseSheet({required this.currency, required this.price});

  final String currency;
  final Money price;

  @override
  State<_RecordPurchaseSheet> createState() => _RecordPurchaseSheetState();
}

class _RecordPurchaseSheetState extends State<_RecordPurchaseSheet> {
  AccountDto? _account;
  String? _date;
  bool _tried = false;

  Future<void> _pickAccount() async {
    final AccountDto? a = await showAccountPicker(
      context,
      selectedId: _account?.id,
      currency: widget.currency,
    );
    if (a != null && mounted) {
      setState(() => _account = a);
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final AccountDto? account = _account;
    return Padding(
      padding: EdgeInsets.only(
        left: Insets.md,
        right: Insets.md,
        bottom: MediaQuery.viewInsetsOf(context).bottom + Insets.md,
      ),
      child: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              header: true,
              child: Text(
                l10n.ttPurchaseRecordTitle,
                style: Theme.of(context).textTheme.titleLarge,
              ),
            ),
            const SizedBox(height: Insets.xs),
            Text(
              l10n.ttPurchaseRecordHelp(formatMoneyText(widget.price, locale)),
            ),
            const SizedBox(height: Insets.md),
            SelectorField(
              label: l10n.ttPurchaseAccount,
              value: account?.name,
              icon: Icons.account_balance_wallet_outlined,
              helperText: l10n.ttPurchaseAccountHelp(widget.currency),
              errorText: _tried && account == null
                  ? l10n.ttPurchaseAccountRequired
                  : null,
              onTap: _pickAccount,
            ),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.ttPurchaseDate,
              value: _date,
              emptyLabel: l10n.dateToday,
              clearable: true,
              lastDate: LocalDates.today(),
              onChanged: (String? d) => setState(() => _date = d),
            ),
            const SizedBox(height: Insets.md),
            FilledButton(
              onPressed: () {
                setState(() => _tried = true);
                final AccountDto? a = _account;
                if (a != null) {
                  Navigator.of(context)
                      .pop<PurchaseChoice>((accountId: a.id, localDate: _date));
                }
              },
              child: Text(l10n.ttPurchaseRecord),
            ),
          ],
        ),
      ),
    );
  }
}

/// Who to ask, whether they may see the "why", and whether they also see
/// the decision (still waiting, bought or skipped, nothing else).
typedef BuddyChoice = ({
  PersonChoice person,
  bool shareReason,
  bool shareDecision,
});

/// Picks a friend to ask about an item, then whether they may see the
/// "why" ([hasReason]) and the decision. Returns null when dismissed.
Future<BuddyChoice?> askBuddyFlow(
  BuildContext context, {
  required bool hasReason,
}) async {
  final PersonChoice? person = await showPersonPicker(context);
  if (person == null || !context.mounted) {
    return null;
  }
  final ({bool reason, bool decision})? share =
      await showDialog<({bool reason, bool decision})>(
        context: context,
        builder: (BuildContext dialogContext) =>
            _AskBuddyDialog(person: person, hasReason: hasReason),
      );
  return share == null
      ? null
      : (
          person: person,
          shareReason: share.reason,
          shareDecision: share.decision,
        );
}

class _AskBuddyDialog extends StatefulWidget {
  const _AskBuddyDialog({required this.person, required this.hasReason});

  final PersonChoice person;
  final bool hasReason;

  @override
  State<_AskBuddyDialog> createState() => _AskBuddyDialogState();
}

class _AskBuddyDialogState extends State<_AskBuddyDialog> {
  bool _share = false;
  bool _shareDecision = false;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return AlertDialog(
      title: Text(l10n.ttBuddyAskTitle(widget.person.displayName)),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(l10n.ttBuddyHelp),
            if (widget.hasReason)
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                value: _share,
                title: Text(l10n.ttBuddyShareReason),
                onChanged: (bool v) => setState(() => _share = v),
              ),
            CheckboxListTile(
              contentPadding: EdgeInsets.zero,
              controlAffinity: ListTileControlAffinity.leading,
              value: _shareDecision,
              title: Text(l10n.ttBuddyAskShareDecision),
              subtitle: Text(l10n.ttBuddyAskShareDecisionHelp),
              onChanged: (bool? v) =>
                  setState(() => _shareDecision = v ?? false),
            ),
          ],
        ),
      ),
      actions: <Widget>[
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.actionCancel),
        ),
        FilledButton(
          onPressed: () => Navigator.of(context)
              .pop<({bool reason, bool decision})>((
                reason: _share,
                decision: _shareDecision,
              )),
          child: Text(l10n.ttBuddyAskConfirm),
        ),
      ],
    );
  }
}

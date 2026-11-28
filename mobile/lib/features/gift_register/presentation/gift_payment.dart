import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_widgets.dart';

/// How a gift shows in the user's money.
enum GiftPaymentMode {
  /// Not recorded in an account.
  none,

  /// Linked to a transaction the user already recorded.
  link,

  /// Recorded as a new expense (given) or income (received) in an account.
  record,
}

/// The transaction type a gift links: an expense for a gift given, an
/// income for a gift received.
String giftLinkType(String direction) =>
    direction == 'given' ? 'expense' : 'income';

/// A transaction's name: its merchant, description or category.
String giftTransactionTitle(AppLocalizations l10n, TransactionDto t) =>
    t.merchant?.name ??
    t.description ??
    t.category?.name ??
    (t.typeValue == TransactionDtoType.income
        ? l10n.giftTransactionIncome
        : l10n.giftTransactionExpense);

/// A transaction on one line: name, amount and date.
String giftTransactionSummary(
  AppLocalizations l10n,
  TransactionDto t,
  String locale,
) => <String>[
  giftTransactionTitle(l10n, t),
  formatMoneyText(t.amount, locale),
  LocalDates.display(t.localDate, locale: locale),
].join(' · ');

/// Where a gift shows in the user's money: not recorded, linked to a
/// transaction already recorded (picked from their own transactions of the
/// matching type and [currency], not linked to another gift) or, when
/// [allowRecord], recorded as a new one in an account. Large-text safe: the
/// choices are a vertical list.
class GiftPaymentFields extends StatelessWidget {
  /// Creates the fields.
  const GiftPaymentFields({
    required this.direction,
    required this.currency,
    required this.mode,
    required this.onMode,
    required this.onPickTransaction,
    this.onPickAccount,
    this.transaction,
    this.linkedId,
    this.account,
    this.allowRecord = true,
    this.errorText,
    super.key,
  });

  /// `given` or `received`.
  final String direction;

  /// The gift's currency.
  final String currency;

  /// The current choice.
  final GiftPaymentMode mode;

  /// A new choice.
  final ValueChanged<GiftPaymentMode> onMode;

  /// Opens the transaction picker.
  final VoidCallback onPickTransaction;

  /// Opens the account picker (record a new one).
  final VoidCallback? onPickAccount;

  /// The transaction picked to link.
  final TransactionDto? transaction;

  /// The transaction the gift links already (editing), when none is picked.
  final String? linkedId;

  /// The account for a new transaction.
  final AccountDto? account;

  /// Whether a new transaction can be recorded (not when editing).
  final bool allowRecord;

  /// What is missing.
  final String? errorText;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = giftLocale(context);
    final bool given = direction == 'given';
    final TransactionDto? t = transaction;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        FormSectionHeader(l10n.giftTransaction),
        RadioGroup<GiftPaymentMode>(
          groupValue: mode,
          onChanged: (GiftPaymentMode? m) {
            if (m != null) {
              onMode(m);
            }
          },
          child: Column(
            children: <Widget>[
              RadioListTile<GiftPaymentMode>(
                contentPadding: EdgeInsets.zero,
                value: GiftPaymentMode.none,
                title: Text(l10n.giftPaymentNone),
              ),
              RadioListTile<GiftPaymentMode>(
                contentPadding: EdgeInsets.zero,
                value: GiftPaymentMode.link,
                title: Text(
                  given
                      ? l10n.giftPaymentLinkExpense
                      : l10n.giftPaymentLinkIncome,
                ),
              ),
              if (allowRecord)
                RadioListTile<GiftPaymentMode>(
                  contentPadding: EdgeInsets.zero,
                  value: GiftPaymentMode.record,
                  title: Text(
                    given
                        ? l10n.giftPaymentRecordExpense
                        : l10n.giftPaymentRecordIncome,
                  ),
                  subtitle: Text(
                    given ? l10n.giftPaidFromHelp : l10n.giftDepositHelp,
                  ),
                ),
            ],
          ),
        ),
        if (mode == GiftPaymentMode.link)
          SelectorField(
            key: const Key('gift-link-transaction'),
            label: l10n.giftTransaction,
            value: t != null
                ? giftTransactionSummary(l10n, t, locale)
                : (linkedId != null ? l10n.giftTransactionLinked : null),
            placeholder: l10n.giftPickTransaction,
            icon: Icons.receipt_long_outlined,
            helperText: given
                ? l10n.giftLinkHelpExpense(currency)
                : l10n.giftLinkHelpIncome(currency),
            errorText: errorText,
            onTap: onPickTransaction,
          ),
        if (mode == GiftPaymentMode.record)
          SelectorField(
            label: given ? l10n.giftPaidFrom : l10n.giftDepositedInto,
            value: account?.name,
            placeholder: l10n.giftPickAccount,
            icon: Icons.account_balance_wallet_outlined,
            errorText: errorText,
            onTap: onPickAccount,
          ),
      ],
    );
  }
}

/// Picks one of the user's own transactions for a gift going [direction]
/// in [currency]: expenses for a gift given, income for a gift received,
/// in that currency, not deleted and not already linked to a gift that
/// counts. Returns null when dismissed.
Future<TransactionDto?> showGiftTransactionPicker(
  BuildContext context, {
  required String direction,
  required String currency,
}) => showModalBottomSheet<TransactionDto>(
  context: context,
  isScrollControlled: true,
  useSafeArea: true,
  showDragHandle: true,
  builder: (BuildContext context) =>
      _TransactionPicker(type: giftLinkType(direction), currency: currency),
);

class _TransactionPicker extends ConsumerStatefulWidget {
  const _TransactionPicker({required this.type, required this.currency});

  final String type;
  final String currency;

  @override
  ConsumerState<_TransactionPicker> createState() => _TransactionPickerState();
}

class _TransactionPickerState extends ConsumerState<_TransactionPicker> {
  final TextEditingController _query = TextEditingController();
  Timer? _debounce;
  String _text = '';

  @override
  void dispose() {
    _debounce?.cancel();
    _query.dispose();
    super.dispose();
  }

  void _changed(String value) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 350), () {
      if (mounted) {
        setState(() => _text = value.trim());
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = giftLocale(context);
    final bool expense = widget.type == 'expense';
    final GiftLinkQuery q = GiftLinkQuery(
      type: widget.type,
      currency: widget.currency,
      text: _text,
    );
    final AsyncValue<List<TransactionDto>> results = ref.watch(
      giftLinkableTransactionsProvider(q),
    );
    final String help = expense
        ? l10n.giftLinkHelpExpense(widget.currency)
        : l10n.giftLinkHelpIncome(widget.currency);
    return SizedBox(
      height: MediaQuery.sizeOf(context).height * 0.85,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: Insets.md),
            child: Semantics(
              header: true,
              child: Text(
                expense
                    ? l10n.giftPickTransactionExpense
                    : l10n.giftPickTransactionIncome,
                style: Theme.of(context).textTheme.titleLarge,
              ),
            ),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Insets.md,
              Insets.xs,
              Insets.md,
              0,
            ),
            child: Text(help, style: Theme.of(context).textTheme.bodySmall),
          ),
          Padding(
            padding: const EdgeInsets.all(Insets.md),
            child: TextField(
              controller: _query,
              onChanged: _changed,
              textInputAction: TextInputAction.search,
              decoration: InputDecoration(
                labelText: l10n.giftPickTransactionSearch,
                prefixIcon: const Icon(Icons.search),
              ),
            ),
          ),
          Expanded(
            child: results.when(
              skipLoadingOnReload: true,
              loading: () =>
                  LoadingStateView(label: l10n.giftPickTransactionLoading),
              error: (Object error, StackTrace _) => ErrorStateView(
                error: error,
                onRetry: () => ref
                  ..invalidate(giftLinkedTransactionIdsProvider)
                  ..invalidate(giftLinkableTransactionsProvider(q)),
              ),
              data: (List<TransactionDto> list) {
                if (list.isEmpty) {
                  return MessageStateView(
                    icon: Icons.search_off,
                    title: l10n.giftPickTransactionEmpty,
                    body: help,
                  );
                }
                return ListView.builder(
                  itemCount: list.length,
                  itemBuilder: (BuildContext context, int i) {
                    final TransactionDto t = list[i];
                    return ListTile(
                      leading: const ExcludeSemantics(
                        child: Icon(Icons.receipt_long_outlined),
                      ),
                      title: Text(giftTransactionTitle(l10n, t)),
                      subtitle: Text(
                        <String>[
                          LocalDates.display(t.localDate, locale: locale),
                          t.accountName,
                        ].join(' · '),
                      ),
                      trailing: Text(
                        formatMoneyText(t.amount, locale),
                        style: Theme.of(context).textTheme.titleSmall,
                      ),
                      onTap: () => Navigator.of(context).pop(t),
                    );
                  },
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

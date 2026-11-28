import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/amount_input.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/features/loans/domain/loans_codes.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_filter.dart';
import 'package:montra_mobile/features/transactions/presentation/transaction_picker.dart';

/// What the person is typing for one loan event (a prepayment, a rate
/// change, a moratorium or a foreclosure), for a what-if or to record it.
class EventDraft {
  /// Creates a draft of [kind].
  EventDraft(this.kind) : mode = defaultMode(kind);

  /// The default mode of [kind] (the API's defaults).
  static String? defaultMode(String kind) => switch (kind) {
    'prepayment' => 'reduce_tenure',
    'rate_change' => 'keep_emi',
    'moratorium' => 'extend_tenure',
    _ => null,
  };

  /// `prepayment`, `rate_change`, `moratorium` or `foreclosure`.
  String kind;

  /// A prepayment every month (what-if only; recorded as planned).
  bool monthly = false;

  /// Prepayment or foreclosure date.
  String? on;

  /// Prepayment amount, or the foreclosure charge.
  final TextEditingController amount = TextEditingController();

  /// A rate change's new annual rate.
  final TextEditingController rate = TextEditingController();

  /// The first installment a rate change or moratorium affects.
  final TextEditingController from = TextEditingController();

  /// A moratorium's length in months.
  final TextEditingController months = TextEditingController();

  /// The mode (`reduce_tenure`, `keep_emi` …).
  String? mode;

  /// A moratorium's interest: `capitalize` or `pay`.
  String interest = 'capitalize';

  /// The payment in the person's transactions (a link only).
  String? transactionId;

  /// How that payment is shown.
  String? transactionLabel;

  /// A note.
  final TextEditingController note = TextEditingController();

  /// Switches the kind and resets its mode.
  void setKind(String next) {
    kind = next;
    mode = defaultMode(next);
    if (next != 'prepayment') {
      monthly = false;
    }
  }

  /// Releases the controllers.
  void dispose() {
    amount.dispose();
    rate.dispose();
    from.dispose();
    months.dispose();
    note.dispose();
  }
}

/// [draft] as the API's event, or null while something required is
/// missing or invalid (the fields show why). Amounts are read as exact
/// strings in [currency].
LoanEventInput? eventInputOf(
  BuildContext context,
  WidgetRef ref,
  EventDraft draft,
  String currency,
) {
  String? amount({required bool allowZero}) => draft.amount.text.trim().isEmpty
      ? null
      : AmountInput.parseForLocale(
          draft.amount.text,
          exponent: exponentFor(currency),
          locale: numberLocaleOf(context, ref),
          allowZero: allowZero,
        ).value;
  final int? from = int.tryParse(draft.from.text.trim());
  final int? months = int.tryParse(draft.months.text.trim());
  final String? note = draft.note.text.trim().isEmpty
      ? null
      : draft.note.text.trim();
  switch (draft.kind) {
    case 'prepayment':
      final String? a = amount(allowZero: false);
      if (a == null || draft.on == null) {
        return null;
      }
      return LoanEventInput(
        kind: LoanEventInputKind.prepayment,
        onValue: draft.on,
        amount: a,
        monthly: draft.monthly ? true : null,
        mode: draft.monthly
            ? null
            : LoanEventInputMode.fromJson(draft.mode ?? 'reduce_tenure'),
        transactionId: draft.monthly ? null : draft.transactionId,
        note: note,
      );
    case 'rate_change':
      final String? r = readRate(draft.rate.text);
      if (r == null || from == null || from < 1) {
        return null;
      }
      return LoanEventInput(
        kind: LoanEventInputKind.rateChange,
        annualRate: r,
        fromInstallment: from,
        mode: LoanEventInputMode.fromJson(draft.mode ?? 'keep_emi'),
        note: note,
      );
    case 'moratorium':
      if (from == null || from < 1 || months == null || months < 1) {
        return null;
      }
      return LoanEventInput(
        kind: LoanEventInputKind.moratorium,
        fromInstallment: from,
        months: months,
        interest: LoanEventInputInterest.fromJson(draft.interest),
        mode: LoanEventInputMode.fromJson(draft.mode ?? 'extend_tenure'),
        note: note,
      );
    case 'foreclosure':
      if (draft.on == null) {
        return null;
      }
      return LoanEventInput(
        kind: LoanEventInputKind.foreclosure,
        onValue: draft.on,
        amount: amount(allowZero: true),
        transactionId: draft.transactionId,
        note: note,
      );
  }
  return null;
}

/// Whether a failed preview of [draft] should offer "change the EMI
/// instead": a rate change that keeps the EMI, answered
/// `emi_below_interest` (keeping it would never repay the loan).
bool offersChangeEmi(EventDraft draft, Object error) =>
    draft.kind == 'rate_change' &&
    draft.mode != 'change_emi' &&
    isEmiBelowInterest(error);

/// [input] as a create request with the loan's [version]; a prepayment is
/// [planned] when the person has not paid it yet (what-if Apply).
LoanEventCreate eventCreateOf(
  LoanEventInput input, {
  required int version,
  bool planned = false,
}) => LoanEventCreate(
  version: version,
  kind: LoanEventCreateKind.fromJson(input.kind.json),
  onValue: input.onValue,
  amount: input.amount,
  monthly: input.monthly,
  mode: input.mode == null
      ? null
      : LoanEventCreateMode.fromJson(input.mode!.json),
  annualRate: input.annualRate,
  fromInstallment: input.fromInstallment,
  months: input.months,
  interest: input.interest == null
      ? null
      : LoanEventCreateInterest.fromJson(input.interest!.json),
  transactionId: input.transactionId,
  note: input.note,
  planned: input.kind == LoanEventInputKind.prepayment && planned ? true : null,
);

/// The fields of an [EventDraft] for its kind. [onChanged] runs after
/// every change (the caller clears an old preview). [allowTransaction]
/// offers linking the real payment (recording only).
class EventFields extends ConsumerWidget {
  /// Creates the fields.
  const EventFields({
    required this.draft,
    required this.currency,
    required this.onChanged,
    this.allowTransaction = false,
    super.key,
  });

  /// The draft.
  final EventDraft draft;

  /// The loan's currency.
  final String currency;

  /// Called after a change.
  final VoidCallback onChanged;

  /// Offer linking the payment.
  final bool allowTransaction;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final EventDraft d = draft;
    void changed([Object? _]) => onChanged();
    Widget modes(List<String> values) => Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Text(
          l10n.loansModeLabel,
          style: Theme.of(context).textTheme.labelLarge,
        ),
        RadioGroup<String>(
          groupValue: d.mode,
          onChanged: (String? v) {
            d.mode = v;
            onChanged();
          },
          child: Column(
            children: <Widget>[
              for (final String m in values)
                RadioListTile<String>(
                  contentPadding: EdgeInsets.zero,
                  value: m,
                  title: Text(eventModeLabel(l10n, m)),
                ),
            ],
          ),
        ),
      ],
    );
    final Widget from = TextFormField(
      controller: d.from,
      keyboardType: TextInputType.number,
      inputFormatters: <TextInputFormatter>[
        FilteringTextInputFormatter.digitsOnly,
      ],
      decoration: InputDecoration(
        labelText: l10n.loansEventFromLabel,
        helperText: l10n.loansEventFromHelp,
        helperMaxLines: 3,
      ),
      validator: (String? v) {
        final int? n = int.tryParse((v ?? '').trim());
        return n == null || n < 1 ? l10n.loansInstallmentInvalid : null;
      },
      onChanged: changed,
    );
    final Widget on = DateSelectorField(
      label: d.kind == 'foreclosure'
          ? l10n.loansForeclosureOnLabel
          : d.monthly
          ? l10n.loansMonthlyFromLabel
          : l10n.loansPrepaymentOnLabel,
      value: d.on,
      emptyLabel: l10n.selectorNotChosen,
      helperText: l10n.loansEventOnHelp,
      firstDate: DateTime(1980),
      lastDate: DateTime(DateTime.now().year + 40),
      onChanged: (String? v) {
        d.on = v;
        onChanged();
      },
    );
    final Widget note = TextFormField(
      controller: d.note,
      maxLength: 500,
      decoration: InputDecoration(
        labelText: l10n.optionalLabel(l10n.loansNoteLabel),
        counterText: '',
      ),
      onChanged: changed,
    );
    final List<Widget> fields = switch (d.kind) {
      'prepayment' => <Widget>[
        AmountField(
          controller: d.amount,
          label: d.monthly
              ? l10n.loansExtraMonthlyLabel
              : l10n.loansPrepaymentAmountLabel,
          currency: currency,
          onChanged: changed,
        ),
        const SizedBox(height: Insets.md),
        on,
        if (!d.monthly) ...<Widget>[
          const SizedBox(height: Insets.md),
          modes(<String>['reduce_tenure', 'reduce_emi']),
        ] else
          Padding(
            padding: const EdgeInsets.only(top: Insets.sm),
            child: Text(l10n.loansMonthlyReducesTenure),
          ),
      ],
      'rate_change' => <Widget>[
        TextFormField(
          controller: d.rate,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          decoration: InputDecoration(
            labelText: l10n.loansNewRateLabel,
            suffixText: '%',
          ),
          validator: (String? v) =>
              readRate(v ?? '') == null ? l10n.loansRateInvalid : null,
          onChanged: changed,
        ),
        const SizedBox(height: Insets.md),
        from,
        const SizedBox(height: Insets.md),
        modes(<String>['keep_emi', 'change_emi']),
      ],
      'moratorium' => <Widget>[
        from,
        const SizedBox(height: Insets.md),
        TextFormField(
          controller: d.months,
          keyboardType: TextInputType.number,
          inputFormatters: <TextInputFormatter>[
            FilteringTextInputFormatter.digitsOnly,
          ],
          decoration: InputDecoration(labelText: l10n.loansMoratoriumMonths),
          validator: (String? v) {
            final int? n = int.tryParse((v ?? '').trim());
            return n == null || n < 1 || n > 36
                ? l10n.loansMoratoriumMonthsInvalid
                : null;
          },
          onChanged: changed,
        ),
        const SizedBox(height: Insets.md),
        Text(
          l10n.loansMoratoriumInterest,
          style: Theme.of(context).textTheme.labelLarge,
        ),
        RadioGroup<String>(
          groupValue: d.interest,
          onChanged: (String? v) {
            if (v != null) {
              d.interest = v;
              onChanged();
            }
          },
          child: Column(
            children: <Widget>[
              RadioListTile<String>(
                contentPadding: EdgeInsets.zero,
                value: 'capitalize',
                title: Text(l10n.loansMoratoriumCapitalize),
              ),
              RadioListTile<String>(
                contentPadding: EdgeInsets.zero,
                value: 'pay',
                title: Text(l10n.loansMoratoriumPay),
              ),
            ],
          ),
        ),
        modes(<String>['extend_tenure', 'keep_end_date']),
      ],
      _ => <Widget>[
        on,
        const SizedBox(height: Insets.md),
        AmountField(
          controller: d.amount,
          label: l10n.optionalLabel(l10n.loansForeclosureChargeLabel),
          helperText: l10n.loansForeclosureChargeHelp,
          currency: currency,
          isRequired: false,
          allowZero: true,
          onChanged: changed,
        ),
      ],
    };
    final bool canLink =
        allowTransaction &&
        (d.kind == 'foreclosure' || (d.kind == 'prepayment' && !d.monthly));
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        ...fields,
        if (canLink) ...<Widget>[
          const SizedBox(height: Insets.md),
          SelectorField(
            label: l10n.optionalLabel(l10n.loansEventPaymentLabel),
            value: d.transactionLabel,
            placeholder: l10n.loansEventPaymentNone,
            icon: Icons.receipt_long_outlined,
            helperText: l10n.loansEventPaymentHelp,
            onTap: () async {
              final TransactionDto? tx = await showTransactionPicker(
                context,
                filter: TransactionFilter(currency: currency),
              );
              if (tx != null) {
                d
                  ..transactionId = tx.id
                  ..transactionLabel =
                      tx.merchant?.name ?? tx.description ?? tx.localDate;
                onChanged();
              }
            },
            onClear: d.transactionId == null
                ? null
                : () {
                    d
                      ..transactionId = null
                      ..transactionLabel = null;
                    onChanged();
                  },
          ),
        ],
        const SizedBox(height: Insets.md),
        note,
      ],
    );
  }
}

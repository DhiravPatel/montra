import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/cash_count.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';

/// Envelope colours offered when adding an envelope (the web's palette).
const List<String> envelopeColors = <String>[
  '#2E7D32',
  '#1565C0',
  '#C62828',
  '#6A1B9A',
  '#EF6C00',
  '#00838F',
  '#4E342E',
  '#455A64',
];

/// The colour of an envelope (`#RRGGBB`); grey when it cannot be read.
Color envelopeColor(String hex) {
  final String digits = hex.startsWith('#') ? hex.substring(1) : hex;
  final int? value = digits.length == 6
      ? int.tryParse(digits, radix: 16)
      : null;
  return value == null ? const Color(0xFF757575) : Color(0xFF000000 | value);
}

/// The coded detail of a `DOMAIN_RULE_VIOLATION` or `CONFLICT` answer.
Detail? cashDetail(Object error, ErrorObjectCode code) {
  if (error is! ApiException || error.code != code) {
    return null;
  }
  for (final Detail d in error.details) {
    if (d.code != null && d.code!.isNotEmpty) {
      return d;
    }
  }
  return null;
}

/// The domain rule [error] broke, if any.
String? cashRuleCode(Object error) =>
    cashDetail(error, ErrorObjectCode.domainRuleViolation)?.code;

/// Whether [error] means the account is not the user's (or is gone).
bool isDrawerNotFound(Object error) =>
    error is ApiException && error.code == ErrorObjectCode.notFound;

/// Whether [error] means the account is not a cash account.
bool isNotCashAccount(Object error) =>
    cashRuleCode(error) == 'not_cash_account';

/// What an `envelope_would_go_negative` answer says: what the envelope
/// holds and what is missing (exact decimals), or null.
({String available, String shortfall})? negativeWarning(Object error) {
  final Detail? d = cashDetail(error, ErrorObjectCode.domainRuleViolation);
  if (d?.code != 'envelope_would_go_negative') {
    return null;
  }
  final String? available = d!.params?['available'];
  final String? shortfall = d.params?['shortfall'];
  return available == null || shortfall == null
      ? null
      : (available: available, shortfall: shortfall);
}

String _money(String? amount, String? currency, String locale) {
  if (amount == null || amount.isEmpty) {
    return '';
  }
  if (currency == null || currency.isEmpty) {
    return amount;
  }
  return formatMoneyText(
    Money(amount: amount, amountMinor: 0, currency: currency),
    locale,
  );
}

/// A localized message for a failed Cash Drawer request: coded rules first
/// (amounts quoted from the server, formatted in [locale]; [currency] when
/// the answer does not name one), then conflicts, then the app's generic
/// text.
String cashDrawerErrorMessage(
  AppLocalizations l10n,
  Object error, {
  required String locale,
  String? currency,
}) {
  final Detail? rule = cashDetail(error, ErrorObjectCode.domainRuleViolation);
  if (rule != null) {
    final Map<String, String> p = rule.params ?? const <String, String>{};
    final String? code = p['currency'] ?? currency;
    String m(String key) => _money(p[key], code, locale);
    final String? text = switch (rule.code) {
      'not_cash_account' => l10n.cashDrawerErrorsNotCashAccount,
      'count_not_open' => l10n.cashDrawerErrorsCountNotOpen,
      'envelope_archived' => l10n.cashDrawerErrorsEnvelopeArchived,
      'envelope_limit' => l10n.cashDrawerErrorsEnvelopeLimit,
      'atm_currency_mismatch' => l10n.cashDrawerErrorsAtmCurrencyMismatch,
      'account_inactive' => l10n.cashDrawerErrorsAccountInactive,
      'transaction_not_active' => l10n.cashDrawerErrorsTransactionNotActive,
      'envelope_sum_mismatch' => l10n.cashDrawerErrorsEnvelopeSumMismatch(
        m('total'),
        m('balance'),
      ),
      'envelope_insufficient' => l10n.cashDrawerErrorsEnvelopeInsufficient(
        m('available'),
      ),
      'envelope_would_go_negative' =>
        l10n.cashDrawerErrorsEnvelopeWouldGoNegative(
          m('available'),
          m('shortfall'),
        ),
      _ => null,
    };
    if (text != null) {
      return text;
    }
  }
  final Detail? conflict = cashDetail(error, ErrorObjectCode.conflict);
  switch (conflict?.code) {
    case 'envelope_balance_changed':
      return l10n.cashDrawerErrorsEnvelopeBalanceChanged;
    case 'envelope_name_taken':
      return l10n.cashDrawerErrorsEnvelopeNameTaken;
    case 'envelope_category_taken':
      return l10n.cashDrawerErrorsEnvelopeCategoryTaken;
  }
  if (error is ApiException) {
    if (error.code == ErrorObjectCode.versionConflict) {
      return l10n.cashDrawerErrorsChanged;
    }
    if (error.code == ErrorObjectCode.notFound) {
      return l10n.cashDrawerErrorsNotFound;
    }
  }
  return describeError(l10n, error);
}

/// Whether [error] means the data on screen is stale and was reloaded.
bool isStaleCashData(Object error) {
  if (error is! ApiException) {
    return false;
  }
  return error.code == ErrorObjectCode.versionConflict ||
      error.code == ErrorObjectCode.conflict ||
      cashRuleCode(error) == 'count_not_open';
}

/// The word for a count's status.
String countStatusLabel(AppLocalizations l10n, String status) =>
    switch (status) {
      'matched' => l10n.cashDrawerStatusMatched,
      'resolved' => l10n.cashDrawerStatusResolved,
      'left' => l10n.cashDrawerStatusLeft,
      _ => l10n.cashDrawerStatusOpen,
    };

/// What was done with a count's difference.
String countResolutionLabel(
  AppLocalizations l10n,
  CashCountDtoResolution resolution,
) => switch (resolution) {
  CashCountDtoResolution.forgottenItems => l10n.cashDrawerResolutionForgotten,
  CashCountDtoResolution.unexplained => l10n.cashDrawerResolutionUnexplained,
  CashCountDtoResolution.forgottenItemsAndUnexplained =>
    l10n.cashDrawerResolutionBoth,
  CashCountDtoResolution.left ||
  CashCountDtoResolution.unrecognized => l10n.cashDrawerResolutionLeft,
};

/// What a transaction recorded for a count is: a forgotten expense or
/// income, a forgotten ATM withdrawal (the cash side of a bank transfer) or
/// the unexplained adjustment.
String countTransactionLabel(AppLocalizations l10n, CashCountTransactionDto t) {
  if (t.role == CashCountTransactionDtoRole.unexplained ||
      t.typeValue == CashCountTransactionDtoType.adjustment) {
    return l10n.cashDrawerCountTxUnexplained;
  }
  return switch (t.typeValue) {
    CashCountTransactionDtoType.expense =>
      l10n.cashDrawerCountTxForgottenExpense,
    CashCountTransactionDtoType.income => l10n.cashDrawerCountTxForgottenIncome,
    CashCountTransactionDtoType.transfer => l10n.cashDrawerCountTxAtm,
    CashCountTransactionDtoType.adjustment => l10n.cashDrawerCountTxUnexplained,
    CashCountTransactionDtoType.unrecognized =>
      l10n.cashDrawerTransactionsTypeOther,
  };
}

/// The field errors of a resolve answer about the bank account of forgotten
/// item `i` (`items[i].bank_account_id`), by item index.
Map<int, Detail> resolveBankErrors(Object error) {
  if (error is! ApiException) {
    return const <int, Detail>{};
  }
  final RegExp field = RegExp(r'^items\[(\d+)\]\.bank_account_id$');
  return <int, Detail>{
    for (final Detail d in error.details)
      if (field.firstMatch(d.field ?? '') case final RegExpMatch m)
        int.parse(m.group(1)!): d,
  };
}

/// The tone of a count's status label.
StatusTone countStatusTone(String status) => switch (status) {
  'matched' || 'resolved' => StatusTone.positive,
  'left' => StatusTone.neutral,
  _ => StatusTone.caution,
};

/// The reminder choices, in order.
const List<CashDrawerSettingsPatchReminderFrequency> reminderChoices =
    <CashDrawerSettingsPatchReminderFrequency>[
      CashDrawerSettingsPatchReminderFrequency.off,
      CashDrawerSettingsPatchReminderFrequency.weekly,
      CashDrawerSettingsPatchReminderFrequency.biweekly,
      CashDrawerSettingsPatchReminderFrequency.monthly,
    ];

/// The words for a reminder frequency (wire value).
String reminderLabel(AppLocalizations l10n, String frequency) =>
    switch (frequency) {
      'weekly' => l10n.cashDrawerReminderWeekly,
      'biweekly' => l10n.cashDrawerReminderBiweekly,
      'monthly' => l10n.cashDrawerReminderMonthly,
      _ => l10n.cashDrawerReminderOff,
    };

/// [money] without its sign (for "₹340 less than Montra expects").
Money magnitudeOf(Money money) => Money(
  amount: money.amount.startsWith('-')
      ? money.amount.substring(1)
      : money.amount,
  amountMinor: money.amountMinor.abs(),
  currency: money.currency,
);

/// The kind of a denomination from the API.
DenominationKind denominationKindOf(CashDenominationDtoKind kind) =>
    kind == CashDenominationDtoKind.coin
    ? DenominationKind.coin
    : DenominationKind.note;

/// The message for a bank-account field error of a forgotten ATM
/// withdrawal.
String resolveBankErrorText(AppLocalizations l10n, Detail detail) =>
    switch (detail.code) {
      'atm_currency_mismatch' => l10n.cashDrawerErrorsAtmCurrencyMismatch,
      'account_inactive' => l10n.cashDrawerErrorsAccountInactive,
      _ => l10n.cashDrawerAtmBankRequired,
    };

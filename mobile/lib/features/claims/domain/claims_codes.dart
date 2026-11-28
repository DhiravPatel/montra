import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart' show Detail;
import 'package:montra_mobile/core/formatting/money_formatter.dart';

/// The detail codes only Reimbursement Claims answers (tests check each has
/// its own words in English and Hindi). They are localized app wide, so
/// `claim_linked` reads well on the transaction screens too.
const List<String> claimGlobalDetailCodes = <String>[
  'claim_linked',
  'expense_in_claim',
  'not_reimbursable',
  'payer_mismatch',
  'payer_archived',
  'payer_exists',
  'claim_not_draft',
  'claim_status_invalid',
  'claim_not_approved',
  'claim_empty',
  'claim_has_items',
  'claim_has_payments',
  'claim_nothing_to_add',
  'claim_too_many_items',
  'claim_overpaid',
  'fx_rate_required',
  'approved_above_claimed',
  'claim_not_fully_paid',
  'claim_payment_locked',
  'payment_ineligible',
  'payment_currency_mismatch',
];

/// Codes Reimbursement Claims shares with other areas (Things I Own's
/// warranty claims answer `claim_part_empty` and `claim_pack_too_large`
/// too): told in the claims words on the claims screens only.
const List<String> claimSharedDetailCodes = <String>[
  'claim_part_empty',
  'claim_pack_too_large',
];

String? _amount(AppLocalizations l10n, String? amount, String? currency) {
  if (amount == null || amount.isEmpty || currency == null) {
    return null;
  }
  try {
    return MoneyFormatter.formatAmount(
      amount,
      currency,
      locale: l10n.localeName,
    );
  } on FormatException {
    return '$amount $currency';
  }
}

/// Localized text for the coded errors only Reimbursement Claims answers;
/// null for codes of other areas (registered in `featureDetailMessage`).
String? claimGlobalDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  final String? currency = p['currency'];
  return switch (detail.code) {
    'claim_linked' when p['link'] == 'payment' => l10n.claimsErrLinkedPayment,
    'claim_linked' => l10n.claimsErrLinkedItem,
    'expense_in_claim' => l10n.claimsErrExpenseInClaim,
    'not_reimbursable' => l10n.claimsErrNotReimbursable,
    'payer_mismatch' => l10n.claimsErrPayerMismatch,
    'payer_archived' => l10n.claimsErrPayerArchived,
    'payer_exists' => l10n.claimsErrPayerExists,
    'claim_not_draft' => l10n.claimsErrNotDraft,
    'claim_status_invalid' => l10n.claimsErrStatusInvalid,
    'claim_not_approved' => l10n.claimsErrNotApproved,
    'claim_empty' => l10n.claimsErrEmpty,
    'claim_has_items' => l10n.claimsErrHasItems,
    'claim_has_payments' => l10n.claimsErrHasPayments,
    'claim_nothing_to_add' => l10n.claimsErrNothingToAdd,
    'claim_too_many_items' => l10n.claimsErrTooManyItems(p['max'] ?? '500'),
    'claim_overpaid' => switch (_amount(l10n, p['outstanding'], currency)) {
      final String amount => l10n.claimsErrOverpaidAmount(amount),
      null => l10n.claimsErrOverpaid,
    },
    'fx_rate_required' when currency != null && currency.isNotEmpty =>
      l10n.claimsErrFxRateFor(currency),
    'fx_rate_required' => l10n.claimsErrFxRate,
    'approved_above_claimed' => switch (_amount(l10n, p['max'], currency)) {
      final String amount => l10n.claimsErrApprovedAboveAmount(amount),
      null => l10n.claimsErrApprovedAbove,
    },
    'claim_not_fully_paid' => l10n.claimsErrNotFullyPaid,
    'claim_payment_locked' => l10n.claimsErrPaymentLocked,
    'payment_ineligible' => l10n.claimsErrPaymentIneligible,
    'payment_currency_mismatch' when currency != null && currency.isNotEmpty =>
      l10n.claimsErrPaymentCurrency(currency),
    'payment_currency_mismatch' => l10n.claimsErrPaymentIneligible,
    _ => null,
  };
}

/// Localized text for every coded error a claims screen can get: the
/// claims-only codes, the codes shared with other areas and the claims
/// and payer-label record limits; null for anything else.
String? claimDetailMessage(AppLocalizations l10n, Detail detail) =>
    switch (detail.code) {
      'claim_part_empty' => l10n.claimsErrPartEmpty,
      'claim_pack_too_large' => l10n.claimsErrPackTooLarge,
      'record_limit_reached' when detail.params?['resource'] == 'claims' =>
        l10n.claimsErrLimit,
      // A new payer name past the payer-label cap (archived ones count).
      'record_limit_reached'
          when detail.params?['resource'] == 'reimbursement_payers' =>
        l10n.claimsErrPayerLimit(detail.params?['limit'] ?? '200'),
      _ => claimGlobalDetailMessage(l10n, detail),
    };

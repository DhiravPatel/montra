import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';

/// Codes only the Insurance Tracker answers, localized for every screen
/// (the shared error mapper asks every feature area). Codes other features
/// answer too (`masked_only`, `contains_secret`, `invalid_phone`,
/// `transaction_already_linked`, `transaction_mismatch`,
/// `account_not_eligible`, `renewal_not_supported`,
/// `document_already_attached`) keep their shared wording there and get
/// Insurance's own words only on Insurance screens ([insuranceScreenDetail]).
String? insuranceDetailMessage(AppLocalizations l10n, Detail detail) =>
    switch (detail.code) {
      'premium_after_end' => l10n.insErrPremiumAfterEnd,
      'next_due_required' => l10n.insErrNextDueRequired,
      'policy_ended' => l10n.insErrPolicyEnded,
      'renewal_overlaps_term' => l10n.insErrRenewalOverlaps,
      'premium_already_paid' => l10n.insErrPremiumPaid,
      'not_a_due_date' => l10n.insErrNotADueDate,
      'no_premium_schedule' => l10n.insErrNoSchedule,
      'already_removed' => l10n.insErrAlreadyRemoved,
      'expense_unavailable' => l10n.insErrExpenseUnavailable,
      'claim_transaction_mismatch' => l10n.insErrClaimTxMismatch,
      'claim_transaction_linked' => l10n.insErrClaimTxLinked,
      'settled_amount_required' => l10n.insErrSettledRequired,
      'settled_amount_not_allowed' => l10n.insErrSettledNotAllowed,
      'settled_not_partial' => l10n.insErrSettledNotPartial,
      'claim_not_settled' => l10n.insErrClaimNotSettled,
      'wrong_file_purpose' => l10n.insErrWrongFilePurpose,
      'document_not_ready' => l10n.insErrDocumentNotReady,
      _ => null,
    };

/// Insurance's wording for a detail on an Insurance screen: shared codes
/// with a feature-specific meaning first, then [insuranceDetailMessage].
String? insuranceScreenDetail(AppLocalizations l10n, Detail detail) =>
    switch (detail.code) {
      'masked_only' => l10n.insErrMaskedOnly,
      'contains_secret' => l10n.insErrContainsSecret,
      'invalid_phone' => l10n.insErrInvalidPhone,
      'transaction_already_linked' => l10n.insErrTransactionLinked,
      'transaction_mismatch' => l10n.insErrTransactionMismatch,
      'account_not_eligible' => l10n.insErrAccountNotEligible,
      'renewal_not_supported' => l10n.insErrRenewalNotSupported,
      'document_already_attached' => l10n.insErrDocumentAttached,
      'too_many' => l10n.insErrTooManyNames,
      _ => insuranceDetailMessage(l10n, detail),
    };

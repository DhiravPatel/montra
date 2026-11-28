import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';

/// Codes only Investments answers, localized for every screen (the shared
/// error mapper asks every feature area). Codes other features answer too
/// (`masked_only`, `transaction_already_linked`) keep their shared wording
/// there and get Investments' own words only on Investments screens
/// ([investmentsScreenDetail]).
String? investmentsDetailMessage(AppLocalizations l10n, Detail detail) =>
    switch (detail.code) {
      'account_not_eligible' => l10n.invErrAccountNotEligible,
      'transaction_mismatch' => l10n.invErrTransactionMismatch,
      'sip_installment_recorded' => l10n.invErrSipRecorded,
      'holding_archived' => l10n.invErrArchived,
      'holding_not_archived' => l10n.invErrNotArchived,
      'holding_ended' => l10n.invErrEnded,
      'already_voided' => l10n.invErrAlreadyVoided,
      'renewal_not_supported' => l10n.invErrRenewalNotSupported,
      'no_maturity_date' => l10n.invErrNoMaturityDate,
      'deposit_terms_invalid' => l10n.invErrTermsInvalid,
      _ => null,
    };

/// Investments' wording for a detail on an Investments screen: shared codes
/// with a feature-specific meaning first, then [investmentsDetailMessage].
String? investmentsScreenDetail(AppLocalizations l10n, Detail detail) =>
    switch (detail.code) {
      'masked_only' => l10n.invErrMaskedOnly,
      'transaction_already_linked' => l10n.invErrTransactionLinked,
      _ => investmentsDetailMessage(l10n, detail),
    };

import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';

/// The categories in the order of the limits table (the contract's
/// `category` enum). Their section labels always come from the year's
/// data; Montra never names a section number itself.
const List<String> taxCategories = <String>[
  'investments_and_insurance',
  'home_loan_principal',
  'nps_additional',
  'health_insurance_self_family',
  'health_insurance_parents',
  'preventive_health_checkup',
  'education_loan_interest',
  'home_loan_interest_self_occupied',
  'savings_interest',
  'donations',
  'rent_paid',
];

/// The Tax Saver tracks Indian rupees only.
const String taxCurrency = 'INR';

/// The category for preventive health check-ups (it says who it was for).
const String taxCheckupCategory = 'preventive_health_checkup';

/// The category for donations (it says 50 % or 100 % eligibility).
const String taxDonationsCategory = 'donations';

/// The category whose transaction must be money received.
const String taxSavingsInterestCategory = 'savings_interest';

/// A category (wire value) in words; never a section number.
String taxCategoryLabel(AppLocalizations l10n, String? category) =>
    switch (category) {
      'investments_and_insurance' => l10n.taxCatInvestments,
      'home_loan_principal' => l10n.taxCatHomeLoanPrincipal,
      'nps_additional' => l10n.taxCatNpsAdditional,
      'health_insurance_self_family' => l10n.taxCatHealthSelfFamily,
      'health_insurance_parents' => l10n.taxCatHealthParents,
      'preventive_health_checkup' => l10n.taxCatPreventiveCheckup,
      'education_loan_interest' => l10n.taxCatEducationLoanInterest,
      'home_loan_interest_self_occupied' => l10n.taxCatHomeLoanInterest,
      'savings_interest' => l10n.taxCatSavingsInterest,
      'donations' => l10n.taxCatDonations,
      'rent_paid' => l10n.taxCatRentPaid,
      // The combined health limit `preventive_health_checkup` counts in.
      'health_insurance' => l10n.taxCatHealthInsurance,
      _ => l10n.taxCatUnknown,
    };

/// Decorative icon of a category (the label carries the meaning).
IconData taxCategoryIcon(String? category) => switch (category) {
  'investments_and_insurance' => Icons.savings_outlined,
  'home_loan_principal' ||
  'home_loan_interest_self_occupied' => Icons.house_outlined,
  'nps_additional' => Icons.elderly_outlined,
  'health_insurance_self_family' ||
  'health_insurance_parents' => Icons.health_and_safety_outlined,
  'preventive_health_checkup' => Icons.medical_services_outlined,
  'education_loan_interest' => Icons.school_outlined,
  'savings_interest' => Icons.account_balance_outlined,
  'donations' => Icons.volunteer_activism_outlined,
  'rent_paid' => Icons.key_outlined,
  _ => Icons.receipt_long_outlined,
};

/// "FY 2026-27" for a start year (2026), as the API writes `fy`.
String taxFyOf(int startYear) {
  final int next = (startYear + 1) % 100;
  return '$startYear-${next.toString().padLeft(2, '0')}';
}

/// The first day of a financial year (1 April of its start year).
DateTime taxYearStart(int startYear) => DateTime(startYear, 4);

/// The last day of a financial year (31 March of the next year).
DateTime taxYearEnd(int startYear) => DateTime(startYear + 1, 3, 31);

/// The disclaimer every Tax Saver screen shows, in the person's language,
/// from `disclaimer_code` and `fy`; the server's English text for a code
/// this version does not know.
String taxDisclaimer(AppLocalizations l10n, TaxLimitsInfo limits) =>
    switch (limits.disclaimerCode) {
      TaxLimitsInfoDisclaimerCode.limitsAsRecordedOldRegimeCheckProfessional =>
        l10n.taxDisclaimer(limits.fy),
      TaxLimitsInfoDisclaimerCode.unrecognized => limits.disclaimer,
    };

/// The Act the year's limits are recorded under, in the person's language
/// (from `act`); the server's `act_label` for an Act this version does not
/// know.
String taxActLabel(AppLocalizations l10n, TaxLimitsInfo limits) =>
    switch (limits.act) {
      TaxLimitsInfoAct.incomeTaxAct1961 => l10n.taxActIncomeTax1961,
      TaxLimitsInfoAct.incomeTaxAct2025 => l10n.taxActIncomeTax2025,
      TaxLimitsInfoAct.unrecognized => limits.actLabel,
    };

/// A source's kind and detail in words ("Home loan", "PPF").
String taxSourceDetailLabel(AppLocalizations l10n, TaxSourceDetail detail) =>
    switch (detail) {
      TaxSourceDetail.home => l10n.taxSourceHomeLoan,
      TaxSourceDetail.education => l10n.taxSourceEducationLoan,
      TaxSourceDetail.ppf => l10n.taxSourcePpf,
      TaxSourceDetail.elss => l10n.taxSourceElss,
      TaxSourceDetail.nps => l10n.taxSourceNps,
      TaxSourceDetail.unrecognized => l10n.taxSourceOther,
    };

/// A source's decision in words, with its tone and icon (never color
/// alone).
(String, StatusTone, IconData) taxSourceStatusLabel(
  AppLocalizations l10n,
  TaxSourceStatus status,
) => switch (status) {
  TaxSourceStatus.pending => (
    l10n.taxSourcePending,
    StatusTone.caution,
    Icons.help_outline,
  ),
  TaxSourceStatus.confirmed => (
    l10n.taxSourceConfirmed,
    StatusTone.positive,
    Icons.check_circle_outline,
  ),
  TaxSourceStatus.ignored => (
    l10n.taxSourceIgnored,
    StatusTone.neutral,
    Icons.block_outlined,
  ),
  TaxSourceStatus.unrecognized => (
    l10n.taxSourcePending,
    StatusTone.neutral,
    Icons.help_outline,
  ),
};

/// Which part of a source a line is ("Interest paid").
String taxSourcePartLabel(AppLocalizations l10n, TaxSourceLinePart part) =>
    switch (part) {
      TaxSourceLinePart.interestPaid => l10n.taxPartInterest,
      TaxSourceLinePart.principalPaid => l10n.taxPartPrincipal,
      TaxSourceLinePart.contribution => l10n.taxPartContribution,
      TaxSourceLinePart.unrecognized => l10n.taxPartOther,
    };

/// An explanation input's name in words; the server's name otherwise.
String taxExplainInputLabel(AppLocalizations l10n, String name) =>
    switch (name) {
      'entered' => l10n.taxEntered,
      'pulled' => l10n.taxPulled,
      'included' => l10n.taxIncluded,
      'limit' => l10n.taxLimit,
      'senior_variant' => l10n.taxSeniorLimitApplies,
      _ => name.replaceAll('_', ' '),
    };

/// An explanation's rounding rule in words.
String taxRoundingLabel(AppLocalizations l10n, String rounding) =>
    rounding.startsWith('none') ? l10n.taxRoundingNone : rounding;

/// Who a preventive check-up was for, in words.
String taxCheckupForLabel(AppLocalizations l10n, String? who) => switch (who) {
  'self_family' => l10n.taxCheckupSelf,
  'parents' => l10n.taxCheckupParents,
  _ => '',
};

/// How far the bar is filled: `counted ÷ limit`, never past 1 (the server
/// already caps `counted` at the limit). Null for a tracked category
/// without a limit.
double? taxBarFraction(TaxCategoryRow row) {
  final Money? limit = row.limit;
  if (limit == null || limit.amountMinor <= 0) {
    return null;
  }
  final double f = row.counted.amountMinor / limit.amountMinor;
  return f.clamp(0, 1).toDouble();
}

/// Whether a money amount is above zero.
bool taxPositive(Money? m) => m != null && m.amountMinor > 0;

/// A document kind in words.
String taxDocumentKindLabel(AppLocalizations l10n, TaxDocumentKind kind) =>
    switch (kind) {
      TaxDocumentKind.rentReceipts => l10n.taxDocRent,
      TaxDocumentKind.proofPack => l10n.taxDocPack,
      TaxDocumentKind.unrecognized => l10n.taxDocOther,
    };

/// A search hit's second line: its category and financial year, and
/// "Removed" for a removed entry.
String taxEntryHitSubtitle(AppLocalizations l10n, TaxEntryHit hit) => <String>[
  taxCategoryLabel(l10n, hit.category.json),
  l10n.taxFy(taxFyOf(hit.startYear)),
  if (hit.removed) l10n.taxRemovedBadge,
].join(' · ');

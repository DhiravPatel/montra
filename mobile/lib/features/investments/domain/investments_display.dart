import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/investments/domain/investments_codes.dart';

/// Holding types in the order the add form offers them.
const List<String> holdingTypes = <String>[
  'fd',
  'rd',
  'ppf',
  'epf',
  'nps',
  'mutual_fund',
  'stock',
  'gold',
  'real_estate',
  'other',
];

/// Flow kinds in the order the flow sheet offers them.
const List<String> flowKinds = <String>[
  'invest',
  'sip',
  'redeem',
  'payout',
  'fee',
];

/// Name of a holding type (wire value).
String holdingTypeLabel(AppLocalizations l10n, String type) => switch (type) {
  'fd' => l10n.invTypeFd,
  'rd' => l10n.invTypeRd,
  'ppf' => l10n.invTypePpf,
  'epf' => l10n.invTypeEpf,
  'nps' => l10n.invTypeNps,
  'mutual_fund' => l10n.invTypeMutualFund,
  'stock' => l10n.invTypeStock,
  'gold' => l10n.invTypeGold,
  'real_estate' => l10n.invTypeRealEstate,
  _ => l10n.invTypeOther,
};

/// Name of a gold form (wire value).
String goldFormLabel(AppLocalizations l10n, String form) => switch (form) {
  'digital' => l10n.invGoldDigital,
  'sgb' => l10n.invGoldSgb,
  _ => l10n.invGoldPhysical,
};

/// Fixed and recurring deposits: Montra computes their maturity.
bool isDepositType(String type) => type == 'fd' || type == 'rd';

/// PPF and EPF: an estimate at a stated rate can be shown.
bool isProjectableType(String type) => type == 'ppf' || type == 'epf';

/// Name of a holding status (wire value).
String holdingStatusLabel(AppLocalizations l10n, String status) =>
    switch (status) {
      'matured' => l10n.invStatusMatured,
      'closed' => l10n.invStatusClosed,
      'renewed' => l10n.invStatusRenewed,
      _ => l10n.invStatusActive,
    };

/// Name of a flow kind (wire value; `value` is XIRR's final inflow).
String flowKindLabel(AppLocalizations l10n, String kind) => switch (kind) {
  'invest' => l10n.invFlowInvest,
  'sip' => l10n.invFlowSip,
  'redeem' => l10n.invFlowRedeem,
  'payout' => l10n.invFlowPayout,
  'fee' => l10n.invFlowFee,
  _ => l10n.invXirrValueFlow,
};

/// Why XIRR has no answer ("not enough data" with the reason).
String xirrReasonLabel(AppLocalizations l10n, String? reason) =>
    switch (reason) {
      'too_few_flows' => l10n.invXirrTooFewFlows,
      'no_sign_change' => l10n.invXirrNoSignChange,
      'no_value' => l10n.invXirrNoValue,
      _ => l10n.invXirrNoSolution,
    };

/// XIRR as text: the rate, or "Not enough data".
String xirrText(AppLocalizations l10n, InvestmentXirr xirr) =>
    xirr.available && xirr.ratePercent != null
    ? l10n.invXirrRate(xirr.ratePercent!)
    : l10n.invXirrNotEnough;

/// Name of a deposit's compounding (wire value).
String compoundingLabel(AppLocalizations l10n, String compounding) =>
    switch (compounding) {
      'monthly' => l10n.invCompMonthly,
      'half_yearly' => l10n.invCompHalfYearly,
      'yearly' => l10n.invCompYearly,
      'simple' => l10n.invCompSimple,
      _ => l10n.invCompQuarterly,
    };

/// Compoundings in the order the forms offer them (quarterly by default).
const List<String> compoundings = <String>[
  'quarterly',
  'monthly',
  'half_yearly',
  'yearly',
  'simple',
];

/// A maturity schedule row's kind (wire value).
String scheduleKindLabel(AppLocalizations l10n, String kind) => switch (kind) {
  'installment' => l10n.invSchedInstallment,
  'maturity' => l10n.invSchedMaturity,
  _ => l10n.invSchedCompounding,
};

/// Detail codes saying the holding is no longer as the screen showed it.
const Set<String> _staleCodes = <String>{
  'holding_archived',
  'holding_ended',
  'holding_not_archived',
  'invalid_status_transition',
};

/// True when a write failed because the holding or the settings changed
/// elsewhere (409 VERSION_CONFLICT or a state that no longer fits): the
/// screen reloads and says so.
bool isStaleInvestmentError(Object error) =>
    error is ApiException &&
    (error.code == ErrorObjectCode.versionConflict ||
        error.details.any((Detail d) => _staleCodes.contains(d.code)));

/// Field problems of a failed write by body member (`label`, `ref_last4`,
/// `sip`, …), in the user's language.
Map<String, String> investmentsFieldErrors(
  AppLocalizations l10n,
  Object error,
) {
  final Map<String, String> out = <String, String>{};
  if (error is! ApiException) {
    return out;
  }
  for (final Detail d in error.details) {
    final String? field = ApiException.bodyFieldOf(d.field);
    if (field != null && !out.containsKey(field)) {
      out[field] = investmentsScreenDetail(l10n, d) ?? detailMessage(l10n, d);
    }
  }
  return out;
}

/// An error on an Investments screen in the user's language: Investments'
/// own wording for its codes, else the shared text. A stale version says
/// the latest one was loaded (the screens reload it).
String investmentsErrorText(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    if (error.code == ErrorObjectCode.versionConflict) {
      return l10n.versionConflictReloaded;
    }
    for (final Detail d in error.details) {
      final Map<String, String> p = d.params ?? const <String, String>{};
      if (d.code == 'record_limit_reached' &&
          const <String>{
            'holdings',
            'investment_flows',
            'investment_values',
          }.contains(p['resource'])) {
        return l10n.invErrRecordLimit(p['resource']!, p['limit'] ?? '');
      }
      final String? text = investmentsScreenDetail(l10n, d);
      if (text != null) {
        return text;
      }
    }
  }
  return describeError(l10n, error);
}

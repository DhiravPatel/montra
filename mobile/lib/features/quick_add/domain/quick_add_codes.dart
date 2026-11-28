import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';

/// Codes only Quick Add answers, in the user's language. Codes other
/// features answer too (`account_inactive`, `contains_secret`,
/// `record_limit_reached`) keep their shared wording unless a Quick Add
/// screen has better words for them ([quickAddScreenDetail]).
String? quickAddDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  return switch (detail.code) {
    'template_needs_fixing' => l10n.qaddErrNeedsFixing,
    'template_amount_required' =>
      p['field'] == 'to_amount'
          ? l10n.qaddErrToAmountRequired
          : l10n.qaddErrAmountRequired,
    'pin_limit_reached' => l10n.qaddErrPinLimit(p['limit'] ?? '8'),
    'template_type_unsupported' => l10n.qaddErrTypeUnsupported,
    'amount_currency_changed' => l10n.qaddErrAmountCurrencyChanged(
      p['currency'] ?? '',
    ),
    _ => null,
  };
}

/// Quick Add's wording for a detail on a Quick Add screen: shared codes
/// with a feature-specific meaning first, then [quickAddDetailMessage].
String? quickAddScreenDetail(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  return switch (detail.code) {
    'record_limit_reached' when p['resource'] == 'quick_add_templates' =>
      l10n.qaddErrRecordLimit(p['limit'] ?? '100'),
    'account_inactive' => l10n.qaddErrAccountInactive,
    'contains_secret' => l10n.qaddErrContainsSecret,
    _ => quickAddDetailMessage(l10n, detail),
  };
}

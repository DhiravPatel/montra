import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart' show Detail;
import 'package:montra_mobile/core/formatting/money_formatter.dart';

/// Localized text for the coded errors of Kitty — Group Pool (the
/// contract's `kitties-*` descriptions, the kitty codes of the group
/// expense endpoints and the group leave and archive guards). Returns null
/// for codes of other areas.
String? kittyDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  final String locale = l10n.localeName;
  return switch (detail.code) {
    'kitty_insufficient_funds' => switch (kittyParamMoney(
      p['available'],
      p['currency'],
      locale,
    )) {
      final String available => l10n.ktErrInsufficientAmount(available),
      null => l10n.ktErrInsufficient,
    },
    'kitty_payer_fixed' => l10n.ktErrPayerFixed,
    'kitty_member_required' => l10n.ktErrMemberRequired,
    'kitty_currency' => l10n.ktErrCurrency(p['currency'] ?? ''),
    'kitty_not_open' => l10n.ktErrNotOpen,
    'kitty_state' => l10n.ktErrState,
    'kitty_contribution_state' => l10n.ktErrContributionState,
    'kitty_handover_pending' => l10n.ktErrHandoverPending,
    'kitty_handover_state' => l10n.ktErrHandoverState,
    'kitty_settlement_state' => l10n.ktErrSettlementState,
    'kitty_in_use' => l10n.ktErrInUse,
    'kitty_contributions_pending' => l10n.ktErrContributionsPending,
    'kitty_rollover_target' => l10n.ktErrRolloverTarget,
    'kitty_rollover_holder' => l10n.ktErrRolloverHolder,
    'kitty_rollover_currency' => l10n.ktErrRolloverCurrency,
    'kitty_fx_rate_required' => l10n.ktErrFxRateRequired,
    'kitty_treat_pending' => l10n.ktErrTreatPending,
    'kitty_treat_answered' => l10n.ktErrTreatAnswered,
    'kitty_counterparty_deleted' => l10n.ktErrCounterpartyDeleted,
    'kitty_holder_deleted' => l10n.ktErrHolderDeleted,
    'kitty_move_currency' => l10n.ktErrMoveCurrency,
    'kitty_position_zero' => l10n.ktErrPositionZero,
    'kitty_holder_position' => l10n.ktErrHolderPosition,
    'kitty_count_differs' => l10n.ktErrCountDiffers,
    'kitty_no_members' => l10n.ktErrNoMembers,
    'kitty_position_open' => l10n.ktErrPositionOpen,
    'hand_over_first' => l10n.ktErrHandOverFirst,
    'kitty_active' => l10n.ktErrActive,
    _ => null,
  };
}

/// A decimal money parameter (`"1200.00"` with `currency`) formatted for
/// messages, or null when it cannot be read.
String? kittyParamMoney(String? amount, String? currency, String locale) {
  if (amount == null || currency == null || currency.isEmpty) {
    return null;
  }
  try {
    return MoneyFormatter.formatAmount(amount, currency, locale: locale);
  } on Object {
    return null;
  }
}

import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';

/// Localized explanation of one reason a pair was suggested.
String transferReasonLabel(
  AppLocalizations l10n,
  TransferPairSuggestionReasonCodesItem code,
) => switch (code) {
  TransferPairSuggestionReasonCodesItem.sameAmountAndCurrency =>
    l10n.transferReasonSameAmount,
  TransferPairSuggestionReasonCodesItem.sameDate => l10n.transferReasonSameDate,
  TransferPairSuggestionReasonCodesItem.oneDayApart =>
    l10n.transferReasonOneDayApart,
  TransferPairSuggestionReasonCodesItem.within3Days =>
    l10n.transferReasonWithin3Days,
  TransferPairSuggestionReasonCodesItem.withinAWeek =>
    l10n.transferReasonWithinAWeek,
  TransferPairSuggestionReasonCodesItem.transferWording =>
    l10n.transferReasonWording,
  TransferPairSuggestionReasonCodesItem.counterpartAccountNamed =>
    l10n.transferReasonAccountNamed,
  TransferPairSuggestionReasonCodesItem.bothImported =>
    l10n.transferReasonBothImported,
  TransferPairSuggestionReasonCodesItem.onlyCandidate =>
    l10n.transferReasonOnlyCandidate,
  TransferPairSuggestionReasonCodesItem.unrecognized => '',
};

/// The localized reasons of [s] (the server's English text for a reason
/// this app version does not know).
List<String> transferReasons(AppLocalizations l10n, TransferPairSuggestion s) =>
    <String>[
      for (int i = 0; i < s.reasonCodes.length; i++)
        if (transferReasonLabel(l10n, s.reasonCodes[i]) case final String t
            when t.isNotEmpty)
          t
        else if (i < s.reasons.length)
          s.reasons[i],
    ];

/// Whole percent of a `0–1` confidence string such as `0.880` (decimal
/// digits only; no floating point).
int confidencePercent(String confidence) {
  final List<String> parts = confidence.trim().split('.');
  final int whole = int.tryParse(parts.first) ?? 0;
  final String fraction = parts.length > 1
      ? '${parts[1]}00'.substring(0, 2)
      : '00';
  final int percent = whole * 100 + (int.tryParse(fraction) ?? 0);
  return percent.clamp(0, 100);
}

/// Localized text for an ineligibility reason (`params.reason` of
/// `transfer_pair_ineligible`); null when unknown.
String? transferIneligibleReason(AppLocalizations l10n, String? reason) =>
    switch (reason) {
      'voided' => l10n.transferIneligibleVoided,
      'not_posted' => l10n.transferIneligibleNotPosted,
      'already_transfer' => l10n.transferIneligibleAlreadyTransfer,
      'type_not_convertible' => l10n.transferIneligibleType,
      'wrong_direction' => l10n.transferIneligibleDirection,
      'group_linked' => l10n.transferIneligibleGroupLinked,
      'has_linked_refunds' => l10n.transferIneligibleHasRefunds,
      'subscription_linked' => l10n.transferIneligibleSubscription,
      'goal_linked' => l10n.transferIneligibleGoal,
      'recurring_linked' => l10n.transferIneligibleRecurring,
      'account_inactive' => l10n.transferIneligibleAccountInactive,
      'dates_too_far_apart' => l10n.transferIneligibleDatesApart,
      _ => null,
    };

/// Localized text for the coded answers of convert to transfer; null for
/// codes it does not own.
String? transferConversionDetailMessage(AppLocalizations l10n, Detail detail) =>
    switch (detail.code) {
      'transfer_pair_ineligible' =>
        transferIneligibleReason(l10n, detail.params?['reason']) ??
            l10n.transferIneligibleGeneric,
      'transfer_pair_currency_mismatch' => l10n.transferPairCurrencyMismatch,
      'transfer_pair_amount_mismatch' => l10n.transferPairAmountMismatch,
      'same_account' => l10n.transferPairSameAccount,
      'transfer_voided' => l10n.transferConversionVoided,
      'transfer_not_converted' => l10n.transferNotConverted,
      'transfer_unconverted' => l10n.transferUnconvertedError,
      _ => null,
    };

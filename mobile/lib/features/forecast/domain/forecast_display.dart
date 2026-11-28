import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/forecast/domain/forecast_codes.dart';

/// The name of a forecast source kind (wire value: `bill`, `loan_emi`, …).
String forecastSourceLabel(AppLocalizations l10n, String kind) =>
    switch (kind) {
      'bill' => l10n.forecastKindBill,
      'recurring' => l10n.forecastKindRecurring,
      'subscription' => l10n.forecastKindSubscription,
      'loan_emi' => l10n.forecastKindLoanEmi,
      'card_due' => l10n.forecastKindCardDue,
      'sip' => l10n.forecastKindSip,
      'deposit_maturity' => l10n.forecastKindDepositMaturity,
      'insurance_premium' => l10n.forecastKindInsurancePremium,
      'planned' => l10n.forecastKindPlanned,
      'what_if' => l10n.forecastKindWhatIf,
      _ => l10n.forecastKindOther,
    };

/// Why an item was left out of the totals.
String forecastReasonLabel(
  AppLocalizations l10n,
  CashForecastExcludedItemReason reason,
) => switch (reason) {
  CashForecastExcludedItemReason.amountUnknown =>
    l10n.forecastReasonAmountUnknown,
  CashForecastExcludedItemReason.noAccount => l10n.forecastReasonNoAccount,
  CashForecastExcludedItemReason.accountInactive =>
    l10n.forecastReasonAccountInactive,
  CashForecastExcludedItemReason.currencyMismatch =>
    l10n.forecastReasonCurrencyMismatch,
  CashForecastExcludedItemReason.billedToCard =>
    l10n.forecastReasonBilledToCard,
  CashForecastExcludedItemReason.switchedOff => l10n.forecastReasonSwitchedOff,
  CashForecastExcludedItemReason.unrecognized => l10n.forecastReasonOther,
};

/// The label of an estimated amount, or null for a fixed one.
String? forecastBasisLabel(AppLocalizations l10n, String basis) =>
    switch (basis) {
      'estimate_last_amount' => l10n.forecastBasisLastAmount,
      'estimate_expected' => l10n.forecastBasisExpected,
      _ => null,
    };

/// One of the forecast's notes in the user's language (null: unknown code,
/// the server's English text is shown instead).
String? forecastNoteText(
  AppLocalizations l10n,
  CashForecastNoteCodesItem code,
) => switch (code) {
  CashForecastNoteCodesItem.onlyScheduledCounted =>
    l10n.forecastNoteOnlyScheduled,
  CashForecastNoteCodesItem.currenciesSeparate =>
    l10n.forecastNoteCurrenciesSeparate,
  CashForecastNoteCodesItem.pendingIncluded => l10n.forecastNotePendingIncluded,
  CashForecastNoteCodesItem.pendingExcluded => l10n.forecastNotePendingExcluded,
  CashForecastNoteCodesItem.estimatesLabelled => l10n.forecastNoteEstimates,
  CashForecastNoteCodesItem.overdueCountsToday => l10n.forecastNoteOverdue,
  CashForecastNoteCodesItem.unrecognized => null,
};

/// A planned item's state as words.
String plannedStateLabel(AppLocalizations l10n, PlannedItemState state) =>
    switch (state) {
      PlannedItemState.upcoming => l10n.forecastStateUpcoming,
      PlannedItemState.dueToday => l10n.forecastStateDueToday,
      PlannedItemState.pastDue => l10n.forecastStatePastDue,
      PlannedItemState.done => l10n.forecastStateDone,
      PlannedItemState.unrecognized => l10n.forecastStateUpcoming,
    };

/// True when a write failed because the record changed elsewhere (409
/// VERSION_CONFLICT) or no longer fits (done / open already): the screen
/// reloads and says so.
bool isStaleForecastError(Object error) =>
    error is ApiException &&
    (error.code == ErrorObjectCode.versionConflict ||
        error.details.any(
          (Detail d) =>
              d.code == 'planned_item_done' || d.code == 'planned_item_open',
        ));

/// Field problems of a failed write by body member (`label`, `amount`,
/// `planned_on`, …), in the user's language.
Map<String, String> forecastFieldErrors(AppLocalizations l10n, Object error) {
  final Map<String, String> out = <String, String>{};
  if (error is! ApiException) {
    return out;
  }
  for (final Detail d in error.details) {
    final String? field = ApiException.bodyFieldOf(d.field);
    if (field != null && !out.containsKey(field)) {
      out[field] = forecastDetailMessage(l10n, d) ?? detailMessage(l10n, d);
    }
  }
  return out;
}

/// An error on a Forecast screen in the user's language. A stale version
/// says the latest one was loaded (the screens reload it).
String forecastErrorText(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    if (error.code == ErrorObjectCode.versionConflict) {
      return l10n.versionConflictReloaded;
    }
    for (final Detail d in error.details) {
      final String? text = forecastDetailMessage(l10n, d);
      if (text != null) {
        return text;
      }
    }
  }
  return describeError(l10n, error);
}

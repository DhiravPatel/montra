import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';

/// Codes only the Forecast answers, localized for every screen (the shared
/// error mapper asks every feature area).
String? forecastDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  String day(String? v) =>
      v == null ? '' : LocalDates.display(v, locale: l10n.localeName);
  return switch (detail.code) {
    'date_out_of_range' => l10n.forecastErrDateOutOfRange(
      day(p['min']),
      day(p['max']),
    ),
    'amount_required_for_currency' => l10n.forecastErrAmountForCurrency,
    'planned_transaction_mismatch' => switch (p['reason']) {
      'currency' => l10n.forecastErrMismatchCurrency,
      'direction' => l10n.forecastErrMismatchDirection,
      'status' => l10n.forecastErrMismatchStatus,
      _ => l10n.forecastErrMismatch,
    },
    'planned_transaction_already_linked' => l10n.forecastErrAlreadyLinked,
    'planned_item_done' => l10n.forecastErrItemDone,
    'planned_item_open' => l10n.forecastErrItemOpen,
    'liability_account_no_buffer' => l10n.forecastErrLiabilityNoBuffer,
    'one_default_account_per_currency' => l10n.forecastErrOneDefault,
    _ => null,
  };
}

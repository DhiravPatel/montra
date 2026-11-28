import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart'
    show Detail, ErrorObjectCode;
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';

/// The detail codes of the Credit Card Manager, in the order of the
/// contract's descriptions (tests check each has a message).
const List<String> cardDetailCodes = <String>[
  'card_account_not_credit_card',
  'card_account_inactive',
  'card_cycle_days_missing',
  'card_archived',
  'card_min_due_rule_incomplete',
  'card_not_statement_date',
  'card_statement_in_future',
  'card_minimum_above_amount',
  'card_due_date_invalid',
  'card_statement_exists',
  'card_statement_voided',
  'card_fee_not_spend',
  'card_fee_exists',
  'card_emi_not_purchase',
  'card_emi_exists',
  'card_emi_rate_not_allowed',
  'card_emi_tenure_too_long',
  'card_emi_first_due_invalid',
  'card_emi_loan_limit',
  'card_emi_terms_invalid',
  'masked_only',
];

/// Localized text for the coded errors of the Credit Card Manager. Returns
/// null for codes of other areas. `masked_only` is shared with other areas,
/// so it is told in a card's words only by [cardsDetailText] (the card
/// screens); everywhere else the shared wording applies.
String? cardDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  return switch (detail.code) {
    'card_account_not_credit_card' => l10n.cardsErrNotCreditCard,
    'card_account_inactive' => l10n.cardsErrAccountInactive,
    'card_cycle_days_missing' => l10n.cardsErrCycleDaysMissing,
    'card_archived' => l10n.cardsErrArchived,
    'card_min_due_rule_incomplete' => l10n.cardsErrMinDueRuleIncomplete,
    'card_not_statement_date' => l10n.cardsErrNotStatementDate,
    'card_statement_in_future' => l10n.cardsErrStatementInFuture,
    'card_minimum_above_amount' => l10n.cardsErrMinimumAboveAmount,
    'card_due_date_invalid' => l10n.cardsErrDueDateInvalid,
    'card_statement_exists' => l10n.cardsErrStatementExists,
    'card_statement_voided' => l10n.cardsErrStatementVoided,
    'card_fee_not_spend' => l10n.cardsErrFeeNotSpend,
    'card_fee_exists' => l10n.cardsErrFeeExists,
    'card_emi_not_purchase' => l10n.cardsErrEmiNotPurchase,
    'card_emi_exists' => l10n.cardsErrEmiExists,
    'card_emi_rate_not_allowed' => l10n.cardsErrEmiRateNotAllowed,
    'card_emi_tenure_too_long' => l10n.cardsErrEmiTenureTooLong(
      p['max'] ?? '120',
    ),
    'card_emi_first_due_invalid' => switch (p['purchase_on']) {
      final String d when d.isNotEmpty => l10n.cardsErrEmiFirstDueInvalidOn(
        LocalDates.display(d, locale: l10n.localeName),
      ),
      _ => l10n.cardsErrEmiFirstDueInvalid,
    },
    'card_emi_loan_limit' => l10n.cardsErrEmiLoanLimit(p['limit'] ?? '50'),
    'card_emi_terms_invalid' => l10n.cardsErrEmiTermsInvalid,
    _ => null,
  };
}

/// [detail] in a card's words: the card codes, plus the shared codes told
/// for cards (the last 4 digits only, the 30-card limit); other codes as
/// everywhere else, so the Loans rule codes a card EMI passes through
/// (`balance_too_large`, …) get Loans' own text via [detailMessage].
String cardsDetailText(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  return switch (detail.code) {
    'masked_only' => l10n.cardsErrMaskedOnly,
    'record_limit_reached' => l10n.cardsErrLimit(p['limit'] ?? '30'),
    _ => cardDetailMessage(l10n, detail) ?? detailMessage(l10n, detail),
  };
}

/// Whether [error] is a stale-version answer (the screen reloads and tells
/// the person).
bool isCardVersionConflict(Object error) =>
    error is ApiException && error.code == ErrorObjectCode.versionConflict;

/// Whether [error] says the card (or something on it) is not there or not
/// the person's own.
bool isCardNotFound(Object? error) =>
    error is ApiException && error.code == ErrorObjectCode.notFound;

/// One message for a failed card action: the first coded detail in a
/// card's words, otherwise the shared error text.
String cardsError(AppLocalizations l10n, Object error) {
  if (error is ApiException && !error.isThrottled) {
    if (error.code == ErrorObjectCode.versionConflict) {
      return l10n.versionConflictReloaded;
    }
    final Detail? coded = error.details
        .where((Detail d) => (d.code ?? '').isNotEmpty)
        .firstOrNull;
    if (coded != null) {
      return cardsDetailText(l10n, coded);
    }
  }
  return describeError(l10n, error);
}

/// [error] mapped onto a form with [fieldMap] (JSON member -> field id),
/// every coded detail in a card's words. Details that match no field are
/// kept in the form-level message, so nothing is silently dropped.
ServerFormErrors cardsFormErrors(
  AppLocalizations l10n,
  Object error, {
  required Map<String, String> fieldMap,
}) {
  if (error is! ApiException || error.isThrottled) {
    return ServerFormErrors.from(l10n, error, fieldMap: fieldMap);
  }
  if (error.code == ErrorObjectCode.versionConflict) {
    return ServerFormErrors(general: l10n.versionConflictReloaded);
  }
  final Map<String, String> fields = <String, String>{};
  final List<String> unmapped = <String>[];
  for (final Detail d in error.details) {
    final String? member = ApiException.bodyFieldOf(d.field);
    final String? field = member == null ? null : fieldMap[member];
    final String message = cardsDetailText(l10n, d);
    if (field != null) {
      fields.putIfAbsent(field, () => message);
    } else if (message.isNotEmpty) {
      unmapped.add(message);
    }
  }
  final ServerFormErrors shared = ServerFormErrors.from(
    l10n,
    error,
    fieldMap: fieldMap,
  );
  return ServerFormErrors(
    fields: Map<String, String>.unmodifiable(fields),
    general: unmapped.isNotEmpty
        ? unmapped.join('\n')
        : fields.isEmpty
        ? describeError(l10n, error)
        : null,
    requestId: shared.requestId,
  );
}

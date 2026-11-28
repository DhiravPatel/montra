import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart'
    show Detail, ErrorObjectCode;
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';

/// The detail codes of the Loans area, in the order of the contract's
/// descriptions (tests check each has a message).
const List<String> loanDetailCodes = <String>[
  'emi_below_interest',
  'tenure_limit_exceeded',
  'prepayment_exceeds_balance',
  'event_after_loan_end',
  'before_first_installment',
  'moratorium_past_end',
  'events_overlap',
  'balance_too_large',
  'lender_row_invalid',
  'event_not_supported',
  'loan_closed',
  'loan_archived',
  'account_not_liability',
  'currency_mismatch',
  'linked_installments_removed',
  'installment_not_payable',
  'link_exceeds_transaction',
  'transaction_not_eligible',
  'event_not_planned',
  'event_already_voided',
  'installment_already_covered',
  'installment_link_exists',
  'record_limit_reached',
  'masked_only',
  'contains_secret',
];

/// Localized text for the coded errors of Loans & EMI Planner. Returns null
/// for codes of other areas. Codes shared with other areas
/// (`currency_mismatch`, `record_limit_reached`, `masked_only`,
/// `contains_secret`) are told in a loan's words only by [loansDetailText]
/// (the Loans screens); everywhere else the shared wording applies.
String? loanDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  final String? n = p['installment'];
  return switch (detail.code) {
    'emi_below_interest' => l10n.loansErrEmiBelowInterest,
    'tenure_limit_exceeded' => l10n.loansErrTenureLimit,
    'prepayment_exceeds_balance' => l10n.loansErrPrepaymentExceedsBalance,
    'event_after_loan_end' when n != null => l10n.loansErrEventAfterEndAt(n),
    'event_after_loan_end' => l10n.loansErrEventAfterEnd,
    'before_first_installment' => l10n.loansErrBeforeFirst,
    'moratorium_past_end' => l10n.loansErrMoratoriumPastEnd,
    'events_overlap' => l10n.loansErrEventsOverlap,
    'balance_too_large' => l10n.loansErrBalanceTooLarge,
    'lender_row_invalid' when n != null => l10n.loansErrLenderRowAt(n),
    'lender_row_invalid' => l10n.loansErrLenderRow,
    'event_not_supported' => l10n.loansErrEventNotSupported,
    'loan_closed' => l10n.loansErrClosed,
    'loan_archived' => l10n.loansErrArchived,
    'account_not_liability' => l10n.loansErrAccountNotLiability,
    'linked_installments_removed' => l10n.loansErrLinkedInstallmentsRemoved,
    'installment_not_payable' when n != null =>
      l10n.loansErrInstallmentNotPayableAt(n),
    'installment_not_payable' => l10n.loansErrInstallmentNotPayable,
    'link_exceeds_transaction' => l10n.loansErrLinkExceedsTransaction,
    'transaction_not_eligible' => switch (p['reason']) {
      'currency' => l10n.loansErrTransactionCurrency,
      'adjustment' => l10n.loansErrTransactionAdjustment,
      _ => l10n.loansErrTransactionNotPosted,
    },
    'event_not_planned' => l10n.loansErrEventNotPlanned,
    'event_already_voided' => l10n.loansErrEventAlreadyVoided,
    'installment_already_covered' when n != null =>
      l10n.loansErrInstallmentCoveredAt(n),
    'installment_already_covered' => l10n.loansErrInstallmentCovered,
    'installment_link_exists' => l10n.loansErrLinkExists,
    _ => null,
  };
}

/// [detail] in a loan's words: the Loans codes, plus the shared codes
/// told for loans (account currency, the 50-loan limit, the 4-character
/// reference and refused secrets); other codes as everywhere else.
String loansDetailText(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  return switch (detail.code) {
    'currency_mismatch' => switch (p['account_currency']) {
      final String c when c.isNotEmpty => l10n.loansErrCurrencyMismatchIs(c),
      _ => l10n.loansErrCurrencyMismatch,
    },
    'record_limit_reached' => l10n.loansErrLimit(p['limit'] ?? '50'),
    'masked_only' => l10n.loansErrMaskedOnly,
    'contains_secret' => l10n.loansErrContainsSecret,
    _ => loanDetailMessage(l10n, detail) ?? detailMessage(l10n, detail),
  };
}

/// Whether [error] is a stale-version answer (the screen reloads and tells
/// the person).
bool isVersionConflict(Object error) =>
    error is ApiException && error.code == ErrorObjectCode.versionConflict;

/// Whether [error] is the API's 404: the loan does not exist, or is
/// someone else's (never told apart).
bool isLoanNotFound(Object error) =>
    error is ApiException && error.code == ErrorObjectCode.notFound;

/// Whether [error] says keeping the EMI would never repay the loan (the
/// screen offers "change the EMI" instead).
bool isEmiBelowInterest(Object error) =>
    error is ApiException &&
    error.details.any((Detail d) => d.code == 'emi_below_interest');

/// One message for a failed Loans action: the first coded detail in a
/// loan's words, otherwise the shared error text.
String loansError(AppLocalizations l10n, Object error) {
  if (error is ApiException && !error.isThrottled) {
    if (error.code == ErrorObjectCode.versionConflict) {
      return l10n.versionConflictReloaded;
    }
    final Detail? coded = error.details
        .where((Detail d) => (d.code ?? '').isNotEmpty)
        .firstOrNull;
    if (coded != null) {
      return loansDetailText(l10n, coded);
    }
  }
  return describeError(l10n, error);
}

/// [error] mapped onto a form with [fieldMap] (JSON member -> field id),
/// every coded detail in a loan's words. Details that match no field are
/// kept in the form-level message, so nothing is silently dropped.
ServerFormErrors loansFormErrors(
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
    final String message = loansDetailText(l10n, d);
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

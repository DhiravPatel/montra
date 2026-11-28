import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart'
    show Detail, ErrorObjectCode;
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';

/// The detail codes of the Tax Saver area (tests check each has a message
/// in English and Hindi).
const List<String> taxDetailCodes = <String>[
  'tax_year_locked',
  'tax_year_not_locked',
  'unlock_not_confirmed',
  'tax_year_not_supported',
  'date_outside_year',
  'entry_removed',
  'transaction_not_usable',
  'transaction_already_used',
  'currency_not_inr',
  'amount_exceeds_transaction',
  'proof_not_ready',
  'proof_already_attached',
  'record_limit_reached',
  'tax_year_empty',
  'tax_pack_no_proofs',
  'tax_pack_too_large',
  'tax_amount_too_large',
  'masked_only',
  'contains_secret',
];

/// Localized text for the coded errors only the Tax Saver answers. Returns
/// null for codes of other areas. Codes shared with other areas
/// (`currency_not_inr`, `record_limit_reached`, `masked_only`,
/// `contains_secret`) are told in the Tax Saver's words only by
/// [taxDetailText] (the Tax Saver screens).
String? taxSaverDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  final String? from = p['from'];
  final String? to = p['to'];
  final String? max = p['max'];
  return switch (detail.code) {
    'tax_year_locked' => l10n.taxErrYearLocked,
    'tax_year_not_locked' => l10n.taxErrYearNotLocked,
    'unlock_not_confirmed' => l10n.taxErrUnlockNotConfirmed,
    'tax_year_not_supported' => l10n.taxErrYearNotSupported,
    'date_outside_year' when from != null && to != null =>
      l10n.taxErrDateOutsideYearRange(from, to),
    'date_outside_year' => l10n.taxErrDateOutsideYear,
    'entry_removed' => l10n.taxErrEntryRemoved,
    'transaction_not_usable' => switch (p['reason']) {
      'direction' => l10n.taxErrTransactionDirection,
      _ => l10n.taxErrTransactionStatus,
    },
    'transaction_already_used' => l10n.taxErrTransactionUsed,
    'amount_exceeds_transaction' when max != null =>
      l10n.taxErrAmountExceedsTransactionMax(max),
    'amount_exceeds_transaction' => l10n.taxErrAmountExceedsTransaction,
    'proof_not_ready' => l10n.taxErrProofNotReady,
    'proof_already_attached' => l10n.taxErrProofAttached,
    'tax_year_empty' => l10n.taxErrYearEmpty,
    'tax_pack_no_proofs' => l10n.taxErrPackNoProofs,
    'tax_pack_too_large' => l10n.taxErrPackTooLarge,
    'tax_amount_too_large' => l10n.taxErrAmountTooLarge,
    _ => null,
  };
}

/// [detail] in the Tax Saver's words: its own codes, plus the shared codes
/// told for it (rupees only, the entry and proof limits, the 4-character
/// reference and refused identifiers); other codes as everywhere else.
String taxDetailText(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  return switch (detail.code) {
    'currency_not_inr' => l10n.taxErrCurrencyNotInr,
    'record_limit_reached' when p['resource'] == 'tax_saver_proofs' =>
      l10n.taxErrProofLimit(p['limit'] ?? '10'),
    'record_limit_reached' => l10n.taxErrEntryLimit(p['limit'] ?? '2000'),
    'masked_only' => l10n.taxErrMaskedOnly,
    'contains_secret' => l10n.taxErrContainsSecret,
    _ => taxSaverDetailMessage(l10n, detail) ?? detailMessage(l10n, detail),
  };
}

/// Whether [error] is a stale-version answer (the screen reloads and tells
/// the person).
bool isTaxVersionConflict(Object error) =>
    error is ApiException && error.code == ErrorObjectCode.versionConflict;

/// The first coded detail's code of a Tax Saver answer, or null.
String? taxErrorCodeOf(Object error) => error is ApiException
    ? error.details
          .map((Detail d) => d.code)
          .where((String? c) => c != null && c.isNotEmpty)
          .firstOrNull
    : null;

/// Codes that mean the year or entry changed elsewhere (locked, unlocked,
/// removed, or the proof attached by another device).
const Set<String> _staleCodes = <String>{
  'tax_year_locked',
  'tax_year_not_locked',
  'entry_removed',
  'proof_already_attached',
};

/// Whether [error] means what the screen shows is out of date: a stale
/// version, or a year or entry that changed elsewhere. The screen reloads
/// and tells the person.
bool isTaxStale(Object error) =>
    isTaxVersionConflict(error) || _staleCodes.contains(taxErrorCodeOf(error));

/// One message for a failed Tax Saver action: the first coded detail in
/// the Tax Saver's words, otherwise the shared error text. An expired
/// document (410) says to create it again.
String taxError(AppLocalizations l10n, Object error) {
  if (error is ApiException && !error.isThrottled) {
    if (error.code == ErrorObjectCode.versionConflict) {
      return l10n.versionConflictReloaded;
    }
    if (error.code == ErrorObjectCode.gone) {
      return l10n.taxErrDocExpired;
    }
    final Detail? coded = error.details
        .where((Detail d) => (d.code ?? '').isNotEmpty)
        .firstOrNull;
    if (coded != null) {
      return taxDetailText(l10n, coded);
    }
  }
  return describeError(l10n, error);
}

/// [error] mapped onto a form with [fieldMap] (JSON member -> field id),
/// every coded detail in the Tax Saver's words. Details that match no field
/// are kept in the form-level message, so nothing is silently dropped.
ServerFormErrors taxFormErrors(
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
    final String message = taxDetailText(l10n, d);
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

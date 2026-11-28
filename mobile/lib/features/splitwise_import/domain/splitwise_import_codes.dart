import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart' show Detail;

/// Localized text for the coded answers of Import from Splitwise (the
/// contract's `group-splitwise-imports-*` descriptions); null for codes of
/// other areas. `group_archived`, `file_scan_pending`, `file_infected` and
/// `daily_cap` are shared and localized elsewhere.
String? splitwiseDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  return switch (detail.code) {
    'splitwise_file_invalid' => splitwiseFileProblem(l10n, p),
    'splitwise_members_unmapped' => l10n.swiErrMembersUnmapped(
      p['names'] ?? '',
    ),
    'splitwise_rate_required' => l10n.swiErrRateRequired(
      (p['currencies'] ?? '').split(',').join(', '),
    ),
    'splitwise_totals_mismatch' => l10n.swiErrTotalsMismatch,
    'splitwise_nothing_to_import' => l10n.swiErrNothingToImport,
    'splitwise_file_already_imported' => l10n.swiErrFileAlreadyImported,
    'splitwise_rows_already_imported' => l10n.swiErrRowsAlreadyImported,
    'splitwise_import_not_draft' => l10n.swiErrNotDraft,
    'splitwise_import_changed' => l10n.swiUndoBlocked(
      splitwiseUndoBlockedReason(l10n, p['reason']),
    ),
    'splitwise_import_not_imported' => l10n.swiErrNotImported,
    // Field answers to a change (`VALIDATION_ERROR` detail codes).
    'splitwise_name_unknown' => l10n.swiErrNameUnknown(p['name'] ?? ''),
    'splitwise_member_not_active' => l10n.swiErrMemberNotActive(
      p['name'] ?? '',
    ),
    'splitwise_member_twice' => l10n.swiErrMemberTwice(
      p['name'] ?? '',
      p['other'] ?? '',
    ),
    'splitwise_rate_currency' => l10n.swiErrRateCurrency(p['currency'] ?? ''),
    'splitwise_rate_invalid' => l10n.swiErrRateInvalidFor(p['currency'] ?? ''),
    _ => null,
  };
}

/// Why an uploaded file can't be read as a Splitwise export
/// (`splitwise_file_invalid`'s `reason` and the values it refers to).
String splitwiseFileProblem(
  AppLocalizations l10n,
  Map<String, String> p,
) => switch (p['reason']) {
  'empty' => l10n.swiErrFileEmpty,
  'malformed' => l10n.swiErrFileMalformed,
  'not_splitwise' => l10n.swiErrNotSplitwise,
  'too_large' => l10n.swiErrTooLarge,
  'too_many_rows' when p['max'] != null => l10n.swiErrTooManyRows(p['max']!),
  'too_many_columns' when p['max'] != null => l10n.swiErrTooManyColumns(
    p['max']!,
  ),
  'cell_too_long' when p['line'] != null => l10n.swiErrCellTooLong(p['line']!),
  'duplicate_member' when p['name'] != null => l10n.swiErrDuplicateMember(
    p['name']!,
  ),
  'no_total_row' => l10n.swiErrNoTotalRow,
  _ => l10n.swiErrFileInvalid,
};

/// Why undo is no longer available (`undo_blocked`, or the `reason` of
/// `splitwise_import_changed`), as the end of a sentence.
String splitwiseUndoBlockedReason(AppLocalizations l10n, String? reason) =>
    switch (reason) {
      'expense_changed' => l10n.swiUndoBlockedExpenseChanged,
      'settlement_changed' => l10n.swiUndoBlockedSettlementChanged,
      'commented' => l10n.swiUndoBlockedCommented,
      'disputed' => l10n.swiUndoBlockedDisputed,
      'personal_record' => l10n.swiUndoBlockedPersonalRecord,
      _ => l10n.swiUndoBlockedOther,
    };

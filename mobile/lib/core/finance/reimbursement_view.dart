import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart' show Money;

/// What a spending figure says about Reimbursement Claims (the
/// `reimbursement_view` of a report and its totals' `claims_reimbursed`).
///
/// `net`: what employers paid back through claims is out of spending, with
/// the amount when the server sent one above zero. `gross`: it stays in.
/// A missing (older server) or unknown view says nothing, so a figure is
/// never called "net" unless the server said so. [format] writes an
/// amount (the caller's money formatting).
String? reimbursementViewNote(
  AppLocalizations l10n, {
  required String? view,
  required Money? reimbursed,
  required String Function(Money money) format,
}) => switch (view) {
  'net' when reimbursed != null && reimbursed.amountMinor > 0 =>
    l10n.claimsViewNetAmount(format(reimbursed)),
  'net' => l10n.claimsViewNet,
  'gross' => l10n.claimsViewGross,
  _ => null,
};

/// The "Owed by employers" receivable of net worth, or null when the
/// server did not send it (older servers) or nothing is owed: a missing
/// value is never shown as zero owed.
Money? owedByEmployersShown(Money? owed) =>
    owed != null && owed.amountMinor != 0 ? owed : null;

import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart'
    show Detail, Money;
import 'package:montra_mobile/core/formatting/money_formatter.dart';

/// Localized text for the coded errors of Lend & Borrow (the contract's
/// `lend-borrow-*` descriptions and the group "Move to Lend & Borrow"
/// codes). Returns null for codes of other areas.
String? lendBorrowDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  final String locale = l10n.localeName;
  return switch (detail.code) {
    'repayment_exceeds_remaining' => switch (_money(
      p['remaining_minor'],
      p['currency'],
      locale,
    )) {
      final String remaining => l10n.lbErrRepaymentExceedsRemainingAmount(
        remaining,
      ),
      null => l10n.lbErrRepaymentExceedsRemaining,
    },
    'date_before_given' => l10n.lbErrDateBeforeGiven,
    'terms_need_acceptance' => l10n.lbErrTermsNeedAcceptance,
    'change_below_repaid' => l10n.lbErrChangeBelowRepaid,
    'iou_read_only' => l10n.lbErrReadOnly,
    'reminders_muted' => l10n.lbErrRemindersMuted,
    'reminder_too_soon' => l10n.lbErrReminderTooSoon,
    'iou_not_shared' => l10n.lbErrNotShared,
    'edit_pending_directly' => l10n.lbErrEditPendingDirectly,
    'no_balance_to_move' => l10n.lbErrNoBalanceToMove,
    'amount_exceeds_group_balance' => switch (_money(
      p['max_minor'],
      p['currency'],
      locale,
    )) {
      final String max => l10n.lbErrAmountExceedsGroupBalanceMax(max),
      null => l10n.lbErrAmountExceedsGroupBalance,
    },
    'settlement_converted_to_iou' => l10n.lbErrSettlementConverted,
    'iou_not_open' => l10n.lbErrNotOpen,
    'iou_not_pending' => l10n.lbErrNotPending,
    'iou_not_draft' => l10n.lbErrNotDraft,
    'iou_not_confirmed' => l10n.lbErrNotConfirmed,
    'proposal_pending' => l10n.lbErrProposalPending,
    'proposal_not_pending' => l10n.lbErrProposalAnswered,
    'account_already_linked' => l10n.lbErrAccountAlreadyLinked,
    'conversion_pending' => l10n.lbErrConversionPending,
    'group_balance_changed' => l10n.lbErrGroupBalanceChanged,
    'item_loan_closed' => l10n.lbErrItemClosed,
    'item_loan_acknowledged' => l10n.lbErrItemAnswered,
    'nothing_remaining' => l10n.lbErrNothingRemaining,
    'repayment_not_reported' => l10n.lbErrRepaymentAnswered,
    'repayment_not_confirmed' => l10n.lbErrRepaymentNotConfirmed,
    'repayment_rejected' => l10n.lbErrRepaymentRejected,
    'lending_link_ineligible' => l10n.lbErrLinkIneligible(
      _linkReason(l10n, p['reason'], p['direction']),
    ),
    'lending_link_amount_mismatch' => switch (p['amount']) {
      final String amount when amount.isNotEmpty =>
        l10n.lbErrLinkAmountMismatchAmount(amount),
      _ => l10n.lbErrLinkAmountMismatch,
    },
    'transaction_already_linked' => l10n.lbErrTransactionAlreadyLinked,
    'no_declined_transfer' => l10n.lbErrNoDeclinedTransfer,
    'iou_not_declined' => l10n.lbErrNotDeclined,
    'item_loan_not_shared' => l10n.lbErrItemNotShared,
    _ => null,
  };
}

/// Why an existing transaction cannot stand for the user's side of a loan
/// (`lending_link_ineligible`'s `reason`).
String _linkReason(AppLocalizations l10n, String? reason, String? direction) =>
    switch (reason) {
      'type_not_convertible' || 'wrong_direction' =>
        direction == 'outflow'
            ? l10n.lbLinkReasonNeedExpense
            : l10n.lbLinkReasonNeedIncome,
      'voided' => l10n.lbLinkReasonVoided,
      'not_posted' => l10n.lbLinkReasonNotPosted,
      'already_transfer' => l10n.lbLinkReasonTransfer,
      'group_linked' => l10n.lbLinkReasonGroup,
      'has_linked_refunds' => l10n.lbLinkReasonRefunds,
      'subscription_linked' => l10n.lbLinkReasonSubscription,
      'goal_linked' => l10n.lbLinkReasonGoal,
      'recurring_linked' => l10n.lbLinkReasonRecurring,
      'account_inactive' => l10n.lbLinkReasonAccountInactive,
      'linked_elsewhere' => l10n.lbLinkReasonLinkedElsewhere,
      _ => l10n.lbLinkReasonOther,
    };

/// A money parameter (`*_minor` plus `currency`) for messages, or null.
String? _money(String? minor, String? currency, String locale) {
  final int? units = minor == null ? null : int.tryParse(minor);
  if (units == null || currency == null || currency.isEmpty) {
    return null;
  }
  try {
    final Money money = Money(
      amount: MoneyFormatter.decimalFromMinorUnits(units, currency),
      amountMinor: units,
      currency: currency,
    );
    return MoneyFormatter.format(money, locale: locale);
  } on Object {
    return null;
  }
}

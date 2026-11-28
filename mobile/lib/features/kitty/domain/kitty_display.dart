import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';

/// Close rules in the order the pickers show them.
const List<String> kittyCloseRules = <String>[
  'return_by_usage',
  'return_equally',
  'return_by_contribution',
  'roll_over',
  'donate',
];

/// Contribution methods (labels only: Montra never moves money).
const List<String> kittyMethods = <String>[
  'cash',
  'upi',
  'bank_transfer',
  'other',
];

/// A kitty person's name as the user sees it ("Deleted member" once their
/// account is gone).
String kittyPersonName(AppLocalizations l10n, KittyPersonRef? person) {
  if (person == null) {
    return l10n.ktSomeone;
  }
  return (person.deleted ?? false) ? l10n.ktDeletedMember : person.name;
}

/// Text, tone and icon of a kitty state (wire value).
(String, StatusTone, IconData) kittyStateLabel(
  AppLocalizations l10n,
  String state,
) => switch (state) {
  'draft' => (l10n.ktStateDraft, StatusTone.neutral, Icons.edit_note),
  'collecting' => (
    l10n.ktStateCollecting,
    StatusTone.caution,
    Icons.savings_outlined,
  ),
  'active' => (l10n.ktStateActive, StatusTone.positive, Icons.play_circle),
  'closing' => (l10n.ktStateClosing, StatusTone.caution, Icons.hourglass_top),
  'closed' => (l10n.ktStateClosed, StatusTone.neutral, Icons.check_circle),
  'cancelled' => (l10n.ktStateCancelled, StatusTone.neutral, Icons.block),
  _ => (l10n.ktStateOther, StatusTone.neutral, Icons.help_outline),
};

/// Whether a kitty in [state] still takes contributions and expenses.
bool kittyIsOpen(String state) => state == 'collecting' || state == 'active';

/// The name of a close rule.
String closeRuleLabel(AppLocalizations l10n, String rule) => switch (rule) {
  'return_by_usage' => l10n.ktRuleByUsage,
  'return_equally' => l10n.ktRuleEqually,
  'return_by_contribution' => l10n.ktRuleByContribution,
  'roll_over' => l10n.ktRuleRollOver,
  'donate' => l10n.ktRuleDonate,
  _ => rule.replaceAll('_', ' '),
};

/// One line on what a close rule does.
String closeRuleHelp(AppLocalizations l10n, String rule) => switch (rule) {
  'return_by_usage' => l10n.ktRuleByUsageHelp,
  'return_equally' => l10n.ktRuleEquallyHelp,
  'return_by_contribution' => l10n.ktRuleByContributionHelp,
  'roll_over' => l10n.ktRuleRollOverHelp,
  'donate' => l10n.ktRuleDonateHelp,
  _ => '',
};

/// The name of a pledge method.
String pledgeMethodLabel(AppLocalizations l10n, String method) =>
    switch (method) {
      'custom' => l10n.ktPledgeCustom,
      'shares' => l10n.ktPledgeShares,
      _ => l10n.ktPledgeEqual,
    };

/// The name of a payment method (a label only).
String kittyMethodLabel(AppLocalizations l10n, String method) =>
    switch (method) {
      'cash' => l10n.ktMethodCash,
      'upi' => l10n.ktMethodUpi,
      'bank_transfer' => l10n.ktMethodBank,
      _ => l10n.ktMethodOther,
    };

/// How unexplained differences are shared.
String treatmentLabel(AppLocalizations l10n, String treatment) =>
    treatment == 'split_equally'
    ? l10n.ktTreatmentSplit
    : l10n.ktTreatmentHolder;

/// How top-ups are split.
String topUpBasisLabel(AppLocalizations l10n, String basis) =>
    basis == 'spend_so_far' ? l10n.ktBasisSpend : l10n.ktBasisPledge;

/// Text, tone and icon of a contribution status.
(String, StatusTone, IconData) contributionStatusLabel(
  AppLocalizations l10n,
  String status,
) => switch (status) {
  'reported' => (
    l10n.ktContribReported,
    StatusTone.caution,
    Icons.hourglass_top,
  ),
  'confirmed' => (
    l10n.ktContribConfirmed,
    StatusTone.positive,
    Icons.check_circle,
  ),
  'disputed' => (
    l10n.ktContribDisputed,
    StatusTone.caution,
    Icons.report_outlined,
  ),
  'voided' => (l10n.ktContribVoided, StatusTone.neutral, Icons.block),
  _ => (l10n.ktStateOther, StatusTone.neutral, Icons.help_outline),
};

/// Text, tone and icon of a kitty settlement status.
(String, StatusTone, IconData) settlementStatusLabel(
  AppLocalizations l10n,
  String status,
) => switch (status) {
  'proposed' => (
    l10n.ktSettleProposed,
    StatusTone.caution,
    Icons.schedule_outlined,
  ),
  'user_reported_paid' => (
    l10n.ktSettleReported,
    StatusTone.caution,
    Icons.hourglass_top,
  ),
  'confirmed' => (
    l10n.ktSettleConfirmed,
    StatusTone.positive,
    Icons.check_circle,
  ),
  'disputed' => (
    l10n.ktSettleDisputed,
    StatusTone.caution,
    Icons.report_outlined,
  ),
  'waived' => (
    l10n.ktSettleWaived,
    StatusTone.neutral,
    Icons.volunteer_activism_outlined,
  ),
  'moved_to_group' => (
    l10n.ktSettleMoved,
    StatusTone.neutral,
    Icons.groups_outlined,
  ),
  'cancelled' => (l10n.ktSettleCancelled, StatusTone.neutral, Icons.block),
  _ => (l10n.ktStateOther, StatusTone.neutral, Icons.help_outline),
};

/// What a cash count found.
String countOutcomeLabel(AppLocalizations l10n, String outcome) =>
    switch (outcome) {
      'matches' => l10n.ktCountMatches,
      'missed_expense' => l10n.ktCountMissedExpense,
      'missed_contribution' => l10n.ktCountMissedContribution,
      _ => l10n.ktCountUnexplained,
    };

/// A history entry as a sentence naming the people it involves.
String kittyEventText(AppLocalizations l10n, KittyEventDto e) {
  final String actor = e.actor == null
      ? l10n.ktSystemActor
      : kittyPersonName(l10n, e.actor);
  final String subject = kittyPersonName(l10n, e.subject);
  return switch (e.kind) {
    'created' => l10n.ktEvCreated(actor),
    'holder_asked' => l10n.ktEvHolderAsked(actor, subject),
    'holder_accepted' => l10n.ktEvHolderAccepted(actor),
    'holder_declined' => l10n.ktEvHolderDeclined(actor),
    'collecting_started' => l10n.ktEvCollecting,
    'spending_started' => l10n.ktEvSpending,
    'member_added' => l10n.ktEvMemberAdded(actor, subject),
    'settings_updated' => l10n.ktEvSettings(actor),
    'contribution_reported' => l10n.ktEvContribReported(subject),
    'contribution_recorded' => l10n.ktEvContribRecorded(actor, subject),
    'contribution_confirmed' => l10n.ktEvContribConfirmed(actor, subject),
    'contribution_disputed' => l10n.ktEvContribDisputed(actor, subject),
    'contribution_voided' => l10n.ktEvContribVoided(actor, subject),
    'expense_added' => l10n.ktEvExpenseAdded(actor),
    'expense_edited' => l10n.ktEvExpenseEdited(actor),
    'expense_deleted' => l10n.ktEvExpenseDeleted(actor),
    'top_up_requested' => l10n.ktEvTopUp(actor),
    'low_balance' => l10n.ktEvLowBalance,
    'cash_counted' => l10n.ktEvCounted(actor),
    'discrepancy_recorded' => l10n.ktEvDiscrepancy,
    'handover_requested' => l10n.ktEvHandoverAsked(actor, subject),
    'handover_accepted' => l10n.ktEvHandoverAccepted(actor),
    'handover_declined' => l10n.ktEvHandoverDeclined(actor),
    'handover_cancelled' => l10n.ktEvHandoverCancelled(actor),
    'holder_replacement_requested' => l10n.ktEvHolderReplacementAsked(
      actor,
      subject,
    ),
    'holder_replaced' => l10n.ktEvHolderReplaced(actor, subject),
    'close_started' => l10n.ktEvCloseStarted(actor),
    'close_rule_changed' => l10n.ktEvCloseRuleChanged(actor),
    'treat_declined' => l10n.ktEvTreatDeclined(actor),
    'treat_cancelled' => l10n.ktEvTreatCancelled,
    'settlement_resolved' => l10n.ktEvSettlementResolved,
    'closed' => l10n.ktEvClosed,
    'cancelled' => l10n.ktEvCancelled(actor),
    'settlement_report' => l10n.ktEvSettleReported(actor),
    'settlement_confirm' => l10n.ktEvSettleConfirmed(actor),
    'settlement_dispute' => l10n.ktEvSettleDisputed(actor),
    'settlement_waive' => l10n.ktEvSettleWaived(actor),
    'settlement_move' || 'position_moved' => l10n.ktEvMoved(actor),
    'treat_approved' => l10n.ktEvTreatApproved(actor),
    'treat_recorded' => l10n.ktEvTreatRecorded,
    'rolled_over' => l10n.ktEvRolledOver,
    'period_closed' => l10n.ktEvPeriodClosed,
    'period_started' => l10n.ktEvPeriodStarted,
    'carried_in' => l10n.ktEvCarriedIn,
    _ => l10n.ktEvOther(actor),
  };
}

/// Icon of a history entry.
IconData kittyEventIcon(String kind) => switch (kind) {
  'created' || 'settings_updated' => Icons.edit_note,
  'holder_asked' ||
  'holder_accepted' ||
  'holder_declined' => Icons.front_hand_outlined,
  'member_added' => Icons.person_add_alt,
  'contribution_reported' ||
  'contribution_recorded' ||
  'contribution_confirmed' => Icons.savings_outlined,
  'contribution_disputed' => Icons.report_outlined,
  'contribution_voided' => Icons.block,
  'expense_added' ||
  'expense_edited' ||
  'expense_deleted' => Icons.receipt_long_outlined,
  'top_up_requested' || 'low_balance' => Icons.trending_down,
  'cash_counted' || 'discrepancy_recorded' => Icons.payments_outlined,
  'handover_requested' ||
  'handover_accepted' ||
  'handover_declined' ||
  'handover_cancelled' ||
  'holder_replacement_requested' ||
  'holder_replaced' => Icons.swap_horiz,
  'settlement_move' || 'position_moved' => Icons.groups_outlined,
  'settlement_resolved' => Icons.person_off_outlined,
  'treat_declined' || 'treat_cancelled' || 'close_rule_changed' => Icons.rule,
  _ => Icons.history,
};

/// Whether [kind] is about a contribution (its subject is the
/// contributor).
bool isContributionEvent(String kind) => kind.startsWith('contribution_');

/// The answer to an expense the kitty could not pay in full
/// (`kitty_insufficient_funds`).
@immutable
class KittyShortfall {
  /// Creates the shortfall.
  const KittyShortfall({
    required this.available,
    required this.shortfall,
    required this.currency,
    required this.canAdvance,
    this.kittyId,
  });

  /// Cash on hand the kitty has (decimal).
  final String available;

  /// What the kitty is short (decimal).
  final String shortfall;

  /// The kitty currency.
  final String currency;

  /// Whether the caller (the holder) may cover it as an advance.
  final bool canAdvance;

  /// The kitty.
  final String? kittyId;

  /// The shortfall in [error], or null when it is something else.
  static KittyShortfall? of(Object error) {
    if (error is! ApiException) {
      return null;
    }
    for (final Detail d in error.details) {
      if (d.code != 'kitty_insufficient_funds') {
        continue;
      }
      final Map<String, String> p = d.params ?? const <String, String>{};
      final String? available = p['available'];
      final String? shortfall = p['shortfall'];
      final String? currency = p['currency'];
      if (available == null || shortfall == null || currency == null) {
        return null;
      }
      return KittyShortfall(
        available: available,
        shortfall: shortfall,
        currency: currency,
        canAdvance: p['can_advance'] == 'true',
        kittyId: p['kitty_id'],
      );
    }
    return null;
  }
}

/// The user-facing message for a failed kitty request: the open-kitty
/// limit says what to do; everything else as elsewhere.
String kittyError(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    for (final Detail d in error.details) {
      if (d.code == 'record_limit_reached') {
        return l10n.ktErrLimit(d.params?['limit'] ?? '20');
      }
    }
  }
  return describeError(l10n, error);
}

/// [error] mapped onto a form with [fieldMap]; the open-kitty limit is told
/// in the kitty's own words.
ServerFormErrors kittyFormErrors(
  AppLocalizations l10n,
  Object error, {
  required Map<String, String> fieldMap,
}) {
  final ServerFormErrors mapped = ServerFormErrors.from(
    l10n,
    error,
    fieldMap: fieldMap,
  );
  final bool limit =
      error is ApiException &&
      error.details.any((Detail d) => d.code == 'record_limit_reached');
  return limit
      ? ServerFormErrors(
          general: kittyError(l10n, error),
          requestId: mapped.requestId,
        )
      : mapped;
}

/// Confirmed contributions as a share of pledges (0–1), for the progress
/// bar; 0 when nothing was pledged.
double kittyProgress(Money confirmed, Money pledged) {
  if (pledged.amountMinor <= 0) {
    return 0;
  }
  final double v = confirmed.amountMinor / pledged.amountMinor;
  return v.clamp(0, 1).toDouble();
}

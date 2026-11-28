import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';

/// A cycle's payment status (`paid_in_full`, `minimum_paid`,
/// `partially_paid`, `unpaid`, `overdue`, `paid_late`, `not_recorded`) in
/// words, with a tone and an icon: never color alone.
(String, StatusTone, IconData) cardStatusLabel(
  AppLocalizations l10n,
  String status,
) => switch (status) {
  'paid_in_full' => (
    l10n.cardsStatusPaidInFull,
    StatusTone.positive,
    Icons.check_circle_outline,
  ),
  'minimum_paid' => (
    l10n.cardsStatusMinimumPaid,
    StatusTone.neutral,
    Icons.timelapse,
  ),
  'partially_paid' => (
    l10n.cardsStatusPartiallyPaid,
    StatusTone.caution,
    Icons.incomplete_circle,
  ),
  'unpaid' => (
    l10n.cardsStatusUnpaid,
    StatusTone.caution,
    Icons.radio_button_unchecked,
  ),
  'overdue' => (
    l10n.cardsStatusOverdue,
    StatusTone.caution,
    Icons.error_outline,
  ),
  'paid_late' => (
    l10n.cardsStatusPaidLate,
    StatusTone.caution,
    Icons.running_with_errors,
  ),
  _ => (
    l10n.cardsStatusNotRecorded,
    StatusTone.neutral,
    Icons.edit_note_outlined,
  ),
};

/// What a cycle's payment status means beyond its label, or null when the
/// label says it all: `paid_late` (the minimum was reached only after the
/// due date, so the bank may still charge a late fee and interest).
String? cardStatusNote(AppLocalizations l10n, String status) =>
    switch (status) {
      'paid_late' => l10n.cardsStatusPaidLateNote,
      _ => null,
    };

/// A fee kind (`finance_charge`, `late_fee`, `gst`, `annual_fee`, `other`)
/// in words.
String cardFeeKindLabel(AppLocalizations l10n, String kind) => switch (kind) {
  'finance_charge' => l10n.cardsFeeFinanceCharge,
  'late_fee' => l10n.cardsFeeLateFee,
  'gst' => l10n.cardsFeeGst,
  'annual_fee' => l10n.cardsFeeAnnualFee,
  _ => l10n.cardsFeeOther,
};

/// The fee kinds, in the form's order.
const List<String> cardFeeKinds = <String>[
  'finance_charge',
  'late_fee',
  'gst',
  'annual_fee',
  'other',
];

/// How a card transaction counts (`spend`, `credit`, `payment`,
/// `not_counted`), in words.
String cardTxnKindLabel(AppLocalizations l10n, String kind) => switch (kind) {
  'spend' => l10n.cardsTxnSpend,
  'credit' => l10n.cardsTxnCredit,
  'payment' => l10n.cardsTxnPayment,
  _ => l10n.cardsTxnNotCounted,
};

/// One fixed reason of a cycle comparison, in words.
String cardExplanationText(
  AppLocalizations l10n,
  CardCycleComparisonExplanationItem item,
) => switch (item) {
  CardCycleComparisonExplanationItem.matches => l10n.cardsExplainMatches,
  CardCycleComparisonExplanationItem.differenceShown =>
    l10n.cardsExplainDifferenceShown,
  CardCycleComparisonExplanationItem.carriedBalancePossible =>
    l10n.cardsExplainCarriedBalance,
  CardCycleComparisonExplanationItem.boundaryTransactionMatches =>
    l10n.cardsExplainBoundaryMatches,
  CardCycleComparisonExplanationItem.notRecorded =>
    l10n.cardsExplainNotRecorded,
  CardCycleComparisonExplanationItem.unrecognized => l10n.cardsExplainOther,
};

/// The share of the limit used, 0–1 for a progress bar (above 100 % shows
/// a full bar; the text says the real figure).
double utilizationFraction(CardUtilization u) =>
    (u.basisPoints / 10000).clamp(0, 1).toDouble();

/// "34.5 % of limit used": the visible text and the screen-reader value.
String utilizationText(AppLocalizations l10n, CardUtilization u) =>
    l10n.cardsUtilizationUsed(u.percent);

/// "•••• 1234", or null without the last 4 digits.
String? cardLast4Text(String? last4) =>
    (last4 ?? '').isEmpty ? null : '•••• $last4';

/// Whether [text] is exactly the last 4 digits of a card (never more: the
/// full number is never stored).
bool isLast4(String text) => RegExp(r'^[0-9]{4}$').hasMatch(text);

/// Whether [text] is a percent with up to [decimals] decimals (`42`,
/// `3.5`).
bool isPercentText(String text, {required int decimals}) =>
    RegExp('^[0-9]{1,3}(\\.[0-9]{1,$decimals})?\$').hasMatch(text);

/// Problems the statement form can see before sending.
enum StatementProblem {
  /// The statement date is after today.
  inFuture,

  /// The due date is not after the statement date.
  dueNotAfterStatement,

  /// The due date is more than 90 days after the statement date.
  dueTooLate,

  /// The minimum due is more than the statement amount.
  minimumAboveAmount,
}

/// Checks a statement's dates (`YYYY-MM-DD`) and amounts (minor units) the
/// way the server does, so the form can say what is wrong before sending.
/// Null amounts are not checked (the fields report them).
Set<StatementProblem> statementProblems({
  required String statementDate,
  required String? dueDate,
  required int? amountMinor,
  required int? minimumMinor,
  required DateTime today,
}) {
  // Calendar days in UTC, so a daylight-saving change never shifts a day.
  DateTime? dayOf(String? value) =>
      value == null ? null : DateTime.tryParse('${value}T00:00:00Z');
  final Set<StatementProblem> out = <StatementProblem>{};
  final DateTime? statement = dayOf(statementDate);
  final DateTime day = DateTime.utc(today.year, today.month, today.day);
  if (statement != null && statement.isAfter(day)) {
    out.add(StatementProblem.inFuture);
  }
  final DateTime? due = dayOf(dueDate);
  if (statement != null && due != null) {
    if (!due.isAfter(statement)) {
      out.add(StatementProblem.dueNotAfterStatement);
    } else if (due.difference(statement).inDays > 90) {
      out.add(StatementProblem.dueTooLate);
    }
  }
  if (amountMinor != null &&
      minimumMinor != null &&
      minimumMinor > amountMinor) {
    out.add(StatementProblem.minimumAboveAmount);
  }
  return out;
}

/// A statement problem in words.
String statementProblemText(AppLocalizations l10n, StatementProblem p) =>
    switch (p) {
      StatementProblem.inFuture => l10n.cardsErrStatementInFuture,
      StatementProblem.dueNotAfterStatement ||
      StatementProblem.dueTooLate => l10n.cardsErrDueDateInvalid,
      StatementProblem.minimumAboveAmount => l10n.cardsErrMinimumAboveAmount,
    };

/// A card hit's second line in search: the last 4 digits and, when
/// archived, that it is not managed any more.
String cardHitSubtitle(AppLocalizations l10n, CardHit hit) => <String>[
  ?cardLast4Text(hit.last4),
  if (hit.archived) l10n.cardsArchivedLabel,
].join(' · ');

/// The longest card EMI the server takes for [kind], in months: a no-cost
/// EMI runs for at most 60, a standard one for at most 120.
int cardEmiMaxTenure(CardEmiInputKind kind) =>
    kind == CardEmiInputKind.noCost ? 60 : 120;

/// The first EMI date the EMI form fills in for a purchase on
/// [purchaseOn] (`YYYY-MM-DD`): the due date of the cycle that includes it
/// (the current cycle, or the last closed one), so the date is always one
/// the server takes. Null when neither cycle includes the purchase (the
/// server then works it out).
String? cardEmiDefaultFirstDue(CardDetail card, String purchaseOn) {
  bool within(String from, String to) =>
      purchaseOn.compareTo(from) >= 0 && purchaseOn.compareTo(to) <= 0;
  final CardCurrentCycle? cycle = card.currentCycle;
  final CardStatementView? last = card.lastStatement;
  final String? due = cycle != null && within(cycle.start, cycle.end)
      ? cycle.dueDate
      : last != null && within(last.cycleStart, last.statementDate)
      ? last.dueDate
      : null;
  return due != null && isCardEmiFirstDueValid(purchaseOn, due) ? due : null;
}

/// The latest first EMI date for a purchase on [purchaseOn]: a year after
/// it (a 29 February purchase gives 1 March, as on the server).
DateTime? cardEmiLastFirstDue(String purchaseOn) {
  final DateTime? p = DateTime.tryParse('${purchaseOn}T00:00:00Z');
  return p == null ? null : DateTime.utc(p.year + 1, p.month, p.day);
}

/// Whether [firstDueOn] is after [purchaseOn] and at most a year after it
/// (both `YYYY-MM-DD`), as the server requires.
bool isCardEmiFirstDueValid(String purchaseOn, String firstDueOn) {
  final DateTime? p = DateTime.tryParse('${purchaseOn}T00:00:00Z');
  final DateTime? f = DateTime.tryParse('${firstDueOn}T00:00:00Z');
  final DateTime? last = cardEmiLastFirstDue(purchaseOn);
  return p != null &&
      f != null &&
      last != null &&
      f.isAfter(p) &&
      !f.isAfter(last);
}

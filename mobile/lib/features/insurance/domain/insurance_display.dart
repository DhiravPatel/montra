import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/insurance/domain/insurance_codes.dart';

/// Policy kinds in the order the form offers them.
const List<String> insuranceKinds = <String>[
  'term_life',
  'savings_life',
  'health',
  'personal_accident',
  'critical_illness',
  'motor',
  'home',
  'travel',
  'other',
];

/// Premium frequencies in the order the form offers them.
const List<String> premiumFrequencies = <String>[
  'yearly',
  'half_yearly',
  'quarterly',
  'monthly',
  'once',
];

/// How a policy can end (recorded by the person).
const List<String> policyEndStatuses = <String>[
  'matured',
  'surrendered',
  'claimed_out',
  'closed',
];

/// Claim statuses in the order the claim form offers them.
const List<String> claimStatuses = <String>[
  'filed',
  'in_review',
  'settled',
  'partly_settled',
  'rejected',
  'withdrawn',
];

/// The most covered people or nominees a policy keeps.
const int maxPolicyNames = 10;

/// Health, motor, home and travel policies roll to a new term (R3).
bool isRenewableKind(String kind) =>
    kind == 'health' || kind == 'motor' || kind == 'home' || kind == 'travel';

/// Name of a policy kind (wire value).
String insuranceKindLabel(AppLocalizations l10n, String kind) => switch (kind) {
  'term_life' => l10n.insKindTermLife,
  'savings_life' => l10n.insKindSavingsLife,
  'health' => l10n.insKindHealth,
  'personal_accident' => l10n.insKindAccident,
  'critical_illness' => l10n.insKindCritical,
  'motor' => l10n.insKindMotor,
  'home' => l10n.insKindHome,
  'travel' => l10n.insKindTravel,
  _ => l10n.insKindOther,
};

/// Decorative icon of a policy kind (the label carries the meaning).
IconData insuranceKindIcon(String kind) => switch (kind) {
  'term_life' || 'savings_life' => Icons.favorite_border,
  'health' || 'critical_illness' => Icons.health_and_safety_outlined,
  'personal_accident' => Icons.personal_injury_outlined,
  'motor' => Icons.directions_car_outlined,
  'home' => Icons.home_outlined,
  'travel' => Icons.flight_outlined,
  _ => Icons.shield_outlined,
};

/// Name of a premium frequency (wire value).
String premiumFrequencyLabel(AppLocalizations l10n, String frequency) =>
    switch (frequency) {
      'monthly' => l10n.insFreqMonthly,
      'quarterly' => l10n.insFreqQuarterly,
      'half_yearly' => l10n.insFreqHalfYearly,
      'once' => l10n.insFreqOnce,
      _ => l10n.insFreqYearly,
    };

/// A policy's status in words, with its tone and icon (never colour
/// alone): active, in grace and lapsed come from the premium schedule
/// today; the others are what the person recorded.
(String, StatusTone, IconData) policyStatusLabel(
  AppLocalizations l10n,
  String status,
) => switch (status) {
  'active' => (l10n.insStatusActive, StatusTone.positive, Icons.check_circle),
  'in_grace' => (
    l10n.insStatusInGrace,
    StatusTone.caution,
    Icons.hourglass_bottom,
  ),
  'lapsed' => (l10n.insStatusLapsed, StatusTone.caution, Icons.error_outline),
  'matured' => (
    l10n.insStatusMatured,
    StatusTone.neutral,
    Icons.done_all_outlined,
  ),
  'surrendered' => (
    l10n.insStatusSurrendered,
    StatusTone.neutral,
    Icons.outbox_outlined,
  ),
  'claimed_out' => (
    l10n.insStatusClaimedOut,
    StatusTone.neutral,
    Icons.task_alt_outlined,
  ),
  _ => (l10n.insStatusClosed, StatusTone.neutral, Icons.block_outlined),
};

/// The [StatusLabel] of a policy status.
Widget policyStatusChip(AppLocalizations l10n, String status) {
  final (String text, StatusTone tone, IconData icon) = policyStatusLabel(
    l10n,
    status,
  );
  return StatusLabel(
    text: text,
    tone: tone,
    icon: icon,
    semanticsLabel: l10n.insStatusSemantics(text),
  );
}

/// The state of one premium due row in words, with its tone and icon.
(String, StatusTone, IconData) dueStateLabel(
  AppLocalizations l10n,
  String state,
) => switch (state) {
  'paid' => (l10n.insDuePaid, StatusTone.positive, Icons.check_circle),
  'due' => (l10n.insDueToday, StatusTone.caution, Icons.today_outlined),
  'in_grace' => (
    l10n.insDueInGrace,
    StatusTone.caution,
    Icons.hourglass_bottom,
  ),
  'overdue' => (l10n.insDueOverdue, StatusTone.caution, Icons.error_outline),
  'missed' => (
    l10n.insDueMissed,
    StatusTone.neutral,
    Icons.remove_circle_outline,
  ),
  _ => (l10n.insDueUpcoming, StatusTone.neutral, Icons.event_outlined),
};

/// A recorded end in words (matured, surrendered, claimed out, closed).
String policyEndLabel(AppLocalizations l10n, String status) =>
    policyStatusLabel(l10n, status).$1;

/// A claim's status in words.
String insuranceClaimStatusLabel(AppLocalizations l10n, String status) =>
    switch (status) {
      'in_review' => l10n.insClaimInReview,
      'settled' => l10n.insClaimSettled,
      'partly_settled' => l10n.insClaimPartlySettled,
      'rejected' => l10n.insClaimRejected,
      'withdrawn' => l10n.insClaimWithdrawn,
      _ => l10n.insClaimFiled,
    };

/// Whether a claim status carries an amount settled.
bool claimPaysOut(String status) =>
    status == 'settled' || status == 'partly_settled';

/// The Tax Saver category a paid premium is offered for, in words.
String taxHintCategoryLabel(AppLocalizations l10n, String category) =>
    category == 'health_insurance_self_family'
    ? l10n.taxCatHealthSelfFamily
    : l10n.taxCatInvestments;

/// "Due in 5 days", "Due today", "3 days past due".
String dueInText(AppLocalizations l10n, int daysLeft) => daysLeft == 0
    ? l10n.insDueTodayText
    : daysLeft > 0
    ? l10n.insDueInDays(daysLeft)
    : l10n.insDaysPastDue(-daysLeft);

/// "Ends in 12 days", "Ends today", "Ended 3 days ago".
String endsInText(AppLocalizations l10n, int daysLeft) => daysLeft == 0
    ? l10n.insEndsToday
    : daysLeft > 0
    ? l10n.insEndsInDays(daysLeft)
    : l10n.insEndedDaysAgo(-daysLeft);

/// Detail codes saying the policy is no longer as the screen showed it.
const Set<String> _staleCodes = <String>{
  'policy_ended',
  'premium_already_paid',
  'already_removed',
  'invalid_status_transition',
};

/// True when a write failed because the policy, a claim or the settings
/// changed elsewhere (409 VERSION_CONFLICT or a state that no longer
/// fits): the screen reloads and says so.
bool isStaleInsuranceError(Object error) =>
    error is ApiException &&
    (error.code == ErrorObjectCode.versionConflict ||
        error.details.any((Detail d) => _staleCodes.contains(d.code)));

/// Field problems of a failed write by body member (`label`, `ref_last4`,
/// `expense.account_id`, …), in the user's language.
Map<String, String> insuranceFieldErrors(AppLocalizations l10n, Object error) {
  final Map<String, String> out = <String, String>{};
  if (error is! ApiException) {
    return out;
  }
  for (final Detail d in error.details) {
    String? field = ApiException.bodyFieldOf(d.field);
    // List members (`covered_people[2]`) belong to their list.
    field = field?.replaceFirst(RegExp(r'\[\d+\]$'), '');
    if (field != null && !out.containsKey(field)) {
      out[field] = insuranceScreenDetail(l10n, d) ?? detailMessage(l10n, d);
    }
  }
  return out;
}

const Set<String> _limitResources = <String>{
  'policies',
  'insurance_premium_payments',
  'insurance_claims',
  'insurance_documents',
  'insurance_terms',
};

/// An error on an Insurance screen in the user's language: Insurance's
/// own wording for its codes, else the shared text. A stale version says
/// the latest one was loaded (the screens reload it).
String insuranceErrorText(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    if (error.code == ErrorObjectCode.versionConflict) {
      return l10n.versionConflictReloaded;
    }
    for (final Detail d in error.details) {
      final Map<String, String> p = d.params ?? const <String, String>{};
      if (d.code == 'record_limit_reached' &&
          _limitResources.contains(p['resource'])) {
        return l10n.insErrRecordLimit(p['limit'] ?? '');
      }
      final String? text = insuranceScreenDetail(l10n, d);
      if (text != null) {
        return text;
      }
    }
  }
  return describeError(l10n, error);
}

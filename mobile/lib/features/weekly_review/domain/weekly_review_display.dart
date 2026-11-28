import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_filter.dart';
import 'package:montra_mobile/features/weekly_review/domain/weekly_review_codes.dart';

/// The task's name (neutral words: counts and links only).
String reviewTaskTitle(AppLocalizations l10n, WeeklyReviewTaskCode code) =>
    switch (code) {
      WeeklyReviewTaskCode.uncategorizedTransactions =>
        l10n.wrTaskUncategorized,
      WeeklyReviewTaskCode.oldPendingTransactions => l10n.wrTaskOldPending,
      WeeklyReviewTaskCode.receiptsToReview => l10n.wrTaskReceipts,
      WeeklyReviewTaskCode.possibleTransfers => l10n.wrTaskTransfers,
      WeeklyReviewTaskCode.possibleDuplicates => l10n.wrTaskDuplicates,
      WeeklyReviewTaskCode.billsDue => l10n.wrTaskBills,
      WeeklyReviewTaskCode.budgetsNearLimit => l10n.wrTaskBudgets,
      WeeklyReviewTaskCode.subscriptionsRenewing => l10n.wrTaskRenewals,
      WeeklyReviewTaskCode.goalsBehind => l10n.wrTaskGoals,
      WeeklyReviewTaskCode.iousWaiting => l10n.wrTaskIous,
      WeeklyReviewTaskCode.claimDrafts => l10n.wrTaskClaims,
      WeeklyReviewTaskCode.plannedPastDue => l10n.wrTaskPlanned,
      WeeklyReviewTaskCode.forecastLowDays => l10n.wrTaskLowDays,
      WeeklyReviewTaskCode.unrecognized => '',
    };

/// The task's sentence with its live [count].
String reviewTaskBody(
  AppLocalizations l10n,
  WeeklyReviewTaskCode code,
  int count,
) => switch (code) {
  WeeklyReviewTaskCode.uncategorizedTransactions =>
    l10n.wrTaskUncategorizedBody(count),
  WeeklyReviewTaskCode.oldPendingTransactions => l10n.wrTaskOldPendingBody(
    count,
  ),
  WeeklyReviewTaskCode.receiptsToReview => l10n.wrTaskReceiptsBody(count),
  WeeklyReviewTaskCode.possibleTransfers => l10n.wrTaskTransfersBody(count),
  WeeklyReviewTaskCode.possibleDuplicates => l10n.wrTaskDuplicatesBody(count),
  WeeklyReviewTaskCode.billsDue => l10n.wrTaskBillsBody(count),
  WeeklyReviewTaskCode.budgetsNearLimit => l10n.wrTaskBudgetsBody(count),
  WeeklyReviewTaskCode.subscriptionsRenewing => l10n.wrTaskRenewalsBody(count),
  WeeklyReviewTaskCode.goalsBehind => l10n.wrTaskGoalsBody(count),
  WeeklyReviewTaskCode.iousWaiting => l10n.wrTaskIousBody(count),
  WeeklyReviewTaskCode.claimDrafts => l10n.wrTaskClaimsBody(count),
  WeeklyReviewTaskCode.plannedPastDue => l10n.wrTaskPlannedBody(count),
  WeeklyReviewTaskCode.forecastLowDays => l10n.wrTaskLowDaysBody(count),
  WeeklyReviewTaskCode.unrecognized => '',
};

/// The task's icon.
IconData reviewTaskIcon(WeeklyReviewTaskCode code) => switch (code) {
  WeeklyReviewTaskCode.uncategorizedTransactions => Icons.label_outline,
  WeeklyReviewTaskCode.oldPendingTransactions => Icons.schedule,
  WeeklyReviewTaskCode.receiptsToReview => Icons.receipt_outlined,
  WeeklyReviewTaskCode.possibleTransfers => Icons.swap_horiz,
  WeeklyReviewTaskCode.possibleDuplicates => Icons.content_copy_outlined,
  WeeklyReviewTaskCode.billsDue => Icons.event_outlined,
  WeeklyReviewTaskCode.budgetsNearLimit => Icons.pie_chart_outline,
  WeeklyReviewTaskCode.subscriptionsRenewing => Icons.autorenew,
  WeeklyReviewTaskCode.goalsBehind => Icons.flag_outlined,
  WeeklyReviewTaskCode.iousWaiting => Icons.handshake_outlined,
  WeeklyReviewTaskCode.claimDrafts => Icons.description_outlined,
  WeeklyReviewTaskCode.plannedPastDue => Icons.history,
  WeeklyReviewTaskCode.forecastLowDays => Icons.waterfall_chart,
  WeeklyReviewTaskCode.unrecognized => Icons.help_outline,
};

/// The status in words with its tone and icon (never colour alone).
({String text, StatusTone tone, IconData icon}) reviewStatusLook(
  AppLocalizations l10n,
  String status,
) => switch (status) {
  'done' => (
    text: l10n.wrStatusDone,
    tone: StatusTone.positive,
    icon: Icons.check_circle_outline,
  ),
  'skipped' => (
    text: l10n.wrStatusSkipped,
    tone: StatusTone.neutral,
    icon: Icons.skip_next_outlined,
  ),
  _ => (
    text: l10n.wrStatusOpen,
    tone: StatusTone.caution,
    icon: Icons.radio_button_unchecked,
  ),
};

/// Where a tab-root destination opens (`go`) as opposed to a pushed screen.
enum ReviewNavigation {
  /// Switch to a tab with the location (transactions, insights).
  go,

  /// Push a screen over the current one.
  push,
}

/// The app location for a task: the same screen and filter as the server's
/// web link (`task.link`), so the count shown there is the task's count.
/// Unknown links fall back to the screen without a filter.
({String location, ReviewNavigation how}) reviewTaskRoute(
  WeeklyReviewTask task,
) {
  final Uri uri = Uri.tryParse(task.link) ?? Uri();
  final Map<String, String> q = uri.queryParameters;
  String withQuery(String path, Map<String, String> query) =>
      Uri(path: path, queryParameters: query.isEmpty ? null : query).toString();
  return switch (task.code) {
    WeeklyReviewTaskCode.uncategorizedTransactions ||
    WeeklyReviewTaskCode.oldPendingTransactions => (
      location: TransactionFilter.fromQuery(q).toLocation(),
      how: ReviewNavigation.go,
    ),
    WeeklyReviewTaskCode.possibleDuplicates => (
      location: withQuery(AppRoutes.insights, <String, String>{
        if (q['subtype'] != null) 'subtype': q['subtype']!,
      }),
      how: ReviewNavigation.go,
    ),
    WeeklyReviewTaskCode.receiptsToReview => (
      location: withQuery(AppRoutes.receipts, <String, String>{
        if (q['status'] != null) 'status': q['status']!,
      }),
      how: ReviewNavigation.push,
    ),
    WeeklyReviewTaskCode.possibleTransfers => (
      location: AppRoutes.transferSuggestions,
      how: ReviewNavigation.push,
    ),
    WeeklyReviewTaskCode.billsDue => (
      location: withQuery(AppRoutes.bills, <String, String>{
        if (q['due_within_days'] != null)
          'due_within_days': q['due_within_days']!,
      }),
      how: ReviewNavigation.push,
    ),
    WeeklyReviewTaskCode.budgetsNearLimit => (
      location: withQuery(AppRoutes.budgets, <String, String>{
        if (q['near_limit'] != null) 'near_limit': q['near_limit']!,
      }),
      how: ReviewNavigation.push,
    ),
    WeeklyReviewTaskCode.subscriptionsRenewing => (
      location: withQuery(AppRoutes.subscriptions, <String, String>{
        if (q['renews_from'] != null) 'renews_from': q['renews_from']!,
        if (q['renews_to'] != null) 'renews_to': q['renews_to']!,
      }),
      how: ReviewNavigation.push,
    ),
    WeeklyReviewTaskCode.goalsBehind => (
      location: withQuery(AppRoutes.goals, <String, String>{
        if (q['pace'] != null) 'pace': q['pace']!,
      }),
      how: ReviewNavigation.push,
    ),
    WeeklyReviewTaskCode.iousWaiting => (
      location: AppRoutes.lendBorrow,
      how: ReviewNavigation.push,
    ),
    WeeklyReviewTaskCode.claimDrafts => (
      location: AppRoutes.claims,
      how: ReviewNavigation.push,
    ),
    WeeklyReviewTaskCode.plannedPastDue => (
      location: AppRoutes.forecastPlanned,
      how: ReviewNavigation.push,
    ),
    WeeklyReviewTaskCode.forecastLowDays => (
      location: AppRoutes.forecast,
      how: ReviewNavigation.push,
    ),
    WeeklyReviewTaskCode.unrecognized => (
      location: AppRoutes.weeklyReview,
      how: ReviewNavigation.push,
    ),
  };
}

/// Weekday wire names in display order (Monday first).
const List<String> reviewWeekdays = <String>[
  'monday',
  'tuesday',
  'wednesday',
  'thursday',
  'friday',
  'saturday',
  'sunday',
];

/// A weekday's name.
String reviewWeekdayLabel(AppLocalizations l10n, String day) => switch (day) {
  'monday' => l10n.wrWeekdayMonday,
  'tuesday' => l10n.wrWeekdayTuesday,
  'wednesday' => l10n.wrWeekdayWednesday,
  'thursday' => l10n.wrWeekdayThursday,
  'friday' => l10n.wrWeekdayFriday,
  'saturday' => l10n.wrWeekdaySaturday,
  _ => l10n.wrWeekdaySunday,
};

/// Quarter-hour reminder times, 00:00 to 23:45.
final List<String> reviewReminderTimes = <String>[
  for (int i = 0; i < 96; i++)
    '${(i ~/ 4).toString().padLeft(2, '0')}:${((i % 4) * 15).toString().padLeft(2, '0')}',
];

/// The longest private note (characters).
const int reviewNoteMax = 1000;

/// Whether the week changed under the screen (a new week, or a new week
/// start): reload the review.
bool isStaleReviewError(Object error) =>
    error is ApiException &&
    (error.code == ErrorObjectCode.versionConflict ||
        error.details.any(
          (Detail d) =>
              d.code == 'review_week_changed' ||
              d.code == 'week_already_reviewed',
        ));

/// A failed Weekly Review request in the user's language.
String weeklyReviewErrorText(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    if (error.code == ErrorObjectCode.versionConflict) {
      return l10n.versionConflictReloaded;
    }
    for (final Detail d in error.details) {
      final String? text = weeklyReviewDetailMessage(l10n, d);
      if (text != null) {
        return text;
      }
    }
  }
  return describeError(l10n, error);
}

/// The note field's problem from a failed write, if any.
String? reviewNoteError(AppLocalizations l10n, Object error) {
  if (error is! ApiException) {
    return null;
  }
  for (final Detail d in error.details) {
    if ((d.field ?? '').endsWith('note')) {
      return switch (d.code) {
        'contains_secret' => l10n.wrErrNoteSecret,
        'too_long' => l10n.wrErrNoteTooLong,
        _ => describeError(l10n, error),
      };
    }
  }
  return null;
}

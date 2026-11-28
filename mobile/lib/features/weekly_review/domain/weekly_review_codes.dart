import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';

/// Codes only the Weekly Review answers, localized for every screen (the
/// shared error mapper asks every feature area).
String? weeklyReviewDetailMessage(AppLocalizations l10n, Detail detail) =>
    switch (detail.code) {
      'review_week_changed' => l10n.wrErrWeekChanged,
      'week_already_reviewed' => l10n.wrErrAlreadyFinished,
      'task_nothing_to_do' => l10n.wrErrNothingToDo,
      _ => null,
    };

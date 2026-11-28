import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart'
    show Detail, ErrorObjectCode;
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';

/// The detail codes only Year in Review answers (tests check each has a
/// message in English and Hindi).
const List<String> yearReviewDetailCodes = <String>['recap_not_available'];

/// The detail code of a period whose recap has not opened yet.
const String recapNotAvailableCode = 'recap_not_available';

/// Localized text for the coded errors only Year in Review answers;
/// null for codes of other areas.
String? yearReviewDetailMessage(AppLocalizations l10n, Detail detail) {
  final String? from = detail.params?['available_from'];
  return switch (detail.code) {
    recapNotAvailableCode when from != null && from.isNotEmpty =>
      l10n.yirNotAvailableOn(LocalDates.display(from, locale: l10n.localeName)),
    recapNotAvailableCode => l10n.yirNotAvailable,
    _ => null,
  };
}

/// The `recap_not_available` detail of [error], or null when [error] is
/// something else (the recap screen then shows the error state).
Detail? recapNotAvailable(Object error) {
  if (error is! ApiException) {
    return null;
  }
  return error.details
      .where((Detail d) => d.code == recapNotAvailableCode)
      .firstOrNull;
}

/// Whether [error] is a stale-version answer (the screen reloads and tells
/// the person).
bool isYearReviewVersionConflict(Object error) =>
    error is ApiException && error.code == ErrorObjectCode.versionConflict;

/// One message for a failed Year in Review action.
String yearReviewError(AppLocalizations l10n, Object error) {
  if (isYearReviewVersionConflict(error)) {
    return l10n.versionConflictReloaded;
  }
  final Detail? notOpen = recapNotAvailable(error);
  if (notOpen != null) {
    return yearReviewDetailMessage(l10n, notOpen)!;
  }
  return describeError(l10n, error);
}

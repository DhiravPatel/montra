import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart' show Detail;

/// Localized text for the coded errors of Money Map (the contract's
/// `money-map-*` descriptions). `contains_secret`, `masked_only` and the
/// generic field codes are localized by core. Returns null for codes of
/// other areas.
String? moneyMapDetailMessage(AppLocalizations l10n, Detail detail) =>
    switch (detail.code) {
      'money_map_not_started' => l10n.mmErrNotStarted,
      'field_not_allowed' => l10n.mmErrFieldNotAllowed,
      'invalid_phone' => l10n.mmErrInvalidPhone,
      'invalid_email' => l10n.mmErrInvalidEmail,
      'invalid_date' => l10n.mmErrInvalidDate,
      'source_not_available' => l10n.mmErrSourceNotAvailable,
      'already_in_map' => l10n.mmErrAlreadyInMap,
      'contact_limit_reached' => l10n.mmErrContactLimit,
      'already_contact' => l10n.mmErrAlreadyContact,
      'contact_not_accepted' => l10n.mmErrContactNotAccepted,
      'nothing_shared' => l10n.mmErrNothingShared,
      'two_contacts_needed' => l10n.mmErrTwoContactsNeeded,
      'consent_version_outdated' => l10n.mmErrConsentOutdated,
      'request_answered' => l10n.mmErrRequestClosed,
      'not_released' => l10n.mmErrNotReleased,
      'already_answered' => l10n.mmErrAlreadyAnswered,
      'already_requested' => l10n.mmErrAlreadyRequested,
      'request_blocked' => l10n.mmErrRequestBlocked,
      'not_requestable' => l10n.mmErrNotRequestable,
      _ => null,
    };

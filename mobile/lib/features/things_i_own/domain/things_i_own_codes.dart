import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart' show Detail;

/// Localized text for the coded errors of Things I Own (the contract's
/// `owned-items-*` descriptions, plus `already_tracked` from Think Twice).
/// Returns null for codes of other areas.
String? thingsIOwnDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  return switch (detail.code) {
    'masked_only' => l10n.tioErrMaskedOnly,
    'price_share_exceeded' when p['remaining'] != null =>
      l10n.tioErrPriceShareExceededLeft(
        '${p['remaining']} ${p['currency'] ?? ''}'.trim(),
      ),
    'price_share_exceeded' => l10n.tioErrPriceShareExceeded,
    'item_on_loan' => l10n.tioErrItemOnLoan,
    'item_ended' => l10n.tioErrItemEnded,
    'claim_part_empty' => l10n.tioErrClaimPartEmpty(
      claimPartWord(l10n, p['part']),
    ),
    'usage_unit_required' => l10n.tioErrUsageUnitRequired,
    'owned_item_not_available' => l10n.tioErrNotAvailable(
      ownedStatusWord(l10n, p['status']),
    ),
    'already_tracked' => l10n.tioErrAlreadyTracked,
    'claim_closed' => l10n.tioErrClaimClosed,
    'too_many_claims' => l10n.tioErrTooManyClaims(p['limit'] ?? '50'),
    'too_many_documents' => l10n.tioErrTooManyDocuments(p['limit'] ?? '60'),
    'too_many_schedules' => l10n.tioErrTooManySchedules(p['limit'] ?? '10'),
    'claim_pack_too_large' => l10n.tioErrClaimPackTooLarge,
    'inventory_too_large' => l10n.tioErrInventoryTooLarge,
    'document_already_attached' => l10n.tioErrDocumentAttached,
    // PATCH parent_item_id (one level of accessories only).
    'accessory_parent_invalid' => l10n.tioErrAccessoryParentInvalid,
    'accessory_of_itself' => l10n.tioErrAccessoryOfItself,
    'accessory_parent_is_accessory' => l10n.tioErrAccessoryParentIsAccessory,
    'accessory_has_accessories' => l10n.tioErrAccessoryHasAccessories,
    'accessory_parent_ended' => l10n.tioErrAccessoryParentEnded,
    _ => null,
  };
}

/// An owned item status in words (also used in coded errors).
String ownedStatusWord(AppLocalizations l10n, String? status) =>
    switch (status) {
      'owned' => l10n.tioStatusOwned,
      'lent' => l10n.tioStatusLent,
      'in_repair' => l10n.tioStatusInRepair,
      'sold' => l10n.tioStatusSold,
      'given_away' => l10n.tioStatusGivenAway,
      'discarded' => l10n.tioStatusDiscarded,
      'lost' => l10n.tioStatusLost,
      'stolen' => l10n.tioStatusStolen,
      null => l10n.tioStatusUnknown,
      final String other => other.replaceAll('_', ' '),
    };

/// A claim pack part in words.
String claimPartWord(AppLocalizations l10n, String? part) => switch (part) {
  'invoice' => l10n.tioPartInvoice,
  'warranty_card' => l10n.tioPartWarrantyCard,
  'photos' => l10n.tioPartPhotos,
  'serial' => l10n.tioPartSerial,
  'service_history' => l10n.tioPartServiceHistory,
  'issue_description' => l10n.tioPartIssue,
  null => l10n.tioStatusUnknown,
  final String other => other.replaceAll('_', ' '),
};

import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart' show Detail;

/// Localized text for the coded errors of My Price Book (the contract's
/// `price-book-*` descriptions). Returns null for codes of other areas.
///
/// `receipt_not_reviewed`, `receipt_incomplete`, `transaction_voided`,
/// `contains_secret` and `record_limit_reached` are shared codes that
/// `detailMessage` localizes before feature areas are asked; the Price
/// Book's own wording for the fair-use caps is [priceBookLimitMessage].
String? priceBookDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  return switch (detail.code) {
    'product_name_taken' => l10n.pbErrNameTaken,
    'price_already_added' => l10n.pbErrPriceAlreadyAdded,
    // 422 when adding a price to an archived product; 409
    // product_already_archived when archiving it again.
    'product_archived' ||
    'product_already_archived' => l10n.pbErrProductArchived,
    'product_not_archived' => l10n.pbErrProductNotArchived,
    'linked_to_transaction' => l10n.pbErrLinkedToTransaction,
    'fuel_unit' => l10n.pbErrFuelUnit,
    'unit_dimension' => l10n.pbErrUnitDimension,
    'unit_locked' when p['unit'] != null => l10n.pbErrUnitLockedTo(
      priceUnitWord(l10n, p['unit']),
    ),
    'unit_locked' => l10n.pbErrUnitLocked,
    'fuel_has_fills' => l10n.pbErrFuelHasFills,
    'basket_empty' => l10n.pbErrBasketEmpty,
    'snapshot_exists' => l10n.pbErrSnapshotExists,
    'vehicle_ended' => l10n.pbErrVehicleEnded,
    'vehicle_needs_km' => l10n.pbErrVehicleNeedsKm,
    'not_fuel' => l10n.pbErrNotFuel,
    'fuel_vehicle_required' => l10n.pbErrFuelVehicleRequired,
    // A plain bought price on fuel linked to a vehicle (price checks are
    // still fine): it must be a fill-up.
    'fuel_fill_required' => l10n.pbErrFuelFillRequired,
    'odometer_out_of_order' => l10n.pbErrOdometerOrder,
    _ => null,
  };
}

/// The Price Book's own words for a fair-use cap (`record_limit_reached`
/// with `resource` `tracked_products` or `price_points`), or null.
String? priceBookLimitMessage(AppLocalizations l10n, Detail detail) {
  if (detail.code != 'record_limit_reached') {
    return null;
  }
  final String limit = detail.params?['limit'] ?? '';
  return switch (detail.params?['resource']) {
    'tracked_products' => l10n.pbErrLimitProducts(limit),
    'price_points' => l10n.pbErrLimitPoints(limit),
    _ => null,
  };
}

/// A product unit in words (`kg`, `g`, `L` and `ml` stay symbols).
String priceUnitWord(AppLocalizations l10n, String? unit) => switch (unit) {
  'kg' => 'kg',
  'g' => 'g',
  'L' => 'L',
  'ml' => 'ml',
  'piece' => l10n.pbUnitPiece,
  'pack' => l10n.pbUnitPack,
  'km' => 'km',
  'hour' => l10n.pbUnitHour,
  'visit' => l10n.pbUnitVisit,
  'month' => l10n.pbUnitMonth,
  null || '' => '',
  final String other => other,
};

/// Why a product is not in the My inflation basket.
String notInBasketReason(AppLocalizations l10n, String reason) =>
    switch (reason) {
      'no_recent_purchase' => l10n.pbNotInBasketNoRecent,
      'no_earlier_purchase' => l10n.pbNotInBasketNoEarlier,
      'no_purchases' => l10n.pbNotInBasketNone,
      final String other => other.replaceAll('_', ' '),
    };

/// How a capture rule matches a receipt line, in words.
String matchTypeWord(AppLocalizations l10n, String matchType) =>
    switch (matchType) {
      'contains' => l10n.pbMatchContains,
      'starts_with' => l10n.pbMatchStartsWith,
      'equals' => l10n.pbMatchEquals,
      final String other => other.replaceAll('_', ' '),
    };

/// Where a price came from, in words.
String pointSourceWord(AppLocalizations l10n, String source) =>
    switch (source) {
      'manual' => l10n.pbSourceManual,
      'transaction' => l10n.pbSourceTransaction,
      'receipt' => l10n.pbSourceReceipt,
      'fuel' => l10n.pbSourceFuel,
      'shopping_list' => l10n.pbSourceShoppingList,
      final String other => other.replaceAll('_', ' '),
    };

import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';

/// Shopping Lists' coded answers (422 DOMAIN_RULE_VIOLATION, 409 CONFLICT
/// and field codes) in the interface language, or null for a code this
/// area does not own. Registered in core's `featureDetailMessage`.
String? shoppingDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  return switch (detail.code) {
    'list_not_open' => l10n.shopErrListNotOpen,
    'list_owner_only' => l10n.shopErrOwnerOnly,
    'member_must_be_friend' => l10n.shopErrMustBeFriend,
    'owner_cannot_leave' => l10n.shopErrOwnerCannotLeave,
    'purchase_recorded' => l10n.shopErrPurchaseRecorded,
    'purchase_already_recorded' => l10n.shopErrAlreadyDone,
    'purchase_already_linked' => l10n.shopErrPurchaseLinked,
    'transaction_mismatch' => l10n.shopErrTransactionMismatch,
    'list_not_group_shared' => l10n.shopErrNotGroupShared,
    'already_carried_over' => l10n.shopErrCarriedOver,
    'list_not_done' => l10n.shopErrListNotDone,
    'not_a_usuals_list' => l10n.shopErrNotUsuals,
    'currency_locked' => l10n.shopErrCurrencyLocked,
    'not_your_product' => l10n.shopErrNotYourProduct,
    'price_book_unavailable' => l10n.shopErrPriceBookUnavailable,
    'record_limit_reached'
        when p['resource'] == 'shopping_list_items' && p['limit'] != null =>
      l10n.shopErrItemLimit(p['limit']!),
    'record_limit_reached'
        when (p['resource'] == 'shopping_lists' ||
                p['resource'] == 'shopping_list_members') &&
            p['limit'] != null =>
      l10n.shopErrListLimit(p['limit']!),
    _ => null,
  };
}

/// A unit as written next to a quantity.
String shoppingUnitWord(AppLocalizations l10n, String? unit) => switch (unit) {
  'kg' => l10n.shopUnitKg,
  'g' => l10n.shopUnitG,
  'L' => l10n.shopUnitL,
  'ml' => l10n.shopUnitMl,
  'piece' => l10n.shopUnitPiece,
  'pack' => l10n.shopUnitPack,
  'km' => l10n.shopUnitKm,
  'hour' => l10n.shopUnitHour,
  'visit' => l10n.shopUnitVisit,
  'month' => l10n.shopUnitMonth,
  _ => unit ?? '',
};

/// The units an item can be counted in.
const List<String> shoppingUnits = <String>[
  'piece',
  'pack',
  'kg',
  'g',
  'L',
  'ml',
  'km',
  'hour',
  'visit',
  'month',
];

/// "2 kg", "12", or nothing for a plain 1 with no unit.
String shoppingQuantity(AppLocalizations l10n, ShoppingItem item) {
  final String? unit = item.unit?.json;
  if (unit != null && unit.isNotEmpty) {
    return l10n.shopQuantityUnit(item.quantity, shoppingUnitWord(l10n, unit));
  }
  return item.quantity == '1' ? '' : item.quantity;
}

/// Why an item has no estimate, in words.
String shoppingNoEstimate(
  AppLocalizations l10n,
  ShoppingItemNoEstimateReason? reason,
) => switch (reason) {
  ShoppingItemNoEstimateReason.noPrice => l10n.shopNoEstimateNoPrice,
  ShoppingItemNoEstimateReason.otherCurrency =>
    l10n.shopNoEstimateOtherCurrency,
  ShoppingItemNoEstimateReason.unitMismatch => l10n.shopNoEstimateUnit,
  ShoppingItemNoEstimateReason.notLinked ||
  ShoppingItemNoEstimateReason.unrecognized ||
  null => l10n.shopNoEstimateNotLinked,
};

/// Who ticked an item; the name label of someone who left is kept.
String shoppingTickedBy(AppLocalizations l10n, ShoppingPerson person) =>
    switch (person.kind) {
      ShoppingPersonKind.you => l10n.shopTickedByYou,
      ShoppingPersonKind.member => l10n.shopTickedBy(person.name),
      ShoppingPersonKind.formerMember => l10n.shopTickedByFormer(person.name),
      ShoppingPersonKind.deletedMember ||
      ShoppingPersonKind.unrecognized => l10n.shopTickedByDeleted,
    };

/// Who added an item (nothing for yourself or a deleted account).
String? shoppingAddedBy(AppLocalizations l10n, ShoppingPerson person) =>
    switch (person.kind) {
      ShoppingPersonKind.member => l10n.shopAddedBy(person.name),
      ShoppingPersonKind.formerMember => l10n.shopAddedByFormer(person.name),
      _ => null,
    };

/// A list's status in words.
String shoppingStatusWord(AppLocalizations l10n, ShoppingListStatus status) =>
    switch (status) {
      ShoppingListStatus.open => l10n.shopStatusOpen,
      ShoppingListStatus.shopping => l10n.shopStatusShopping,
      ShoppingListStatus.done => l10n.shopStatusDone,
      ShoppingListStatus.archived => l10n.shopStatusArchived,
      ShoppingListStatus.unrecognized => '',
    };

/// A person's role on a list in words.
String shoppingRoleWord(AppLocalizations l10n, ShoppingMemberRole role) =>
    switch (role) {
      ShoppingMemberRole.owner => l10n.shopRoleOwner,
      ShoppingMemberRole.friend => l10n.shopRoleFriend,
      ShoppingMemberRole.group => l10n.shopRoleGroup,
      ShoppingMemberRole.unrecognized => '',
    };

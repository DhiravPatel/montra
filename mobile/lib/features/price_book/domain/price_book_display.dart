import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_codes.dart';

/// Whether [product] takes bought prices only as fuel fill-ups: fuel
/// linked to a vehicle (the API answers 422 `fuel_fill_required` for a
/// plain bought price, ADR-067). Price checks stay allowed.
bool takesFillsOnly(TrackedProductDetail product) =>
    product.isFuel && product.vehicleItemId != null;

/// Product units in the order the form offers them.
const List<String> priceUnits = <String>[
  'kg',
  'g',
  'L',
  'ml',
  'piece',
  'pack',
  'km',
  'hour',
  'visit',
  'month',
];

/// Units a pack size of a product in [unit] may be entered in: the same
/// dimension only (g and kg, ml and L); every other unit is its own.
List<String> packUnitsFor(String unit) => switch (unit) {
  'kg' || 'g' => const <String>['g', 'kg'],
  'L' || 'ml' => const <String>['ml', 'L'],
  _ => <String>[unit],
};

/// A quantity or pack size as typed: up to 10 digits and 3 decimals (the
/// contract's pattern), with a dot.
final RegExp quantityPattern = RegExp(r'^[0-9]{1,10}(\.[0-9]{1,3})?$');

/// Whether [text] is a positive quantity in the contract's format.
bool isPositiveQuantity(String text) {
  final String t = text.trim();
  if (!quantityPattern.hasMatch(t)) {
    return false;
  }
  return t.replaceAll(RegExp('[.0]'), '').isNotEmpty;
}

/// The direction of a change, carried by an arrow and a word (never by
/// color alone).
enum ChangeDirection {
  /// Went up.
  up,

  /// Went down.
  down,

  /// No change.
  flat,
}

/// The direction of [ratio].
ChangeDirection directionOf(PriceRatio ratio) => ratio.basisPoints > 0
    ? ChangeDirection.up
    : ratio.basisPoints < 0
    ? ChangeDirection.down
    : ChangeDirection.flat;

/// A server percentage with its sign: `+11.11 %`, `−3.20 %`, `0.00 %`. The
/// digits are the server's (`percent`, rounded half away from zero to
/// 2 decimals); nothing is recomputed.
String signedPercent(PriceRatio ratio) {
  final String raw = ratio.percent.trim();
  final String digits = raw.startsWith('-') || raw.startsWith('+')
      ? raw.substring(1)
      : raw;
  final String sign = switch (directionOf(ratio)) {
    ChangeDirection.up => '+',
    ChangeDirection.down => '−',
    ChangeDirection.flat => '',
  };
  return '$sign$digits %';
}

/// A server percentage without a sign (weights, coverage): `12.50 %`.
String plainPercent(PriceRatio ratio) => '${ratio.percent.trim()} %';

/// A pack size: `500 ml`, `1.5 kg`, `1 pack`.
String packText(AppLocalizations l10n, PricePackSize pack) =>
    '${pack.size} ${priceUnitWord(l10n, pack.unit.json)}';

/// A rounded per-unit price: `₹54.67/L`.
String perUnitText(
  AppLocalizations l10n,
  PriceExactAmount amount,
  String unit, {
  required String locale,
}) => l10n.pbPerUnit(
  formatMoneyText(amount.rounded, locale),
  priceUnitWord(l10n, unit),
);

/// A per-unit money value (chart points, hint basis): `₹54.67/L`.
String perUnitMoneyText(
  AppLocalizations l10n,
  Money money,
  String unit, {
  required String locale,
}) => l10n.pbPerUnit(formatMoneyText(money, locale), priceUnitWord(l10n, unit));

/// The exact value behind a rounded amount, in major units with the
/// currency code (`54.666667 INR`); null when nothing was rounded.
String? exactText(PriceExactAmount amount) =>
    amount.exact ? null : '${amount.decimal} ${amount.rounded.currency}';

/// How a point's per-unit price is computed, from the server's values:
/// `paid ÷ (quantity × pack × unit factor)`.
String perUnitFormula(
  AppLocalizations l10n,
  PricePoint point,
  String productUnit, {
  required String locale,
}) => l10n.pbFormula(
  formatMoneyText(point.paid, locale),
  point.quantity,
  packText(l10n, point.pack),
  point.unitFactor,
  '${point.totalUnits} ${priceUnitWord(l10n, productUnit)}',
  point.perUnit.decimal,
  perUnitText(l10n, point.perUnit, productUnit, locale: locale),
);

/// Products grouped as the server sorted them (by group, then name): one
/// entry per group, `null` for products without a group (shown last).
List<({String? group, List<TrackedProduct> products})> groupProducts(
  List<TrackedProduct> products,
) {
  final Map<String?, List<TrackedProduct>> byGroup =
      <String?, List<TrackedProduct>>{};
  for (final TrackedProduct p in products) {
    final String? g = (p.group ?? '').trim().isEmpty ? null : p.group!.trim();
    byGroup.putIfAbsent(g, () => <TrackedProduct>[]).add(p);
  }
  final List<({String? group, List<TrackedProduct> products})> out =
      <({String? group, List<TrackedProduct> products})>[
        for (final MapEntry<String?, List<TrackedProduct>> e in byGroup.entries)
          if (e.key != null) (group: e.key, products: e.value),
      ];
  if (byGroup[null] case final List<TrackedProduct> ungrouped) {
    out.add((group: null, products: ungrouped));
  }
  return out;
}

/// The wire values of a product's flags (`shrinkflation`,
/// `price_above_usual`).
Set<String> productFlags(TrackedProduct p) => <String>{
  for (final TrackedProductFlagsItem f in p.flags) f.json,
};

/// The wire values of a product page's flags.
Set<String> detailFlags(TrackedProductDetail p) => <String>{
  for (final TrackedProductDetailFlagsItem f in p.flags) f.json,
};

import 'package:flutter/foundation.dart';

/// Exact arithmetic for counting physical cash (mirrors the backend's
/// `domain/cashcount` and the web's `shared/finance/cashCount.ts`).
///
/// Amounts are canonical decimal strings from the API (`"500.00"`) turned
/// into [BigInt] minor units: no floating point and no rounding. Nothing
/// here knows about accounts or envelopes, so any screen that counts notes
/// and coins (Cash Drawer, a kitty held in cash, an envelope at a wedding)
/// can use it.
abstract final class CashCount {
  /// Most pieces of one denomination a count accepts (as the API).
  static const int maxQuantity = 1000000;

  static final RegExp _decimal = RegExp(r'^(-)?(\d+)(?:\.(\d+))?$');

  /// `"500.00"` with [exponent] 2 is `50000`. Throws [FormatException] on
  /// anything that is not a decimal, or that is more precise than
  /// [exponent] (trailing zeros beyond it are accepted).
  static BigInt toMinor(String value, int exponent) {
    final Match? match = _decimal.firstMatch(value.trim());
    if (match == null) {
      throw FormatException('Not a decimal', value);
    }
    final String integer = match.group(2)!;
    final String fraction = match.group(3) ?? '';
    if (fraction.length > exponent &&
        fraction.substring(exponent).contains(RegExp('[1-9]'))) {
      throw FormatException('Too precise', value);
    }
    final String kept = fraction.length > exponent
        ? fraction.substring(0, exponent)
        : fraction.padRight(exponent, '0');
    final BigInt minor = BigInt.parse('$integer$kept');
    return match.group(1) == null ? minor : -minor;
  }

  /// `50000` with [exponent] 2 is `"500.00"` (the API's canonical form).
  static String toDecimal(BigInt minor, int exponent) {
    final bool negative = minor.isNegative;
    final String digits = minor.abs().toString().padLeft(exponent + 1, '0');
    final String value = exponent > 0
        ? '${digits.substring(0, digits.length - exponent)}.'
              '${digits.substring(digits.length - exponent)}'
        : digits;
    return negative ? '-$value' : value;
  }

  /// The minor-unit digits of a canonical amount string from the API
  /// (`"500.00"` → 2, `"500"` → 0): works for currencies the app does not
  /// know.
  static int exponentOfAmount(String amount) {
    final int dot = amount.indexOf('.');
    return dot < 0 ? 0 : amount.length - dot - 1;
  }

  /// Whole pieces between 0 and [maxQuantity].
  static int clampQuantity(int quantity) =>
      quantity < 0 ? 0 : (quantity > maxQuantity ? maxQuantity : quantity);

  /// Reads typed digits as a quantity: anything that is not a digit is
  /// dropped, empty is 0, and the result is clamped.
  static int parseQuantity(String text) {
    final String digits = text.replaceAll(RegExp(r'\D'), '');
    if (digits.isEmpty) {
      return 0;
    }
    // More digits than the cap has can only be the cap.
    if (digits.length > maxQuantity.toString().length) {
      return maxQuantity;
    }
    return clampQuantity(int.parse(digits));
  }

  /// value × quantity, exactly.
  static BigInt lineSubtotal(CounterLine line, int exponent) =>
      toMinor(line.denomination.value, exponent) *
      BigInt.from(clampQuantity(line.quantity));

  /// The exact sum of value × quantity over [lines].
  static BigInt total(Iterable<CounterLine> lines, int exponent) {
    BigInt sum = BigInt.zero;
    for (final CounterLine line in lines) {
      sum += lineSubtotal(line, exponent);
    }
    return sum;
  }

  /// What is still unexplained after recording [items]:
  /// counted − (expected − expenses + incomes). Zero means the items
  /// explain the whole difference.
  static BigInt remainingDifference({
    required BigInt counted,
    required BigInt expected,
    required Iterable<ForgottenAmount> items,
    required int exponent,
  }) {
    BigInt tracked = expected;
    for (final ForgottenAmount item in items) {
      final BigInt amount = toMinor(item.amount, exponent);
      tracked = item.income ? tracked + amount : tracked - amount;
    }
    return counted - tracked;
  }

  /// Notes first, then coins, each largest first (the counter's order).
  /// Stable for equal values.
  static List<T> sorted<T extends Denomination>(
    Iterable<T> denominations,
    int exponent,
  ) {
    final List<T> list = denominations.toList();
    final List<int> order = List<int>.generate(list.length, (int i) => i)
      ..sort((int ia, int ib) {
        final T a = list[ia];
        final T b = list[ib];
        if (a.kind != b.kind) {
          return a.kind == DenominationKind.note ? -1 : 1;
        }
        final int byValue = toMinor(
          b.value,
          exponent,
        ).compareTo(toMinor(a.value, exponent));
        return byValue != 0 ? byValue : ia.compareTo(ib);
      });
    return <T>[for (final int i in order) list[i]];
  }
}

/// A note or a coin.
enum DenominationKind {
  /// A banknote.
  note('note'),

  /// A coin.
  coin('coin');

  const DenominationKind(this.wire);

  /// The API value.
  final String wire;
}

/// A note or coin: its kind and canonical decimal value (`"500.00"`).
@immutable
class Denomination {
  /// Creates the denomination.
  const Denomination(this.kind, this.value);

  /// Note or coin.
  final DenominationKind kind;

  /// Canonical decimal value in the currency.
  final String value;

  /// Stable key: kind and value (INR has a ₹20 note and a ₹20 coin).
  String get key => '${kind.wire}:$value';

  @override
  bool operator ==(Object other) =>
      other is Denomination && other.kind == kind && other.value == value;

  @override
  int get hashCode => Object.hash(kind, value);

  @override
  String toString() => key;
}

/// Pieces counted of one denomination.
@immutable
class CounterLine {
  /// Creates the line.
  const CounterLine(this.denomination, this.quantity);

  /// The note or coin.
  final Denomination denomination;

  /// Pieces counted.
  final int quantity;
}

/// Something the person forgot to record while resolving a count.
@immutable
class ForgottenAmount {
  /// Creates the item; [amount] is a canonical positive decimal.
  const ForgottenAmount({required this.amount, this.income = false});

  /// Canonical positive decimal.
  final String amount;

  /// Income (adds to the tracked balance) rather than an expense.
  final bool income;
}

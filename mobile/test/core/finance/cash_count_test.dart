import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/finance/cash_count.dart';

void main() {
  BigInt b(int v) => BigInt.from(v);

  group('toMinor', () {
    test('reads canonical decimals exactly', () {
      expect(CashCount.toMinor('500.00', 2), b(50000));
      expect(CashCount.toMinor('0.50', 2), b(50));
      expect(CashCount.toMinor('500', 2), b(50000));
      expect(CashCount.toMinor('1.5', 2), b(150));
      expect(CashCount.toMinor('-340.25', 2), b(-34025));
      expect(CashCount.toMinor('1000', 0), b(1000));
      expect(CashCount.toMinor('1.250', 3), b(1250));
    });

    test('accepts trailing zeros beyond the exponent only', () {
      expect(CashCount.toMinor('10.500', 2), b(1050));
      expect(
        () => CashCount.toMinor('10.505', 2),
        throwsA(isA<FormatException>()),
      );
    });

    test('rejects what is not a decimal', () {
      for (final String bad in <String>['', 'abc', '1,000', '1e3', '--1']) {
        expect(
          () => CashCount.toMinor(bad, 2),
          throwsA(isA<FormatException>()),
          reason: bad,
        );
      }
    });

    test('stays exact far beyond double precision', () {
      expect(
        CashCount.toMinor('92233720368547758.07', 2),
        BigInt.parse('9223372036854775807'),
      );
      expect(
        CashCount.toMinor('123456789012345678901.23', 2),
        BigInt.parse('12345678901234567890123'),
      );
    });
  });

  group('toDecimal', () {
    test('writes the canonical form', () {
      expect(CashCount.toDecimal(b(50000), 2), '500.00');
      expect(CashCount.toDecimal(b(5), 2), '0.05');
      expect(CashCount.toDecimal(b(-34025), 2), '-340.25');
      expect(CashCount.toDecimal(BigInt.zero, 2), '0.00');
      expect(CashCount.toDecimal(b(1234), 0), '1234');
      expect(CashCount.toDecimal(b(1250), 3), '1.250');
    });

    test('round-trips', () {
      for (final String v in <String>['0.01', '99.99', '-0.10', '123456.78']) {
        expect(CashCount.toDecimal(CashCount.toMinor(v, 2), 2), v);
      }
    });
  });

  test('exponentOfAmount reads the digits of an API amount', () {
    expect(CashCount.exponentOfAmount('500.00'), 2);
    expect(CashCount.exponentOfAmount('500'), 0);
    expect(CashCount.exponentOfAmount('-1.250'), 3);
  });

  group('quantities', () {
    test('clamp to 0..1,000,000', () {
      expect(CashCount.clampQuantity(-3), 0);
      expect(CashCount.clampQuantity(7), 7);
      expect(CashCount.clampQuantity(1000001), CashCount.maxQuantity);
    });

    test('typed digits are read and clamped', () {
      expect(CashCount.parseQuantity(''), 0);
      expect(CashCount.parseQuantity('12'), 12);
      expect(CashCount.parseQuantity('1a2'), 12);
      expect(CashCount.parseQuantity('-5'), 5);
      expect(CashCount.parseQuantity('99999999999999999999'), 1000000);
      expect(CashCount.parseQuantity('2000000'), 1000000);
    });
  });

  group('totals', () {
    const Denomination n500 = Denomination(DenominationKind.note, '500.00');
    const Denomination n20 = Denomination(DenominationKind.note, '20.00');
    const Denomination c20 = Denomination(DenominationKind.coin, '20.00');
    const Denomination c050 = Denomination(DenominationKind.coin, '0.50');

    test('a line subtotal is value × quantity', () {
      expect(CashCount.lineSubtotal(const CounterLine(n500, 3), 2), b(150000));
      expect(CashCount.lineSubtotal(const CounterLine(c050, 3), 2), b(150));
      expect(CashCount.lineSubtotal(const CounterLine(n500, -2), 2), b(0));
    });

    test('the total is the exact sum of every line', () {
      expect(
        CashCount.total(const <CounterLine>[
          CounterLine(n500, 3),
          CounterLine(n20, 2),
          CounterLine(c20, 1),
          CounterLine(c050, 3),
        ], 2),
        b(150000 + 4000 + 2000 + 150),
      );
      expect(CashCount.total(const <CounterLine>[], 2), BigInt.zero);
    });

    test('the cap of every line still adds up exactly', () {
      expect(
        CashCount.total(const <CounterLine>[
          CounterLine(Denomination(DenominationKind.note, '2000.00'), 1000000),
          CounterLine(Denomination(DenominationKind.coin, '0.01'), 1000000),
        ], 2),
        BigInt.parse('200000000000') + BigInt.from(1000000),
      );
    });

    test('a ₹20 note and a ₹20 coin are different denominations', () {
      expect(n20.key, isNot(c20.key));
      expect(n20 == c20, isFalse);
      expect(n20, const Denomination(DenominationKind.note, '20.00'));
    });
  });

  group('remainingDifference', () {
    test('forgotten expenses explain less cash than tracked', () {
      // Counted 660, Montra expects 1000: 340 less.
      final BigInt counted = b(66000);
      final BigInt expected = b(100000);
      expect(
        CashCount.remainingDifference(
          counted: counted,
          expected: expected,
          items: const <ForgottenAmount>[],
          exponent: 2,
        ),
        b(-34000),
      );
      expect(
        CashCount.remainingDifference(
          counted: counted,
          expected: expected,
          items: const <ForgottenAmount>[
            ForgottenAmount(amount: '40.00'),
            ForgottenAmount(amount: '100.50'),
          ],
          exponent: 2,
        ),
        b(-19950),
      );
      expect(
        CashCount.remainingDifference(
          counted: counted,
          expected: expected,
          items: const <ForgottenAmount>[ForgottenAmount(amount: '340')],
          exponent: 2,
        ),
        BigInt.zero,
      );
    });

    test('forgotten income explains more cash than tracked', () {
      expect(
        CashCount.remainingDifference(
          counted: b(120000),
          expected: b(100000),
          items: const <ForgottenAmount>[
            ForgottenAmount(amount: '150.00', income: true),
          ],
          exponent: 2,
        ),
        b(5000),
      );
    });
  });

  test('sorted puts notes first, then coins, each largest first', () {
    const List<Denomination> input = <Denomination>[
      Denomination(DenominationKind.coin, '1.00'),
      Denomination(DenominationKind.note, '20.00'),
      Denomination(DenominationKind.coin, '20.00'),
      Denomination(DenominationKind.note, '500.00'),
      Denomination(DenominationKind.coin, '0.50'),
      Denomination(DenominationKind.note, '100'),
    ];
    expect(
      CashCount.sorted(input, 2).map((Denomination d) => d.key).toList(),
      <String>[
        'note:500.00',
        'note:100',
        'note:20.00',
        'coin:20.00',
        'coin:1.00',
        'coin:0.50',
      ],
    );
  });
}

import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations_en.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_codes.dart';
import 'package:montra_mobile/features/price_book/domain/price_book_display.dart';

import '../../helpers/price_book_fakes.dart';

/// Price Book display rules: server numbers shown as sent (signs, rounding
/// and the per-unit formula), pack units of the same dimension, grouping,
/// and the coded errors.
void main() {
  final AppLocalizations l10n = AppLocalizationsEn();

  group('percentages', () {
    test('carry a sign and the server digits', () {
      expect(signedPercent(PriceRatio.fromJson(ratioJson(1111))), '+11.11 %');
      expect(signedPercent(PriceRatio.fromJson(ratioJson(-583))), '−5.83 %');
      expect(signedPercent(PriceRatio.fromJson(ratioJson(0))), '0.00 %');
      expect(plainPercent(PriceRatio.fromJson(ratioJson(6000))), '60.00 %');
    });

    test('directions are up, down and flat', () {
      expect(
        directionOf(PriceRatio.fromJson(ratioJson(1))),
        ChangeDirection.up,
      );
      expect(
        directionOf(PriceRatio.fromJson(ratioJson(-1))),
        ChangeDirection.down,
      );
    });
  });

  group('exact amounts', () {
    test('a rounded per-unit price shows its exact value', () {
      final PriceExactAmount a = PriceExactAmount.fromJson(
        exactJson('54.67', decimal: '54.666667'),
      );
      expect(perUnitText(l10n, a, 'L', locale: 'en'), '₹54.67/L');
      expect(exactText(a), '54.666667 INR');
    });

    test('an exact per-unit price has nothing to show', () {
      final PriceExactAmount a = PriceExactAmount.fromJson(exactJson('48.00'));
      expect(exactText(a), isNull);
    });

    test('the formula uses only the stored values', () {
      final PricePoint p = PricePoint.fromJson(pointJson());
      expect(
        perUnitFormula(l10n, p, 'L', locale: 'en'),
        '₹164.00 ÷ (2 × 1.5 L × 1) = ₹164.00 ÷ 3 L = 54.666667 → ₹54.67/L',
      );
    });

    test('units outside the metric symbols are words', () {
      expect(
        perUnitText(
          l10n,
          PriceExactAmount.fromJson(exactJson('250.00')),
          'visit',
          locale: 'en',
        ),
        '₹250.00/visit',
      );
    });
  });

  test('pack units stay in the product unit dimension', () {
    expect(packUnitsFor('kg'), <String>['g', 'kg']);
    expect(packUnitsFor('ml'), <String>['ml', 'L']);
    expect(packUnitsFor('visit'), <String>['visit']);
  });

  test('quantities follow the contract pattern and must be above 0', () {
    expect(isPositiveQuantity('1.5'), isTrue);
    expect(isPositiveQuantity('0.001'), isTrue);
    expect(isPositiveQuantity('0'), isFalse);
    expect(isPositiveQuantity('0.000'), isFalse);
    expect(isPositiveQuantity('1.2345'), isFalse);
    expect(isPositiveQuantity('1,5'), isFalse);
  });

  test('products are grouped in server order, ungrouped last', () {
    final List<({String? group, List<TrackedProduct> products})> g =
        groupProducts(<TrackedProduct>[
          product(id: 'a', group: 'Milk'),
          product(id: 'b', group: null, name: 'Haircut'),
          product(id: 'c', group: 'Milk', name: 'Mother Dairy'),
          product(id: 'd', group: 'Rice', name: 'Basmati'),
        ]);
    expect(g.map((e) => e.group), <String?>['Milk', 'Rice', null]);
    expect(g.first.products.map((TrackedProduct p) => p.id), <String>[
      'a',
      'c',
    ]);
  });

  group('codes', () {
    String? text(String code, [Map<String, String>? params]) =>
        priceBookDetailMessage(
          l10n,
          Detail(code: code, message: 'm', params: params),
        );

    test('every Price Book code has words', () {
      for (final String code in <String>[
        'product_name_taken',
        'price_already_added',
        'product_archived',
        'product_not_archived',
        'linked_to_transaction',
        'fuel_unit',
        'unit_dimension',
        'unit_locked',
        'fuel_has_fills',
        'basket_empty',
        'snapshot_exists',
        'vehicle_ended',
        'vehicle_needs_km',
        'not_fuel',
        'fuel_vehicle_required',
        'odometer_out_of_order',
      ]) {
        expect(text(code), isNotNull, reason: code);
      }
      expect(text('something_else'), isNull);
    });

    test('unit_locked names the unit', () {
      expect(text('unit_locked', <String, String>{'unit': 'L'}), contains('L'));
    });

    test('the shared detail table reaches the Price Book codes', () {
      expect(
        detailMessage(
          l10n,
          const Detail(code: 'odometer_out_of_order', message: 'm'),
        ),
        l10n.pbErrOdometerOrder,
      );
    });

    test('fair-use caps say which records', () {
      expect(
        priceBookLimitMessage(
          l10n,
          const Detail(
            code: 'record_limit_reached',
            message: 'm',
            params: <String, String>{
              'resource': 'tracked_products',
              'limit': '500',
            },
          ),
        ),
        'You can track up to 500 products.',
      );
      expect(
        priceBookLimitMessage(
          l10n,
          const Detail(code: 'record_limit_reached', message: 'm'),
        ),
        isNull,
      );
    });
  });
}

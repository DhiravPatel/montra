import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/price_book/data/price_book_api.dart';

import 'finance_fakes.dart';

/// Price Book API mock.
class MockPriceBookApi extends Mock implements PriceBookApi {}

/// Registers fallback values for the Price Book inputs.
void registerPriceBookFallbacks() {
  registerFallbackValue(
    const TrackedProductInput(
      name: 'x',
      unit: TrackedProductInputUnit.piece,
      defaultPackSize: '1',
    ),
  );
  registerFallbackValue(
    const TrackedProductUpdate(
      version: 1,
      name: 'x',
      unit: TrackedProductUpdateUnit.piece,
      defaultPackSize: '1',
    ),
  );
  registerFallbackValue(const PricePointInput());
  registerFallbackValue(const PricePointUpdate(version: 1));
  registerFallbackValue(
    const FuelFillInput(litres: '1', odometerKm: 1, fullTank: true),
  );
  registerFallbackValue(
    const ReceiptPricePointsInput(items: <ReceiptPricePointInput>[]),
  );
  registerFallbackValue(
    const InflationBenchmarkInput(version: 0, label: 'x', rate: '1'),
  );
  registerFallbackValue(
    const PriceBookSettingsInput(
      version: 0,
      hintThresholdPct: 15,
      hintInsights: true,
    ),
  );
}

/// A `PriceExactAmount`: [rounded] in major units; [decimal] the exact
/// value (6 decimals) when it was rounded.
Map<String, Object?> exactJson(
  String rounded, {
  String? decimal,
  String currency = 'INR',
}) => <String, Object?>{
  'rounded': moneyJson(rounded, currency: currency),
  'numerator': '1',
  'denominator': decimal == null ? '1' : '3',
  'exact': decimal == null,
  'decimal': decimal ?? '${rounded}0000',
};

/// A `PriceRatio` from basis points.
Map<String, Object?> ratioJson(int bp) {
  final String sign = bp < 0 ? '-' : '';
  final int a = bp.abs();
  return <String, Object?>{
    'basis_points': bp,
    'numerator': '$bp',
    'denominator': '10000',
    'percent': '$sign${a ~/ 100}.${(a % 100).toString().padLeft(2, '0')}',
  };
}

/// A `PricePackSize`.
Map<String, Object?> packJson(String size, String unit) => <String, Object?>{
  'size': size,
  'unit': unit,
};

/// A `UsualPrice` that triggered: usual ₹54.00/L, this +11.11 %.
Map<String, Object?> usualJson({bool triggered = true}) => <String, Object?>{
  'triggered': triggered,
  'threshold_pct': 10,
  'usual': exactJson('54.00'),
  'change': ratioJson(triggered ? 1111 : 200),
  'basis': <Object?>[
    for (final (String id, String on, String price)
        in <(String, String, String)>[
          ('pt-a', '2026-08-01', '52.00'),
          ('pt-b', '2026-09-01', '54.00'),
          ('pt-c', '2026-10-01', '56.00'),
        ])
      <String, Object?>{
        'point_id': id,
        'observed_on': on,
        'per_unit': moneyJson(price),
        'store': 'Fresh Mart',
      },
  ],
};

/// A `PricePoint`: 2 × 1.5 L for ₹164.00 → ₹54.666667/L (₹54.67).
Map<String, Object?> pointJson({
  String id = 'pt-1',
  String kind = 'bought',
  Map<String, Object?>? usual,
  Map<String, Object?>? fuel,
  String source = 'manual',
  String? transactionId,
}) => <String, Object?>{
  'id': id,
  'product_id': 'prod-1',
  'kind': kind,
  'source': source,
  'observed_on': '2026-11-10',
  'store': <String, Object?>{'merchant_id': 'm-1', 'name': 'Fresh Mart'},
  'pack': packJson('1.5', 'L'),
  'quantity': '2',
  'paid': moneyJson('164.00'),
  'per_pack': exactJson('82.00'),
  'per_unit': exactJson('54.67', decimal: '54.666667'),
  'total_units': '3',
  'unit_factor': '1',
  'usual': ?usual,
  'fuel': ?fuel,
  'transaction_id': ?transactionId,
  'version': 1,
  'created_at': '2026-11-10T10:00:00Z',
  'updated_at': '2026-11-10T10:00:00Z',
};

/// A `TrackedProduct` list item.
Map<String, Object?> productJson({
  String id = 'prod-1',
  String name = 'Amul Taaza milk',
  String? group = 'Milk',
  String unit = 'L',
  bool isFuel = false,
  bool withLatest = true,
  List<String> flags = const <String>['shrinkflation'],
  bool archived = false,
}) => <String, Object?>{
  'id': id,
  'name': name,
  'group': ?group,
  'unit': unit,
  'default_pack': packJson('500', 'ml'),
  'is_fuel': isFuel,
  'archived': archived,
  'capture_rules': <Object?>[],
  'currencies': <String>['INR'],
  'flags': flags,
  'point_count': 6,
  'unit_locked': true,
  'latest': withLatest
      ? <String, Object?>{
          'point_id': 'pt-1',
          'kind': 'bought',
          'observed_on': '2026-11-10',
          'per_unit': exactJson('54.67', decimal: '54.666667'),
          'store': <String, Object?>{'name': 'Fresh Mart'},
        }
      : null,
  'change_12m': withLatest
      ? <String, Object?>{
          'currency': 'INR',
          'change': ratioJson(1250),
          'old_average': exactJson('48.00'),
          'new_average': exactJson('54.00'),
          'earlier_points': 4,
          'recent_points': 5,
        }
      : null,
  'version': 3,
  'created_at': '2026-01-01T10:00:00Z',
  'updated_at': '2026-11-10T10:00:00Z',
};

/// A `TrackedProduct`.
TrackedProduct product({
  String id = 'prod-1',
  String name = 'Amul Taaza milk',
  String? group = 'Milk',
  bool isFuel = false,
  bool withLatest = true,
}) => TrackedProduct.fromJson(
  productJson(
    id: id,
    name: name,
    group: group,
    isFuel: isFuel,
    withLatest: withLatest,
  ),
);

/// A `TrackedProductDetail` with one point (with its hint), a series with a
/// bought and a seen point, the cheapest store and a shrinkflation change.
Map<String, Object?> detailJson({
  List<Map<String, Object?>>? points,
  bool archived = false,
  bool isFuel = false,
  String? vehicleItemId,
  int version = 3,
  List<Map<String, Object?>>? series,
  List<Map<String, Object?>>? cheapest,
}) => <String, Object?>{
  ...productJson(archived: archived, isFuel: isFuel),
  'vehicle_item_id': ?vehicleItemId,
  'vehicle_name': vehicleItemId == null ? null : 'Activa',
  'version': version,
  'hint_threshold_pct': 10,
  'points': points ?? <Object?>[pointJson(usual: usualJson())],
  'series':
      series ??
      <Object?>[
        <String, Object?>{
          'currency': 'INR',
          'store': <String, Object?>{'name': 'Fresh Mart'},
          'points': <Object?>[
            <String, Object?>{
              'point_id': 'pt-0',
              'kind': 'seen',
              'observed_on': '2026-10-01',
              'per_unit': moneyJson('52.00'),
            },
            <String, Object?>{
              'point_id': 'pt-1',
              'kind': 'bought',
              'observed_on': '2026-11-10',
              'per_unit': moneyJson('54.67'),
            },
          ],
        },
      ],
  'changes': <Object?>[
    <String, Object?>{
      'currency': 'INR',
      'change': ratioJson(1250),
      'old_average': exactJson('48.00'),
      'new_average': exactJson('54.00'),
      'earlier_points': 4,
      'recent_points': 5,
    },
  ],
  'cheapest_90d':
      cheapest ??
      <Object?>[
        <String, Object?>{
          'currency': 'INR',
          'store': <String, Object?>{'name': 'Kirana Corner'},
          'per_unit': exactJson('50.00'),
          'observed_on': '2026-10-20',
          'point_id': 'pt-5',
          'considered': 4,
          'stores': 2,
        },
      ],
  'pack_changes': <Object?>[
    <String, Object?>{
      'currency': 'INR',
      'store': <String, Object?>{'name': 'Fresh Mart'},
      'from_point_id': 'pt-2',
      'to_point_id': 'pt-3',
      'from_on': '2026-06-01',
      'to_on': '2026-07-01',
      'from_pack': packJson('500', 'g'),
      'to_pack': packJson('450', 'g'),
      'from_per_pack': exactJson('60.00'),
      'to_per_pack': exactJson('60.00'),
      'per_pack_change': ratioJson(0),
      'per_unit_change': ratioJson(1111),
      'shrinkflation': true,
    },
  ],
};

/// A `TrackedProductDetail`.
TrackedProductDetail detail({
  List<Map<String, Object?>>? points,
  bool archived = false,
  bool isFuel = false,
  String? vehicleItemId,
  int version = 3,
  List<Map<String, Object?>>? series,
  List<Map<String, Object?>>? cheapest,
}) => TrackedProductDetail.fromJson(
  detailJson(
    points: points,
    archived: archived,
    isFuel: isFuel,
    vehicleItemId: vehicleItemId,
    version: version,
    series: series,
    cheapest: cheapest,
  ),
);

/// A `PricePointResult` for the default detail.
PricePointResult pointResult({Map<String, Object?>? usual}) =>
    PricePointResult.fromJson(<String, Object?>{
      'point': pointJson(usual: usual ?? usualJson()),
      'product': detailJson(),
    });

/// My inflation in INR: two products, rate +6.00 %, coverage 8.50 % (low).
MyInflation myInflation({bool empty = false}) =>
    MyInflation.fromJson(<String, Object?>{
      'as_of': '2026-11-17',
      'recent': <String, Object?>{'from': '2025-11-18', 'to': '2026-11-17'},
      'earlier': <String, Object?>{'from': '2024-11-18', 'to': '2025-11-17'},
      'benchmarks': <Object?>[],
      'not_in_basket': <Object?>[
        <String, Object?>{
          'product_id': 'prod-9',
          'name': 'Haircut',
          'reason': 'no_earlier_purchase',
        },
      ],
      'currencies': empty
          ? <Object?>[]
          : <Object?>[
              <String, Object?>{
                'currency': 'INR',
                'rate': ratioJson(600),
                'coverage': ratioJson(850),
                'low_coverage': true,
                'product_count': 2,
                'earlier_total': moneyJson('10000.00'),
                'recent_total': moneyJson('10600.00'),
                'spending': moneyJson('124705.88'),
                'benchmark': <String, Object?>{
                  'currency': 'INR',
                  'label': 'Official CPI',
                  'rate': ratioJson(540),
                  'version': 2,
                  'noted_on': '2026-11-12',
                },
                'rows': <Object?>[
                  <String, Object?>{
                    'product_id': 'prod-1',
                    'name': 'Amul Taaza milk',
                    'group': 'Milk',
                    'unit': 'L',
                    'earlier_spend': moneyJson('6000.00'),
                    'recent_spend': moneyJson('6600.00'),
                    'weight': ratioJson(6000),
                    'old_average': exactJson('48.00'),
                    'new_average': exactJson('54.67', decimal: '54.666667'),
                    'change': ratioJson(1389),
                    'contribution': ratioJson(833),
                    'earlier_points': 12,
                    'recent_points': 12,
                  },
                  <String, Object?>{
                    'product_id': 'prod-2',
                    'name': 'Basmati rice',
                    'unit': 'kg',
                    'earlier_spend': moneyJson('4000.00'),
                    'recent_spend': moneyJson('4000.00'),
                    'weight': ratioJson(4000),
                    'old_average': exactJson('100.00'),
                    'new_average': exactJson('94.17'),
                    'change': ratioJson(-583),
                    'contribution': ratioJson(-233),
                    'earlier_points': 3,
                    'recent_points': 3,
                  },
                ],
              },
            ],
    });

/// A fuel fill-up point.
Map<String, Object?> fillJson({
  required String id,
  required String on,
  required int odometer,
  bool full = true,
}) => <String, Object?>{
  ...pointJson(id: id, source: 'fuel'),
  'observed_on': on,
  'pack': packJson('5.2', 'L'),
  'quantity': '1',
  'paid': moneyJson('530.00'),
  'fuel': <String, Object?>{
    'odometer_km': odometer,
    'full_tank': full,
    'vehicle_item_id': 'veh-1',
  },
};

/// A vehicle's fuel: one full-to-full segment (carrying a partial fill)
/// and one fill waiting for the next full tank.
VehicleFuel vehicleFuel({bool segments = true}) =>
    VehicleFuel.fromJson(<String, Object?>{
      'vehicle': <String, Object?>{
        'item_id': 'veh-1',
        'name': 'Activa',
        'status': 'owned',
        'usage_unit': 'km',
        'eligible': true,
        'fills': 4,
        'fuel_products': <String>['prod-f'],
      },
      'distance_km': segments ? 410 : 0,
      'litres': segments ? '9.800' : '0',
      'km_per_litre': segments
          ? <String, Object?>{
              'numerator': '410',
              'denominator': '9.8',
              'value': '41.84',
            }
          : null,
      'cost_per_km': segments
          ? <Object?>[
              <String, Object?>{
                'currency': 'INR',
                'distance_km': 410,
                'cost': exactJson('1012.00'),
                'cost_per_km': exactJson('2.47', decimal: '2.468293'),
              },
            ]
          : <Object?>[],
      'segments': segments
          ? <Object?>[
              <String, Object?>{
                'from_point_id': 'f-1',
                'to_point_id': 'f-3',
                'from_on': '2026-10-01',
                'to_on': '2026-10-20',
                'from_km': 12000,
                'to_km': 12410,
                'distance_km': 410,
                'litres': '9.800',
                'km_per_litre': <String, Object?>{
                  'numerator': '410',
                  'denominator': '9.8',
                  'value': '41.84',
                },
                'cost': exactJson('1012.00'),
                'cost_per_km': exactJson('2.47', decimal: '2.468293'),
                'mixed_currency': false,
                'point_ids': <String>['f-2', 'f-3'],
              },
            ]
          : <Object?>[],
      'pending_point_ids': <String>['f-4'],
      'monthly': <Object?>[
        <String, Object?>{
          'month': '2026-10',
          'spent': moneyJson('1542.00'),
          'litres': '15.000',
          'fills': 3,
        },
      ],
      'fills': <Object?>[
        fillJson(id: 'f-4', on: '2026-11-02', odometer: 12600, full: false),
        fillJson(id: 'f-3', on: '2026-10-20', odometer: 12410),
      ],
    });

/// The hint settings.
PriceBookSettings priceBookSettings({int version = 0, int threshold = 15}) =>
    PriceBookSettings.fromJson(<String, Object?>{
      'version': version,
      'hint_threshold_pct': threshold,
      'hint_insights': true,
    });

/// Suggestions for receipt [receiptId]: one matched line, one unmatched
/// line ([trackLineId]) with "Track this product", and with [fillUp] a
/// fuel line that must be recorded as a fill-up.
PriceReceiptSuggestions receiptSuggestions({
  int found = 1,
  String receiptId = 'rcpt-1',
  String trackLineId = 'li-2',
  bool fillUp = false,
}) => PriceReceiptSuggestions.fromJson(<String, Object?>{
  'receipt_id': receiptId,
  'receipt_date': '2026-11-15',
  'currency': 'INR',
  'store': <String, Object?>{'merchant_id': 'm-1', 'name': 'Fresh Mart'},
  'found_count': found,
  'added_count': 0,
  'lines': <Object?>[
    <String, Object?>{
      'line_item_id': 'li-1',
      'position': 1,
      'description': 'TAAZA 500ML',
      'paid': moneyJson('54.00'),
      'quantity': '2',
      'matches': found == 0
          ? <Object?>[]
          : <Object?>[
              <String, Object?>{
                'product_id': 'prod-1',
                'name': 'Amul Taaza milk',
                'unit': 'L',
                'match_type': 'contains',
                'pattern': 'TAAZA',
                'pack': packJson('500', 'ml'),
                'quantity': '2',
                'already_added': false,
                'archived': false,
                'fill_up_required': false,
                'preview_per_unit': exactJson('54.00'),
              },
            ],
    },
    if (fillUp)
      <String, Object?>{
        'line_item_id': 'li-3',
        'position': 3,
        'description': 'PETROL',
        'paid': moneyJson('1000.00'),
        'quantity': '1',
        'matches': <Object?>[
          <String, Object?>{
            'product_id': 'prod-fuel',
            'name': 'Petrol',
            'unit': 'L',
            'match_type': 'contains',
            'pattern': 'PETROL',
            'pack': packJson('1', 'L'),
            'quantity': '1',
            'already_added': false,
            'archived': false,
            'fill_up_required': true,
          },
        ],
      },
    <String, Object?>{
      'line_item_id': trackLineId,
      'position': 2,
      'description': 'BREAD',
      'paid': moneyJson('40.00'),
      'matches': <Object?>[],
      'track': <String, Object?>{
        'name': 'BREAD',
        'capture_rule': <String, Object?>{
          'match_type': 'equals',
          'pattern': 'BREAD',
          'merchant_ids': <String>['m-1'],
        },
      },
    },
  ],
});

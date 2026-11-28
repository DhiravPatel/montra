import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';

import 'finance_fakes.dart';

/// Things I Own API mock.
class MockThingsIOwnApi extends Mock implements ThingsIOwnApi {}

/// Registers fallback values for the Things I Own inputs.
void registerThingsIOwnFallbacks() {
  registerFallbackValue(const OwnedItemInput());
  registerFallbackValue(const OwnedItemPatch(version: 1));
  registerFallbackValue(
    const OwnedEndInput(version: 1, kind: OwnedEndInputKind.givenAway),
  );
  registerFallbackValue(
    const OwnedClaimPackInput(parts: <OwnedClaimPackInputPartsItem>[]),
  );
  registerFallbackValue(
    const InventoryExportInput(format: InventoryExportInputFormat.pdf),
  );
  registerFallbackValue(
    const OwnershipSettingsInput(
      version: 1,
      promptEnabled: true,
      promptThreshold: '5000.00',
      categoryRule: OwnershipSettingsInputCategoryRule.defaultNames,
    ),
  );
  registerFallbackValue(const OwnedCheckInInput());
  registerFallbackValue(const OwnedReadingInput(reading: 1));
  registerFallbackValue(
    const WishlistReviewInput(
      version: 1,
      answer: WishlistReviewInputAnswer.meh,
    ),
  );
  registerFallbackValue(
    const OwnedCoverageWrite(
      version: 1,
      kind: OwnedCoverageWriteKind.insurance,
      provider: 'x',
      endsOn: '2027-01-01',
    ),
  );
}

/// An `OwnedValue` JSON object.
Map<String, Object?> ownedValueJson({
  String amount = '60000.00',
  String currency = 'INR',
  String basis = 'purchase',
  bool estimated = false,
}) => <String, Object?>{
  'amount': moneyJson(amount, currency: currency),
  'basis': basis,
  'estimated': estimated,
};

/// An `OwnedItem` JSON object: a phone bought on 1 Nov 2026, in warranty.
Map<String, Object?> ownedItemJson({
  String id = 'own-1',
  String name = 'Pixel phone',
  String status = 'owned',
  String price = '60000.00',
  List<String> badges = const <String>['returnable', 'in_warranty'],
  String? model = 'GX7',
  String? room = 'Bedroom',
  bool serviceDue = false,
  Map<String, Object?>? value,
  List<String> warnings = const <String>[],
  int accessoryCount = 0,
  String? parentItemId,
  int version = 3,
}) => <String, Object?>{
  'id': id,
  'name': name,
  'status': status,
  'accessory_count': accessoryCount,
  'parent_item_id': ?parentItemId,
  'source': 'manual',
  'price': moneyJson(price),
  'purchased_on': '2026-11-01',
  'badges': badges,
  'model': ?model,
  'room': ?room,
  'service_due': serviceDue,
  'value': value ?? ownedValueJson(amount: price),
  'warnings': warnings,
  'version': version,
  'created_at': '2026-11-01T10:00:00Z',
  'updated_at': '2026-11-01T10:00:00Z',
};

/// An `OwnedItem`.
OwnedItem ownedItem({
  String id = 'own-1',
  String name = 'Pixel phone',
  String status = 'owned',
  int accessoryCount = 0,
  String? parentItemId,
  int version = 3,
}) => OwnedItem.fromJson(
  ownedItemJson(
    id: id,
    name: name,
    status: status,
    accessoryCount: accessoryCount,
    parentItemId: parentItemId,
    version: version,
  ),
);

/// An `OwnedItemRef` JSON object (an accessory, parent or replacement).
Map<String, Object?> ownedRefJson({
  String id = 'own-2',
  String name = 'Phone case',
  String status = 'owned',
  String price = '800.00',
  int version = 5,
}) => <String, Object?>{
  'id': id,
  'name': name,
  'status': status,
  'price': moneyJson(price),
  'version': version,
};

/// An `OwnedItemDetail` JSON object with an itemized cost of ownership in
/// INR and USD, a cost per use from estimated uses, and a depreciated
/// (estimated) value.
Map<String, Object?> ownedDetailJson({
  String id = 'own-1',
  String name = 'Pixel phone',
  String status = 'owned',
  int version = 3,
  bool withCostPerUse = true,
  bool estimatedUses = true,
  bool estimatedValue = true,
  Map<String, Object?>? wishlist,
  Map<String, Object?>? checkItNow,
  List<Map<String, Object?>> claims = const <Map<String, Object?>>[],
  List<Map<String, Object?>> claimPacks = const <Map<String, Object?>>[],
  Map<String, Object?>? loan,
  Map<String, Object?>? disposal,
  List<Map<String, Object?>> accessories = const <Map<String, Object?>>[],
  Map<String, Object?>? parent,
  Map<String, Object?>? usageSettings,
}) => <String, Object?>{
  ...ownedItemJson(
    id: id,
    name: name,
    status: status,
    accessoryCount: accessories.length,
    parentItemId: parent?['id'] as String?,
  ),
  'version': version,
  'value': ownedValueJson(
    amount: '45000.00',
    basis: estimatedValue ? 'depreciated' : 'purchase',
    estimated: estimatedValue,
  ),
  'serial_number': 'SN-12345',
  'seller_name': 'Phone Mart',
  'warranty': <String, Object?>{
    'months': 12,
    'start_on': '2026-11-01',
    'ends_on': '2027-11-01',
    'starts': 'purchase',
  },
  'return_window_days': 10,
  'return_closes_on': '2026-11-11',
  'check_ins': 0,
  'accessories': accessories,
  'parent': ?parent,
  'coverages': <Object?>[
    <String, Object?>{
      'id': 'cov-1',
      'kind': 'insurance',
      'provider': 'SafeCover',
      'ends_on': '2027-10-31',
      'policy_ref_label': '4321',
      'cost': moneyJson('25.00', currency: 'USD'),
      'active': true,
      'version': 1,
    },
  ],
  'documents': <Object?>[],
  'schedules': <Object?>[],
  'services': <Object?>[
    <String, Object?>{
      'id': 'svc-1',
      'kind': 'repair',
      'serviced_on': '2026-11-10',
      'provider': 'Fixit',
      'cost': moneyJson('1500.00'),
      'under_warranty': false,
      'voided': false,
      'created_at': '2026-11-10T10:00:00Z',
    },
  ],
  'usage': <Object?>[],
  'claims': claims,
  'claim_packs': claimPacks,
  'timeline': <Object?>[
    <String, Object?>{
      'on': '2026-11-10',
      'kind': 'service',
      'service_kind': 'repair',
    },
    <String, Object?>{'on': '2026-11-01', 'kind': 'purchased'},
  ],
  'cost_of_ownership': <Object?>[
    <String, Object?>{
      'currency': 'INR',
      'parts': <Object?>[
        <String, Object?>{
          'kind': 'purchase',
          'on': '2026-11-01',
          'amount': moneyJson('60000.00'),
        },
        <String, Object?>{
          'kind': 'service',
          'detail': 'repair',
          'on': '2026-11-10',
          'amount': moneyJson('1500.00'),
        },
      ],
      'total': moneyJson('61500.00'),
    },
    <String, Object?>{
      'currency': 'USD',
      'parts': <Object?>[
        <String, Object?>{
          'kind': 'insurance',
          'detail': 'SafeCover',
          'on': '2026-11-02',
          'amount': moneyJson('25.00', currency: 'USD'),
        },
      ],
      'total': moneyJson('25.00', currency: 'USD'),
    },
  ],
  'usage_settings': ?usageSettings,
  if (withCostPerUse && usageSettings == null)
    'usage_settings': estimatedUses
        ? <String, Object?>{
            'method': 'estimated',
            'estimate_count': 5,
            'estimate_period': 'week',
          }
        : <String, Object?>{'method': 'check_ins'},
  if (withCostPerUse)
    'cost_per_use': <String, Object?>{
      'method': estimatedUses ? 'estimated' : 'check_ins',
      'unit': 'use',
      'estimated': estimatedUses,
      'uses': 40,
      'cost': moneyJson('61500.00'),
      'per_use': moneyJson('1537.50'),
      'first_month': <String, Object?>{
        'month': '2026-11',
        'cost': moneyJson('61500.00'),
        'uses': 2,
        'per_use': moneyJson('30750.00'),
      },
      'curve': <Object?>[
        <String, Object?>{
          'month': '2026-11',
          'cost': moneyJson('61500.00'),
          'uses': 2,
          'per_use': moneyJson('30750.00'),
        },
        <String, Object?>{
          'month': '2026-12',
          'cost': moneyJson('61500.00'),
          'uses': 40,
          'per_use': moneyJson('1537.50'),
        },
      ],
      'excluded_currencies': <String>['USD'],
    },
  'wishlist': ?wishlist,
  'check_it_now': ?checkItNow,
  'loan': ?loan,
  'disposal': ?disposal,
};

/// An `OwnedItemDetail`.
OwnedItemDetail ownedDetail({
  String id = 'own-1',
  String name = 'Pixel phone',
  String status = 'owned',
  int version = 3,
  bool withCostPerUse = true,
  bool estimatedUses = true,
  bool estimatedValue = true,
  Map<String, Object?>? wishlist,
  Map<String, Object?>? checkItNow,
  List<Map<String, Object?>> claims = const <Map<String, Object?>>[],
  List<Map<String, Object?>> claimPacks = const <Map<String, Object?>>[],
  Map<String, Object?>? loan,
  Map<String, Object?>? disposal,
  List<Map<String, Object?>> accessories = const <Map<String, Object?>>[],
  Map<String, Object?>? parent,
  Map<String, Object?>? usageSettings,
}) => OwnedItemDetail.fromJson(
  ownedDetailJson(
    name: name,
    accessories: accessories,
    parent: parent,
    usageSettings: usageSettings,
    id: id,
    status: status,
    version: version,
    withCostPerUse: withCostPerUse,
    estimatedUses: estimatedUses,
    estimatedValue: estimatedValue,
    wishlist: wishlist,
    checkItNow: checkItNow,
    claims: claims,
    claimPacks: claimPacks,
    loan: loan,
    disposal: disposal,
  ),
);

/// An `OwnedClaimPack` JSON object (no link: packs are private).
Map<String, Object?> claimPackJson({
  String id = 'pack-1',
  bool expired = false,
}) => <String, Object?>{
  'id': id,
  'parts': <String>['invoice', 'serial'],
  'file_id': 'file-pack',
  'size_bytes': 20480,
  'expired': expired,
  'expires_at': '2026-11-24T10:00:00Z',
  'created_at': '2026-11-17T10:00:00Z',
};

/// An `OwnedClaim` JSON object.
Map<String, Object?> claimJson({String status = 'open'}) => <String, Object?>{
  'id': 'claim-1',
  'kind': 'warranty',
  'status': status,
  'opened_on': '2026-11-15',
  'reference_label': 'SR-88',
  'issue_description': 'Screen flickers',
  'version': 1,
  'created_at': '2026-11-15T10:00:00Z',
};

/// An `OwnedItemPrefill` from an expense with another item already on it.
OwnedItemPrefill prefillFromTransaction() =>
    OwnedItemPrefill.fromJson(<String, Object?>{
      'transaction_id': 'tx-1',
      'name': 'Air conditioner',
      'seller_name': 'Cool Store',
      'purchased_on': '2026-11-03',
      'price': moneyJson('40000.00'),
      'transaction_amount': moneyJson('45000.00'),
      'shares_used': moneyJson('5000.00'),
      'existing_items': <Object?>[
        <String, Object?>{
          'id': 'own-9',
          'name': 'Stabilizer',
          'status': 'owned',
          'price': moneyJson('5000.00'),
          'version': 1,
        },
      ],
      'invoice_file_ids': <String>['file-a', 'file-b'],
    });

/// An `Inventory` grouped by room with INR (estimated) and USD totals.
Inventory inventory({int count = 2}) => Inventory.fromJson(<String, Object?>{
  'count': count,
  'group_by': 'room',
  'valuation': 'value',
  'totals': count == 0
      ? <Object?>[]
      : <Object?>[
          <String, Object?>{'value': moneyJson('45000.00'), 'estimated': true},
          <String, Object?>{
            'value': moneyJson('300.00', currency: 'USD'),
            'estimated': false,
          },
        ],
  'groups': count == 0
      ? <Object?>[]
      : <Object?>[
          <String, Object?>{
            'key': 'Bedroom',
            'label': 'Bedroom',
            'count': 2,
            'totals': <Object?>[
              <String, Object?>{
                'value': moneyJson('45000.00'),
                'estimated': true,
              },
            ],
            'items': <Object?>[
              <String, Object?>{
                'id': 'own-1',
                'name': 'Pixel phone',
                'model': 'GX7',
                'serial_number': 'SN-12345',
                'purchased_on': '2026-11-01',
                'status': 'owned',
                'value': ownedValueJson(
                  amount: '45000.00',
                  basis: 'depreciated',
                  estimated: true,
                ),
              },
              <String, Object?>{
                'id': 'own-2',
                'name': 'Camera',
                'purchased_on': '2026-10-01',
                'status': 'lent',
                'value': ownedValueJson(amount: '300.00', currency: 'USD'),
              },
            ],
          },
        ],
});

/// `OwnershipSettings` (default category names, prompt from ₹5,000).
OwnershipSettings ownershipSettings({int version = 1}) =>
    OwnershipSettings.fromJson(<String, Object?>{
      'prompt_enabled': true,
      'prompt_threshold': moneyJson('5000.00'),
      'category_rule': 'default_names',
      'category_ids': <String>[],
      'default_categories': <String>[
        'Electronics',
        'Appliances',
        'Furniture',
        'Vehicles',
      ],
      'version': version,
    });

/// An `OwnershipSummary`.
OwnershipSummary ownershipSummary({int active = 3}) =>
    OwnershipSummary.fromJson(<String, Object?>{
      'active': active,
      'lent': active == 0 ? 0 : 1,
      'in_repair': 0,
      'returnable': active == 0 ? 0 : 1,
      'coverage_ending': active == 0
          ? <Object?>[]
          : <Object?>[
              <String, Object?>{
                'item_id': 'own-1',
                'name': 'Pixel phone',
                'kind': 'return_window_end',
                'on': '2026-11-20',
              },
            ],
      'service_due': active == 0
          ? <Object?>[]
          : <Object?>[
              <String, Object?>{
                'item_id': 'own-2',
                'name': 'Split AC',
                'kind': 'service_due',
              },
            ],
    });

/// A `TrackPrompt`.
TrackPrompt trackPrompt({bool show = true, String reason = 'eligible'}) =>
    TrackPrompt.fromJson(<String, Object?>{
      'show': show,
      'reason': reason,
      'category_name': 'Electronics',
      'threshold': moneyJson('5000.00'),
      'existing_items': <Object?>[],
    });

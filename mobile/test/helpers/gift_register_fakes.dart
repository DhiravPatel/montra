import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/gift_register/data/gift_register_api.dart';

import 'finance_fakes.dart';

/// Gift Register API mock.
class MockGiftRegisterApi extends Mock implements GiftRegisterApi {}

/// Registers fallback values for the Gift Register inputs.
void registerGiftFallbacks() {
  registerFallbackValue(const GiftEnvelopeInput(amount: '1'));
  registerFallbackValue(const GiftMarkGivenInput(version: 1));
  registerFallbackValue(
    const GiftInput(amount: '1', direction: GiftInputDirection.given),
  );
  registerFallbackValue(const GiftFamilyInput(name: 'x'));
  registerFallbackValue(const GiftFamilyPatch(version: 1));
  registerFallbackValue(const GiftEventPatch(version: 1));
  registerFallbackValue(const GiftCountInput());
  registerFallbackValue(
    const GiftDepositInput(splits: <GiftDepositSplitInput>[]),
  );
  registerFallbackValue(const GiftRegisterPatch(version: 1));
  registerFallbackValue(const GiftPatch(version: 1));
  registerFallbackValue(const GiftVoidInput(version: 1));
  registerFallbackValue(const GiftCoEditorInput(userId: 'x', version: 1));
  registerFallbackValue(
    const GiftEventInput(
      eventDate: '2026-12-12',
      eventType: GiftEventInputEventType.wedding,
      side: GiftEventInputSide.theirs,
      title: 'x',
    ),
  );
}

/// A pending co-editor invitation the owner sent to [name]
/// (`GiftRegister.invitation`).
Map<String, Object?> ownerInvitationJson({String name = 'Ravi'}) =>
    <String, Object?>{
      'id': 'inv-1',
      'invitee': <String, Object?>{'user_id': 'user-2', 'display_name': name},
      'invited_at': '2026-11-10T09:00:00Z',
    };

/// An invitation to co-edit [owner]'s register (the invitee's inbox).
Map<String, Object?> giftInvitationJson({
  String id = 'inv-1',
  String registerId = 'reg-2',
  String owner = 'Asha',
  String status = 'pending',
}) => <String, Object?>{
  'id': id,
  'register_id': registerId,
  'owner': <String, Object?>{'user_id': 'user-3', 'display_name': owner},
  'status': status,
  'invited_at': '2026-11-10T09:00:00Z',
};

/// A `GiftAddedBy` JSON object.
Map<String, Object?> addedByJson({String kind = 'you', String? name}) =>
    <String, Object?>{
      'kind': kind,
      if (kind != 'former_editor') 'user_id': 'user-1',
      'display_name': ?name,
    };

/// A `GiftRegister` JSON object (INR, last received + 10 %, rounding on).
Map<String, Object?> giftRegisterJson({
  String role = 'owner',
  Map<String, Object?>? coEditor,
  Map<String, Object?>? invitation,
  int version = 1,
  String id = 'reg-1',
}) => <String, Object?>{
  'id': id,
  'role': role,
  'owner': <String, Object?>{'user_id': 'user-1', 'display_name': 'Asha'},
  'co_editor': ?coEditor,
  'invitation': ?invitation,
  'default_currency': 'INR',
  'rule': <String, Object?>{
    'kind': 'last_plus_percent',
    'percent': 10,
    'shagun_rounding': true,
  },
  'relation_amounts': <Object?>[
    <String, Object?>{'relation': 'relative', 'amount': moneyJson('2101.00')},
  ],
  'family_count': 3,
  'gift_count': 7,
  'max_families': 2000,
  'max_gifts': 5000,
  'notice': 'This is a record, not money owed.',
  'notice_code': 'record_not_money_owed',
  'version': version,
  'created_at': '2026-11-01T00:00:00Z',
  'updated_at': '2026-11-01T00:00:00Z',
};

/// A `GiftFamily` JSON object.
Map<String, Object?> giftFamilyJson({
  String id = 'fam-1',
  String name = 'Sharma family',
  String? relation = 'relative',
  String? city = 'Jaipur',
  int giftCount = 3,
}) => <String, Object?>{
  'id': id,
  'register_id': 'reg-1',
  'name': name,
  'relation': ?relation,
  'city': ?city,
  'members': <Object?>[],
  'status': 'active',
  'gift_count': giftCount,
  'added_by': addedByJson(),
  'version': 1,
  'created_at': '2026-11-01T00:00:00Z',
  'updated_at': '2026-11-01T00:00:00Z',
};

/// A `GiftHistoryEntry` JSON object.
Map<String, Object?> historyJson({
  required String direction,
  required String amount,
  required String date,
  String? event,
}) => <String, Object?>{
  'gift_id': 'g-$direction-$amount',
  'direction': direction,
  'kind': 'cash',
  'amount': moneyJson(amount),
  'estimated': false,
  'date': date,
  'event_title': ?event,
};

/// The Sharma family's reciprocity (docs/PENDING_FEATURE.md §3.4 B).
Map<String, Object?> reciprocityJson() => <String, Object?>{
  'family_id': 'fam-1',
  'family_name': 'Sharma family',
  'received': <Object?>[
    historyJson(
      direction: 'received',
      amount: '1101.00',
      date: '2023-08-20',
      event: 'Housewarming',
    ),
    historyJson(
      direction: 'received',
      amount: '2101.00',
      date: '2021-02-14',
      event: 'Our wedding',
    ),
  ],
  'given': <Object?>[
    historyJson(
      direction: 'given',
      amount: '1001.00',
      date: '2022-05-01',
      event: "Ravi's mundan",
    ),
  ],
  'totals': <Object?>[
    <String, Object?>{
      'currency': 'INR',
      'given': <String, Object?>{
        'cash': moneyJson('1001.00'),
        'items_estimated': moneyJson('0.00'),
        'count': 1,
      },
      'received': <String, Object?>{
        'cash': moneyJson('3202.00'),
        'items_estimated': moneyJson('0.00'),
        'count': 2,
      },
    },
  ],
  'notice': 'This is a record, not money owed.',
  'notice_code': 'record_not_money_owed',
};

/// A `GiftSuggestion` JSON object: last received + 10 % with rounding
/// ([ruleSource] `event` when worked out with the event's own rule).
Map<String, Object?> suggestionJson({
  bool off = false,
  String ruleSource = 'register',
}) => off
    ? <String, Object?>{
        'available': false,
        'currency': 'INR',
        'rule': <String, Object?>{
          'kind': 'match_last',
          'percent': 0,
          'shagun_rounding': false,
        },
        'rule_source': 'register',
        'fallback': false,
        'rounded': false,
        'reason_code': 'suggestions_off',
        'steps': <Object?>[],
      }
    : <String, Object?>{
        'available': true,
        'amount': moneyJson('1201.00'),
        'currency': 'INR',
        'rule': <String, Object?>{
          'kind': 'last_plus_percent',
          'percent': 10,
          'shagun_rounding': true,
        },
        'rule_source': ruleSource,
        'basis': 'last_plus_percent',
        'fallback': false,
        'rounded': true,
        'steps': <Object?>[
          <String, Object?>{
            'code': 'last_received',
            'text': 'x',
            'amount': moneyJson('1101.00'),
            'date': '2023-08-20',
            'event_title': 'Housewarming',
          },
          <String, Object?>{
            'code': 'percent_added',
            'text': 'x',
            'percent': 10,
            'amount': moneyJson('1211.10'),
          },
          <String, Object?>{
            'code': 'shagun_rounding',
            'text': 'x',
            'from': moneyJson('1211.10'),
            'rounded_to': moneyJson('100.00'),
            'amount': moneyJson('1201.00'),
          },
          <String, Object?>{
            'code': 'result',
            'text': 'x',
            'amount': moneyJson('1201.00'),
          },
        ],
      };

/// A `GiftEvent` JSON object (their wedding, 12 Dec, planned ₹2,301).
Map<String, Object?> giftEventJson({
  String id = 'ev-1',
  String title = "Neha's wedding",
  String type = 'wedding',
  String side = 'theirs',
  String? planned = '2301.00',
  bool suggestions = true,
  int givenCount = 0,
  int receivedCount = 0,
  int version = 2,
}) => <String, Object?>{
  'id': id,
  'register_id': 'reg-1',
  'title': title,
  'event_type': type,
  'event_date': '2026-12-12',
  'side': side,
  if (side == 'theirs')
    'host_family': <String, Object?>{
      'id': 'fam-1',
      'name': 'Sharma family',
      'status': 'active',
    },
  'planned': ?(planned == null ? null : moneyJson(planned)),
  'suggestions_enabled': suggestions,
  'quiet': type == 'condolence',
  'when': 'upcoming',
  'days_from_today': 25,
  'given_count': givenCount,
  'received_count': receivedCount,
  'added_by': addedByJson(kind: 'co_editor', name: 'Ravi'),
  'version': version,
  'created_at': '2026-11-01T00:00:00Z',
  'updated_at': '2026-11-01T00:00:00Z',
};

/// A `GiftEventDetail` JSON object ([ruleOverride]: the event's own
/// suggestion rule).
Map<String, Object?> giftEventDetailJson({
  String type = 'wedding',
  String side = 'theirs',
  bool suggestionsOff = false,
  String? planned = '2301.00',
  List<Map<String, Object?>> gifts = const <Map<String, Object?>>[],
  Map<String, Object?>? ruleOverride,
  int version = 2,
}) => <String, Object?>{
  ...giftEventJson(
    type: type,
    side: side,
    planned: planned,
    suggestions: !suggestionsOff,
    version: version,
  ),
  'gifts': gifts,
  'totals': <Object?>[],
  if (side == 'theirs') 'reciprocity': reciprocityJson(),
  if (side == 'theirs')
    'suggestion': suggestionJson(
      off: suggestionsOff,
      ruleSource: ruleOverride == null ? 'register' : 'event',
    ),
  'rule_override': ?ruleOverride,
  'counts': <Object?>[],
};

/// A received envelope `Gift` JSON object; [voided] marks it entered by
/// mistake (with [voidReason]), [ownedItemId] links a Things I Own item and
/// [linkedTransactionId] one of the user's transactions.
Map<String, Object?> giftJson({
  String id = 'gift-1',
  String family = 'Sharma family',
  String familyId = 'fam-1',
  String amount = '1101.00',
  String currency = 'INR',
  String direction = 'received',
  int? envelope,
  String addedBy = 'you',
  bool voided = false,
  String? voidReason,
  String? ownedItemId,
  String? linkedTransactionId,
  String? note,
  Map<String, Object?>? event,
  int version = 1,
}) => <String, Object?>{
  'id': id,
  'register_id': 'reg-1',
  'direction': direction,
  'kind': 'cash',
  'amount': moneyJson(amount, currency: currency),
  'estimated': false,
  'gift_date': '2026-11-20',
  'envelope_number': ?envelope,
  'source': 'envelope',
  'family': <String, Object?>{
    'id': familyId,
    'name': family,
    'status': 'active',
  },
  'event': ?event,
  'note': ?note,
  'added_by': addedByJson(kind: addedBy),
  'owned_item_id': ?ownedItemId,
  'linked_transaction_id': ?linkedTransactionId,
  'voided': voided,
  if (voided) 'voided_at': '2026-11-21T10:00:00Z',
  if (voided) 'voided_by': addedByJson(),
  'void_reason': ?voidReason,
  'version': version,
  'created_at': '2026-11-20T10:00:00Z',
  'updated_at': '2026-11-20T10:00:00Z',
};

/// A saved envelope count of [currency] at [version] (entries vs counted).
Map<String, Object?> giftCountJson({
  String currency = 'INR',
  String entries = '1602.00',
  String counted = '1602.00',
  int version = 1,
}) => <String, Object?>{
  'currency': currency,
  'entries': moneyJson(entries, currency: currency),
  'entries_count': 2,
  'counted': moneyJson(counted, currency: currency),
  'difference': moneyJson('0.00', currency: currency),
  'status': entries == counted ? 'matched' : 'difference',
  'lines': <Object?>[],
  'counted_by': addedByJson(),
  'counted_at': '2026-11-20T12:00:00Z',
  'deposited': false,
  'deposit': <Object?>[],
  'version': version,
};

/// An empty envelope session for our event.
Map<String, Object?> giftSessionJson({
  List<Map<String, Object?>> entries = const <Map<String, Object?>>[],
  String cash = '0.00',
  int next = 1,
  List<Map<String, Object?>> counts = const <Map<String, Object?>>[],
}) => <String, Object?>{
  'event': giftEventJson(
    id: 'ev-ours',
    title: 'Our wedding',
    side: 'ours',
    planned: null,
  ),
  'entries': entries,
  'totals': entries.isEmpty
      ? <Object?>[]
      : <Object?>[
          <String, Object?>{
            'currency': 'INR',
            'cash': moneyJson(cash),
            'cash_count': entries.length,
            'items_estimated': moneyJson('0.00'),
            'item_count': 0,
          },
        ],
  'count': entries.length,
  'next_envelope_number': next,
  'counts': counts,
};

/// A season alert (a budget alert) at [threshold] % in INR.
Map<String, Object?> giftSeasonAlertJson({
  String id = 'alert-s1',
  int threshold = 80,
  String status = 'active',
  String? snoozedUntil,
}) => <String, Object?>{
  'id': id,
  'currency': 'INR',
  'threshold': threshold,
  'reached_at': '2026-11-15T00:00:00Z',
  'status': status,
  'snoozed_until': ?snoozedUntil,
};

/// A `GiftSeason` JSON object at 80 % of its INR budget.
Map<String, Object?> giftSeasonJson({List<Map<String, Object?>>? alerts}) =>
    <String, Object?>{
      'id': 'season-1',
      'register_id': 'reg-1',
      'name': 'Wedding season',
      'starts_on': '2026-11-01',
      'ends_on': '2027-02-28',
      'current': true,
      'budgets': <Object?>[moneyJson('10000.00')],
      'usage': <Object?>[
        <String, Object?>{
          'currency': 'INR',
          'budget': moneyJson('10000.00'),
          'given': moneyJson('5000.00'),
          'planned': moneyJson('3000.00'),
          'used': moneyJson('8000.00'),
          'remaining': moneyJson('2000.00'),
          'percent_bp': 8000,
          'reached': <Object?>[80],
        },
      ],
      'alerts': alerts ?? <Object?>[giftSeasonAlertJson()],
      'added_by': addedByJson(),
      'version': 1,
      'created_at': '2026-11-01T00:00:00Z',
      'updated_at': '2026-11-01T00:00:00Z',
    };

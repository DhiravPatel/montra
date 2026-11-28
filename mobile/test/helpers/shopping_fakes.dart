import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/shopping/data/shopping_api.dart';

/// Shopping Lists API mock.
class MockShoppingApi extends Mock implements ShoppingApi {}

/// IDs used by the Shopping Lists tests.
const String shopListId = 'a1a1a1a1-0000-4000-8000-000000000001';
const String shopMilk = 'a2a2a2a2-0000-4000-8000-000000000001';
const String shopBread = 'a2a2a2a2-0000-4000-8000-000000000002';
const String shopEggs = 'a2a2a2a2-0000-4000-8000-000000000003';
const String shopMe = 'user-1';
const String shopFriend = 'a3a3a3a3-0000-4000-8000-000000000001';

Map<String, Object?> _money(String amount, {String currency = 'INR'}) =>
    <String, Object?>{
      'amount': amount,
      'amount_minor': int.parse(amount.replaceAll('.', '')),
      'currency': currency,
    };

Map<String, Object?> _totals({
  int ticked = 1,
  String estimated = '177.50',
  String tickedSum = '45.50',
  String remaining = '132.00',
}) => <String, Object?>{
  'item_count': 3,
  'ticked_count': ticked,
  'estimated': _money(estimated),
  'items_without_estimate': 1,
  'ticked': _money(tickedSum),
  'ticked_without_estimate': 0,
  'remaining': _money(remaining),
  'remaining_without_estimate': 1,
};

Map<String, Object?> _lastPrice() => <String, Object?>{
  'amount': _money('132.00'),
  'source': 'last_price',
  'label_code': 'estimate_last_price',
  'price_date': '2026-11-11',
  'per_unit': _money('66.00'),
  'per_unit_decimal': '66.000000',
  'units': '2',
  'unit': 'L',
  'exact_decimal': '132.000000',
};

/// An item as JSON; [ticked] with [tickedBy] (a person JSON) when ticked.
Map<String, Object?> shopItemJson({
  String id = shopMilk,
  String name = 'Milk',
  bool ticked = false,
  Map<String, Object?>? tickedBy,
  bool linked = true,
}) => <String, Object?>{
  'id': id,
  'name': name,
  'quantity': '2',
  'unit': 'L',
  if (linked)
    'product': <String, Object?>{
      'mine': true,
      'id': 'prod-1',
      'name': 'Milk',
      'unit': 'L',
    },
  if (linked) 'estimate': _lastPrice(),
  if (linked) 'last_price': _lastPrice(),
  if (!linked) 'no_estimate_reason': 'not_linked',
  'ticked': ticked,
  if (ticked) 'ticked_at': '2026-11-21T06:00:00Z',
  'ticked_by': ?tickedBy,
  'version': 1,
  'created_at': '2026-11-21T06:00:00Z',
  'updated_at': '2026-11-21T06:00:00Z',
};

/// A list detail. [member] makes the caller a friend the list was shared
/// with; [milkTicked] ticks Milk by [milkTickedBy].
ShoppingListDetail shopDetail({
  bool member = false,
  bool milkTicked = false,
  Map<String, Object?>? milkTickedBy,
  String status = 'shopping',
  bool withBudget = true,
}) => ShoppingListDetail.fromJson(<String, Object?>{
  'list': <String, Object?>{
    'id': shopListId,
    'name': 'Weekly shop',
    'store': 'Fresh Mart',
    'currency': 'INR',
    'status': status,
    'is_usuals': false,
    'role': member ? 'member' : 'owner',
    'owner': member
        ? <String, Object?>{
            'user_id': shopFriend,
            'name': 'Meera',
            'kind': 'member',
          }
        : <String, Object?>{'user_id': shopMe, 'name': 'Asha', 'kind': 'you'},
    'shared': true,
    'people_count': 2,
    'totals': milkTicked
        ? _totals(ticked: 2, tickedSum: '177.50', remaining: '0.00')
        : _totals(),
    'version': 4,
    'created_at': '2026-11-21T06:00:00Z',
    'updated_at': '2026-11-21T06:00:00Z',
  },
  'items': <Object?>[
    shopItemJson(
      ticked: milkTicked,
      tickedBy: milkTicked ? milkTickedBy : null,
    ),
    <String, Object?>{
      ...shopItemJson(id: shopBread, name: 'Bread', linked: false),
      'no_estimate_reason': null,
      'estimate': <String, Object?>{
        'amount': _money('45.50'),
        'source': 'typed',
        'label_code': 'estimate_typed',
      },
      'ticked': true,
      'ticked_at': '2026-11-21T06:00:00Z',
      'ticked_by': <String, Object?>{
        'user_id': 'a3a3a3a3-0000-4000-8000-000000000009',
        'name': 'Ravi',
        'kind': 'former_member',
      },
    },
    shopItemJson(id: shopEggs, name: 'Eggs', linked: false),
  ],
  'people': <Object?>[
    <String, Object?>{
      'user_id': shopMe,
      'name': 'Asha',
      'role': member ? 'friend' : 'owner',
      'is_you': true,
    },
    <String, Object?>{
      'user_id': shopFriend,
      'name': 'Meera',
      'role': member ? 'owner' : 'friend',
      'is_you': false,
    },
  ],
  if (withBudget)
    'budget': <String, Object?>{
      'budget_id': 'budget-1',
      'name': 'Groceries',
      'status': 'active',
      'period_start': '2026-11-01',
      'period_end': '2026-11-30',
      'remaining': _money('6500.00'),
      'overspent': _money('0.00'),
      'same_currency': true,
    },
  'can': <String, Object?>{
    'edit_list': !member,
    'manage_members': !member,
    'edit_items': status == 'open' || status == 'shopping',
    'start': status == 'open',
    'reopen': status == 'shopping',
    'finish': status == 'open' || status == 'shopping',
    'leave': member,
    'carry_over': false,
  },
  'max_items': 200,
});

/// A tick answer.
ShoppingTickResult shopTickResult() =>
    ShoppingTickResult.fromJson(<String, Object?>{
      'item': shopItemJson(
        ticked: true,
        tickedBy: <String, Object?>{
          'user_id': shopMe,
          'name': 'Asha',
          'kind': 'you',
        },
      ),
      'totals': _totals(ticked: 2, tickedSum: '177.50', remaining: '0.00'),
      'list_status': 'shopping',
      'list_version': 5,
    });

/// A list as it appears in the overview.
ShoppingList shopListSummary({bool member = false}) =>
    shopDetail(member: member).list;

import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/think_twice/data/think_twice_api.dart';

import 'finance_fakes.dart';

/// Think Twice API mock.
class MockThinkTwiceApi extends Mock implements ThinkTwiceApi {}

/// The fixed "now" of Think Twice tests (countdowns are measured from it).
final DateTime ttNow = DateTime.utc(2026, 11, 17, 6);

/// Registers fallback values for the Think Twice inputs.
void registerThinkTwiceFallbacks() {
  registerFallbackValue(const WishlistItemInput(name: 'x', price: '1'));
  registerFallbackValue(const WishlistItemPatch(version: 1));
  registerFallbackValue(const WishlistBuyInput(version: 1));
  registerFallbackValue(const WishlistSkipInput(version: 1));
  registerFallbackValue(const WishlistPlanInput(version: 1, goalId: 'g'));
  registerFallbackValue(const WishlistWaitInput(version: 1, waitHours: 1));
  registerFallbackValue(
    const WishlistReviewInput(
      version: 1,
      answer: WishlistReviewInputAnswer.meh,
    ),
  );
  registerFallbackValue(
    const WishlistLinkInput(version: 1, transactionId: 't'),
  );
  registerFallbackValue(
    const WishlistPurchaseInput(version: 1, accountId: 'a'),
  );
  registerFallbackValue(
    const WishlistBuddyAskInput(version: 1, buddyUserId: 'u'),
  );
  registerFallbackValue(
    const WishlistShareDecisionInput(version: 1, shareDecision: false),
  );
  registerFallbackValue(
    const WishlistBuddyAnswerInput(
      version: 1,
      answer: WishlistBuddyAnswerInputAnswer.yes,
    ),
  );
  registerFallbackValue(
    const WishlistSettingsInput(
      version: 1,
      tiers: <WishlistTierInput>[],
      regretCheckDays: 30,
    ),
  );
  registerFallbackValue(const WishlistCategoryWaitInput(minWaitHours: 1));
}

/// A `WishlistWaitBasis` JSON object (rules in INR).
Map<String, Object?> basisJson({
  bool noRate = false,
  bool categoryRaised = false,
  Map<String, Object?>? rate,
  String? compared,
}) => <String, Object?>{
  'rules_currency': 'INR',
  'compared_price': ?(compared == null ? null : moneyJson(compared)),
  'rate': ?rate,
  if (!noRate) 'tier_min': moneyJson('10000.00'),
  if (!noRate) 'tier_wait_hours': 168,
  'category_raised': categoryRaised,
  'no_rate': noRate,
};

/// A `WishlistItem` JSON object: a phone waiting 7 days (ends 24 Nov),
/// cheaper by ₹1,200 than when added.
Map<String, Object?> wishlistItemJson({
  String id = 'item-1',
  String name = 'Noise-cancelling headphones',
  String status = 'waiting',
  String price = '23800.00',
  String added = '25000.00',
  int version = 3,
  int waitHours = 168,
  int? ruleHours = 168,
  String waitEndsAt = '2026-11-24T00:00:00Z',
  bool impulse = false,
  String? kept,
  String? linkUrl = 'https://shop.example/p/42',
  String? reason = 'My old pair broke',
  String? categoryId = 'cat-1',
  String? categoryName = 'Gadgets',
  Map<String, Object?>? buddy,
  Map<String, Object?>? review,
  String? linkedTransactionId,
  String? plannedGoalId,
  String? boughtAt,
  bool withHistory = false,
  int possiblePurchases = 0,
}) {
  final int addedMinor = (double.parse(added) * 100).round();
  final int priceMinor = (double.parse(price) * 100).round();
  final int change = priceMinor - addedMinor;
  final String changeText =
      '${change < 0 ? '-' : ''}${change.abs() ~/ 100}.${(change.abs() % 100).toString().padLeft(2, '0')}';
  return <String, Object?>{
    'id': id,
    'name': name,
    'price': moneyJson(price),
    'added_price': moneyJson(added),
    'price_change': moneyJson(changeText),
    'link_url': ?linkUrl,
    'merchant_name': 'Croma',
    'category_id': ?categoryId,
    'category_name': ?categoryName,
    'reason': ?reason,
    'status': status,
    'impulse': impulse,
    'wait': <String, Object?>{
      'hours': waitHours,
      'rule_hours': ?ruleHours,
      'source': 'rule',
      'basis': basisJson(),
    },
    'added_at': '2026-11-17T00:00:00Z',
    'wait_ends_at': waitEndsAt,
    'kept': ?(kept == null ? null : moneyJson(kept)),
    'bought_at': ?boughtAt,
    'decided_at': ?boughtAt,
    if (boughtAt != null) 'decision_price': moneyJson(price),
    'linked_transaction_id': ?linkedTransactionId,
    'planned_goal_id': ?plannedGoalId,
    if (plannedGoalId != null) 'planned_contribution_id': 'contrib-1',
    'review': ?review,
    'buddy': ?buddy,
    'possible_purchases': possiblePurchases,
    'version': version,
    'created_at': '2026-11-17T00:00:00Z',
    'updated_at': '2026-11-17T00:00:00Z',
    if (withHistory)
      'price_history': <Map<String, Object?>>[
        <String, Object?>{
          'price': moneyJson(added),
          'source': 'added',
          'recorded_at': '2026-11-17T00:00:00Z',
        },
        <String, Object?>{
          'price': moneyJson(price),
          'source': 'updated',
          'recorded_at': '2026-11-17T05:00:00Z',
        },
      ],
  };
}

/// A `WishlistItem`.
WishlistItem wishlistItem({
  String id = 'item-1',
  String status = 'waiting',
  String? kept,
  bool impulse = false,
  int possiblePurchases = 0,
  String? linkedTransactionId,
  String? boughtAt,
}) => WishlistItem.fromJson(
  wishlistItemJson(
    id: id,
    status: status,
    kept: kept,
    impulse: impulse,
    possiblePurchases: possiblePurchases,
    linkedTransactionId: linkedTransactionId,
    boughtAt: boughtAt,
  ),
);

/// A `WishlistItemDetail` (with its price history).
WishlistItemDetail wishlistDetail({
  String id = 'item-1',
  String status = 'waiting',
  int version = 3,
  String? kept,
  Map<String, Object?>? buddy,
  Map<String, Object?>? review,
  String? linkedTransactionId,
  String? plannedGoalId,
  String? boughtAt,
  bool impulse = false,
  int possiblePurchases = 0,
}) => WishlistItemDetail.fromJson(
  wishlistItemJson(
    id: id,
    status: status,
    version: version,
    kept: kept,
    buddy: buddy,
    review: review,
    linkedTransactionId: linkedTransactionId,
    plannedGoalId: plannedGoalId,
    boughtAt: boughtAt,
    impulse: impulse,
    withHistory: true,
    possiblePurchases: possiblePurchases,
  ),
);

/// A buddy who answered 👍 with a comment ([partyKind] `named` shows
/// their name; with [shareDecision] they see [sharedDecision]).
Map<String, Object?> buddyJson({
  String? answer = 'yes',
  String partyKind = 'named',
  bool shareDecision = false,
  String? sharedDecision,
}) => <String, Object?>{
  'request_id': 'req-1',
  'user_id': 'user-2',
  if (partyKind == 'named') 'display_name': 'Asha',
  'party_kind': partyKind,
  'share_decision': shareDecision,
  'shared_decision': ?sharedDecision,
  'share_reason': true,
  'status': answer == null ? 'pending' : 'answered',
  'answer': ?answer,
  if (answer != null) 'comment': 'Go for it',
  'asked_at': '2026-11-17T01:00:00Z',
  if (answer != null) 'answered_at': '2026-11-17T02:00:00Z',
};

/// A `WishlistDecision` for a ready item with a budget and bills due.
WishlistDecision wishlistDecision({
  String budgetStatus = 'ok',
  bool withHistory = true,
  String incomeStatus = 'ok',
}) => WishlistDecision.fromJson(<String, Object?>{
  'item': wishlistItemJson(
    status: 'ready_to_decide',
    waitEndsAt: '2026-11-16T00:00:00Z',
    buddy: buddyJson(),
  ),
  'price_now': moneyJson('23800.00'),
  'price_added': moneyJson('25000.00'),
  'price_change': moneyJson('-1200.00'),
  'budget_check': <String, Object?>{
    'status': budgetStatus,
    if (budgetStatus == 'ok') ...<String, Object?>{
      'budget_id': 'bud-1',
      'budget_name': 'Monthly',
      'allocation_name': 'Gadgets',
      'period_start': '2026-11-01',
      'period_end': '2026-11-30',
      'now': <String, Object?>{
        'limit': moneyJson('30000.00'),
        'spent': moneyJson('4000.00'),
        'remaining': moneyJson('26000.00'),
        'overspent': moneyJson('0.00'),
        'percent_bp': 1333,
        'pace': 'under_pace',
      },
      'after': <String, Object?>{
        'limit': moneyJson('30000.00'),
        'spent': moneyJson('27800.00'),
        'remaining': moneyJson('2200.00'),
        'overspent': moneyJson('0.00'),
        'percent_bp': 9266,
        'pace': 'ahead_of_pace',
      },
    },
  },
  'before_income': <String, Object?>{
    'status': incomeStatus,
    'from': '2026-11-17',
    if (incomeStatus == 'ok') ...<String, Object?>{
      'next_income_date': '2026-12-01',
      'next_income_name': 'Salary',
      'through': '2026-11-30',
    },
    'items': <Map<String, Object?>>[
      if (incomeStatus == 'ok')
        <String, Object?>{
          'date': '2026-11-20',
          'kind': 'bill',
          'title': 'Electricity',
          'amount': moneyJson('18400.00'),
          'status': 'scheduled',
          'entity_type': 'bill',
          'entity_id': 'bill-1',
        },
    ],
    'totals': <Map<String, Object?>>[
      if (incomeStatus == 'ok') moneyJson('18400.00'),
    ],
    'without_amount': 0,
  },
  if (withHistory)
    'history': <String, Object?>{
      'category_id': 'cat-1',
      'category_name': 'Gadgets',
      'reviews': 3,
      'worth_it': 1,
      'meh': 0,
      'regret': 2,
      'regret_rate_bp': 6667,
    },
  'notes': <String>['Budget figures are the same as on the Budgets screen.'],
  'note_codes': <String>[
    'budget_same_as_budgets_screen',
    'currencies_separate',
  ],
});

/// A `WishlistWaitPreview` (7 days by the rules, or no rate).
WishlistWaitPreview wishlistPreview({bool noRate = false}) =>
    WishlistWaitPreview.fromJson(<String, Object?>{
      if (!noRate) 'rule_hours': 168,
      if (!noRate) 'decide_at': '2026-11-24T06:00:00Z',
      'basis': noRate
          ? basisJson(noRate: true)
          : basisJson(
              compared: '25000.00',
              rate: <String, Object?>{
                'base': 'USD',
                'quote': 'INR',
                'rate': '83.25',
                'source': 'ecb',
                'as_of': '2026-11-16T00:00:00Z',
                'inverted': false,
              },
            ),
    });

/// `WishlistStats` with kept money in two currencies and a regret
/// suggestion for Gadgets.
WishlistStats wishlistStats({bool empty = false}) =>
    WishlistStats.fromJson(<String, Object?>{
      'kept': empty
          ? <Object?>[]
          : <Map<String, Object?>>[
              <String, Object?>{
                'currency': 'INR',
                'this_month': moneyJson('4500.00'),
                'this_year': moneyJson('32000.00'),
                'all_time': moneyJson('51000.00'),
                'items': 6,
              },
              <String, Object?>{
                'currency': 'USD',
                'this_month': moneyJson('0.00', currency: 'USD'),
                'this_year': moneyJson('120.00', currency: 'USD'),
                'all_time': moneyJson('120.00', currency: 'USD'),
                'items': 1,
              },
            ],
      'kept_note': 'Money you decided not to spend on items you listed.',
      'kept_note_code': 'kept_is_not_income_or_savings',
      'waiting': 2,
      'ready_to_decide': 1,
      'bought': 5,
      'skipped': 7,
      'impulse': 1,
      'decided': 12,
      if (!empty) 'average_wait_hours': 96,
      'price_dropped': 3,
      'price_dropped_bp': 2500,
      'categories': empty
          ? <Object?>[]
          : <Map<String, Object?>>[
              <String, Object?>{
                'category_id': 'cat-1',
                'category_name': 'Gadgets',
                'reviews': 5,
                'worth_it': 1,
                'meh': 1,
                'regret': 3,
                'regret_rate_bp': 6000,
                'current_min_wait_hours': 168,
                'suggested_min_wait_hours': 336,
                'suggestion_rule_code': 'five_reviews_longer_wait',
              },
            ],
    });

/// `WishlistSettings` with the default tiers.
WishlistSettings wishlistSettings({
  int version = 2,
  bool purchaseMatchAlerts = true,
}) => WishlistSettings.fromJson(<String, Object?>{
  'purchase_match_alerts': purchaseMatchAlerts,
  'currency': 'INR',
  'tiers': <Map<String, Object?>>[
    <String, Object?>{'min_amount': moneyJson('0.00'), 'wait_hours': 24},
    <String, Object?>{'min_amount': moneyJson('1000.00'), 'wait_hours': 72},
    <String, Object?>{'min_amount': moneyJson('10000.00'), 'wait_hours': 168},
    <String, Object?>{'min_amount': moneyJson('50000.00'), 'wait_hours': 720},
  ],
  'category_waits': <Map<String, Object?>>[
    <String, Object?>{
      'category_id': 'cat-1',
      'category_name': 'Gadgets',
      'min_wait_hours': 168,
      'source': 'manual',
    },
  ],
  'regret_check_days': 30,
  'version': version,
});

/// A `WishlistSummary` for the dashboard widget.
WishlistSummary wishlistSummary({
  bool empty = false,
  int possiblePurchases = 0,
}) => WishlistSummary.fromJson(<String, Object?>{
  'possible_purchases': possiblePurchases,
  'ready_to_decide': empty ? 0 : 2,
  'waiting': empty ? 0 : 3,
  if (!empty) 'next_decision_at': '2026-11-20T10:00:00Z',
  'kept_this_month': empty
      ? <Object?>[]
      : <Map<String, Object?>>[moneyJson('4500.00')],
});

/// A `WishlistBuddyRequest` addressed to the user ([decision] only while
/// the owner shares it).
WishlistBuddyRequest buddyRequest({
  String? answer,
  String ownerPartyKind = 'named',
  String? decision,
}) => WishlistBuddyRequest.fromJson(<String, Object?>{
  'id': 'req-1',
  'owner_user_id': 'user-3',
  if (ownerPartyKind == 'named') 'owner_display_name': 'Ravi',
  'owner_party_kind': ownerPartyKind,
  'decision': ?decision,
  'item': <String, Object?>{
    'name': 'Espresso machine',
    'price': moneyJson('15000.00'),
    'reason': 'Coffee every morning',
    'link_url': 'https://shop.example/espresso',
  },
  'status': answer == null ? 'pending' : 'answered',
  'answer': ?answer,
  'asked_at': '2026-11-17T04:00:00Z',
  'version': 1,
});

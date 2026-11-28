import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/kitty/data/kitty_api.dart';

import 'finance_fakes.dart';

// Fixtures in the shapes `backend/internal/kitty/read.go` answers: a Goa
// trip kitty held by Asha (the signed-in user), with Ravi and Meera.

class MockKittyApi extends Mock implements KittyApi {}

/// The signed-in user (`userJson()`).
const String kMe = '7b0b6a52-9d7e-4a4e-9d43-1d3f0c3a9a11';

/// Other members.
const String kRavi = 'u-ravi';
const String kMeera = 'u-meera';

/// The group and the kitty.
const String kGroup = 'grp-goa';
const String kKitty = 'kit-1';

/// Fallback values for `any()` on kitty calls.
void registerKittyFallbacks() {
  registerFallbackValue(const KittyInput(name: 'x'));
  registerFallbackValue(const KittyPatch(version: 1));
  registerFallbackValue(const KittyContributionInput(amount: '1.00'));
  registerFallbackValue(const KittyContributionAction(version: 1));
  registerFallbackValue(const KittyCashCountInput(counted: '0'));
  registerFallbackValue(const KittyTopUpInput(amount: '1.00'));
  registerFallbackValue(const KittyHandoverAction(version: 1));
  registerFallbackValue(const KittyCloseInput(version: 1));
  registerFallbackValue(const KittySettlementAction(version: 1));
  registerFallbackValue(const KittyAddMemberInput(version: 1, userId: 'u'));
  registerFallbackValue(KittyStep.start);
  registerFallbackValue(KittyContributionAnswer.confirm);
  registerFallbackValue(KittyHandoverAnswer.accept);
  registerFallbackValue(KittySettlementAnswer.report);
}

/// A `KittyPersonRef` JSON object.
Map<String, Object?> kittyPerson(
  String id,
  String name, {
  bool deleted = false,
}) => <String, Object?>{
  'user_id': id,
  'name': name,
  if (deleted) 'deleted': true,
};

/// A pending `KittyHandoverDTO` JSON object from [from] to [to]; a
/// [replacement] is asked by a group admin after the holder deleted their
/// account.
Map<String, Object?> handoverJson({
  required String from,
  required String to,
  bool replacement = false,
  String? requestedBy,
  int version = 1,
}) => <String, Object?>{
  'id': 'ho-1',
  'from': replacement
      ? kittyPerson(from, 'Deleted member', deleted: true)
      : kittyPerson(from, _name(from)),
  'to': kittyPerson(to, _name(to)),
  'status': 'pending',
  'replacement': replacement,
  if (requestedBy != null)
    'requested_by': kittyPerson(requestedBy, _name(requestedBy)),
  'version': version,
  'created_at': '2026-11-05T08:00:00Z',
};

String _name(String id) => switch (id) {
  kMe => 'Asha Rao',
  kRavi => 'Ravi Kumar',
  kMeera => 'Meera Iyer',
  _ => 'Someone',
};

/// `KittyPermissions` JSON, everything off unless given.
Map<String, Object?> kittyPermissionsJson({
  bool edit = false,
  bool start = false,
  bool acceptHolding = false,
  bool startSpending = false,
  bool cancel = false,
  bool contribute = false,
  bool recordForOthers = false,
  bool confirm = false,
  bool addExpense = false,
  bool advance = false,
  bool requestTopUp = false,
  bool count = false,
  bool handOver = false,
  bool close = false,
  bool movePosition = false,
  bool approveTreat = false,
  bool setAccount = false,
  bool addMember = false,
  bool replaceHolder = false,
  bool cancelHandover = false,
  bool changeCloseRule = false,
  bool declineTreat = false,
  bool moveNeedsRate = false,
}) => <String, Object?>{
  'can_edit': edit,
  'can_start': start,
  'can_accept_holding': acceptHolding,
  'can_start_spending': startSpending,
  'can_cancel': cancel,
  'can_contribute': contribute,
  'can_record_for_others': recordForOthers,
  'can_confirm': confirm,
  'can_add_expense': addExpense,
  'can_advance': advance,
  'can_request_top_up': requestTopUp,
  'can_count': count,
  'can_hand_over': handOver,
  'can_close': close,
  'can_move_position': movePosition,
  'can_approve_treat': approveTreat,
  'can_set_account': setAccount,
  'can_add_member': addMember,
  'can_replace_holder': replaceHolder,
  'can_cancel_handover': cancelHandover,
  'can_change_close_rule': changeCloseRule,
  'can_decline_treat': declineTreat,
  'move_needs_rate': moveNeedsRate,
};

/// Everything the holder of an active kitty may do.
Map<String, Object?> holderPermissions() => kittyPermissionsJson(
  edit: true,
  contribute: true,
  recordForOthers: true,
  confirm: true,
  addExpense: true,
  advance: true,
  requestTopUp: true,
  count: true,
  handOver: true,
  close: true,
  setAccount: true,
  addMember: true,
);

/// What a plain member of an active kitty may do.
Map<String, Object?> memberPermissions() =>
    kittyPermissionsJson(contribute: true, addExpense: true);

/// A `KittyDTO` (card) JSON object: ₹6,000 cash on hand, 3 of 3 pledged
/// members, 2 of them paid.
Map<String, Object?> kittyJson({
  String id = kKitty,
  String name = 'Goa food',
  String state = 'active',
  String role = 'holder',
  String holder = kMe,
  String cash = '6000.00',
  String currency = 'INR',
  String groupCurrency = 'INR',
  String myPosition = '1500.00',
  bool holderAccepted = true,
  bool lowBalance = false,
  int toConfirm = 1,
  int version = 4,
}) => <String, Object?>{
  'id': id,
  'group_id': kGroup,
  'group_name': 'Goa trip',
  'group_currency': groupCurrency,
  'name': name,
  'currency': currency,
  'state': state,
  'holder': kittyPerson(holder, _name(holder)),
  'holder_accepted': holderAccepted,
  'holder_declined': false,
  'start_requested': false,
  'created_by': kMe,
  'pledge_method': 'equal',
  'close_rule': 'return_by_usage',
  'unexplained_treatment': 'holder_absorbs',
  'top_up_basis': 'pledge_method',
  'repeat': 'none',
  'repeat_leftover': 'carry_over',
  'low_balance': lowBalance,
  'cash_on_hand': moneyJson(cash, currency: currency),
  'pledged': moneyJson('15000.00', currency: currency),
  'confirmed': moneyJson('10000.00', currency: currency),
  'paid_count': 2,
  'pledged_count': 3,
  'member_count': 3,
  'my_role': role,
  'my_pledge': moneyJson('5000.00', currency: currency),
  'my_confirmed': moneyJson('5000.00', currency: currency),
  'my_pending': moneyJson('0.00', currency: currency),
  'my_position': moneyJson(myPosition, currency: currency),
  'my_advances': moneyJson('0.00', currency: currency),
  'my_net': moneyJson(myPosition, currency: currency),
  'to_confirm': role == 'holder' ? toConfirm : 0,
  'period_number': 1,
  'series_id': 'ser-1',
  'version': version,
  'created_at': '2026-11-01T08:00:00Z',
};

Map<String, Object?> _member(
  String id, {
  required bool privileged,
  bool holder = false,
  String contributed = '5000.00',
  bool paid = true,
  String position = '1500.00',
}) => <String, Object?>{
  'person': kittyPerson(id, _name(id)),
  'member_status': 'active',
  'holder': holder,
  'in_kitty': true,
  if (privileged) 'pledged': moneyJson('5000.00'),
  if (privileged) 'contributed': moneyJson(contributed),
  if (privileged) 'paid': paid,
  'shares': moneyJson('3500.00'),
  'position': moneyJson(position),
  'advances': moneyJson('0.00'),
  'net': moneyJson(position),
};

/// A contribution JSON object.
Map<String, Object?> contributionJson({
  String id = 'con-1',
  String who = kRavi,
  String amount = '5000.00',
  String status = 'reported',
  int version = 1,
}) => <String, Object?>{
  'id': id,
  'contributor': kittyPerson(who, _name(who)),
  'amount': moneyJson(amount),
  'method': 'upi',
  'paid_on': '2026-11-02',
  'status': status,
  'version': version,
  'created_at': '2026-11-02T08:00:00Z',
};

/// A `KittyDetailDTO` JSON object. [role] decides what the server shows:
/// the holder sees everyone's contributions and who has not paid; a plain
/// member sees only their own.
Map<String, Object?> kittyDetailJson({
  String state = 'active',
  String role = 'holder',
  String holder = kMe,
  Map<String, Object?>? permissions,
  bool holderAccepted = true,
  Map<String, Object?>? pendingHandover,
  List<Map<String, Object?>>? contributions,
  List<Map<String, Object?>> history = const <Map<String, Object?>>[],
  List<Map<String, Object?>> settlements = const <Map<String, Object?>>[],
  Map<String, Object?>? closePlan,
  int version = 4,
  String currency = 'INR',
  String closeRule = 'return_by_usage',
  bool closeAwaitingRule = false,
  int closeRound = 1,
  String? treatDescription,
  Map<String, Object?>? treatFx,
  List<Map<String, Object?>> treatApprovals = const <Map<String, Object?>>[],
}) {
  final bool privileged = role == 'holder';
  return <String, Object?>{
    ...kittyJson(
      state: state,
      role: role,
      holder: holder,
      holderAccepted: holderAccepted,
      version: version,
      currency: currency,
    ),
    'close_rule': closeRule,
    'close_awaiting_rule': closeAwaitingRule,
    'close_round': closeRound,
    'treat_description': ?treatDescription,
    'treat_fx': ?treatFx,
    'cash': <String, Object?>{
      'contributions': moneyJson('10000.00'),
      'expenses': moneyJson('4000.00'),
      'advances': moneyJson('0.00'),
      'refunds': moneyJson('0.00'),
      'top_ups': moneyJson('0.00'),
      'discrepancies': moneyJson('0.00'),
      'carry': moneyJson('0.00'),
      'total': moneyJson('6000.00'),
    },
    'members': <Object?>[
      _member(holder, privileged: privileged || holder == kMe, holder: true),
      _member(
        holder == kMe ? kRavi : kMe,
        privileged: privileged || holder != kMe,
      ),
      _member(
        kMeera,
        privileged: privileged,
        contributed: '0.00',
        paid: false,
        position: '-1000.00',
      ),
    ],
    if (privileged)
      'not_yet_paid': <Object?>[kittyPerson(kMeera, 'Meera Iyer')],
    'contributions':
        contributions ??
        (privileged
            ? <Object?>[
                contributionJson(),
                contributionJson(id: 'con-2', who: kMe, status: 'confirmed'),
              ]
            : <Object?>[
                contributionJson(id: 'con-3', who: kMe, status: 'confirmed'),
              ]),
    'expenses': <Object?>[
      <String, Object?>{
        'expense_id': 'exp-9',
        'description': 'Fish thali',
        'expense_date': '2026-11-03',
        'amount': moneyJson('4000.00'),
        'group_amount': moneyJson('4000.00'),
        'advance': moneyJson('0.00'),
        'my_share': moneyJson('1333.33'),
        'status': 'active',
        'version': 1,
      },
    ],
    'top_ups': <Object?>[],
    'cash_counts': <Object?>[],
    'discrepancies': <Object?>[],
    'handovers': <Object?>[],
    'pending_handover': ?pendingHandover,
    'holders': <Object?>[
      <String, Object?>{
        'holder': kittyPerson(holder, _name(holder)),
        'from': '2026-11-01T08:00:00Z',
      },
    ],
    'history': history,
    'close_plan': ?closePlan,
    'settlements': settlements,
    'treat_approvals': treatApprovals,
    'permissions':
        permissions ?? (privileged ? holderPermissions() : memberPermissions()),
  };
}

/// A `KittyDetailDTO`.
KittyDetailDto kittyDetail({
  String state = 'active',
  String role = 'holder',
  String holder = kMe,
  Map<String, Object?>? permissions,
  bool holderAccepted = true,
  Map<String, Object?>? pendingHandover,
  List<Map<String, Object?>>? contributions,
  List<Map<String, Object?>> history = const <Map<String, Object?>>[],
  List<Map<String, Object?>> settlements = const <Map<String, Object?>>[],
  Map<String, Object?>? closePlan,
  int version = 4,
  String currency = 'INR',
  String closeRule = 'return_by_usage',
  bool closeAwaitingRule = false,
  int closeRound = 1,
  String? treatDescription,
  Map<String, Object?>? treatFx,
  List<Map<String, Object?>> treatApprovals = const <Map<String, Object?>>[],
}) => KittyDetailDto.fromJson(
  kittyDetailJson(
    state: state,
    role: role,
    holder: holder,
    permissions: permissions,
    holderAccepted: holderAccepted,
    pendingHandover: pendingHandover,
    contributions: contributions,
    history: history,
    settlements: settlements,
    closePlan: closePlan,
    version: version,
    currency: currency,
    closeRule: closeRule,
    closeAwaitingRule: closeAwaitingRule,
    closeRound: closeRound,
    treatDescription: treatDescription,
    treatFx: treatFx,
    treatApprovals: treatApprovals,
  ),
);

/// A `KittyDTO`.
KittyDto kittyCard({
  String id = kKitty,
  String name = 'Goa food',
  String state = 'active',
  String role = 'holder',
  String cash = '6000.00',
  String currency = 'INR',
}) => KittyDto.fromJson(
  kittyJson(
    id: id,
    name: name,
    state: state,
    role: role,
    cash: cash,
    currency: currency,
  ),
);

Map<String, Object?> _line(
  String id,
  String settle, {
  bool holder = false,
  bool visible = true,
}) => <String, Object?>{
  'person': kittyPerson(id, _name(id)),
  'holder': holder,
  if (visible) 'contributed': moneyJson('5000.00'),
  if (visible) 'shares': moneyJson('3500.00'),
  if (visible) 'adjustments': moneyJson('0.00'),
  'position': moneyJson('1500.00'),
  'advances': moneyJson('0.00'),
  'net': moneyJson('1500.00'),
  'rule_adjustment': moneyJson('0.00'),
  'treat_share': moneyJson('0.00'),
  'remainder': moneyJson('0.00'),
  'entitlement': moneyJson('1500.00'),
  'settle': moneyJson(settle),
};

/// A `KittyClosePlanDTO` JSON object (return by usage).
Map<String, Object?> closePlanJson({
  String rule = 'return_by_usage',
  bool frozen = false,
}) => <String, Object?>{
  'rule': rule,
  'cash_on_hand': moneyJson('6000.00'),
  'advances': moneyJson('0.00'),
  'leftover': moneyJson('6000.00'),
  'treat': moneyJson('0.00'),
  'lines': <Object?>[
    _line(kMe, '-500.00', holder: true),
    _line(kRavi, '1500.00'),
    _line(kMeera, '-1000.00'),
  ],
  'transfers': <Object?>[
    <String, Object?>{
      'kind': 'refund',
      'from': kittyPerson(kMe, 'Asha Rao'),
      'to': kittyPerson(kRavi, 'Ravi Kumar'),
      'amount': moneyJson('1500.00'),
    },
    <String, Object?>{
      'kind': 'top_up',
      'from': kittyPerson(kMeera, 'Meera Iyer'),
      'to': kittyPerson(kMe, 'Asha Rao'),
      'amount': moneyJson('1000.00'),
    },
  ],
  'sum': moneyJson('0.00'),
  'frozen': frozen,
  'computed_at': '2026-11-15T08:00:00Z',
};

/// A `KittyClosePlanDTO`.
KittyClosePlanDto closePlan({String rule = 'return_by_usage'}) =>
    KittyClosePlanDto.fromJson(closePlanJson(rule: rule));

/// A `KittyHeldDTO` JSON list: ₹4,500 held for others in one kitty kept
/// in [accountId].
List<KittyHeldDto> heldFor(String? accountId) => <KittyHeldDto>[
  KittyHeldDto.fromJson(<String, Object?>{
    'account_id': ?accountId,
    'currency': 'INR',
    'held_for_others': moneyJson('4500.00'),
    'cash_on_hand': moneyJson('6000.00'),
    'kitties': <Object?>[
      <String, Object?>{
        'kitty_id': kKitty,
        'group_id': kGroup,
        'name': 'Goa food',
        'held_for_others': moneyJson('4500.00'),
        'cash_on_hand': moneyJson('6000.00'),
      },
    ],
  }),
];

/// Stubs the reads every kitty screen makes.
void stubKitty(MockKittyApi api, {KittyDetailDto? detail}) {
  when(() => api.get(any())).thenAnswer((_) async => detail ?? kittyDetail());
  when(() => api.forGroup(any(), state: any(named: 'state')))
      .thenAnswer((_) async => <KittyDto>[kittyCard()]);
  when(() => api.mine()).thenAnswer((_) async => <KittyDto>[kittyCard()]);
  when(() => api.held()).thenAnswer((_) async => heldFor('acc-1'));
  when(() => api.closePlan(any(), rule: any(named: 'rule')))
      .thenAnswer((_) async => closePlan());
}

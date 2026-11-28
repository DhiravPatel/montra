import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/lend_borrow/data/lend_borrow_api.dart';

import 'finance_fakes.dart';

class MockLendBorrowApi extends Mock implements LendBorrowApi {}

/// Fallback values for `any()` on Lend & Borrow calls.
void registerLendBorrowFallbacks() {
  registerFallbackValue(
    const IouInput(
      direction: IouInputDirection.lent,
      amount: '1.00',
      currency: 'INR',
    ),
  );
  registerFallbackValue(const IouPatch(version: 1));
  registerFallbackValue(const IouConfirmInput(version: 1));
  registerFallbackValue(const IouDeclineInput(version: 1));
  registerFallbackValue(const IouForgiveInput(version: 1));
  registerFallbackValue(const IouProposalInput(version: 1));
  registerFallbackValue(const IouRepaymentInput(amount: '1.00'));
  registerFallbackValue(const IouRepaymentActionInput(version: 1));
  registerFallbackValue(
    const ItemLoanInput(
      direction: ItemLoanInputDirection.lent,
      itemName: 'x',
      condition: ItemLoanInputCondition.good,
    ),
  );
  registerFallbackValue(
    const LendBorrowGroupConversionInput(groupId: 'g', otherUserId: 'u'),
  );
  registerFallbackValue(const ItemLoanProposalInput(version: 1));
  registerFallbackValue(
    const ItemLoanCloseInput(
      version: 1,
      outcome: ItemLoanCloseInputOutcome.lost,
    ),
  );
  registerFallbackValue(
    const IouDeclinedTransferInput(
      action: IouDeclinedTransferInputAction.keep,
      version: 1,
    ),
  );
}

/// `LendBorrowPersonRef` JSON. The name is sent only when `party_kind` is
/// `named` (a deleted member or a hidden name has none).
Map<String, Object?> personRefJson({
  String? userId = 'u-ravi',
  String? name = 'Ravi Kumar',
  bool deleted = false,
}) => <String, Object?>{
  'user_id': ?userId,
  'party_kind': deleted
      ? 'deleted'
      : name == null
      ? 'montra_user'
      : 'named',
  if (!deleted) 'name': ?name,
  'on_montra': userId != null,
  'deleted': deleted,
};

/// `IOUActions` JSON, everything off unless given.
Map<String, Object?> iouActionsJson({
  bool edit = false,
  bool send = false,
  bool keepPrivate = false,
  bool confirm = false,
  bool decline = false,
  bool proposeChange = false,
  bool recordRepayment = false,
  bool sendReminder = false,
  bool muteReminders = false,
  bool forgive = false,
  bool linkAccount = false,
  bool resolveDeclinedTransfer = false,
}) => <String, Object?>{
  'edit': edit,
  'send': send,
  'keep_private': keepPrivate,
  'confirm': confirm,
  'decline': decline,
  'propose_change': proposeChange,
  'record_repayment': recordRepayment,
  'send_reminder': sendReminder,
  'mute_reminders': muteReminders,
  'forgive': forgive,
  'link_account': linkAccount,
  'resolve_declined_transfer': resolveDeclinedTransfer,
};

/// `ItemLoanActions` JSON, everything off unless given.
Map<String, Object?> itemActionsJson({
  bool edit = false,
  bool proposeChange = false,
  bool acknowledge = false,
  bool markReturned = false,
  bool close = false,
  bool giveAway = false,
}) => <String, Object?>{
  'edit': edit,
  'propose_change': proposeChange,
  'acknowledge': acknowledge,
  'mark_returned': markReturned,
  'close': close,
  'give_away': giveAway,
};

/// An `ItemLoanProposalDTO` JSON object (a new due-back date and name).
Map<String, Object?> itemProposalJson({
  String id = 'iprop-1',
  bool proposedByMe = false,
  String status = 'pending',
}) => <String, Object?>{
  'id': id,
  'proposed_by_me': proposedByMe,
  'status': status,
  'changes': <String, Object?>{
    'item_name': 'Bosch drill',
    'due_back_on': '2026-12-15',
    'remove_photo': false,
    'clear_condition_note': false,
    'clear_due_back_on': false,
  },
  'message': 'Need it a little longer',
  'created_at': '2026-11-12T08:00:00Z',
};

/// A `LendingCandidate` JSON object (an imported bank transfer).
Map<String, Object?> lendingCandidateJson({
  String id = 'tx-imported',
  String type = 'expense',
}) => <String, Object?>{
  'transaction_id': id,
  'account_id': 'acc-hdfc',
  'account_name': 'HDFC Savings',
  'type': type,
  'direction': type == 'expense' ? 'outflow' : 'inflow',
  'amount': moneyJson('10000.00'),
  'local_date': '2026-10-01',
  'description': 'NEFT to Ravi',
  'source': 'import',
};

/// An `IOUDTO` (list row) JSON object.
Map<String, Object?> iouJson({
  String id = 'iou-1',
  String role = 'lender',
  String status = 'open',
  String visibility = 'shared',
  String principal = '10000.00',
  String remaining = '10147.95',
  String currency = 'INR',
  String? promiseDate = '2026-12-01',
  bool overdue = false,
  int? rateBp = 1200,
  List<String> waitingForMe = const <String>[],
  Map<String, Object?>? person,
  int version = 3,
}) => <String, Object?>{
  'id': id,
  'person': person ?? personRefJson(),
  'my_role': role,
  'visibility': visibility,
  'status': status,
  'overdue': overdue,
  'currency': currency,
  'principal': moneyJson(principal, currency: currency),
  'remaining': moneyJson(remaining, currency: currency),
  'given_on': '2026-10-01',
  'promise_date': ?promiseDate,
  'interest_rate_bp': ?rateBp,
  'origin': 'manual',
  'owned': role == 'lender',
  'waiting_for_me': waitingForMe,
  'version': version,
  'created_at': '2026-10-01T08:00:00Z',
  'updated_at': '2026-11-15T08:00:00Z',
};

/// An `IOUDetailDTO` JSON object: ₹10,000 lent at 12 % for 45 days.
Map<String, Object?> iouDetailJson({
  String id = 'iou-1',
  String role = 'lender',
  String status = 'open',
  String visibility = 'shared',
  Map<String, Object?>? actions,
  List<Map<String, Object?>> repayments = const <Map<String, Object?>>[],
  List<Map<String, Object?>> proposals = const <Map<String, Object?>>[],
  List<String> warnings = const <String>[],
  List<String> waitingForMe = const <String>[],
  String? myNote,
  bool remindersMuted = false,
  bool readOnly = false,
  bool overdue = false,
  int version = 3,
}) => <String, Object?>{
  ...iouJson(
    id: id,
    role: role,
    status: status,
    visibility: visibility,
    waitingForMe: waitingForMe,
    overdue: overdue,
    version: version,
  ),
  'shared_terms': 'Back before Diwali',
  'my_note': ?myNote,
  'calculation': <String, Object?>{
    'as_of': '2026-11-15',
    'rate_bp': 1200,
    'day_count': 'actual_365',
    'segments': <Object?>[
      <String, Object?>{
        'from': '2026-10-01',
        'to': '2026-11-15',
        'days': 45,
        'principal': moneyJson('10000.00'),
        'rate_bp': 1200,
        'interest_exact_minor': '14794.520548',
      },
    ],
    'accrued_interest_exact_minor': '14794.520548',
    'accrued_interest': moneyJson('147.95'),
    'rounding_difference_minor': '-0.479452',
    'principal': moneyJson('10000.00'),
    'repaid': moneyJson('0.00'),
    'forgiven': moneyJson('0.00'),
    'interest_paid': moneyJson('0.00'),
    'principal_paid': moneyJson('0.00'),
    'principal_remaining': moneyJson('10000.00'),
    'interest_outstanding': moneyJson('147.95'),
    'remaining': moneyJson('10147.95'),
    'compounding': false,
  },
  'repayments': repayments,
  'forgiven': <Object?>[],
  'proposals': proposals,
  'timeline': <Object?>[
    <String, Object?>{
      'id': 1,
      'kind': 'created',
      'actor_is_me': role == 'lender',
      'actor_kind': 'named',
      'actor_name': 'Ravi Kumar',
      'amount': moneyJson('10000.00'),
      'params': <String, Object?>{},
      'at': '2026-10-01T08:00:00Z',
    },
  ],
  'read_only': readOnly,
  'reminders_muted': remindersMuted,
  'warnings': warnings,
  'actions': actions ?? iouActionsJson(),
  'notice': 'Recorded by the people involved; Montra never moves money',
};

/// An `IOUDetailDTO`.
IouDetailDto iouDetail({
  String id = 'iou-1',
  String role = 'lender',
  String status = 'open',
  String visibility = 'shared',
  Map<String, Object?>? actions,
  List<Map<String, Object?>> repayments = const <Map<String, Object?>>[],
  List<Map<String, Object?>> proposals = const <Map<String, Object?>>[],
  List<String> warnings = const <String>[],
  String? myNote,
  bool remindersMuted = false,
  bool overdue = false,
  int version = 3,
}) => IouDetailDto.fromJson(
  iouDetailJson(
    id: id,
    role: role,
    status: status,
    visibility: visibility,
    actions: actions,
    repayments: repayments,
    proposals: proposals,
    warnings: warnings,
    myNote: myNote,
    remindersMuted: remindersMuted,
    overdue: overdue,
    version: version,
  ),
);

/// An `IOUDTO`.
Ioudto iouRow({
  String id = 'iou-1',
  String role = 'lender',
  String status = 'open',
  String visibility = 'shared',
  bool overdue = false,
  List<String> waitingForMe = const <String>[],
  Map<String, Object?>? person,
  String currency = 'INR',
  String remaining = '10147.95',
}) => Ioudto.fromJson(
  iouJson(
    id: id,
    role: role,
    status: status,
    visibility: visibility,
    overdue: overdue,
    waitingForMe: waitingForMe,
    person: person,
    currency: currency,
    remaining: remaining,
  ),
);

/// A reported repayment JSON (by the borrower).
Map<String, Object?> repaymentJson({
  String id = 'rep-1',
  String status = 'reported',
  bool recordedByMe = false,
  int version = 1,
}) => <String, Object?>{
  'id': id,
  'amount': moneyJson('2000.00'),
  'paid_on': '2026-11-10',
  'method_label': 'UPI',
  'status': status,
  'recorded_by_me': recordedByMe,
  'recorded_role': recordedByMe ? 'lender' : 'borrower',
  'my_transaction_voided': false,
  'version': version,
  'created_at': '2026-11-10T08:00:00Z',
};

/// `LendBorrowTotalsDTO` JSON.
Map<String, Object?> totalsJson({
  String currency = 'INR',
  String owed = '10147.95',
  String owe = '0.00',
  String net = '10147.95',
  int open = 1,
  int overdue = 0,
}) => <String, Object?>{
  'currency': currency,
  'owed_to_me': moneyJson(owed, currency: currency),
  'i_owe': moneyJson(owe, currency: currency),
  'net': moneyJson(net, currency: currency),
  'open_count': open,
  'overdue_count': overdue,
};

/// A `LendBorrowSummaryDTO`.
LendBorrowSummaryDto summaryDto({
  List<Map<String, Object?>>? totals,
  int waiting = 0,
  bool nextPromise = true,
  int itemsLentOut = 0,
  int itemsBorrowed = 0,
}) => LendBorrowSummaryDto.fromJson(<String, Object?>{
  'totals': totals ?? <Object?>[totalsJson()],
  'next_promise': nextPromise
      ? <String, Object?>{
          'iou_id': 'iou-1',
          'date': '2026-12-01',
          'person': personRefJson(),
          'my_role': 'lender',
          'remaining': moneyJson('10147.95'),
          'overdue': false,
        }
      : null,
  'waiting_for_me': waiting,
  'items_lent_out': itemsLentOut,
  'items_borrowed': itemsBorrowed,
  'items_overdue': 0,
  'label': 'Amounts are recorded by the people involved, not guaranteed',
});

/// An `ItemLoanDTO` JSON object.
Map<String, Object?> itemLoanJson({
  String id = 'item-1',
  String role = 'lender',
  String status = 'lent',
  String acknowledgement = 'pending',
  String visibility = 'shared',
  bool overdue = false,
  Map<String, Object?>? actions,
  bool? owned,
  List<Map<String, Object?>>? proposals,
}) => <String, Object?>{
  'id': id,
  'person': personRefJson(userId: 'u-amit', name: 'Amit'),
  'my_role': role,
  'visibility': visibility,
  'status': status,
  'acknowledgement': acknowledgement,
  'overdue': overdue,
  'item_name': 'Drill',
  'condition_lent': 'good',
  'lent_on': '2026-11-01',
  'due_back_on': '2026-11-20',
  'owned': owned ?? role == 'lender',
  'read_only': false,
  'actions': actions ?? itemActionsJson(),
  'proposals': ?proposals,
  'timeline': <Object?>[],
  'version': 2,
  'created_at': '2026-11-01T08:00:00Z',
  'updated_at': '2026-11-01T08:00:00Z',
};

/// An `ItemLoanDTO`.
ItemLoanDto itemLoan({
  String id = 'item-1',
  String role = 'lender',
  String status = 'lent',
  String acknowledgement = 'pending',
  bool overdue = false,
  Map<String, Object?>? actions,
  bool? owned,
  List<Map<String, Object?>>? proposals,
}) => ItemLoanDto.fromJson(
  itemLoanJson(
    id: id,
    role: role,
    status: status,
    acknowledgement: acknowledgement,
    overdue: overdue,
    actions: actions,
    owned: owned,
    proposals: proposals,
  ),
);

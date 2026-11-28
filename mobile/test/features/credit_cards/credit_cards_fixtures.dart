import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/credit_cards/data/credit_cards_api.dart';

import '../../helpers/finance_fakes.dart';

/// Credit Card Manager API mock.
class MockCreditCardsApi extends Mock implements CreditCardsApi {}

/// Registers fallback values for the card inputs.
void registerCardsFallbacks() {
  registerFallbackValue(
    const CardStatementInput(
      statementDate: '2026-11-05',
      statementAmount: '1',
      minimumDue: '1',
      dueDate: '2026-11-25',
    ),
  );
  registerFallbackValue(const CardManageInput(accountId: 'x'));
  registerFallbackValue(const CardSettingsInput(version: 1));
  registerFallbackValue(
    const CardFeeInput(kind: CardFeeInputKind.lateFee, transactionId: 'x'),
  );
  registerFallbackValue(
    const CardEmiInput(
      transactionId: 'x',
      kind: CardEmiInputKind.noCost,
      tenureMonths: 1,
    ),
  );
}

/// A `CardUtilization` JSON object.
Map<String, Object?> utilizationJson({
  String outstanding = '34500.00',
  String limit = '100000.00',
  int basisPoints = 3450,
  String percent = '34.5',
  bool aboveNote = true,
}) => <String, Object?>{
  'outstanding': moneyJson(outstanding),
  'limit': moneyJson(limit),
  'basis_points': basisPoints,
  'percent': percent,
  'above_note': aboveNote,
  'formula':
      'outstanding ÷ credit limit × 100 = $outstanding ÷ $limit × 100 = '
      '$percent % (rounded half up to 2 decimals)',
};

/// A `Card` JSON object.
Map<String, Object?> cardJson({
  String id = 'card-1',
  String name = 'HDFC Regalia',
  bool archived = false,
  bool withLimit = true,
  String nextStatus = 'unpaid',
  bool nextEstimated = false,
  int version = 3,
}) => <String, Object?>{
  'id': id,
  'name': name,
  'last4': '4321',
  'currency': 'INR',
  'account_status': 'active',
  'statement_day': 5,
  'payment_due_day': 25,
  'needs_cycle_days': false,
  if (withLimit) 'credit_limit': moneyJson('100000.00'),
  'balance': moneyJson('-34500.00'),
  if (withLimit) 'utilization': utilizationJson(),
  'next_due': <String, Object?>{
    'due_date': '2026-11-25',
    'statement_date': '2026-11-05',
    'status': nextStatus,
    'estimated': nextEstimated,
  },
  'interest_free': <String, Object?>{
    'purchase_on': '2026-11-19',
    'pay_by': '2026-12-25',
    'days': 36,
  },
  'reminders': <String, Object?>{
    'due': true,
    'statement': true,
    'overdue': true,
  },
  'archived': archived,
  'version': version,
  'created_at': '2026-10-01T00:00:00Z',
  'updated_at': '2026-11-01T00:00:00Z',
};

/// A card transaction JSON object.
Map<String, Object?> txnJson({
  String id = 'tx-1',
  String date = '2026-11-10',
  String kind = 'spend',
  String amount = '1200.00',
  String? merchant = 'Amazon',
}) => <String, Object?>{
  'id': id,
  'local_date': date,
  'type': kind == 'spend' ? 'expense' : 'transfer',
  'direction': kind == 'spend' ? 'outflow' : 'inflow',
  'kind': kind,
  'amount': moneyJson(amount),
  'counted': moneyJson(
    kind == 'spend' ? amount : (kind == 'credit' ? '-$amount' : '0.00'),
  ),
  'merchant': ?merchant,
  'status': 'posted',
};

/// Cycle totals JSON.
Map<String, Object?> totalsJson({
  String spends = '1200.00',
  String credits = '0.00',
  String total = '1200.00',
  String payments = '0.00',
  int count = 1,
}) => <String, Object?>{
  'spends': moneyJson(spends),
  'credits': moneyJson(credits),
  'total': moneyJson(total),
  'payments': moneyJson(payments),
  'count': count,
};

/// A closed cycle: recorded (with a statement) or estimated.
Map<String, Object?> statementViewJson({
  bool recorded = false,
  String date = '2026-11-05',
  String start = '2026-10-06',
  String status = 'not_recorded',
  String paidAfterDue = '0.00',
  String remaining = '34500.00',
}) => <String, Object?>{
  'cycle_start': start,
  'statement_date': date,
  'due_date': '2026-11-25',
  'recorded': recorded,
  'estimated': !recorded,
  if (recorded) ...<String, Object?>{
    'statement_id': 'st-1',
    'statement_amount': moneyJson('34500.00'),
    'minimum_due': moneyJson('1725.00'),
    'difference': moneyJson('500.00'),
    'remaining': moneyJson(remaining),
    'revision': 1,
    'version': 2,
  } else
    'estimate_amount': moneyJson('34000.00'),
  'montra': totalsJson(spends: '34000.00', total: '34000.00', count: 12),
  'paid_on_time': moneyJson('0.00'),
  'paid_after_due': moneyJson(paidAfterDue),
  'status': status,
};

/// A card EMI JSON object (`CardEMI`).
Map<String, Object?> cardEmiJson({
  String id = 'emi-1',
  String? loanId = 'loan-9',
  String kind = 'no_cost',
}) => <String, Object?>{
  'id': id,
  'transaction_id': 'tx-1',
  'loan_id': ?loanId,
  'kind': kind,
  'tenure_months': 6,
  'amount': moneyJson('60000.00'),
  'purchase_on': '2026-11-10',
  'description': 'Phone',
  'created_at': '2026-11-12T10:00:00Z',
};

/// A voided statement JSON object (`CardVoidedStatement`).
Map<String, Object?> voidedStatementJson({
  String id = 'st-0',
  String date = '2026-09-05',
}) => <String, Object?>{
  'id': id,
  'statement_date': date,
  'voided_at': '2026-10-01T10:00:00Z',
};

/// A `CardDetail` value. [lastStatus] (with [paidAfterDue]) sets the
/// recorded last statement's status.
CardDetail cardDetail({
  bool recorded = false,
  bool emiAvailable = false,
  bool archived = false,
  int version = 3,
  String? lastStatus,
  String paidAfterDue = '0.00',
  String remaining = '34500.00',
  List<Map<String, Object?>> emis = const <Map<String, Object?>>[],
  List<Map<String, Object?>> voided = const <Map<String, Object?>>[],
}) => CardDetail.fromJson(<String, Object?>{
  ...cardJson(
    archived: archived,
    nextStatus: recorded ? 'unpaid' : 'not_recorded',
    nextEstimated: !recorded,
    version: version,
  ),
  'current_cycle': <String, Object?>{
    'start': '2026-11-06',
    'end': '2026-12-05',
    'due_date': '2026-12-25',
    'unbilled': totalsJson(),
    'transactions': <Object?>[txnJson()],
  },
  'last_statement': statementViewJson(
    recorded: recorded,
    status: lastStatus ?? (recorded ? 'unpaid' : 'not_recorded'),
    paidAfterDue: paidAfterDue,
    remaining: remaining,
  ),
  'statements': <Object?>[
    statementViewJson(
      recorded: recorded,
      status: lastStatus ?? (recorded ? 'unpaid' : 'not_recorded'),
      paidAfterDue: paidAfterDue,
      remaining: remaining,
    ),
    statementViewJson(date: '2026-10-05', start: '2026-09-06'),
  ],
  'fees': <Object?>[],
  'emis': emis,
  'voided_statements': voided,
  'emi_available': emiAvailable,
});

/// A `CardsOverview` value.
CardsOverview overview({
  bool empty = false,
  bool withArchived = true,
  bool withAvailable = true,
}) => CardsOverview.fromJson(<String, Object?>{
  'cards': empty ? <Object?>[] : <Object?>[cardJson()],
  'archived_cards': !empty && withArchived
      ? <Object?>[cardJson(id: 'card-2', name: 'Old SBI card', archived: true)]
      : <Object?>[],
  'available_accounts': !empty && withAvailable
      ? <Object?>[
          <String, Object?>{
            'id': 'acc-9',
            'name': 'ICICI Amazon Pay',
            'currency': 'INR',
          },
        ]
      : <Object?>[],
  'emi_available': false,
  'max_cards': 30,
});

/// A `CardsSummary` value.
CardsSummary cardsSummary({int count = 1}) =>
    CardsSummary.fromJson(<String, Object?>{
      'count': count,
      'totals': count == 0
          ? <Object?>[]
          : <Object?>[
              <String, Object?>{
                'currency': 'INR',
                'outstanding': moneyJson('34500.00'),
                'limit': moneyJson('100000.00'),
                'utilization': '34.5',
                'above_note': true,
              },
            ],
      if (count > 0)
        'next_due': <String, Object?>{
          'card_id': 'card-1',
          'name': 'HDFC Regalia',
          'due_date': '2026-11-25',
          'status': 'unpaid',
          'estimated': false,
        },
      'overdue': 0,
      'due_soon': count,
      'to_record': 0,
      'needs_setup': 0,
    });

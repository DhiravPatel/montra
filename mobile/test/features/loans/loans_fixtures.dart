import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/loans/data/loans_api.dart';

import '../../helpers/finance_fakes.dart';

/// Loans API mock.
class MockLoansApi extends Mock implements LoansApi {}

/// Registers fallback values for the Loans inputs.
void registerLoansFallbacks() {
  registerFallbackValue(
    const LoanInput(
      lenderLabel: 'x',
      loanType: LoanInputLoanType.home,
      principal: '1',
      annualRate: '1',
      startOn: '2026-01-01',
      emiDay: 5,
    ),
  );
  registerFallbackValue(
    const LoanEventCreate(version: 1, kind: LoanEventCreateKind.prepayment),
  );
  registerFallbackValue(
    const LoanPlannerInput(strategy: LoanPlannerInputStrategy.avalanche),
  );
  registerFallbackValue(<LoanEventInput>[]);
}

/// A `LoanExplanation` JSON object.
Map<String, Object?> explanationJson({
  String figure = 'emi',
  String formula = 'P·r·(1+r)^n ÷ ((1+r)^n − 1)',
  String result = '43391.16',
  String? exact = '43391.155303',
  String rounding = 'up',
  String? estimate,
}) => <String, Object?>{
  'figure': figure,
  'formula': formula,
  'inputs': <Object?>[
    <String, Object?>{'key': 'principal', 'symbol': 'P', 'value': '5000000.00'},
    <String, Object?>{'key': 'annual_rate', 'symbol': 'R', 'value': '8.5'},
    <String, Object?>{'key': 'tenure', 'symbol': 'n', 'value': '240'},
  ],
  'result': result,
  'exact': ?exact,
  'rounding': rounding,
  'estimate': ?estimate,
};

Map<String, Object?> _totals() => <String, Object?>{
  'installments': moneyJson('10413878.40'),
  'interest': moneyJson('5413878.40'),
  'principal': moneyJson('5000000.00'),
  'prepaid': moneyJson('0.00'),
  'capitalized': moneyJson('0.00'),
  'charges': moneyJson('0.00'),
  'paid': moneyJson('10413878.40'),
  'rounding_difference': moneyJson('-1.23'),
};

/// A `LoanRow` JSON object.
Map<String, Object?> rowJson({int number = 1, String dueOn = '2026-02-05'}) =>
    <String, Object?>{
      'number': number,
      'due_on': dueOn,
      'kind': 'installment',
      'annual_rate': '8.5',
      'emi': moneyJson('43391.16'),
      'opening': moneyJson('5000000.00'),
      'installment': moneyJson('43391.16'),
      'interest': moneyJson('35416.67'),
      'interest_exact': '35416.666667',
      'principal': moneyJson('7974.49'),
      'capitalized': moneyJson('0.00'),
      'prepayment': moneyJson('0.00'),
      'charge': moneyJson('0.00'),
      'closing': moneyJson('4992025.51'),
      'refs': <Object?>[],
    };

/// A `LoanPreview`.
LoanPreview preview({int pastDue = 0}) =>
    LoanPreview.fromJson(<String, Object?>{
      'currency': 'INR',
      'emi': moneyJson('43391.16'),
      'tenure_months': 240,
      'end_on': '2046-01-05',
      'first_due_on': '2026-02-05',
      'totals': _totals(),
      'rows': <Object?>[rowJson(), rowJson(number: 2, dueOn: '2026-03-05')],
      'past_due': pastDue,
      'explanations': <Object?>[
        explanationJson(),
        explanationJson(
          figure: 'total_interest',
          formula: 'Σ interest',
          result: '5413878.40',
          exact: null,
          rounding: 'none',
        ),
      ],
    });

Map<String, Object?> _loanBase({
  String id = 'loan-1',
  String state = 'active',
  String method = 'formula',
}) => <String, Object?>{
  'id': id,
  'lender_label': 'HDFC home loan',
  'loan_type': 'home',
  'account_id': 'acc-loan',
  'account_name': 'HDFC loan account',
  'currency': 'INR',
  'method': method,
  'state': state,
  'principal': moneyJson('5000000.00'),
  'annual_rate': '8.5',
  'emi': moneyJson('43391.16'),
  'outstanding': moneyJson('4992025.51'),
  'total_interest': moneyJson('5413878.40'),
  'end_on': '2046-01-05',
  'installments': 240,
  'paid_installments': 1,
  'overdue_installments': 0,
  'next_due': <String, Object?>{
    'number': 2,
    'due_on': '2026-12-05',
    'amount': moneyJson('43391.16'),
    'status': 'upcoming',
  },
  'version': 3,
  'created_at': '2026-11-01T10:00:00Z',
  'updated_at': '2026-11-01T10:00:00Z',
};

/// A `Loan` (list row).
Loan loan({String id = 'loan-1', String state = 'active'}) =>
    Loan.fromJson(_loanBase(id: id, state: state));

/// A `LoanDetail`.
LoanDetail loanDetail({
  String state = 'active',
  bool matches = true,
  List<Object?> events = const <Object?>[],
  Map<String, Object?>? cardPurchase,
}) => LoanDetail.fromJson(<String, Object?>{
  ..._loanBase(state: state),
  'terms': <String, Object?>{
    'principal': moneyJson('5000000.00'),
    'annual_rate': '8.5',
    'start_on': '2026-01-01',
    'first_due_on': '2026-02-05',
    'emi_day': 5,
    'tenure_months': 240,
    'paid_through': 0,
    'lender_revision': 0,
    'schedule_version': 1,
  },
  'totals': _totals(),
  'first_emi': moneyJson('43391.16'),
  'account': <String, Object?>{
    'account_id': 'acc-loan',
    'account_name': 'HDFC loan account',
    'account_owed': moneyJson(matches ? '4992025.51' : '5000000.00'),
    'schedule_outstanding': moneyJson('4992025.51'),
    'loans_on_account': 1,
    'difference': moneyJson(matches ? '0.00' : '7974.49'),
    'matches': matches,
    'adjust_target_balance': moneyJson('-4992025.51'),
  },
  'events': events,
  'unlinked_past': 0,
  'explanations': <Object?>[
    explanationJson(),
    explanationJson(
      figure: 'outstanding',
      formula: 'closing of the last installment due on or before today',
      result: '4992025.51',
      exact: null,
      rounding: 'none',
    ),
  ],
  'warnings': <Object?>[
    if (!matches && cardPurchase == null) 'account_differs',
  ],
  'card_purchase': ?cardPurchase,
});

/// A `LoanCardPurchase` JSON object: the card purchase a card EMI loan was
/// created from.
Map<String, Object?> cardPurchaseJson({
  String kind = 'no_cost',
  String? description = 'Phone',
}) => <String, Object?>{
  'card_id': 'card-1',
  'card_name': 'HDFC Regalia',
  'transaction_id': 'tx-1',
  'purchase_on': '2026-11-10',
  'amount': moneyJson('60000.00'),
  'description': ?description,
  'kind': kind,
};

/// A `LoanComparison` (what-if).
LoanComparison comparison() => LoanComparison.fromJson(<String, Object?>{
  'currency': 'INR',
  'from_installment': 4,
  'before': <String, Object?>{
    'emi': moneyJson('43391.16'),
    'end_on': '2046-01-05',
    'installments': 240,
    'total_interest': moneyJson('5413878.40'),
    'total_paid': moneyJson('10413878.40'),
    'remaining_interest': moneyJson('5300000.00'),
    'rows': <Object?>[],
  },
  'after': <String, Object?>{
    'emi': moneyJson('43391.16'),
    'end_on': '2044-07-05',
    'installments': 222,
    'total_interest': moneyJson('4900000.00'),
    'total_paid': moneyJson('9900000.00'),
    'remaining_interest': moneyJson('4786121.60'),
    'rows': <Object?>[],
  },
  'interest_saved': moneyJson('513878.40'),
  'months_saved': 18,
  'emi_change': moneyJson('0.00'),
  'explanations': <Object?>[
    explanationJson(
      figure: 'interest_saved',
      formula: 'before.total_interest − after.total_interest',
      result: '513878.40',
      exact: null,
      rounding: 'none',
    ),
  ],
});

/// A `LoansSummary`.
LoansSummary loansSummary({int active = 1}) =>
    LoansSummary.fromJson(<String, Object?>{
      'active_count': active,
      'overdue_count': 0,
      'due_soon_count': active == 0 ? 0 : 1,
      'outstanding': <Object?>[
        if (active > 0) moneyJson('4992025.51'),
        if (active > 0) moneyJson('1200.00', currency: 'USD'),
      ],
      'monthly_emi': <Object?>[if (active > 0) moneyJson('43391.16')],
      'next_emi': active == 0
          ? null
          : <String, Object?>{
              'loan_id': 'loan-1',
              'lender_label': 'HDFC home loan',
              'number': 2,
              'due_on': '2026-12-05',
              'amount': moneyJson('43391.16'),
              'status': 'due',
            },
      'debt_free': <Object?>[
        if (active > 0)
          <String, Object?>{'currency': 'INR', 'end_on': '2046-01-05'},
      ],
    });

/// A `LoanPlannerSetup` with one loan and one card; [cardInLoans] is what
/// the card's EMIs still owe (left out of its balance).
LoanPlannerSetup plannerSetup({String? cardInLoans}) =>
    LoanPlannerSetup.fromJson(<String, Object?>{
      'currencies': <Object?>['INR'],
      'debts': <Object?>[
        <String, Object?>{
          'id': 'loan-1',
          'kind': 'loan',
          'label': 'HDFC home loan',
          'currency': 'INR',
          'balance': moneyJson('4992025.51'),
          'annual_rate': '8.5',
          'min_payment': moneyJson('43391.16'),
          'needs_terms': false,
          'source': 'loan',
        },
        <String, Object?>{
          'id': 'card-1',
          'kind': 'card',
          'label': 'ICICI card',
          'currency': 'INR',
          'balance': moneyJson('50000.00'),
          if (cardInLoans != null) 'in_loans': moneyJson(cardInLoans),
          'needs_terms': true,
          'source': 'account',
        },
      ],
      'preset': <String, Object?>{
        'strategy': 'avalanche',
        'custom_order': <Object?>[],
        'excluded': <Object?>[],
        'cards': <Object?>[],
        'saved': false,
      },
    });

Map<String, Object?> _month(
  int n,
  String month,
  int loanMinor,
  int cardMinor,
) => <String, Object?>{
  'n': n,
  'month': month,
  'opening': moneyJson('100.00'),
  'interest': moneyJson('1.00'),
  'payment': moneyJson('10.00'),
  'closing': moneyJson('91.00'),
  'interest_minor': <Object?>[50, 50],
  'payment_minor': <Object?>[500, 500],
  'balance_minor': <Object?>[loanMinor, cardMinor],
};

/// A `LoanPlannerResult` of [months] months (unfinished when
/// [finished] is false).
LoanPlannerResult plannerResult({bool finished = true}) =>
    LoanPlannerResult.fromJson(<String, Object?>{
      'currency': 'INR',
      'start_month': '2026-12',
      'comparison': <Object?>[
        <String, Object?>{
          'strategy': 'avalanche',
          'finished': finished,
          'months': 2,
          'total_interest': moneyJson('2.00'),
          'total_paid': moneyJson('20.00'),
          'monthly_budget': moneyJson('10.00'),
          'interest_saved': moneyJson('0.50'),
          'debt_free_on': finished ? '2027-01' : null,
        },
      ],
      'plan': <String, Object?>{
        'strategy': 'avalanche',
        'order': <Object?>['card-1', 'loan-1'],
        'debts': <Object?>[
          <String, Object?>{
            'id': 'loan-1',
            'kind': 'loan',
            'label': 'HDFC home loan',
            'balance': moneyJson('15.00'),
            'annual_rate': '8.5',
            'min_payment': moneyJson('5.00'),
            'interest': moneyJson('1.00'),
            'payoff_on': finished ? '2027-01' : null,
          },
          <String, Object?>{
            'id': 'card-1',
            'kind': 'card',
            'label': 'ICICI card',
            'balance': moneyJson('5.00'),
            'annual_rate': '42',
            'min_payment': moneyJson('5.00'),
            'interest': moneyJson('1.00'),
            'payoff_on': finished ? '2026-12' : null,
          },
        ],
        'monthly_budget': moneyJson('10.00'),
        'finished': finished,
        'diverging': !finished,
        'months': 2,
        'total_interest': moneyJson('2.00'),
        'total_paid': moneyJson('20.00'),
        'debt_free_on': finished ? '2027-01' : null,
        'months_detail': <Object?>[
          _month(1, '2026-12', 1000, 250),
          _month(2, '2027-01', 0, 0),
        ],
      },
      'excluded': <Object?>[],
      'explanations': <Object?>[
        explanationJson(
          figure: 'planner_total_interest',
          formula: 'Σ monthly interest',
          result: '2.00',
          exact: null,
          rounding: 'none',
          estimate: 'planner_assumptions',
        ),
      ],
      'assumptions': <Object?>['rates_fixed', 'loan_minimum_is_current_emi'],
    });

/// A `LoanEvent` JSON object ([kind] `prepayment`, `rate_change`,
/// `moratorium` or `foreclosure`; [status] `planned`, `recorded` or
/// `voided`).
Map<String, Object?> eventJson({
  required String id,
  required String kind,
  required String status,
  String createdAt = '2026-11-02T10:00:00Z',
}) => <String, Object?>{
  'id': id,
  'kind': kind,
  'status': status,
  'monthly': false,
  'created_at': createdAt,
  if (kind == 'prepayment') ...<String, Object?>{
    'on': '2027-03-10',
    'amount': moneyJson('50000.00'),
    'mode': 'reduce_tenure',
  },
  if (kind == 'rate_change') ...<String, Object?>{
    'annual_rate': '9.25',
    'from_installment': 4,
    'mode': 'keep_emi',
  },
};

/// A read lender table of [rows] rows, with one line that could not be
/// read.
LoanLenderCsvResult lenderCsvResult({int rows = 2}) =>
    LoanLenderCsvResult.fromJson(<String, Object?>{
      'problems': <Object?>[
        <String, Object?>{'line': 4, 'problem': 'date'},
      ],
      'rows': <Object?>[
        for (int n = 1; n <= rows; n++)
          <String, Object?>{
            'number': n,
            'due_on': '2026-0${n + 1}-05',
            'installment': moneyJson('43391.16'),
            'interest': moneyJson('35416.67'),
            'principal': moneyJson('7974.49'),
          },
      ],
    });

import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/year_in_review/data/year_in_review_api.dart';

/// Year in Review API mock.
class MockYearInReviewApi extends Mock implements YearInReviewApi {}

/// Registers fallback values for the Year in Review inputs.
void registerYearInReviewFallbacks() {
  registerFallbackValue(
    const YearReviewSettingsInput(
      version: 0,
      yearlyNotification: true,
      monthlyNotification: false,
      dashboardPinned: false,
    ),
  );
}

/// A money JSON object.
Map<String, Object?> moneyJson(String amount, [String currency = 'INR']) =>
    <String, Object?>{
      'amount': amount,
      'amount_minor': (double.parse(amount) * 100).round(),
      'currency': currency,
    };

/// A period JSON object (calendar year 2025 by default).
Map<String, Object?> periodJson({
  String key = '2025',
  String kind = 'calendar_year',
  int year = 2025,
  int? month,
  bool complete = true,
}) => <String, Object?>{
  'key': key,
  'kind': kind,
  'year': year,
  'month': ?month,
  'label': key,
  'from': kind == 'financial_year' ? '$year-04-01' : '$year-01-01',
  'to': kind == 'financial_year' ? '${year + 1}-03-31' : '$year-12-31',
  'available_from': '$year-12-01',
  'complete': complete,
};

/// An overview with one year, one financial year and one month.
YearReviewOverview overview({
  bool hasData = true,
  bool dashboardCard = true,
  bool featured = true,
  int version = 3,
  bool monthly = false,
}) => YearReviewOverview.fromJson(<String, Object?>{
  'today': '2026-11-19',
  'timezone': 'Asia/Kolkata',
  'has_data': hasData,
  if (featured && hasData) 'featured': periodJson(),
  'years': hasData ? <Object?>[periodJson()] : <Object?>[],
  'financial_years': hasData
      ? <Object?>[
          periodJson(key: 'FY2025', kind: 'financial_year', complete: false),
        ]
      : <Object?>[],
  'months': hasData
      ? <Object?>[
          periodJson(key: '2026-10', kind: 'month', year: 2026, month: 10),
        ]
      : <Object?>[],
  'next_year_opens_on': '2026-12-01',
  'in_season': false,
  'dashboard_card': dashboardCard,
  'settings': <String, Object?>{
    'yearly_notification': true,
    'monthly_notification': monthly,
    'dashboard_pinned': false,
    'version': version,
  },
});

const List<String> _allSections = <String>[
  'money',
  'top_categories',
  'top_merchants',
  'months',
  'no_spend',
  'subscriptions',
  'goals',
  'think_twice',
  'groups',
  'cash_drawer',
  'loan_interest',
  'card_interest',
  'net_worth',
  'reimbursements',
];

/// A recap of 2025 listing [sections] (every section by default). Fields
/// of unlisted sections are left out or empty, as the API sends them.
YearReviewRecap recap({
  List<String> sections = _allSections,
  bool complete = true,
}) {
  bool has(String s) => sections.contains(s);
  return YearReviewRecap.fromJson(<String, Object?>{
    'period': periodJson(complete: complete),
    'timezone': 'Asia/Kolkata',
    'generated_at': '2026-11-19T10:00:00Z',
    'reimbursement_view': 'net',
    'sections': sections,
    'money': has('money')
        ? <Object?>[
            <String, Object?>{
              'currency': 'INR',
              'money_in': moneyJson('120000.00'),
              'money_out': moneyJson('92400.00'),
              'net': moneyJson('27600.00'),
              'savings_rate_bp': 2300,
              'transaction_count': 412,
            },
          ]
        : <Object?>[],
    'top_categories': has('top_categories')
        ? <Object?>[
            <String, Object?>{
              'rank': 1,
              'currency': 'INR',
              'name': 'Groceries',
              'amount': moneyJson('30000.00'),
              'share_bp': 3247,
              'count': 80,
            },
          ]
        : <Object?>[],
    'top_merchants': has('top_merchants')
        ? <Object?>[
            <String, Object?>{
              'rank': 1,
              'currency': 'INR',
              'name': 'Corner Store',
              'amount': moneyJson('12000.00'),
              'count': 40,
            },
          ]
        : <Object?>[],
    'months': has('months')
        ? <Object?>[
            <String, Object?>{
              'currency': 'INR',
              'months_with_spending': 12,
              'biggest': <String, Object?>{
                'month': '2025-10',
                'amount': moneyJson('15000.00'),
              },
              'quietest': <String, Object?>{
                'month': '2025-02',
                'amount': moneyJson('4000.00'),
              },
            },
          ]
        : <Object?>[],
    if (has('no_spend'))
      'no_spend': <String, Object?>{
        'days': 41,
        'tracked_days': 365,
        'spend_days': 324,
        'no_spend_bp': 1123,
        'longest_streak': 12,
        'streak_from': '2025-03-01',
        'streak_to': '2025-03-12',
        'counted_from': '2025-01-01',
        'counted_to': '2025-12-31',
      },
    if (has('subscriptions'))
      'subscriptions': <String, Object?>{
        'cost': <Object?>[moneyJson('9000.00')],
        'payments': 24,
        'subscriptions': 3,
        'cancelled': 2,
      },
    if (has('goals')) 'goals': <String, Object?>{'count': 3},
    if (has('think_twice'))
      'think_twice': <String, Object?>{
        'kept': <Object?>[moneyJson('5000.00')],
        'items': 5,
      },
    if (has('groups'))
      'groups': <String, Object?>{'expenses_split': 14, 'settle_ups': 8},
    if (has('cash_drawer'))
      'cash_drawer': <String, Object?>{
        'unexplained': <Object?>[moneyJson('700.00')],
      },
    if (has('loan_interest'))
      'loan_interest': <String, Object?>{
        'paid': <Object?>[moneyJson('18000.00')],
        'count': 12,
      },
    if (has('card_interest'))
      'card_interest': <String, Object?>{
        'paid': <Object?>[moneyJson('1500.00')],
        'count': 2,
      },
    if (has('net_worth'))
      'net_worth': <String, Object?>{
        'start_date': '2025-01-01',
        'end_date': '2025-12-31',
        'end_live': false,
        'currencies': <Object?>[
          <String, Object?>{
            'currency': 'INR',
            'start': moneyJson('500000.00'),
            'end': moneyJson('560000.00'),
            'change': moneyJson('60000.00'),
            'change_bp': 1200,
          },
        ],
      },
    if (has('reimbursements'))
      'reimbursements': <String, Object?>{
        'recovered': <Object?>[moneyJson('3000.00')],
        'claims': 2,
      },
    'how_we_counted': <Object?>[
      if (has('money'))
        <String, Object?>{
          'figure': 'money_in',
          'section': 'money',
          'rule': 'server rule',
          'source': '/analytics/cash-flow',
        },
    ],
  });
}

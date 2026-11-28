import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/health_check/data/health_check_api.dart';

/// Money Health Check fixtures shaped like the contract (tests only).

Map<String, Object?> money(String amount, [String currency = 'INR']) =>
    <String, Object?>{
      'amount': amount,
      'amount_minor': int.parse(amount.replaceAll('.', '')),
      'currency': currency,
    };

Map<String, Object?> ratio(int good, int attention, {bool lower = false}) =>
    <String, Object?>{
      'unit': 'percent_bp',
      'direction': lower ? 'lower_is_better' : 'higher_is_better',
      'good_bp': good,
      'attention_bp': attention,
      'is_default': true,
    };

Map<String, Object?> thresholdsJson() => <String, Object?>{
  'cushion': <String, Object?>{
    'unit': 'months',
    'direction': 'higher_is_better',
    'good_months': '6.00',
    'attention_months': '3.00',
    'is_default': true,
  },
  'savings_rate': ratio(2000, 1000),
  'debt_load': ratio(3000, 4000, lower: true),
  'card_utilization': ratio(3000, 5000, lower: true),
  'budgets_kept': ratio(8000, 5000),
  'bills_on_time': ratio(9500, 8000),
  'cover_on_record': <String, Object?>{
    'unit': 'cover_kinds',
    'direction': 'higher_is_better',
    'required': <String>['health', 'life'],
    'is_default': true,
  },
  'records_up_to_date': <String, Object?>{
    'unit': 'days_and_share',
    'direction': 'lower_is_better',
    'good_days': 7,
    'good_uncategorized_bp': 500,
    'attention_days': 30,
    'is_default': true,
  },
};

const Map<String, Object?> _months = <String, Object?>{
  'code': 'last_3_full_months',
  'from': '2026-08-01',
  'to': '2026-10-31',
};

Map<String, Object?> measureJson(
  String key, {
  Map<String, Object?> extra = const <String, Object?>{},
}) {
  final Map<String, Object?> th =
      thresholdsJson()[key]! as Map<String, Object?>;
  return <String, Object?>{
    'key': key,
    'band': 'good',
    'rounding': th['direction'] == 'lower_is_better' ? 'up' : 'down',
    'thresholds': th,
    'formula_code': '${key}_v1',
    'formula': 'English formula',
    'inputs': <Object?>[],
    'period': _months,
    'not_included': <String>[],
    'link': '/accounts',
    ...switch (key) {
      'cushion' => <String, Object?>{
        'band': 'watch',
        'value_months': '4.87',
        'inputs': <Object?>[
          <String, Object?>{
            'label_code': 'liquid_balance',
            'amount': money('194848.50'),
            'link': '/accounts',
          },
          <String, Object?>{
            'label_code': 'months_recorded',
            'count': 3,
            'link': '/transactions',
          },
        ],
        'parts': <Object?>[
          <String, Object?>{
            'kind': 'account',
            'id': 'a1',
            'label': 'Wallet',
            'amount': money('19850.00'),
            'link': '/accounts/a1',
          },
        ],
        'not_included': <String>['EUR'],
      },
      'savings_rate' => <String, Object?>{
        'value_bp': 3499,
        'link': '/analytics',
      },
      'debt_load' => <String, Object?>{'value_bp': 1600, 'link': '/loans'},
      'card_utilization' => <String, Object?>{
        'value_bp': 2000,
        'link': '/cards',
      },
      'budgets_kept' => <String, Object?>{
        'band': 'watch',
        'value_bp': 6666,
        'link': '/budgets',
      },
      'bills_on_time' => <String, Object?>{
        'band': 'attention',
        'value_bp': 3333,
        'link': '/planning/bills',
      },
      'cover_on_record' => <String, Object?>{
        'band': 'watch',
        'rounding': 'none',
        'value_count': 1,
        'value_of': 2,
        'link': '/insurance',
        'inputs': <Object?>[
          <String, Object?>{
            'label_code': 'health_cover_recorded',
            'count': 1,
            'link': '/insurance',
          },
        ],
      },
      _ => <String, Object?>{
        'band': 'watch',
        'value_days': 0,
        'uncategorized_bp': 5000,
        'link': '/transactions',
      },
    },
    ...extra,
  };
}

const List<String> keys = <String>[
  'cushion',
  'savings_rate',
  'debt_load',
  'card_utilization',
  'budgets_kept',
  'bills_on_time',
  'cover_on_record',
  'records_up_to_date',
];

Map<String, Object?> checkJson({
  List<Map<String, Object?>>? measures,
  Map<String, Object?>? headline,
  bool savedToday = false,
}) => <String, Object?>{
  'as_of': '2026-11-28',
  'base_currency': 'INR',
  'headline':
      headline ??
      <String, Object?>{
        'good': 3,
        'shown': 8,
        'watch': 4,
        'attention': 1,
        'not_enough_data': 0,
      },
  'measures':
      measures ?? <Object?>[for (final String k in keys) measureJson(k)],
  'reimbursement_view': 'net',
  'liquid_source': 'default',
  'settings_version': 1,
  'snapshots': <String, Object?>{
    'saved_today': savedToday,
    'next_monthly_on': '2026-12-01',
    'count': savedToday ? 1 : 0,
    if (savedToday) 'last_snapshot_on': '2026-11-28',
  },
  'note_codes': <String>['rules_of_thumb', 'not_advice', 'base_currency_only'],
};

HealthCheck check({
  bool savedToday = false,
  List<Map<String, Object?>>? measures,
  Map<String, Object?>? headline,
}) => HealthCheck.fromJson(
  checkJson(savedToday: savedToday, measures: measures, headline: headline),
);

/// Nothing recorded: every measure names what is missing.
HealthCheck emptyCheck() => check(
  headline: <String, Object?>{
    'good': 0,
    'shown': 8,
    'watch': 0,
    'attention': 1,
    'not_enough_data': 7,
  },
  measures: <Map<String, Object?>>[
    for (final (String k, String reason) in <(String, String)>[
      ('cushion', 'essential_categories_not_chosen'),
      ('savings_rate', 'months_not_recorded'),
      ('debt_load', 'months_not_recorded'),
      ('card_utilization', 'no_cards'),
      ('budgets_kept', 'no_closed_budget_periods'),
      ('bills_on_time', 'no_bills_due'),
      ('records_up_to_date', 'no_transactions'),
    ])
      <String, Object?>{
        ...measureJson(k),
        'band': 'not_enough_data',
        'reason': reason,
        'value_bp': null,
        'value_months': null,
        'value_days': null,
        'uncategorized_bp': null,
        if (k == 'cushion') 'link': '/health/settings',
      },
    measureJson(
      'cover_on_record',
      extra: <String, Object?>{'band': 'attention', 'value_count': 0},
    ),
  ],
);

HealthCheckSummary hcSummary({
  List<String> attention = const <String>['bills_on_time'],
  int shown = 8,
}) => HealthCheckSummary.fromJson(<String, Object?>{
  'as_of': '2026-11-28',
  'headline': <String, Object?>{
    'good': 3,
    'shown': shown,
    'watch': 4,
    'attention': 1,
    'not_enough_data': 0,
  },
  'attention': attention,
});

HealthCheckSettings hcSettings({int version = 0}) =>
    HealthCheckSettings.fromJson(<String, Object?>{
      'thresholds': thresholdsJson(),
      'defaults': thresholdsJson(),
      'liquid_source': 'default',
      'accounts': <Object?>[
        <String, Object?>{
          'account_id': 'a1',
          'name': 'Wallet',
          'account_type': 'cash',
          'currency': 'INR',
          'is_liability': false,
          'liquid': true,
        },
        <String, Object?>{
          'account_id': 'c1',
          'name': 'Regalia',
          'account_type': 'credit_card',
          'currency': 'INR',
          'is_liability': true,
          'liquid': false,
        },
      ],
      'categories': <Object?>[
        <String, Object?>{
          'category_id': 'r1',
          'name': 'Rent',
          'essential': false,
        },
        <String, Object?>{
          'category_id': 'g1',
          'name': 'Groceries',
          'essential': false,
        },
      ],
      'hidden_measures': <String>[],
      'notify_monthly': false,
      'version': version,
    });

HealthMeasureHistory hcHistory({bool empty = false}) =>
    HealthMeasureHistory.fromJson(<String, Object?>{
      'key': 'cushion',
      'current': measureJson('cushion'),
      'points': empty
          ? <Object?>[]
          : <Object?>[
              <String, Object?>{
                'snapshot_id': 's1',
                'taken_on': '2026-10-01',
                'kind': 'monthly',
                'band': 'attention',
                'value_months': '2.50',
                'thresholds': thresholdsJson()['cushion'],
              },
              <String, Object?>{
                'snapshot_id': 's2',
                'taken_on': '2026-11-01',
                'kind': 'manual',
                'band': 'watch',
                'value_months': '4.87',
                'thresholds': thresholdsJson()['cushion'],
              },
            ],
    });

/// A recording fake of the Health check API.
class FakeHealthCheckApi implements HealthCheckApi {
  FakeHealthCheckApi({HealthCheck? value, this.failWith})
    : value = value ?? check();

  HealthCheck value;
  Exception? failWith;
  final List<String> snapshotKeys = <String>[];
  final List<HealthCheckSettingsInput> saved = <HealthCheckSettingsInput>[];

  @override
  Future<HealthCheck> get() async {
    if (failWith != null) {
      throw failWith!;
    }
    return value;
  }

  @override
  Future<HealthCheckSummary> summary() async => summaryValue;

  HealthCheckSummary summaryValue = hcSummary();

  @override
  Future<HealthMeasureHistory> history(String key) async => historyValue;

  HealthMeasureHistory historyValue = hcHistory();

  @override
  Future<HealthSnapshot> saveSnapshot({required String key}) async {
    snapshotKeys.add(key);
    value = check(savedToday: true);
    return HealthSnapshot.fromJson(<String, Object?>{
      'id': 's9',
      'taken_on': '2026-11-28',
      'kind': 'manual',
      'base_currency': 'INR',
      'settings_version': 1,
      'headline': <String, Object?>{
        'good': 3,
        'shown': 8,
        'watch': 4,
        'attention': 1,
        'not_enough_data': 0,
      },
      'measures': <Object?>[],
      'created_at': '2026-11-28T10:00:00Z',
    });
  }

  @override
  Future<HealthCheckSettings> settings() async => settingsValue;

  HealthCheckSettings settingsValue = hcSettings();

  @override
  Future<HealthCheckSettings> saveSettings(
    HealthCheckSettingsInput input,
  ) async {
    saved.add(input);
    return settingsValue;
  }
}

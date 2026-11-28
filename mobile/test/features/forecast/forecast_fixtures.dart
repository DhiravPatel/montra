import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/routes/forecast_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';
import 'package:montra_mobile/features/forecast/data/forecast_api.dart';

import '../../helpers/fakes.dart';
import '../../helpers/finance_fakes.dart';

const String bankId = '11111111-1111-4111-8111-111111111111';
const String cardId = '22222222-2222-4222-8222-222222222222';
const String walletId = '33333333-3333-4333-8333-333333333333';
const String plannedPastId = '44444444-4444-4444-8444-444444444444';
const String plannedUpcomingId = '55555555-5555-4555-8555-555555555555';
const String plannedDoneId = '66666666-6666-4666-8666-666666666666';
const String plannedNewId = '99999999-9999-4999-8999-999999999999';
const String txnId = '77777777-7777-4777-8777-777777777777';
const String billId = '88888888-8888-4888-8888-888888888888';

const String today = '2026-11-21';

/// Money JSON from integer minor units (no floating point).
Map<String, Object?> m(int minor, [String currency = 'INR']) {
  final String sign = minor < 0 ? '-' : '';
  final int abs = minor.abs();
  return <String, Object?>{
    'amount': '$sign${abs ~/ 100}.${(abs % 100).toString().padLeft(2, '0')}',
    'amount_minor': minor,
    'currency': currency,
  };
}

String day(int offset) =>
    LocalDates.format(DateTime(2026, 11, 21).add(Duration(days: offset)));

/// 31 days: the bank account drops on day 5 (rent) under its 5,000 buffer
/// for days 5–7, then salary on day 8.
List<Object?> _bankDays() => <Object?>[
  for (int i = 0; i <= 30; i++)
    <String, Object?>{
      'date': day(i),
      'balance': m(i < 5 ? 2000000 : (i < 8 ? 400000 : 6400000)),
      'change': m(i == 5 ? -1600000 : (i == 8 ? 6000000 : 0)),
      'low': i >= 5 && i < 8,
    },
];

List<Object?> _cardDays() => <Object?>[
  for (int i = 0; i <= 30; i++)
    <String, Object?>{
      'date': day(i),
      'balance': m(-500000),
      'change': m(0),
      'low': false,
    },
];

Map<String, Object?> safeJson({bool short = false, bool noIncome = false}) =>
    <String, Object?>{
      'currency': 'INR',
      'amount': m(short ? 0 : 1100000),
      'short': short,
      if (short) 'short_by': m(250000),
      'before': noIncome ? day(30) : day(8),
      'balance': m(2000000),
      'outflows': m(short ? 1750000 : 400000),
      'buffers': m(500000),
      'window_from': today,
      'window_to': noIncome ? day(30) : day(7),
      if (!noIncome) 'next_income_on': day(8),
      'no_income_in_horizon': noIncome,
      'accounts': <Object?>[
        <String, Object?>{
          'account_id': bankId,
          'name': 'HDFC Savings',
          'balance': m(2000000),
          'buffer': m(500000),
        },
      ],
      'items': <Object?>[
        <String, Object?>{
          'key': 'bill:$billId:${day(5)}',
          'source_kind': 'bill',
          'label': 'Rent',
          'date': day(5),
          'amount': m(400000),
          'link': '/planning/bills/$billId',
        },
      ],
      'income_not_counted': <Object?>[],
      'formula': 'balance − outflows − buffers',
      'formula_code': 'balance_minus_outflows_minus_buffers',
    };

Map<String, Object?> _item(
  String key,
  String label,
  int offset, {
  String kind = 'bill',
  String direction = 'out',
  int minor = 400000,
  String basis = 'fixed',
  String source = 'item',
  String? link,
  bool overdue = false,
}) => <String, Object?>{
  'key': key,
  'source_kind': kind,
  'label': label,
  'date': day(offset),
  'due_on': day(offset),
  'overdue': overdue,
  // Weeks start on Monday: 16, 23 and 30 November 2026.
  'week_of': offset < 2 ? day(-5) : (offset < 9 ? day(2) : day(9)),
  'direction': direction,
  'amount': m(minor),
  'amount_basis': basis,
  'account_id': bankId,
  'account_name': 'HDFC Savings',
  'account_source': source,
  'link': ?link,
};

CashForecast forecastFixture({
  bool hasAccounts = true,
  bool short = false,
  bool noIncome = false,
  bool whatIf = false,
  Set<String> off = const <String>{},
}) => CashForecast.fromJson(<String, Object?>{
  'today': today,
  'to': day(30),
  'horizon_days': 30,
  'include_pending': true,
  'pending_count': 1,
  'what_if': whatIf,
  'has_accounts': hasAccounts,
  'spending_source': 'chosen',
  'accounts': !hasAccounts
      ? <Object?>[]
      : <Object?>[
          <String, Object?>{
            'account_id': bankId,
            'name': 'HDFC Savings',
            'account_type': 'bank',
            'is_liability': false,
            'currency': 'INR',
            'spending': true,
            'opening': m(2000000),
            'pending_net': m(-10000),
            'closing': m(6400000),
            'buffer': m(500000),
            'lowest': <String, Object?>{'date': day(5), 'balance': m(400000)},
            'low_days': 3,
            'low_stretches': <Object?>[
              <String, Object?>{
                'from': day(5),
                'to': day(7),
                'days': 3,
                'lowest': m(400000),
                'lowest_on': day(5),
              },
            ],
            'days': _bankDays(),
            'counted_items': 2,
            'default_for_unassigned': true,
          },
          <String, Object?>{
            'account_id': cardId,
            'name': 'Visa card',
            'account_type': 'credit_card',
            'is_liability': true,
            'currency': 'INR',
            'spending': false,
            'opening': m(-500000),
            'pending_net': m(0),
            'closing': m(-500000),
            'lowest': <String, Object?>{'date': today, 'balance': m(-500000)},
            'low_days': 0,
            'low_stretches': <Object?>[],
            'days': _cardDays(),
            'counted_items': 0,
            'default_for_unassigned': false,
          },
        ],
  'currencies': !hasAccounts
      ? <Object?>[]
      : <Object?>[
          <String, Object?>{
            'currency': 'INR',
            'opening': m(2000000),
            'closing': m(6400000),
            'lowest': <String, Object?>{'date': day(5), 'balance': m(400000)},
            'days': _bankDays(),
            'accounts': 1,
          },
        ],
  'items': !hasAccounts
      ? <Object?>[]
      : <Object?>[
          if (!off.contains('bill:$billId:${day(5)}'))
            _item(
              'bill:$billId:${day(5)}',
              'Rent',
              5,
              link: '/planning/bills/$billId',
            ),
          _item(
            'recurring:salary:${day(8)}',
            'Salary',
            8,
            kind: 'recurring',
            direction: 'in',
            minor: 6000000,
          ),
          _item(
            'subscription:music:${day(12)}',
            'Music',
            12,
            kind: 'subscription',
            minor: 11900,
            basis: 'estimate_last_amount',
            source: 'forecast_default',
          ),
        ],
  'excluded': <Object?>[
    if (off.contains('bill:$billId:${day(5)}'))
      <String, Object?>{
        'key': 'bill:$billId:${day(5)}',
        'source_kind': 'bill',
        'label': 'Rent',
        'due_on': day(5),
        'direction': 'out',
        'amount': m(400000),
        'reason': 'switched_off',
      },
    <String, Object?>{
      'key': 'bill:power:${day(10)}',
      'source_kind': 'bill',
      'label': 'Electricity',
      'due_on': day(10),
      'direction': 'out',
      'reason': 'amount_unknown',
    },
    <String, Object?>{
      'key': 'loan_emi:car:${day(15)}',
      'source_kind': 'loan_emi',
      'label': 'Car loan',
      'due_on': day(15),
      'direction': 'out',
      'amount': m(1200000),
      'reason': 'no_account',
    },
  ],
  'excluded_counts': <String, Object?>{
    'total': 2,
    'amount_unknown': 1,
    'no_account': 1,
    'account_inactive': 0,
    'currency_mismatch': 0,
    'billed_to_card': 0,
    'switched_off': off.length,
  },
  'safe_to_spend': !hasAccounts
      ? <Object?>[]
      : <Object?>[safeJson(short: short, noIncome: noIncome)],
  'low_days': hasAccounts ? 3 : 0,
  if (hasAccounts) 'first_low_on': day(5),
  'notes': <Object?>[
    'Only scheduled and planned items are counted; everyday spending is not predicted.',
    'Estimates are labelled.',
  ],
  'note_codes': <Object?>['only_scheduled_counted', 'estimates_labelled'],
  'generated_at': '2026-11-21T08:00:00Z',
  'settings_version': 2,
});

SafeToSpendSummary summaryFixture({
  bool hasAccounts = true,
  bool short = false,
}) => SafeToSpendSummary.fromJson(<String, Object?>{
  'today': today,
  'to': day(30),
  'horizon_days': 30,
  'has_accounts': hasAccounts,
  'spending_source': 'chosen',
  'safe_to_spend': hasAccounts
      ? <Object?>[safeJson(short: short)]
      : <Object?>[],
  'low_days': hasAccounts ? 3 : 0,
  if (hasAccounts) 'first_low_on': day(5),
  'excluded_count': hasAccounts ? 2 : 0,
});

PlannedItem plannedItem(
  String id,
  String label, {
  String state = 'upcoming',
  String status = 'open',
  int offset = 10,
  String direction = 'expense',
  bool accountActive = true,
  String? transactionId,
}) => PlannedItem.fromJson(<String, Object?>{
  'id': id,
  'label': label,
  'direction': direction,
  'amount': m(250000),
  'planned_on': day(offset),
  'account_id': bankId,
  'account_name': 'HDFC Savings',
  'account_active': accountActive,
  'status': status,
  'state': state,
  'transaction_id': ?transactionId,
  'version': 3,
  'created_at': '2026-11-01T00:00:00Z',
  'updated_at': '2026-11-01T00:00:00Z',
});

List<PlannedItem> plannedFixture() => <PlannedItem>[
  plannedItem(plannedUpcomingId, 'School fees', offset: 20),
  plannedItem(
    plannedPastId,
    'Bonus',
    state: 'past_due',
    offset: -3,
    direction: 'income',
  ),
  plannedItem(
    plannedDoneId,
    'Car service',
    state: 'done',
    status: 'done',
    offset: -10,
    transactionId: txnId,
  ),
];

CashForecastSettings settingsFixture() =>
    CashForecastSettings.fromJson(<String, Object?>{
      'horizon_days': 30,
      'include_pending': true,
      'alert_low_balance': false,
      'alert_planned_overdue': false,
      'spending_source': 'chosen',
      'version': 3,
      'accounts': <Object?>[
        <String, Object?>{
          'account_id': bankId,
          'name': 'HDFC Savings',
          'account_type': 'bank',
          'is_liability': false,
          'currency': 'INR',
          'spending': true,
          'buffer': m(500000),
          'default_for_unassigned': true,
        },
        <String, Object?>{
          'account_id': walletId,
          'name': 'Wallet',
          'account_type': 'digital_wallet',
          'is_liability': false,
          'currency': 'INR',
          'spending': false,
          'buffer': m(0),
          'default_for_unassigned': false,
        },
        <String, Object?>{
          'account_id': cardId,
          'name': 'Visa card',
          'account_type': 'credit_card',
          'is_liability': true,
          'currency': 'INR',
          'spending': false,
          'buffer': m(0),
          'default_for_unassigned': false,
        },
      ],
    });

PlannedItemLinkCandidate candidateFixture() =>
    PlannedItemLinkCandidate.fromJson(<String, Object?>{
      'transaction_id': txnId,
      'local_date': day(-2),
      'amount': m(250000),
      'account_id': bankId,
      'account_name': 'HDFC Savings',
      'merchant_name': 'Employer payroll',
      'same_amount': true,
      'same_account': true,
    });

/// A fake Forecast API that records every call.
class FakeForecastApi implements ForecastApi {
  FakeForecastApi({
    this.hasAccounts = true,
    this.short = false,
    this.noIncome = false,
    this.forecastError,
    this.createError,
    this.summaryError,
    List<PlannedItem>? items,
  }) : items = items ?? plannedFixture();

  final bool hasAccounts;
  final bool short;
  final bool noIncome;

  /// Thrown by `GET /forecast` while set (clear it to let a retry work).
  ApiException? forecastError;

  /// Thrown by `POST /forecast/planned` while set.
  ApiException? createError;

  /// Thrown by `GET /forecast/safe-to-spend` while set.
  ApiException? summaryError;

  List<PlannedItem> items;

  int forecastCalls = 0;
  int summaryCalls = 0;
  int plannedCalls = 0;
  final List<CashForecastWhatIfInput> whatIfs = <CashForecastWhatIfInput>[];
  final List<(PlannedItemInput, String)> creates =
      <(PlannedItemInput, String)>[];
  final List<(String, int, String?)> dones = <(String, int, String?)>[];
  final List<(String, int)> removes = <(String, int)>[];
  final List<CashForecastSettingsInput> savedSettings =
      <CashForecastSettingsInput>[];

  @override
  Future<CashForecast> forecast({
    int? horizonDays,
    bool? includePending,
  }) async {
    forecastCalls++;
    final ApiException? error = forecastError;
    if (error != null) {
      throw error;
    }
    return forecastFixture(
      hasAccounts: hasAccounts,
      short: short,
      noIncome: noIncome,
    );
  }

  @override
  Future<CashForecast> whatIf(CashForecastWhatIfInput input) async {
    whatIfs.add(input);
    return forecastFixture(
      short: short,
      noIncome: noIncome,
      whatIf: true,
      off: <String>{...?input.off},
    );
  }

  @override
  Future<SafeToSpendSummary> safeToSpend() async {
    summaryCalls++;
    final ApiException? error = summaryError;
    if (error != null) {
      throw error;
    }
    return summaryFixture(hasAccounts: hasAccounts, short: short);
  }

  @override
  Future<List<PlannedItem>> planned({String status = 'all'}) async {
    plannedCalls++;
    return items;
  }

  @override
  Future<PlannedItem> get(String id) async =>
      items.firstWhere((PlannedItem p) => p.id == id);

  @override
  Future<PlannedItem> create(
    PlannedItemInput input, {
    required String key,
  }) async {
    creates.add((input, key));
    final ApiException? error = createError;
    if (error != null) {
      throw error;
    }
    final PlannedItem created = plannedItem(plannedNewId, input.label);
    items = <PlannedItem>[...items, created];
    return created;
  }

  @override
  Future<PlannedItem> markDone(
    String id, {
    required int version,
    String? transactionId,
  }) async {
    dones.add((id, version, transactionId));
    final PlannedItem before = items.firstWhere((PlannedItem p) => p.id == id);
    final PlannedItem done = plannedItem(
      id,
      before.label,
      state: 'done',
      status: 'done',
      transactionId: transactionId,
    );
    items = <PlannedItem>[
      for (final PlannedItem p in items) p.id == id ? done : p,
    ];
    return done;
  }

  @override
  Future<void> remove(String id, {required int version}) async {
    removes.add((id, version));
    items = <PlannedItem>[
      for (final PlannedItem p in items)
        if (p.id != id) p,
    ];
  }

  @override
  Future<List<PlannedItemLinkCandidate>> linkCandidates(String id) async =>
      <PlannedItemLinkCandidate>[candidateFixture()];

  @override
  Future<CashForecastSettings> settings() async => settingsFixture();

  @override
  Future<CashForecastSettings> saveSettings(
    CashForecastSettingsInput input,
  ) async {
    savedSettings.add(input);
    return settingsFixture();
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

/// Overrides for a signed-in app whose Forecast API is [api].
List<Override> forecastOverrides(FakeForecastApi api) => <Override>[
  appConfigProvider.overrideWithValue(testConfig),
  connectivityMonitorProvider.overrideWithValue(FakeConnectivityMonitor()),
  secureStoreProvider.overrideWithValue(MemorySecureStore()),
  ...signedInOverrides(),
  forecastApiProvider.overrideWithValue(api),
];

/// Pumps the Forecast routes at [location] with [api], in [locale] and
/// at [textScale]. A [phone] is 360 × 780 logical pixels; otherwise the
/// view is tall enough to lay out whole screens.
Future<GoRouter> pumpForecast(
  WidgetTester tester,
  String location,
  FakeForecastApi api, {
  Locale locale = const Locale('en'),
  double textScale = 1,
  bool phone = false,
}) async {
  tester.view.physicalSize = phone
      ? const Size(1080, 2340)
      : const Size(1200, 6000);
  tester.view.devicePixelRatio = phone ? 3 : 1.5;
  addTearDown(tester.view.reset);
  final GoRouter router = GoRouter(
    initialLocation: location,
    routes: <RouteBase>[
      ...forecastRoutes(),
      // Where the empty states lead (other features' screens are not under
      // test here).
      GoRoute(
        path: AppRoutes.accounts,
        builder: (BuildContext context, GoRouterState state) =>
            const Scaffold(body: Text('Accounts screen')),
      ),
    ],
  );
  await tester.pumpWidget(
    ProviderScope(
      retry: (int retryCount, Object error) => null,
      overrides: forecastOverrides(api),
      child: MaterialApp.router(
        theme: AppTheme.light(),
        locale: locale,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        routerConfig: router,
        builder: (BuildContext context, Widget? child) => MediaQuery(
          data: MediaQuery.of(context)
              .copyWith(textScaler: TextScaler.linear(textScale)),
          child: child!,
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
  return router;
}

/// [value] (`YYYY-MM-DD`) as the screens show it in English.
String shown(String value) => LocalDates.display(value, locale: 'en');

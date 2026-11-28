import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/routes/weekly_review_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';
import 'package:montra_mobile/features/weekly_review/data/weekly_review_api.dart';

import '../../helpers/fakes.dart';
import '../../helpers/finance_fakes.dart';

/// Weekly Review fixtures shaped like the contract (tests only).
const String weekStart = '2026-11-23';
const String reviewId = 'a1a1a1a1-0000-4000-8000-000000000001';

Map<String, Object?> money(String amount, int minor, [String cur = 'INR']) =>
    <String, Object?>{'amount': amount, 'amount_minor': minor, 'currency': cur};

Map<String, Object?> weekJson() => <String, Object?>{
  'start': weekStart,
  'end': '2026-11-29',
  'timezone': 'Asia/Kolkata',
  'week_starts_on': 'monday',
};

Map<String, Object?> taskJson(
  String code,
  int count,
  String link, {
  String status = 'open',
}) => <String, Object?>{
  'code': code,
  'count': count,
  'status': status,
  'link': link,
};

Map<String, Object?> numbersJson() => <String, Object?>{
  'from': weekStart,
  'to': '2026-11-29',
  'previous_from': '2026-11-16',
  'previous_to': '2026-11-22',
  'currencies': <Object?>[
    <String, Object?>{
      'currency': 'INR',
      'spending': money('1800.00', 180000),
      'previous_spending': money('900.00', 90000),
      'spending_change': money('900.00', 90000),
      'income': money('5000.00', 500000),
      'previous_income': money('0.00', 0),
      'income_change': money('5000.00', 500000),
      'top_categories': <Object?>[
        <String, Object?>{
          'category_id': 'c0c0c0c0-0000-4000-8000-000000000001',
          'name': 'Groceries',
          'amount': money('1200.00', 120000),
          'share_bp': 6667,
          'link': '/transactions?from=2026-11-23&to=2026-11-29&category_id=c0c0c0c0-0000-4000-8000-000000000001',
        },
      ],
      'largest_transaction': <String, Object?>{
        'transaction_id': 'd0d0d0d0-0000-4000-8000-000000000001',
        'local_date': '2026-11-26',
        'merchant_name': 'FreshMart',
        'amount': money('1200.00', 120000),
        'link': '/transactions/d0d0d0d0-0000-4000-8000-000000000001',
      },
    },
  ],
  'notes': <Object?>[],
  'note_codes': <Object?>['posted_only', 'refunds_reduce_spending'],
};

Map<String, Object?> recordJson({
  String? note = 'Sorted the receipts.',
  int version = 1,
}) => <String, Object?>{
  'id': reviewId,
  'week': weekJson(),
  'counts_for_week': weekJson(),
  'finished_at': '2026-11-27T12:00:00Z',
  'tasks': <Object?>[
    <String, Object?>{
      'code': 'uncategorized_transactions',
      'count': 3,
      'status': 'open',
    },
  ],
  'open_tasks': 1,
  'note': ?note,
  'version': version,
  'numbers': numbersJson(),
};

Map<String, Object?> reviewJson({
  List<Map<String, Object?>>? tasks,
  bool finished = false,
  int streak = 2,
}) {
  final List<Map<String, Object?>> list =
      tasks ??
      <Map<String, Object?>>[
        taskJson(
          'uncategorized_transactions',
          3,
          '/transactions?type=expense,income&uncategorized=true',
        ),
        taskJson('bills_due', 1, '/planning/bills?due_within_days=7'),
        taskJson(
          'receipts_to_review',
          0,
          '/receipts?status=needs_review',
          status: 'done',
        ),
      ];
  int count(String status) =>
      list.where((Map<String, Object?> t) => t['status'] == status).length;
  return <String, Object?>{
    'week': weekJson(),
    'today': '2026-11-26',
    'status': finished ? 'finished' : 'open',
    'tasks': list,
    'open_tasks': count('open'),
    'done_tasks': count('done'),
    'skipped_tasks': count('skipped'),
    'streak': <String, Object?>{
      'weeks': streak,
      'finished_this_week': finished,
      'longest': 4,
    },
    'numbers': numbersJson(),
    if (finished) 'finished_review': recordJson(),
  };
}

/// A fake Weekly Review API that records what was sent.
class FakeWeeklyReviewApi implements WeeklyReviewApi {
  FakeWeeklyReviewApi({Map<String, Object?>? review, this.currentError})
    : review = review ?? reviewJson();

  Map<String, Object?> review;

  /// Thrown by `GET /weekly-review` while set.
  ApiException? currentError;

  /// Thrown by `POST /weekly-review/finish` while set.
  ApiException? finishError;

  /// Thrown by `GET /weekly-review/history/{id}` while set.
  ApiException? recordError;

  final List<(String, String, bool)> skips = <(String, String, bool)>[];
  final List<(WeeklyReviewFinishInput, String)> finishes =
      <(WeeklyReviewFinishInput, String)>[];
  final List<(String, String, int)> notes = <(String, String, int)>[];
  final List<WeeklyReviewSettingsInput> savedSettings =
      <WeeklyReviewSettingsInput>[];
  List<WeeklyReviewListItem> finished = <WeeklyReviewListItem>[
    WeeklyReviewListItem.fromJson(<String, Object?>{
      'id': reviewId,
      'week_start': weekStart,
      'week_end': '2026-11-29',
      'finished_at': '2026-11-27T12:00:00Z',
      'task_count': 2,
      'open_tasks': 1,
      'has_note': true,
    }),
  ];

  @override
  Future<WeeklyReview> current() async {
    final ApiException? e = currentError;
    if (e != null) {
      throw e;
    }
    return WeeklyReview.fromJson(review);
  }

  @override
  Future<WeeklyReviewSummary> summary() async {
    final WeeklyReview r = WeeklyReview.fromJson(review);
    return WeeklyReviewSummary.fromJson(<String, Object?>{
      'week': weekJson(),
      'status': r.status.json,
      'open_tasks': r.openTasks,
      'streak': review['streak'],
    });
  }

  @override
  Future<WeeklyReview> setSkip(
    String code, {
    required String weekStart,
    required bool skip,
  }) async {
    skips.add((code, weekStart, skip));
    final List<Object?> tasks = <Object?>[
      for (final Object? t in review['tasks']! as List<Object?>)
        if ((t! as Map<String, Object?>)['code'] == code)
          <String, Object?>{
            ...t as Map<String, Object?>,
            'status': skip ? 'skipped' : 'open',
          }
        else
          t,
    ];
    review = <String, Object?>{...review, 'tasks': tasks};
    return WeeklyReview.fromJson(review);
  }

  @override
  Future<WeeklyReviewRecord> finish(
    WeeklyReviewFinishInput input, {
    required String key,
  }) async {
    finishes.add((input, key));
    final ApiException? e = finishError;
    if (e != null) {
      throw e;
    }
    review = reviewJson(finished: true, streak: 3);
    return WeeklyReviewRecord.fromJson(recordJson());
  }

  @override
  Future<CursorPage<WeeklyReviewListItem>> history({String? cursor}) async =>
      CursorPage<WeeklyReviewListItem>(finished, null);

  @override
  Future<WeeklyReviewRecord> record(String id) async {
    final ApiException? e = recordError;
    if (e != null) {
      throw e;
    }
    return WeeklyReviewRecord.fromJson(recordJson());
  }

  @override
  Future<WeeklyReviewRecord> updateNote(
    String id, {
    required String note,
    required int version,
  }) async {
    notes.add((id, note, version));
    return WeeklyReviewRecord.fromJson(
      recordJson(note: note, version: version + 1),
    );
  }

  @override
  Future<WeeklyReviewSettings> settings() async =>
      WeeklyReviewSettings.fromJson(<String, Object?>{
        'reminder_enabled': false,
        'reminder_weekday': 'sunday',
        'reminder_time': '18:00',
        'timezone': 'Asia/Kolkata',
        'version': 0,
      });

  @override
  Future<WeeklyReviewSettings> saveSettings(
    WeeklyReviewSettingsInput input,
  ) async {
    savedSettings.add(input);
    return WeeklyReviewSettings.fromJson(<String, Object?>{
      'reminder_enabled': input.reminderEnabled,
      'reminder_weekday': input.reminderWeekday.json,
      'reminder_time': input.reminderTime,
      'timezone': 'Asia/Kolkata',
      'version': input.version + 1,
    });
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

/// Overrides for a signed-in app whose Weekly Review API is [api].
List<Override> weeklyReviewOverrides(FakeWeeklyReviewApi api) => <Override>[
  appConfigProvider.overrideWithValue(testConfig),
  connectivityMonitorProvider.overrideWithValue(FakeConnectivityMonitor()),
  secureStoreProvider.overrideWithValue(MemorySecureStore()),
  ...signedInOverrides(),
  weeklyReviewApiProvider.overrideWithValue(api),
];

/// Where a task opened (other features' screens are not under test here).
const String openedPrefix = 'Opened ';

/// Pumps the Weekly Review routes at [location] with [api]; any other
/// location shows "Opened " followed by that location.
Future<GoRouter> pumpReview(
  WidgetTester tester,
  String location,
  FakeWeeklyReviewApi api, {
  Locale locale = const Locale('en'),
  double textScale = 1,
  bool phone = false,
}) async {
  tester.view.physicalSize = phone
      ? const Size(1080, 2340)
      : const Size(1200, 7000);
  tester.view.devicePixelRatio = phone ? 3 : 1.5;
  addTearDown(tester.view.reset);
  final GoRouter router = GoRouter(
    initialLocation: location,
    routes: <RouteBase>[
      ...weeklyReviewRoutes(),
      GoRoute(
        path: '/:a',
        builder: (BuildContext context, GoRouterState state) =>
            Scaffold(body: Text('$openedPrefix${state.uri}')),
      ),
      GoRoute(
        path: '/:a/:b',
        builder: (BuildContext context, GoRouterState state) =>
            Scaffold(body: Text('$openedPrefix${state.uri}')),
      ),
    ],
  );
  await tester.pumpWidget(
    ProviderScope(
      retry: (int retryCount, Object error) => null,
      overrides: weeklyReviewOverrides(api),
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

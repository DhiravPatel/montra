import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/routes/automation_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';
import 'package:montra_mobile/features/automation/data/automation_api.dart';

import 'fakes.dart';

// Self-contained fixtures for the Automation Rules tests.

/// Mock of the Automation endpoints.
class MockAutomationApi extends Mock implements AutomationApi {}

/// Registers fallback values for `any()` matchers.
void registerAutomationFallbacks() {
  registerFallbackValue(
    const AutomationRuleInput(
      name: 'x',
      conditions: <AutomationCondition>[],
      actions: <AutomationAction>[],
    ),
  );
  registerFallbackValue(const AutomationRulePatch(version: 1));
  registerFallbackValue(const AutomationPreviewInput());
  registerFallbackValue(
    const AutomationRunInput(from: '2026-01-01', to: '2026-01-02', version: 1),
  );
}

/// Overrides that put a signed-in user (`en-IN`, INR) in the auth state.
List<Override> automationSignedIn() => <Override>[
  authControllerProvider.overrideWith(_SignedIn.new),
];

class _SignedIn extends AuthController {
  @override
  AuthState build() => SignedIn(user: UserDto.fromJson(userJson()));
}

/// A `Money` JSON object (INR, two decimals).
Map<String, Object?> autoMoneyJson(String amount, {String currency = 'INR'}) {
  final List<String> parts = amount.split('.');
  final String fraction = (parts.length > 1 ? parts[1] : '').padRight(2, '0');
  return <String, Object?>{
    'amount': amount,
    'amount_minor': int.parse('${parts[0]}${fraction.substring(0, 2)}'),
    'currency': currency,
  };
}

/// An `AutomationRuleDTO` JSON object.
Map<String, Object?> autoRuleJson({
  String id = 'rule-1',
  String name = 'Swiggy is food',
  bool enabled = true,
  int position = 1,
  int version = 3,
  int matches = 4,
  String? lastMatchedAt = '2026-11-10T09:00:00Z',
  List<Map<String, Object?>>? conditions,
  List<Map<String, Object?>>? actions,
}) => <String, Object?>{
  'id': id,
  'name': name,
  'enabled': enabled,
  'position': position,
  'match_mode': 'all',
  'conditions':
      conditions ??
      <Object?>[
        <String, Object?>{
          'field': 'description',
          'operator': 'contains',
          'text': 'swiggy',
        },
      ],
  'actions':
      actions ??
      <Object?>[
        <String, Object?>{
          'kind': 'set_category',
          'ref_id': 'cat-food',
          'ref_name': 'Food',
          'available': true,
          'tags': <Object?>[],
        },
      ],
  'sources': <Object?>[
    'manual',
    'import',
    'receipt',
    'recurring',
    'integration',
  ],
  'run_on_edit': false,
  'overwrite_manual': false,
  'stats': <String, Object?>{
    'matches_30d': matches,
    'last_matched_at': ?lastMatchedAt,
  },
  'version': version,
  'created_at': '2026-11-01T08:00:00Z',
  'updated_at': '2026-11-01T08:00:00Z',
};

/// An `AutomationRuleDTO`.
AutomationRuleDto autoRule({
  String id = 'rule-1',
  String name = 'Swiggy is food',
  bool enabled = true,
  int position = 1,
  int version = 3,
  int matches = 4,
  String? lastMatchedAt = '2026-11-10T09:00:00Z',
}) => AutomationRuleDto.fromJson(
  autoRuleJson(
    id: id,
    name: name,
    enabled: enabled,
    position: position,
    version: version,
    matches: matches,
    lastMatchedAt: lastMatchedAt,
  ),
);

/// An `AutomationRulesDTO` with [rules].
AutomationRulesDto autoRules(
  List<AutomationRuleDto> rules, {
  int max = 100,
  List<String> unavailable = const <String>['mark_reimbursable'],
}) => AutomationRulesDto.fromJson(<String, Object?>{
  'rules': <Object?>[for (final AutomationRuleDto r in rules) r.toJson()],
  'max_rules': max,
  'unavailable_actions': unavailable,
});

/// A matched transaction reference.
Map<String, Object?> autoTxJson({
  String id = 'tx-1',
  String? description = 'Swiggy order',
  String amount = '450.00',
}) => <String, Object?>{
  'id': id,
  'type': 'expense',
  'amount': autoMoneyJson(amount),
  'local_date': '2026-11-05',
  'description': ?description,
  'account_id': 'acc-1',
  'account_name': 'HDFC Savings',
};

/// An `AutomationPreviewDTO` with one matched transaction.
AutomationPreviewDto autoPreview({
  int scanned = 120,
  int matched = 3,
  int changed = 2,
}) => AutomationPreviewDto.fromJson(<String, Object?>{
  'from': '2026-08-20',
  'to': '2026-11-18',
  'scanned': scanned,
  'matched': matched,
  'changed': changed,
  'changes': changed,
  'proposals': 0,
  'truncated': false,
  'items': <Object?>[
    <String, Object?>{
      'transaction': autoTxJson(),
      'changes': <Object?>[
        <String, Object?>{
          'field': 'category',
          'from': <String, Object?>{'id': 'cat-1', 'name': 'Shopping'},
          'to': <String, Object?>{'id': 'cat-food', 'name': 'Food'},
        },
        <String, Object?>{
          'field': 'tag',
          'tag_id': 'tag-1',
          'tag_name': 'Work',
          'from': <String, Object?>{'present': false},
          'to': <String, Object?>{'present': true},
        },
      ],
      'effects': <Object?>[
        <String, Object?>{'kind': 'notify'},
      ],
      'skipped': <Object?>[
        <String, Object?>{'action': 'set_merchant', 'reason': 'manual_value'},
      ],
    },
  ],
});

/// An `AutomationRunDTO`.
AutomationRunDto autoRun({
  String id = 'run-1',
  String status = 'completed',
  String undoStatus = 'none',
  int total = 200,
  int processed = 200,
  int matched = 12,
  int changed = 10,
  int undone = 0,
  int undoSkipped = 0,
  int version = 2,
}) => AutomationRunDto.fromJson(<String, Object?>{
  'id': id,
  'rule_id': 'rule-1',
  'rule_name': 'Swiggy is food',
  'rule_version': 3,
  'from': '2026-08-20',
  'to': '2026-11-18',
  'status': status,
  'total': total,
  'processed': processed,
  'matched': matched,
  'changed': changed,
  'undo_status': undoStatus,
  'undone': undone,
  'undo_skipped': undoSkipped,
  'created_at': '2026-11-18T08:00:00Z',
  'started_at': '2026-11-18T08:00:01Z',
  'finished_at': status == 'completed' ? '2026-11-18T08:01:00Z' : null,
  'version': version,
});

/// An `AutomationSuggestionDTO`.
AutomationSuggestionDto autoSuggestion({
  String id = 'sug-1',
  int version = 1,
  bool converted = false,
}) => AutomationSuggestionDto.fromJson(<String, Object?>{
  'id': id,
  'status': 'pending',
  'transaction': autoTxJson(description: 'Dinner at Toit', amount: '3000.00'),
  'group_id': 'grp-1',
  'group_name': 'Flatmates',
  'group_currency': 'INR',
  'member_count': 3,
  'split': 'equal',
  'converted': converted,
  'rule_id': 'rule-1',
  'rule_name': 'Dinners are shared',
  'created_at': '2026-11-18T08:00:00Z',
  'version': version,
});

/// An `AutomationHistoryEntryDTO`.
AutomationHistoryEntryDto autoHistoryEntry({
  String applicationId = 'app-1',
  bool undoable = true,
  bool undone = false,
}) => AutomationHistoryEntryDto.fromJson(<String, Object?>{
  'application_id': applicationId,
  'rule_id': 'rule-1',
  'rule_name': 'Swiggy is food',
  'rule_version': 3,
  'rule_deleted': false,
  'trigger': 'created',
  'changes': <Object?>[
    <String, Object?>{
      'id': 1,
      'field': 'category',
      'from': <String, Object?>{'id': 'cat-1', 'name': 'Shopping'},
      'to': <String, Object?>{'id': 'cat-food', 'name': 'Food'},
      'undone_at': undone ? '2026-11-18T09:00:00Z' : null,
    },
    <String, Object?>{
      'id': 2,
      'field': 'tag',
      'tag_id': 'tag-1',
      'tag_name': 'Work',
      'from': <String, Object?>{'present': false},
      'to': <String, Object?>{'present': true},
      'undo_skipped_reason': undone ? 'edited_by_hand' : null,
    },
  ],
  'proposals': <Object?>[
    <String, Object?>{
      'id': 'sug-1',
      'group_id': 'grp-1',
      'group_name': 'Flatmates',
      'status': 'pending',
    },
  ],
  'notified': true,
  'stopped': false,
  'undoable': undoable,
  'created_at': '2026-11-18T08:00:00Z',
});

/// A server error with a coded detail (and field).
ApiException autoError(
  ErrorObjectCode code, {
  String? detail,
  String? field,
  Map<String, String>? params,
  int status = 422,
}) => ApiException(
  kind: ApiErrorKind.server,
  code: code,
  statusCode: status,
  message: 'Server message',
  details: <Detail>[
    if (detail != null)
      Detail(
        code: detail,
        field: field,
        message: 'Server message',
        params: params,
      ),
  ],
  requestId: 'req-err',
);

/// A test app with the Automation routes (and stand-ins for the screens
/// they link to), starting at [location].
({Widget app, GoRouter router}) automationApp(
  String location, {
  List<Override> overrides = const <Override>[],
  Locale locale = const Locale('en'),
}) {
  Widget stub(String name) => Scaffold(body: Center(child: Text(name)));
  final GoRouter router = GoRouter(
    initialLocation: location,
    routes: <RouteBase>[
      ...automationRoutes(),
      GoRoute(
        path: '/transactions/:id',
        builder: (_, GoRouterState s) =>
            stub('Transaction ${s.pathParameters['id']}'),
      ),
      GoRoute(path: '/home', builder: (_, _) => stub('Home')),
    ],
  );
  final Widget app = ProviderScope(
    retry: (int retryCount, Object error) => null,
    overrides: <Override>[
      appConfigProvider.overrideWithValue(testConfig),
      connectivityMonitorProvider.overrideWithValue(FakeConnectivityMonitor()),
      secureStoreProvider.overrideWithValue(MemorySecureStore()),
      ...automationSignedIn(),
      ...overrides,
    ],
    child: MaterialApp.router(
      theme: AppTheme.light(),
      locale: locale,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      routerConfig: router,
    ),
  );
  return (app: app, router: router);
}

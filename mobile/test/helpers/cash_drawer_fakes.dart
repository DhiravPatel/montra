import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/routes/cash_drawer_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';

import 'fakes.dart';

// Self-contained fixtures for the Cash Drawer tests (no dashboard or
// finance helpers, so these tests build on their own).

/// Mock of the Cash Drawer endpoints.
class MockCashDrawerApi extends Mock implements CashDrawerApi {}

/// Mock of the accounts endpoints (bank accounts for the ATM sheet).
class MockCashAccountsApi extends Mock implements AccountsApi {}

/// Mock of the labels endpoints (category pickers).
class MockCashLabelsApi extends Mock implements LabelsApi {}

/// Registers fallback values for `any()` matchers.
void registerCashDrawerFallbacks() {
  registerFallbackValue(const CashCountInput(lines: <CashCountLineInput>[]));
  registerFallbackValue(
    const CashResolveInput(
      version: 1,
      remainder: CashResolveInputRemainder.leave,
    ),
  );
  registerFallbackValue(const CashEnvelopeInput(name: 'x', color: '#2E7D32'));
  registerFallbackValue(const CashEnvelopePatch(version: 1));
  registerFallbackValue(
    const CashSplitInput(
      balance: '0',
      envelopes: <CashSplitShare>[],
      unassigned: '0',
    ),
  );
  registerFallbackValue(const CashMoveInput(amount: '1'));
  registerFallbackValue(const CashExpenseInput(amount: '1'));
  registerFallbackValue(
    const CashEnvelopeAssignInput(
      envelope: CashEnvelopeChoice(mode: CashEnvelopeChoiceMode.unassigned),
    ),
  );
  registerFallbackValue(
    const CashWithdrawalInput(amount: '1', bankAccountId: 'b'),
  );
  registerFallbackValue(
    const CashDepositInput(amount: '1', bankAccountId: 'b'),
  );
  registerFallbackValue(
    const CashDenominationsInput(denominations: <CashDenominationPrefInput>[]),
  );
  registerFallbackValue(
    const CashDrawerSettingsPatch(
      version: 1,
      reminderFrequency: CashDrawerSettingsPatchReminderFrequency.off,
    ),
  );
}

/// Overrides that put a signed-in user (`en-IN`) in the auth state.
List<Override> cashSignedIn() => <Override>[
  authControllerProvider.overrideWith(_SignedIn.new),
];

class _SignedIn extends AuthController {
  @override
  AuthState build() => SignedIn(user: UserDto.fromJson(userJson()));
}

/// A `Money` JSON object (INR fixtures; test-only minor units).
Map<String, Object?> cashMoneyJson(String amount, {String currency = 'INR'}) {
  final bool negative = amount.startsWith('-');
  final String digits = negative ? amount.substring(1) : amount;
  final List<String> parts = digits.split('.');
  final String fraction = (parts.length > 1 ? parts[1] : '').padRight(2, '0');
  final int minor = int.parse('${parts[0]}${fraction.substring(0, 2)}');
  return <String, Object?>{
    'amount': amount,
    'amount_minor': negative ? -minor : minor,
    'currency': currency,
  };
}

/// A `Money`.
Money cashMoney(String amount) => Money.fromJson(cashMoneyJson(amount));

/// A `CashDrawerDTO`.
CashDrawerDto cashDrawer({
  String accountId = 'cash-1',
  String name = 'Wallet',
  String balance = '1000.00',
  String unassigned = '400.00',
  String status = 'active',
  String? lastCountedAt = '2026-11-10T09:30:00Z',
  Map<String, Object?>? lastCount,
  String reminder = 'off',
  List<Map<String, Object?>>? envelopes,
}) => CashDrawerDto.fromJson(<String, Object?>{
  'account_id': accountId,
  'account_name': name,
  'balance': cashMoneyJson(balance),
  'currency': 'INR',
  'envelopes':
      envelopes ??
      <Map<String, Object?>>[
        <String, Object?>{
          'id': 'env-rent',
          'name': 'Rent',
          'color': '#1565C0',
          'balance': cashMoneyJson('500.00'),
          'negative': false,
        },
        <String, Object?>{
          'id': 'env-food',
          'name': 'Groceries',
          'color': '#2E7D32',
          'balance': cashMoneyJson('100.00'),
          'negative': false,
        },
      ],
  'last_count': ?lastCount,
  'last_counted_at': ?lastCountedAt,
  'reminder_frequency': reminder,
  'settings_version': 3,
  'status': status,
  'unassigned': cashMoneyJson(unassigned),
});

/// A `CashEnvelopeDTO` JSON object.
Map<String, Object?> cashEnvelopeJson({
  String id = 'env-rent',
  String name = 'Rent',
  String balance = '500.00',
  String color = '#1565C0',
  String? target,
  String? categoryId,
  String? categoryName,
  bool negative = false,
  int version = 2,
}) => <String, Object?>{
  'id': id,
  'account_id': 'cash-1',
  'name': name,
  'balance': cashMoneyJson(balance),
  'color': color,
  'monthly_target': ?(target == null ? null : cashMoneyJson(target)),
  'category_id': ?categoryId,
  'category_name': ?categoryName,
  'negative': negative,
  'position': 0,
  'reset_leftover': 'keep',
  'reset_monthly': false,
  'status': 'active',
  'version': version,
  'created_at': '2026-11-01T08:00:00Z',
};

/// A `CashEnvelopeDTO`.
CashEnvelopeDto cashEnvelope({
  String id = 'env-rent',
  String name = 'Rent',
  String balance = '500.00',
}) => CashEnvelopeDto.fromJson(
  cashEnvelopeJson(id: id, name: name, balance: balance),
);

/// A `CashEnvelopeBoardDTO`: Rent 500 + Groceries 100 + Unassigned 400.
CashEnvelopeBoardDto cashBoard({
  String balance = '1000.00',
  String unassigned = '400.00',
  List<Map<String, Object?>>? envelopes,
}) => CashEnvelopeBoardDto.fromJson(<String, Object?>{
  'account_id': 'cash-1',
  'balance': cashMoneyJson(balance),
  'currency': 'INR',
  'unassigned': cashMoneyJson(unassigned),
  'envelopes':
      envelopes ??
      <Map<String, Object?>>[
        cashEnvelopeJson(target: '5000.00'),
        cashEnvelopeJson(
          id: 'env-food',
          name: 'Groceries',
          balance: '100.00',
          color: '#2E7D32',
          categoryId: 'cat-groceries',
          categoryName: 'Groceries',
        ),
      ],
});

/// A `CashCountDTO`.
CashCountDto cashCount({
  String id = 'count-1',
  String status = 'open',
  String total = '660.00',
  String expected = '1000.00',
  String difference = '-340.00',
  String? envelopeId,
  String? envelopeName,
  bool changedSince = false,
  String? changedBy,
  String countedAt = '2026-11-15T10:00:00Z',
  int version = 1,
  String accountId = 'cash-1',
  List<Map<String, Object?>> lines = const <Map<String, Object?>>[],
  List<Map<String, Object?>> transactions = const <Map<String, Object?>>[],
  String? resolution,
  String? note,
  String? openDifference,
}) => CashCountDto.fromJson(<String, Object?>{
  'id': id,
  'account_id': accountId,
  'balance_changed_since': changedSince,
  'changed_by': ?(changedBy == null ? null : cashMoneyJson(changedBy)),
  'counted_at': countedAt,
  'created_at': countedAt,
  'difference': cashMoneyJson(difference),
  'envelope_id': ?envelopeId,
  'envelope_name': ?envelopeName,
  'expected': cashMoneyJson(expected),
  'lines': lines,
  'local_date': '2026-11-15',
  'note': ?note,
  'open_difference': ?(openDifference == null
      ? null
      : cashMoneyJson(openDifference)),
  'resolution': ?resolution,
  'status': status,
  'total': cashMoneyJson(total),
  'transactions': transactions,
  'version': version,
});

/// A `CashCountLineDTO` JSON object.
Map<String, Object?> cashCountLineJson(
  String kind,
  String value,
  int quantity,
  String subtotal,
) => <String, Object?>{
  'kind': kind,
  'value': cashMoneyJson(value),
  'quantity': quantity,
  'subtotal': cashMoneyJson(subtotal),
};

/// A `CashCountTransactionDTO` JSON object.
Map<String, Object?> cashCountTxJson({
  String id = 'tx-f1',
  String type = 'expense',
  String role = 'forgotten',
  String amount = '40.00',
  String? description,
  String? descriptionCode,
  String status = 'posted',
  String? transferId,
  String? direction,
}) => <String, Object?>{
  'transaction_id': id,
  'type': type,
  'role': role,
  'amount': cashMoneyJson(amount),
  'description': ?description,
  'description_code': ?descriptionCode,
  'direction': direction ?? (type == 'expense' ? 'outflow' : 'inflow'),
  'local_date': '2026-11-15',
  'status': status,
  'transfer_id': ?transferId,
};

/// The INR notes and coins (`GET /cash-denominations`).
CashDenominationSetDto cashDenominations({
  bool hasDefaults = true,
  String currency = 'INR',
  List<(String kind, String value, bool hidden, bool custom)>? list,
}) => CashDenominationSetDto.fromJson(<String, Object?>{
  'currency': currency,
  'exponent': 2,
  'has_defaults': hasDefaults,
  'denominations': <Map<String, Object?>>[
    for (final (String kind, String value, bool hidden, bool custom)
        in list ??
            <(String, String, bool, bool)>[
              ('note', '500.00', false, false),
              ('note', '100.00', false, false),
              ('note', '20.00', false, false),
              ('coin', '20.00', false, false),
              ('coin', '1.00', true, false),
            ])
      <String, Object?>{
        'kind': kind,
        'value': cashMoneyJson(value, currency: currency),
        'hidden': hidden,
        'custom': custom,
        'default': !custom,
      },
  ],
});

/// A `CashEnvelopeTransactionDTO`.
CashEnvelopeTransactionDto cashEnvelopeTx({
  String id = 'tx-1',
  String type = 'expense',
  String amount = '120.00',
  String? description = 'Chai and snacks',
  String? envelopeId,
  String? envelopeName,
}) => CashEnvelopeTransactionDto.fromJson(<String, Object?>{
  'transaction_id': id,
  'type': type,
  'amount': cashMoneyJson(amount),
  'assignment': envelopeId == null ? 'unassigned' : 'chosen',
  'description': ?description,
  'direction': type == 'income' ? 'inflow' : 'outflow',
  'envelope_id': ?envelopeId,
  'envelope_name': ?envelopeName,
  'local_date': '2026-11-14',
  'version': 1,
});

/// A `CashLeakReport` with two months of one account.
CashLeakReport cashLeak({bool empty = false}) =>
    CashLeakReport.fromJson(<String, Object?>{
      'from': '2026-06-01',
      'to': '2026-11-30',
      'accounts': <Map<String, Object?>>[
        <String, Object?>{
          'account_id': 'cash-1',
          'account_name': 'Wallet',
          'currency': 'INR',
          'cash_spending': cashMoneyJson('8000.00'),
          'unexplained': cashMoneyJson(empty ? '0.00' : '340.00'),
          'unexplained_share_bp': empty ? 0 : 425,
          'months': <Map<String, Object?>>[
            <String, Object?>{
              'month': '2026-10',
              'cash_spending': cashMoneyJson('5000.00'),
              'unexplained': cashMoneyJson('0.00'),
              'unexplained_share_bp': 0,
            },
            <String, Object?>{
              'month': '2026-11',
              'cash_spending': cashMoneyJson('3000.00'),
              'unexplained': cashMoneyJson(empty ? '0.00' : '340.00'),
              'unexplained_share_bp': empty ? 0 : 1133,
            },
          ],
        },
      ],
    });

/// A spend answer: [name] now holds [balance].
CashEnvelopeSpendDto cashSpend({
  String? name = 'Groceries',
  String balance = '40.00',
}) => CashEnvelopeSpendDto.fromJson(<String, Object?>{
  'board': <String, Object?>{
    'account_id': 'cash-1',
    'balance': cashMoneyJson('940.00'),
    'currency': 'INR',
    'unassigned': cashMoneyJson('400.00'),
    'envelopes': <Object?>[],
  },
  'envelope_balance': cashMoneyJson(balance),
  'envelope_id': ?(name == null ? null : 'env-food'),
  'envelope_name': ?name,
  'transaction_id': 'tx-new',
});

/// A transfer answer of the ATM shortcuts.
TransferDto cashTransfer() => TransferDto.fromJson(<String, Object?>{
  'id': 'tr-1',
  'created_at': '2026-11-15T10:00:00Z',
  'from_account_id': 'bank-1',
  'from_amount': cashMoneyJson('2000.00'),
  'from_transaction_id': 'tx-a',
  'local_date': '2026-11-15',
  'status': 'posted',
  'to_account_id': 'cash-1',
  'to_amount': cashMoneyJson('2000.00'),
  'to_transaction_id': 'tx-b',
});

/// An `AccountDTO` of [type].
AccountDto cashTestAccount({
  String id = 'bank-1',
  String name = 'HDFC Savings',
  String type = 'savings',
  String currency = 'INR',
  String? lastCountedAt,
}) => AccountDto.fromJson(<String, Object?>{
  'id': id,
  'name': name,
  'account_type': type,
  'is_liability': false,
  'currency': currency,
  'include_in_overview': true,
  'opening_date': '2026-11-01',
  'balance': cashMoneyJson('25000.50', currency: currency),
  'balance_source': 'calculated',
  'status': 'active',
  'display_order': 0,
  'shared_with_group': false,
  'owned': true,
  'version': 1,
  'last_counted_at': ?lastCountedAt,
  'created_at': '2026-11-01T08:00:00Z',
  'updated_at': '2026-11-01T08:00:00Z',
});

/// A server error with a coded detail.
ApiException cashError(
  ErrorObjectCode code, {
  String? detail,
  Map<String, String>? params,
  int status = 422,
}) => ApiException(
  kind: ApiErrorKind.server,
  code: code,
  statusCode: status,
  message: 'Server message',
  details: <Detail>[
    if (detail != null)
      Detail(code: detail, message: 'Server message', params: params),
  ],
  requestId: 'req-err',
);

/// A test app with the Cash Drawer routes (and a stand-in for the screens
/// they link to), starting at [location].
({Widget app, GoRouter router}) cashDrawerApp(
  String location, {
  List<Override> overrides = const <Override>[],
  Locale locale = const Locale('en'),
  Widget? home,
}) {
  Widget stub(String name) => Scaffold(body: Center(child: Text(name)));
  final GoRouter router = GoRouter(
    initialLocation: location,
    routes: <RouteBase>[
      GoRoute(path: '/accounts', builder: (_, _) => stub('Accounts screen')),
      GoRoute(path: '/accounts/new', builder: (_, _) => stub('New account')),
      GoRoute(
        path: '/accounts/:accountId',
        builder: (_, GoRouterState s) =>
            stub('Account ${s.pathParameters['accountId']}'),
      ),
      ...cashDrawerRoutes(),
      GoRoute(path: '/home', builder: (_, _) => home ?? stub('Home')),
    ],
  );
  final Widget app = ProviderScope(
    retry: (int retryCount, Object error) => null,
    overrides: <Override>[
      appConfigProvider.overrideWithValue(testConfig),
      connectivityMonitorProvider.overrideWithValue(FakeConnectivityMonitor()),
      secureStoreProvider.overrideWithValue(MemorySecureStore()),
      ...cashSignedIn(),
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

/// The location of the top-most route.
String cashLocationOf(GoRouter router) => router.state.uri.toString();

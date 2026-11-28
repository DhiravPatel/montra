import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/quick_add/data/quick_add_api.dart';
import 'package:montra_mobile/features/quick_add/domain/quick_add_codes.dart';
import 'package:montra_mobile/features/quick_add/domain/quick_add_display.dart';
import 'package:montra_mobile/features/quick_add/presentation/quick_add_manage_screen.dart';
import 'package:montra_mobile/features/quick_add/presentation/quick_add_row.dart';
import 'package:montra_mobile/features/quick_add/presentation/save_as_template_sheet.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_prefill.dart';

import '../../helpers/fakes.dart';
import '../../helpers/finance_fakes.dart';

const String _chai = '11111111-1111-4111-8111-111111111111';
const String _lunch = '22222222-2222-4222-8222-222222222222';
const String _broken = '33333333-3333-4333-8333-333333333333';

final AppLocalizations en = lookupAppLocalizations(const Locale('en'));
final AppLocalizations hi = lookupAppLocalizations(const Locale('hi'));

Map<String, Object?> _money(String amount) => <String, Object?>{
  'amount': amount,
  'amount_minor': (double.parse(amount) * 100).round(),
  'currency': 'INR',
};

QuickAddTemplate _template({
  String id = _chai,
  String name = 'Morning chai',
  String? amount = '45.50',
  bool pinned = true,
  int? position = 1,
  List<Map<String, Object?>> problems = const <Map<String, Object?>>[],
  int usage = 0,
  String type = 'expense',
}) {
  final List<String> needs = <String>[if (amount == null) 'amount'];
  return QuickAddTemplate.fromJson(<String, Object?>{
    'id': id,
    'name': name,
    'type': type,
    'state': problems.isEmpty ? 'ready' : 'needs_fixing',
    'problems': problems,
    'needs_input': needs,
    'one_tap': problems.isEmpty && needs.isEmpty,
    'account': <String, Object?>{
      'id': 'acc-1',
      'name': 'HDFC Savings',
      'currency': 'INR',
      'account_type': 'savings',
    },
    'category': <String, Object?>{'id': 'cat-food', 'name': 'Food'},
    'merchant': <String, Object?>{'id': 'mer-1', 'name': 'Chai Point'},
    'tags': <Object?>[],
    'description': 'Morning chai',
    'amount': amount == null ? null : _money(amount),
    'currency': 'INR',
    'pinned': pinned,
    'pinned_position': pinned ? position : null,
    'usage_count': usage,
    'last_used_at': usage > 0 ? '2026-11-20T04:30:00Z' : null,
    'version': 1,
    'created_at': '2026-11-01T00:00:00Z',
    'updated_at': '2026-11-01T00:00:00Z',
  });
}

QuickAddTemplate _brokenTemplate() => _template(
  id: _broken,
  name: 'Old lunch',
  pinned: true,
  position: 2,
  problems: <Map<String, Object?>>[
    <String, Object?>{'field': 'account', 'code': 'account_inactive'},
    <String, Object?>{
      'field': 'payment_method',
      'code': 'payment_method_unavailable',
    },
  ],
);

QuickAddSuggestion _suggestion() =>
    QuickAddSuggestion.fromJson(<String, Object?>{
      'type': 'expense',
      'merchant': <String, Object?>{'id': 'mer-metro', 'name': 'Metro'},
      'category': <String, Object?>{'id': 'cat-transport', 'name': 'Transport'},
      'amount': _money('40.00'),
      'account': <String, Object?>{
        'id': 'acc-1',
        'name': 'HDFC Savings',
        'currency': 'INR',
        'account_type': 'savings',
      },
      'times': 3,
      'last_date': '2026-11-20',
      'window_days': 60,
    });

ApiException _rule(String code, {Map<String, String>? params}) => ApiException(
  kind: ApiErrorKind.server,
  code: ErrorObjectCode.domainRuleViolation,
  message: 'server text',
  details: <Detail>[Detail(code: code, message: 'server text', params: params)],
);

const ApiException _conflict = ApiException(
  kind: ApiErrorKind.server,
  code: ErrorObjectCode.versionConflict,
  message: 'stale',
);

class _FakeApi implements QuickAddApi {
  _FakeApi({
    List<QuickAddTemplate>? favourites,
    List<QuickAddSuggestion>? suggestions,
    List<QuickAddTemplate>? templates,
  }) : favouriteList = favourites ?? <QuickAddTemplate>[],
       suggestionList = suggestions ?? <QuickAddSuggestion>[],
       templateList = templates ?? <QuickAddTemplate>[];

  List<QuickAddTemplate> favouriteList;
  List<QuickAddSuggestion> suggestionList;
  List<QuickAddTemplate> templateList;
  ApiException? favouritesError;
  ApiException? pinError;
  ApiException? setPinsError;

  /// Holds a use open until completed (double-tap test).
  Completer<void>? useGate;

  int listCalls = 0;
  final List<({String id, QuickAddUseInput input, String key})> uses =
      <({String id, QuickAddUseInput input, String key})>[];
  final List<QuickAddUseResult> undone = <QuickAddUseResult>[];
  final List<({QuickAddFromTransactionInput input, String key})> fromTx =
      <({QuickAddFromTransactionInput input, String key})>[];
  final List<List<String>> pinSets = <List<String>>[];
  final List<QuickAddSuggestion> dismissed = <QuickAddSuggestion>[];

  @override
  Future<QuickAddFavourites> favourites() async {
    if (favouritesError != null) {
      throw favouritesError!;
    }
    return QuickAddFavourites(
      favourites: favouriteList,
      maxPins: 8,
      pinsVersion: 3,
      suggestions: suggestionList,
    );
  }

  @override
  Future<QuickAddTemplateList> list({String sort = 'pinned'}) async {
    listCalls++;
    return QuickAddTemplateList(
      maxPins: 8,
      maxTemplates: 100,
      pinsVersion: 3,
      templates: templateList,
    );
  }

  @override
  Future<QuickAddTemplate> get(String id) async =>
      templateList.firstWhere((QuickAddTemplate t) => t.id == id);

  @override
  Future<QuickAddUseResult> use(
    String id,
    QuickAddUseInput input, {
    required String key,
  }) async {
    uses.add((id: id, input: input, key: key));
    await useGate?.future;
    final QuickAddTemplate t = <QuickAddTemplate>[
      ...favouriteList,
      ...templateList,
    ].firstWhere((QuickAddTemplate t) => t.id == id);
    return QuickAddUseResult(
      possibleDuplicates: const <DuplicateHint>[],
      template: t,
      transaction: transaction(id: 'tx-new', amount: input.amount ?? '45.50'),
    );
  }

  @override
  Future<void> undo(QuickAddUseResult result) async => undone.add(result);

  @override
  Future<QuickAddTemplate> createFromTransaction(
    QuickAddFromTransactionInput input, {
    required String key,
  }) async {
    fromTx.add((input: input, key: key));
    return _template(name: input.name, pinned: input.pin ?? false);
  }

  @override
  Future<QuickAddTemplate> create(
    QuickAddTemplateInput input, {
    required String key,
  }) async => _template(name: input.name);

  @override
  Future<QuickAddTemplateList> pin(
    String id, {
    required int pinsVersion,
    required bool pinned,
  }) async {
    if (pinError != null) {
      throw pinError!;
    }
    return list();
  }

  @override
  Future<QuickAddTemplateList> setPins(
    List<String> templateIds, {
    required int pinsVersion,
  }) async {
    pinSets.add(templateIds);
    if (setPinsError != null) {
      throw setPinsError!;
    }
    return list();
  }

  @override
  Future<void> dismiss(QuickAddSuggestion suggestion) async =>
      dismissed.add(suggestion);

  @override
  Future<void> delete(String id) async {}

  @override
  Future<QuickAddTemplate> update(String id, QuickAddTemplatePatch patch) =>
      get(id);
}

/// The last route pushed with an `extra` (the full form's prefill).
Object? _pushedExtra;

/// An app with the row on a home screen, the real manage screen at
/// `/quick-add`, and stand-ins for the screens the row opens.
({Widget app, GoRouter router}) _app(
  _FakeApi api, {
  String initial = '/',
  Locale locale = const Locale('en'),
  Widget? home,
}) {
  final GoRouter router = GoRouter(
    initialLocation: initial,
    routes: <RouteBase>[
      GoRoute(
        path: '/',
        builder: (BuildContext context, GoRouterState state) =>
            home ??
            Scaffold(
              appBar: AppBar(title: const Text('Home')),
              body: ListView(
                padding: const EdgeInsets.all(16),
                children: const <Widget>[QuickAddFavouritesRow(), Text('hero')],
              ),
            ),
      ),
      GoRoute(
        path: AppRoutes.quickAdd,
        builder: (BuildContext context, GoRouterState state) =>
            const QuickAddManageScreen(),
      ),
      GoRoute(
        path: '/quick-add/:id/edit',
        builder: (BuildContext context, GoRouterState state) =>
            Scaffold(body: Text('edit ${state.pathParameters['id']}')),
      ),
      GoRoute(
        path: AppRoutes.newTransaction,
        builder: (BuildContext context, GoRouterState state) {
          _pushedExtra = state.extra;
          return const Scaffold(body: Text('full form'));
        },
      ),
      GoRoute(
        path: '/transactions/:id/edit',
        builder: (BuildContext context, GoRouterState state) =>
            const Scaffold(body: Text('edit transaction')),
      ),
    ],
  );
  final Widget app = ProviderScope(
    retry: (int retryCount, Object error) => null,
    overrides: <Override>[
      appConfigProvider.overrideWithValue(testConfig),
      connectivityMonitorProvider.overrideWithValue(FakeConnectivityMonitor()),
      secureStoreProvider.overrideWithValue(MemorySecureStore()),
      ...signedInOverrides(),
      quickAddApiProvider.overrideWithValue(api),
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

Future<GoRouter> _pump(
  WidgetTester tester,
  _FakeApi api, {
  String initial = '/',
  Locale locale = const Locale('en'),
  Widget? home,
  bool tall = false,
}) async {
  tester.view.physicalSize = Size(1080, tall ? 7000 : 2340);
  tester.view.devicePixelRatio = 3;
  addTearDown(tester.view.reset);
  final ({Widget app, GoRouter router}) r = _app(
    api,
    initial: initial,
    locale: locale,
    home: home,
  );
  await tester.pumpWidget(r.app);
  await tester.pumpAndSettle();
  return r.router;
}

void main() {
  setUp(() => _pushedExtra = null);

  group('favourites row', () {
    testWidgets('renders nothing with no favourites and no suggestions', (
      WidgetTester tester,
    ) async {
      await _pump(tester, _FakeApi());
      expect(find.byKey(const Key('quickAdd.row')), findsNothing);
      expect(find.text('hero'), findsOneWidget);
    });

    testWidgets('renders nothing when it cannot load', (
      WidgetTester tester,
    ) async {
      final _FakeApi api = _FakeApi(favourites: <QuickAddTemplate>[_template()])
        ..favouritesError = const ApiException(kind: ApiErrorKind.network);
      await _pump(tester, api);
      expect(find.byKey(const Key('quickAdd.row')), findsNothing);
    });

    testWidgets('is one row of pills at least 48 dp high, then Manage', (
      WidgetTester tester,
    ) async {
      final _FakeApi api = _FakeApi(
        favourites: <QuickAddTemplate>[_template()],
        suggestions: <QuickAddSuggestion>[_suggestion()],
      );
      await _pump(tester, api);
      final Finder pill = find.byKey(const Key('quickAdd.pill.$_chai'));
      expect(pill, findsOneWidget);
      expect(tester.getSize(pill).height, greaterThanOrEqualTo(48));
      expect(find.text(en.qaddSuggestionPill('Metro')), findsOneWidget);
      expect(find.byKey(const Key('quickAdd.manage')), findsOneWidget);
      final Size row = tester.getSize(find.byKey(const Key('quickAdd.row')));
      // One row: never taller than a couple of pills.
      expect(row.height, lessThan(120));
      expect(
        find.bySemanticsLabel(en.qaddPillOneTap('Morning chai', '₹45.50')),
        findsOneWidget,
      );
    });

    testWidgets(
      'one tap records once with an Idempotency-Key, ignores a double tap, '
      'and offers Undo (the void)',
      (WidgetTester tester) async {
        final _FakeApi api = _FakeApi(
          favourites: <QuickAddTemplate>[_template()],
        )..useGate = Completer<void>();
        await _pump(tester, api);
        final Finder pill = find.byKey(const Key('quickAdd.pill.$_chai'));
        await tester.tap(pill);
        await tester.pump();
        await tester.tap(pill, warnIfMissed: false);
        await tester.pump();
        api.useGate!.complete();
        await tester.pumpAndSettle();
        expect(api.uses, hasLength(1));
        expect(api.uses.single.id, _chai);
        expect(api.uses.single.key.length, greaterThanOrEqualTo(8));
        expect(api.uses.single.input.amount, isNull);
        expect(find.byKey(const Key('quickAdd.used')), findsOneWidget);
        await tester.tap(find.text(en.qaddUndo));
        await tester.pumpAndSettle();
        expect(api.undone.single.transaction?.id, 'tx-new');
        expect(find.text(en.qaddUndone), findsOneWidget);
      },
    );

    testWidgets('a second use gets a new Idempotency-Key', (
      WidgetTester tester,
    ) async {
      final _FakeApi api = _FakeApi(
        favourites: <QuickAddTemplate>[_template()],
      );
      await _pump(tester, api);
      final Finder pill = find.byKey(const Key('quickAdd.pill.$_chai'));
      await tester.tap(pill);
      await tester.pumpAndSettle();
      await tester.tap(pill);
      await tester.pumpAndSettle();
      expect(api.uses, hasLength(2));
      expect(api.uses[0].key, isNot(api.uses[1].key));
    });

    testWidgets('a template without an amount asks only for the amount', (
      WidgetTester tester,
    ) async {
      final _FakeApi api = _FakeApi(
        favourites: <QuickAddTemplate>[
          _template(id: _lunch, name: 'Lunch', amount: null),
        ],
      );
      await _pump(tester, api);
      await tester.tap(find.byKey(const Key('quickAdd.pill.$_lunch')));
      await tester.pumpAndSettle();
      expect(api.uses, isEmpty);
      expect(find.byKey(const Key('quickAdd.amount')), findsOneWidget);
      expect(find.byKey(const Key('quickAdd.toAmount')), findsNothing);
      expect(find.text(en.qaddOpenFullForm), findsOneWidget);
      await tester.enterText(find.byKey(const Key('quickAdd.amount')), '120');
      await tester.tap(find.byKey(const Key('quickAdd.amount.submit')));
      await tester.pumpAndSettle();
      expect(api.uses.single.input.amount, startsWith('120'));
      expect(find.byKey(const Key('quickAdd.used')), findsOneWidget);
    });

    testWidgets(
      'a template that needs fixing explains why and opens the full form '
      'with only the valid parts',
      (WidgetTester tester) async {
        final _FakeApi api = _FakeApi(
          favourites: <QuickAddTemplate>[_brokenTemplate()],
        );
        await _pump(tester, api);
        await tester.tap(find.byKey(const Key('quickAdd.pill.$_broken')));
        await tester.pumpAndSettle();
        expect(api.uses, isEmpty);
        expect(find.text(en.qaddNeedsFixing), findsOneWidget);
        expect(find.text(en.qaddProblemAccountInactive), findsOneWidget);
        expect(
          find.text(en.qaddProblemPaymentMethodUnavailable),
          findsOneWidget,
        );
        await tester.tap(find.byKey(const Key('quickAdd.fix.fullForm')));
        await tester.pumpAndSettle();
        expect(find.text('full form'), findsOneWidget);
        final TransactionPrefill prefill = _pushedExtra! as TransactionPrefill;
        expect(prefill.accountId, isNull);
        expect(prefill.amount, '45.50');
        expect(prefill.category?.id, 'cat-food');
        expect(prefill.merchant?.name, 'Chai Point');
      },
    );

    testWidgets('needs fixing: Edit template opens the edit screen', (
      WidgetTester tester,
    ) async {
      final _FakeApi api = _FakeApi(
        favourites: <QuickAddTemplate>[_brokenTemplate()],
      );
      final GoRouter router = await _pump(tester, api);
      await tester.tap(find.byKey(const Key('quickAdd.pill.$_broken')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('quickAdd.fix.edit')));
      await tester.pumpAndSettle();
      expect(router.state.uri.toString(), AppRoutes.quickAddEdit(_broken));
    });

    testWidgets('a suggestion can be dismissed for good', (
      WidgetTester tester,
    ) async {
      final _FakeApi api = _FakeApi(
        suggestions: <QuickAddSuggestion>[_suggestion()],
      );
      await _pump(tester, api);
      await tester.tap(find.text(en.qaddSuggestionPill('Metro')));
      await tester.pumpAndSettle();
      expect(find.text(en.qaddSuggestionTitle), findsOneWidget);
      expect(
        find.text(en.qaddSuggestionBody('Metro', '₹40.00', 3, 60)),
        findsOneWidget,
      );
      await tester.tap(find.byKey(const Key('quickAdd.suggestion.dismiss')));
      await tester.pumpAndSettle();
      expect(api.dismissed.single.merchant.id, 'mer-metro');
    });
  });

  group('manage screen', () {
    testWidgets('lists templates with counts, usage and needs fixing', (
      WidgetTester tester,
    ) async {
      final _FakeApi api = _FakeApi(
        templates: <QuickAddTemplate>[
          _template(usage: 4),
          _brokenTemplate(),
          _template(id: _lunch, name: 'Lunch', amount: null, pinned: false),
        ],
      );
      await _pump(tester, api, initial: AppRoutes.quickAdd, tall: true);
      expect(find.text('Morning chai'), findsOneWidget);
      expect(find.text('Lunch'), findsOneWidget);
      expect(
        find.text(
          '${en.qaddCountTemplates(3, 100)} · ${en.qaddCountFavourites(2, 8)}',
        ),
        findsOneWidget,
      );
      expect(find.textContaining(en.qaddUsage(4)), findsOneWidget);
      expect(find.text(en.qaddAmountAsked), findsOneWidget);
      expect(
        find.widgetWithText(StatusLabel, en.qaddNeedsFixing),
        findsOneWidget,
      );
      expect(find.text(en.qaddProblemAccountInactive), findsOneWidget);
      expect(find.text(en.qaddFavouriteAt(1)), findsOneWidget);
    });

    testWidgets('shows the empty state with one action', (
      WidgetTester tester,
    ) async {
      await _pump(tester, _FakeApi(), initial: AppRoutes.quickAdd);
      expect(find.text(en.qaddEmptyTitle), findsOneWidget);
      expect(find.byKey(const Key('quickAdd.empty.new')), findsOneWidget);
    });

    testWidgets('the pin limit is said in words', (WidgetTester tester) async {
      final _FakeApi api =
          _FakeApi(
              templates: <QuickAddTemplate>[
                _template(id: _lunch, name: 'Lunch', pinned: false),
              ],
            )
            ..pinError = _rule(
              'pin_limit_reached',
              params: <String, String>{'limit': '8'},
            );
      await _pump(tester, api, initial: AppRoutes.quickAdd, tall: true);
      await tester.tap(find.byKey(const Key('quickAdd.menu.$_lunch')));
      await tester.pumpAndSettle();
      await tester.tap(find.text(en.qaddPin));
      await tester.pumpAndSettle();
      expect(find.text(en.qaddErrPinLimit('8')), findsOneWidget);
      expect(find.text('server text'), findsNothing);
    });

    testWidgets(
      'a reorder refused for a stale version reloads and says it changed',
      (WidgetTester tester) async {
        final _FakeApi api = _FakeApi(
          templates: <QuickAddTemplate>[
            _template(),
            _template(id: _lunch, name: 'Lunch', position: 2),
          ],
        )..setPinsError = _conflict;
        await _pump(tester, api, initial: AppRoutes.quickAdd, tall: true);
        final int before = api.listCalls;
        await tester.tap(find.byKey(const Key('quickAdd.menu.$_lunch')));
        await tester.pumpAndSettle();
        await tester.tap(find.text(en.qaddMoveUp));
        await tester.pumpAndSettle();
        expect(api.pinSets.single, <String>[_lunch, _chai]);
        expect(find.text(en.qaddErrChangedElsewhere), findsOneWidget);
        expect(api.listCalls, greaterThan(before));
      },
    );
  });

  group('save as template', () {
    testWidgets(
      'names it after the merchant and sends include_amount with a key',
      (WidgetTester tester) async {
        final _FakeApi api = _FakeApi();
        await _pump(
          tester,
          api,
          home: Scaffold(
            body: Builder(
              builder: (BuildContext context) => TextButton(
                onPressed: () =>
                    showSaveAsTemplateSheet(context, transaction()),
                child: const Text('open'),
              ),
            ),
          ),
        );
        await tester.tap(find.text('open'));
        await tester.pumpAndSettle();
        final TextField name = tester.widget<TextField>(
          find.byKey(const Key('quickAdd.save.name')),
        );
        expect(name.controller?.text, 'Big Bazaar');
        await tester.tap(find.byKey(const Key('quickAdd.save.keepAmount')));
        await tester.tap(find.byKey(const Key('quickAdd.save.pin')));
        await tester.pumpAndSettle();
        await tester.tap(find.byKey(const Key('quickAdd.save.submit')));
        await tester.pumpAndSettle();
        final QuickAddFromTransactionInput input = api.fromTx.single.input;
        expect(input.transactionId, 'tx-1');
        expect(input.name, 'Big Bazaar');
        expect(input.includeAmount, isFalse);
        expect(input.pin, isTrue);
        expect(api.fromTx.single.key.length, greaterThanOrEqualTo(8));
        expect(find.text(en.qaddSavedFavourite), findsOneWidget);
      },
    );

    test('only own expenses, incomes and transfer sides qualify', () {
      expect(canSaveAsTemplate(transaction()), isTrue);
      expect(canSaveAsTemplate(transaction(type: 'refund')), isFalse);
      expect(
        canSaveAsTemplate(transaction(type: 'transfer', transferId: 'tr-1')),
        isTrue,
      );
    });
  });

  group('codes and helpers', () {
    test('every Quick Add code is localized in English and Hindi', () {
      for (final AppLocalizations l10n in <AppLocalizations>[en, hi]) {
        for (final String code in <String>[
          'template_needs_fixing',
          'template_amount_required',
          'pin_limit_reached',
          'template_type_unsupported',
          'amount_currency_changed',
        ]) {
          expect(
            quickAddDetailMessage(l10n, Detail(code: code, message: 'm')),
            isNotNull,
            reason: code,
          );
        }
        for (final String code in <String>[
          'account_inactive',
          'contains_secret',
        ]) {
          final Detail d = Detail(code: code, message: 'm');
          // Shared codes keep their shared wording outside Quick Add.
          expect(quickAddDetailMessage(l10n, d), isNull, reason: code);
          expect(quickAddScreenDetail(l10n, d), isNotNull, reason: code);
        }
        expect(
          quickAddScreenDetail(
            l10n,
            const Detail(
              code: 'record_limit_reached',
              message: 'm',
              params: <String, String>{
                'resource': 'quick_add_templates',
                'limit': '100',
              },
            ),
          ),
          l10n.qaddErrRecordLimit('100'),
        );
        for (final QuickAddProblemCode code in QuickAddProblemCode.values) {
          expect(
            quickAddProblemText(
              l10n,
              QuickAddProblem(code: code, field: QuickAddProblemField.account),
            ),
            isNotEmpty,
          );
        }
        expect(
          quickAddErrorText(l10n, _conflict),
          l10n.qaddErrChangedElsewhere,
        );
      }
      expect(hi.qaddNeedsFixing, isNot(en.qaddNeedsFixing));
    });

    test('names are cut to 40 characters', () {
      expect(quickAddClipName('  a   b  '), 'a b');
      expect(quickAddClipName('x' * 50).length, 40);
    });
  });

  for (final Locale locale in <Locale>[
    const Locale('en'),
    const Locale('hi'),
  ]) {
    testWidgets('row and manage screen fit at 200% text ($locale)', (
      WidgetTester tester,
    ) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      final _FakeApi api = _FakeApi(
        favourites: <QuickAddTemplate>[_template(), _brokenTemplate()],
        suggestions: <QuickAddSuggestion>[_suggestion()],
        templates: <QuickAddTemplate>[
          _template(usage: 12),
          _brokenTemplate(),
          _template(id: _lunch, name: 'Lunch', amount: null, pinned: false),
        ],
      );
      final GoRouter router = await _pump(tester, api, locale: locale);
      expect(tester.takeException(), isNull);
      expect(find.byKey(const Key('quickAdd.row')), findsOneWidget);
      // The row stays one row high even at 200 %.
      expect(
        tester.getSize(find.byKey(const Key('quickAdd.row'))).height,
        lessThan(200),
      );
      // The row scrolls sideways: the second pill is reached by scrolling.
      await tester.ensureVisible(
        find.byKey(const Key('quickAdd.pill.$_broken')),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('quickAdd.pill.$_broken')));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      Navigator.of(tester.element(find.byKey(const Key('quickAdd.fix.edit'))))
          .pop();
      await tester.pumpAndSettle();
      unawaited(router.push(AppRoutes.quickAdd));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      for (int i = 0; i < 8; i++) {
        await tester.drag(find.byType(Scrollable).first, const Offset(0, -600));
        await tester.pumpAndSettle();
      }
      expect(tester.takeException(), isNull);
    });
  }
}

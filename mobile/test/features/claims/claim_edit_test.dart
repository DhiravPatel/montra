import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/claims/data/claims_api.dart';
import 'package:montra_mobile/features/claims/domain/claims_display.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';

/// Reimbursement Claims: editing a claim (PATCH with the version shown;
/// a 409 reloads it into the form), adding expenses to a draft, and the
/// payer-label cap told in its own words.
class _MockClaimsApi extends Mock implements ClaimsApi {}

Map<String, Object?> _itemJson(String id) => <String, Object?>{
  'id': id,
  'transaction_id': 't-$id',
  'claim_amount': moneyJson('100.00'),
  'expense_amount': moneyJson('100.00'),
  'decision': 'pending',
  'has_receipt': false,
  'reimbursed': moneyJson('0.00'),
  'reimbursed_expense': moneyJson('0.00'),
  'released': false,
  'spent_on': '2026-11-02',
  'description': 'Taxi',
};

ClaimDto _claim({
  int version = 3,
  String title = 'November travel',
  String status = 'draft',
  bool withItems = false,
  String? notes,
  String? periodFrom,
  String? periodTo,
}) {
  final List<Map<String, Object?>> items = <Map<String, Object?>>[
    if (withItems) _itemJson('i-1'),
  ];
  return ClaimDto.fromJson(<String, Object?>{
    'id': 'c-1',
    'title': title,
    'status': status,
    'version': version,
    'payer_id': 'p-1',
    'payer_name': 'Acme',
    'currency': 'INR',
    'item_count': items.length,
    'items': items,
    'payments': <Object?>[],
    'packs': <Object?>[],
    'timeline': <Object?>[],
    'actions': <String>[
      // As the server: every status but cancelled can be edited.
      if (status != 'cancelled') 'edit',
      if (status == 'draft') ...<String>[
        'add_items',
        if (withItems) ...<String>['remove_items', 'submit'],
        'cancel',
      ],
    ],
    'totals': <String, Object?>{
      for (final String k in <String>[
        'claimed',
        'approved',
        'awaiting_approval',
        'other_income',
        'outstanding',
        'paid',
        'rejected',
        'written_off',
      ])
        k: moneyJson(withItems && k == 'claimed' ? '100.00' : '0.00'),
    },
    'notes': ?notes,
    'period_from': ?periodFrom,
    'period_to': ?periodTo,
    'created_at': '2026-11-01T10:00:00Z',
    'updated_at': '2026-11-01T10:00:00Z',
  });
}

ClaimPayerDto _payer(String id, String name, {bool archived = false}) =>
    ClaimPayerDto.fromJson(<String, Object?>{
      'id': id,
      'name': name,
      'archived': archived,
      'created_at': '2026-11-01T10:00:00Z',
      'open_claims': 1,
      'unclaimed_count': 2,
      'version': 1,
    });

ReimbursableExpenseDto _expense(String id, String amount, String currency) =>
    ReimbursableExpenseDto.fromJson(<String, Object?>{
      'transaction_id': id,
      'account_name': 'Card',
      'amount': moneyJson(amount, currency: currency),
      'has_receipt': false,
      'local_date': '2026-11-03',
      'marked_at': '2026-11-03T10:00:00Z',
      'payer_id': 'p-1',
      'payer_name': 'Acme',
      'source': 'manual',
      'status': 'unclaimed',
      'description': 'Hotel $id',
    });

const ApiException _conflict = ApiException(
  kind: ApiErrorKind.server,
  statusCode: 409,
  code: ErrorObjectCode.versionConflict,
  message: 'conflict',
);

ApiException _payerCap() => const ApiException(
  kind: ApiErrorKind.server,
  statusCode: 422,
  code: ErrorObjectCode.domainRuleViolation,
  message: 'rule',
  details: <Detail>[
    Detail(
      code: 'record_limit_reached',
      message: 'You can keep up to 200 of these.',
      params: <String, String>{
        'resource': 'reimbursement_payers',
        'limit': '200',
      },
    ),
  ],
);

/// Closes the keyboard (a focused field keeps itself in view), scrolls to
/// the widget keyed [key], lays it out and taps it.
Future<void> tapKey(WidgetTester tester, String key) async {
  final Finder target = find.byKey(Key(key));
  FocusManager.instance.primaryFocus?.unfocus();
  await tester.pumpAndSettle();
  await tester.ensureVisible(target);
  await tester.pumpAndSettle();
  await tester.tap(target);
}

void main() {
  late AppLocalizations en;
  late AppLocalizations hi;
  late _MockClaimsApi api;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
    registerFallbackValue(const ClaimPatch(version: 1));
    registerFallbackValue(const ClaimItemsInput(version: 1));
  });

  setUp(() {
    api = _MockClaimsApi();
    when(() => api.payers()).thenAnswer(
      (_) async => <ClaimPayerDto>[
        _payer('p-1', 'Acme'),
        _payer('p-2', 'Globex'),
        _payer('p-3', 'Old Co', archived: true),
      ],
    );
  });

  Future<GoRouter> pump(WidgetTester tester, String location) async {
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: <Override>[claimsApiProvider.overrideWithValue(api)],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  group('the edit sent', () {
    test('only what changed, with the version shown', () {
      final ClaimPatch? patch = buildClaimPatch(
        _claim(notes: 'Old'),
        title: ' Trip to Pune ',
        notes: 'Old',
        reference: '',
        periodFrom: null,
        periodTo: null,
      );
      expect(patch!.toJson(), <String, Object?>{
        'version': 3,
        'title': 'Trip to Pune',
      });
    });

    test('nothing changed: nothing is sent', () {
      expect(
        buildClaimPatch(
          _claim(),
          title: 'November travel',
          notes: '',
          reference: '',
          periodFrom: null,
          periodTo: null,
          payerId: 'p-1',
          currency: 'inr',
        ),
        isNull,
      );
    });

    test('an emptied note clears it; periods clear or change', () {
      final ClaimDto c = _claim(
        notes: 'Old',
        periodFrom: '2026-11-01',
        periodTo: '2026-11-30',
      );
      final Map<String, Object?> cleared = buildClaimPatch(
        c,
        title: c.title,
        notes: ' ',
        reference: '',
        periodFrom: null,
        periodTo: null,
      )!.toJson();
      expect(cleared['notes'], '');
      expect(cleared['clear_period'], isTrue);
      expect(cleared.containsKey('period_from'), isFalse);
      final Map<String, Object?> one = buildClaimPatch(
        c,
        title: c.title,
        notes: 'Old',
        reference: '',
        periodFrom: null,
        periodTo: '2026-12-15',
      )!.toJson();
      expect(one['period_from'], '');
      expect(one['period_to'], '2026-12-15');
      expect(one.containsKey('clear_period'), isFalse);
    });

    test('payer and currency only in a draft without expenses', () {
      final Map<String, Object?> open = buildClaimPatch(
        _claim(),
        title: 'November travel',
        notes: '',
        reference: '',
        periodFrom: null,
        periodTo: null,
        payerName: ' Initech ',
        currency: 'usd',
      )!.toJson();
      expect(open['payer_name'], 'Initech');
      expect(open['currency'], 'USD');
      expect(open.containsKey('payer_id'), isFalse);
      expect(
        buildClaimPatch(
          _claim(),
          title: 'November travel',
          notes: '',
          reference: '',
          periodFrom: null,
          periodTo: null,
          payerId: 'p-2',
        )!.toJson()['payer_id'],
        'p-2',
      );
      expect(
        buildClaimPatch(
          _claim(withItems: true),
          title: 'November travel',
          notes: '',
          reference: '',
          periodFrom: null,
          periodTo: null,
          payerId: 'p-2',
          currency: 'USD',
        ),
        isNull,
      );
      expect(claimPayerEditable(_claim(withItems: true)), isFalse);
      expect(claimPayerEditable(_claim(status: 'submitted')), isFalse);
    });
  });

  group('expenses added', () {
    test('by hand: ticked items and one rate per other currency', () {
      final Map<String, Object?> json = buildClaimItemsInput(
        version: 3,
        currency: 'INR',
        chosen: <ReimbursableExpenseDto>[
          _expense('t1', '10.00', 'USD'),
          _expense('t2', '500.00', 'INR'),
        ],
        rates: <String, String>{'USD': ' 83.25 ', 'EUR': '90'},
      ).toJson();
      expect(json['version'], 3);
      expect(json['items'], <Object?>[
        <String, Object?>{'transaction_id': 't1'},
        <String, Object?>{'transaction_id': 't2'},
      ]);
      expect(json['fx_rates'], <Object?>[
        <String, Object?>{'currency': 'USD', 'rate': '83.25'},
      ]);
      expect(json['range'], isNull);
    });

    test('by date range: the range and no items', () {
      final Map<String, Object?> json = buildClaimItemsInput(
        version: 4,
        currency: 'INR',
        chosen: <ReimbursableExpenseDto>[_expense('t1', '10.00', 'INR')],
        rates: const <String, String>{},
        range: const ClaimRangeInput(from: '2026-11-01', to: '2026-11-30'),
      ).toJson();
      expect(json['items'], isNull);
      expect(json['fx_rates'], isNull);
      expect(json['range'], <String, Object?>{
        'from': '2026-11-01',
        'to': '2026-11-30',
      });
    });
  });

  test('the payer-label cap is told in its own words (en, hi)', () {
    expect(claimsError(en, _payerCap()), en.claimsErrPayerLimit('200'));
    expect(claimsError(hi, _payerCap()), hi.claimsErrPayerLimit('200'));
    expect(claimsError(en, _payerCap()), isNot(en.claimsErrLimit));
    expect(claimsError(en, _payerCap()), contains('payer'));
  });

  group('edit screen', () {
    testWidgets('a draft offers Edit and Add expenses; Edit saves only the '
        'changes with the version and goes back', (WidgetTester tester) async {
      ClaimDto current = _claim();
      when(() => api.get('c-1')).thenAnswer((_) async => current);
      when(() => api.update('c-1', any())).thenAnswer((_) async {
        current = _claim(version: 4, title: 'Pune trip');
        return current;
      });
      final GoRouter router = await pump(tester, '/claims/c-1');
      expect(find.byKey(const Key('claims.addItems')), findsOneWidget);
      await tester.tap(find.byKey(const Key('claims.edit')));
      await tester.pumpAndSettle();
      expect(locationOf(router), '/claims/c-1/edit');
      expect(find.text(en.claimsEditTitle), findsOneWidget);
      // A draft without expenses can still change its payer.
      expect(find.text(en.claimsPayerLocked), findsNothing);
      await tester.enterText(
        find.byKey(const Key('claimEdit.title')),
        'Pune trip',
      );
      await tapKey(tester, 'claimEdit.save');
      await tester.pumpAndSettle();
      final ClaimPatch sent =
          verify(() => api.update('c-1', captureAny())).captured.single
              as ClaimPatch;
      expect(sent.toJson(), <String, Object?>{
        'version': 3,
        'title': 'Pune trip',
      });
      expect(locationOf(router), '/claims/c-1');
      expect(find.text(en.claimsEditSaved), findsOneWidget);
    });

    testWidgets('a change made elsewhere (409) reloads the claim into the '
        'form and says so', (WidgetTester tester) async {
      ClaimDto current = _claim();
      when(() => api.get('c-1')).thenAnswer((_) async => current);
      when(() => api.update('c-1', any())).thenAnswer((_) async {
        current = _claim(version: 5, title: 'Renamed on the web');
        throw _conflict;
      });
      final GoRouter router = await pump(tester, '/claims/c-1/edit');
      await tester.enterText(
        find.byKey(const Key('claimEdit.title')),
        'Pune trip',
      );
      await tapKey(tester, 'claimEdit.save');
      await tester.pumpAndSettle();
      expect(find.text(en.versionConflictReloaded), findsOneWidget);
      expect(find.text('Renamed on the web'), findsWidgets);
      expect(locationOf(router), '/claims/c-1/edit');
      verify(() => api.get('c-1')).called(2);
    });

    testWidgets('with expenses the payer and currency are locked', (
      WidgetTester tester,
    ) async {
      when(() => api.get('c-1'))
          .thenAnswer((_) async => _claim(withItems: true));
      await pump(tester, '/claims/c-1/edit');
      expect(find.textContaining(en.claimsPayerLocked), findsOneWidget);
      expect(find.byType(DropdownButtonFormField<String>), findsNothing);
    });

    testWidgets('a new payer past the cap shows the payer-label limit', (
      WidgetTester tester,
    ) async {
      when(() => api.get('c-1')).thenAnswer((_) async => _claim());
      when(() => api.update('c-1', any())).thenThrow(_payerCap());
      await pump(tester, '/claims/c-1/edit');
      await tester.tap(find.byType(DropdownButtonFormField<String>));
      await tester.pumpAndSettle();
      // Archived payers are not offered.
      expect(find.text('Old Co'), findsNothing);
      await tester.tap(find.text(en.claimsFieldNewPayer).last);
      await tester.pumpAndSettle();
      await tester.enterText(
        find.byKey(const Key('claimEdit.payerName')),
        'Initech',
      );
      await tapKey(tester, 'claimEdit.save');
      await tester.pumpAndSettle();
      final ClaimPatch sent =
          verify(() => api.update('c-1', captureAny())).captured.single
              as ClaimPatch;
      expect(sent.payerName, 'Initech');
      expect(find.text(en.claimsErrPayerLimit('200')), findsOneWidget);
    });

    testWidgets('a cancelled claim cannot be edited', (
      WidgetTester tester,
    ) async {
      when(() => api.get('c-1'))
          .thenAnswer((_) async => _claim(status: 'cancelled'));
      await pump(tester, '/claims/c-1/edit');
      expect(find.text(en.claimsEditNotAllowed), findsOneWidget);
      expect(find.byKey(const Key('claimEdit.save')), findsNothing);
    });

    testWidgets('a missing title is caught before sending', (
      WidgetTester tester,
    ) async {
      when(() => api.get('c-1')).thenAnswer((_) async => _claim());
      await pump(tester, '/claims/c-1/edit');
      await tester.enterText(find.byKey(const Key('claimEdit.title')), ' ');
      await tapKey(tester, 'claimEdit.save');
      await tester.pumpAndSettle();
      expect(find.text(en.claimsTitleRequired), findsOneWidget);
      verifyNever(() => api.update(any(), any()));
    });
  });

  group('add expenses screen', () {
    void stubExpenses(List<ReimbursableExpenseDto> list) => when(
      () => api.reimbursables(
        payerId: any(named: 'payerId'),
        status: any(named: 'status'),
        from: any(named: 'from'),
        to: any(named: 'to'),
      ),
    ).thenAnswer((_) async => list);

    testWidgets('ticks expenses, asks a rate for another currency and sends '
        'them with the version', (WidgetTester tester) async {
      ClaimDto current = _claim();
      when(() => api.get('c-1')).thenAnswer((_) async => current);
      stubExpenses(<ReimbursableExpenseDto>[
        _expense('t1', '2500.00', 'INR'),
        _expense('t2', '10.00', 'USD'),
      ]);
      when(() => api.addItems('c-1', any())).thenAnswer((_) async {
        current = _claim(version: 4, withItems: true);
        return current;
      });
      final GoRouter router = await pump(tester, '/claims/c-1');
      await tester.tap(find.byKey(const Key('claims.addItems')));
      await tester.pumpAndSettle();
      expect(locationOf(router), '/claims/c-1/add');
      verify(
        () => api.reimbursables(
          payerId: 'p-1',
          status: any(named: 'status'),
          from: any(named: 'from'),
          to: any(named: 'to'),
        ),
      ).called(greaterThanOrEqualTo(1));

      // Nothing ticked: said on the screen, nothing sent.
      await tapKey(tester, 'claimAdd.save');
      await tester.pumpAndSettle();
      expect(find.text(en.claimsChooseItems), findsOneWidget);
      verifyNever(() => api.addItems(any(), any()));

      await tester.tap(find.text('Hotel t1'));
      await tester.tap(find.text('Hotel t2'));
      await tester.pumpAndSettle();
      expect(find.text(en.claimsRatesTitle), findsOneWidget);
      await tapKey(tester, 'claimAdd.save');
      await tester.pumpAndSettle();
      expect(find.text(en.claimsRateRequired), findsOneWidget);
      await tester.enterText(
        find.widgetWithText(TextField, en.claimsRateLabel('INR', 'USD')),
        '83.25',
      );
      await tester.pumpAndSettle();
      await tapKey(tester, 'claimAdd.save');
      await tester.pumpAndSettle();
      final ClaimItemsInput sent =
          verify(() => api.addItems('c-1', captureAny())).captured.single
              as ClaimItemsInput;
      expect(sent.toJson(), <String, Object?>{
        'version': 3,
        'items': <Object?>[
          <String, Object?>{'transaction_id': 't1'},
          <String, Object?>{'transaction_id': 't2'},
        ],
        'fx_rates': <Object?>[
          <String, Object?>{'currency': 'USD', 'rate': '83.25'},
        ],
      });
      expect(locationOf(router), '/claims/c-1');
      expect(find.text(en.claimsItemsAdded), findsOneWidget);
    });

    testWidgets('a change made elsewhere (409) reloads and says so', (
      WidgetTester tester,
    ) async {
      when(() => api.get('c-1')).thenAnswer((_) async => _claim());
      stubExpenses(<ReimbursableExpenseDto>[_expense('t1', '100.00', 'INR')]);
      when(() => api.addItems('c-1', any())).thenThrow(_conflict);
      await pump(tester, '/claims/c-1/add');
      await tester.tap(find.text('Hotel t1'));
      await tester.pumpAndSettle();
      await tapKey(tester, 'claimAdd.save');
      await tester.pumpAndSettle();
      expect(find.text(en.versionConflictReloaded), findsOneWidget);
      verify(() => api.get('c-1')).called(2);
    });

    testWidgets('a submitted claim cannot take more expenses', (
      WidgetTester tester,
    ) async {
      when(
        () => api.get('c-1'),
      ).thenAnswer((_) async => _claim(status: 'submitted', withItems: true));
      await pump(tester, '/claims/c-1/add');
      expect(find.text(en.claimsAddItemsNotDraft), findsOneWidget);
      expect(find.byKey(const Key('claimAdd.save')), findsNothing);
    });

    testWidgets('fits at 200% text in Hindi', (WidgetTester tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      when(() => api.get('c-1')).thenAnswer((_) async => _claim());
      stubExpenses(<ReimbursableExpenseDto>[_expense('t1', '100.00', 'INR')]);
      final ({Widget app, GoRouter router}) r = routedApp(
        '/claims/c-1/add',
        locale: const Locale('hi'),
        overrides: <Override>[claimsApiProvider.overrideWithValue(api)],
      );
      await tester.pumpWidget(r.app);
      await tester.pumpAndSettle();
      expect(find.text(hi.claimsAddItemsTitle), findsOneWidget);
      expect(tester.takeException(), isNull);
      r.router.go('/claims/c-1/edit');
      await tester.pumpAndSettle();
      expect(find.text(hi.claimsEditTitle), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });
}

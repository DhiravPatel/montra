import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';

import '../../helpers/cash_drawer_fakes.dart';

void main() {
  late MockCashDrawerApi api;
  late MockCashLabelsApi labels;
  late MockCashAccountsApi accounts;

  setUpAll(registerCashDrawerFallbacks);

  setUp(() {
    api = MockCashDrawerApi();
    labels = MockCashLabelsApi();
    accounts = MockCashAccountsApi();
    when(() => api.drawer('cash-1')).thenAnswer((_) async => cashDrawer());
    when(() => api.board('cash-1')).thenAnswer((_) async => cashBoard());
    when(() => api.denominations('INR'))
        .thenAnswer((_) async => cashDenominations());
    when(
      () =>
          labels.listCategories(includeArchived: any(named: 'includeArchived')),
    ).thenAnswer((_) async => <CategoryDto>[]);
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, (_) async => null);
  });

  List<Override> overrides() => <Override>[
    cashDrawerApiProvider.overrideWithValue(api),
    labelsApiProvider.overrideWithValue(labels),
    accountsApiProvider.overrideWithValue(accounts),
  ];

  Future<GoRouter> pump(
    WidgetTester tester, [
    String location = '/accounts/cash-1/cash/count',
  ]) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = cashDrawerApp(
      location,
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  Future<void> tapVisible(WidgetTester tester, Finder finder) async {
    FocusManager.instance.primaryFocus?.unfocus();
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
      finder,
      300,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  Future<void> addNotes(WidgetTester tester, String tooltip, int times) async {
    for (int i = 0; i < times; i++) {
      await tester.scrollUntilVisible(
        find.byTooltip(tooltip),
        300,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.tap(find.byTooltip(tooltip));
      await tester.pump();
    }
  }

  String remaining(WidgetTester tester) => tester
      .widget<Text>(find.byKey(const ValueKey<String>('resolve-remaining')))
      .data!;

  testWidgets('the counter and the resolve panel meet the tap target, '
      'label and contrast guidelines', (WidgetTester tester) async {
    final SemanticsHandle semantics = tester.ensureSemantics();
    when(() => api.count('cash-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async => cashCount());
    await pump(tester);
    await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
    await expectLater(tester, meetsGuideline(iOSTapTargetGuideline));
    await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
    await expectLater(tester, meetsGuideline(textContrastGuideline));
    await tapVisible(tester, find.text('Done'));
    await tapVisible(tester, find.text('Add a forgotten expense'));
    await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
    await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
    semantics.dispose();
  });

  testWidgets('a count that matches is saved with exactly the counted lines', (
    WidgetTester tester,
  ) async {
    when(() => api.count('cash-1', any(), key: any(named: 'key'))).thenAnswer(
      (_) async =>
          cashCount(status: 'matched', total: '1000.00', difference: '0.00'),
    );
    await pump(tester);
    expect(find.text('Count Wallet'), findsOneWidget);
    // Hidden denominations are not on the counter.
    expect(find.byTooltip('One more ₹1.00 coin'), findsNothing);
    await addNotes(tester, 'One more ₹500.00 note', 2);
    await tapVisible(tester, find.text('Done'));

    final List<Object?> captured = verify(
      () => api.count('cash-1', captureAny(), key: captureAny(named: 'key')),
    ).captured;
    expect((captured.first! as CashCountInput).toJson(), <String, Object?>{
      'lines': <Object?>[
        <String, Object?>{'kind': 'note', 'quantity': 2, 'value': '500.00'},
      ],
    });
    expect((captured.last! as String).length, greaterThanOrEqualTo(8));
    expect(find.text('Counted, matches.'), findsOneWidget);
    expect(find.text('Back to the drawer'), findsOneWidget);
    await tester.tap(find.text('Count again'));
    await tester.pumpAndSettle();
    // A fresh counter.
    expect(find.text('Count Wallet'), findsOneWidget);
    expect(find.text('₹0.00'), findsWidgets);
  });

  testWidgets('less cash than tracked: forgotten expenses update the '
      'remaining difference live, the rest is recorded as unexplained', (
    WidgetTester tester,
  ) async {
    when(() => api.count('cash-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async => cashCount());
    when(() => api.resolve('count-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async => cashCount(status: 'resolved'));
    await pump(tester);
    await addNotes(tester, 'One more ₹500.00 note', 1);
    await tapVisible(tester, find.text('Done'));

    expect(find.text('₹340.00 less than Montra expects.'), findsOneWidget);
    expect(find.text('Resolve the difference'), findsOneWidget);
    expect(remaining(tester), '-₹340.00');
    expect(find.text('Save and record ₹340.00 as unexplained'), findsOneWidget);

    await tapVisible(tester, find.text('Add a forgotten expense'));
    await tester.enterText(find.widgetWithText(TextField, 'Amount'), '40');
    await tester.pump();
    expect(remaining(tester), '-₹300.00');
    await tester.enterText(find.widgetWithText(TextField, 'Note'), 'Chai');
    await tester.pump();

    await tapVisible(
      tester,
      find.text('Save and record ₹300.00 as unexplained'),
    );
    final CashResolveInput input =
        verify(
              () =>
                  api.resolve('count-1', captureAny(), key: any(named: 'key')),
            ).captured.single
            as CashResolveInput;
    expect(input.toJson(), <String, Object?>{
      'items': <Object?>[
        <String, Object?>{
          'amount': '40.00',
          'local_date': '2026-11-15',
          'note': 'Chai',
          'type': 'expense',
        },
      ],
      'remainder': 'unexplained',
      'version': 1,
    });
    expect(find.text('Resolved'), findsWidgets);
    expect(
      find.text('The tracked balance now equals what you counted.'),
      findsOneWidget,
    );
  });

  testWidgets('leave it keeps the open difference without items', (
    WidgetTester tester,
  ) async {
    when(() => api.count('cash-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async => cashCount());
    when(() => api.resolve('count-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async => cashCount(status: 'left'));
    await pump(tester);
    await tapVisible(tester, find.text('Done'));
    await tapVisible(tester, find.text('Leave it'));
    final CashResolveInput input =
        verify(
              () =>
                  api.resolve('count-1', captureAny(), key: any(named: 'key')),
            ).captured.single
            as CashResolveInput;
    expect(input.toJson(), <String, Object?>{
      'remainder': 'leave',
      'version': 1,
    });
    expect(
      find.text(
        'The count is saved with the open difference. Nothing else changed.',
      ),
      findsOneWidget,
    );
  });

  testWidgets('items that explain the whole difference are just saved; a bad '
      'amount is flagged first', (WidgetTester tester) async {
    when(() => api.count('cash-1', any(), key: any(named: 'key'))).thenAnswer(
      (_) async => cashCount(
        total: '1200.00',
        expected: '1000.00',
        difference: '200.00',
      ),
    );
    when(() => api.resolve('count-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async => cashCount(status: 'resolved'));
    await pump(tester);
    await tapVisible(tester, find.text('Done'));
    expect(find.text('₹200.00 more than Montra expects.'), findsOneWidget);
    expect(remaining(tester), '₹200.00');

    await tapVisible(tester, find.text('Add forgotten income'));
    await tester.enterText(find.widgetWithText(TextField, 'Amount'), 'abc');
    await tester.pump();
    await tapVisible(
      tester,
      find.text('Save and record ₹200.00 as unexplained'),
    );
    expect(find.text('Enter an amount greater than zero.'), findsOneWidget);
    verifyNever(() => api.resolve(any(), any(), key: any(named: 'key')));

    await tester.enterText(find.widgetWithText(TextField, 'Amount'), '200');
    await tester.pump();
    expect(remaining(tester), '₹0.00');
    expect(
      find.text('Your items explain the whole difference.'),
      findsOneWidget,
    );
    await tapVisible(tester, find.text('Save'));
    final CashResolveInput input =
        verify(
              () =>
                  api.resolve('count-1', captureAny(), key: any(named: 'key')),
            ).captured.single
            as CashResolveInput;
    expect(input.toJson()['remainder'], 'leave');
    expect(input.toJson()['items'], <Object?>[
      <String, Object?>{
        'amount': '200.00',
        'local_date': '2026-11-15',
        'type': 'income',
      },
    ]);
  });

  testWidgets('a count resolved elsewhere is reloaded', (
    WidgetTester tester,
  ) async {
    when(() => api.count('cash-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async => cashCount());
    when(() => api.resolve('count-1', any(), key: any(named: 'key'))).thenThrow(
      cashError(ErrorObjectCode.domainRuleViolation, detail: 'count_not_open'),
    );
    when(() => api.getCount('count-1'))
        .thenAnswer((_) async => cashCount(status: 'left', version: 2));
    await pump(tester);
    await tapVisible(tester, find.text('Done'));
    await tapVisible(tester, find.text('Leave it'));
    verify(() => api.getCount('count-1')).called(1);
    expect(find.text('Left as it is'), findsWidgets);
  });

  testWidgets('one envelope can be counted', (WidgetTester tester) async {
    when(() => api.count('cash-1', any(), key: any(named: 'key'))).thenAnswer(
      (_) async => cashCount(
        status: 'matched',
        total: '500.00',
        expected: '500.00',
        difference: '0.00',
        envelopeId: 'env-rent',
        envelopeName: 'Rent',
      ),
    );
    await pump(tester, '/accounts/cash-1/cash/count?envelope=env-rent');
    expect(find.text('Count the Rent envelope'), findsOneWidget);
    await addNotes(tester, 'One more ₹500.00 note', 1);
    await tapVisible(tester, find.text('Done'));
    final CashCountInput input =
        verify(() => api.count('cash-1', captureAny(), key: any(named: 'key')))
                .captured
                .single
            as CashCountInput;
    expect(input.envelopeId, 'env-rent');
    expect(find.text('The Rent envelope held'), findsOneWidget);
  });

  testWidgets('a currency without standard notes asks for the ones held and '
      'remembers them', (WidgetTester tester) async {
    when(() => api.denominations('INR')).thenAnswer(
      (_) async => cashDenominations(
        hasDefaults: false,
        list: <(String, String, bool, bool)>[],
      ),
    );
    when(() => api.saveDenominations('INR', any())).thenAnswer(
      (_) async => cashDenominations(
        hasDefaults: false,
        list: <(String, String, bool, bool)>[('note', '50.00', false, true)],
      ),
    );
    await pump(tester);
    expect(find.text('No standard notes and coins for INR'), findsOneWidget);
    expect(
      find.text('No denominations yet. Add the notes and coins you hold.'),
      findsOneWidget,
    );
    await tester.enterText(
      find.widgetWithText(TextField, 'Add a denomination'),
      '50',
    );
    await tapVisible(tester, find.text('Add'));
    final CashDenominationsInput input =
        verify(() => api.saveDenominations('INR', captureAny())).captured.single
            as CashDenominationsInput;
    expect(input.toJson(), <String, Object?>{
      'denominations': <Object?>[
        <String, Object?>{'kind': 'note', 'value': '50.00'},
      ],
    });
    expect(find.byTooltip('One more ₹50.00 note'), findsOneWidget);
  });

  testWidgets('the count screen has the drawer\'s permission states', (
    WidgetTester tester,
  ) async {
    when(() => api.drawer('other'))
        .thenThrow(cashError(ErrorObjectCode.notFound, status: 404));
    await pump(tester, '/accounts/other/cash/count');
    expect(find.text('Account not found'), findsOneWidget);
    verifyNever(() => api.count(any(), any(), key: any(named: 'key')));
  });

  testWidgets('a failed count keeps the counter and explains why', (
    WidgetTester tester,
  ) async {
    when(() => api.count('cash-1', any(), key: any(named: 'key'))).thenThrow(
      cashError(
        ErrorObjectCode.domainRuleViolation,
        detail: 'account_inactive',
      ),
    );
    await pump(tester);
    await addNotes(tester, 'One more ₹100.00 note', 3);
    await tapVisible(tester, find.text('Done'));
    expect(find.text('This account is archived or closed.'), findsOneWidget);
    expect(find.text('3'), findsOneWidget);
  });
}

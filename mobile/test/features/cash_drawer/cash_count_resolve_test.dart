import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';

import '../../helpers/cash_drawer_fakes.dart';

/// The count screen: forgotten ATM withdrawals, a count that changed
/// elsewhere while resolving, and the notes-and-coins preferences.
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
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer(
          (_) async => <AccountDto>[
            cashTestAccount(),
            cashTestAccount(id: 'cash-1', name: 'Wallet', type: 'cash'),
            cashTestAccount(id: 'usd-1', name: 'US card', currency: 'USD'),
          ],
        );
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, (_) async => null);
  });

  List<Override> overrides() => <Override>[
    cashDrawerApiProvider.overrideWithValue(api),
    labelsApiProvider.overrideWithValue(labels),
    accountsApiProvider.overrideWithValue(accounts),
  ];

  Future<void> pump(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = cashDrawerApp(
      '/accounts/cash-1/cash/count',
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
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

  String remaining(WidgetTester tester) => tester
      .widget<Text>(find.byKey(const ValueKey<String>('resolve-remaining')))
      .data!;

  CashCountDto more({int version = 1}) => cashCount(
    total: '1200.00',
    expected: '1000.00',
    difference: '200.00',
    version: version,
  );

  testWidgets('more cash than tracked: a forgotten ATM withdrawal needs a '
      'same-currency bank account, counts as an inflow and is sent as one', (
    WidgetTester tester,
  ) async {
    int calls = 0;
    when(() => api.count('cash-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async => more());
    when(() => api.resolve('count-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async {
          calls++;
          if (calls == 1) {
            throw const ApiException(
              kind: ApiErrorKind.server,
              code: ErrorObjectCode.domainRuleViolation,
              statusCode: 422,
              message: 'Server message',
              details: <Detail>[
                Detail(
                  code: 'atm_currency_mismatch',
                  field: 'items[0].bank_account_id',
                  message: 'Server message',
                ),
              ],
            );
          }
          return cashCount(
            status: 'resolved',
            resolution: 'forgotten_items_and_unexplained',
            transactions: <Map<String, Object?>>[
              cashCountTxJson(
                id: 'tx-atm',
                type: 'transfer',
                amount: '150.00',
                transferId: 'tr-1',
              ),
            ],
          );
        });
    await pump(tester);
    await tapVisible(tester, find.text('Done'));
    await tapVisible(tester, find.text('Add forgotten income'));
    expect(find.text('What was it?'), findsOneWidget);
    await tapVisible(tester, find.text('ATM withdrawal'));
    // No category for a withdrawal; the fee is the bank's.
    expect(find.text('Category'), findsNothing);
    expect(find.text('ATM fee'), findsOneWidget);
    await tester.enterText(find.widgetWithText(TextField, 'Amount'), '150');
    await tester.pump();
    expect(remaining(tester), '₹50.00');
    await tapVisible(
      tester,
      find.text('Save and record ₹50.00 as unexplained'),
    );
    expect(find.text('Choose an account.'), findsOneWidget);
    verifyNever(() => api.resolve(any(), any(), key: any(named: 'key')));

    await tapVisible(tester, find.text('Choose an account'));
    // Cash accounts and other currencies are not offered.
    expect(find.text('US card'), findsNothing);
    expect(find.text('Wallet'), findsNothing);
    await tester.tap(find.text('HDFC Savings'));
    await tester.pumpAndSettle();
    await tester.enterText(find.widgetWithText(TextField, 'ATM fee'), '20');
    await tapVisible(
      tester,
      find.text('Save and record ₹50.00 as unexplained'),
    );
    // The bank-side refusal lands on the item's account field.
    expect(
      find.text('The bank account and the cash must use the same currency.'),
      findsWidgets,
    );

    await tapVisible(
      tester,
      find.text('Save and record ₹50.00 as unexplained'),
    );
    final List<Object?> sent = verify(
      () => api.resolve('count-1', captureAny(), key: any(named: 'key')),
    ).captured;
    expect((sent.last! as CashResolveInput).toJson(), <String, Object?>{
      'items': <Object?>[
        <String, Object?>{
          'amount': '150.00',
          'bank_account_id': 'bank-1',
          'fee': '20.00',
          'local_date': '2026-11-15',
          'type': 'atm_withdrawal',
        },
      ],
      'remainder': 'unexplained',
      'version': 1,
    });
    await tester.scrollUntilVisible(
      find.text('ATM withdrawal (transfer from a bank account)'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
  });

  testWidgets('a count that changed elsewhere but is still open continues '
      'with its fresh version and keeps the typed items', (
    WidgetTester tester,
  ) async {
    int calls = 0;
    when(() => api.count('cash-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async => cashCount());
    when(() => api.resolve('count-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async {
          calls++;
          if (calls == 1) {
            throw cashError(ErrorObjectCode.versionConflict, status: 409);
          }
          return cashCount(status: 'resolved', version: 3);
        });
    when(() => api.getCount('count-1'))
        .thenAnswer((_) async => cashCount(version: 2));
    await pump(tester);
    await tapVisible(tester, find.text('Done'));
    await tapVisible(tester, find.text('Add a forgotten expense'));
    await tester.enterText(find.widgetWithText(TextField, 'Amount'), '40');
    await tester.pump();
    await tapVisible(
      tester,
      find.text('Save and record ₹300.00 as unexplained'),
    );
    verify(() => api.getCount('count-1')).called(1);
    expect(
      find.text(
        'This count changed elsewhere. We’ve loaded the latest version and '
        'kept your items: check them and save again.',
      ),
      findsOneWidget,
    );
    // Still open, the item is still there.
    expect(remaining(tester), '-₹300.00');
    expect(find.widgetWithText(TextField, '40'), findsOneWidget);

    await tapVisible(
      tester,
      find.text('Save and record ₹300.00 as unexplained'),
    );
    final List<Object?> sent = verify(
      () => api.resolve('count-1', captureAny(), key: any(named: 'key')),
    ).captured;
    expect((sent.last! as CashResolveInput).version, 2);
    expect((sent.last! as CashResolveInput).items, hasLength(1));
    expect(find.text('Resolved'), findsWidgets);
  });

  testWidgets('hiding a denomination saves the preference', (
    WidgetTester tester,
  ) async {
    final CashDenominationSetDto hiddenNote = cashDenominations(
      list: <(String, String, bool, bool)>[
        ('note', '500.00', false, false),
        ('note', '100.00', false, false),
        ('note', '20.00', true, false),
        ('coin', '20.00', false, false),
        ('coin', '1.00', true, false),
      ],
    );
    when(() => api.saveDenominations('INR', any())).thenAnswer((_) async {
      // The server now answers with the note hidden.
      when(() => api.denominations('INR')).thenAnswer((_) async => hiddenNote);
      return hiddenNote;
    });
    await pump(tester);
    await tapVisible(tester, find.text('Show or hide notes and coins'));
    await tapVisible(
      tester,
      find.widgetWithText(CheckboxListTile, '₹20.00 note'),
    );
    final CashDenominationsInput input =
        verify(() => api.saveDenominations('INR', captureAny())).captured.single
            as CashDenominationsInput;
    expect(input.toJson(), <String, Object?>{
      'denominations': <Object?>[
        <String, Object?>{'hidden': true, 'kind': 'note', 'value': '20.00'},
        <String, Object?>{'hidden': true, 'kind': 'coin', 'value': '1.00'},
      ],
    });
    // The note left the counter.
    expect(find.byTooltip('One more ₹20.00 note'), findsNothing);
    expect(find.byTooltip('One more ₹20.00 coin'), findsWidgets);
  });

  testWidgets('a failed hide says so', (WidgetTester tester) async {
    when(() => api.saveDenominations('INR', any()))
        .thenThrow(cashError(ErrorObjectCode.internalError, status: 500));
    await pump(tester);
    await tapVisible(tester, find.text('Show or hide notes and coins'));
    await tapVisible(
      tester,
      find.widgetWithText(CheckboxListTile, '₹20.00 note'),
    );
    expect(
      find.text('We couldn’t save which notes and coins to show. Try again.'),
      findsOneWidget,
    );
  });

  testWidgets('two quick additions are both saved, one after the other', (
    WidgetTester tester,
  ) async {
    final List<CashDenominationsInput> saved = <CashDenominationsInput>[];
    final Completer<void> first = Completer<void>();
    when(() => api.saveDenominations('INR', any()))
        .thenAnswer((Invocation i) async {
          saved.add(i.positionalArguments[1] as CashDenominationsInput);
          if (saved.length == 1) {
            await first.future;
          }
          return cashDenominations();
        });
    await pump(tester);
    final Finder field = find.widgetWithText(TextField, 'Add a denomination');
    await tester.scrollUntilVisible(
      field,
      300,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.enterText(field, '50');
    await tester.ensureVisible(find.text('Add'));
    await tester.tap(find.text('Add'));
    await tester.pump();
    await tester.enterText(field, '200');
    await tester.ensureVisible(find.text('Add'));
    await tester.tap(find.text('Add'));
    await tester.pump();
    // The second save waits for the first.
    expect(saved, hasLength(1));
    first.complete();
    await tester.pumpAndSettle();
    expect(saved, hasLength(2));
    final List<Object?> last =
        saved.last.toJson()['denominations']! as List<Object?>;
    expect(
      last,
      containsAll(<Object?>[
        <String, Object?>{'kind': 'note', 'value': '50.00'},
        <String, Object?>{'kind': 'note', 'value': '200.00'},
      ]),
    );
    expect(find.byTooltip('One more ₹50.00 note'), findsOneWidget);
    expect(find.byTooltip('One more ₹200.00 note'), findsOneWidget);
  });
}

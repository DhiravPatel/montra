import 'dart:async';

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
import 'package:montra_mobile/features/payment_methods/data/payment_methods_api.dart';
import 'package:montra_mobile/features/transactions/data/transactions_api.dart';

import '../../helpers/cash_drawer_fakes.dart'
    show MockCashDrawerApi, cashBoard, cashError;
import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';

/// A new expense on a cash account with envelopes says which envelope pays
/// (the category's, else Unassigned, until one is picked), sends it
/// explicitly, and asks before taking an envelope below zero.
void main() {
  late MockTransactionsApi api;
  late MockAccountsApi accounts;
  late MockLabelsApi labels;
  late MockPaymentMethodsApi methods;
  late MockCashDrawerApi cash;
  late List<TransactionInput> sent;

  setUpAll(registerFinanceFallbacks);

  CreateResult paidFrom(TransactionInput input, {String? name}) =>
      CreateResult.fromJson(<String, Object?>{
        ...createResult(transaction(amount: input.amount, accountId: 'cash-1'))
            .toJson(),
        'cash_envelope': <String, Object?>{
          'envelope_id': ?(name == null ? null : 'env-food'),
          'envelope_name': ?name,
          'envelope_balance': moneyJson(name == null ? '360.00' : '60.00'),
        },
      });

  setUp(() {
    api = MockTransactionsApi();
    accounts = MockAccountsApi();
    labels = MockLabelsApi();
    methods = MockPaymentMethodsApi();
    cash = MockCashDrawerApi();
    sent = <TransactionInput>[];
    stubLabels(labels, categories: <CategoryDto>[category()]);
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer(
          (_) async => <AccountDto>[
            account(id: 'cash-1', name: 'Wallet', type: 'cash'),
          ],
        );
    when(() => methods.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <PaymentMethodDto>[]);
    when(
      () => api.list(
        any(),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer((_) async => page(<TransactionDto>[]));
    when(() => cash.board('cash-1')).thenAnswer((_) async => cashBoard());
    when(() => api.create(any(), key: any(named: 'key')))
        .thenAnswer((Invocation i) async {
          final TransactionInput input =
              i.positionalArguments.first as TransactionInput;
          sent.add(input);
          return paidFrom(input, name: 'Groceries');
        });
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, (_) async => null);
  });

  List<Override> overrides() => <Override>[
    transactionsApiProvider.overrideWithValue(api),
    accountsApiProvider.overrideWithValue(accounts),
    labelsApiProvider.overrideWithValue(labels),
    paymentMethodsApiProvider.overrideWithValue(methods),
    cashDrawerApiProvider.overrideWithValue(cash),
  ];

  Future<GoRouter> open(WidgetTester tester, {String type = 'expense'}) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      '/transactions',
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    unawaited(r.router.push<Object?>('/transactions/new?type=$type'));
    await tester.pumpAndSettle();
    return r.router;
  }

  Future<void> tapVisible(WidgetTester tester, Finder finder) async {
    FocusManager.instance.primaryFocus?.unfocus();
    await tester.pumpAndSettle();
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  Future<void> pickCategory(WidgetTester tester) async {
    await tapVisible(tester, find.text('Category'));
    await tester.tap(find.text('Groceries').last);
    await tester.pumpAndSettle();
  }

  Map<String, Object?>? envelopeOf(TransactionInput input) =>
      input.toJson()['cash_envelope'] as Map<String, Object?>?;

  testWidgets('the envelope follows the category until one is picked, is '
      'sent explicitly, and the snackbar names who paid', (
    WidgetTester tester,
  ) async {
    await open(tester);
    expect(find.text('Envelope'), findsOneWidget);
    // No category yet: Unassigned.
    expect(find.text('Unassigned'), findsOneWidget);
    await tester.enterText(find.widgetWithText(TextFormField, 'Amount'), '40');
    await pickCategory(tester);
    // Groceries has its own envelope.
    expect(
      find.descendant(
        of: find.byKey(const ValueKey<String>('transaction-envelope')),
        matching: find.text('Groceries'),
      ),
      findsOneWidget,
    );
    await tapVisible(tester, find.text('Save'));
    expect(envelopeOf(sent.single), <String, Object?>{
      'envelope': <String, Object?>{
        'envelope_id': 'env-food',
        'mode': 'envelope',
      },
    });
    expect(find.text('Saved. Groceries now holds ₹60.00.'), findsOneWidget);
  });

  testWidgets('a picked envelope stays when the category changes; the '
      'options say what each holds', (WidgetTester tester) async {
    await open(tester);
    await tester.enterText(find.widgetWithText(TextFormField, 'Amount'), '40');
    await tapVisible(
      tester,
      find.byKey(const ValueKey<String>('transaction-envelope')),
    );
    expect(find.text('Holds ₹400.00'), findsOneWidget);
    expect(find.text('Holds ₹500.00'), findsOneWidget);
    await tester.tap(find.text('Rent').last);
    await tester.pumpAndSettle();
    await pickCategory(tester);
    await tapVisible(tester, find.text('Save'));
    expect(envelopeOf(sent.single), <String, Object?>{
      'envelope': <String, Object?>{
        'envelope_id': 'env-rent',
        'mode': 'envelope',
      },
    });
  });

  testWidgets('Unassigned is sent explicitly', (WidgetTester tester) async {
    await open(tester);
    await tester.enterText(find.widgetWithText(TextFormField, 'Amount'), '40');
    await tapVisible(tester, find.text('Save'));
    expect(envelopeOf(sent.single), <String, Object?>{
      'envelope': <String, Object?>{'mode': 'unassigned'},
    });
  });

  testWidgets('below zero: warns, then takes the rest from another envelope '
      'or lets it go below zero', (WidgetTester tester) async {
    when(() => api.create(any(), key: any(named: 'key')))
        .thenAnswer((Invocation i) async {
          final TransactionInput input =
              i.positionalArguments.first as TransactionInput;
          sent.add(input);
          final TransactionCashEnvelopeInput? e = input.cashEnvelope;
          if (e?.cover == null && e?.allowNegative != true) {
            throw cashError(
              ErrorObjectCode.domainRuleViolation,
              detail: 'envelope_would_go_negative',
              params: <String, String>{
                'available': '100.00',
                'shortfall': '20.00',
                'currency': 'INR',
              },
            );
          }
          return paidFrom(input, name: 'Groceries');
        });
    final List<String> haptics = <String>[];
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, (
          MethodCall call,
        ) async {
          if (call.method == 'HapticFeedback.vibrate') {
            haptics.add(call.arguments as String);
          }
          return null;
        });
    await open(tester);
    await tester.enterText(find.widgetWithText(TextFormField, 'Amount'), '120');
    await pickCategory(tester);
    await tapVisible(tester, find.text('Save'));
    expect(find.text('This envelope would go below zero'), findsOneWidget);
    expect(find.text('It holds ₹100.00; ₹20.00 is missing.'), findsOneWidget);
    expect(haptics, contains('HapticFeedbackType.heavyImpact'));
    // Nothing was stored; Save is replaced by the two ways on.
    expect(find.text('Save'), findsNothing);
    await tapVisible(tester, find.text('Take it and save'));
    expect(sent, hasLength(2));
    expect(envelopeOf(sent.last), <String, Object?>{
      'cover': <String, Object?>{'mode': 'unassigned'},
      'envelope': <String, Object?>{
        'envelope_id': 'env-food',
        'mode': 'envelope',
      },
    });
    expect(find.text('Saved. Groceries now holds ₹60.00.'), findsOneWidget);
  });

  testWidgets('below zero can also be allowed; changing the amount asks '
      'again', (WidgetTester tester) async {
    when(() => api.create(any(), key: any(named: 'key'))).thenAnswer((
      Invocation i,
    ) async {
      final TransactionInput input =
          i.positionalArguments.first as TransactionInput;
      sent.add(input);
      if (input.cashEnvelope?.allowNegative != true) {
        throw cashError(
          ErrorObjectCode.domainRuleViolation,
          detail: 'envelope_would_go_negative',
          params: <String, String>{'available': '100.00', 'shortfall': '20.00'},
        );
      }
      return paidFrom(input, name: 'Groceries');
    });
    await open(tester);
    await tester.enterText(find.widgetWithText(TextFormField, 'Amount'), '120');
    await pickCategory(tester);
    await tapVisible(tester, find.text('Save'));
    expect(find.text('Save anyway (below zero)'), findsOneWidget);
    await tester.enterText(find.widgetWithText(TextFormField, 'Amount'), '130');
    await tester.pumpAndSettle();
    expect(find.text('Save anyway (below zero)'), findsNothing);
    await tapVisible(tester, find.text('Save'));
    await tapVisible(tester, find.text('Save anyway (below zero)'));
    expect(sent.last.amount, '130.00');
    expect(envelopeOf(sent.last), <String, Object?>{
      'allow_negative': true,
      'envelope': <String, Object?>{
        'envelope_id': 'env-food',
        'mode': 'envelope',
      },
    });
  });

  testWidgets('when the envelopes cannot load, the form says what will '
      'happen and leaves the choice to the server', (
    WidgetTester tester,
  ) async {
    when(() => cash.board('cash-1')).thenThrow(offline);
    when(() => api.create(any(), key: any(named: 'key')))
        .thenAnswer((Invocation i) async {
          final TransactionInput input =
              i.positionalArguments.first as TransactionInput;
          sent.add(input);
          return createResult(transaction(accountId: 'cash-1'));
        });
    await open(tester);
    expect(
      find.text('We couldn’t load this cash account’s envelopes'),
      findsOneWidget,
    );
    expect(
      find.text(
        'The expense will be paid from the envelope linked to its category, '
        'else from Unassigned.',
      ),
      findsOneWidget,
    );
    await tester.enterText(find.widgetWithText(TextFormField, 'Amount'), '40');
    await tapVisible(tester, find.text('Save'));
    expect(sent.single.cashEnvelope, isNull);
    expect(find.text('Expense saved.'), findsOneWidget);
  });

  testWidgets('income and other accounts have no envelope', (
    WidgetTester tester,
  ) async {
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <AccountDto>[account()]);
    when(() => api.create(any(), key: any(named: 'key')))
        .thenAnswer((Invocation i) async {
          final TransactionInput input =
              i.positionalArguments.first as TransactionInput;
          sent.add(input);
          return createResult(transaction());
        });
    await open(tester);
    expect(find.text('Envelope'), findsNothing);
    await tester.enterText(find.widgetWithText(TextFormField, 'Amount'), '40');
    await tapVisible(tester, find.text('Save'));
    expect(sent.single.cashEnvelope, isNull);
    verifyNever(() => cash.board(any()));
  });

  testWidgets('income on a cash account has no envelope', (
    WidgetTester tester,
  ) async {
    when(() => api.create(any(), key: any(named: 'key')))
        .thenAnswer((Invocation i) async {
          final TransactionInput input =
              i.positionalArguments.first as TransactionInput;
          sent.add(input);
          return createResult(transaction(type: 'income', direction: 'inflow'));
        });
    await open(tester, type: 'income');
    expect(find.text('Envelope'), findsNothing);
    await tester.enterText(find.widgetWithText(TextFormField, 'Amount'), '40');
    await tapVisible(tester, find.text('Save'));
    expect(sent.single.cashEnvelope, isNull);
  });
}

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/payment_methods/data/payment_methods_api.dart';
import 'package:montra_mobile/features/quick_add/domain/quick_add_display.dart';
import 'package:montra_mobile/features/transactions/data/transactions_api.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_prefill.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';

/// "Open in the full form" (W4 §3 R2): the real add-transaction screen
/// starts from the template's valid parts, and saving it is an ordinary
/// `POST /transactions` with an `Idempotency-Key`.
void main() {
  late MockTransactionsApi api;
  late MockAccountsApi accounts;
  late MockLabelsApi labels;
  late MockPaymentMethodsApi methods;
  late List<(TransactionInput, String)> sent;

  setUpAll(registerFinanceFallbacks);

  setUp(() {
    api = MockTransactionsApi();
    accounts = MockAccountsApi();
    labels = MockLabelsApi();
    methods = MockPaymentMethodsApi();
    sent = <(TransactionInput, String)>[];
    stubLabels(labels, categories: <CategoryDto>[category()]);
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <AccountDto>[account()]);
    when(() => methods.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <PaymentMethodDto>[]);
    when(
      () => api.list(
        any(),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer((_) async => page(<TransactionDto>[]));
    when(() => api.create(any(), key: any(named: 'key')))
        .thenAnswer((Invocation i) async {
          final TransactionInput input =
              i.positionalArguments.first as TransactionInput;
          sent.add((input, i.namedArguments[#key] as String));
          return createResult(transaction(id: 'tx-new', amount: input.amount));
        });
  });

  List<Override> overrides() => <Override>[
    transactionsApiProvider.overrideWithValue(api),
    accountsApiProvider.overrideWithValue(accounts),
    labelsApiProvider.overrideWithValue(labels),
    paymentMethodsApiProvider.overrideWithValue(methods),
  ];

  testWidgets('the add form starts from the prefill and saves it as typed', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 6000);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      '/transactions',
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    unawaited(
      r.router.push<Object?>(
        AppRoutes.newTransactionOf('expense'),
        extra: const TransactionPrefill(
          accountId: 'acc-1',
          amount: '45.50',
          category: CategoryRef(
            id: 'cat-groceries',
            name: 'Groceries',
            systemKey: 'groceries',
          ),
          merchant: MerchantRef(id: 'mer-1', name: 'Chai Point'),
          tags: <TagRef>[TagRef(id: 'tag-1', name: 'Daily')],
          description: 'Morning chai',
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('HDFC Savings'), findsOneWidget);
    expect(find.text('45.50'), findsOneWidget);
    expect(find.text('Chai Point'), findsOneWidget);
    expect(find.text('Daily'), findsOneWidget);
    expect(find.text('Morning chai'), findsOneWidget);
    await tester.ensureVisible(find.text('Save'));
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    final (TransactionInput input, String key) = sent.single;
    expect(input.accountId, 'acc-1');
    expect(input.amount, '45.50');
    expect(input.categoryId, 'cat-groceries');
    expect(input.merchantId, 'mer-1');
    expect(input.tagIds, <String>['tag-1']);
    expect(input.description, 'Morning chai');
    expect(key.length, greaterThanOrEqualTo(8));
  });

  test('an archived account is left out of the prefill', () {
    final QuickAddTemplate t = QuickAddTemplate.fromJson(<String, Object?>{
      'id': 't',
      'name': 'Old',
      'type': 'expense',
      'state': 'needs_fixing',
      'problems': <Object?>[
        <String, Object?>{'field': 'account', 'code': 'account_inactive'},
      ],
      'needs_input': <Object?>[],
      'one_tap': false,
      'account': <String, Object?>{
        'id': 'acc-old',
        'name': 'Old bank',
        'currency': 'INR',
        'account_type': 'bank',
      },
      'tags': <Object?>[],
      'amount': <String, Object?>{
        'amount': '10.00',
        'amount_minor': 1000,
        'currency': 'INR',
      },
      'currency': 'INR',
      'pinned': false,
      'usage_count': 0,
      'version': 1,
      'created_at': '2026-11-01T00:00:00Z',
      'updated_at': '2026-11-01T00:00:00Z',
    });
    final TransactionPrefill p = quickAddTransactionPrefill(t);
    expect(p.accountId, isNull);
    expect(p.amount, '10.00');
    expect(quickAddTransferPrefill(t).fromAccountId, isNull);
  });
}

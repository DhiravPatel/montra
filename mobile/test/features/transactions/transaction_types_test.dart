import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/generated/app_localizations.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/group_money/data/group_money_api.dart';
import 'package:montra_mobile/features/groups/data/groups_api.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/payment_methods/data/payment_methods_api.dart';
import 'package:montra_mobile/features/transactions/data/transactions_api.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_display.dart';
import 'package:montra_mobile/features/transactions/presentation/transaction_filter_screen.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/group_money_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/social_fakes.dart';

/// Every transaction type the server sends (backend/internal/domain/ledger:
/// expense, income, transfer, refund, reimbursement, adjustment,
/// opening_balance, group_expense, settlement, lending_transfer and
/// kitty_transfer) has its own label in English and Hindi, an icon and a
/// filter; Lend & Borrow and Kitty transfers explain themselves on the
/// detail screen and open their feature.
void main() {
  final List<TransactionDtoType> known = TransactionDtoType.values
      .where((TransactionDtoType t) => t != TransactionDtoType.unrecognized)
      .toList();

  test('the client knows every ledger type', () {
    expect(known.map((TransactionDtoType t) => t.json).toSet(), <String>{
      'expense',
      'income',
      'transfer',
      'refund',
      'reimbursement',
      'adjustment',
      'opening_balance',
      'group_expense',
      'settlement',
      'lending_transfer',
      'kitty_transfer',
    });
  });

  for (final Locale locale in <Locale>[
    const Locale('en'),
    const Locale('hi'),
  ]) {
    test('every type has its own label ($locale)', () {
      final AppLocalizations l10n = lookupAppLocalizations(locale);
      final List<String> labels = <String>[
        for (final TransactionDtoType t in known) transactionTypeLabel(l10n, t),
      ];
      expect(labels.toSet(), hasLength(known.length));
      expect(labels, isNot(contains(l10n.txTypeOther)));
      expect(labels.where((String s) => s.trim().isEmpty), isEmpty);
    });
  }

  test('the new types read naturally in English and Hindi', () {
    final AppLocalizations en = lookupAppLocalizations(const Locale('en'));
    final AppLocalizations hi = lookupAppLocalizations(const Locale('hi'));
    expect(
      transactionTypeLabel(en, TransactionDtoType.lendingTransfer),
      'Lending transfer',
    );
    expect(
      transactionTypeLabel(en, TransactionDtoType.kittyTransfer),
      'Kitty transfer',
    );
    expect(
      transactionTypeLabel(hi, TransactionDtoType.lendingTransfer),
      'उधार ट्रांसफ़र',
    );
    expect(
      transactionTypeLabel(hi, TransactionDtoType.kittyTransfer),
      'किटी ट्रांसफ़र',
    );
  });

  test('every type has an icon and is offered as a filter', () {
    for (final TransactionDtoType t in known) {
      expect(
        transactionTypeIcon(t),
        isNot(Icons.receipt_outlined),
        reason: t.json,
      );
    }
    expect(filterTypes.toSet(), known.toSet());
  });

  test('lending and kitty transfers keep their direction and are '
      'metadata-only', () {
    for (final String type in <String>['lending_transfer', 'kitty_transfer']) {
      final TransactionDto out = transaction(type: type);
      final TransactionDto into = transaction(type: type, direction: 'inflow');
      expect(transactionTypeIcon(out.typeValue), isNotNull);
      expect(isFullyEditable(out), isFalse, reason: type);
      expect(isEditable(out), isTrue, reason: type);
      expect(isDeletable(out), isTrue, reason: type);
      expect(canRefund(out), isFalse, reason: type);
      expect(canDuplicate(out), isFalse, reason: type);
      expect(canConvertToTransfer(out), isFalse, reason: type);
      expect(flowOf(out).name, 'outflow');
      expect(flowOf(into).name, 'inflow');
    }
  });

  group('detail notes', () {
    late MockTransactionsApi api;

    setUpAll(registerFinanceFallbacks);

    setUp(() {
      api = MockTransactionsApi();
      final MockAccountsApi accounts = MockAccountsApi();
      final MockLabelsApi labels = MockLabelsApi();
      final MockPaymentMethodsApi methods = MockPaymentMethodsApi();
      stubLabels(labels, categories: <CategoryDto>[category()]);
      when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
          .thenAnswer((_) async => <AccountDto>[account()]);
      when(() => methods.list(includeArchived: any(named: 'includeArchived')))
          .thenAnswer((_) async => <PaymentMethodDto>[]);
      when(() => api.audit(any())).thenAnswer((_) async => <AuditEventDto>[]);
      when(() => api.attachments(any()))
          .thenAnswer((_) async => <AttachmentDto>[]);
      overrides = <Override>[
        transactionsApiProvider.overrideWithValue(api),
        accountsApiProvider.overrideWithValue(accounts),
        labelsApiProvider.overrideWithValue(labels),
        paymentMethodsApiProvider.overrideWithValue(methods),
        groupMoneyApiProvider.overrideWithValue(MockGroupMoneyApi()),
        groupsApiProvider.overrideWithValue(MockGroupsApi()),
      ];
    });

    Future<GoRouter> pump(WidgetTester tester, TransactionDto tx) async {
      when(() => api.get(tx.id)).thenAnswer((_) async => tx);
      final ({Widget app, GoRouter router}) r = routedApp(
        '/transactions/${tx.id}',
        overrides: overrides,
      );
      await tester.pumpWidget(r.app);
      await tester.pumpAndSettle();
      return r.router;
    }

    Future<void> open(WidgetTester tester, String title) async {
      final Finder tile = find.text(title);
      await tester.scrollUntilVisible(
        tile,
        200,
        scrollable: find.byType(Scrollable).first,
      );
      await tester.tap(tile);
      await tester.pumpAndSettle();
    }

    testWidgets('a lending transfer explains itself and opens Lend & Borrow', (
      WidgetTester tester,
    ) async {
      final GoRouter router = await pump(
        tester,
        transaction(type: 'lending_transfer', merchant: null),
      );
      expect(
        find.text('Kitty transfer — never income or spending'),
        findsNothing,
      );
      await open(tester, 'Lending transfer — never income or spending');
      expect(locationOf(router), '/lend-borrow');
    });

    testWidgets('a kitty transfer explains itself and opens the groups', (
      WidgetTester tester,
    ) async {
      final GoRouter router = await pump(
        tester,
        transaction(type: 'kitty_transfer', merchant: null),
      );
      expect(
        find.text('Lending transfer — never income or spending'),
        findsNothing,
      );
      await open(tester, 'Kitty transfer — never income or spending');
      expect(locationOf(router), '/groups');
    });

    testWidgets('an expense has neither note', (WidgetTester tester) async {
      await pump(tester, transaction());
      expect(find.textContaining('never income or spending'), findsNothing);
    });
  });
}

/// Overrides for the detail tests (set in `setUp`).
late List<Override> overrides;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/payment_methods/data/payment_methods_api.dart';
import 'package:montra_mobile/features/transactions/data/transactions_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/transfer_conversion_fakes.dart';

/// Possible transfers, the counterpart picker and undo on the transfer.
void main() {
  late MockTransactionsApi api;
  late MockAccountsApi accounts;
  late MockLabelsApi labels;
  late MockPaymentMethodsApi methods;

  setUpAll(() {
    registerFinanceFallbacks();
    registerFallbackValue(
      const ConvertTransferInput(
        fromTransactionId: 'a',
        fromVersion: 1,
        toTransactionId: 'b',
        toVersion: 1,
      ),
    );
  });

  setUp(() {
    api = MockTransactionsApi();
    accounts = MockAccountsApi();
    labels = MockLabelsApi();
    methods = MockPaymentMethodsApi();
    stubLabels(labels, categories: <CategoryDto>[category()]);
    when(() => methods.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <PaymentMethodDto>[paymentMethod()]);
    when(() => accounts.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer(
          (_) async => <AccountDto>[
            account(),
            account(id: 'acc-2', name: 'ICICI Savings', type: 'savings'),
          ],
        );
    when(
      () => api.convertToTransfer(any(), key: any(named: 'key')),
    ).thenAnswer((_) async => TransferConversionDto.fromJson(conversionJson()));
    when(() => api.getTransfer('tr-1'))
        .thenAnswer((_) async => TransferDto.fromJson(convertedTransferJson()));
  });

  List<Override> overrides() => <Override>[
    transactionsApiProvider.overrideWithValue(api),
    accountsApiProvider.overrideWithValue(accounts),
    labelsApiProvider.overrideWithValue(labels),
    paymentMethodsApiProvider.overrideWithValue(methods),
  ];

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
  }) async {
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
      locale: locale,
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  testWidgets('suggestions explain the match and convert only after an '
      'explicit confirmation', (WidgetTester tester) async {
    when(() => api.transferSuggestions()).thenAnswer(
      (_) async => CursorPage<TransferPairSuggestion>(<TransferPairSuggestion>[
        suggestion(),
      ], null),
    );
    final SemanticsHandle semantics = tester.ensureSemantics();
    await pump(tester, '/transactions/transfer-suggestions');

    expect(find.text('Possible transfers'), findsOneWidget);
    expect(find.text('HDFC Bank'), findsOneWidget);
    expect(find.text('ICICI Savings'), findsOneWidget);
    expect(find.text('Match 88%'), findsOneWidget);
    expect(find.text('One day apart'), findsOneWidget);
    expect(find.text('The description reads like a transfer'), findsOneWidget);
    expect(find.bySemanticsLabel(RegExp('Why these match')), findsOneWidget);
    await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
    await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));

    // Cancelling the confirmation sends nothing.
    await tester.tap(find.text('Convert to transfer'));
    await tester.pumpAndSettle();
    expect(find.text('Convert to a transfer?'), findsOneWidget);
    expect(find.textContaining('no money moves'), findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    verifyNever(() => api.convertToTransfer(any(), key: any(named: 'key')));

    await tester.tap(find.text('Convert to transfer'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Convert'));
    await tester.pumpAndSettle();
    final List<Object?> captured = verify(
      () => api.convertToTransfer(captureAny(), key: captureAny(named: 'key')),
    ).captured;
    final ConvertTransferInput sent = captured.first! as ConvertTransferInput;
    expect(sent.fromTransactionId, 'tx-out');
    expect(sent.fromVersion, 3);
    expect(sent.toTransactionId, 'tx-in');
    expect(sent.toVersion, 2);
    expect(sent.origin, ConvertTransferInputOrigin.suggestion);
    expect(
      captured[1],
      isA<String>().having(
        (String k) => k.length,
        'length',
        greaterThanOrEqualTo(8),
      ),
    );
    expect(find.text('Converted to a transfer.'), findsOneWidget);
    semantics.dispose();
  });

  testWidgets('dismissing asks first and removes the pair', (
    WidgetTester tester,
  ) async {
    when(() => api.transferSuggestions()).thenAnswer(
      (_) async => CursorPage<TransferPairSuggestion>(<TransferPairSuggestion>[
        suggestion(),
      ], null),
    );
    when(
      () => api.dismissTransferPair(
        fromTransactionId: 'tx-out',
        toTransactionId: 'tx-in',
      ),
    ).thenAnswer(
      (_) async => TransferPairDismissalDto.fromJson(<String, Object?>{
        'from_transaction_id': 'tx-out',
        'to_transaction_id': 'tx-in',
        'dismissed_at': '2026-11-17T06:00:00Z',
      }),
    );
    await pump(tester, '/transactions/transfer-suggestions');
    await tester.tap(find.text('Not a transfer'));
    await tester.pumpAndSettle();
    expect(find.text('Not a transfer?'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Not a transfer'));
    await tester.pumpAndSettle();
    verify(
      () => api.dismissTransferPair(
        fromTransactionId: 'tx-out',
        toTransactionId: 'tx-in',
      ),
    ).called(1);
    expect(find.text('No possible transfers'), findsOneWidget);
  });

  testWidgets('the screen is translated to Hindi', (WidgetTester tester) async {
    when(() => api.transferSuggestions()).thenAnswer(
      (_) async => CursorPage<TransferPairSuggestion>(<TransferPairSuggestion>[
        suggestion(),
      ], null),
    );
    await pump(
      tester,
      '/transactions/transfer-suggestions',
      locale: const Locale('hi'),
    );
    expect(find.text('संभावित ट्रांसफ़र'), findsOneWidget);
    expect(find.text('एक दिन का अंतर'), findsOneWidget);
    expect(find.text('ट्रांसफ़र में बदलें'), findsOneWidget);
  });

  testWidgets('the picker explains why a transaction cannot be converted', (
    WidgetTester tester,
  ) async {
    when(() => api.transferCounterparts('tx-out')).thenThrow(
      serverError(
        ErrorObjectCode.domainRuleViolation,
        details: <Detail>[
          const Detail(
            code: 'transfer_pair_ineligible',
            message: 'These transactions cannot become a transfer.',
            params: <String, String>{'reason': 'has_linked_refunds'},
          ),
        ],
      ),
    );
    await pump(tester, '/transactions/tx-out/convert-transfer');
    expect(find.text("This can't become a transfer"), findsOneWidget);
    expect(
      find.text('This transaction has refunds or reimbursements linked to it.'),
      findsOneWidget,
    );
    verifyNever(() => api.convertToTransfer(any(), key: any(named: 'key')));
  });

  testWidgets('the picker converts the chosen counterpart by hand and opens '
      'the transfer', (WidgetTester tester) async {
    when(() => api.transferCounterparts('tx-out'))
        .thenAnswer((_) async => <TransferPairSuggestion>[suggestion()]);
    final GoRouter router = await pump(
      tester,
      '/transactions/tx-out/convert-transfer',
    );
    expect(find.textContaining('at most 7 days apart'), findsOneWidget);
    expect(find.text('Not a transfer'), findsNothing);
    await tester.tap(find.widgetWithText(FilledButton, 'Convert to transfer'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Convert'));
    await tester.pumpAndSettle();
    final ConvertTransferInput sent =
        verify(
              () => api.convertToTransfer(captureAny(), key: any(named: 'key')),
            ).captured.single
            as ConvertTransferInput;
    expect(sent.origin, ConvertTransferInputOrigin.manual);
    expect(locationOf(router), '/transactions/transfers/tr-1');
    expect(find.textContaining('Converted from an expense'), findsOneWidget);
  });

  testWidgets('undo on a converted transfer is confirmed first', (
    WidgetTester tester,
  ) async {
    when(() => api.undoConversion('tr-1')).thenAnswer(
      (_) async => TransferConversionDto.fromJson(
        conversionJson(status: 'undone', transfer: 'unconverted'),
      ),
    );
    await pump(tester, '/transactions/transfers/tr-1');
    expect(find.textContaining('Converted from an expense'), findsOneWidget);
    await tester.scrollUntilVisible(find.text('Undo conversion'), 200);
    await tester.tap(find.text('Undo conversion'));
    await tester.pumpAndSettle();
    expect(find.text('Undo the conversion?'), findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    verifyNever(() => api.undoConversion(any()));

    // After the undo the transfer reads as unconverted.
    when(() => api.getTransfer('tr-1')).thenAnswer(
      (_) async =>
          TransferDto.fromJson(convertedTransferJson(status: 'unconverted')),
    );
    await tester.tap(find.text('Undo conversion'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Undo conversion'));
    await tester.pumpAndSettle();
    verify(() => api.undoConversion('tr-1')).called(1);
    expect(find.text('Conversion undone.'), findsOneWidget);
    await tester.drag(find.byType(ListView), const Offset(0, 1000));
    await tester.pumpAndSettle();
    expect(find.textContaining('This conversion was undone'), findsOneWidget);
    expect(find.text('Undone'), findsOneWidget);
    expect(find.text('Undo conversion'), findsNothing);
    expect(find.text('Delete transfer'), findsNothing);
  });

  testWidgets('the transactions list opens possible transfers', (
    WidgetTester tester,
  ) async {
    when(
      () => api.list(
        any(),
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer((_) async => page(<TransactionDto>[]));
    when(() => api.transferSuggestions()).thenAnswer(
      (_) async => const CursorPage<TransferPairSuggestion>(
        <TransferPairSuggestion>[],
        null,
      ),
    );
    final GoRouter router = await pump(tester, '/transactions');
    await tester.tap(
      find.byTooltip('Possible transfers between your accounts'),
    );
    await tester.pumpAndSettle();
    expect(locationOf(router), '/transactions/transfer-suggestions');
    expect(find.text('No possible transfers'), findsOneWidget);
  });

  testWidgets('an expense offers "Convert to transfer"; the history names '
      'conversions', (WidgetTester tester) async {
    final TransactionDto tx = transaction(id: 'tx-out');
    when(() => api.get('tx-out')).thenAnswer((_) async => tx);
    when(() => api.attachments('tx-out'))
        .thenAnswer((_) async => <AttachmentDto>[]);
    when(() => api.audit('tx-out')).thenAnswer(
      (_) async => <AuditEventDto>[
        AuditEventDto.fromJson(<String, Object?>{
          'id': 1,
          'action': 'conversion_undone',
          'actor_kind': 'user',
          'version': 3,
          'changes': <String, Object?>{},
          'created_at': '2026-11-04T07:00:00Z',
        }),
      ],
    );
    when(() => api.transferCounterparts('tx-out'))
        .thenAnswer((_) async => <TransferPairSuggestion>[suggestion()]);
    final GoRouter router = await pump(tester, '/transactions/tx-out');
    await tester.scrollUntilVisible(
      find.textContaining('Conversion undone'),
      200,
    );
    expect(find.textContaining('Conversion undone'), findsOneWidget);
    await tester.tap(find.byTooltip('More options'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Convert to transfer'));
    await tester.pumpAndSettle();
    expect(locationOf(router), '/transactions/tx-out/convert-transfer');
    expect(find.text('ICICI Savings'), findsOneWidget);
  });

  testWidgets('a transfer leg does not offer conversion', (
    WidgetTester tester,
  ) async {
    final TransactionDto leg = transaction(
      id: 'leg',
      type: 'transfer',
      transferId: 'tr-1',
      categoryId: null,
    );
    when(() => api.get('leg')).thenAnswer((_) async => leg);
    when(() => api.attachments('leg'))
        .thenAnswer((_) async => <AttachmentDto>[]);
    when(() => api.audit('leg')).thenAnswer((_) async => <AuditEventDto>[]);
    await pump(tester, '/transactions/leg');
    await tester.tap(find.byTooltip('More options'));
    await tester.pumpAndSettle();
    expect(find.text('Convert to transfer'), findsNothing);
  });
}

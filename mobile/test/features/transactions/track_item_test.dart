import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/payment_methods/data/payment_methods_api.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';
import 'package:montra_mobile/features/transactions/data/transactions_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/things_i_own_fakes.dart';

/// An expense's page: the gentle "Track warranty?" prompt (with its reason
/// and "Don't ask again") and the "Track this item" action.
void main() {
  late MockTransactionsApi api;
  late MockLabelsApi labels;
  late MockPaymentMethodsApi methods;
  late MockThingsIOwnApi owned;

  setUpAll(() {
    registerFinanceFallbacks();
    registerThingsIOwnFallbacks();
  });

  setUp(() {
    api = MockTransactionsApi();
    labels = MockLabelsApi();
    methods = MockPaymentMethodsApi();
    owned = MockThingsIOwnApi();
    stubLabels(labels, categories: <CategoryDto>[category()]);
    when(() => methods.list(includeArchived: any(named: 'includeArchived')))
        .thenAnswer((_) async => <PaymentMethodDto>[]);
    when(() => api.audit(any())).thenAnswer((_) async => <AuditEventDto>[]);
    when(() => api.attachments(any()))
        .thenAnswer((_) async => <AttachmentDto>[]);
    when(() => owned.trackPrompt('tx-1'))
        .thenAnswer((_) async => trackPrompt());
    when(
      () => owned.prefill(
        transactionId: any(named: 'transactionId'),
        receiptId: any(named: 'receiptId'),
        wishlistItemId: any(named: 'wishlistItemId'),
      ),
    ).thenAnswer((_) async => prefillFromTransaction());
    when(() => owned.rooms()).thenAnswer((_) async => <String>[]);
  });

  Future<GoRouter> pump(WidgetTester tester, TransactionDto tx) async {
    tester.view.physicalSize = const Size(1200, 4800);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    when(() => api.get(tx.id)).thenAnswer((_) async => tx);
    final ({Widget app, GoRouter router}) r = routedApp(
      '/transactions/${tx.id}',
      overrides: [
        transactionsApiProvider.overrideWithValue(api),
        labelsApiProvider.overrideWithValue(labels),
        paymentMethodsApiProvider.overrideWithValue(methods),
        thingsIOwnApiProvider.overrideWithValue(owned),
      ],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  testWidgets('an eligible expense shows the prompt with its reason', (
    WidgetTester tester,
  ) async {
    final GoRouter router = await pump(tester, transaction());
    expect(find.text('Track warranty?'), findsOneWidget);
    expect(find.textContaining('Why am I seeing this'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Track this item'));
    await tester.pumpAndSettle();
    expect(locationOf(router), '/things-i-own/new?transaction_id=tx-1');
    expect(find.text('From your expense'), findsOneWidget);
  });

  testWidgets('"Don\'t ask again" hides it for good', (
    WidgetTester tester,
  ) async {
    int calls = 0;
    when(() => owned.trackPrompt('tx-1')).thenAnswer(
      (_) async => calls++ == 0
          ? trackPrompt()
          : trackPrompt(show: false, reason: 'dismissed'),
    );
    when(() => owned.dismissTrackPrompt('tx-1')).thenAnswer((_) async {});
    await pump(tester, transaction());
    await tester.tap(find.text("Don't ask again"));
    await tester.pumpAndSettle();
    verify(() => owned.dismissTrackPrompt('tx-1')).called(1);
    expect(find.text('Track warranty?'), findsNothing);
  });

  testWidgets('every expense has "Track this item" in its menu', (
    WidgetTester tester,
  ) async {
    when(() => owned.trackPrompt('tx-1')).thenAnswer(
      (_) async => trackPrompt(show: false, reason: 'below_threshold'),
    );
    final GoRouter router = await pump(tester, transaction());
    expect(find.text('Track warranty?'), findsNothing);
    await tester.tap(find.byTooltip('More options'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Track this item'));
    await tester.pumpAndSettle();
    expect(locationOf(router), '/things-i-own/new?transaction_id=tx-1');
  });

  testWidgets('income never offers tracking', (WidgetTester tester) async {
    await pump(
      tester,
      transaction(type: 'income', direction: 'inflow', merchant: null),
    );
    expect(find.text('Track warranty?'), findsNothing);
    await tester.tap(find.byTooltip('More options'));
    await tester.pumpAndSettle();
    expect(find.text('Track this item'), findsNothing);
    verifyNever(() => owned.trackPrompt(any()));
  });
}

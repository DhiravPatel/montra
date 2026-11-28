import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';

import '../../helpers/cash_drawer_fakes.dart';

/// Envelope flows of the drawer: moving money, moving a transaction into
/// an envelope that does not hold enough, and edits or archives that meet
/// a change made elsewhere.
void main() {
  late MockCashDrawerApi api;
  late MockCashAccountsApi accounts;
  late MockCashLabelsApi labels;

  setUpAll(registerCashDrawerFallbacks);

  setUp(() {
    api = MockCashDrawerApi();
    accounts = MockCashAccountsApi();
    labels = MockCashLabelsApi();
    when(() => api.drawer('cash-1')).thenAnswer((_) async => cashDrawer());
    when(() => api.board('cash-1')).thenAnswer((_) async => cashBoard());
    when(
      () => api.envelopeTransactions('cash-1', limit: any(named: 'limit')),
    ).thenAnswer((_) async => <CashEnvelopeTransactionDto>[cashEnvelopeTx()]);
    when(
      () => api.counts(
        'cash-1',
        cursor: any(named: 'cursor'),
        limit: any(named: 'limit'),
      ),
    ).thenAnswer(
      (_) async => const CursorPage<CashCountDto>(<CashCountDto>[], null),
    );
    when(
      () => api.leak(
        accountId: any(named: 'accountId'),
        months: any(named: 'months'),
      ),
    ).thenAnswer((_) async => cashLeak());
    when(
      () =>
          labels.listCategories(includeArchived: any(named: 'includeArchived')),
    ).thenAnswer((_) async => <CategoryDto>[]);
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, (_) async => null);
  });

  List<Override> overrides() => <Override>[
    cashDrawerApiProvider.overrideWithValue(api),
    accountsApiProvider.overrideWithValue(accounts),
    labelsApiProvider.overrideWithValue(labels),
  ];

  Future<void> pump(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = cashDrawerApp(
      '/accounts/cash-1/cash',
      overrides: overrides(),
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
  }

  Future<void> scrollTo(WidgetTester tester, Finder finder) async {
    await tester.scrollUntilVisible(
      finder,
      300,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
  }

  Future<void> tapInSheet(WidgetTester tester, Finder finder) async {
    FocusManager.instance.primaryFocus?.unfocus();
    await tester.pumpAndSettle();
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  group('moving money', () {
    testWidgets('moves an amount from Unassigned to an envelope', (
      WidgetTester tester,
    ) async {
      when(() => api.move('cash-1', any(), key: any(named: 'key')))
          .thenAnswer((_) async => cashBoard());
      await pump(tester);
      await scrollTo(tester, find.text('Move money'));
      await tester.tap(find.text('Move money'));
      await tester.pumpAndSettle();
      expect(find.text('Move money between envelopes'), findsOneWidget);
      await tester.enterText(find.widgetWithText(TextField, 'Amount'), '50');
      await tapInSheet(tester, find.text('Move'));
      final List<Object?> captured = verify(
        () => api.move('cash-1', captureAny(), key: captureAny(named: 'key')),
      ).captured;
      expect((captured.first! as CashMoveInput).toJson(), <String, Object?>{
        'amount': '50.00',
        'to_envelope_id': 'env-rent',
      });
      expect((captured.last! as String).length, greaterThanOrEqualTo(8));
      expect(find.text('Money moved.'), findsOneWidget);
    });

    testWidgets('refuses the same envelope on both sides and a bad amount', (
      WidgetTester tester,
    ) async {
      await pump(tester);
      await scrollTo(tester, find.text('Move money'));
      await tester.tap(find.text('Move money'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Unassigned').last);
      await tester.pumpAndSettle();
      // The From picker: choose Rent, the same as To.
      await tester.tap(find.text('Rent').last);
      await tester.pumpAndSettle();
      await tapInSheet(tester, find.text('Move'));
      expect(find.text('Choose two different envelopes.'), findsOneWidget);
      verifyNever(() => api.move(any(), any(), key: any(named: 'key')));
    });

    testWidgets('a failed move keeps the sheet open and explains why', (
      WidgetTester tester,
    ) async {
      when(() => api.move('cash-1', any(), key: any(named: 'key'))).thenThrow(
        cashError(
          ErrorObjectCode.domainRuleViolation,
          detail: 'envelope_insufficient',
          params: <String, String>{'available': '400.00'},
        ),
      );
      await pump(tester);
      await scrollTo(tester, find.text('Move money'));
      await tester.tap(find.text('Move money'));
      await tester.pumpAndSettle();
      await tester.enterText(find.widgetWithText(TextField, 'Amount'), '900');
      await tapInSheet(tester, find.text('Move'));
      expect(find.text('Move money between envelopes'), findsOneWidget);
      expect(find.textContaining('₹400.00'), findsWidgets);
    });
  });

  group('moving a transaction into an envelope that does not hold enough', () {
    void refuseUncovered(List<CashEnvelopeAssignInput> sent) {
      when(() => api.assignEnvelope('tx-1', any()))
          .thenAnswer((Invocation i) async {
            final CashEnvelopeAssignInput input =
                i.positionalArguments[1] as CashEnvelopeAssignInput;
            sent.add(input);
            if (input.cover == null && input.allowNegative != true) {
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
            return cashSpend(balance: '0.00');
          });
    }

    Future<void> moveIntoGroceries(WidgetTester tester) async {
      await pump(tester);
      await scrollTo(tester, find.text('Chai and snacks'));
      await tester.tap(find.text('Chai and snacks'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Groceries').last);
      await tester.pumpAndSettle();
    }

    testWidgets('warns, then takes the rest from another envelope', (
      WidgetTester tester,
    ) async {
      final List<CashEnvelopeAssignInput> sent = <CashEnvelopeAssignInput>[];
      refuseUncovered(sent);
      await moveIntoGroceries(tester);
      expect(find.text('This envelope would go below zero'), findsOneWidget);
      expect(
        find.text(
          'Moving this expense into Groceries would take it below zero. '
          'It holds ₹100.00; ₹20.00 is missing.',
        ),
        findsOneWidget,
      );
      await tester.tap(find.text('Take the missing amount from'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Rent').last);
      await tester.pumpAndSettle();
      await tapInSheet(tester, find.text('Take it and save'));
      expect(sent, hasLength(2));
      expect(sent.last.toJson(), <String, Object?>{
        'cover': <String, Object?>{
          'envelope_id': 'env-rent',
          'mode': 'envelope',
        },
        'envelope': <String, Object?>{
          'envelope_id': 'env-food',
          'mode': 'envelope',
        },
      });
      expect(find.text('Envelope changed.'), findsOneWidget);
    });

    testWidgets('can let the envelope go below zero', (
      WidgetTester tester,
    ) async {
      final List<CashEnvelopeAssignInput> sent = <CashEnvelopeAssignInput>[];
      refuseUncovered(sent);
      await moveIntoGroceries(tester);
      await tapInSheet(tester, find.text('Save anyway (below zero)'));
      expect(sent, hasLength(2));
      expect(sent.last.allowNegative, isTrue);
      expect(sent.last.cover, isNull);
      expect(find.text('Envelope changed.'), findsOneWidget);
    });

    testWidgets('cancel leaves the transaction where it was', (
      WidgetTester tester,
    ) async {
      final List<CashEnvelopeAssignInput> sent = <CashEnvelopeAssignInput>[];
      refuseUncovered(sent);
      await moveIntoGroceries(tester);
      await tapInSheet(tester, find.text('Cancel'));
      expect(sent, hasLength(1));
      expect(find.text('Envelope changed.'), findsNothing);
      expect(find.text('This envelope would go below zero'), findsNothing);
    });
  });

  group('changes made elsewhere', () {
    Future<void> openEdit(WidgetTester tester) async {
      await pump(tester);
      await scrollTo(tester, find.byTooltip('More for Rent'));
      await tester.tap(find.byTooltip('More for Rent'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Edit Rent'));
      await tester.pumpAndSettle();
      expect(find.text('Edit envelope'), findsOneWidget);
    }

    testWidgets('an edit that meets a newer version loads it into the form, '
        'says so and saves with the fresh version', (
      WidgetTester tester,
    ) async {
      int calls = 0;
      when(() => api.updateEnvelope('env-rent', any())).thenAnswer((_) async {
        calls++;
        if (calls == 1) {
          throw cashError(ErrorObjectCode.versionConflict, status: 409);
        }
        return cashEnvelope(name: 'House rent');
      });
      await openEdit(tester);
      when(() => api.board('cash-1')).thenAnswer(
        (_) async => cashBoard(
          envelopes: <Map<String, Object?>>[
            cashEnvelopeJson(name: 'House rent', target: '6000.00', version: 5),
          ],
        ),
      );
      await tester.enterText(find.widgetWithText(TextField, 'Name'), 'Flat');
      await tapInSheet(tester, find.text('Save envelope'));
      expect(
        find.text(
          'This envelope changed elsewhere. We’ve loaded its latest details: '
          'check them and save again.',
        ),
        findsOneWidget,
      );
      expect(find.widgetWithText(TextField, 'House rent'), findsOneWidget);
      expect(find.widgetWithText(TextField, '6000.00'), findsOneWidget);

      await tapInSheet(tester, find.text('Save envelope'));
      final List<Object?> patches = verify(
        () => api.updateEnvelope('env-rent', captureAny()),
      ).captured;
      expect((patches.first! as CashEnvelopePatch).version, 2);
      expect((patches.last! as CashEnvelopePatch).version, 5);
      expect((patches.last! as CashEnvelopePatch).name, 'House rent');
      expect(find.text('Envelope saved.'), findsOneWidget);
    });

    testWidgets('an envelope archived elsewhere cannot be saved', (
      WidgetTester tester,
    ) async {
      when(() => api.updateEnvelope('env-rent', any())).thenThrow(
        cashError(
          ErrorObjectCode.domainRuleViolation,
          detail: 'envelope_archived',
        ),
      );
      await openEdit(tester);
      when(() => api.board('cash-1')).thenAnswer(
        (_) async => cashBoard(
          envelopes: <Map<String, Object?>>[
            cashEnvelopeJson(id: 'env-food', name: 'Groceries'),
          ],
        ),
      );
      await tapInSheet(tester, find.text('Save envelope'));
      expect(
        find.text(
          'This envelope was archived or removed elsewhere, so it can’t be '
          'edited.',
        ),
        findsOneWidget,
      );
      await tapInSheet(tester, find.text('Save envelope'));
      verify(() => api.updateEnvelope('env-rent', any())).called(1);
    });

    testWidgets('an archive that meets a newer version reloads the drawer and '
        'explains', (WidgetTester tester) async {
      when(
        () => api.archiveEnvelope('env-rent', version: any(named: 'version')),
      ).thenThrow(cashError(ErrorObjectCode.versionConflict, status: 409));
      await pump(tester);
      clearInteractions(api);
      await scrollTo(tester, find.byTooltip('More for Rent'));
      await tester.tap(find.byTooltip('More for Rent'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Archive Rent'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Archive'));
      await tester.pumpAndSettle();
      expect(
        find.text(
          'This envelope changed elsewhere. We’ve reloaded the drawer: check '
          'it and archive again.',
        ),
        findsOneWidget,
      );
      verify(() => api.board('cash-1')).called(greaterThanOrEqualTo(1));
    });
  });
}

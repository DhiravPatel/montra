import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/insights/domain/insight_messages.dart';
import 'package:montra_mobile/features/insights/presentation/insight_widgets.dart';
import 'package:montra_mobile/features/price_book/data/price_book_api.dart';
import 'package:montra_mobile/features/price_book/presentation/receipt_price_suggestions.dart';
import 'package:montra_mobile/features/search/data/search_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/insights_feature_fakes.dart';
import '../../helpers/price_book_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/search_fakes.dart';
import '../../helpers/test_app.dart';

/// Where My Price Book meets other features: the search section, the
/// `price_above_usual` insight, the receipt card and "Add to Price Book".
void main() {
  setUpAll(() async {
    registerFinanceFallbacks();
    registerPriceBookFallbacks();
    await initializeDateFormatting('en');
    await initializeDateFormatting('hi');
  });

  test('price_above_usual reads in English and Hindi with a link', () {
    final Map<String, Object?> params = <String, Object?>{
      'tracked_product_id': 'prod-1',
      'product_name': 'Amul Taaza milk',
      'unit': 'L',
      'per_unit': moneyJson('60.00'),
      'usual': moneyJson('54.00'),
      'percent': '11.11',
      'percent_bp': 1111,
      'threshold_pct': 10,
      'basis_count': 5,
      'local_date': '2026-11-10',
      'store': 'Fresh Mart',
    };
    final InsightDto i = insight(
      messageCode: 'price_above_usual',
      params: params,
    );
    final AppLocalizations en = lookupAppLocalizations(const Locale('en'));
    final InsightText t = insightText(en, i, locale: 'en');
    expect(t.title, 'You paid more than usual for Amul Taaza milk');
    expect(t.body, contains('You usually pay ₹54.00/L for Amul Taaza milk.'));
    expect(t.body, contains('₹60.00/L (+11.11 %)'));
    expect(t.body, contains('last 5 purchases'));
    final InsightText h = insightText(
      lookupAppLocalizations(const Locale('hi')),
      i,
      locale: 'hi',
    );
    expect(h.title, contains('Amul Taaza milk'));
    expect(h.body, isNot(contains('You usually')));
    expect(
      insightRuleText(en, 'per_unit_above_median_of_last_5_by_threshold'),
      en.insightRulePriceAboveUsual,
    );
    expect(
      insightSubtypeLabel(en, 'price_above_usual'),
      'Paid more than usual',
    );
    expect(
      insightRecordLink(en, InsightParams(params))?.route,
      '/price-book/products/prod-1',
    );
  });

  testWidgets('search lists tracked products and opens them', (
    WidgetTester tester,
  ) async {
    final MockSearchApi search = MockSearchApi();
    final MockPriceBookApi api = MockPriceBookApi();
    when(search.recent).thenAnswer((_) async => <RecentDto>[]);
    when(() => api.get('prod-1')).thenAnswer((_) async => detail());
    when(
      () => search.search(
        any(),
        scope: any(named: 'scope'),
        sort: any(named: 'sort'),
        limit: any(named: 'limit'),
        save: any(named: 'save'),
      ),
    ).thenAnswer(
      (_) async => searchResults(
        query: 'milk',
        trackedProducts: <Map<String, Object?>>[
          <String, Object?>{
            'id': 'prod-1',
            'name': 'Amul Taaza milk',
            'group': 'Milk',
            'unit': 'L',
            'archived': false,
          },
        ],
      ),
    );
    final ({Widget app, GoRouter router}) r = routedApp(
      '/search',
      overrides: <Override>[
        searchApiProvider.overrideWithValue(search),
        priceBookApiProvider.overrideWithValue(api),
      ],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'milk');
    await tester.testTextInput.receiveAction(TextInputAction.search);
    await tester.pumpAndSettle();
    expect(find.text('Tracked products'), findsWidgets);
    expect(find.text('Milk · per L'), findsOneWidget);
    await tester.tap(find.text('Amul Taaza milk'));
    await tester.pumpAndSettle();
    expect(r.router.state.uri.path, '/price-book/products/prod-1');
  });

  group('receipt card', () {
    late MockPriceBookApi api;

    setUp(() => api = MockPriceBookApi());

    Future<void> pump(WidgetTester tester) async {
      await tester.pumpWidget(
        testApp(
          const Scaffold(
            body: ReceiptPriceSuggestionsCard(receiptId: 'rcpt-1'),
          ),
          overrides: <Override>[
            priceBookApiProvider.overrideWithValue(api),
            ...signedInOverrides(),
          ],
        ),
      );
      await tester.pumpAndSettle();
    }

    testWidgets('says how many tracked products were found', (
      WidgetTester tester,
    ) async {
      when(() => api.receiptSuggestions('rcpt-1'))
          .thenAnswer((_) async => receiptSuggestions());
      await pump(tester);
      expect(
        find.text('1 tracked product found on this receipt. Add prices?'),
        findsOneWidget,
      );
      expect(find.text('Review prices'), findsOneWidget);
    });

    testWidgets('an unreviewed receipt shows nothing', (
      WidgetTester tester,
    ) async {
      when(() => api.receiptSuggestions('rcpt-1')).thenThrow(
        serverError(
          ErrorObjectCode.domainRuleViolation,
          details: const <Detail>[
            Detail(code: 'receipt_not_reviewed', message: 'm'),
          ],
        ),
      );
      await pump(tester);
      expect(find.byType(Card), findsNothing);
      expect(find.text('My Price Book'), findsNothing);
    });

    testWidgets('fuel for a vehicle asks for a fill-up, not a price', (
      WidgetTester tester,
    ) async {
      when(() => api.receiptSuggestions('rcpt-1')).thenAnswer(
        (_) async => PriceReceiptSuggestions.fromJson(<String, Object?>{
          'receipt_id': 'rcpt-1',
          'receipt_date': '2026-11-15',
          'currency': 'INR',
          'found_count': 0,
          'added_count': 0,
          'lines': <Object?>[
            <String, Object?>{
              'line_item_id': 'li-3',
              'position': 1,
              'description': 'PETROL',
              'paid': moneyJson('1000.00'),
              'quantity': '10',
              'matches': <Object?>[
                <String, Object?>{
                  'product_id': 'prod-fuel',
                  'name': 'Petrol',
                  'unit': 'L',
                  'match_type': 'contains',
                  'pattern': 'PETROL',
                  'pack': packJson('1', 'L'),
                  'quantity': '10',
                  'already_added': false,
                  'archived': false,
                  'fill_up_required': true,
                },
              ],
            },
          ],
        }),
      );
      await pump(tester);
      expect(
        find.text('1 fuel line for a vehicle needs a fill-up.'),
        findsOneWidget,
      );
      expect(find.textContaining('tracked product found'), findsNothing);
      expect(find.text('Open'), findsOneWidget);
    });

    testWidgets('only unmatched lines offer tracking', (
      WidgetTester tester,
    ) async {
      when(() => api.receiptSuggestions('rcpt-1'))
          .thenAnswer((_) async => receiptSuggestions(found: 0));
      await pump(tester);
      expect(find.text('2 lines could be tracked.'), findsNothing);
      expect(find.text('1 line could be tracked.'), findsOneWidget);
      expect(find.text('Open'), findsOneWidget);
    });
  });

  testWidgets('"Add to Price Book" sends the transaction and shows the hint', (
    WidgetTester tester,
  ) async {
    final MockPriceBookApi api = MockPriceBookApi();
    when(
      () => api.list(
        q: any(named: 'q'),
        group: any(named: 'group'),
        status: any(named: 'status'),
        fuel: any(named: 'fuel'),
      ),
    ).thenAnswer((_) async => <TrackedProduct>[product()]);
    when(() => api.addPoint('prod-1', any(), key: any(named: 'key')))
        .thenAnswer((_) async => pointResult());
    tester.view.physicalSize = const Size(1200, 6000);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      '/price-book/add?transaction_id=tx-1',
      overrides: <Override>[priceBookApiProvider.overrideWithValue(api)],
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Choose a product').first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Amul Taaza milk').last);
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Add to Price Book'));
    await tester.pumpAndSettle();
    final PricePointInput sent =
        verify(
              () =>
                  api.addPoint('prod-1', captureAny(), key: any(named: 'key')),
            ).captured.single
            as PricePointInput;
    expect(sent.transactionId, 'tx-1');
    expect(sent.paid, isNull);
    expect(sent.packSize, '500');
    expect(sent.packUnit, PricePointInputPackUnit.ml);
    expect(
      find.text('You usually pay ₹54.00/L. This is ₹54.67/L (+11.11 %).'),
      findsOneWidget,
    );
  });
}

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/price_book/data/price_book_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/price_book_fakes.dart';
import '../../helpers/router_app.dart';

/// My Price Book screens: the grouped list (rounding and the 12-month
/// chip), the product page (formula, rounding, hint with its basis, price
/// checks, shrinkflation, cheapest store), the add-price sheet showing the
/// hint, My inflation (the full table), vehicle fuel (full-to-full
/// segments), settings and receipt suggestions, with their empty, error,
/// permission and not-found states, in English and Hindi at 200 %.
void main() {
  late MockPriceBookApi api;
  late MockLabelsApi labels;

  setUpAll(() {
    registerFinanceFallbacks();
    registerPriceBookFallbacks();
  });

  setUp(() {
    api = MockPriceBookApi();
    labels = MockLabelsApi();
    stubLabels(labels);
    when(
      () => api.list(
        q: any(named: 'q'),
        group: any(named: 'group'),
        status: any(named: 'status'),
        fuel: any(named: 'fuel'),
      ),
    ).thenAnswer(
      (_) async => <TrackedProduct>[
        product(),
        product(id: 'prod-2', name: 'Haircut', group: null),
      ],
    );
    when(() => api.get('prod-1')).thenAnswer((_) async => detail());
    when(() => api.inflation()).thenAnswer((_) async => myInflation());
    when(() => api.snapshots()).thenAnswer((_) async => <InflationSnapshot>[]);
    when(() => api.vehicleFuel('veh-1')).thenAnswer((_) async => vehicleFuel());
    when(() => api.settings()).thenAnswer((_) async => priceBookSettings());
    when(() => api.vehicles()).thenAnswer((_) async => <FuelVehicle>[]);
    when(() => api.receiptSuggestions('rcpt-1'))
        .thenAnswer((_) async => receiptSuggestions());
  });

  List<Override> overrides() => <Override>[
    priceBookApiProvider.overrideWithValue(api),
    labelsApiProvider.overrideWithValue(labels),
  ];

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
    bool tall = true,
  }) async {
    if (tall) {
      tester.view.physicalSize = const Size(1200, 8000);
      tester.view.devicePixelRatio = 1.5;
      addTearDown(tester.view.reset);
    }
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
      locale: locale,
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  Future<void> tapText(WidgetTester tester, String text) async {
    final Finder f = find.text(text).last;
    await tester.ensureVisible(f);
    await tester.pumpAndSettle();
    await tester.tap(f);
    await tester.pumpAndSettle();
  }

  group('list', () {
    testWidgets('groups products with the rounded price and change chip', (
      WidgetTester tester,
    ) async {
      final SemanticsHandle semantics = tester.ensureSemantics();
      final GoRouter router = await pump(tester, '/price-book');
      expect(find.text('My Price Book'), findsOneWidget);
      expect(find.text('Milk'), findsOneWidget);
      expect(find.text('No group'), findsOneWidget);
      expect(find.text('₹54.67/L'), findsNWidgets(2));
      expect(find.text('Rounded from 54.666667 INR'), findsNWidgets(2));
      expect(find.text('+12.50 % in 12 months'), findsNWidgets(2));
      expect(find.text('Pack got smaller'), findsNWidgets(2));
      await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));

      await tester.tap(find.widgetWithText(ChoiceChip, 'Archived'));
      await tester.pumpAndSettle();
      verify(() => api.list(status: 'archived')).called(1);

      await tapText(tester, 'Amul Taaza milk');
      expect(locationOf(router), '/price-book/products/prod-1');
      semantics.dispose();
    });

    testWidgets('empty, offline and permission states', (
      WidgetTester tester,
    ) async {
      when(
        () => api.list(
          q: any(named: 'q'),
          group: any(named: 'group'),
          status: any(named: 'status'),
          fuel: any(named: 'fuel'),
        ),
      ).thenAnswer((_) async => <TrackedProduct>[]);
      await pump(tester, '/price-book');
      expect(find.text('No tracked products yet'), findsOneWidget);
      expect(find.text('Track your first product'), findsOneWidget);

      when(
        () => api.list(
          q: any(named: 'q'),
          group: any(named: 'group'),
          status: any(named: 'status'),
          fuel: any(named: 'fuel'),
        ),
      ).thenThrow(offline);
      await pump(tester, '/price-book/settings');
      await pump(tester, '/price-book');
      expect(find.text("You're offline"), findsOneWidget);

      when(
        () => api.list(
          q: any(named: 'q'),
          group: any(named: 'group'),
          status: any(named: 'status'),
          fuel: any(named: 'fuel'),
        ),
      ).thenThrow(serverError(ErrorObjectCode.forbidden, status: 403));
      await pump(tester, '/price-book/settings');
      await pump(tester, '/price-book');
      expect(find.text("You don't have access"), findsOneWidget);
    });
  });

  group('product page', () {
    testWidgets('shows the formula, rounding, hint, checks and pack change', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/price-book/products/prod-1');
      expect(find.text('Rounded from 54.666667 INR'), findsWidgets);
      expect(
        find.text(
          '₹164.00 ÷ (2 × 1.5 L × 1) = ₹164.00 ÷ 3 L = 54.666667 → ₹54.67/L',
        ),
        findsOneWidget,
      );
      expect(
        find.text('You usually pay ₹54.00/L. This is ₹54.67/L (+11.11 %).'),
        findsOneWidget,
      );
      expect(find.textContaining('Fresh Mart · ₹52.00/L'), findsOneWidget);
      expect(find.textContaining('Fresh Mart · ₹56.00/L'), findsOneWidget);
      expect(find.text('seen, not bought'), findsWidgets);
      expect(
        find.text(
          "Pack got smaller: 500 g → 450 g at the same price. That's "
          '+11.11 % per unit.',
        ),
        findsOneWidget,
      );
      expect(find.text('Kirana Corner'), findsOneWidget);
      expect(find.text('₹50.00/L'), findsOneWidget);
      expect(
        find.text('Change = new average ÷ old average − 1 = 12.50 %'),
        findsOneWidget,
      );

      await tapText(tester, 'Show as a list');
      expect(find.text('₹52.00/L'), findsWidgets);
    });

    testWidgets('pages past the newest 200 prices on request', (
      WidgetTester tester,
    ) async {
      when(() => api.get('prod-1')).thenAnswer(
        (_) async => TrackedProductDetail.fromJson(<String, Object?>{
          ...detailJson(),
          'point_count': 2,
        }),
      );
      when(() => api.points('prod-1', cursor: any(named: 'cursor'))).thenAnswer(
        (_) async => CursorPage<PricePoint>(<PricePoint>[
          PricePoint.fromJson(pointJson(usual: usualJson())),
          PricePoint.fromJson(pointJson(id: 'pt-old', kind: 'seen')),
        ], null),
      );
      await pump(tester, '/price-book/products/prod-1');
      await tapText(tester, 'Show older prices (1 of 2 shown)');
      verify(() => api.points('prod-1', cursor: null)).called(1);
      expect(find.text('Show older prices (1 of 2 shown)'), findsNothing);
      expect(find.textContaining('Show older prices'), findsNothing);
    });

    testWidgets('a record that is not yours reads as not found', (
      WidgetTester tester,
    ) async {
      when(() => api.get('prod-x'))
          .thenThrow(serverError(ErrorObjectCode.notFound, status: 404));
      await pump(tester, '/price-book/products/prod-x');
      expect(find.text('Not found'), findsOneWidget);
    });

    testWidgets('adding a price shows the usual-price hint it got', (
      WidgetTester tester,
    ) async {
      when(() => api.addPoint('prod-1', any(), key: any(named: 'key')))
          .thenAnswer((_) async => pointResult());
      await pump(tester, '/price-book/products/prod-1');
      await tester.tap(find.widgetWithText(FloatingActionButton, 'Add price'));
      await tester.pumpAndSettle();
      expect(find.text('Add a price'), findsOneWidget);
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Total paid'),
        '164',
      );
      await tapText(tester, 'Save price');
      final PricePointInput sent =
          verify(
                () => api.addPoint(
                  'prod-1',
                  captureAny(),
                  key: any(named: 'key'),
                ),
              ).captured.single
              as PricePointInput;
      expect(sent.kind, PricePointInputKind.bought);
      expect(sent.paid, startsWith('164'));
      expect(sent.quantity, '1');
      expect(sent.packSize, '500');
      expect(find.text('Price added'), findsOneWidget);
      expect(
        find.text('You usually pay ₹54.00/L. This is ₹54.67/L (+11.11 %).'),
        findsWidgets,
      );
      expect(find.text('Prices it used'), findsWidgets);
    });

    testWidgets('a price check is sent as seen, not bought', (
      WidgetTester tester,
    ) async {
      when(() => api.addPoint('prod-1', any(), key: any(named: 'key')))
          .thenAnswer((_) async => pointResult());
      await pump(tester, '/price-book/products/prod-1');
      await tapText(tester, 'Price check');
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Price seen'),
        '60',
      );
      await tapText(tester, 'Save price');
      final PricePointInput sent =
          verify(
                () => api.addPoint(
                  'prod-1',
                  captureAny(),
                  key: any(named: 'key'),
                ),
              ).captured.single
              as PricePointInput;
      expect(sent.kind, PricePointInputKind.seen);
    });
  });

  group('My inflation', () {
    testWidgets('shows the rate with the full table and coverage', (
      WidgetTester tester,
    ) async {
      when(() => api.saveSnapshot('INR', key: any(named: 'key'))).thenAnswer(
        (_) async => InflationSnapshot.fromJson(<String, Object?>{
          'id': 's-1',
          'currency': 'INR',
          'as_of': '2026-11-17',
          'rate_basis_points': 600,
          'product_count': 2,
          'created_at': '2026-11-17T10:00:00Z',
          'result': myInflation().currencies.single.toJson(),
        }),
      );
      await pump(tester, '/price-book/inflation');
      expect(find.text('My inflation in INR'), findsOneWidget);
      expect(find.text('+6.00 %'), findsOneWidget);
      expect(
        find.text(
          'Based on 2 products you track, 8.50% of your spending last year.',
        ),
        findsOneWidget,
      );
      expect(find.textContaining('covers a small part'), findsOneWidget);
      expect(find.text('Amul Taaza milk · Milk'), findsOneWidget);
      expect(find.text('Basmati rice'), findsOneWidget);
      expect(find.text('60.00 %'), findsOneWidget);
      expect(find.text('40.00 %'), findsOneWidget);
      expect(find.text('₹48.00/L'), findsOneWidget);
      expect(find.text('₹54.67/L'), findsOneWidget);
      expect(find.text('Rounded from 54.666667 INR'), findsOneWidget);
      expect(find.text('+13.89 %'), findsOneWidget);
      expect(find.text('+8.33 %'), findsOneWidget);
      expect(find.text('−5.83 %'), findsOneWidget);
      expect(find.text('−2.33 %'), findsOneWidget);
      expect(find.text('₹6,000.00 (12 prices)'), findsOneWidget);
      expect(find.text('Sum of contributions = +6.00 %'), findsOneWidget);
      expect(
        find.text('Official CPI: +5.40 % (typed in by you)'),
        findsOneWidget,
      );
      expect(find.textContaining('Montra never fetches'), findsOneWidget);
      expect(find.text('Haircut'), findsOneWidget);
      expect(find.text('No purchase in the 12 months before'), findsOneWidget);

      await tapText(tester, 'Save to history');
      verify(() => api.saveSnapshot('INR', key: any(named: 'key'))).called(1);
      expect(find.text('Saved to history'), findsWidgets);
    });

    testWidgets('loading, error, offline and permission states', (
      WidgetTester tester,
    ) async {
      final Completer<MyInflation> pending = Completer<MyInflation>();
      when(() => api.inflation()).thenAnswer((_) => pending.future);
      final ({Widget app, GoRouter router}) r = routedApp(
        '/price-book/inflation',
        overrides: overrides(),
      );
      await tester.pumpWidget(r.app);
      await tester.pump();
      expect(find.text('Working out My inflation'), findsOneWidget);
      expect(find.text('My inflation in INR'), findsNothing);
      pending.complete(myInflation());
      await tester.pumpAndSettle();
      expect(find.text('My inflation in INR'), findsOneWidget);

      when(() => api.inflation())
          .thenThrow(serverError(ErrorObjectCode.internalError, status: 500));
      await pump(tester, '/price-book/settings');
      await pump(tester, '/price-book/inflation');
      expect(find.text('Something went wrong'), findsOneWidget);
      expect(find.text('Try again'), findsOneWidget);
      expect(find.text('My inflation in INR'), findsNothing);

      when(() => api.inflation()).thenThrow(offline);
      await pump(tester, '/price-book/settings');
      await pump(tester, '/price-book/inflation');
      expect(find.text("You're offline"), findsOneWidget);

      // The account may not see My inflation: said plainly, no figures.
      when(() => api.inflation())
          .thenThrow(serverError(ErrorObjectCode.forbidden, status: 403));
      await pump(tester, '/price-book/settings');
      await pump(tester, '/price-book/inflation');
      expect(find.text("You don't have access"), findsOneWidget);
      expect(find.text('My inflation in INR'), findsNothing);
      expect(find.textContaining('%'), findsNothing);
    });

    testWidgets('an empty basket says what counts', (
      WidgetTester tester,
    ) async {
      when(() => api.inflation())
          .thenAnswer((_) async => myInflation(empty: true));
      await pump(tester, '/price-book/inflation');
      expect(find.text('No My inflation figure yet'), findsOneWidget);
      expect(
        find.text(
          'Nothing saved yet. Save My inflation to compare over '
          'time.',
        ),
        findsOneWidget,
      );
    });
  });

  group('vehicle fuel', () {
    testWidgets('shows full-to-full segments and the pending fill', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/price-book/vehicles/veh-1');
      expect(find.text('Activa'), findsOneWidget);
      expect(find.text('41.84 km/L'), findsWidgets);
      expect(find.text('410 km ÷ 9.800 L = 41.84 km/L'), findsWidgets);
      expect(find.text('12000 → 12410 km = 410 km'), findsOneWidget);
      expect(find.text('9.800 L over 2 fill-ups'), findsOneWidget);
      expect(find.text('Rounded from 2.468293 INR'), findsWidgets);
      expect(find.text('₹1,012.00 ÷ 410 km = 2.468293'), findsOneWidget);
      expect(
        find.text(
          '1 fill-up waits for the next full tank before mileage can '
          'include it.',
        ),
        findsOneWidget,
      );
      expect(find.textContaining('waiting for a full tank'), findsOneWidget);
      expect(find.textContaining('Partial fill'), findsOneWidget);
      expect(find.text('Add fill-up'), findsOneWidget);
    });

    testWidgets('before two full fills, mileage is not measured', (
      WidgetTester tester,
    ) async {
      when(() => api.vehicleFuel('veh-1'))
          .thenAnswer((_) async => vehicleFuel(segments: false));
      await pump(tester, '/price-book/vehicles/veh-1');
      expect(
        find.text('Not measured yet: needs two full-tank fills.'),
        findsWidgets,
      );
    });
  });

  testWidgets('settings save the threshold with version 0 first', (
    WidgetTester tester,
  ) async {
    when(() => api.updateSettings(any()))
        .thenAnswer((_) async => priceBookSettings(version: 1, threshold: 16));
    await pump(tester, '/price-book/settings');
    expect(find.text('15 % above usual'), findsOneWidget);
    await tester.tap(find.byTooltip('Higher'));
    await tester.pumpAndSettle();
    expect(find.text('16 % above usual'), findsOneWidget);
    await tapText(tester, 'Save');
    final PriceBookSettingsInput sent =
        verify(() => api.updateSettings(captureAny())).captured.single
            as PriceBookSettingsInput;
    expect(sent.version, 0);
    expect(sent.hintThresholdPct, 16);
  });

  testWidgets('receipt suggestions confirm lines and offer tracking', (
    WidgetTester tester,
  ) async {
    when(() => api.addReceiptPoints('rcpt-1', any(), key: any(named: 'key')))
        .thenAnswer(
          (_) async => ReceiptPricePointsResult.fromJson(<String, Object?>{
            'points': <Object?>[pointJson(usual: usualJson())],
          }),
        );
    final GoRouter router = await pump(tester, '/price-book/receipts/rcpt-1');
    expect(find.text('TAAZA 500ML'), findsOneWidget);
    expect(find.text('Amul Taaza milk'), findsOneWidget);
    expect(find.text('Per unit with these values:'), findsOneWidget);
    expect(find.text('Track this product'), findsOneWidget);
    await tapText(tester, 'Add prices');
    final ReceiptPricePointsInput sent =
        verify(
              () => api.addReceiptPoints(
                'rcpt-1',
                captureAny(),
                key: any(named: 'key'),
              ),
            ).captured.single
            as ReceiptPricePointsInput;
    expect(sent.items.single.lineItemId, 'li-1');
    expect(sent.items.single.packSize, '500');
    expect(find.text('1 price added'), findsWidgets);
    expect(
      find.text('You usually pay ₹54.00/L. This is ₹54.67/L (+11.11 %).'),
      findsOneWidget,
    );
    expect(locationOf(router), '/price-book/receipts/rcpt-1');
  });

  testWidgets('"Track this product" opens the form with the rule', (
    WidgetTester tester,
  ) async {
    const String receipt = '11111111-2222-4333-8444-555555555555';
    const String line = '66666666-7777-4888-9999-aaaaaaaaaaaa';
    when(() => api.receiptSuggestions(receipt)).thenAnswer(
      (_) async => receiptSuggestions(receiptId: receipt, trackLineId: line),
    );
    final GoRouter router = await pump(tester, '/price-book/receipts/$receipt');
    await tapText(tester, 'Track this product');
    // IDs only in the link; the form reads the line's prefill itself.
    expect(
      locationOf(router),
      '/price-book/new?receipt_id=$receipt&line_item_id=$line',
    );
    expect(find.text('Track a product'), findsOneWidget);
    expect(find.text('BREAD'), findsWidgets);
    expect(find.text('Fresh Mart'), findsOneWidget);
  });

  group('Hindi at 200 % text', () {
    for (final String location in <String>[
      '/price-book',
      '/price-book/new',
      '/price-book/products/prod-1',
      '/price-book/products/prod-1/edit',
      '/price-book/inflation',
      '/price-book/settings',
      '/price-book/vehicles/veh-1',
      '/price-book/receipts/rcpt-1',
      '/price-book/add?transaction_id=tx-1',
    ]) {
      testWidgets('$location lays out without overflow', (
        WidgetTester tester,
      ) async {
        tester.view.physicalSize = const Size(1080, 2340);
        tester.view.devicePixelRatio = 3;
        tester.platformDispatcher.textScaleFactorTestValue = 2;
        addTearDown(tester.view.reset);
        addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
        await pump(tester, location, locale: const Locale('hi'), tall: false);
        expect(tester.takeException(), isNull);
      });
    }
  });
}

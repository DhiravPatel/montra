import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/charts.dart';
import 'package:montra_mobile/features/labels/data/labels_api.dart';
import 'package:montra_mobile/features/price_book/data/price_book_api.dart';
import 'package:montra_mobile/features/price_book/presentation/price_book_widgets.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/price_book_fakes.dart';
import '../../helpers/router_app.dart';

/// My Price Book: the per-unit chart (one chart per currency, a line per
/// store on a time axis, hollow price checks, the summary and the list
/// view), the cheapest store as the server names it (90-day cutoff),
/// "Track this product" with IDs only, fuel lines that need a fill-up, and
/// the `fuel_fill_required` refusal in words.
void main() {
  late MockPriceBookApi api;
  late MockLabelsApi labels;

  const String receipt = '11111111-2222-4333-8444-555555555555';
  const String line = '66666666-7777-4888-9999-aaaaaaaaaaaa';

  setUpAll(() {
    registerFinanceFallbacks();
    registerPriceBookFallbacks();
  });

  setUp(() {
    api = MockPriceBookApi();
    labels = MockLabelsApi();
    stubLabels(labels);
    when(() => api.get('prod-1')).thenAnswer((_) async => detail());
    when(() => api.receiptSuggestions('rcpt-1'))
        .thenAnswer((_) async => receiptSuggestions());
    when(() => api.vehicles()).thenAnswer((_) async => <FuelVehicle>[]);
  });

  List<Override> overrides() => <Override>[
    priceBookApiProvider.overrideWithValue(api),
    labelsApiProvider.overrideWithValue(labels),
  ];

  Future<GoRouter> pump(WidgetTester tester, String location) async {
    tester.view.physicalSize = const Size(1200, 8000);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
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

  Map<String, Object?> point(
    String id,
    String kind,
    String on,
    String amount,
  ) => <String, Object?>{
    'point_id': id,
    'kind': kind,
    'observed_on': on,
    'per_unit': moneyJson(amount),
  };

  /// Fresh Mart: a price check on 1 Oct and a purchase on 10 Nov; Kirana
  /// Corner: a purchase on 20 Oct.
  List<Map<String, Object?>> twoStores() => <Map<String, Object?>>[
    <String, Object?>{
      'currency': 'INR',
      'store': <String, Object?>{'name': 'Fresh Mart'},
      'points': <Object?>[
        point('pt-0', 'seen', '2026-10-01', '52.00'),
        point('pt-1', 'bought', '2026-11-10', '54.67'),
      ],
    },
    <String, Object?>{
      'currency': 'INR',
      'store': <String, Object?>{'name': 'Kirana Corner'},
      'points': <Object?>[point('pt-2', 'bought', '2026-10-20', '50.00')],
    },
  ];

  Finder inChart(Finder f) =>
      find.descendant(of: find.byType(AccessibleChart), matching: f);

  group('chart', () {
    testWidgets('one chart with a line per store on a time axis', (
      WidgetTester tester,
    ) async {
      when(() => api.get('prod-1'))
          .thenAnswer((_) async => detail(series: twoStores()));
      await pump(tester, '/price-book/products/prod-1');

      expect(find.byType(AccessibleChart), findsOneWidget);
      final Iterable<CustomPaint> painters = tester
          .widgetList<CustomPaint>(find.byType(CustomPaint))
          .where((CustomPaint p) => p.painter is PriceLinesPainter);
      expect(painters, hasLength(1));
      final PriceLinesPainter painter =
          painters.single.painter! as PriceLinesPainter;
      expect(painter.lines.map((PriceLine l) => l.label), <String>[
        'Fresh Mart',
        'Kirana Corner',
      ]);
      // x is proportional to the date: 1 Oct → 10 Nov is 40 days.
      expect(painter.span, 40);
      expect(painter.lines[0].points.map((PriceLinePoint p) => p.day), <int>[
        0,
        40,
      ]);
      expect(painter.lines[1].points.single.day, 19);
      // The price check is hollow, purchases filled.
      expect(
        painter.lines[0].points.map((PriceLinePoint p) => p.hollow),
        <bool>[true, false],
      );
      expect(painter.lines[1].points.single.hollow, isFalse);
      // Lines differ by more than colour.
      expect(
        painter.lines[0].style.dash,
        isNot(equals(painter.lines[1].style.dash)),
      );
      expect(painter.lines[0].style.shape, isNot(painter.lines[1].style.shape));

      // The legend names each store; the axis is labelled with the server's
      // highest and lowest prices and the first, middle and last dates.
      expect(inChart(find.text('Fresh Mart')), findsOneWidget);
      expect(inChart(find.text('Kirana Corner')), findsOneWidget);
      expect(inChart(find.text('₹54.67/L')), findsOneWidget);
      expect(inChart(find.text('₹50.00/L')), findsOneWidget);
      expect(inChart(find.text('Oct 1')), findsOneWidget);
      expect(inChart(find.text('Oct 21')), findsOneWidget);
      expect(inChart(find.text('Nov 10')), findsOneWidget);
      expect(
        find.text(
          'One line per store. Stores: 2. Prices: 3. Price checks are drawn '
          'hollow. From Oct 1, 2026 to Nov 10, 2026.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('the list view has every point with store and kind', (
      WidgetTester tester,
    ) async {
      when(() => api.get('prod-1'))
          .thenAnswer((_) async => detail(series: twoStores()));
      await pump(tester, '/price-book/products/prod-1');
      await tapText(tester, 'Show as a list');
      expect(
        tester
            .widgetList<CustomPaint>(find.byType(CustomPaint))
            .where((CustomPaint p) => p.painter is PriceLinesPainter),
        isEmpty,
      );
      expect(
        inChart(find.text('Oct 1, 2026 · Fresh Mart · seen, not bought')),
        findsOneWidget,
      );
      expect(
        inChart(find.text('Nov 10, 2026 · Fresh Mart · Bought')),
        findsOneWidget,
      );
      expect(
        inChart(find.text('Oct 20, 2026 · Kirana Corner · Bought')),
        findsOneWidget,
      );
      await tapText(tester, 'Show as a chart');
      expect(
        tester
            .widgetList<CustomPaint>(find.byType(CustomPaint))
            .where((CustomPaint p) => p.painter is PriceLinesPainter),
        hasLength(1),
      );
    });

    testWidgets('currencies never share an axis', (WidgetTester tester) async {
      when(() => api.get('prod-1')).thenAnswer(
        (_) async => detail(
          series: <Map<String, Object?>>[
            ...twoStores(),
            <String, Object?>{
              'currency': 'USD',
              'store': <String, Object?>{'name': 'Duty Free'},
              'points': <Object?>[
                <String, Object?>{
                  'point_id': 'pt-9',
                  'kind': 'bought',
                  'observed_on': '2026-09-01',
                  'per_unit': moneyJson('1.20', currency: 'USD'),
                },
              ],
            },
          ],
        ),
      );
      await pump(tester, '/price-book/products/prod-1');
      expect(find.byType(AccessibleChart), findsNWidgets(2));
      expect(find.text('Prices in INR'), findsOneWidget);
      expect(find.text('Prices in USD'), findsOneWidget);
    });
  });

  testWidgets('the cheapest store is the one the server names in its '
      '90-day window', (WidgetTester tester) async {
    // Store A (dearer) was seen 89 days before the server's today, store B
    // (cheaper) 91 days before: only A is inside the window.
    when(() => api.get('prod-1')).thenAnswer(
      (_) async => detail(
        series: <Map<String, Object?>>[
          <String, Object?>{
            'currency': 'INR',
            'store': <String, Object?>{'name': 'Store A'},
            'points': <Object?>[point('pa', 'bought', '2026-08-21', '60.00')],
          },
          <String, Object?>{
            'currency': 'INR',
            'store': <String, Object?>{'name': 'Store B'},
            'points': <Object?>[point('pb', 'bought', '2026-08-19', '40.00')],
          },
        ],
        cheapest: <Map<String, Object?>>[
          <String, Object?>{
            'currency': 'INR',
            'store': <String, Object?>{'name': 'Store A'},
            'per_unit': exactJson('60.00'),
            'observed_on': '2026-08-21',
            'point_id': 'pa',
            'considered': 1,
            'stores': 1,
          },
        ],
      ),
    );
    await pump(tester, '/price-book/products/prod-1');
    final Finder cheapest = find.ancestor(
      of: find.text('Cheapest in the last 90 days'),
      matching: find.byType(Card),
    );
    expect(cheapest, findsOneWidget);
    expect(
      find.descendant(of: cheapest, matching: find.text('Store A')),
      findsOneWidget,
    );
    expect(
      find.descendant(of: cheapest, matching: find.text('Store B')),
      findsNothing,
    );
    expect(
      find.descendant(of: cheapest, matching: find.text('₹60.00/L')),
      findsOneWidget,
    );
  });

  group('"Track this product"', () {
    testWidgets('the link carries IDs only and the form takes the line\'s '
        'prefill', (WidgetTester tester) async {
      when(() => api.receiptSuggestions(receipt)).thenAnswer(
        (_) async => receiptSuggestions(receiptId: receipt, trackLineId: line),
      );
      final GoRouter router = await pump(
        tester,
        '/price-book/receipts/$receipt',
      );
      await tapText(tester, 'Track this product');
      final Uri uri = router.state.uri;
      expect(uri.path, '/price-book/new');
      expect(uri.queryParameters, <String, String>{
        'receipt_id': receipt,
        'line_item_id': line,
      });
      expect(uri.toString(), isNot(contains('BREAD')));
      expect(uri.toString(), isNot(contains('Fresh')));
      expect(
        find.text(
          'Filled in from a receipt line. Check the name, unit and pack size.',
        ),
        findsOneWidget,
      );
      expect(find.widgetWithText(TextFormField, 'BREAD'), findsWidgets);
      expect(find.text('Fresh Mart'), findsOneWidget);
    });

    testWidgets('anything but IDs opens the form by hand', (
      WidgetTester tester,
    ) async {
      await pump(
        tester,
        '/price-book/new?receipt_id=rcpt-1&line_item_id=BREAD',
      );
      expect(find.text('Track a product'), findsOneWidget);
      verifyNever(() => api.receiptSuggestions(any()));
      expect(
        find.text(
          'Filled in from a receipt line. Check the name, unit and pack size.',
        ),
        findsNothing,
      );
    });

    testWidgets('a line that cannot start a product says so', (
      WidgetTester tester,
    ) async {
      when(() => api.receiptSuggestions(receipt))
          .thenAnswer((_) async => receiptSuggestions(receiptId: receipt));
      await pump(
        tester,
        '/price-book/new?receipt_id=$receipt&line_item_id=$line',
      );
      expect(
        find.text(
          'That receipt line can’t start a product (it may already match '
          'one). Fill in the product by hand.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('an unknown receipt offers the form by hand', (
      WidgetTester tester,
    ) async {
      when(() => api.receiptSuggestions(receipt))
          .thenThrow(serverError(ErrorObjectCode.notFound, status: 404));
      final GoRouter router = await pump(
        tester,
        '/price-book/new?receipt_id=$receipt&line_item_id=$line',
      );
      expect(find.text('This receipt can’t fill in a product'), findsOneWidget);
      await tapText(tester, 'Track a product by hand');
      expect(router.state.uri.toString(), '/price-book/new');
    });

    testWidgets('a failure to read the receipt offers a retry', (
      WidgetTester tester,
    ) async {
      when(() => api.receiptSuggestions(receipt)).thenThrow(offline);
      await pump(
        tester,
        '/price-book/new?receipt_id=$receipt&line_item_id=$line',
      );
      expect(find.text('Try again'), findsOneWidget);
    });
  });

  testWidgets('fuel for a vehicle cannot be added from the receipt', (
    WidgetTester tester,
  ) async {
    when(() => api.receiptSuggestions('rcpt-1'))
        .thenAnswer((_) async => receiptSuggestions(fillUp: true));
    when(() => api.get('prod-fuel'))
        .thenAnswer((_) async => detail(isFuel: true, vehicleItemId: 'veh-1'));
    when(() => api.addReceiptPoints('rcpt-1', any(), key: any(named: 'key')))
        .thenAnswer(
          (_) async => ReceiptPricePointsResult.fromJson(<String, Object?>{
            'points': <Object?>[pointJson(usual: usualJson())],
          }),
        );
    await pump(tester, '/price-book/receipts/rcpt-1');
    expect(find.text('PETROL'), findsOneWidget);
    expect(
      find.text(
        'Fuel for a vehicle: record this as a fill-up on the product page, '
        'with the litres and the odometer reading.',
      ),
      findsOneWidget,
    );
    expect(find.widgetWithText(CheckboxListTile, 'Petrol'), findsNothing);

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
    expect(sent.items.map((ReceiptPricePointInput i) => i.productId), <String>[
      'prod-1',
    ]);
  });

  testWidgets('the fill-up link opens the fuel product\'s fill-up form', (
    WidgetTester tester,
  ) async {
    when(() => api.receiptSuggestions('rcpt-1'))
        .thenAnswer((_) async => receiptSuggestions(fillUp: true));
    when(() => api.get('prod-fuel'))
        .thenAnswer((_) async => detail(isFuel: true, vehicleItemId: 'veh-1'));
    final GoRouter router = await pump(tester, '/price-book/receipts/rcpt-1');
    await tapText(tester, 'Record a fill-up for Petrol');
    // IDs only in the link: never the line's text or amount.
    expect(
      router.state.uri.toString(),
      '/price-book/products/prod-fuel?fill=1',
    );
    expect(find.text('Add a fill-up'), findsOneWidget);
    expect(find.text('PETROL'), findsNothing);
  });

  testWidgets('by hand, fuel for a vehicle takes a price check and points '
      'a purchase to the fill-up form', (WidgetTester tester) async {
    when(() => api.get('prod-fuel'))
        .thenAnswer((_) async => detail(isFuel: true, vehicleItemId: 'veh-1'));
    await pump(tester, '/price-book/products/prod-fuel');
    // No plain "Add price": the main action is the fill-up.
    expect(find.widgetWithText(OutlinedButton, 'Add price'), findsNothing);
    expect(find.text('Add fill-up'), findsOneWidget);
    await tester.tap(find.widgetWithText(OutlinedButton, 'Price check'));
    await tester.pumpAndSettle();
    expect(find.text('Bought fuel is a fill-up'), findsOneWidget);
    expect(find.textContaining('linked to Activa'), findsOneWidget);
    expect(find.byType(SegmentedButton<bool>), findsNothing);
    await tapText(tester, 'Record a fill-up instead');
    expect(find.text('Add a fill-up'), findsOneWidget);
    expect(find.text('Bought fuel is a fill-up'), findsNothing);
  });

  testWidgets('a fill-up link to anything but fuel for a vehicle just opens '
      'the product', (WidgetTester tester) async {
    await pump(tester, '/price-book/products/prod-1?fill=1');
    expect(find.text('Add a fill-up'), findsNothing);
    expect(find.text('Amul Taaza milk'), findsWidgets);
  });

  test('a plain price on fuel linked to a vehicle is refused in words', () {
    final AppLocalizations en = lookupAppLocalizations(const Locale('en'));
    final String text = priceBookError(
      en,
      serverError(
        ErrorObjectCode.domainRuleViolation,
        details: const <Detail>[
          Detail(code: 'fuel_fill_required', message: 'x'),
        ],
      ),
    );
    expect(text, startsWith('This fuel is linked to a vehicle'));
  });
}

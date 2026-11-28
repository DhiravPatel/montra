import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/price_book/data/price_book_api.dart';

import '../../helpers/fakes.dart';
import '../../helpers/price_book_fakes.dart';

/// The requests `PriceBookApi` sends, checked on the wire.
void main() {
  late FakeHttpAdapter adapter;
  late PriceBookApi api;
  Object? answer;

  setUp(() {
    answer = envelope(detailJson());
    adapter = FakeHttpAdapter(
      (RequestOptions o) async => jsonResponse(200, answer),
    );
    api = PriceBookApi(
      ApiClient(
        createApiDio(testConfig, adapter: adapter, enableLogging: false),
      ),
    );
  });

  RequestOptions sent() => adapter.requests.single;
  Map<String, Object?> body() => sent().data is String
      ? jsonDecode(sent().data as String) as Map<String, Object?>
      : sent().data as Map<String, Object?>;

  test('the list sends the search, status and fuel filter', () async {
    answer = envelope(<Object?>[productJson()]);
    final List<TrackedProduct> list = await api.list(
      q: 'milk',
      status: 'archived',
      fuel: true,
    );
    expect(sent().uri.path, '/api/v1/price-book/products');
    expect(sent().uri.queryParameters, <String, String>{
      'q': 'milk',
      'status': 'archived',
      'fuel': 'true',
    });
    expect(list.single.name, 'Amul Taaza milk');
    expect(list.single.latest!.perUnit.decimal, '54.666667');
  });

  test('creating a product sends the Idempotency-Key and rules', () async {
    await api.create(
      const TrackedProductInput(
        name: 'Milk',
        unit: TrackedProductInputUnit.l,
        defaultPackSize: '500',
        defaultPackUnit: TrackedProductInputDefaultPackUnit.ml,
        captureRules: <PriceCaptureRuleInput>[
          PriceCaptureRuleInput(
            matchType: PriceCaptureRuleInputMatchType.contains,
            pattern: 'TAAZA',
          ),
        ],
      ),
      key: 'key-pb-12345678',
    );
    expect(sent().method, 'POST');
    expect(sent().headers['Idempotency-Key'], 'key-pb-12345678');
    expect(body(), <String, Object?>{
      'name': 'Milk',
      'unit': 'L',
      'default_pack_size': '500',
      'default_pack_unit': 'ml',
      'capture_rules': <Object?>[
        <String, Object?>{'match_type': 'contains', 'pattern': 'TAAZA'},
      ],
    });
  });

  test('a price check is a seen point with an Idempotency-Key', () async {
    answer = envelope(<String, Object?>{
      'point': pointJson(kind: 'seen'),
      'product': detailJson(),
    });
    final PricePointResult r = await api.addPoint(
      'prod-1',
      const PricePointInput(kind: PricePointInputKind.seen, paid: '60.00'),
      key: 'key-pt-12345678',
    );
    expect(sent().uri.path, '/api/v1/price-book/products/prod-1/points');
    expect(sent().headers['Idempotency-Key'], 'key-pt-12345678');
    expect(body(), <String, Object?>{'kind': 'seen', 'paid': '60.00'});
    expect(r.point.kind, PricePointKind.seen);
  });

  test('"Add to Price Book" sends the transaction, never a price', () async {
    answer = envelope(<String, Object?>{
      'point': pointJson(source: 'transaction', transactionId: 'tx-1'),
      'product': detailJson(),
    });
    await api.addPoint(
      'prod-1',
      const PricePointInput(transactionId: 'tx-1', quantity: '2'),
      key: 'key-tx-12345678',
    );
    expect(body(), <String, Object?>{
      'transaction_id': 'tx-1',
      'quantity': '2',
    });
  });

  test('deleting a point sends its version as a query', () async {
    await api.deletePoint('pt-1', version: 4);
    expect(sent().method, 'DELETE');
    expect(sent().uri.path, '/api/v1/price-book/points/pt-1');
    expect(sent().uri.queryParameters, <String, String>{'version': '4'});
  });

  test('archive sends the version in the body', () async {
    await api.archive('prod-1', version: 3);
    expect(sent().uri.path, '/api/v1/price-book/products/prod-1/archive');
    expect(body(), <String, Object?>{'version': 3});
  });

  test('a fill-up sends litres, price per litre and odometer', () async {
    answer = envelope(<String, Object?>{
      'point': fillJson(id: 'f-1', on: '2026-11-01', odometer: 12000),
      'product': detailJson(isFuel: true, vehicleItemId: 'veh-1'),
      'total_exact': exactJson('534.87', decimal: '534.872000'),
    });
    final FuelFillResult r = await api.addFill(
      'prod-f',
      const FuelFillInput(
        litres: '5.2',
        pricePerLitre: '102.86',
        odometerKm: 12000,
        fullTank: true,
      ),
      key: 'key-fl-12345678',
    );
    expect(sent().uri.path, '/api/v1/price-book/products/prod-f/fuel-fills');
    expect(body(), <String, Object?>{
      'litres': '5.2',
      'price_per_litre': '102.86',
      'odometer_km': 12000,
      'full_tank': true,
    });
    expect(r.totalExact!.decimal, '534.872000');
  });

  test('receipt prices send the confirmed lines', () async {
    answer = envelope(<String, Object?>{
      'points': <Object?>[pointJson()],
    });
    await api.addReceiptPoints(
      'rcpt-1',
      const ReceiptPricePointsInput(
        items: <ReceiptPricePointInput>[
          ReceiptPricePointInput(
            lineItemId: 'li-1',
            productId: 'prod-1',
            quantity: '2',
            packSize: '500',
            packUnit: ReceiptPricePointInputPackUnit.ml,
          ),
        ],
      ),
      key: 'key-rc-12345678',
    );
    expect(sent().uri.path, '/api/v1/price-book/receipts/rcpt-1/points');
    expect(sent().headers['Idempotency-Key'], 'key-rc-12345678');
    expect((body()['items']! as List<Object?>).single, <String, Object?>{
      'line_item_id': 'li-1',
      'product_id': 'prod-1',
      'quantity': '2',
      'pack_size': '500',
      'pack_unit': 'ml',
    });
  });

  test('settings send version 0 before the first save', () async {
    answer = envelope(<String, Object?>{
      'version': 1,
      'hint_threshold_pct': 20,
      'hint_insights': false,
    });
    await api.updateSettings(
      const PriceBookSettingsInput(
        version: 0,
        hintThresholdPct: 20,
        hintInsights: false,
      ),
    );
    expect(sent().method, 'PUT');
    expect(body(), <String, Object?>{
      'version': 0,
      'hint_threshold_pct': 20,
      'hint_insights': false,
    });
  });

  test('a snapshot and an official figure are per currency', () async {
    answer = envelope(<String, Object?>{
      'currency': 'INR',
      'label': 'Official CPI',
      'rate': ratioJson(540),
      'version': 1,
    });
    await api.setBenchmark(
      'INR',
      const InflationBenchmarkInput(
        version: 0,
        label: 'Official CPI',
        rate: '5.4',
      ),
    );
    expect(sent().uri.path, '/api/v1/price-book/inflation/benchmarks/INR');
    expect(body()['rate'], '5.4');
  });

  test('vehicle fuel decodes segments and pending fills', () async {
    answer = envelope(vehicleFuel().toJson());
    final VehicleFuel f = await api.vehicleFuel('veh-1');
    expect(sent().uri.path, '/api/v1/price-book/vehicles/veh-1/fuel');
    expect(f.segments.single.kmPerLitre.value, '41.84');
    expect(f.pendingPointIds, <String>['f-4']);
  });
}

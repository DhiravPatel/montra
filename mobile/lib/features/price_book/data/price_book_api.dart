import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Price Book` tag of the contract: tracked products,
/// their price points (bought, price checks, fuel fill-ups and receipt
/// lines), My inflation, the hint settings and vehicle fuel.
///
/// Creates a retry could duplicate (a product, a price, a fill-up, receipt
/// prices and an inflation snapshot) take an `Idempotency-Key`. Every
/// other change sends the record's displayed `version`, so a change made
/// elsewhere answers `VERSION_CONFLICT` instead of being overwritten. Price
/// Book records belong to their owner only: anyone else's answer
/// `NOT_FOUND`. Every per-unit price and percentage is computed by the
/// server and shown as sent (exact and rounded), never recomputed here.
class PriceBookApi {
  /// Creates the API over [client].
  PriceBookApi(this._client);

  final ApiClient _client;

  /// `GET /price-book/products`: by group, then name (at most 500, not
  /// paged). [status] is `active` (default), `archived` or `all`; [fuel]
  /// `true` keeps fuel products only.
  Future<List<TrackedProduct>> list({
    String? q,
    String? group,
    String? status,
    bool? fuel,
  }) => _client.send(
    ApiEndpoints.priceBookProducts,
    query: <String, Object?>{
      'q': q,
      'group': group,
      'status': status,
      'fuel': fuel?.toString(),
    },
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListTrackedProduct(json).data,
  );

  /// `POST /price-book/products` with an `Idempotency-Key` ([key]).
  Future<TrackedProductDetail> create(
    TrackedProductInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.priceBookProductCreate,
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _decodeDetail,
  );

  /// `GET /price-book/products/{id}`: the product page.
  Future<TrackedProductDetail> get(String id) => _client.send(
    ApiEndpoints.priceBookProductGet,
    pathParameters: <String, String>{'id': id},
    decode: _decodeDetail,
  );

  /// `GET /price-book/products/{id}/points`: every point of a product,
  /// newest first, a page at a time (the product page carries the newest
  /// 200). Pass the page's `nextCursor` as [cursor] for the next one.
  Future<CursorPage<PricePoint>> points(
    String id, {
    String? cursor,
    int limit = 200,
  }) => _client.send(
    ApiEndpoints.priceBookPointsList,
    pathParameters: <String, String>{'id': id},
    query: <String, Object?>{'cursor': cursor, 'limit': limit},
    decode: (Map<String, Object?> json) {
      final EnvelopeListPricePoint envelope = decodeEnvelopeListPricePoint(
        json,
      );
      final bool more = envelope.meta.hasMore ?? true;
      return CursorPage<PricePoint>(
        envelope.data,
        more ? envelope.meta.nextCursor : null,
      );
    },
  );

  /// `PUT /price-book/products/{id}`: replaces the fields and capture rules.
  Future<TrackedProductDetail> update(String id, TrackedProductUpdate input) =>
      _client.send(
        ApiEndpoints.priceBookProductUpdate,
        pathParameters: <String, String>{'id': id},
        body: input.toJson(),
        decode: _decodeDetail,
      );

  /// `POST /price-book/products/{id}/archive`.
  Future<TrackedProductDetail> archive(String id, {required int version}) =>
      _client.send(
        ApiEndpoints.priceBookProductArchive,
        pathParameters: <String, String>{'id': id},
        body: PriceBookVersionBody(version: version).toJson(),
        decode: _decodeDetail,
      );

  /// `POST /price-book/products/{id}/restore`.
  Future<TrackedProductDetail> restore(String id, {required int version}) =>
      _client.send(
        ApiEndpoints.priceBookProductRestore,
        pathParameters: <String, String>{'id': id},
        body: PriceBookVersionBody(version: version).toJson(),
        decode: _decodeDetail,
      );

  /// `POST /price-book/products/{id}/points` with an `Idempotency-Key`: a
  /// price by hand (`kind` seen = a price check) or from a transaction.
  Future<PricePointResult> addPoint(
    String productId,
    PricePointInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.priceBookPointCreate,
    pathParameters: <String, String>{'id': productId},
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopePricePointResult(json).data,
  );

  /// `POST /price-book/products/{id}/fuel-fills` with an `Idempotency-Key`.
  Future<FuelFillResult> addFill(
    String productId,
    FuelFillInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.priceBookFuelFillCreate,
    pathParameters: <String, String>{'id': productId},
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeFuelFillResult(json).data,
  );

  /// `PATCH /price-book/points/{id}`: fields left out keep their value.
  Future<PricePointResult> updatePoint(
    String pointId,
    PricePointUpdate input,
  ) => _client.send(
    ApiEndpoints.priceBookPointUpdate,
    pathParameters: <String, String>{'id': pointId},
    body: input.toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopePricePointResult(json).data,
  );

  /// `DELETE /price-book/points/{id}?version=`: answers the product.
  Future<TrackedProductDetail> deletePoint(
    String pointId, {
    required int version,
  }) => _client.send(
    ApiEndpoints.priceBookPointDelete,
    pathParameters: <String, String>{'id': pointId},
    query: <String, Object?>{'version': version},
    decode: _decodeDetail,
  );

  /// `GET /price-book/receipts/{id}/suggestions`: tracked products found
  /// on a reviewed receipt.
  Future<PriceReceiptSuggestions> receiptSuggestions(String receiptId) =>
      _client.send(
        ApiEndpoints.priceBookReceiptSuggestions,
        pathParameters: <String, String>{'id': receiptId},
        decode: (Map<String, Object?> json) =>
            decodeEnvelopePriceReceiptSuggestions(json).data,
      );

  /// `POST /price-book/receipts/{id}/points` with an `Idempotency-Key`:
  /// the confirmed lines become bought points.
  Future<ReceiptPricePointsResult> addReceiptPoints(
    String receiptId,
    ReceiptPricePointsInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.priceBookReceiptPoints,
    pathParameters: <String, String>{'id': receiptId},
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeReceiptPricePointsResult(json).data,
  );

  /// `GET /price-book/inflation`: My inflation per currency.
  Future<MyInflation> inflation() => _client.send(
    ApiEndpoints.priceBookInflation,
    decode: (Map<String, Object?> json) => decodeEnvelopeMyInflation(json).data,
  );

  /// `PUT /price-book/inflation/benchmarks/{currency}`: an official figure
  /// typed in by hand (version 0 adds one).
  Future<InflationBenchmark> setBenchmark(
    String currency,
    InflationBenchmarkInput input,
  ) => _client.send(
    ApiEndpoints.priceBookBenchmarkSet,
    pathParameters: <String, String>{'currency': currency},
    body: input.toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeInflationBenchmark(json).data,
  );

  /// `DELETE /price-book/inflation/benchmarks/{currency}?version=`.
  Future<void> deleteBenchmark(String currency, {required int version}) =>
      _client.send(
        ApiEndpoints.priceBookBenchmarkDelete,
        pathParameters: <String, String>{'currency': currency},
        query: <String, Object?>{'version': version},
        decode: (Map<String, Object?> json) => decodeEnvelopeEmpty(json).data,
      );

  /// `GET /price-book/inflation/snapshots`: newest first (at most 100).
  Future<List<InflationSnapshot>> snapshots({String? currency}) => _client.send(
    ApiEndpoints.priceBookSnapshots,
    query: <String, Object?>{'currency': currency},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListInflationSnapshot(json).data,
  );

  /// `POST /price-book/inflation/snapshots` with an `Idempotency-Key`.
  Future<InflationSnapshot> saveSnapshot(
    String currency, {
    required String key,
  }) => _client.send(
    ApiEndpoints.priceBookSnapshotCreate,
    body: InflationSnapshotInput(currency: currency).toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeInflationSnapshot(json).data,
  );

  /// `GET /price-book/settings` (version 0 before the first save).
  Future<PriceBookSettings> settings() => _client.send(
    ApiEndpoints.priceBookSettings,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopePriceBookSettings(json).data,
  );

  /// `PUT /price-book/settings`.
  Future<PriceBookSettings> updateSettings(PriceBookSettingsInput input) =>
      _client.send(
        ApiEndpoints.priceBookSettingsUpdate,
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopePriceBookSettings(json).data,
      );

  /// `GET /price-book/vehicles`: Things I Own items that can carry fuel.
  Future<List<FuelVehicle>> vehicles() => _client.send(
    ApiEndpoints.priceBookVehicles,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListFuelVehicle(json).data,
  );

  /// `GET /price-book/vehicles/{id}/fuel`: mileage, cost per km and
  /// monthly spend of one vehicle.
  Future<VehicleFuel> vehicleFuel(String vehicleItemId) => _client.send(
    ApiEndpoints.priceBookVehicleFuel,
    pathParameters: <String, String>{'id': vehicleItemId},
    decode: (Map<String, Object?> json) => decodeEnvelopeVehicleFuel(json).data,
  );

  static TrackedProductDetail _decodeDetail(Map<String, Object?> json) =>
      decodeEnvelopeTrackedProductDetail(json).data;
}

/// The [PriceBookApi] over the shared client.
final Provider<PriceBookApi> priceBookApiProvider = Provider<PriceBookApi>(
  (Ref ref) => PriceBookApi(ref.watch(apiClientProvider)),
);

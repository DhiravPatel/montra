import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Forecast` tag of the contract (WAVE4 §1): the
/// cash-flow forecast, what-ifs, safe to spend, planned items and the
/// forecast settings.
///
/// The forecast is computed by the server on every request; every figure
/// (balances, low days, safe to spend) is shown exactly as sent. A what-if
/// is answered without saving anything. Planned-item creates take an
/// `Idempotency-Key`; every change sends the item's displayed `version`, so
/// a change made elsewhere answers `VERSION_CONFLICT`. Another person's
/// planned item answers `NOT_FOUND`.
class ForecastApi {
  /// Creates the API over [client].
  ForecastApi(this._client);

  final ApiClient _client;

  static Map<String, String> _id(String id) => <String, String>{'id': id};

  static PlannedItem _planned(Map<String, Object?> json) =>
      decodeEnvelopePlannedItem(json).data;

  static CashForecast _forecast(Map<String, Object?> json) =>
      decodeEnvelopeCashForecast(json).data;

  /// `GET /forecast` ([horizonDays] and [includePending] null: the saved
  /// settings).
  Future<CashForecast> forecast({int? horizonDays, bool? includePending}) =>
      _client.send(
        ApiEndpoints.forecastGet,
        query: <String, Object?>{
          'horizon_days': horizonDays,
          'include_pending': includePending?.toString(),
        },
        decode: _forecast,
      );

  /// `POST /forecast/what-if`: the forecast with items switched off and
  /// hypothetical items added. Nothing is saved.
  Future<CashForecast> whatIf(CashForecastWhatIfInput input) => _client.send(
    ApiEndpoints.forecastWhatIf,
    body: input.toJson(),
    decode: _forecast,
  );

  /// `GET /forecast/safe-to-spend` (the dashboard card).
  Future<SafeToSpendSummary> safeToSpend() => _client.send(
    ApiEndpoints.forecastSafeToSpend,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeSafeToSpendSummary(json).data,
  );

  /// `GET /forecast/planned` ([status] open, done or all).
  Future<List<PlannedItem>> planned({String status = 'all'}) => _client.send(
    ApiEndpoints.forecastPlannedList,
    query: <String, Object?>{'status': status},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListPlannedItem(json).data,
  );

  /// `POST /forecast/planned` with an `Idempotency-Key` ([key]).
  Future<PlannedItem> create(PlannedItemInput input, {required String key}) =>
      _client.send(
        ApiEndpoints.forecastPlannedCreate,
        body: input.toJson(),
        headers: <String, String>{Idempotency.header: key},
        decode: _planned,
      );

  /// `GET /forecast/planned/{id}`.
  Future<PlannedItem> get(String id) => _client.send(
    ApiEndpoints.forecastPlannedGet,
    pathParameters: _id(id),
    decode: _planned,
  );

  /// `PATCH /forecast/planned/{id}`: [body] holds only the changed fields
  /// and the shown `version` (see `partial_patch.dart`).
  Future<PlannedItem> update(String id, Map<String, Object?> body) =>
      _client.send(
        ApiEndpoints.forecastPlannedUpdate,
        pathParameters: _id(id),
        body: body,
        decode: _planned,
      );

  /// `POST /forecast/planned/{id}/done`, optionally linked to the
  /// transaction that happened.
  Future<PlannedItem> markDone(
    String id, {
    required int version,
    String? transactionId,
  }) => _client.send(
    ApiEndpoints.forecastPlannedDone,
    pathParameters: _id(id),
    body: PlannedItemDoneInput(
      version: version,
      transactionId: transactionId,
    ).toJson(),
    decode: _planned,
  );

  /// `POST /forecast/planned/{id}/reopen`.
  Future<PlannedItem> reopen(String id, {required int version}) => _client.send(
    ApiEndpoints.forecastPlannedReopen,
    pathParameters: _id(id),
    body: PlannedItemVersionInput(version: version).toJson(),
    decode: _planned,
  );

  /// `DELETE /forecast/planned/{id}?version=`.
  Future<void> remove(String id, {required int version}) => _client.send(
    ApiEndpoints.forecastPlannedRemove,
    pathParameters: _id(id),
    query: <String, Object?>{'version': version},
    decode: (Map<String, Object?> json) {},
  );

  /// `GET /forecast/planned/{id}/link-candidates`.
  Future<List<PlannedItemLinkCandidate>> linkCandidates(String id) =>
      _client.send(
        ApiEndpoints.forecastPlannedLinkCandidates,
        pathParameters: _id(id),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeListPlannedItemLinkCandidate(json).data,
      );

  /// `GET /forecast/settings`.
  Future<CashForecastSettings> settings() => _client.send(
    ApiEndpoints.forecastSettings,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashForecastSettings(json).data,
  );

  /// `PUT /forecast/settings`: `accounts` replaces the whole list; version
  /// 0 before the first save.
  Future<CashForecastSettings> saveSettings(CashForecastSettingsInput input) =>
      _client.send(
        ApiEndpoints.forecastSettingsUpdate,
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeCashForecastSettings(json).data,
      );
}

/// The Forecast API over the signed-in client.
final Provider<ForecastApi> forecastApiProvider = Provider<ForecastApi>(
  (Ref ref) => ForecastApi(ref.watch(apiClientProvider)),
);

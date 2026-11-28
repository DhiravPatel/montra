import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Health check` tag of the contract (WAVE4 §5): the
/// measures with their figures, bands, thresholds, formulas and inputs,
/// the Home card, each measure's history, snapshots (an `Idempotency-Key`;
/// at most one a day) and the versioned settings. Every figure and band is
/// the server's: nothing is added up or judged on the device.
class HealthCheckApi {
  /// Creates the API over [client].
  HealthCheckApi(this._client);

  final ApiClient _client;

  /// `GET /health-check` (opening it counts as opting in to the monthly
  /// snapshot).
  Future<HealthCheck> get() => _client.send(
    ApiEndpoints.healthCheck,
    decode: (Map<String, Object?> json) => decodeEnvelopeHealthCheck(json).data,
  );

  /// `GET /health-check/summary` (the Home card).
  Future<HealthCheckSummary> summary() => _client.send(
    ApiEndpoints.healthCheckSummary,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeHealthCheckSummary(json).data,
  );

  /// `GET /health-check/measures/{key}/history`.
  Future<HealthMeasureHistory> history(String key) => _client.send(
    ApiEndpoints.healthCheckMeasureHistory,
    pathParameters: <String, String>{'key': key},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeHealthMeasureHistory(json).data,
  );

  /// `POST /health-check/snapshots` with an `Idempotency-Key` ([key]).
  Future<HealthSnapshot> saveSnapshot({required String key}) => _client.send(
    ApiEndpoints.healthCheckSnapshotCreate,
    headers: <String, String>{Idempotency.header: key},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeHealthSnapshot(json).data,
  );

  /// `GET /health-check/settings`.
  Future<HealthCheckSettings> settings() => _client.send(
    ApiEndpoints.healthCheckSettings,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeHealthCheckSettings(json).data,
  );

  /// `PUT /health-check/settings` (versioned; lists replace the stored ones).
  Future<HealthCheckSettings> saveSettings(HealthCheckSettingsInput input) =>
      _client.send(
        ApiEndpoints.healthCheckSettingsUpdate,
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeHealthCheckSettings(json).data,
      );
}

/// The Health check API.
final Provider<HealthCheckApi> healthCheckApiProvider =
    Provider<HealthCheckApi>(
      (Ref ref) => HealthCheckApi(ref.watch(apiClientProvider)),
    );

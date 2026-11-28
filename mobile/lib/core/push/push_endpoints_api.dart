import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';

/// Typed calls for push registration: which channels the server can send
/// (`GET /notifications/push-config`) and the account's registered phones
/// and browsers (`/me/push-endpoints`, never their tokens or keys).
class PushEndpointsApi {
  /// Creates the API over [client].
  PushEndpointsApi(this._client);

  final ApiClient _client;

  /// `GET /notifications/push-config`: `fcm.available` says whether this
  /// server holds FCM credentials (phone notifications are registered but
  /// not sent until it does).
  Future<PushConfigDto> config() => _client.send(
    ApiEndpoints.pushConfig,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopePushConfigDto(json).data,
  );

  /// `GET /me/push-endpoints`: the phones and browsers that receive pushes,
  /// newest first. `current_session` marks the one this sign-in registered.
  Future<List<PushEndpointDto>> list() => _client.send(
    ApiEndpoints.listPushEndpoints,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListPushEndpointDto(json).data,
  );

  /// `POST /me/push-endpoints` with `kind: fcm`: registers this device's
  /// [token] for the current session and returns the endpoint id.
  /// [deviceLabel] is the device model plus the app version (no personal
  /// names), clipped to the contract's 120 characters.
  Future<String> register({
    required String token,
    required String deviceLabel,
  }) => _client.send(
    ApiEndpoints.registerPushEndpoint,
    body: PushEndpointInput(
      kind: PushEndpointInputKind.fcm,
      token: token,
      deviceLabel: deviceLabel.length > PushEndpointInput.deviceLabelMaxLength
          ? deviceLabel.substring(0, PushEndpointInput.deviceLabelMaxLength)
          : deviceLabel,
    ).toJson(),
    decode: (Map<String, Object?> json) {
      final String? id = decodeEnvelopeMapStringUuid(json).data['id'];
      if (id == null || id.isEmpty) {
        throw const FormatException('push endpoint id missing');
      }
      return id;
    },
  );

  /// `DELETE /me/push-endpoints/{endpointId}`.
  Future<void> remove(String id) => _client.send(
    ApiEndpoints.deletePushEndpoint,
    pathParameters: <String, String>{'endpointId': id},
    decode: decodeEnvelopeEmpty,
  );
}

/// Push endpoint calls. Overridden in tests.
final Provider<PushEndpointsApi> pushEndpointsApiProvider =
    Provider<PushEndpointsApi>(
      (Ref ref) => PushEndpointsApi(ref.watch(apiClientProvider)),
    );

/// The account's registered phones and browsers (`GET /me/push-endpoints`).
/// Invalidate after registering or removing one.
final FutureProvider<List<PushEndpointDto>> pushEndpointsProvider =
    FutureProvider.autoDispose<List<PushEndpointDto>>((Ref ref) {
      ref.watch(currentUserIdProvider);
      return ref.read(pushEndpointsApiProvider).list();
    });

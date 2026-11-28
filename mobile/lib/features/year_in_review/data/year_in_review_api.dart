import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Year in Review` tag of the contract: the periods
/// that can be recapped (calendar years, financial years and months), one
/// period's recap and the recap settings.
///
/// Recaps are computed by the server from the person's own records;
/// nothing is estimated and currencies are never added together. A period
/// that has not opened yet answers `recap_not_available` (with its
/// `available_from` date). Settings send the displayed `version` (0 before
/// the first save), so a change made elsewhere answers `VERSION_CONFLICT`.
class YearInReviewApi {
  /// Creates the API over [client].
  YearInReviewApi(this._client);

  final ApiClient _client;

  /// `GET /year-in-review`: the periods, the one to lead with, whether the
  /// dashboard card shows and the settings.
  Future<YearReviewOverview> overview() => _client.send(
    ApiEndpoints.yearReviewOverview,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeYearReviewOverview(json).data,
  );

  /// `GET /year-in-review/recaps/{period}`; [period] is a period key
  /// (`2025`, `FY2025` or `2025-10`).
  Future<YearReviewRecap> recap(String period) => _client.send(
    ApiEndpoints.yearReviewRecap,
    pathParameters: <String, String>{'period': period},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeYearReviewRecap(json).data,
  );

  /// `PUT /year-in-review/settings`.
  Future<YearReviewSettings> updateSettings(YearReviewSettingsInput input) =>
      _client.send(
        ApiEndpoints.yearReviewSettingsUpdate,
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeYearReviewSettings(json).data,
      );
}

/// The [YearInReviewApi] over the shared client.
final Provider<YearInReviewApi> yearInReviewApiProvider =
    Provider<YearInReviewApi>(
      (Ref ref) => YearInReviewApi(ref.watch(apiClientProvider)),
    );

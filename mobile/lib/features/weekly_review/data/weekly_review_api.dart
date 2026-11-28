import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Weekly Review` tag of the contract (WAVE4 §6).
///
/// Every task count, the streak and the week in numbers are computed by
/// the server from the person's own records on each request and shown
/// exactly as sent. Finishing takes an `Idempotency-Key`; the note and the
/// settings send the shown `version`, so a change made elsewhere answers
/// `VERSION_CONFLICT`. Another person's review answers `NOT_FOUND`.
class WeeklyReviewApi {
  /// Creates the API over [client].
  WeeklyReviewApi(this._client);

  final ApiClient _client;

  static WeeklyReview _review(Map<String, Object?> json) =>
      decodeEnvelopeWeeklyReview(json).data;

  static WeeklyReviewRecord _record(Map<String, Object?> json) =>
      decodeEnvelopeWeeklyReviewRecord(json).data;

  /// `GET /weekly-review`: this week's tasks, streak and numbers.
  Future<WeeklyReview> current() =>
      _client.send(ApiEndpoints.weeklyReview, decode: _review);

  /// `GET /weekly-review/summary` (the Home card).
  Future<WeeklyReviewSummary> summary() => _client.send(
    ApiEndpoints.weeklyReviewSummary,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeWeeklyReviewSummary(json).data,
  );

  /// `POST /weekly-review/tasks/{code}/skip` ([skip] true) or `/unskip`
  /// for the week starting [weekStart].
  Future<WeeklyReview> setSkip(
    String code, {
    required String weekStart,
    required bool skip,
  }) => _client.send(
    skip
        ? ApiEndpoints.weeklyReviewTaskSkip
        : ApiEndpoints.weeklyReviewTaskUnskip,
    pathParameters: <String, String>{'code': code},
    body: WeeklyReviewTaskInput(weekStart: weekStart).toJson(),
    decode: _review,
  );

  /// `POST /weekly-review/finish` with an `Idempotency-Key` ([key]).
  Future<WeeklyReviewRecord> finish(
    WeeklyReviewFinishInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.weeklyReviewFinish,
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _record,
  );

  /// `GET /weekly-review/history`: one page, newest week first.
  Future<CursorPage<WeeklyReviewListItem>> history({String? cursor}) =>
      _client.send(
        ApiEndpoints.weeklyReviewHistory,
        query: <String, Object?>{'cursor': cursor},
        decode: (Map<String, Object?> json) {
          final EnvelopeListWeeklyReviewListItem envelope =
              decodeEnvelopeListWeeklyReviewListItem(json);
          final bool more =
              envelope.meta.hasMore ?? envelope.meta.nextCursor != null;
          return CursorPage<WeeklyReviewListItem>(
            envelope.data,
            more ? envelope.meta.nextCursor : null,
          );
        },
      );

  /// `GET /weekly-review/history/{id}` with that week's numbers.
  Future<WeeklyReviewRecord> record(String id) => _client.send(
    ApiEndpoints.weeklyReviewRecord,
    pathParameters: <String, String>{'id': id},
    decode: _record,
  );

  /// `PATCH /weekly-review/history/{id}`: the note ("" removes it).
  Future<WeeklyReviewRecord> updateNote(
    String id, {
    required String note,
    required int version,
  }) => _client.send(
    ApiEndpoints.weeklyReviewNoteUpdate,
    pathParameters: <String, String>{'id': id},
    body: WeeklyReviewNoteInput(note: note, version: version).toJson(),
    decode: _record,
  );

  /// `GET /weekly-review/settings`.
  Future<WeeklyReviewSettings> settings() => _client.send(
    ApiEndpoints.weeklyReviewSettings,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeWeeklyReviewSettings(json).data,
  );

  /// `PUT /weekly-review/settings`.
  Future<WeeklyReviewSettings> saveSettings(WeeklyReviewSettingsInput input) =>
      _client.send(
        ApiEndpoints.weeklyReviewSettingsUpdate,
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeWeeklyReviewSettings(json).data,
      );
}

/// The Weekly Review API over the signed-in client.
final Provider<WeeklyReviewApi> weeklyReviewApiProvider =
    Provider<WeeklyReviewApi>(
      (Ref ref) => WeeklyReviewApi(ref.watch(apiClientProvider)),
    );

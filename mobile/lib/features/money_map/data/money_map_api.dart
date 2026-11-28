import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/api/interceptors/auth_interceptor.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/files/file_export.dart';

/// Typed calls for the `Money Map` tag of the contract: the owner's map
/// (sections, entries, the letter, release rules, trusted contacts,
/// requests and the access log) and the contact side ("People who trust
/// you", requests and the read-only copies).
///
/// Creates a retry could duplicate (an entry, a contact, a request) take an
/// `Idempotency-Key`. Changes send the displayed `version`, so a change made
/// elsewhere answers `VERSION_CONFLICT`. Sensitive actions (release rules,
/// adding, changing or removing contacts, sharing now and denying a
/// request) answer `REAUTH_REQUIRED` until the user re-authenticates; the
/// screens run them through `runWithReauth`. Anything that is not the
/// caller's answers `NOT_FOUND`. Map content is never logged.
class MoneyMapApi {
  /// Creates the API over [client]; [dio] serves the PDF copy, which is not
  /// a JSON envelope.
  MoneyMapApi(this._client, this._dio);

  final ApiClient _client;
  final Dio _dio;

  static Map<String, String> _id(String id) => <String, String>{'id': id};

  static MoneyMapHome _home(Map<String, Object?> json) =>
      decodeEnvelopeMoneyMapHome(json).data;

  static Map<String, String> _key(String key) => <String, String>{
    Idempotency.header: key,
  };

  // ------------------------------------------------------------- owner

  /// `GET /money-map`: the home screen (`started` is false before Start).
  Future<MoneyMapHome> home() =>
      _client.send(ApiEndpoints.moneyMapGet, decode: _home);

  /// `POST /money-map/start`.
  Future<MoneyMapHome> start() =>
      _client.send(ApiEndpoints.moneyMapStart, decode: _home);

  /// `GET /money-map/sections/{section}`.
  Future<MoneyMapSection> section(String section) => _client.send(
    ApiEndpoints.moneyMapSection,
    pathParameters: <String, String>{'section': section},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeMoneyMapSection(json).data,
  );

  /// `PATCH /money-map/sections/{section}`: relevant or not.
  Future<MoneyMapHome> setRelevant(
    String section, {
    required bool relevant,
    required int version,
  }) => _client.send(
    ApiEndpoints.moneyMapSectionUpdate,
    pathParameters: <String, String>{'section': section},
    body: MoneyMapSectionUpdate(relevant: relevant, version: version).toJson(),
    decode: _home,
  );

  /// `GET /money-map/letter`.
  Future<MoneyMapLetter> letter() => _client.send(
    ApiEndpoints.moneyMapLetter,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeMoneyMapLetter(json).data,
  );

  /// `PUT /money-map/letter` (empty removes it).
  Future<MoneyMapHome> setLetter(String letter, {required int version}) =>
      _client.send(
        ApiEndpoints.moneyMapLetterUpdate,
        body: MoneyMapLetterInput(letter: letter, version: version).toJson(),
        decode: _home,
      );

  /// `POST /money-map/review`.
  Future<MoneyMapHome> review({required int version}) => _client.send(
    ApiEndpoints.moneyMapReview,
    body: MoneyMapVersionInput(version: version).toJson(),
    decode: _home,
  );

  /// `POST /money-map/check-in` ("I'm here").
  Future<MoneyMapHome> checkIn() =>
      _client.send(ApiEndpoints.moneyMapCheckIn, decode: _home);

  /// `GET /money-map/sources?section=`: what a section can pull.
  Future<List<MoneyMapSourceOption>> sources(String section) => _client.send(
    ApiEndpoints.moneyMapSources,
    query: <String, Object?>{'section': section},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListMoneyMapSourceOption(json).data,
  );

  /// `POST /money-map/entries` with an `Idempotency-Key` ([key]).
  Future<MoneyMapEntry> createEntry(
    MoneyMapEntryInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.moneyMapEntryCreate,
    body: input.toJson(),
    headers: _key(key),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeMoneyMapEntry(json).data,
  );

  /// `PATCH /money-map/entries/{id}`: replaces its fields.
  Future<MoneyMapEntry> updateEntry(String id, MoneyMapEntryPatch patch) =>
      _client.send(
        ApiEndpoints.moneyMapEntryUpdate,
        pathParameters: _id(id),
        body: patch.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeMoneyMapEntry(json).data,
      );

  /// `DELETE /money-map/entries/{id}?version=`.
  Future<void> deleteEntry(String id, {required int version}) => _client.send(
    ApiEndpoints.moneyMapEntryDelete,
    pathParameters: _id(id),
    query: <String, Object?>{'version': version},
    decode: decodeEnvelopeEmpty,
  );

  /// `PUT /money-map/release-settings` (re-authentication required).
  Future<MoneyMapHome> saveRules(MoneyMapRulesInput input) => _client.send(
    ApiEndpoints.moneyMapReleaseSettings,
    body: input.toJson(),
    decode: _home,
  );

  /// `POST /money-map/contacts` (re-authentication required).
  Future<MoneyMapContact> addContact(
    MoneyMapContactInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.moneyMapContactCreate,
    body: input.toJson(),
    headers: _key(key),
    decode: _contact,
  );

  /// `PATCH /money-map/contacts/{id}` (re-authentication required).
  Future<MoneyMapContact> updateContact(
    String id,
    MoneyMapContactPatch patch,
  ) => _client.send(
    ApiEndpoints.moneyMapContactUpdate,
    pathParameters: _id(id),
    body: patch.toJson(),
    decode: _contact,
  );

  /// `DELETE /money-map/contacts/{id}?version=` (re-authentication
  /// required).
  Future<void> removeContact(String id, {required int version}) => _client.send(
    ApiEndpoints.moneyMapContactRemove,
    pathParameters: _id(id),
    query: <String, Object?>{'version': version},
    decode: decodeEnvelopeEmpty,
  );

  /// `GET /money-map/contacts/{id}/preview`: exactly what they would see.
  Future<MoneyMapDocument> preview(String id) => _client.send(
    ApiEndpoints.moneyMapContactPreview,
    pathParameters: _id(id),
    decode: _document,
  );

  /// `POST /money-map/contacts/{id}/share` (re-authentication required).
  Future<MoneyMapContact> share(String id) => _client.send(
    ApiEndpoints.moneyMapContactShare,
    pathParameters: _id(id),
    decode: _contact,
  );

  /// `DELETE /money-map/contacts/{id}/share`: access ends at once.
  Future<MoneyMapContact> unshare(String id) => _client.send(
    ApiEndpoints.moneyMapContactUnshare,
    pathParameters: _id(id),
    decode: _contact,
  );

  /// `POST /money-map/requests/{id}/deny` (re-authentication required).
  Future<MoneyMapHome> deny(String requestId) => _client.send(
    ApiEndpoints.moneyMapRequestDeny,
    pathParameters: _id(requestId),
    decode: _home,
  );

  /// `POST /money-map/revoke`: revokes a release.
  Future<MoneyMapHome> revoke({required int version}) => _client.send(
    ApiEndpoints.moneyMapRevoke,
    body: MoneyMapVersionInput(version: version).toJson(),
    decode: _home,
  );

  /// `GET /money-map/access-log`, newest first.
  Future<List<MoneyMapAccessEntry>> accessLog({int limit = 100}) =>
      _client.send(
        ApiEndpoints.moneyMapAccessLog,
        query: <String, Object?>{'limit': limit},
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeListMoneyMapAccessEntry(json).data,
      );

  // ----------------------------------------------------------- contact

  /// `GET /money-map/trusted`: people who trust the caller.
  Future<List<MoneyMapTrustedPerson>> trusted() => _client.send(
    ApiEndpoints.moneyMapTrusted,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListMoneyMapTrustedPerson(json).data,
  );

  /// `POST /money-map/trusted/{id}/accept` or `/decline`.
  Future<MoneyMapTrustedPerson> respond(
    String contactId, {
    required bool accept,
    required int version,
  }) => _client.send(
    accept
        ? ApiEndpoints.moneyMapTrustedAccept
        : ApiEndpoints.moneyMapTrustedDecline,
    pathParameters: _id(contactId),
    body: MoneyMapTrustedResponse(version: version).toJson(),
    decode: _trusted,
  );

  /// `POST /money-map/trusted/{id}/request` with an `Idempotency-Key`.
  Future<MoneyMapTrustedPerson> request(
    String contactId, {
    String? note,
    required String key,
  }) => _client.send(
    ApiEndpoints.moneyMapTrustedRequest,
    pathParameters: _id(contactId),
    body: MoneyMapAccessRequest(note: note).toJson(),
    headers: _key(key),
    decode: _trusted,
  );

  /// `GET /money-map/snapshots/{id}`: a copy shared with the caller
  /// (logged as a view).
  Future<MoneyMapDocument> snapshot(String id) => _client.send(
    ApiEndpoints.moneyMapSnapshot,
    pathParameters: _id(id),
    decode: _document,
  );

  /// `GET /money-map/snapshots/{id}/pdf`: the watermarked PDF, streamed in
  /// the response (no link; logged as a download). Read through [Dio]
  /// directly with the same auth and error handling as [ApiClient.send].
  Future<DownloadedFile> snapshotPdf(String id) async {
    const ApiEndpoint endpoint = ApiEndpoints.moneyMapSnapshotPdf;
    final Response<List<int>> response;
    try {
      response = await _dio.request<List<int>>(
        endpoint.resolve(_id(id)),
        options: Options(
          method: endpoint.method,
          responseType: ResponseType.bytes,
          headers: <String, Object?>{Headers.acceptHeader: 'application/pdf'},
          extra: <String, Object?>{
            AuthExtras.requiresAuth: endpoint.requiresAuth,
            AuthExtras.endpoint: endpoint.path,
          },
        ),
      );
    } on DioException catch (error) {
      throw ApiException.fromDio(_jsonErrorBody(error));
    }
    final List<int>? data = response.data;
    if (data == null) {
      throw ApiException.invalidResponse(
        statusCode: response.statusCode,
        requestId: response.headers.value('x-request-id'),
      );
    }
    return DownloadedFile(
      name:
          pdfFileName(response.headers.value('content-disposition')) ??
          'money-map.pdf',
      bytes: data is Uint8List ? data : Uint8List.fromList(data),
      mimeType: 'application/pdf',
    );
  }

  static DioException _jsonErrorBody(DioException error) {
    final Response<Object?>? response = error.response;
    final Object? data = response?.data;
    if (response == null || data is! List<int>) {
      return error;
    }
    try {
      return error.copyWith(
        response: Response<Object?>(
          requestOptions: response.requestOptions,
          data: jsonDecode(utf8.decode(data)),
          statusCode: response.statusCode,
          headers: response.headers,
        ),
      );
    } on FormatException {
      return error;
    }
  }

  static MoneyMapContact _contact(Map<String, Object?> json) =>
      decodeEnvelopeMoneyMapContact(json).data;

  static MoneyMapDocument _document(Map<String, Object?> json) =>
      decodeEnvelopeMoneyMapDocument(json).data;

  static MoneyMapTrustedPerson _trusted(Map<String, Object?> json) =>
      decodeEnvelopeMoneyMapTrustedPerson(json).data;
}

/// The file name in a `Content-Disposition` header, if any.
String? pdfFileName(String? contentDisposition) {
  if (contentDisposition == null) {
    return null;
  }
  final Match? m = RegExp(r'filename="?([^";]+)"?')
      .firstMatch(contentDisposition);
  final String? name = m?.group(1)?.trim();
  return name == null || name.isEmpty ? null : name;
}

/// The [MoneyMapApi] over the shared client.
final Provider<MoneyMapApi> moneyMapApiProvider = Provider<MoneyMapApi>(
  (Ref ref) =>
      MoneyMapApi(ref.watch(apiClientProvider), ref.watch(apiDioProvider)),
);

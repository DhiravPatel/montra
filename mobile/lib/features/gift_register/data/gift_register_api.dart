import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/api/interceptors/auth_interceptor.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/files/file_export.dart';

/// Typed calls for the `Gift Register` tag of the contract: the private
/// Shagun & Gift Register.
///
/// Every create takes an `Idempotency-Key` (a retry after a lost connection
/// never adds a second envelope, gift or event). Every edit sends the
/// displayed `version`, so a change made elsewhere (by the co-editor, for
/// example) answers `VERSION_CONFLICT` instead of being overwritten.
/// Anything outside a register the user owns or co-edits answers
/// `NOT_FOUND`. Lists default to the user's own register; [registerId]
/// addresses the one they co-edit.
class GiftRegisterApi {
  /// Creates the API over [client]; [dio] serves the CSV/PDF export, which
  /// is not a JSON envelope.
  GiftRegisterApi(this._client, this._dio);

  final ApiClient _client;
  final Dio _dio;

  /// Items per page.
  static const int pageSize = 50;

  static Map<String, String> _id(String id) => <String, String>{'id': id};

  static Map<String, String> _key(String key) => <String, String>{
    Idempotency.header: key,
  };

  // Registers and settings.

  /// `GET /gift-register/registers`: the user's own register (created on
  /// first use) and the one they co-edit, if any.
  Future<List<GiftRegisterSummary>> registers() => _client.send(
    ApiEndpoints.giftRegisters,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListGiftRegisterSummary(json).data,
  );

  /// `GET /gift-register`: settings of a register.
  Future<GiftRegister> settings({String? registerId}) => _client.send(
    ApiEndpoints.giftRegisterGet,
    query: <String, Object?>{'register_id': registerId},
    decode: _register,
  );

  /// `PATCH /gift-register`.
  Future<GiftRegister> updateSettings(GiftRegisterPatch patch) => _client.send(
    ApiEndpoints.giftRegisterUpdate,
    body: patch.toJson(),
    decode: _register,
  );

  /// `PUT /gift-register/co-editor`: invites one friend to co-edit the
  /// user's own register. The answer carries the pending
  /// `invitation`; they see nothing of the register until they accept.
  /// Inviting the person already invited answers the register unchanged.
  Future<GiftRegister> setCoEditor(GiftCoEditorInput input) => _client.send(
    ApiEndpoints.giftCoEditorSet,
    body: input.toJson(),
    decode: _register,
  );

  /// `DELETE /gift-register/co-editor`: their access ends at once.
  Future<GiftRegister> removeCoEditor({required int version}) => _client.send(
    ApiEndpoints.giftCoEditorRemove,
    query: <String, Object?>{'version': version},
    decode: _register,
  );

  /// `DELETE /gift-register/co-editor/invitation`: the owner withdraws the
  /// pending invitation (`NOT_FOUND` when it was answered meanwhile).
  Future<GiftRegister> cancelInvitation({required int version}) => _client.send(
    ApiEndpoints.giftCoEditorInvitationCancel,
    query: <String, Object?>{'version': version},
    decode: _register,
  );

  /// `POST /gift-register/registers/{id}/leave`: the co-editor leaves; their
  /// access ends with this request.
  Future<void> leave(String registerId) async {
    await _client.send(
      ApiEndpoints.giftRegisterLeave,
      pathParameters: _id(registerId),
      decode: decodeEnvelopeEmpty,
    );
  }

  // Co-editor invitations addressed to the user.

  /// `GET /gift-register/invitations`: pending invitations to co-edit
  /// someone's register (the inbox), newest first.
  Future<List<GiftInvitation>> invitations() => _client.send(
    ApiEndpoints.giftInvitations,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListGiftInvitation(json).data,
  );

  /// `POST /gift-register/invitations/{id}/accept`: the user becomes the
  /// register's co-editor (the answer is that register).
  Future<GiftRegister> acceptInvitation(String id) => _client.send(
    ApiEndpoints.giftInvitationAccept,
    pathParameters: _id(id),
    decode: _register,
  );

  /// `POST /gift-register/invitations/{id}/decline`: nothing is shared.
  Future<void> declineInvitation(String id) async {
    await _client.send(
      ApiEndpoints.giftInvitationDecline,
      pathParameters: _id(id),
      decode: decodeEnvelopeEmpty,
    );
  }

  // Families.

  /// One page of `GET /gift-register/families`.
  Future<CursorPage<GiftFamily>> families({
    String? registerId,
    String? query,
    String? status,
    String? cursor,
    int limit = pageSize,
  }) => _client.send(
    ApiEndpoints.giftFamilies,
    query: <String, Object?>{
      'register_id': registerId,
      'q': query,
      'status': status,
      'cursor': cursor,
      'limit': limit,
    },
    decode: (Map<String, Object?> json) {
      final EnvelopeListGiftFamily e = decodeEnvelopeListGiftFamily(json);
      return CursorPage<GiftFamily>(e.data, e.meta.nextCursor);
    },
  );

  /// `POST /gift-register/families` with an `Idempotency-Key`.
  Future<GiftFamilyDetail> createFamily(
    GiftFamilyInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.giftFamilyCreate,
    body: input.toJson(),
    headers: _key(key),
    decode: _family,
  );

  /// `GET /gift-register/families/{id}` with its history both ways.
  Future<GiftFamilyDetail> family(String id) => _client.send(
    ApiEndpoints.giftFamilyGet,
    pathParameters: _id(id),
    decode: _family,
  );

  /// `PATCH /gift-register/families/{id}`.
  Future<GiftFamilyDetail> updateFamily(String id, GiftFamilyPatch patch) =>
      _client.send(
        ApiEndpoints.giftFamilyUpdate,
        pathParameters: _id(id),
        body: patch.toJson(),
        decode: _family,
      );

  /// `POST /gift-register/families/{id}/archive` (or `/unarchive`).
  Future<GiftFamilyDetail> setArchived(
    String id, {
    required bool archived,
    required int version,
  }) => _client.send(
    archived
        ? ApiEndpoints.giftFamilyArchive
        : ApiEndpoints.giftFamilyUnarchive,
    pathParameters: _id(id),
    body: VersionInput(version: version).toJson(),
    decode: _family,
  );

  /// `DELETE /gift-register/families/{id}`: only a card without gifts.
  Future<void> deleteFamily(String id, {required int version}) async {
    await _client.send(
      ApiEndpoints.giftFamilyDelete,
      pathParameters: _id(id),
      query: <String, Object?>{'version': version},
      decode: decodeEnvelopeEmpty,
    );
  }

  // Events.

  /// One page of `GET /gift-register/events` ([tab] `upcoming`, `past` or
  /// `all`).
  Future<CursorPage<GiftEvent>> events({
    String? registerId,
    String tab = 'upcoming',
    String? side,
    String? cursor,
    int limit = pageSize,
  }) => _client.send(
    ApiEndpoints.giftEvents,
    query: <String, Object?>{
      'register_id': registerId,
      'tab': tab,
      'side': side,
      'cursor': cursor,
      'limit': limit,
    },
    decode: (Map<String, Object?> json) {
      final EnvelopeListGiftEvent e = decodeEnvelopeListGiftEvent(json);
      return CursorPage<GiftEvent>(e.data, e.meta.nextCursor);
    },
  );

  /// `POST /gift-register/events` with an `Idempotency-Key`.
  Future<GiftEventDetail> createEvent(
    GiftEventInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.giftEventCreate,
    body: input.toJson(),
    headers: _key(key),
    decode: _event,
  );

  /// `GET /gift-register/events/{id}`: the event page.
  Future<GiftEventDetail> event(String id) => _client.send(
    ApiEndpoints.giftEventGet,
    pathParameters: _id(id),
    decode: _event,
  );

  /// `PATCH /gift-register/events/{id}`.
  Future<GiftEventDetail> updateEvent(String id, GiftEventPatch patch) =>
      _client.send(
        ApiEndpoints.giftEventUpdate,
        pathParameters: _id(id),
        body: patch.toJson(),
        decode: _event,
      );

  /// `DELETE /gift-register/events/{id}`: only without gifts.
  Future<void> deleteEvent(String id, {required int version}) async {
    await _client.send(
      ApiEndpoints.giftEventDelete,
      pathParameters: _id(id),
      query: <String, Object?>{'version': version},
      decode: decodeEnvelopeEmpty,
    );
  }

  /// `POST /gift-register/events/{id}/mark-given` with an
  /// `Idempotency-Key` (the amount defaults to the planned amount).
  Future<GiftEventDetail> markGiven(
    String id,
    GiftMarkGivenInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.giftEventMarkGiven,
    pathParameters: _id(id),
    body: input.toJson(),
    headers: _key(key),
    decode: _event,
  );

  // Envelope counting.

  /// `GET /gift-register/events/{id}/envelopes`.
  Future<GiftEnvelopeSession> envelopes(String eventId) => _client.send(
    ApiEndpoints.giftEnvelopes,
    pathParameters: _id(eventId),
    decode: _session,
  );

  /// `POST /gift-register/events/{id}/envelopes` with an
  /// `Idempotency-Key`: one envelope, answered with the running totals.
  Future<GiftEnvelopeEntryResult> addEnvelope(
    String eventId,
    GiftEnvelopeInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.giftEnvelopeAdd,
    pathParameters: _id(eventId),
    body: input.toJson(),
    headers: _key(key),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeGiftEnvelopeEntryResult(json).data,
  );

  /// `POST /gift-register/events/{id}/envelopes/count` with an
  /// `Idempotency-Key`: entries vs the cash counted.
  Future<GiftEnvelopeSession> count(
    String eventId,
    GiftCountInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.giftEnvelopeCount,
    pathParameters: _id(eventId),
    body: input.toJson(),
    headers: _key(key),
    decode: _session,
  );

  /// `POST /gift-register/events/{id}/envelopes/deposit` with an
  /// `Idempotency-Key`.
  Future<GiftEnvelopeSession> deposit(
    String eventId,
    GiftDepositInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.giftEnvelopeDeposit,
    pathParameters: _id(eventId),
    body: input.toJson(),
    headers: _key(key),
    decode: _session,
  );

  /// `GET /cash-denominations?currency=`: the notes and coins of
  /// [currency] (the user's hidden and added ones applied), for counting
  /// the envelope cash with the denomination counter.
  Future<CashDenominationSetDto> denominations(String currency) => _client.send(
    ApiEndpoints.cashDenominationsGet,
    query: <String, Object?>{'currency': currency},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeCashDenominationSetDto(json).data,
  );

  // Gifts.

  /// One page of `GET /gift-register/gifts`, newest first. [status]
  /// `active` or `voided` narrows it (default: all, voided gifts marked).
  Future<CursorPage<Gift>> gifts({
    String? registerId,
    String? familyId,
    String? eventId,
    String? direction,
    String? status,
    String? cursor,
    int limit = pageSize,
  }) => _client.send(
    ApiEndpoints.giftsList,
    query: <String, Object?>{
      'register_id': registerId,
      'family_id': familyId,
      'event_id': eventId,
      'direction': direction,
      'status': status,
      'cursor': cursor,
      'limit': limit,
    },
    decode: (Map<String, Object?> json) {
      final EnvelopeListGift e = decodeEnvelopeListGift(json);
      return CursorPage<Gift>(e.data, e.meta.nextCursor);
    },
  );

  /// `POST /gift-register/gifts` with an `Idempotency-Key`.
  Future<Gift> createGift(GiftInput input, {required String key}) =>
      _client.send(
        ApiEndpoints.giftCreate,
        body: input.toJson(),
        headers: _key(key),
        decode: _gift,
      );

  /// `GET /gift-register/gifts/{id}`.
  Future<Gift> gift(String id) => _client.send(
    ApiEndpoints.giftGet,
    pathParameters: _id(id),
    decode: _gift,
  );

  /// `PATCH /gift-register/gifts/{id}` (only the fields sent change; a
  /// voided gift answers `gift_voided`).
  Future<Gift> updateGift(String id, GiftPatch patch) => _client.send(
    ApiEndpoints.giftUpdate,
    pathParameters: _id(id),
    body: patch.toJson(),
    decode: _gift,
  );

  /// `POST /gift-register/gifts/{id}/void`: a gift entered by mistake stays
  /// in the history, marked voided with the optional reason, and counts
  /// nowhere. Gifts are never deleted.
  Future<Gift> voidGift(String id, GiftVoidInput input) => _client.send(
    ApiEndpoints.giftVoid,
    pathParameters: _id(id),
    body: input.toJson(),
    decode: _gift,
  );

  /// `POST /gift-register/gifts/{id}/restore`: a voided gift counts again.
  Future<Gift> restoreGift(String id, {required int version}) => _client.send(
    ApiEndpoints.giftRestore,
    pathParameters: _id(id),
    body: VersionInput(version: version).toJson(),
    decode: _gift,
  );

  // Transactions a gift can link.

  /// One page of the user's own transactions (`GET /transactions`) of
  /// [type] (`expense` for a gift given, `income` for a gift received) in
  /// [currency], deleted ones left out, newest first; [query] searches the
  /// description, notes and merchant.
  Future<CursorPage<TransactionDto>> linkableTransactions({
    required String type,
    required String currency,
    String? query,
    String? cursor,
    int limit = pageSize,
  }) => _client.send(
    ApiEndpoints.listTransactions,
    query: <String, Object?>{
      'type': <String>[type],
      'currency': currency,
      'status': 'active',
      'q': query,
      'include_shared': false,
      'cursor': cursor,
      'limit': limit,
    },
    decode: (Map<String, Object?> json) {
      final EnvelopeListTransactionDto e = decodeEnvelopeListTransactionDto(
        json,
      );
      return CursorPage<TransactionDto>(e.data, e.meta.nextCursor);
    },
  );

  // Seasons.

  /// `GET /gift-register/seasons`.
  Future<List<GiftSeason>> seasons({String? registerId}) => _client.send(
    ApiEndpoints.giftSeasons,
    query: <String, Object?>{'register_id': registerId},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListGiftSeason(json).data,
  );

  /// `POST /gift-register/seasons` with an `Idempotency-Key`.
  Future<GiftSeason> createSeason(
    GiftSeasonInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.giftSeasonCreate,
    body: input.toJson(),
    headers: _key(key),
    decode: _season,
  );

  /// `GET /gift-register/seasons/{id}`.
  Future<GiftSeason> season(String id) => _client.send(
    ApiEndpoints.giftSeasonGet,
    pathParameters: _id(id),
    decode: _season,
  );

  /// `PATCH /gift-register/seasons/{id}`.
  Future<GiftSeason> updateSeason(String id, GiftSeasonPatch patch) =>
      _client.send(
        ApiEndpoints.giftSeasonUpdate,
        pathParameters: _id(id),
        body: patch.toJson(),
        decode: _season,
      );

  /// `DELETE /gift-register/seasons/{id}`.
  Future<void> deleteSeason(String id, {required int version}) async {
    await _client.send(
      ApiEndpoints.giftSeasonDelete,
      pathParameters: _id(id),
      query: <String, Object?>{'version': version},
      decode: decodeEnvelopeEmpty,
    );
  }

  // Suggestion, upcoming and export.

  /// `GET /gift-register/suggestion` for [familyId].
  Future<GiftSuggestion> suggestion({
    required String familyId,
    String? currency,
  }) => _client.send(
    ApiEndpoints.giftSuggestion,
    query: <String, Object?>{'family_id': familyId, 'currency': currency},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeGiftSuggestion(json).data,
  );

  /// `GET /gift-register/upcoming` (the `gift_events` Home widget).
  Future<GiftUpcoming> upcoming({int days = 30, int limit = 5}) => _client.send(
    ApiEndpoints.giftUpcoming,
    query: <String, Object?>{'days': days, 'limit': limit},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeGiftUpcoming(json).data,
  );

  /// `GET /gift-register/export` as CSV or PDF ([format] `csv` or `pdf`),
  /// for the whole register or one event; read through [Dio] directly
  /// with the same auth and error handling as [ApiClient.send].
  Future<DownloadedFile> export({
    required String format,
    String? registerId,
    String? eventId,
  }) async {
    const ApiEndpoint endpoint = ApiEndpoints.giftExport;
    final Response<List<int>> response;
    try {
      response = await _dio.request<List<int>>(
        endpoint.resolve(),
        queryParameters: ApiClient.encodeQuery(<String, Object?>{
          'format': format,
          'register_id': registerId,
          'event_id': eventId,
        }),
        options: Options(
          method: endpoint.method,
          responseType: ResponseType.bytes,
          headers: <String, Object?>{
            Headers.acceptHeader: format == 'pdf'
                ? 'application/pdf'
                : 'text/csv',
          },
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
          fileNameOf(response.headers.value('content-disposition')) ??
          'gift-register.$format',
      bytes: data is Uint8List ? data : Uint8List.fromList(data),
      mimeType: format == 'pdf' ? 'application/pdf' : 'text/csv',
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

  static GiftRegister _register(Map<String, Object?> json) =>
      decodeEnvelopeGiftRegister(json).data;

  static GiftFamilyDetail _family(Map<String, Object?> json) =>
      decodeEnvelopeGiftFamilyDetail(json).data;

  static GiftEventDetail _event(Map<String, Object?> json) =>
      decodeEnvelopeGiftEventDetail(json).data;

  static GiftEnvelopeSession _session(Map<String, Object?> json) =>
      decodeEnvelopeGiftEnvelopeSession(json).data;

  static Gift _gift(Map<String, Object?> json) => decodeEnvelopeGift(json).data;

  static GiftSeason _season(Map<String, Object?> json) =>
      decodeEnvelopeGiftSeason(json).data;
}

/// The file name in a `Content-Disposition` header, if any.
String? fileNameOf(String? contentDisposition) {
  if (contentDisposition == null) {
    return null;
  }
  final Match? m = RegExp(r'filename="?([^";]+)"?')
      .firstMatch(contentDisposition);
  final String? name = m?.group(1)?.trim();
  return name == null || name.isEmpty ? null : name;
}

/// The [GiftRegisterApi] over the shared client.
final Provider<GiftRegisterApi> giftRegisterApiProvider =
    Provider<GiftRegisterApi>(
      (Ref ref) => GiftRegisterApi(
        ref.watch(apiClientProvider),
        ref.watch(apiDioProvider),
      ),
    );

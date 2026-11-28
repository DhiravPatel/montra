import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// A versioned step of an import
/// (`POST /groups/{id}/splitwise-imports/{batchId}/{step}` with `{version}`).
enum SplitwiseImportStep {
  /// Imports every row of a draft at once (all or nothing).
  confirm,

  /// Removes every record of an imported batch, while nobody changed one.
  undo,

  /// Drops a draft (nothing was imported).
  discard,
}

/// Typed calls for Import from Splitwise: a group admin reads a Splitwise
/// group export (a `splitwise_import` upload) into a draft, maps its names
/// to members, enters rates for other currencies, previews and confirms
/// it, and may undo it while no member changed an imported record.
///
/// Creating a draft takes an `Idempotency-Key`, so a retry after a lost
/// answer returns the draft made the first time. Changes send the displayed
/// `version`, so one made elsewhere answers `VERSION_CONFLICT`. Groups the
/// user is not a member of answer `NOT_FOUND`; members who are not admins
/// get `FORBIDDEN` for changes.
class SplitwiseImportApi {
  /// Creates the API over [client].
  SplitwiseImportApi(this._client);

  final ApiClient _client;

  /// `GET /groups/{id}/splitwise-imports`: every import, newest first.
  Future<List<SplitwiseBatchSummaryDto>> list(String groupId) => _client.send(
    ApiEndpoints.groupSplitwiseImports,
    pathParameters: <String, String>{'id': groupId},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListSplitwiseBatchSummaryDto(json).data,
  );

  /// `POST /groups/{id}/splitwise-imports` for the ready upload [fileId],
  /// with an `Idempotency-Key` ([key]).
  Future<SplitwiseBatchDto> create(
    String groupId,
    String fileId, {
    required String key,
  }) => _client.send(
    ApiEndpoints.groupSplitwiseImportCreate,
    pathParameters: <String, String>{'id': groupId},
    body: SplitwiseCreateInput(fileId: fileId).toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _decode,
  );

  /// `GET /groups/{id}/splitwise-imports/{batchId}`: mapping, rates,
  /// preview and blockers.
  Future<SplitwiseBatchDto> get(String groupId, String batchId) => _client.send(
    ApiEndpoints.groupSplitwiseImportGet,
    pathParameters: _path(groupId, batchId),
    decode: _decode,
  );

  /// `PATCH /groups/{id}/splitwise-imports/{batchId}` (versioned): member
  /// mappings and rates (an empty string clears one).
  Future<SplitwiseBatchDto> update(
    String groupId,
    String batchId,
    SplitwiseUpdateInput input,
  ) => _client.send(
    ApiEndpoints.groupSplitwiseImportUpdate,
    pathParameters: _path(groupId, batchId),
    body: input.toJson(),
    decode: _decode,
  );

  /// A versioned [step] of import [batchId].
  Future<SplitwiseBatchDto> step(
    String groupId,
    String batchId,
    SplitwiseImportStep step, {
    required int version,
  }) => _client.send(
    switch (step) {
      SplitwiseImportStep.confirm => ApiEndpoints.groupSplitwiseImportConfirm,
      SplitwiseImportStep.undo => ApiEndpoints.groupSplitwiseImportUndo,
      SplitwiseImportStep.discard => ApiEndpoints.groupSplitwiseImportDiscard,
    },
    pathParameters: _path(groupId, batchId),
    body: SplitwiseVersionInput(version: version).toJson(),
    decode: _decode,
  );

  static Map<String, String> _path(String groupId, String batchId) =>
      <String, String>{'id': groupId, 'batchId': batchId};

  static SplitwiseBatchDto _decode(Map<String, Object?> json) =>
      decodeEnvelopeSplitwiseBatchDto(json).data;
}

/// The [SplitwiseImportApi] over the shared client.
final Provider<SplitwiseImportApi> splitwiseImportApiProvider =
    Provider<SplitwiseImportApi>(
      (Ref ref) => SplitwiseImportApi(ref.watch(apiClientProvider)),
    );

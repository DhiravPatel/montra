import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Tax Saver` tag of the contract: financial years
/// (start-year integers: 2026 is FY 2026-27) with their category totals
/// against the year's limits table, pulled sources from Loans and
/// Investments, entries with proofs, rent receipts, proof packs, the
/// `tax_saver` dashboard widget and the reminder settings.
///
/// A tracker, not tax advice: nothing here computes tax or picks a regime.
/// Creates a retry could duplicate (entries, rent receipts, proof packs)
/// take an `Idempotency-Key`; every other change sends the displayed
/// `version`, so a change made elsewhere answers `VERSION_CONFLICT`
/// instead of being overwritten. Records belong to their owner only:
/// anyone else's answer `NOT_FOUND`.
class TaxSaverApi {
  /// Creates the API over [client].
  TaxSaverApi(this._client);

  final ApiClient _client;

  /// `GET /tax-saver/years`: the years Montra has a limits table for.
  Future<TaxYears> years() => _client.send(
    ApiEndpoints.taxSaverYears,
    decode: (Map<String, Object?> json) => decodeEnvelopeTaxYears(json).data,
  );

  /// `GET /tax-saver/years/{year}`: categories, sources and the year's
  /// limits information.
  Future<TaxYearOverview> year(int year) =>
      _year(ApiEndpoints.taxSaverYearGet, year);

  /// `PATCH /tax-saver/years/{year}`: the senior-citizen choices.
  Future<TaxYearOverview> updateYear(int year, TaxYearInput input) =>
      _year(ApiEndpoints.taxSaverYearUpdate, year, body: input.toJson());

  /// `POST /tax-saver/years/{year}/lock`: takes a snapshot of the pulled
  /// amounts; entries can no longer change.
  Future<TaxYearOverview> lock(int year, {required int version}) => _year(
    ApiEndpoints.taxSaverYearLock,
    year,
    body: TaxYearVersion(version: version).toJson(),
  );

  /// `POST /tax-saver/years/{year}/unlock`: drops the snapshot (the caller
  /// confirmed first).
  Future<TaxYearOverview> unlock(int year, {required int version}) => _year(
    ApiEndpoints.taxSaverYearUnlock,
    year,
    body: TaxUnlockInput(version: version, confirm: true).toJson(),
  );

  /// `PUT /tax-saver/years/{year}/sources/{kind}/{id}`: confirm or ignore a
  /// pulled loan or holding.
  Future<TaxYearOverview> decideSource(
    int year,
    String kind,
    String id,
    TaxSourceDecision input,
  ) => _client.send(
    ApiEndpoints.taxSaverSourceDecide,
    pathParameters: <String, String>{'year': '$year', 'kind': kind, 'id': id},
    body: input.toJson(),
    decode: _decodeYear,
  );

  /// `GET /tax-saver/years/{year}/entries`, newest first; [category] is a
  /// category wire value.
  Future<TaxEntryList> entries(
    int year, {
    String? category,
    bool includeRemoved = false,
  }) => _client.send(
    ApiEndpoints.taxSaverEntriesList,
    pathParameters: <String, String>{'year': '$year'},
    query: <String, Object?>{
      'category': category,
      if (includeRemoved) 'include_removed': true,
    },
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeTaxEntryList(json).data,
  );

  /// `POST /tax-saver/years/{year}/entries` with an `Idempotency-Key`
  /// ([key]).
  Future<TaxEntryDetail> createEntry(
    int year,
    TaxEntryInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.taxSaverEntriesCreate,
    pathParameters: <String, String>{'year': '$year'},
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _decodeEntry,
  );

  /// `GET /tax-saver/entries/{id}`.
  Future<TaxEntryDetail> entry(String id) =>
      _entry(ApiEndpoints.taxSaverEntryGet, id);

  /// `PATCH /tax-saver/entries/{id}`: every field with the displayed
  /// version.
  Future<TaxEntryDetail> updateEntry(String id, TaxEntryUpdate input) =>
      _entry(ApiEndpoints.taxSaverEntryUpdate, id, body: input.toJson());

  /// `POST /tax-saver/entries/{id}/remove`: out of the totals, kept as
  /// history.
  Future<TaxEntryDetail> removeEntry(String id, {required int version}) =>
      _entry(
        ApiEndpoints.taxSaverEntryRemove,
        id,
        body: TaxEntryVersion(version: version).toJson(),
      );

  /// `POST /tax-saver/entries/{id}/proofs`: attaches a ready `tax_proof`
  /// file (allowed in a locked year).
  Future<TaxEntryDetail> attachProof(
    String id,
    String fileId, {
    required int version,
  }) => _entry(
    ApiEndpoints.taxSaverProofAttach,
    id,
    body: TaxProofAttach(version: version, fileId: fileId).toJson(),
  );

  /// `DELETE /tax-saver/entries/{id}/proofs/{file_id}?version=` (the file
  /// itself stays in your files).
  Future<TaxEntryDetail> detachProof(
    String id,
    String fileId, {
    required int version,
  }) => _client.send(
    ApiEndpoints.taxSaverProofDetach,
    pathParameters: <String, String>{'id': id, 'file_id': fileId},
    query: <String, Object?>{'version': version},
    decode: _decodeEntry,
  );

  /// `POST /tax-saver/years/{year}/rent-receipts` with an
  /// `Idempotency-Key` ([key]): a PDF with a blank "Landlord PAN" line.
  Future<TaxDocument> rentReceipts(
    int year,
    TaxRentReceiptsInput input, {
    required String key,
  }) => _document(ApiEndpoints.taxSaverRentReceipts, year, input.toJson(), key);

  /// `POST /tax-saver/years/{year}/proof-pack` with an `Idempotency-Key`
  /// ([key]): a PDF and a CSV of the year.
  Future<TaxDocument> proofPack(
    int year, {
    required bool includeProofs,
    required String key,
  }) => _document(
    ApiEndpoints.taxSaverProofPack,
    year,
    TaxProofPackInput(includeProofs: includeProofs).toJson(),
    key,
  );

  /// `GET /tax-saver/years/{year}/documents`: rent receipts and proof
  /// packs, newest first.
  Future<TaxDocumentList> documents(int year) => _client.send(
    ApiEndpoints.taxSaverDocuments,
    pathParameters: <String, String>{'year': '$year'},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeTaxDocumentList(json).data,
  );

  /// `POST /tax-saver/documents/{id}/access`: a short-lived signed link to
  /// the document's PDF or CSV (never stored or shown).
  Future<Access> documentAccess(String id, TaxDocumentAccessInputFile file) =>
      _client.send(
        ApiEndpoints.taxSaverDocumentAccess,
        pathParameters: <String, String>{'id': id},
        body: TaxDocumentAccessInput(file: file).toJson(),
        decode: (Map<String, Object?> json) => decodeEnvelopeAccess(json).data,
      );

  /// `GET /tax-saver/summary`: the `tax_saver` dashboard widget (drawn only
  /// when `show` is true).
  Future<TaxSaverSummary> summary() => _client.send(
    ApiEndpoints.taxSaverSummary,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeTaxSaverSummary(json).data,
  );

  /// `GET /tax-saver/settings`.
  Future<TaxSaverSettings> settings() => _client.send(
    ApiEndpoints.taxSaverSettings,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeTaxSaverSettings(json).data,
  );

  /// `PUT /tax-saver/settings`: reminders and "keep on the dashboard all
  /// year".
  Future<TaxSaverSettings> updateSettings(TaxSaverSettingsInput input) =>
      _client.send(
        ApiEndpoints.taxSaverSettingsUpdate,
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeTaxSaverSettings(json).data,
      );

  Future<TaxYearOverview> _year(
    ApiEndpoint endpoint,
    int year, {
    Map<String, Object?>? body,
  }) => _client.send(
    endpoint,
    pathParameters: <String, String>{'year': '$year'},
    body: body,
    decode: _decodeYear,
  );

  Future<TaxEntryDetail> _entry(
    ApiEndpoint endpoint,
    String id, {
    Map<String, Object?>? body,
  }) => _client.send(
    endpoint,
    pathParameters: <String, String>{'id': id},
    body: body,
    decode: _decodeEntry,
  );

  Future<TaxDocument> _document(
    ApiEndpoint endpoint,
    int year,
    Map<String, Object?> body,
    String key,
  ) => _client.send(
    endpoint,
    pathParameters: <String, String>{'year': '$year'},
    body: body,
    headers: <String, String>{Idempotency.header: key},
    decode: (Map<String, Object?> json) => decodeEnvelopeTaxDocument(json).data,
  );

  static TaxYearOverview _decodeYear(Map<String, Object?> json) =>
      decodeEnvelopeTaxYearOverview(json).data;

  static TaxEntryDetail _decodeEntry(Map<String, Object?> json) =>
      decodeEnvelopeTaxEntryDetail(json).data;
}

/// The [TaxSaverApi] over the shared client.
final Provider<TaxSaverApi> taxSaverApiProvider = Provider<TaxSaverApi>(
  (Ref ref) => TaxSaverApi(ref.watch(apiClientProvider)),
);

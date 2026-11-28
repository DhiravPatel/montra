import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Investments` and `Net worth` tags of the contract
/// (WAVE3 §3): holdings, their flows and values, deposit maths, maturity,
/// SIP suggestions, settings and the net-worth timeline.
///
/// Creates a retry could duplicate (a holding, a flow, a value) take an
/// `Idempotency-Key`; every other change sends the holding's displayed
/// `version`, so a change made elsewhere answers `VERSION_CONFLICT`.
/// Holdings belong to their owner only: anyone else's answer `NOT_FOUND`.
/// Every figure (maturity, XIRR, net worth) is the server's, shown as sent.
class InvestmentsApi {
  /// Creates the API over [client].
  InvestmentsApi(this._client);

  final ApiClient _client;

  static Map<String, String> _id(String id) => <String, String>{'id': id};

  static HoldingDetailDto _detail(Map<String, Object?> json) =>
      decodeEnvelopeHoldingDetailDto(json).data;

  /// `GET /investments/portfolio`.
  Future<Portfolio> portfolio({String? displayCurrency}) => _client.send(
    ApiEndpoints.investmentsPortfolio,
    query: <String, Object?>{'display_currency': displayCurrency},
    decode: (Map<String, Object?> json) => decodeEnvelopePortfolio(json).data,
  );

  /// `GET /investments/holdings` ([status] open, ended, archived or all).
  Future<List<HoldingDto>> list({String status = 'open'}) => _client.send(
    ApiEndpoints.investmentsHoldings,
    query: <String, Object?>{'status': status},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListHoldingDto(json).data,
  );

  /// `POST /investments/holdings` with an `Idempotency-Key` ([key]).
  Future<HoldingDetailDto> create(HoldingInput input, {required String key}) =>
      _client.send(
        ApiEndpoints.investmentsHoldingCreate,
        body: input.toJson(),
        headers: <String, String>{Idempotency.header: key},
        decode: _detail,
      );

  /// `POST /investments/calculate`: an FD's or RD's maturity, not saved.
  Future<InvestmentCalcResult> calculate(InvestmentCalcInput input) =>
      _client.send(
        ApiEndpoints.investmentsCalculate,
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeInvestmentCalcResult(json).data,
      );

  /// `GET /investments/holdings/{id}`.
  Future<HoldingDetailDto> get(String id) => _client.send(
    ApiEndpoints.investmentsHoldingGet,
    pathParameters: _id(id),
    decode: _detail,
  );

  /// `PATCH /investments/holdings/{id}`: edits with the shown `version`.
  Future<HoldingDetailDto> update(String id, HoldingPatch patch) =>
      _client.send(
        ApiEndpoints.investmentsHoldingUpdate,
        pathParameters: _id(id),
        body: patch.toJson(),
        decode: _detail,
      );

  /// `POST /investments/holdings/{id}/archive` or `/restore`.
  Future<HoldingDetailDto> archive(
    String id,
    int version, {
    required bool restore,
  }) => _client.send(
    restore
        ? ApiEndpoints.investmentsHoldingRestore
        : ApiEndpoints.investmentsHoldingArchive,
    pathParameters: _id(id),
    body: HoldingVersionInput(version: version).toJson(),
    decode: _detail,
  );

  /// `POST /investments/holdings/{id}/close` (redeemed or sold on [date]).
  Future<HoldingDetailDto> close(String id, int version, String date) =>
      _client.send(
        ApiEndpoints.investmentsHoldingClose,
        pathParameters: _id(id),
        body: HoldingCloseInput(date: date, version: version).toJson(),
        decode: _detail,
      );

  /// `POST /investments/holdings/{id}/mature`: payout or renewal.
  Future<HoldingDetailDto> mature(String id, HoldingMatureInput input) =>
      _client.send(
        ApiEndpoints.investmentsHoldingMature,
        pathParameters: _id(id),
        body: input.toJson(),
        decode: _detail,
      );

  /// `POST /investments/holdings/{id}/flows` with an `Idempotency-Key`.
  Future<HoldingDetailDto> addFlow(
    String id,
    InvestmentFlowInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.investmentsFlowCreate,
    pathParameters: _id(id),
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _detail,
  );

  /// `POST /investments/holdings/{id}/flows/{flowId}/void`.
  Future<HoldingDetailDto> voidFlow(String id, String flowId) => _client.send(
    ApiEndpoints.investmentsFlowVoid,
    pathParameters: <String, String>{'id': id, 'flowId': flowId},
    decode: _detail,
  );

  /// `POST /investments/holdings/{id}/values` with an `Idempotency-Key`.
  Future<HoldingDetailDto> addValue(
    String id,
    InvestmentValueInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.investmentsValueCreate,
    pathParameters: _id(id),
    body: input.toJson(),
    headers: <String, String>{Idempotency.header: key},
    decode: _detail,
  );

  /// `POST /investments/holdings/{id}/values/{valueId}/void`.
  Future<HoldingDetailDto> voidValue(String id, String valueId) => _client.send(
    ApiEndpoints.investmentsValueVoid,
    pathParameters: <String, String>{'id': id, 'valueId': valueId},
    decode: _detail,
  );

  /// `GET /investments/holdings/{id}/link-candidates`.
  Future<List<InvestmentLinkCandidate>> candidates(
    String id, {
    required String kind,
    required String amount,
    required String date,
  }) => _client.send(
    ApiEndpoints.investmentsLinkCandidates,
    pathParameters: _id(id),
    query: <String, Object?>{'kind': kind, 'amount': amount, 'date': date},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListInvestmentLinkCandidate(json).data,
  );

  /// `GET /investments/holdings/{id}/sip-suggestions`.
  Future<InvestmentSipSuggestions> sip(String id) => _client.send(
    ApiEndpoints.investmentsSipSuggestions,
    pathParameters: _id(id),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeInvestmentSipSuggestions(json).data,
  );

  /// `GET /investments/settings`.
  Future<InvestmentSettings> settings() => _client.send(
    ApiEndpoints.investmentsSettings,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeInvestmentSettings(json).data,
  );

  /// `PUT /investments/settings` (versioned; 0 before the first save).
  Future<InvestmentSettings> saveSettings({
    required bool valueReminder,
    required int version,
  }) => _client.send(
    ApiEndpoints.investmentsSettingsUpdate,
    body: InvestmentSettingsInput(
      valueReminder: valueReminder,
      version: version,
    ).toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeInvestmentSettings(json).data,
  );

  /// `GET /net-worth`: daily snapshots plus today computed now.
  Future<NetWorthTimeline> netWorth({int days = 90, String? displayCurrency}) =>
      _client.send(
        ApiEndpoints.netWorthTimeline,
        query: <String, Object?>{
          'days': days,
          'display_currency': displayCurrency,
        },
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeNetWorthTimeline(json).data,
      );

  /// `GET /net-worth/breakdown` ([date] null: today, live).
  Future<NetWorthBreakdown> breakdown({
    String? date,
    String? displayCurrency,
  }) => _client.send(
    ApiEndpoints.netWorthBreakdown,
    query: <String, Object?>{'date': date, 'display_currency': displayCurrency},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeNetWorthBreakdown(json).data,
  );
}

/// The Investments API over the signed-in client.
final Provider<InvestmentsApi> investmentsApiProvider =
    Provider<InvestmentsApi>(
      (Ref ref) => InvestmentsApi(ref.watch(apiClientProvider)),
    );

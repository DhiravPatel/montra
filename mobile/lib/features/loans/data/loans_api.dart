import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Loans` tag of the contract: loans with their exact
/// amortization schedule, events (prepayment, rate change, moratorium,
/// foreclosure), links from installments to real payments, the lender's own
/// table and the debt-free planner.
///
/// A loan is a plan beside the ledger: nothing here changes an account
/// balance. Creates a retry could duplicate (a loan, an event, links) take
/// an `Idempotency-Key`; every other change sends the loan's displayed
/// `version`, so a change made elsewhere answers `VERSION_CONFLICT` instead
/// of being overwritten. Previews, what-ifs and planner runs are never
/// saved. Loans belong to their owner only: anyone else's answer
/// `NOT_FOUND`.
class LoansApi {
  /// Creates the API over [client].
  LoansApi(this._client);

  final ApiClient _client;

  /// `GET /loans`: [status] is `active` (active and paused), `closed`,
  /// `archived` or `all`.
  Future<List<Loan>> list({String? status}) => _client.send(
    ApiEndpoints.loansList,
    query: <String, Object?>{'status': status},
    decode: (Map<String, Object?> json) => decodeEnvelopeListLoan(json).data,
  );

  /// `GET /loans/summary`: the `loans` dashboard widget.
  Future<LoansSummary> summary() => _client.send(
    ApiEndpoints.loansSummary,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeLoansSummary(json).data,
  );

  /// `POST /loans/preview`: the live schedule of the add-loan form (nothing
  /// is saved; `account_id` is optional, `currency` stands in for it).
  Future<LoanPreview> preview(LoanInput input) => _client.send(
    ApiEndpoints.loansPreview,
    body: input.toJson(),
    decode: (Map<String, Object?> json) => decodeEnvelopeLoanPreview(json).data,
  );

  /// `POST /loans` with an `Idempotency-Key` ([key]).
  Future<LoanDetail> create(LoanInput input, {required String key}) =>
      _client.send(
        ApiEndpoints.loansCreate,
        body: input.toJson(),
        headers: <String, String>{Idempotency.header: key},
        decode: _decodeDetail,
      );

  /// `GET /loans/{id}`: terms, totals, events, the account check and how
  /// every figure is calculated.
  Future<LoanDetail> get(String id) => _loan(ApiEndpoints.loansGet, id);

  /// `PATCH /loans/{id}`: every term with the displayed version.
  Future<LoanDetail> update(String id, LoanUpdate input) =>
      _loan(ApiEndpoints.loansUpdate, id, body: input.toJson());

  /// `POST /loans/{id}/archive`.
  Future<LoanDetail> archive(String id, {required int version}) => _loan(
    ApiEndpoints.loansArchive,
    id,
    body: LoanVersion(version: version).toJson(),
  );

  /// `POST /loans/{id}/unarchive`.
  Future<LoanDetail> unarchive(String id, {required int version}) => _loan(
    ApiEndpoints.loansUnarchive,
    id,
    body: LoanVersion(version: version).toJson(),
  );

  /// `GET /loans/{id}/schedule`: every row with its status today.
  Future<LoanSchedule> schedule(String id) => _client.send(
    ApiEndpoints.loansSchedule,
    pathParameters: <String, String>{'id': id},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeLoanSchedule(json).data,
  );

  /// `POST /loans/{id}/what-if`: old and new schedules side by side. Never
  /// saved.
  Future<LoanComparison> whatIf(String id, List<LoanEventInput> events) =>
      _client.send(
        ApiEndpoints.loansWhatIf,
        pathParameters: <String, String>{'id': id},
        body: LoanWhatIfInput(events: events).toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeLoanComparison(json).data,
      );

  /// `POST /loans/{id}/events` with an `Idempotency-Key` ([key]).
  Future<LoanDetail> createEvent(
    String id,
    LoanEventCreate input, {
    required String key,
  }) =>
      _loan(ApiEndpoints.loansEventCreate, id, body: input.toJson(), key: key);

  /// `POST /loans/{id}/events/{event_id}/confirm`: a planned prepayment
  /// was made.
  Future<LoanDetail> confirmEvent(
    String id,
    String eventId, {
    required int version,
  }) => _client.send(
    ApiEndpoints.loansEventConfirm,
    pathParameters: <String, String>{'id': id, 'event_id': eventId},
    body: LoanVersion(version: version).toJson(),
    decode: _decodeDetail,
  );

  /// `POST /loans/{id}/events/{event_id}/void`: kept as history.
  Future<LoanDetail> voidEvent(
    String id,
    String eventId, {
    required int version,
    String? reason,
  }) => _client.send(
    ApiEndpoints.loansEventVoid,
    pathParameters: <String, String>{'id': id, 'event_id': eventId},
    body: LoanEventVoid(version: version, reason: reason).toJson(),
    decode: _decodeDetail,
  );

  /// `GET /loans/{id}/timeline`, newest first.
  Future<List<LoanTimelineEntry>> timeline(String id) => _client.send(
    ApiEndpoints.loansTimeline,
    pathParameters: <String, String>{'id': id},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListLoanTimelineEntry(json).data,
  );

  /// `GET /loans/{id}/financial-years`: interest and principal per Indian
  /// financial year.
  Future<LoanFinancialYears> financialYears(String id) => _client.send(
    ApiEndpoints.loansFinancialYears,
    pathParameters: <String, String>{'id': id},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeLoanFinancialYears(json).data,
  );

  /// `GET /loans/{id}/suggestions`: payments that look like EMIs, with why.
  Future<LoanSuggestions> suggestions(String id) => _client.send(
    ApiEndpoints.loansSuggestions,
    pathParameters: <String, String>{'id': id},
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeLoanSuggestions(json).data,
  );

  /// `POST /loans/{id}/links` with an `Idempotency-Key` ([key]): "This is
  /// EMI #n". A record only; no balance changes.
  Future<LoanDetail> link(
    String id,
    LoanLinksCreate input, {
    required String key,
  }) =>
      _loan(ApiEndpoints.loansLinksCreate, id, body: input.toJson(), key: key);

  /// `DELETE /loans/{id}/links/{link_id}?version=`.
  Future<LoanDetail> unlink(String id, String linkId, {required int version}) =>
      _client.send(
        ApiEndpoints.loansLinkRemove,
        pathParameters: <String, String>{'id': id, 'link_id': linkId},
        query: <String, Object?>{'version': version},
        decode: _decodeDetail,
      );

  /// `POST /loans/lender-schedule/parse`: reads a pasted table (nothing is
  /// saved).
  Future<LoanLenderCsvResult> parseLenderCsv(LoanLenderCsvInput input) =>
      _client.send(
        ApiEndpoints.loansLenderParse,
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeLoanLenderCsvResult(json).data,
      );

  /// `PUT /loans/{id}/lender-schedule`: the lender's rows become the
  /// schedule.
  Future<LoanDetail> replaceLenderSchedule(
    String id,
    LoanLenderSchedule input,
  ) => _loan(ApiEndpoints.loansLenderReplace, id, body: input.toJson());

  /// `POST /loans/{id}/use-formula`: back to Montra's formula.
  Future<LoanDetail> useFormula(String id, {required int version}) => _loan(
    ApiEndpoints.loansUseFormula,
    id,
    body: LoanVersion(version: version).toJson(),
  );

  /// `GET /loans/planner`: saved settings and every debt it can include.
  Future<LoanPlannerSetup> planner() => _client.send(
    ApiEndpoints.loansPlanner,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeLoanPlannerSetup(json).data,
  );

  /// `POST /loans/planner/simulate`: the plan, month by month (an
  /// estimate; never saved).
  Future<LoanPlannerResult> simulate(LoanPlannerInput input) => _client.send(
    ApiEndpoints.loansPlannerSimulate,
    body: input.toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeLoanPlannerResult(json).data,
  );

  /// `PUT /loans/planner/preset`: saves the planner's settings.
  Future<LoanPlannerSetup> savePreset(LoanPlannerInput input) => _client.send(
    ApiEndpoints.loansPlannerPreset,
    body: input.toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeLoanPlannerSetup(json).data,
  );

  Future<LoanDetail> _loan(
    ApiEndpoint endpoint,
    String id, {
    Map<String, Object?>? body,
    String? key,
  }) => _client.send(
    endpoint,
    pathParameters: <String, String>{'id': id},
    body: body,
    headers: key == null
        ? const <String, String>{}
        : <String, String>{Idempotency.header: key},
    decode: _decodeDetail,
  );

  static LoanDetail _decodeDetail(Map<String, Object?> json) =>
      decodeEnvelopeLoanDetail(json).data;
}

/// The [LoansApi] over the shared client.
final Provider<LoansApi> loansApiProvider = Provider<LoansApi>(
  (Ref ref) => LoansApi(ref.watch(apiClientProvider)),
);

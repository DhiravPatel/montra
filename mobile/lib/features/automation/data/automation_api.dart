import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';

/// Typed calls for the `Automation` tag: rules ("when a transaction looks
/// like this, do that"), the live preview, apply-to-past runs with undo,
/// the automation history of a transaction and group proposals.
///
/// Creates a retry could duplicate carry an `Idempotency-Key` ([key]);
/// edits, deletes and state changes carry the record's `version`.
class AutomationApi {
  /// Creates the API over [client].
  AutomationApi(this._client);

  final ApiClient _client;

  static Map<String, String> _id(String id) => <String, String>{'id': id};

  static Map<String, String> _idem(String key) => <String, String>{
    Idempotency.header: key,
  };

  /// `GET /automation/rules`: every rule in order, the cap and the actions
  /// not available here.
  Future<AutomationRulesDto> rules() => _client.send(
    ApiEndpoints.automationRulesList,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeAutomationRulesDto(json).data,
  );

  /// `GET /automation/rules/{id}` (404 for a rule that is not the user's).
  Future<AutomationRuleDto> rule(String id) => _client.send(
    ApiEndpoints.automationRulesGet,
    pathParameters: _id(id),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeAutomationRuleDto(json).data,
  );

  /// `POST /automation/rules`.
  Future<AutomationRuleDto> create(
    AutomationRuleInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.automationRulesCreate,
    body: input.toJson(),
    headers: _idem(key),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeAutomationRuleDto(json).data,
  );

  /// `PATCH /automation/rules/{id}` (needs the current `version`).
  Future<AutomationRuleDto> update(String id, AutomationRulePatch patch) =>
      _client.send(
        ApiEndpoints.automationRulesUpdate,
        pathParameters: _id(id),
        body: patch.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeAutomationRuleDto(json).data,
      );

  /// `DELETE /automation/rules/{id}?version=`.
  Future<void> delete(String id, {required int version}) => _client.send(
    ApiEndpoints.automationRulesDelete,
    pathParameters: _id(id),
    query: <String, Object?>{'version': version},
    decode: decodeEnvelopeEmpty,
  );

  /// `POST /automation/rules/{id}/duplicate`: a disabled copy placed right
  /// after the rule.
  Future<AutomationRuleDto> duplicate(String id, {required String key}) =>
      _client.send(
        ApiEndpoints.automationRulesDuplicate,
        pathParameters: _id(id),
        headers: _idem(key),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeAutomationRuleDto(json).data,
      );

  /// `POST /automation/rules/reorder` with every rule ID in the new order
  /// (`rules_changed` when the list changed meanwhile).
  Future<AutomationRulesDto> reorder(List<String> ruleIds) => _client.send(
    ApiEndpoints.automationRulesReorder,
    body: AutomationReorderInput(ruleIds: ruleIds).toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeAutomationRulesDto(json).data,
  );

  /// `POST /automation/preview`: what a saved rule (`rule_id`) or a draft
  /// (`rule`) would change over a date range (default the last 90 days).
  Future<AutomationPreviewDto> preview(AutomationPreviewInput input) =>
      _client.send(
        ApiEndpoints.automationPreview,
        body: input.toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeAutomationPreviewDto(json).data,
      );

  /// `POST /automation/rules/{id}/runs`: applies the rule version the user
  /// previewed to past transactions (a background job).
  Future<AutomationRunDto> startRun(
    String ruleId,
    AutomationRunInput input, {
    required String key,
  }) => _client.send(
    ApiEndpoints.automationRunsCreate,
    pathParameters: _id(ruleId),
    body: input.toJson(),
    headers: _idem(key),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeAutomationRunDto(json).data,
  );

  /// `GET /automation/runs`: the latest runs.
  Future<List<AutomationRunDto>> runs() => _client.send(
    ApiEndpoints.automationRunsList,
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeListAutomationRunDto(json).data,
  );

  /// `GET /automation/runs/{id}`.
  Future<AutomationRunDto> run(String id) => _client.send(
    ApiEndpoints.automationRunsGet,
    pathParameters: _id(id),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeAutomationRunDto(json).data,
  );

  /// `POST /automation/runs/{id}/cancel`.
  Future<AutomationRunDto> cancelRun(String id, {required int version}) =>
      _client.send(
        ApiEndpoints.automationRunsCancel,
        pathParameters: _id(id),
        body: AutomationVersionInput(version: version).toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeAutomationRunDto(json).data,
      );

  /// `POST /automation/runs/{id}/undo`: undoes every change of a finished
  /// run (a background job).
  Future<AutomationRunDto> undoRun(String id, {required int version}) =>
      _client.send(
        ApiEndpoints.automationRunsUndo,
        pathParameters: _id(id),
        body: AutomationVersionInput(version: version).toJson(),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeAutomationRunDto(json).data,
      );

  /// `GET /automation/transactions/{id}/history`, newest first (404 when
  /// the transaction is not the user's).
  Future<List<AutomationHistoryEntryDto>> history(String transactionId) =>
      _client.send(
        ApiEndpoints.automationHistory,
        pathParameters: _id(transactionId),
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeListAutomationHistoryEntryDto(json).data,
      );

  /// `POST /automation/transactions/{id}/undo`: one rule's changes
  /// ([applicationId]) or every automation change of the transaction.
  Future<AutomationUndoResultDto> undoTransaction(
    String transactionId, {
    String? applicationId,
  }) => _client.send(
    ApiEndpoints.automationUndoTransaction,
    pathParameters: _id(transactionId),
    body: AutomationUndoInput(applicationId: applicationId).toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeAutomationUndoResultDto(json).data,
  );

  /// `GET /automation/suggestions?status=`: pending proposals (the inbox)
  /// or, with [all], every proposal.
  Future<List<AutomationSuggestionDto>> suggestions({bool all = false}) =>
      _client.send(
        ApiEndpoints.automationSuggestionsList,
        query: <String, Object?>{'status': all ? 'all' : 'pending'},
        decode: (Map<String, Object?> json) =>
            decodeEnvelopeListAutomationSuggestionDto(json).data,
      );

  /// `POST /automation/suggestions/{id}/confirm`: creates the group
  /// expense the proposal describes.
  Future<AutomationSuggestionDto> confirmSuggestion(
    String id, {
    required int version,
  }) => _client.send(
    ApiEndpoints.automationSuggestionsConfirm,
    pathParameters: _id(id),
    body: AutomationVersionInput(version: version).toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeAutomationSuggestionDto(json).data,
  );

  /// `POST /automation/suggestions/{id}/dismiss`.
  Future<AutomationSuggestionDto> dismissSuggestion(
    String id, {
    required int version,
  }) => _client.send(
    ApiEndpoints.automationSuggestionsDismiss,
    pathParameters: _id(id),
    body: AutomationVersionInput(version: version).toJson(),
    decode: (Map<String, Object?> json) =>
        decodeEnvelopeAutomationSuggestionDto(json).data,
  );
}

/// Automation endpoints. Overridden in tests.
final Provider<AutomationApi> automationApiProvider = Provider<AutomationApi>(
  (Ref ref) => AutomationApi(ref.watch(apiClientProvider)),
);

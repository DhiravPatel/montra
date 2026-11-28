import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/automation/data/automation_api.dart';
import 'package:montra_mobile/features/automation/domain/automation_display.dart';
import 'package:montra_mobile/features/automation/domain/automation_rule_draft.dart';

import '../../helpers/automation_fakes.dart';
import '../../helpers/fakes.dart';

/// Request shapes of every Automation operation (method, path, query, body,
/// the Idempotency-Key of creates and the version of edits), answered with
/// live-shaped JSON that the generated models decode.
void main() {
  late FakeHttpAdapter adapter;
  late AutomationApi api;

  Object? answer(RequestOptions o) {
    final String m = o.method;
    final String p = o.uri.path.replaceFirst('/api/v1', '');
    bool is_(String method, String pattern) =>
        m == method && RegExp('^$pattern\$').hasMatch(p);
    if (is_('GET', '/automation/rules') ||
        is_('POST', '/automation/rules/reorder')) {
      return envelope(autoRules(<AutomationRuleDto>[autoRule()]).toJson());
    }
    if (is_('DELETE', '/automation/rules/[^/]+')) {
      return envelope(<String, Object?>{'ok': true});
    }
    if (p.startsWith('/automation/rules') && !p.endsWith('/runs')) {
      return envelope(autoRuleJson());
    }
    if (is_('POST', '/automation/preview')) {
      return envelope(autoPreview().toJson());
    }
    if (is_('GET', '/automation/runs')) {
      return envelope(<Object?>[autoRun().toJson()]);
    }
    if (p.contains('/runs')) {
      return envelope(autoRun().toJson());
    }
    if (p.endsWith('/history')) {
      return envelope(<Object?>[autoHistoryEntry().toJson()]);
    }
    if (is_('POST', '/automation/transactions/[^/]+/undo')) {
      return envelope(<String, Object?>{
        'undone': 1,
        'skipped': 1,
        'history': <Object?>[autoHistoryEntry().toJson()],
      });
    }
    if (is_('GET', '/automation/suggestions')) {
      return envelope(<Object?>[autoSuggestion().toJson()]);
    }
    if (p.startsWith('/automation/suggestions/')) {
      return envelope(autoSuggestion().toJson());
    }
    throw StateError('unexpected $m $p');
  }

  setUp(() {
    adapter = FakeHttpAdapter(
      (RequestOptions o) async => jsonResponse(200, answer(o)),
    );
    api = AutomationApi(
      ApiClient(
        createApiDio(testConfig, adapter: adapter, enableLogging: false),
      ),
    );
  });

  ({
    String method,
    String path,
    Map<String, String> query,
    Object? body,
    String? key,
  })
  last() {
    final RequestOptions o = adapter.requests.last;
    final Object? data = o.data;
    return (
      method: o.method,
      path: o.uri.path.replaceFirst('/api/v1', ''),
      query: o.uri.queryParameters,
      body: data is String ? jsonDecode(data) : data,
      key: o.headers['Idempotency-Key'] as String?,
    );
  }

  test('reads rules, one rule, runs, a run, history and proposals', () async {
    final AutomationRulesDto rules = await api.rules();
    expect(rules.rules.single.stats.matches30d, 4);
    expect(rules.maxRules, 100);
    expect(
      rules.unavailableActions.single,
      AutomationRulesDtoUnavailableActionsItem.markReimbursable,
    );
    expect(last().path, '/automation/rules');

    await api.rule('rule-1');
    expect(last().path, '/automation/rules/rule-1');

    final List<AutomationRunDto> runs = await api.runs();
    expect(runs.single.status, AutomationRunDtoStatus.completed);
    expect(last().path, '/automation/runs');

    await api.run('run-1');
    expect(last().path, '/automation/runs/run-1');

    final List<AutomationHistoryEntryDto> history = await api.history('tx-1');
    expect(history.single.changes, hasLength(2));
    expect(last().path, '/automation/transactions/tx-1/history');

    final List<AutomationSuggestionDto> pending = await api.suggestions();
    expect(pending.single.memberCount, 3);
    expect(last().query, <String, String>{'status': 'pending'});
    await api.suggestions(all: true);
    expect(last().query, <String, String>{'status': 'all'});
  });

  test('create and duplicate carry an Idempotency-Key; the body is the '
      'draft with only the values each condition and action uses', () async {
    final RuleDraft draft = RuleDraft.initial(currency: 'INR').copyWith(
      name: ' Swiggy is food ',
      sources: <String>{'import', 'manual'},
      conditions: <ConditionDraft>[
        ConditionDraft.initial('description')
            .copyWith(text: 'swiggy', amount: '9'),
        ConditionDraft.initial(
          'amount',
          currency: 'INR',
        ).copyWith(amount: '100', amountTo: '500'),
        ConditionDraft.initial('day_of_week').copyWith(day: 5),
      ],
      actions: <ActionDraft>[
        const ActionDraft(kind: 'set_category', refId: 'cat-food'),
        const ActionDraft(kind: 'add_tags', tagIds: <String>['t1', 't2']),
        const ActionDraft(kind: 'propose_group', refId: 'grp-1'),
        const ActionDraft(kind: 'stop_processing', text: 'ignored'),
      ],
    );
    await api.create(draft.toInput(), key: 'key-create-1');
    expect(last().method, 'POST');
    expect(last().path, '/automation/rules');
    expect(last().key, 'key-create-1');
    expect(last().body, <String, Object?>{
      'actions': <Object?>[
        <String, Object?>{'kind': 'set_category', 'ref_id': 'cat-food'},
        <String, Object?>{
          'kind': 'add_tags',
          'tag_ids': <Object?>['t1', 't2'],
        },
        <String, Object?>{
          'kind': 'propose_group',
          'ref_id': 'grp-1',
          'split': 'equal',
        },
        <String, Object?>{'kind': 'stop_processing'},
      ],
      'conditions': <Object?>[
        <String, Object?>{
          'field': 'description',
          'operator': 'contains',
          'text': 'swiggy',
        },
        <String, Object?>{
          'amount': '100',
          'amount_to': '500',
          'currency': 'INR',
          'field': 'amount',
          'operator': 'between',
        },
        <String, Object?>{'day': 5, 'field': 'day_of_week', 'operator': 'is'},
      ],
      'enabled': true,
      'match_mode': 'all',
      'name': 'Swiggy is food',
      'overwrite_manual': false,
      'run_on_edit': false,
      'sources': <Object?>['manual', 'import'],
    });

    await api.duplicate('rule-1', key: 'key-dup-1');
    expect(last().path, '/automation/rules/rule-1/duplicate');
    expect(last().key, 'key-dup-1');
  });

  test('edits, deletes and state changes send the version', () async {
    await api.update(
      'rule-1',
      const AutomationRulePatch(version: 3, enabled: false),
    );
    expect(last().method, 'PATCH');
    expect(last().body, <String, Object?>{'enabled': false, 'version': 3});
    expect(last().key, isNull);

    await api.delete('rule-1', version: 3);
    expect(last().method, 'DELETE');
    expect(last().query, <String, String>{'version': '3'});

    await api.cancelRun('run-1', version: 2);
    expect(last().path, '/automation/runs/run-1/cancel');
    expect(last().body, <String, Object?>{'version': 2});

    await api.undoRun('run-1', version: 2);
    expect(last().path, '/automation/runs/run-1/undo');
    expect(last().body, <String, Object?>{'version': 2});

    await api.confirmSuggestion('sug-1', version: 1);
    expect(last().path, '/automation/suggestions/sug-1/confirm');
    expect(last().body, <String, Object?>{'version': 1});

    await api.dismissSuggestion('sug-1', version: 1);
    expect(last().path, '/automation/suggestions/sug-1/dismiss');
    expect(last().body, <String, Object?>{'version': 1});
  });

  test('reorder sends every rule id; preview sends a draft or a saved rule; '
      'a run carries the key, range and previewed version', () async {
    await api.reorder(<String>['rule-2', 'rule-1']);
    expect(last().path, '/automation/rules/reorder');
    expect(last().body, <String, Object?>{
      'rule_ids': <Object?>['rule-2', 'rule-1'],
    });

    final AutomationPreviewDto p = await api.preview(
      const AutomationPreviewInput(
        ruleId: 'rule-1',
        from: '2026-08-20',
        to: '2026-11-18',
      ),
    );
    expect(p.items.single.changes, hasLength(2));
    expect(last().body, <String, Object?>{
      'from': '2026-08-20',
      'rule_id': 'rule-1',
      'to': '2026-11-18',
    });

    await api.startRun(
      'rule-1',
      const AutomationRunInput(
        from: '2026-08-20',
        to: '2026-11-18',
        version: 3,
      ),
      key: 'key-run-1',
    );
    expect(last().path, '/automation/rules/rule-1/runs');
    expect(last().key, 'key-run-1');
    expect(last().body, <String, Object?>{
      'from': '2026-08-20',
      'to': '2026-11-18',
      'version': 3,
    });
  });

  test('undo on a transaction sends one application or none', () async {
    final AutomationUndoResultDto r = await api.undoTransaction(
      'tx-1',
      applicationId: 'app-1',
    );
    expect(r.undone, 1);
    expect(last().path, '/automation/transactions/tx-1/undo');
    expect(last().body, <String, Object?>{'application_id': 'app-1'});

    await api.undoTransaction('tx-1');
    expect(last().body, <String, Object?>{});
  });

  test('a 409 rules_changed and a VERSION_CONFLICT surface as coded '
      'errors', () async {
    adapter.handler = (RequestOptions o) async => jsonResponse(
      409,
      errorBody(
        ErrorObjectCode.conflict,
        details: <Map<String, Object?>>[
          <String, Object?>{'code': 'rules_changed', 'message': 'Reload'},
        ],
      ),
    );
    Object? error;
    try {
      await api.reorder(<String>['rule-1']);
    } on ApiException catch (e) {
      error = e;
    }
    expect(automationErrorCode(error!), 'rules_changed');
  });

  test('validation details map to rows of the form', () {
    expect(ruleErrorKey('body.name'), 'name');
    expect(ruleErrorKey('body.conditions[2].text'), 'conditions.2');
    expect(ruleErrorKey('body.actions[0].kind'), 'actions.0');
    expect(ruleErrorKey('body.sources[1]'), 'sources');
    expect(ruleErrorKey('query.version'), isNull);
  });
}

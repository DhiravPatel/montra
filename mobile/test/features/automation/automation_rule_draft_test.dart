import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/features/automation/domain/automation_display.dart';
import 'package:montra_mobile/features/automation/domain/automation_rule_draft.dart';

void main() {
  test('server field paths map to the form, also from a draft preview', () {
    expect(ruleErrorKey('body.name'), 'name');
    expect(ruleErrorKey('body.conditions[2].text'), 'conditions.2');
    expect(ruleErrorKey('body.rule.actions[1].ref_id'), 'actions.1');
    expect(ruleErrorKey('body.rule.sources[0]'), 'sources');
    expect(ruleErrorKey('body.conditions'), 'conditions');
    expect(ruleErrorKey('query.version'), isNull);
  });

  test('validate lists what is missing in form order', () {
    final RuleDraft empty = RuleDraft.initial(currency: 'INR');
    expect(empty.validate(), <String, String>{
      'name': 'required',
      'conditions.0': 'required',
      'actions.0': 'required',
    });

    final RuleDraft ok = RuleDraft(
      name: 'Food',
      conditions: <ConditionDraft>[
        ConditionDraft.initial('description').copyWith(text: 'swiggy'),
        ConditionDraft.initial('category').withOperator('is_uncategorized'),
        ConditionDraft.initial(
          'amount',
          currency: 'INR',
        ).copyWith(amount: '10', amountTo: '20'),
        ConditionDraft.initial('day_of_month')
            .withOperator('between')
            .copyWith(day: 1, dayTo: 15),
      ],
      actions: const <ActionDraft>[
        ActionDraft(kind: 'add_tags', tagIds: <String>['t1']),
        ActionDraft(kind: 'mark_reimbursable', text: 'Acme'),
        ActionDraft(kind: 'notify'),
        ActionDraft(kind: 'stop_processing'),
      ],
    );
    expect(ok.validate(), isEmpty);

    final RuleDraft bad = ok.copyWith(
      conditions: <ConditionDraft>[
        ConditionDraft.initial(
          'amount',
          currency: 'INR',
        ).copyWith(amount: '20', amountTo: '10'),
        ConditionDraft.initial('day_of_month')
            .withOperator('between')
            .copyWith(day: 15, dayTo: 1),
        ConditionDraft.initial('amount', currency: 'INR').withOperator('above'),
      ],
      actions: const <ActionDraft>[
        ActionDraft(kind: 'append_note', text: '  '),
        ActionDraft(kind: 'remove_tags'),
      ],
      sources: <String>{},
    );
    expect(bad.validate(), <String, String>{
      'conditions.0': 'range_order',
      'conditions.1': 'range_order',
      'conditions.2': 'required',
      'actions.0': 'required',
      'actions.1': 'required',
      'sources': 'required',
    });
  });

  test('the default range is the last 90 days, today included', () {
    final ({String from, String to}) r = defaultRange(
      now: DateTime(2026, 3, 31, 23, 30),
    );
    expect(r.to, '2026-03-31');
    expect(r.from, '2026-01-01');
  });
}

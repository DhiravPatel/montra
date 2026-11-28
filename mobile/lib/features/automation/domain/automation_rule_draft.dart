import 'package:flutter/foundation.dart';
import 'package:montra_mobile/core/api/generated/models.dart';

/// Most conditions and actions a rule can have (contract limits).
const int maxRuleConditions = 10;

/// See [maxRuleConditions].
const int maxRuleActions = 10;

/// Most tags one add-tags or remove-tags action can name.
const int maxActionTags = 20;

/// Longest rule name.
const int maxRuleNameLength = 80;

/// Longest description text a condition can look for.
const int maxConditionTextLength = 200;

/// Longest note an action can append.
const int maxNoteLength = 500;

/// Longest payer label of "mark reimbursable".
const int maxPayerLength = 80;

/// Condition fields (wire values) and the tests each one supports, in the
/// order the condition builder offers them.
const Map<String, List<String>> conditionOperators = <String, List<String>>{
  'description': <String>['contains', 'starts_with', 'equals'],
  'merchant': <String>['is', 'is_not'],
  'amount': <String>['between', 'equals', 'above', 'below'],
  'type': <String>['is'],
  'account': <String>['is'],
  'category': <String>['is', 'is_uncategorized'],
  'tag': <String>['has', 'lacks'],
  'payment_method': <String>['is'],
  'day_of_week': <String>['is'],
  'day_of_month': <String>['is', 'between'],
  'currency': <String>['is'],
  'source': <String>['is'],
};

/// Action kinds (wire values) in the order the action builder offers them.
const List<String> actionKinds = <String>[
  'set_category',
  'set_merchant',
  'add_tags',
  'remove_tags',
  'append_note',
  'mark_reimbursable',
  'assign_envelope',
  'propose_group',
  'notify',
  'stop_processing',
];

/// Where a transaction can come from (wire values).
const List<String> ruleSources = <String>[
  'manual',
  'import',
  'receipt',
  'recurring',
  'integration',
];

/// Transaction types a `type is` condition can name.
const List<String> conditionTransactionTypes = <String>[
  'expense',
  'income',
  'refund',
  'reimbursement',
];

/// The kind of value a condition field compares with.
enum ConditionValueKind {
  /// Literal text (description).
  text,

  /// One of the user's records (merchant, account, category, tag, payment
  /// method).
  reference,

  /// A decimal amount (or two) in a currency.
  amount,

  /// A fixed choice (type, source) or a currency code.
  choice,

  /// A day of the week or month (or a range of days of the month).
  day,

  /// Nothing to enter (category is uncategorized).
  none,
}

/// What [field] with [operatorValue] needs the person to enter.
ConditionValueKind conditionValueKind(String field, String operatorValue) =>
    switch (field) {
      'description' => ConditionValueKind.text,
      'category' when operatorValue == 'is_uncategorized' =>
        ConditionValueKind.none,
      'merchant' ||
      'account' ||
      'category' ||
      'tag' ||
      'payment_method' => ConditionValueKind.reference,
      'amount' => ConditionValueKind.amount,
      'type' || 'source' || 'currency' => ConditionValueKind.choice,
      'day_of_week' || 'day_of_month' => ConditionValueKind.day,
      _ => ConditionValueKind.none,
    };

/// Whether an action of [kind] points at one record ([ActionDraft.refId]).
bool actionNeedsReference(String kind) => switch (kind) {
  'set_category' ||
  'set_merchant' ||
  'assign_envelope' ||
  'propose_group' => true,
  _ => false,
};

/// Whether an action of [kind] names tags.
bool actionNeedsTags(String kind) =>
    kind == 'add_tags' || kind == 'remove_tags';

/// Whether an action of [kind] carries text (note or payer).
bool actionNeedsText(String kind) =>
    kind == 'append_note' || kind == 'mark_reimbursable';

/// One condition being edited (wire values; only the values its field and
/// test use are sent).
@immutable
class ConditionDraft {
  /// Creates the condition.
  const ConditionDraft({
    required this.field,
    required this.operatorValue,
    this.text,
    this.refId,
    this.refName,
    this.amount,
    this.amountTo,
    this.currency,
    this.day,
    this.dayTo,
    this.value,
  });

  /// A new condition on [field] with its first test and sensible values;
  /// amounts and the currency test start in [currency].
  factory ConditionDraft.initial(String field, {String? currency}) {
    final String op = (conditionOperators[field] ?? const <String>['is']).first;
    return switch (field) {
      'type' => ConditionDraft(
        field: field,
        operatorValue: op,
        value: 'expense',
      ),
      'source' => ConditionDraft(
        field: field,
        operatorValue: op,
        value: 'manual',
      ),
      'currency' => ConditionDraft(
        field: field,
        operatorValue: op,
        value: currency,
      ),
      'amount' => ConditionDraft(
        field: field,
        operatorValue: op,
        currency: currency,
      ),
      'day_of_week' ||
      'day_of_month' => ConditionDraft(field: field, operatorValue: op, day: 1),
      _ => ConditionDraft(field: field, operatorValue: op),
    };
  }

  /// Reads a saved condition.
  factory ConditionDraft.fromDto(AutomationConditionDto c) => ConditionDraft(
    field: c.field.json,
    operatorValue: c.operatorValue.json,
    text: c.text,
    refId: c.refId,
    refName: c.refName,
    amount: c.amount,
    amountTo: c.amountTo,
    currency: c.currency,
    day: c.day,
    dayTo: c.dayTo,
    value: c.value,
  );

  /// What the condition looks at (`description`, `amount`, …).
  final String field;

  /// The test (`contains`, `between`, `is`, …).
  final String operatorValue;

  /// Text to look for (description).
  final String? text;

  /// The referenced record.
  final String? refId;

  /// The referenced record's name (for display only).
  final String? refName;

  /// Amount (or the lower amount of `between`), a decimal string.
  final String? amount;

  /// Upper amount of `between`.
  final String? amountTo;

  /// Currency of the amounts.
  final String? currency;

  /// Day of the week (1 = Monday) or of the month.
  final int? day;

  /// Last day of a day-of-month range.
  final int? dayTo;

  /// Fixed value (type, source or currency code).
  final String? value;

  /// What the person enters for this condition.
  ConditionValueKind get valueKind => conditionValueKind(field, operatorValue);

  /// Whether the test compares with a range.
  bool get isRange => operatorValue == 'between';

  /// A copy with other values (null-able values are replaced as given).
  ConditionDraft copyWith({
    String? operatorValue,
    String? text,
    String? refId,
    String? refName,
    String? amount,
    String? amountTo,
    String? currency,
    int? day,
    int? dayTo,
    String? value,
  }) => ConditionDraft(
    field: field,
    operatorValue: operatorValue ?? this.operatorValue,
    text: text ?? this.text,
    refId: refId ?? this.refId,
    refName: refName ?? this.refName,
    amount: amount ?? this.amount,
    amountTo: amountTo ?? this.amountTo,
    currency: currency ?? this.currency,
    day: day ?? this.day,
    dayTo: dayTo ?? this.dayTo,
    value: value ?? this.value,
  );

  /// The same condition with another test; values the new test does not
  /// use are dropped.
  ConditionDraft withOperator(String op) => ConditionDraft(
    field: field,
    operatorValue: op,
    text: text,
    refId: op == 'is_uncategorized' ? null : refId,
    refName: op == 'is_uncategorized' ? null : refName,
    amount: amount,
    amountTo: op == 'between' ? amountTo : null,
    currency: currency,
    day: day,
    dayTo: op == 'between' ? dayTo : null,
    value: value,
  );

  static String? _trim(String? v) {
    final String? t = v?.trim();
    return t == null || t.isEmpty ? null : t;
  }

  /// What is missing or out of order before saving (`required`,
  /// `range_order`), or null.
  String? get issue {
    switch (valueKind) {
      case ConditionValueKind.text:
        return _trim(text) == null ? 'required' : null;
      case ConditionValueKind.reference:
        return refId == null || refId!.isEmpty ? 'required' : null;
      case ConditionValueKind.choice:
        return _trim(value) == null ? 'required' : null;
      case ConditionValueKind.amount:
        final double? from = double.tryParse(_trim(amount) ?? '');
        final double? to = double.tryParse(_trim(amountTo) ?? '');
        if (from == null ||
            from <= 0 ||
            currency == null ||
            (isRange && (to == null || to <= 0))) {
          return 'required';
        }
        return isRange && to! < from ? 'range_order' : null;
      case ConditionValueKind.day:
        if (day == null || (isRange && dayTo == null)) {
          return 'required';
        }
        return isRange && dayTo! < day! ? 'range_order' : null;
      case ConditionValueKind.none:
        return null;
    }
  }

  /// The contract shape: only the values this field and test use.
  AutomationCondition toInput() {
    final ConditionValueKind kind = valueKind;
    return AutomationCondition(
      field: AutomationConditionField.fromJson(field),
      operatorValue: AutomationConditionOperator.fromJson(operatorValue),
      text: kind == ConditionValueKind.text ? (text ?? '') : null,
      refId: kind == ConditionValueKind.reference ? refId : null,
      amount: kind == ConditionValueKind.amount ? _trim(amount) : null,
      amountTo: kind == ConditionValueKind.amount && isRange
          ? _trim(amountTo)
          : null,
      currency: kind == ConditionValueKind.amount ? currency : null,
      day: kind == ConditionValueKind.day ? day : null,
      dayTo: kind == ConditionValueKind.day && isRange ? dayTo : null,
      value: kind == ConditionValueKind.choice ? value : null,
    );
  }
}

/// One action being edited (wire values).
@immutable
class ActionDraft {
  /// Creates the action.
  const ActionDraft({
    required this.kind,
    this.refId,
    this.refName,
    this.tagIds = const <String>[],
    this.tagNames = const <String, String>{},
    this.text,
    this.available = true,
  });

  /// Reads a saved action.
  factory ActionDraft.fromDto(AutomationActionDto a) => ActionDraft(
    kind: a.kind.json,
    refId: a.refId,
    refName: a.refName,
    tagIds: <String>[...?a.tagIds],
    tagNames: <String, String>{
      for (final AutomationRef t in a.tags)
        if (t.name != null) t.id: t.name!,
    },
    text: a.text,
    available: a.available,
  );

  /// What the action does (`set_category`, `notify`, …).
  final String kind;

  /// The record it sets or uses (category, merchant, envelope or group).
  final String? refId;

  /// That record's name (display only).
  final String? refName;

  /// Tags to add or remove.
  final List<String> tagIds;

  /// Names of [tagIds] (display only).
  final Map<String, String> tagNames;

  /// Note to append, or the payer label of "mark reimbursable".
  final String? text;

  /// False when the server says this action is not available here.
  final bool available;

  /// A copy with other values.
  ActionDraft copyWith({
    String? refId,
    String? refName,
    List<String>? tagIds,
    Map<String, String>? tagNames,
    String? text,
  }) => ActionDraft(
    kind: kind,
    refId: refId ?? this.refId,
    refName: refName ?? this.refName,
    tagIds: tagIds ?? this.tagIds,
    tagNames: tagNames ?? this.tagNames,
    text: text ?? this.text,
    available: available,
  );

  /// What is missing before saving (`required`), or null.
  String? get issue {
    if (actionNeedsReference(kind) && (refId == null || refId!.isEmpty)) {
      return 'required';
    }
    if (actionNeedsTags(kind) && tagIds.isEmpty) {
      return 'required';
    }
    if (actionNeedsText(kind) && (text ?? '').trim().isEmpty) {
      return 'required';
    }
    return null;
  }

  /// The contract shape: only the values this kind uses.
  AutomationAction toInput() => AutomationAction(
    kind: AutomationActionKind.fromJson(kind),
    refId: actionNeedsReference(kind) ? refId : null,
    split: kind == 'propose_group' ? AutomationActionSplit.equal : null,
    tagIds: actionNeedsTags(kind) ? tagIds : null,
    text: actionNeedsText(kind) ? (text ?? '').trim() : null,
  );
}

/// A rule being edited.
@immutable
class RuleDraft {
  /// Creates the draft.
  const RuleDraft({
    required this.name,
    required this.conditions,
    required this.actions,
    this.enabled = true,
    this.matchMode = 'all',
    this.sources = const <String>{...ruleSources},
    this.runOnEdit = false,
    this.overwriteManual = false,
  });

  /// A new rule: one description condition and one set-category action.
  factory RuleDraft.initial({String? currency}) => RuleDraft(
    name: '',
    conditions: <ConditionDraft>[
      ConditionDraft.initial('description', currency: currency),
    ],
    actions: const <ActionDraft>[ActionDraft(kind: 'set_category')],
  );

  /// Reads a saved rule.
  factory RuleDraft.fromDto(AutomationRuleDto r) => RuleDraft(
    name: r.name,
    enabled: r.enabled,
    matchMode: r.matchMode == AutomationRuleDtoMatchMode.any ? 'any' : 'all',
    conditions: <ConditionDraft>[
      for (final AutomationConditionDto c in r.conditions)
        ConditionDraft.fromDto(c),
    ],
    actions: <ActionDraft>[
      for (final AutomationActionDto a in r.actions) ActionDraft.fromDto(a),
    ],
    sources: <String>{
      for (final AutomationRuleDtoSourcesItem s in r.sources)
        if (s != AutomationRuleDtoSourcesItem.unrecognized) s.json,
    },
    runOnEdit: r.runOnEdit,
    overwriteManual: r.overwriteManual,
  );

  /// Name (1–80 characters).
  final String name;

  /// Whether the rule runs.
  final bool enabled;

  /// `all` (every condition) or `any` (at least one).
  final String matchMode;

  /// Conditions, 1–10.
  final List<ConditionDraft> conditions;

  /// Actions in order, 1–10.
  final List<ActionDraft> actions;

  /// Sources the rule runs for.
  final Set<String> sources;

  /// Also run when the person edits a transaction.
  final bool runOnEdit;

  /// Change values the person set by hand (off by default).
  final bool overwriteManual;

  /// A copy with other values.
  RuleDraft copyWith({
    String? name,
    bool? enabled,
    String? matchMode,
    List<ConditionDraft>? conditions,
    List<ActionDraft>? actions,
    Set<String>? sources,
    bool? runOnEdit,
    bool? overwriteManual,
  }) => RuleDraft(
    name: name ?? this.name,
    enabled: enabled ?? this.enabled,
    matchMode: matchMode ?? this.matchMode,
    conditions: conditions ?? this.conditions,
    actions: actions ?? this.actions,
    sources: sources ?? this.sources,
    runOnEdit: runOnEdit ?? this.runOnEdit,
    overwriteManual: overwriteManual ?? this.overwriteManual,
  );

  /// What the form must fix before saving, keyed like [ruleErrorKey]
  /// (`name`, `conditions.2`, `actions.0`, `sources`) in form order, with
  /// the contract's detail code (`required`, `range_order`). The server
  /// checks everything again.
  Map<String, String> validate() {
    final Map<String, String> issues = <String, String>{};
    if (name.trim().isEmpty) {
      issues['name'] = 'required';
    }
    for (int i = 0; i < conditions.length; i++) {
      final String? code = conditions[i].issue;
      if (code != null) {
        issues['conditions.$i'] = code;
      }
    }
    for (int i = 0; i < actions.length; i++) {
      final String? code = actions[i].issue;
      if (code != null) {
        issues['actions.$i'] = code;
      }
    }
    if (sources.isEmpty) {
      issues['sources'] = 'required';
    }
    return issues;
  }

  /// Action kinds already used (each kind at most once).
  Set<String> get usedActionKinds => <String>{
    for (final ActionDraft a in actions) a.kind,
  };

  List<String> get _orderedSources => <String>[
    for (final String s in ruleSources)
      if (sources.contains(s)) s,
  ];

  /// The create body.
  AutomationRuleInput toInput() => AutomationRuleInput(
    name: name.trim(),
    enabled: enabled,
    matchMode: AutomationRuleInputMatchMode.fromJson(matchMode),
    conditions: <AutomationCondition>[
      for (final ConditionDraft c in conditions) c.toInput(),
    ],
    actions: <AutomationAction>[
      for (final ActionDraft a in actions) a.toInput(),
    ],
    sources: <AutomationRuleInputSourcesItem>[
      for (final String s in _orderedSources)
        AutomationRuleInputSourcesItem.fromJson(s),
    ],
    runOnEdit: runOnEdit,
    overwriteManual: overwriteManual,
  );

  /// The edit body for the rule at [version] (every field is sent, so the
  /// saved rule is exactly what the person sees).
  AutomationRulePatch toPatch(int version) => AutomationRulePatch(
    version: version,
    name: name.trim(),
    enabled: enabled,
    matchMode: AutomationRulePatchMatchMode.fromJson(matchMode),
    conditions: <AutomationCondition>[
      for (final ConditionDraft c in conditions) c.toInput(),
    ],
    actions: <AutomationAction>[
      for (final ActionDraft a in actions) a.toInput(),
    ],
    sources: <AutomationRulePatchSourcesItem>[
      for (final String s in _orderedSources)
        AutomationRulePatchSourcesItem.fromJson(s),
    ],
    runOnEdit: runOnEdit,
    overwriteManual: overwriteManual,
  );
}

/// Where a validation detail points in the rule form: `name`, `sources`,
/// `match_mode`, `conditions`, `actions`, or one row such as
/// `conditions.2` (from `body.conditions[2].text` or, in a preview,
/// `body.rule.conditions[2].text`). Null for other locations.
String? ruleErrorKey(String? field) {
  if (field == null || !field.startsWith('body.')) {
    return null;
  }
  // A draft preview names the rule's fields under `body.rule.`.
  String rest = field.substring('body.'.length);
  if (rest.startsWith('rule.')) {
    rest = rest.substring('rule.'.length);
  }
  final Match? row = RegExp(r'^(conditions|actions)\[(\d+)\]').firstMatch(rest);
  if (row != null) {
    return '${row.group(1)}.${row.group(2)}';
  }
  final Match? member = RegExp('^[A-Za-z0-9_]+').firstMatch(rest);
  return member?.group(0);
}

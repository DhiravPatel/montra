import 'package:intl/intl.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/automation/domain/automation_rule_draft.dart';

/// Name of a condition field.
String conditionFieldLabel(AppLocalizations l10n, String field) =>
    switch (field) {
      'description' => l10n.autoFieldDescription,
      'merchant' => l10n.autoFieldMerchant,
      'amount' => l10n.autoFieldAmount,
      'type' => l10n.autoFieldType,
      'account' => l10n.autoFieldAccount,
      'category' => l10n.autoFieldCategory,
      'tag' => l10n.autoFieldTag,
      'payment_method' => l10n.autoFieldPaymentMethod,
      'day_of_week' => l10n.autoFieldDayOfWeek,
      'day_of_month' => l10n.autoFieldDayOfMonth,
      'currency' => l10n.autoFieldCurrency,
      'source' => l10n.autoFieldSource,
      _ => field.replaceAll('_', ' '),
    };

/// Name of a condition test.
String conditionOperatorLabel(AppLocalizations l10n, String op) => switch (op) {
  'contains' => l10n.autoOpContains,
  'starts_with' => l10n.autoOpStartsWith,
  'equals' => l10n.autoOpEquals,
  'is' => l10n.autoOpIs,
  'is_not' => l10n.autoOpIsNot,
  'between' => l10n.autoOpBetween,
  'above' => l10n.autoOpAbove,
  'below' => l10n.autoOpBelow,
  'is_uncategorized' => l10n.autoOpIsUncategorized,
  'has' => l10n.autoOpHas,
  'lacks' => l10n.autoOpLacks,
  _ => op.replaceAll('_', ' '),
};

/// Name of an action kind.
String actionKindLabel(AppLocalizations l10n, String kind) => switch (kind) {
  'set_category' => l10n.autoActionSetCategory,
  'set_merchant' => l10n.autoActionSetMerchant,
  'add_tags' => l10n.autoActionAddTags,
  'remove_tags' => l10n.autoActionRemoveTags,
  'append_note' => l10n.autoActionAppendNote,
  'mark_reimbursable' => l10n.autoActionMarkReimbursable,
  'assign_envelope' => l10n.autoActionAssignEnvelope,
  'propose_group' => l10n.autoActionProposeGroup,
  'notify' => l10n.autoActionNotify,
  'stop_processing' => l10n.autoActionStop,
  _ => kind.replaceAll('_', ' '),
};

/// Name of a transaction source.
String ruleSourceLabel(AppLocalizations l10n, String source) =>
    switch (source) {
      'manual' => l10n.autoSourceManual,
      'import' => l10n.autoSourceImport,
      'receipt' => l10n.autoSourceReceipt,
      'recurring' => l10n.autoSourceRecurring,
      'integration' => l10n.autoSourceIntegration,
      _ => source,
    };

/// Name of a transaction type in a condition.
String conditionTypeLabel(AppLocalizations l10n, String type) => switch (type) {
  'expense' => l10n.autoTypeExpense,
  'income' => l10n.autoTypeIncome,
  'refund' => l10n.autoTypeRefund,
  'reimbursement' => l10n.autoTypeReimbursement,
  _ => type,
};

/// Name of a weekday (1 = Monday … 7 = Sunday) in [locale].
String weekdayName(int day, String locale) {
  // 2024-01-01 was a Monday.
  final DateTime date = DateTime(2024, 1, day.clamp(1, 7));
  try {
    return DateFormat.EEEE(locale).format(date);
  } on Object {
    return DateFormat.EEEE().format(date);
  }
}

/// Short summary of a rule for the list: "3 conditions · 2 actions".
String ruleSummary(AppLocalizations l10n, AutomationRuleDto rule) =>
    l10n.autoRuleSummary(rule.conditions.length, rule.actions.length);

/// Name of a run's state.
String runStatusLabel(AppLocalizations l10n, AutomationRunDtoStatus s) =>
    switch (s) {
      AutomationRunDtoStatus.queued => l10n.autoRunQueued,
      AutomationRunDtoStatus.running => l10n.autoRunRunning,
      AutomationRunDtoStatus.completed => l10n.autoRunCompleted,
      AutomationRunDtoStatus.failed => l10n.autoRunFailed,
      AutomationRunDtoStatus.cancelled => l10n.autoRunCancelled,
      AutomationRunDtoStatus.unrecognized => l10n.autoRunUnknown,
    };

/// Tone of a run's state.
StatusTone runStatusTone(AutomationRunDtoStatus s) => switch (s) {
  AutomationRunDtoStatus.completed => StatusTone.positive,
  AutomationRunDtoStatus.failed ||
  AutomationRunDtoStatus.cancelled => StatusTone.caution,
  _ => StatusTone.neutral,
};

/// Name of a run's undo state.
String undoStatusLabel(AppLocalizations l10n, AutomationRunDtoUndoStatus s) =>
    switch (s) {
      AutomationRunDtoUndoStatus.none => l10n.autoUndoNone,
      AutomationRunDtoUndoStatus.queued => l10n.autoUndoQueued,
      AutomationRunDtoUndoStatus.running => l10n.autoUndoRunning,
      AutomationRunDtoUndoStatus.completed => l10n.autoUndoCompleted,
      AutomationRunDtoUndoStatus.failed => l10n.autoUndoFailed,
      AutomationRunDtoUndoStatus.unrecognized => l10n.autoRunUnknown,
    };

/// Whether a run (or its undo) is still working, so its screen polls.
bool runIsActive(AutomationRunDto run) =>
    run.status == AutomationRunDtoStatus.queued ||
    run.status == AutomationRunDtoStatus.running ||
    run.undoStatus == AutomationRunDtoUndoStatus.queued ||
    run.undoStatus == AutomationRunDtoUndoStatus.running;

/// Whether the run itself (not its undo) is still working.
bool runIsWorking(AutomationRunDto run) =>
    run.status == AutomationRunDtoStatus.queued ||
    run.status == AutomationRunDtoStatus.running;

/// Whether a finished run can be undone.
bool runCanUndo(AutomationRunDto run) =>
    (run.status == AutomationRunDtoStatus.completed ||
        run.status == AutomationRunDtoStatus.cancelled) &&
    (run.undoStatus == AutomationRunDtoUndoStatus.none ||
        run.undoStatus == AutomationRunDtoUndoStatus.failed) &&
    run.changed > 0;

/// Progress of a run between 0 and 1, or null before the total is known.
double? runProgress(AutomationRunDto run) {
  if (run.total <= 0) {
    return run.status == AutomationRunDtoStatus.queued ? null : 1;
  }
  return (run.processed / run.total).clamp(0, 1).toDouble();
}

/// Why an action did nothing for a transaction.
String skipReasonLabel(AppLocalizations l10n, AutomationSkipDtoReason r) =>
    switch (r) {
      AutomationSkipDtoReason.manualValue => l10n.autoSkipManualValue,
      AutomationSkipDtoReason.categoryUnavailable =>
        l10n.autoSkipCategoryUnavailable,
      AutomationSkipDtoReason.categoryTypeMismatch =>
        l10n.autoSkipCategoryTypeMismatch,
      AutomationSkipDtoReason.merchantUnavailable =>
        l10n.autoSkipMerchantUnavailable,
      AutomationSkipDtoReason.tagUnavailable => l10n.autoSkipTagUnavailable,
      AutomationSkipDtoReason.notesTooLong => l10n.autoSkipNotesTooLong,
      AutomationSkipDtoReason.actionUnavailable =>
        l10n.autoSkipActionUnavailable,
      AutomationSkipDtoReason.notAnExpense => l10n.autoSkipNotAnExpense,
      AutomationSkipDtoReason.notCashAccount => l10n.autoSkipNotCashAccount,
      AutomationSkipDtoReason.envelopeOtherAccount =>
        l10n.autoSkipEnvelopeOtherAccount,
      AutomationSkipDtoReason.envelopeUnavailable =>
        l10n.autoSkipEnvelopeUnavailable,
      AutomationSkipDtoReason.groupUnavailable => l10n.autoSkipGroupUnavailable,
      AutomationSkipDtoReason.alreadyProposed => l10n.autoSkipAlreadyProposed,
      AutomationSkipDtoReason.notForPast => l10n.autoSkipNotForPast,
      AutomationSkipDtoReason.unrecognized => l10n.autoSkipOther,
    };

/// "Set category skipped: you set it by hand".
String skipText(AppLocalizations l10n, AutomationSkipDto skip) =>
    l10n.autoSkipLine(
      actionKindLabel(l10n, skip.action.json),
      skipReasonLabel(l10n, skip.reason),
    );

/// What an effect (something that is not a field change) does.
String effectText(AppLocalizations l10n, AutomationEffectDto effect) =>
    switch (effect.kind) {
      AutomationEffectDtoKind.proposeGroup => l10n.autoEffectProposal(
        effect.groupName ?? l10n.autoGroupUnknown,
      ),
      AutomationEffectDtoKind.notify => l10n.autoEffectNotify,
      AutomationEffectDtoKind.unrecognized => l10n.autoEffectOther,
    };

String _named(AppLocalizations l10n, AutomationValueDto v) {
  final String? name = v.name;
  if (v.id == null) {
    return l10n.autoValueNone;
  }
  return name == null || name.isEmpty ? l10n.autoValueUnavailable : name;
}

String _envelope(AppLocalizations l10n, AutomationValueDto v) {
  if (v.explicit != true) {
    return l10n.autoEnvelopeNoChoice;
  }
  if (v.id == null) {
    return l10n.autoEnvelopeUnassignedChosen;
  }
  return _named(l10n, v);
}

/// One field change: "Category Food → Groceries", "Added tag Work",
/// "Note added", "Marked reimbursable (Acme Corp)", "Envelope … → Milk".
String changeText(
  AppLocalizations l10n, {
  required String field,
  required AutomationValueDto from,
  required AutomationValueDto to,
  String? tagName,
}) => switch (field) {
  'category' => l10n.autoChangeCategory(_named(l10n, from), _named(l10n, to)),
  'merchant' => l10n.autoChangeMerchant(_named(l10n, from), _named(l10n, to)),
  'tag' when to.present ?? false => l10n.autoChangeTagAdded(
    tagName ?? l10n.autoValueUnavailable,
  ),
  'tag' => l10n.autoChangeTagRemoved(tagName ?? l10n.autoValueUnavailable),
  'notes' => l10n.autoChangeNote,
  'reimbursable' when to.marked ?? false =>
    to.payer == null || to.payer!.isEmpty
        ? l10n.autoChangeReimbursable
        : l10n.autoChangeReimbursablePayer(to.payer!),
  'reimbursable' => l10n.autoChangeNotReimbursable,
  'envelope' => l10n.autoChangeEnvelope(
    _envelope(l10n, from),
    _envelope(l10n, to),
  ),
  _ => l10n.autoChangeOther,
};

/// [changeText] for a preview change.
String previewChangeText(AppLocalizations l10n, AutomationChangeDto c) =>
    changeText(
      l10n,
      field: c.field.json,
      from: c.from,
      to: c.to,
      tagName: c.tagName,
    );

/// [changeText] for a history change.
String historyChangeText(AppLocalizations l10n, AutomationHistoryChangeDto c) =>
    changeText(
      l10n,
      field: c.field.json,
      from: c.from,
      to: c.to,
      tagName: c.tagName,
    );

/// Why a history change was not undone.
String undoSkippedLabel(
  AppLocalizations l10n,
  AutomationHistoryChangeDtoUndoSkippedReason r,
) => switch (r) {
  AutomationHistoryChangeDtoUndoSkippedReason.editedByHand =>
    l10n.autoUndoSkippedEdited,
  AutomationHistoryChangeDtoUndoSkippedReason.changedSince =>
    l10n.autoUndoSkippedChanged,
  AutomationHistoryChangeDtoUndoSkippedReason.unavailable =>
    l10n.autoUndoSkippedUnavailable,
  AutomationHistoryChangeDtoUndoSkippedReason.unrecognized =>
    l10n.autoUndoSkippedOther,
};

/// When a rule acted on a transaction.
String historyTriggerLabel(
  AppLocalizations l10n,
  AutomationHistoryEntryDtoTrigger t,
) => switch (t) {
  AutomationHistoryEntryDtoTrigger.created => l10n.autoTriggerCreated,
  AutomationHistoryEntryDtoTrigger.edited => l10n.autoTriggerEdited,
  AutomationHistoryEntryDtoTrigger.apply => l10n.autoTriggerApply,
  AutomationHistoryEntryDtoTrigger.unrecognized => l10n.autoTriggerOther,
};

/// Name of a proposal's state.
String suggestionStatusLabel(AppLocalizations l10n, String status) =>
    switch (status) {
      'pending' => l10n.autoSuggestionPending,
      'confirmed' => l10n.autoSuggestionConfirmed,
      'dismissed' => l10n.autoSuggestionDismissed,
      'withdrawn' => l10n.autoSuggestionWithdrawn,
      _ => status,
    };

/// The first coded detail of [error], or null.
String? automationErrorCode(Object error) {
  if (error is! ApiException) {
    return null;
  }
  for (final Detail d in error.details) {
    if (d.code != null && d.code!.isNotEmpty) {
      return d.code;
    }
  }
  return null;
}

/// The first detail of [error] with [code], or null.
Detail? automationErrorDetail(Object error, String code) {
  if (error is! ApiException) {
    return null;
  }
  for (final Detail d in error.details) {
    if (d.code == code) {
      return d;
    }
  }
  return null;
}

/// Whether [error] is "not found" (also a record of someone else).
bool isAutomationNotFound(Object error) =>
    error is ApiException && error.code == ErrorObjectCode.notFound;

/// Whether [error] is a stale `version` (reload and try again).
bool isVersionConflict(Object error) =>
    error is ApiException && error.code == ErrorObjectCode.versionConflict;

/// Localized text for an Automation coded detail, or null for codes of
/// other areas. Field codes (`body.conditions[2].text`) are included.
String? automationDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  return switch (detail.code) {
    'rules_changed' => l10n.autoErrRulesChanged,
    'run_in_progress' => l10n.autoErrRunInProgress,
    'run_finished' => l10n.autoErrRunFinished,
    'run_not_finished' => l10n.autoErrRunNotFinished,
    'run_already_undone' => l10n.autoErrRunAlreadyUndone,
    'suggestion_not_pending' => l10n.autoErrSuggestionNotPending,
    'group_unavailable' => l10n.autoErrGroupUnavailable,
    'transaction_not_active' => l10n.autoErrTransactionNotActive,
    'action_unavailable' => l10n.autoErrActionUnavailable,
    'apply_range_too_large' => l10n.autoErrRangeTooLarge(
      p['limit'] ?? '50,000',
    ),
    'record_limit_reached' => l10n.autoErrRuleLimit(p['limit'] ?? '100'),
    'required' => l10n.fieldRequired,
    'too_long' => l10n.fieldTooLong(p['max'] ?? ''),
    'too_many' => l10n.autoErrTooMany(p['max'] ?? '10'),
    'invalid' => l10n.autoErrInvalid,
    'unsupported_operator' => l10n.autoErrUnsupportedOperator,
    'out_of_range' => l10n.autoErrOutOfRange(p['min'] ?? '', p['max'] ?? ''),
    'range_order' => l10n.autoErrRangeOrder,
    'duplicate_action' => l10n.autoErrDuplicateAction,
    'stop_not_last' => l10n.autoErrStopNotLast,
    'contains_secret' => l10n.autoErrContainsSecret,
    'invalid_characters' => l10n.autoErrInvalidCharacters,
    'not_found' => l10n.autoErrReferenceNotFound,
    _ => null,
  };
}

/// [describeError] with the Automation codes localized.
String automationError(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    if (isVersionConflict(error)) {
      return l10n.autoErrVersionConflict;
    }
    for (final Detail d in error.details) {
      if (automationDetailMessage(l10n, d) case final String text) {
        return text;
      }
    }
  }
  return describeError(l10n, error);
}

/// Field errors of a failed save keyed by [ruleErrorKey] (`name`,
/// `conditions.2`, …), and what no field shows.
({Map<String, String> fields, String? general}) ruleFormErrors(
  AppLocalizations l10n,
  Object error,
) {
  if (error is! ApiException || error.code != ErrorObjectCode.validationError) {
    return (
      fields: const <String, String>{},
      general: automationError(l10n, error),
    );
  }
  final Map<String, String> fields = <String, String>{};
  final List<String> unmapped = <String>[];
  for (final Detail d in error.details) {
    final String text =
        automationDetailMessage(l10n, d) ?? detailMessage(l10n, d);
    final String? key = ruleErrorKey(d.field);
    if (key != null) {
      fields.putIfAbsent(key, () => text);
    } else if (text.isNotEmpty) {
      unmapped.add(text);
    }
  }
  return (
    fields: fields,
    general: unmapped.isNotEmpty
        ? unmapped.join('\n')
        : (fields.isEmpty ? automationError(l10n, error) : null),
  );
}

/// The last [days] days, today included (the default preview and apply
/// range: the last 90 days, as the server's preview defaults to).
({String from, String to}) defaultRange({int days = 90, DateTime? now}) {
  final DateTime today = now ?? DateTime.now();
  final DateTime end = DateTime(today.year, today.month, today.day);
  // Calendar arithmetic (not a Duration), so a DST change cannot shift it.
  final DateTime start = DateTime(end.year, end.month, end.day - (days - 1));
  String fmt(DateTime d) =>
      '${d.year.toString().padLeft(4, '0')}-'
      '${d.month.toString().padLeft(2, '0')}-'
      '${d.day.toString().padLeft(2, '0')}';
  return (from: fmt(start), to: fmt(end));
}

/// Whether [kind] is listed as not available here.
bool actionUnavailable(
  String kind,
  List<AutomationRulesDtoUnavailableActionsItem> unavailable,
) => unavailable.any(
  (AutomationRulesDtoUnavailableActionsItem u) => u.json == kind,
);

/// All condition fields in builder order.
List<String> get conditionFields => conditionOperators.keys.toList();

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/accounts/presentation/account_picker.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/automation/domain/automation_display.dart';
import 'package:montra_mobile/features/automation/domain/automation_rule_draft.dart';
import 'package:montra_mobile/features/automation/presentation/rule_pickers.dart';
import 'package:montra_mobile/features/labels/application/labels_providers.dart';
import 'package:montra_mobile/features/labels/presentation/label_pickers.dart';
import 'package:montra_mobile/features/payment_methods/presentation/payment_method_picker.dart';
import 'package:montra_mobile/features/people/presentation/people_pickers.dart';

/// Row menu entries of the builders.
enum BuilderRowAction {
  /// Move the row up.
  moveUp,

  /// Move the row down.
  moveDown,

  /// Remove the row.
  remove,
}

final RegExp _amountPattern = RegExp(r'^\d*([.,]\d{0,4})?$');

/// One condition of the builder: field → test → value(s).
class ConditionRow extends ConsumerStatefulWidget {
  /// Creates the row for [condition] (number [index] of [count]).
  const ConditionRow({
    required this.condition,
    required this.index,
    required this.count,
    required this.onChanged,
    required this.onRemove,
    this.defaultCurrency,
    this.errorText,
    this.focusNode,
    super.key,
  });

  /// The condition.
  final ConditionDraft condition;

  /// Position (0-based).
  final int index;

  /// Number of conditions.
  final int count;

  /// Reports an edited condition.
  final ValueChanged<ConditionDraft> onChanged;

  /// Removes the condition (null when it is the only one).
  final VoidCallback? onRemove;

  /// Currency of new amount and currency conditions.
  final String? defaultCurrency;

  /// The form's or the server's message for this condition.
  final String? errorText;

  /// Groups the value inputs, so the form can move focus to the first one
  /// when this condition is invalid.
  final FocusNode? focusNode;

  @override
  ConsumerState<ConditionRow> createState() => _ConditionRowState();
}

class _ConditionRowState extends ConsumerState<ConditionRow> {
  late final TextEditingController _text = TextEditingController(
    text: widget.condition.text ?? '',
  );
  late final TextEditingController _amount = TextEditingController(
    text: widget.condition.amount ?? '',
  );
  late final TextEditingController _amountTo = TextEditingController(
    text: widget.condition.amountTo ?? '',
  );

  @override
  void dispose() {
    _text.dispose();
    _amount.dispose();
    _amountTo.dispose();
    super.dispose();
  }

  ConditionDraft get _c => widget.condition;

  void _setField(String? field) {
    if (field == null || field == _c.field) {
      return;
    }
    _text.clear();
    _amount.clear();
    _amountTo.clear();
    widget.onChanged(
      ConditionDraft.initial(field, currency: widget.defaultCurrency),
    );
  }

  Future<void> _pickReference() async {
    final Future<RefChoice?> pick = switch (_c.field) {
      'merchant' =>
        showMerchantPicker(
          context,
          selectedId: _c.refId,
          allowCreate: false,
          allowNone: false,
        ).then<RefChoice?>((Picked<MerchantChoice>? p) {
          final MerchantChoice? m = p?.value;
          return m == null || m.id == null ? null : RefChoice(m.id!, m.name);
        }),
      'account' =>
        showAccountPicker(context, selectedId: _c.refId).then<RefChoice?>(
          (AccountDto? a) => a == null ? null : RefChoice(a.id, a.name),
        ),
      'category' =>
        showCategoryPicker(
          context,
          kind: CategoryKindFilter.any,
          selectedId: _c.refId,
          allowNone: false,
        ).then<RefChoice?>((Picked<CategoryDto>? p) {
          final CategoryDto? c = p?.value;
          return c == null ? null : RefChoice(c.id, c.name);
        }),
      'tag' => showRuleTagPicker(context, selectedId: _c.refId),
      'payment_method' =>
        showPaymentMethodPicker(context, selectedId: _c.refId).then<RefChoice?>(
          (Picked<PaymentMethodDto>? p) {
            final PaymentMethodDto? m = p?.value;
            return m == null ? null : RefChoice(m.id, m.label);
          },
        ),
      _ => Future<RefChoice?>.value(),
    };
    final RefChoice? choice = await pick;
    if (choice != null && mounted) {
      widget.onChanged(_c.copyWith(refId: choice.id, refName: choice.name));
    }
  }

  Future<void> _pickCurrency({required bool asValue}) async {
    final String? code = await showCurrencyPicker(
      context,
      selected: asValue ? _c.value : _c.currency,
    );
    if (code != null && mounted) {
      widget.onChanged(
        asValue ? _c.copyWith(value: code) : _c.copyWith(currency: code),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final List<String> ops =
        conditionOperators[_c.field] ?? <String>[_c.operatorValue];
    final int n = widget.index + 1;
    return Card(
      margin: const EdgeInsets.only(bottom: Insets.sm),
      child: Padding(
        padding: const EdgeInsets.all(Insets.sm),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Semantics(
                    header: true,
                    child: Text(
                      l10n.autoConditionNumber(n),
                      style: Theme.of(context).textTheme.titleSmall,
                    ),
                  ),
                ),
                IconButton(
                  tooltip: l10n.autoRemoveCondition(n),
                  onPressed: widget.onRemove,
                  icon: const Icon(Icons.delete_outline),
                ),
              ],
            ),
            DropdownButtonFormField<String>(
              key: ValueKey<String>('cond-field-${widget.index}'),
              initialValue: conditionOperators.containsKey(_c.field)
                  ? _c.field
                  : null,
              isExpanded: true,
              decoration: InputDecoration(labelText: l10n.autoConditionField),
              items: <DropdownMenuItem<String>>[
                for (final String f in conditionFields)
                  DropdownMenuItem<String>(
                    value: f,
                    child: Text(conditionFieldLabel(l10n, f)),
                  ),
              ],
              onChanged: _setField,
            ),
            const SizedBox(height: Insets.sm),
            if (ops.length > 1)
              DropdownButtonFormField<String>(
                key: ValueKey<String>('cond-op-${widget.index}-${_c.field}'),
                initialValue: ops.contains(_c.operatorValue)
                    ? _c.operatorValue
                    : null,
                isExpanded: true,
                decoration: InputDecoration(
                  labelText: l10n.autoConditionOperator,
                ),
                items: <DropdownMenuItem<String>>[
                  for (final String o in ops)
                    DropdownMenuItem<String>(
                      value: o,
                      child: Text(conditionOperatorLabel(l10n, o)),
                    ),
                ],
                onChanged: (String? o) {
                  if (o != null && o != _c.operatorValue) {
                    widget.onChanged(_c.withOperator(o));
                  }
                },
              )
            else
              Text(
                conditionOperatorLabel(l10n, _c.operatorValue),
                style: Theme.of(context).textTheme.bodyMedium,
              ),
            const SizedBox(height: Insets.sm),
            Focus(
              focusNode: widget.focusNode,
              skipTraversal: true,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: _valueInputs(l10n, locale),
              ),
            ),
            if (widget.errorText != null) ...<Widget>[
              const SizedBox(height: Insets.xs),
              Semantics(
                liveRegion: true,
                child: Text(
                  widget.errorText!,
                  style: TextStyle(color: Theme.of(context).colorScheme.error),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }

  List<Widget> _valueInputs(AppLocalizations l10n, String locale) {
    switch (_c.valueKind) {
      case ConditionValueKind.text:
        return <Widget>[
          TextField(
            key: ValueKey<String>('cond-text-${widget.index}'),
            controller: _text,
            maxLength: maxConditionTextLength,
            decoration: InputDecoration(
              labelText: l10n.autoConditionText,
              helperText: l10n.autoConditionTextHelp,
            ),
            onChanged: (String v) => widget.onChanged(_c.copyWith(text: v)),
          ),
        ];
      case ConditionValueKind.reference:
        return <Widget>[
          SelectorField(
            key: ValueKey<String>('cond-ref-${widget.index}'),
            label: conditionFieldLabel(l10n, _c.field),
            value: _c.refId == null
                ? null
                : (_c.refName ?? l10n.autoValueUnavailable),
            placeholder: l10n.autoChoose,
            onTap: _pickReference,
          ),
        ];
      case ConditionValueKind.amount:
        return <Widget>[
          TextField(
            key: ValueKey<String>('cond-amount-${widget.index}'),
            controller: _amount,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            inputFormatters: <TextInputFormatter>[
              FilteringTextInputFormatter.allow(_amountPattern),
            ],
            decoration: InputDecoration(
              labelText: _c.isRange
                  ? l10n.autoConditionAmountFrom
                  : l10n.autoConditionAmount,
            ),
            onChanged: (String v) =>
                widget.onChanged(_c.copyWith(amount: v.replaceAll(',', '.'))),
          ),
          if (_c.isRange) ...<Widget>[
            const SizedBox(height: Insets.sm),
            TextField(
              key: ValueKey<String>('cond-amount-to-${widget.index}'),
              controller: _amountTo,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
              ),
              inputFormatters: <TextInputFormatter>[
                FilteringTextInputFormatter.allow(_amountPattern),
              ],
              decoration: InputDecoration(
                labelText: l10n.autoConditionAmountTo,
              ),
              onChanged: (String v) => widget.onChanged(
                _c.copyWith(amountTo: v.replaceAll(',', '.')),
              ),
            ),
          ],
          const SizedBox(height: Insets.sm),
          SelectorField(
            label: l10n.autoFieldCurrency,
            value: _c.currency,
            placeholder: l10n.autoChoose,
            onTap: () => _pickCurrency(asValue: false),
          ),
        ];
      case ConditionValueKind.choice:
        if (_c.field == 'currency') {
          return <Widget>[
            SelectorField(
              label: l10n.autoFieldCurrency,
              value: _c.value,
              placeholder: l10n.autoChoose,
              onTap: () => _pickCurrency(asValue: true),
            ),
          ];
        }
        final List<String> options = _c.field == 'type'
            ? conditionTransactionTypes
            : ruleSources;
        return <Widget>[
          DropdownButtonFormField<String>(
            key: ValueKey<String>('cond-choice-${widget.index}-${_c.field}'),
            initialValue: options.contains(_c.value) ? _c.value : null,
            isExpanded: true,
            decoration: InputDecoration(
              labelText: conditionFieldLabel(l10n, _c.field),
            ),
            items: <DropdownMenuItem<String>>[
              for (final String o in options)
                DropdownMenuItem<String>(
                  value: o,
                  child: Text(
                    _c.field == 'type'
                        ? conditionTypeLabel(l10n, o)
                        : ruleSourceLabel(l10n, o),
                  ),
                ),
            ],
            onChanged: (String? v) {
              if (v != null) {
                widget.onChanged(_c.copyWith(value: v));
              }
            },
          ),
        ];
      case ConditionValueKind.day:
        final bool week = _c.field == 'day_of_week';
        final List<int> days = <int>[
          for (int d = 1; d <= (week ? 7 : 31); d++) d,
        ];
        String dayLabel(int d) => week ? weekdayName(d, locale) : '$d';
        return <Widget>[
          DropdownButtonFormField<int>(
            key: ValueKey<String>('cond-day-${widget.index}-${_c.field}'),
            initialValue: days.contains(_c.day) ? _c.day : null,
            isExpanded: true,
            decoration: InputDecoration(
              labelText: _c.isRange
                  ? l10n.autoConditionDayFrom
                  : l10n.autoConditionDay,
            ),
            items: <DropdownMenuItem<int>>[
              for (final int d in days)
                DropdownMenuItem<int>(value: d, child: Text(dayLabel(d))),
            ],
            onChanged: (int? v) {
              if (v != null) {
                widget.onChanged(_c.copyWith(day: v));
              }
            },
          ),
          if (_c.isRange) ...<Widget>[
            const SizedBox(height: Insets.sm),
            DropdownButtonFormField<int>(
              key: ValueKey<String>('cond-day-to-${widget.index}'),
              initialValue: days.contains(_c.dayTo) ? _c.dayTo : null,
              isExpanded: true,
              decoration: InputDecoration(labelText: l10n.autoConditionDayTo),
              items: <DropdownMenuItem<int>>[
                for (final int d in days)
                  DropdownMenuItem<int>(value: d, child: Text(dayLabel(d))),
              ],
              onChanged: (int? v) {
                if (v != null) {
                  widget.onChanged(_c.copyWith(dayTo: v));
                }
              },
            ),
          ],
        ];
      case ConditionValueKind.none:
        return const <Widget>[];
    }
  }
}

/// One action of the builder (actions run in order).
class ActionRow extends ConsumerStatefulWidget {
  /// Creates the row for [action] (number [index] of [count]).
  const ActionRow({
    required this.action,
    required this.index,
    required this.count,
    required this.available,
    required this.onChanged,
    required this.onRowAction,
    this.errorText,
    this.focusNode,
    super.key,
  });

  /// The action.
  final ActionDraft action;

  /// Position (0-based).
  final int index;

  /// Number of actions.
  final int count;

  /// False when the server says this action is not available here.
  final bool available;

  /// Reports an edited action.
  final ValueChanged<ActionDraft> onChanged;

  /// Moves or removes the row.
  final ValueChanged<BuilderRowAction> onRowAction;

  /// The form's or the server's message for this action.
  final String? errorText;

  /// Groups the action's inputs, so the form can move focus to the first
  /// one when this action is invalid.
  final FocusNode? focusNode;

  @override
  ConsumerState<ActionRow> createState() => _ActionRowState();
}

class _ActionRowState extends ConsumerState<ActionRow> {
  late final TextEditingController _text = TextEditingController(
    text: widget.action.text ?? '',
  );

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  ActionDraft get _a => widget.action;

  Future<void> _pickReference() async {
    final Future<RefChoice?> pick = switch (_a.kind) {
      'set_category' =>
        showCategoryPicker(
          context,
          kind: CategoryKindFilter.any,
          selectedId: _a.refId,
          allowNone: false,
        ).then<RefChoice?>((Picked<CategoryDto>? p) {
          final CategoryDto? c = p?.value;
          return c == null ? null : RefChoice(c.id, c.name);
        }),
      'set_merchant' =>
        showMerchantPicker(
          context,
          selectedId: _a.refId,
          allowCreate: false,
          allowNone: false,
        ).then<RefChoice?>((Picked<MerchantChoice>? p) {
          final MerchantChoice? m = p?.value;
          return m == null || m.id == null ? null : RefChoice(m.id!, m.name);
        }),
      'assign_envelope' => showRuleEnvelopePicker(
        context,
        selectedId: _a.refId,
      ),
      'propose_group' =>
        showGroupPicker(
          context,
          selectedId: _a.refId,
          allowNone: false,
        ).then<RefChoice?>((Picked<GroupDto>? p) {
          final GroupDto? g = p?.value;
          return g == null ? null : RefChoice(g.id, g.name);
        }),
      _ => Future<RefChoice?>.value(),
    };
    final RefChoice? choice = await pick;
    if (choice != null && mounted) {
      widget.onChanged(_a.copyWith(refId: choice.id, refName: choice.name));
    }
  }

  Future<void> _pickTags() async {
    final Set<String>? ids = await showTagMultiPicker(
      context,
      selectedIds: _a.tagIds.toSet(),
    );
    if (ids == null || !mounted) {
      return;
    }
    final Map<String, String> names = <String, String>{
      ..._a.tagNames,
      for (final TagDto t in ref.read(tagsProvider).value ?? const <TagDto>[])
        if (ids.contains(t.id)) t.id: t.name,
    };
    widget.onChanged(
      _a.copyWith(tagIds: ids.take(maxActionTags).toList(), tagNames: names),
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final int n = widget.index + 1;
    final String label = actionKindLabel(l10n, _a.kind);
    return Card(
      margin: const EdgeInsets.only(bottom: Insets.sm),
      child: Padding(
        padding: const EdgeInsets.all(Insets.sm),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Semantics(
                    header: true,
                    child: Text(
                      l10n.autoActionNumber(n, label),
                      style: Theme.of(context).textTheme.titleSmall,
                    ),
                  ),
                ),
                PopupMenuButton<BuilderRowAction>(
                  tooltip: l10n.autoActionMenu(n),
                  onSelected: widget.onRowAction,
                  itemBuilder: (BuildContext context) =>
                      <PopupMenuEntry<BuilderRowAction>>[
                        if (widget.index > 0)
                          PopupMenuItem<BuilderRowAction>(
                            value: BuilderRowAction.moveUp,
                            child: Text(l10n.autoMoveUp),
                          ),
                        if (widget.index < widget.count - 1)
                          PopupMenuItem<BuilderRowAction>(
                            value: BuilderRowAction.moveDown,
                            child: Text(l10n.autoMoveDown),
                          ),
                        if (widget.count > 1)
                          PopupMenuItem<BuilderRowAction>(
                            value: BuilderRowAction.remove,
                            child: Text(l10n.autoRemove),
                          ),
                      ],
                ),
              ],
            ),
            if (!widget.available) ...<Widget>[
              StatusLabel(
                text: l10n.autoNotAvailableHere,
                tone: StatusTone.caution,
                icon: Icons.block_outlined,
              ),
              const SizedBox(height: Insets.xs),
            ],
            Focus(
              focusNode: widget.focusNode,
              skipTraversal: true,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: _inputs(l10n),
              ),
            ),
            if (widget.errorText != null) ...<Widget>[
              const SizedBox(height: Insets.xs),
              Semantics(
                liveRegion: true,
                child: Text(
                  widget.errorText!,
                  style: TextStyle(color: Theme.of(context).colorScheme.error),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }

  List<Widget> _inputs(AppLocalizations l10n) {
    final String kind = _a.kind;
    if (actionNeedsReference(kind)) {
      return <Widget>[
        SelectorField(
          key: ValueKey<String>('action-ref-${widget.index}'),
          label: switch (kind) {
            'set_category' => l10n.autoFieldCategory,
            'set_merchant' => l10n.autoFieldMerchant,
            'assign_envelope' => l10n.autoEnvelopeLabel,
            _ => l10n.autoGroupLabel,
          },
          value: _a.refId == null
              ? null
              : (_a.refName ?? l10n.autoValueUnavailable),
          placeholder: l10n.autoChoose,
          helperText: switch (kind) {
            'assign_envelope' => l10n.autoEnvelopeHelp,
            'propose_group' => l10n.autoProposeHelp,
            _ => null,
          },
          onTap: _pickReference,
        ),
      ];
    }
    if (actionNeedsTags(kind)) {
      final List<String> names = <String>[
        for (final String id in _a.tagIds)
          _a.tagNames[id] ?? l10n.autoValueUnavailable,
      ];
      return <Widget>[
        SelectorField(
          key: ValueKey<String>('action-tags-${widget.index}'),
          label: l10n.autoTagsLabel,
          value: names.isEmpty ? null : names.join(', '),
          placeholder: l10n.autoChoose,
          onTap: _pickTags,
        ),
      ];
    }
    if (actionNeedsText(kind)) {
      final bool note = kind == 'append_note';
      return <Widget>[
        TextField(
          key: ValueKey<String>('action-text-${widget.index}'),
          controller: _text,
          maxLength: note ? maxNoteLength : maxPayerLength,
          minLines: note ? 2 : 1,
          maxLines: note ? 4 : 1,
          decoration: InputDecoration(
            labelText: note ? l10n.autoNoteLabel : l10n.autoPayerLabel,
            helperText: note ? l10n.autoNoteHelp : l10n.autoPayerHelp,
          ),
          onChanged: (String v) => widget.onChanged(_a.copyWith(text: v)),
        ),
      ];
    }
    return <Widget>[
      Text(
        kind == 'notify' ? l10n.autoNotifyHelp : l10n.autoStopHelp,
        style: Theme.of(context).textTheme.bodyMedium,
      ),
    ];
  }
}

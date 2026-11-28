import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/cash_count.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/amount_input.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/denomination_counter.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/cash_drawer/application/cash_drawer_providers.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/cash_drawer/domain/cash_drawer_display.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/cash_drawer_widgets.dart';
import 'package:montra_mobile/features/labels/application/labels_providers.dart';
import 'package:montra_mobile/features/labels/presentation/label_pickers.dart';

/// Reads [text] typed in the user's notation as an exact amount with
/// [exponent] decimals (null when it is not one).
String? readCashAmount(
  BuildContext context,
  WidgetRef ref,
  String text,
  int exponent, {
  bool allowZero = false,
}) => AmountInput.parseForLocale(
  text,
  exponent: exponent,
  locale: numberLocaleOf(context, ref),
  allowZero: allowZero,
).value;

/// An exact amount field in [currency] (validation is the caller's).
class CashAmountField extends StatelessWidget {
  /// Creates the field.
  const CashAmountField({
    required this.controller,
    required this.label,
    required this.currency,
    this.errorText,
    this.helperText,
    this.onChanged,
    this.decimals = true,
    super.key,
  });

  /// Text controller.
  final TextEditingController controller;

  /// Label.
  final String label;

  /// ISO code shown after the amount.
  final String currency;

  /// Error text.
  final String? errorText;

  /// Helper text.
  final String? helperText;

  /// Change callback.
  final ValueChanged<String>? onChanged;

  /// Whether the currency has minor units.
  final bool decimals;

  @override
  Widget build(BuildContext context) => TextField(
    controller: controller,
    keyboardType: TextInputType.numberWithOptions(decimal: decimals),
    inputFormatters: <TextInputFormatter>[AmountInput.formatter()],
    autocorrect: false,
    enableSuggestions: false,
    onChanged: onChanged,
    decoration: InputDecoration(
      labelText: label,
      helperText: helperText,
      helperMaxLines: 3,
      errorText: errorText,
      errorMaxLines: 3,
      suffixText: currency,
    ),
  );
}

/// [minor] of the board's currency as display text.
String _boardMoney(
  BuildContext context,
  WidgetRef ref,
  CashEnvelopeBoardDto board,
  BigInt minor,
) => formatMoney(
  context,
  ref,
  countedMoney(
    minor,
    CashCount.exponentOfAmount(board.balance.amount),
    board.currency,
  ),
);

/// Opens the envelope form: a new envelope, or [envelope] to edit.
Future<void> showEnvelopeForm(
  BuildContext context, {
  required CashEnvelopeBoardDto board,
  CashEnvelopeDto? envelope,
}) => showCashSheet<void>(
  context,
  builder: (_) => EnvelopeFormSheet(board: board, envelope: envelope),
);

/// Adds or edits an envelope: name, colour, optional monthly target and
/// category, and the monthly reset.
class EnvelopeFormSheet extends ConsumerStatefulWidget {
  /// Creates the form.
  const EnvelopeFormSheet({required this.board, this.envelope, super.key});

  /// The board the envelope belongs to.
  final CashEnvelopeBoardDto board;

  /// The envelope to edit (null adds one).
  final CashEnvelopeDto? envelope;

  @override
  ConsumerState<EnvelopeFormSheet> createState() => _EnvelopeFormSheetState();
}

class _EnvelopeFormSheetState extends ConsumerState<EnvelopeFormSheet> {
  /// The envelope being edited: after a conflict, its fresh version.
  late CashEnvelopeDto? _envelope = widget.envelope;
  late final TextEditingController _name = TextEditingController(
    text: widget.envelope?.name ?? '',
  );
  late final TextEditingController _target = TextEditingController(
    text: widget.envelope?.monthlyTarget?.amount ?? '',
  );
  final IdempotentSubmission _submission = IdempotentSubmission();
  late String _color =
      widget.envelope?.color ??
      envelopeColors[widget.board.envelopes.length % envelopeColors.length];
  late String? _categoryId = widget.envelope?.categoryId;
  late String? _categoryName = widget.envelope?.categoryName;
  late bool _reset = widget.envelope?.resetMonthly ?? false;
  late bool _returnLeftover =
      widget.envelope?.resetLeftover ==
      CashEnvelopeDtoResetLeftover.returnValue;
  String? _nameError;
  String? _targetError;
  String? _error;
  String? _notice;

  /// Archived or removed elsewhere: it cannot be saved any more.
  bool _gone = false;

  @override
  void dispose() {
    _name.dispose();
    _target.dispose();
    super.dispose();
  }

  void _fill(CashEnvelopeDto e) {
    _name.text = e.name;
    _target.text = e.monthlyTarget?.amount ?? '';
    _color = e.color;
    _categoryId = e.categoryId;
    _categoryName = e.categoryName;
    _reset = e.resetMonthly;
    _returnLeftover =
        e.resetLeftover == CashEnvelopeDtoResetLeftover.returnValue;
    _nameError = null;
    _targetError = null;
  }

  /// Loads the envelope as it is now after it changed elsewhere: its fresh
  /// version and values come into the form, or it is gone.
  Future<void> _reload(String id) async {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    cashDrawerChanged(ref);
    try {
      final CashEnvelopeBoardDto board = await ref
          .read(cashDrawerApiProvider)
          .board(widget.board.accountId);
      if (!mounted) {
        return;
      }
      CashEnvelopeDto? fresh;
      for (final CashEnvelopeDto e in activeEnvelopes(board)) {
        if (e.id == id) {
          fresh = e;
        }
      }
      setState(() {
        if (fresh == null) {
          _gone = true;
          _notice = null;
          _error = l10n.cashDrawerEnvelopesGone;
        } else {
          _envelope = fresh;
          _fill(fresh);
          _error = null;
          _notice = l10n.cashDrawerEnvelopesReloaded;
        }
      });
    } on ApiException catch (error) {
      if (mounted) {
        setState(
          () => _error = cashDrawerErrorMessage(
            l10n,
            error,
            locale: locale,
            currency: widget.board.currency,
          ),
        );
      }
    }
  }

  Future<void> _pickCategory() async {
    final Picked<CategoryDto>? picked = await showCategoryPicker(
      context,
      kind: CategoryKindFilter.spending,
      selectedId: _categoryId,
    );
    if (picked != null && mounted) {
      setState(() {
        _categoryId = picked.value?.id;
        _categoryName = picked.value?.name;
      });
    }
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String name = _name.text.trim();
    String? target;
    final String targetText = _target.text.trim();
    setState(() {
      _nameError = name.isEmpty ? l10n.cashDrawerEnvelopesNameRequired : null;
      _targetError = null;
      _error = null;
      _notice = null;
    });
    if (targetText.isNotEmpty) {
      target = readCashAmount(
        context,
        ref,
        targetText,
        CashCount.exponentOfAmount(widget.board.balance.amount),
      );
      if (target == null) {
        setState(() => _targetError = l10n.cashDrawerEnvelopesTargetInvalid);
      }
    }
    if (name.isEmpty || (targetText.isNotEmpty && target == null)) {
      return;
    }
    final CashDrawerApi api = ref.read(cashDrawerApiProvider);
    final CashEnvelopeDto? envelope = _envelope;
    try {
      if (envelope == null) {
        final CashEnvelopeInput input = CashEnvelopeInput(
          name: name,
          color: _color,
          monthlyTarget: target,
          categoryId: _categoryId,
          resetMonthly: _reset,
          resetLeftover: _returnLeftover
              ? CashEnvelopeInputResetLeftover.returnValue
              : CashEnvelopeInputResetLeftover.keep,
        );
        await api.createEnvelope(
          widget.board.accountId,
          input,
          key: _submission.keyFor(input.toJson()),
        );
        _submission.reset();
      } else {
        await api.updateEnvelope(
          envelope.id,
          CashEnvelopePatch(
            version: envelope.version,
            name: name,
            color: _color,
            monthlyTarget: target ?? '',
            resetMonthly: _reset,
            resetLeftover: _returnLeftover
                ? CashEnvelopePatchResetLeftover.returnValue
                : CashEnvelopePatchResetLeftover.keep,
            categoryId: _categoryId,
            clearCategory: _categoryId == null ? true : null,
          ),
        );
      }
      if (!mounted) {
        return;
      }
      cashDrawerChanged(ref);
      showSnack(context, l10n.cashDrawerEnvelopesSaved);
      Navigator.of(context).pop();
    } on ApiException catch (error) {
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (!mounted) {
        return;
      }
      // Changed, archived or removed elsewhere: reload it and say so.
      if (envelope != null &&
          (error.code == ErrorObjectCode.versionConflict ||
              error.code == ErrorObjectCode.notFound ||
              cashRuleCode(error) == 'envelope_archived')) {
        await _reload(envelope.id);
        return;
      }
      setState(
        () => _error = cashDrawerErrorMessage(
          l10n,
          error,
          locale: locale,
          currency: widget.board.currency,
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? notice = _notice;
    return SheetForm(
      title: widget.envelope == null
          ? l10n.cashDrawerEnvelopesAddTitle
          : l10n.cashDrawerEnvelopesEditTitle,
      description: l10n.cashDrawerEnvelopesFormHelp,
      error: _error,
      children: <Widget>[
        if (notice != null) ...<Widget>[
          Semantics(
            liveRegion: true,
            child: NoticeBanner(tone: NoticeTone.warning, message: notice),
          ),
          const SizedBox(height: Insets.md),
        ],
        TextField(
          controller: _name,
          maxLength: 60,
          textCapitalization: TextCapitalization.sentences,
          decoration: InputDecoration(
            labelText: l10n.cashDrawerEnvelopesName,
            errorText: _nameError,
          ),
        ),
        const SizedBox(height: Insets.sm),
        Semantics(
          header: true,
          child: Text(
            l10n.cashDrawerEnvelopesColor,
            style: Theme.of(context).textTheme.titleSmall,
          ),
        ),
        const SizedBox(height: Insets.xs),
        Wrap(
          spacing: Insets.sm,
          runSpacing: Insets.sm,
          children: <Widget>[
            for (int i = 0; i < envelopeColors.length; i++)
              ChoiceChip(
                avatar: EnvelopeSwatch(envelopeColors[i]),
                label: Text(l10n.cashDrawerEnvelopesColorN(i + 1)),
                selected: _color.toUpperCase() == envelopeColors[i],
                onSelected: (_) => setState(() => _color = envelopeColors[i]),
              ),
          ],
        ),
        const SizedBox(height: Insets.md),
        CashAmountField(
          controller: _target,
          label: l10n.cashDrawerEnvelopesTarget,
          currency: widget.board.currency,
          errorText: _targetError,
        ),
        const SizedBox(height: Insets.md),
        SelectorField(
          label: l10n.cashDrawerEnvelopesCategory,
          value: _categoryName,
          placeholder: l10n.cashDrawerEnvelopesNoCategory,
          helperText: l10n.cashDrawerEnvelopesCategoryHelp,
          icon: Icons.category_outlined,
          onTap: _pickCategory,
          onClear: _categoryId == null
              ? null
              : () => setState(() {
                  _categoryId = null;
                  _categoryName = null;
                }),
        ),
        const SizedBox(height: Insets.sm),
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          title: Text(l10n.cashDrawerEnvelopesReset),
          value: _reset,
          onChanged: (bool v) => setState(() => _reset = v),
        ),
        if (_reset) ...<Widget>[
          Text(l10n.cashDrawerEnvelopesLeftover),
          RadioGroup<bool>(
            groupValue: _returnLeftover,
            onChanged: (bool? v) =>
                setState(() => _returnLeftover = v ?? false),
            child: Column(
              children: <Widget>[
                RadioListTile<bool>(
                  contentPadding: EdgeInsets.zero,
                  value: false,
                  title: Text(l10n.cashDrawerEnvelopesLeftoverKeep),
                ),
                RadioListTile<bool>(
                  contentPadding: EdgeInsets.zero,
                  value: true,
                  title: Text(l10n.cashDrawerEnvelopesLeftoverReturn),
                ),
              ],
            ),
          ),
        ],
        const SizedBox(height: Insets.md),
        SubmitButton(
          label: l10n.cashDrawerEnvelopesSave,
          onPressed: _gone ? null : _save,
        ),
      ],
    );
  }
}

/// Opens "Fill envelopes".
Future<void> showSplitSheet(
  BuildContext context, {
  required CashEnvelopeBoardDto board,
}) => showCashSheet<void>(context, builder: (_) => SplitSheet(board: board));

/// Fill envelopes: how much each active envelope holds; what is left stays
/// in Unassigned. The shares and Unassigned always add up to the balance
/// exactly, and a split that would leave Unassigned below zero cannot be
/// saved.
class SplitSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const SplitSheet({required this.board, super.key});

  /// The board.
  final CashEnvelopeBoardDto board;

  @override
  ConsumerState<SplitSheet> createState() => _SplitSheetState();
}

class _SplitSheetState extends ConsumerState<SplitSheet> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  late final List<CashEnvelopeDto> _envelopes = activeEnvelopes(widget.board);
  late final Map<String, TextEditingController> _amounts =
      <String, TextEditingController>{
        for (final CashEnvelopeDto e in _envelopes)
          e.id: TextEditingController(
            text: e.balance.amount.startsWith('-') ? '0' : e.balance.amount,
          ),
      };
  String? _error;

  int get _exponent => CashCount.exponentOfAmount(widget.board.balance.amount);

  @override
  void dispose() {
    for (final TextEditingController c in _amounts.values) {
      c.dispose();
    }
    super.dispose();
  }

  /// Each envelope's share as an exact decimal (null when invalid).
  Map<String, String?> _shares() => <String, String?>{
    for (final CashEnvelopeDto e in _envelopes)
      e.id: readCashAmount(
        context,
        ref,
        _amounts[e.id]!.text,
        _exponent,
        allowZero: true,
      ),
  };

  BigInt _unassigned(Map<String, String?> shares) {
    BigInt assigned = BigInt.zero;
    for (final String? s in shares.values) {
      if (s != null) {
        assigned += CashCount.toMinor(s, _exponent);
      }
    }
    return CashCount.toMinor(widget.board.balance.amount, _exponent) - assigned;
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final Map<String, String?> shares = _shares();
    final BigInt unassigned = _unassigned(shares);
    if (shares.values.any((String? s) => s == null) || unassigned.isNegative) {
      return;
    }
    final CashSplitInput input = CashSplitInput(
      balance: widget.board.balance.amount,
      unassigned: CashCount.toDecimal(unassigned, _exponent),
      envelopes: <CashSplitShare>[
        for (final CashEnvelopeDto e in _envelopes)
          CashSplitShare(envelopeId: e.id, amount: shares[e.id]!),
      ],
    );
    setState(() => _error = null);
    try {
      await ref
          .read(cashDrawerApiProvider)
          .split(
            widget.board.accountId,
            input,
            key: _submission.keyFor(input.toJson()),
          );
      _submission.reset();
      if (!mounted) {
        return;
      }
      cashDrawerChanged(ref);
      showSnack(context, l10n.cashDrawerSplitSaved);
      Navigator.of(context).pop();
    } on ApiException catch (error) {
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (isStaleCashData(error)) {
        cashDrawerChanged(ref);
      }
      if (mounted) {
        setState(
          () => _error = cashDrawerErrorMessage(
            l10n,
            error,
            locale: locale,
            currency: widget.board.currency,
          ),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final Map<String, String?> shares = _shares();
    final bool allValid = shares.values.every((String? s) => s != null);
    final BigInt unassigned = _unassigned(shares);
    final String unassignedText = _boardMoney(
      context,
      ref,
      widget.board,
      unassigned,
    );
    return SheetForm(
      title: l10n.cashDrawerSplitTitle,
      description: l10n.cashDrawerSplitDescription,
      error: _error,
      children: <Widget>[
        Text(
          l10n.cashDrawerSplitBalanceValue(
            formatMoney(context, ref, widget.board.balance),
          ),
          style: theme.textTheme.titleMedium,
        ),
        const SizedBox(height: Insets.md),
        for (final CashEnvelopeDto e in _envelopes) ...<Widget>[
          CashAmountField(
            key: ValueKey<String>('split-${e.id}'),
            controller: _amounts[e.id]!,
            label: e.name,
            currency: widget.board.currency,
            decimals: _exponent > 0,
            errorText: shares[e.id] == null
                ? l10n.cashDrawerSplitAmountInvalid
                : null,
            onChanged: (_) => setState(() {}),
          ),
          const SizedBox(height: Insets.sm),
        ],
        Card(
          margin: EdgeInsets.zero,
          color: theme.colorScheme.surfaceContainerHighest,
          child: Semantics(
            liveRegion: true,
            child: Padding(
              padding: const EdgeInsets.all(Insets.md),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    l10n.cashDrawerSplitUnassignedValue(unassignedText),
                    key: const ValueKey<String>('split-unassigned'),
                    style: theme.textTheme.titleMedium,
                  ),
                  if (unassigned.isNegative)
                    Text(
                      l10n.cashDrawerSplitOverBudget,
                      style: theme.textTheme.bodyMedium?.copyWith(
                        color: theme.colorScheme.error,
                      ),
                    ),
                ],
              ),
            ),
          ),
        ),
        const SizedBox(height: Insets.md),
        SubmitButton(
          label: l10n.cashDrawerSplitSave,
          onPressed: allValid && !unassigned.isNegative ? _save : null,
        ),
      ],
    );
  }
}

/// Opens "Move money".
Future<void> showMoveSheet(
  BuildContext context, {
  required CashEnvelopeBoardDto board,
}) => showCashSheet<void>(context, builder: (_) => MoveSheet(board: board));

/// Picks an envelope of [board] or Unassigned (null). Returns
/// `Picked(null)` for Unassigned and null when dismissed.
Future<Picked<String>?> pickEnvelope(
  BuildContext context, {
  required CashEnvelopeBoardDto board,
  required String title,
  String? selected,
  Set<String?> exclude = const <String?>{},
}) async {
  final AppLocalizations l10n = context.l10n;
  const String unassigned = '';
  final String? chosen = await showOptionSheet<String>(
    context,
    title: title,
    selected: selected ?? unassigned,
    options: <SheetOption<String>>[
      if (!exclude.contains(null))
        SheetOption<String>(
          value: unassigned,
          label: l10n.cashDrawerEnvelopesUnassigned,
          icon: Icons.inbox_outlined,
        ),
      for (final CashEnvelopeDto e in activeEnvelopes(board))
        if (!exclude.contains(e.id))
          SheetOption<String>(
            value: e.id,
            label: e.name,
            icon: Icons.mail_outline,
          ),
    ],
  );
  if (chosen == null) {
    return null;
  }
  return Picked<String>(chosen.isEmpty ? null : chosen);
}

/// Moves money between two envelopes (or Unassigned); not a transaction.
class MoveSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const MoveSheet({required this.board, super.key});

  /// The board.
  final CashEnvelopeBoardDto board;

  @override
  ConsumerState<MoveSheet> createState() => _MoveSheetState();
}

class _MoveSheetState extends ConsumerState<MoveSheet> {
  final TextEditingController _amount = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  String? _from;
  late String? _to = activeEnvelopes(widget.board).firstOrNull?.id;
  String? _amountError;
  String? _error;

  @override
  void dispose() {
    _amount.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    if (_from == _to) {
      setState(() => _amountError = l10n.cashDrawerMoveSame);
      return;
    }
    final String? amount = readCashAmount(
      context,
      ref,
      _amount.text,
      CashCount.exponentOfAmount(widget.board.balance.amount),
    );
    if (amount == null) {
      setState(() => _amountError = l10n.cashDrawerMoveAmountInvalid);
      return;
    }
    setState(() {
      _amountError = null;
      _error = null;
    });
    final CashMoveInput input = CashMoveInput(
      amount: amount,
      fromEnvelopeId: _from,
      toEnvelopeId: _to,
    );
    try {
      await ref
          .read(cashDrawerApiProvider)
          .move(
            widget.board.accountId,
            input,
            key: _submission.keyFor(input.toJson()),
          );
      _submission.reset();
      if (!mounted) {
        return;
      }
      cashDrawerChanged(ref);
      showSnack(context, l10n.cashDrawerMoveSaved);
      Navigator.of(context).pop();
    } on ApiException catch (error) {
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (mounted) {
        setState(
          () => _error = cashDrawerErrorMessage(
            l10n,
            error,
            locale: locale,
            currency: widget.board.currency,
          ),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return SheetForm(
      title: l10n.cashDrawerMoveTitle,
      description: l10n.cashDrawerMoveDescription,
      error: _error,
      children: <Widget>[
        SelectorField(
          label: l10n.cashDrawerMoveFrom,
          value: envelopeNameOf(l10n, widget.board, _from),
          icon: Icons.outbox_outlined,
          onTap: () async {
            final Picked<String>? p = await pickEnvelope(
              context,
              board: widget.board,
              title: l10n.cashDrawerMoveFrom,
              selected: _from,
            );
            if (p != null && mounted) {
              setState(() => _from = p.value);
            }
          },
        ),
        const SizedBox(height: Insets.md),
        SelectorField(
          label: l10n.cashDrawerMoveTo,
          value: envelopeNameOf(l10n, widget.board, _to),
          icon: Icons.move_to_inbox_outlined,
          onTap: () async {
            final Picked<String>? p = await pickEnvelope(
              context,
              board: widget.board,
              title: l10n.cashDrawerMoveTo,
              selected: _to,
            );
            if (p != null && mounted) {
              setState(() => _to = p.value);
            }
          },
        ),
        const SizedBox(height: Insets.md),
        CashAmountField(
          controller: _amount,
          label: l10n.cashDrawerMoveAmount,
          currency: widget.board.currency,
          errorText: _amountError,
        ),
        const SizedBox(height: Insets.md),
        SubmitButton(label: l10n.cashDrawerMoveSave, onPressed: _save),
      ],
    );
  }
}

/// Opens "Add a cash expense".
Future<void> showCashExpenseSheet(
  BuildContext context, {
  required CashEnvelopeBoardDto board,
}) => showCashSheet<void>(
  context,
  builder: (_) => CashExpenseSheet(board: board),
);

enum _EnvelopeMode { byDefault, unassigned, envelope }

/// A cash expense paid from an envelope: the default is the envelope
/// linked to the category, else Unassigned. When the envelope would go
/// below zero the person is warned and can take the missing amount from
/// another envelope (or Unassigned), or let it go below zero.
class CashExpenseSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const CashExpenseSheet({required this.board, super.key});

  /// The board.
  final CashEnvelopeBoardDto board;

  @override
  ConsumerState<CashExpenseSheet> createState() => _CashExpenseSheetState();
}

class _CashExpenseSheetState extends ConsumerState<CashExpenseSheet> {
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _note = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  String? _categoryId;
  String? _categoryName;
  _EnvelopeMode _mode = _EnvelopeMode.byDefault;
  String? _envelopeId;
  String? _coverId;
  String _date = LocalDates.format(LocalDates.today());
  ({String available, String shortfall})? _warning;
  String? _amountError;
  String? _error;

  @override
  void dispose() {
    _amount.dispose();
    _note.dispose();
    super.dispose();
  }

  CashEnvelopeDto? get _linked {
    if (_categoryId == null) {
      return null;
    }
    for (final CashEnvelopeDto e in activeEnvelopes(widget.board)) {
      if (e.categoryId == _categoryId) {
        return e;
      }
    }
    return null;
  }

  String _envelopeText(AppLocalizations l10n) => switch (_mode) {
    _EnvelopeMode.byDefault =>
      _linked == null
          ? l10n.cashDrawerExpenseDefaultUnassigned
          : l10n.cashDrawerExpenseDefaultLinked(_linked!.name),
    _EnvelopeMode.unassigned => l10n.cashDrawerEnvelopesUnassigned,
    _EnvelopeMode.envelope => envelopeNameOf(l10n, widget.board, _envelopeId),
  };

  /// The envelope the expense is paid from (null: Unassigned).
  String? get _paidFrom => switch (_mode) {
    _EnvelopeMode.byDefault => _linked?.id,
    _EnvelopeMode.unassigned => null,
    _EnvelopeMode.envelope => _envelopeId,
  };

  Future<void> _pickEnvelope() async {
    final AppLocalizations l10n = context.l10n;
    const String byDefault = '\u0000default';
    const String unassigned = '';
    final String? chosen = await showOptionSheet<String>(
      context,
      title: l10n.cashDrawerExpenseEnvelope,
      selected: switch (_mode) {
        _EnvelopeMode.byDefault => byDefault,
        _EnvelopeMode.unassigned => unassigned,
        _EnvelopeMode.envelope => _envelopeId,
      },
      options: <SheetOption<String>>[
        SheetOption<String>(
          value: byDefault,
          label: _linked == null
              ? l10n.cashDrawerExpenseDefaultUnassigned
              : l10n.cashDrawerExpenseDefaultLinked(_linked!.name),
          icon: Icons.auto_awesome_outlined,
        ),
        SheetOption<String>(
          value: unassigned,
          label: l10n.cashDrawerEnvelopesUnassigned,
          icon: Icons.inbox_outlined,
        ),
        for (final CashEnvelopeDto e in activeEnvelopes(widget.board))
          SheetOption<String>(
            value: e.id,
            label: e.name,
            icon: Icons.mail_outline,
          ),
      ],
    );
    if (chosen == null || !mounted) {
      return;
    }
    setState(() {
      _warning = null;
      if (chosen == byDefault) {
        _mode = _EnvelopeMode.byDefault;
      } else if (chosen == unassigned) {
        _mode = _EnvelopeMode.unassigned;
      } else {
        _mode = _EnvelopeMode.envelope;
        _envelopeId = chosen;
      }
    });
  }

  Future<void> _pickCategory() async {
    final Picked<CategoryDto>? picked = await showCategoryPicker(
      context,
      kind: CategoryKindFilter.spending,
      selectedId: _categoryId,
    );
    if (picked != null && mounted) {
      setState(() {
        _categoryId = picked.value?.id;
        _categoryName = picked.value?.name;
        _warning = null;
      });
    }
  }

  CashEnvelopeChoice get _choice => switch (_mode) {
    _EnvelopeMode.byDefault => const CashEnvelopeChoice(
      mode: CashEnvelopeChoiceMode.defaultValue,
    ),
    _EnvelopeMode.unassigned => const CashEnvelopeChoice(
      mode: CashEnvelopeChoiceMode.unassigned,
    ),
    _EnvelopeMode.envelope => CashEnvelopeChoice(
      mode: CashEnvelopeChoiceMode.envelope,
      envelopeId: _envelopeId,
    ),
  };

  /// Saves; [cover] takes the shortfall from [_coverId] (Unassigned when
  /// null), [allowNegative] lets the envelope go below zero.
  Future<void> _send({bool cover = false, bool allowNegative = false}) async {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final String? amount = readCashAmount(
      context,
      ref,
      _amount.text,
      CashCount.exponentOfAmount(widget.board.balance.amount),
    );
    if (amount == null) {
      setState(() => _amountError = l10n.cashDrawerExpenseAmountInvalid);
      return;
    }
    setState(() {
      _amountError = null;
      _error = null;
    });
    final String note = _note.text.trim();
    final CashExpenseInput input = CashExpenseInput(
      amount: amount,
      localDate: _date,
      categoryId: _categoryId,
      description: note.isEmpty ? null : note,
      envelope: _choice,
      cover: cover
          ? (_coverId == null
                ? const CashCoverChoice(mode: CashCoverChoiceMode.unassigned)
                : CashCoverChoice(
                    mode: CashCoverChoiceMode.envelope,
                    envelopeId: _coverId,
                  ))
          : null,
      allowNegative: allowNegative ? true : null,
    );
    try {
      final CashEnvelopeSpendDto result = await ref
          .read(cashDrawerApiProvider)
          .expense(
            widget.board.accountId,
            input,
            key: _submission.keyFor(input.toJson()),
          );
      _submission.reset();
      if (!mounted) {
        return;
      }
      cashDrawerChanged(ref, balances: true);
      showSnack(
        context,
        l10n.cashDrawerExpenseSaved(
          result.envelopeName ?? l10n.cashDrawerEnvelopesUnassigned,
          formatMoney(context, ref, result.envelopeBalance),
        ),
      );
      Navigator.of(context).pop();
    } on ApiException catch (error) {
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (!mounted) {
        return;
      }
      final ({String available, String shortfall})? warning = negativeWarning(
        error,
      );
      if (warning != null) {
        unawaited(HapticFeedback.heavyImpact());
        // The cover must come from another envelope than the one paying.
        final String? from = _paidFrom;
        setState(() {
          _warning = warning;
          if (_coverId == from) {
            _coverId = null;
          }
          if (from == null && _coverId == null) {
            _coverId = activeEnvelopes(widget.board)
                .where((CashEnvelopeDto e) => e.id != from)
                .firstOrNull
                ?.id;
          }
        });
        return;
      }
      setState(
        () => _error = cashDrawerErrorMessage(
          l10n,
          error,
          locale: locale,
          currency: widget.board.currency,
        ),
      );
    }
  }

  Money _boardAmount(String amount) =>
      Money(amount: amount, amountMinor: 0, currency: widget.board.currency);

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ({String available, String shortfall})? warning = _warning;
    final String? paidFrom = _paidFrom;
    return SheetForm(
      title: l10n.cashDrawerExpenseTitle,
      description: l10n.cashDrawerExpenseDescription,
      error: _error,
      children: <Widget>[
        CashAmountField(
          controller: _amount,
          label: l10n.cashDrawerExpenseAmount,
          currency: widget.board.currency,
          errorText: _amountError,
          onChanged: (_) {
            if (_warning != null) {
              setState(() => _warning = null);
            }
          },
        ),
        const SizedBox(height: Insets.md),
        SelectorField(
          label: l10n.cashDrawerExpenseCategory,
          value: _categoryName,
          placeholder: l10n.cashDrawerResolveNoCategory,
          icon: Icons.category_outlined,
          onTap: _pickCategory,
        ),
        const SizedBox(height: Insets.md),
        SelectorField(
          label: l10n.cashDrawerExpenseEnvelope,
          value: _envelopeText(l10n),
          icon: Icons.mail_outline,
          onTap: _pickEnvelope,
        ),
        const SizedBox(height: Insets.md),
        TextField(
          controller: _note,
          maxLength: 500,
          decoration: InputDecoration(labelText: l10n.cashDrawerExpenseNote),
        ),
        const SizedBox(height: Insets.sm),
        DateSelectorField(
          label: l10n.cashDrawerExpenseDate,
          value: _date,
          lastDate: DateTime.now(),
          onChanged: (String? d) => setState(
            () => _date = d ?? LocalDates.format(LocalDates.today()),
          ),
        ),
        const SizedBox(height: Insets.md),
        if (warning == null)
          SubmitButton(label: l10n.cashDrawerExpenseSave, onPressed: _send)
        else ...<Widget>[
          NoticeBanner(
            tone: NoticeTone.warning,
            title: l10n.cashDrawerExpenseWarningTitle,
            message: l10n.cashDrawerExpenseWarningBody(
              formatMoney(context, ref, _boardAmount(warning.available)),
              formatMoney(context, ref, _boardAmount(warning.shortfall)),
            ),
          ),
          const SizedBox(height: Insets.md),
          SelectorField(
            label: l10n.cashDrawerExpenseCoverFrom,
            value: envelopeNameOf(l10n, widget.board, _coverId),
            icon: Icons.outbox_outlined,
            onTap: () async {
              final Picked<String>? p = await pickEnvelope(
                context,
                board: widget.board,
                title: l10n.cashDrawerExpenseCoverFrom,
                selected: _coverId,
                exclude: <String?>{paidFrom},
              );
              if (p != null && mounted) {
                setState(() => _coverId = p.value);
              }
            },
          ),
          const SizedBox(height: Insets.md),
          SubmitButton(
            label: l10n.cashDrawerExpenseCover,
            onPressed: () => _send(cover: true),
          ),
          const SizedBox(height: Insets.sm),
          SubmitButton(
            kind: SubmitButtonKind.outlined,
            label: l10n.cashDrawerExpenseAllowNegative,
            onPressed: () => _send(allowNegative: true),
          ),
        ],
      ],
    );
  }
}

/// What to do when a cash expense would take its envelope below zero: take
/// the rest from [cover] (another envelope or Unassigned), or
/// [allowNegative].
typedef NegativeEnvelopeChoice = ({CashCoverChoice? cover, bool allowNegative});

/// The envelope (null: Unassigned) to take the missing amount from by
/// default when [paidFrom] pays: [current] unless it is the paying one;
/// when Unassigned pays, the first envelope (Unassigned cannot cover
/// itself).
String? defaultCoverId(
  CashEnvelopeBoardDto board,
  String? paidFrom,
  String? current,
) {
  String? cover = current == paidFrom ? null : current;
  if (paidFrom == null && cover == null) {
    cover = activeEnvelopes(board).firstOrNull?.id;
  }
  return cover;
}

/// The cover of [coverId] (null: Unassigned).
CashCoverChoice coverChoiceOf(String? coverId) => coverId == null
    ? const CashCoverChoice(mode: CashCoverChoiceMode.unassigned)
    : CashCoverChoice(mode: CashCoverChoiceMode.envelope, envelopeId: coverId);

/// The below-zero warning with "take the rest from" and the two ways on:
/// take it from that envelope, or let the envelope go below zero.
class NegativeEnvelopePanel extends ConsumerWidget {
  /// Creates the panel.
  const NegativeEnvelopePanel({
    required this.board,
    required this.paidFrom,
    required this.warning,
    required this.coverId,
    required this.onCoverChanged,
    required this.onCover,
    required this.onAllowNegative,
    this.intro,
    this.title,
    super.key,
  });

  /// The drawer's envelopes.
  final CashEnvelopeBoardDto board;

  /// The envelope that pays (null: Unassigned); it cannot cover itself.
  final String? paidFrom;

  /// What the envelope holds and what is missing (exact decimals).
  final ({String available, String shortfall}) warning;

  /// The envelope to take the rest from (null: Unassigned).
  final String? coverId;

  /// Picks another envelope to take the rest from.
  final ValueChanged<String?> onCoverChanged;

  /// Takes the rest from [coverId].
  final Future<void> Function() onCover;

  /// Lets the envelope go below zero.
  final Future<void> Function() onAllowNegative;

  /// A sentence before the amounts.
  final String? intro;

  /// The banner's heading.
  final String? title;

  Money _money(String amount) =>
      Money(amount: amount, amountMinor: 0, currency: board.currency);

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final String body = l10n.cashDrawerExpenseWarningBody(
      formatMoney(context, ref, _money(warning.available)),
      formatMoney(context, ref, _money(warning.shortfall)),
    );
    // Unassigned cannot cover a payment from Unassigned.
    final bool canCover = !(paidFrom == null && coverId == null);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: <Widget>[
        Semantics(
          liveRegion: true,
          child: NoticeBanner(
            tone: NoticeTone.warning,
            title: title,
            message: <String>[?intro, body].join(' '),
          ),
        ),
        const SizedBox(height: Insets.md),
        SelectorField(
          label: l10n.cashDrawerExpenseCoverFrom,
          value: envelopeNameOf(l10n, board, coverId),
          icon: Icons.outbox_outlined,
          onTap: () async {
            final Picked<String>? p = await pickEnvelope(
              context,
              board: board,
              title: l10n.cashDrawerExpenseCoverFrom,
              selected: coverId,
              exclude: <String?>{paidFrom},
            );
            if (p != null) {
              onCoverChanged(p.value);
            }
          },
        ),
        const SizedBox(height: Insets.md),
        SubmitButton(
          label: l10n.cashDrawerExpenseCover,
          onPressed: canCover ? onCover : null,
        ),
        const SizedBox(height: Insets.sm),
        SubmitButton(
          kind: SubmitButtonKind.outlined,
          label: l10n.cashDrawerExpenseAllowNegative,
          onPressed: onAllowNegative,
        ),
      ],
    );
  }
}

/// Asks what to do when moving a transaction into [paidFrom] would take it
/// below zero. Null when cancelled (nothing changes).
Future<NegativeEnvelopeChoice?> showNegativeEnvelopeSheet(
  BuildContext context, {
  required CashEnvelopeBoardDto board,
  required String? paidFrom,
  required ({String available, String shortfall}) warning,
  String? intro,
}) => showCashSheet<NegativeEnvelopeChoice>(
  context,
  builder: (_) => _NegativeEnvelopeSheet(
    board: board,
    paidFrom: paidFrom,
    warning: warning,
    intro: intro,
  ),
);

class _NegativeEnvelopeSheet extends StatefulWidget {
  const _NegativeEnvelopeSheet({
    required this.board,
    required this.paidFrom,
    required this.warning,
    this.intro,
  });

  final CashEnvelopeBoardDto board;
  final String? paidFrom;
  final ({String available, String shortfall}) warning;
  final String? intro;

  @override
  State<_NegativeEnvelopeSheet> createState() => _NegativeEnvelopeSheetState();
}

class _NegativeEnvelopeSheetState extends State<_NegativeEnvelopeSheet> {
  late String? _coverId = defaultCoverId(widget.board, widget.paidFrom, null);

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return SheetForm(
      title: l10n.cashDrawerExpenseWarningTitle,
      children: <Widget>[
        NegativeEnvelopePanel(
          board: widget.board,
          paidFrom: widget.paidFrom,
          warning: widget.warning,
          intro: widget.intro,
          coverId: _coverId,
          onCoverChanged: (String? id) => setState(() => _coverId = id),
          onCover: () async => Navigator.of(context)
              .pop<NegativeEnvelopeChoice>((
                cover: coverChoiceOf(_coverId),
                allowNegative: false,
              )),
          onAllowNegative: () async => Navigator.of(context)
              .pop<NegativeEnvelopeChoice>((cover: null, allowNegative: true)),
        ),
        const SizedBox(height: Insets.sm),
        TextButton(
          style: TextButton.styleFrom(minimumSize: const Size(48, 48)),
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l10n.actionCancel),
        ),
      ],
    );
  }
}

/// A row of the board: an envelope (or Unassigned) and what it holds.
class EnvelopeBalanceRow extends ConsumerWidget {
  /// Creates the row.
  const EnvelopeBalanceRow({
    required this.name,
    required this.balance,
    this.color,
    this.negative = false,
    super.key,
  });

  /// Envelope name.
  final String name;

  /// What it holds.
  final Money balance;

  /// Swatch colour (none for Unassigned).
  final String? color;

  /// Below zero.
  final bool negative;

  @override
  Widget build(BuildContext context, WidgetRef ref) => DetailRow(
    label: name,
    semanticsValue: formatMoney(context, ref, balance),
    child: Row(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        if (color != null) ...<Widget>[
          EnvelopeSwatch(color!),
          const SizedBox(width: Insets.xs),
        ],
        MoneyText(balance),
      ],
    ),
  );
}

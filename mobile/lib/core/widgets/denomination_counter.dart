import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart' show Money;
import 'package:montra_mobile/core/finance/cash_count.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/amount_input.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';

/// [minor] units of [currency] as a `Money` for display only (the exact
/// decimal string is what gets formatted).
Money countedMoney(BigInt minor, int exponent, String currency) => Money(
  amount: CashCount.toDecimal(minor, exponent),
  amountMinor: minor.isValidInt ? minor.toInt() : 0,
  currency: currency,
);

/// Counts notes and coins: a big − / number / + row per denomination with
/// its subtotal, and the live total on top (announced to screen readers).
///
/// Every amount is exact ([BigInt] minor units, see [CashCount]). The
/// counter knows nothing about accounts, so any screen that counts cash
/// can use it; the caller owns the quantities. With [onAddDenomination] a
/// small form adds a note or coin that is not listed (old notes, or a
/// currency without a standard set).
class DenominationCounter extends ConsumerWidget {
  /// Creates the counter.
  const DenominationCounter({
    required this.currency,
    required this.exponent,
    required this.denominations,
    required this.quantities,
    required this.onQuantityChange,
    required this.label,
    this.onAddDenomination,
    this.emptyText,
    super.key,
  });

  /// ISO code of the cash counted.
  final String currency;

  /// Minor-unit digits of [currency].
  final int exponent;

  /// The denominations shown, in order (see [CashCount.sorted]).
  final List<Denomination> denominations;

  /// Pieces counted by [Denomination.key]; missing keys count as 0.
  final Map<String, int> quantities;

  /// Called with the new quantity of a denomination (already clamped).
  final void Function(Denomination denomination, int quantity) onQuantityChange;

  /// Accessible name of the counter (e.g. "Count Wallet").
  final String label;

  /// Adds a denomination the person holds; null hides the form.
  final ValueChanged<Denomination>? onAddDenomination;

  /// Shown when [denominations] is empty (defaults to a generic hint).
  final String? emptyText;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = numberLocaleOf(context, ref);
    final List<CounterLine> lines = <CounterLine>[
      for (final Denomination d in denominations)
        CounterLine(d, quantities[d.key] ?? 0),
    ];
    final String totalText = formatMoneyText(
      countedMoney(CashCount.total(lines, exponent), exponent, currency),
      locale,
    );
    return Semantics(
      container: true,
      label: label,
      explicitChildNodes: true,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Card(
            margin: EdgeInsets.zero,
            color: theme.colorScheme.surfaceContainerHighest,
            child: Semantics(
              liveRegion: true,
              label: '${l10n.cashCounterTotal}, $totalText',
              child: ExcludeSemantics(
                child: Padding(
                  padding: const EdgeInsets.all(Insets.md),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(
                        l10n.cashCounterTotal,
                        style: theme.textTheme.bodyMedium,
                      ),
                      Text(
                        totalText,
                        key: const ValueKey<String>('counter-total'),
                        style: theme.textTheme.headlineMedium,
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
          const SizedBox(height: Insets.md),
          if (denominations.isEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: Insets.sm),
              child: Text(emptyText ?? l10n.cashCounterEmpty),
            )
          else
            Card(
              margin: EdgeInsets.zero,
              child: Column(
                children: <Widget>[
                  for (int i = 0; i < lines.length; i++) ...<Widget>[
                    if (i > 0) const Divider(height: 1),
                    _CounterRow(
                      key: ValueKey<String>(
                        'counter-${lines[i].denomination.key}',
                      ),
                      line: lines[i],
                      valueText: formatMoneyText(
                        Money(
                          amount: lines[i].denomination.value,
                          amountMinor: 0,
                          currency: currency,
                        ),
                        locale,
                      ),
                      subtotalText: formatMoneyText(
                        countedMoney(
                          CashCount.lineSubtotal(lines[i], exponent),
                          exponent,
                          currency,
                        ),
                        locale,
                      ),
                      onChanged: (int q) =>
                          onQuantityChange(lines[i].denomination, q),
                    ),
                  ],
                ],
              ),
            ),
          if (onAddDenomination != null) ...<Widget>[
            const SizedBox(height: Insets.md),
            _AddDenomination(
              currency: currency,
              exponent: exponent,
              existing: denominations,
              onAdd: onAddDenomination!,
            ),
          ],
        ],
      ),
    );
  }
}

class _CounterRow extends StatefulWidget {
  const _CounterRow({
    required this.line,
    required this.valueText,
    required this.subtotalText,
    required this.onChanged,
    super.key,
  });

  final CounterLine line;
  final String valueText;
  final String subtotalText;
  final ValueChanged<int> onChanged;

  @override
  State<_CounterRow> createState() => _CounterRowState();
}

class _CounterRowState extends State<_CounterRow> {
  late final TextEditingController _field = TextEditingController(
    text: '${widget.line.quantity}',
  );

  @override
  void didUpdateWidget(_CounterRow oldWidget) {
    super.didUpdateWidget(oldWidget);
    // Keep the field in step when the quantity changes from outside (the
    // buttons, "start again"), without fighting the user's typing.
    final int shown = CashCount.parseQuantity(_field.text);
    if (shown != widget.line.quantity ||
        (_field.text.isEmpty && widget.line.quantity != 0)) {
      final String text = '${widget.line.quantity}';
      _field.value = TextEditingValue(
        text: text,
        selection: TextSelection.collapsed(offset: text.length),
      );
    }
  }

  @override
  void dispose() {
    _field.dispose();
    super.dispose();
  }

  void _step(int delta) {
    HapticFeedback.selectionClick();
    widget.onChanged(CashCount.clampQuantity(widget.line.quantity + delta));
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final bool note = widget.line.denomination.kind == DenominationKind.note;
    final String name = note
        ? l10n.cashCounterNoteName(widget.valueText)
        : l10n.cashCounterCoinName(widget.valueText);
    final int quantity = widget.line.quantity;
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: Insets.md,
        vertical: Insets.sm,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Expanded(
                child: MergeSemantics(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: <Widget>[
                      Text(
                        widget.valueText,
                        style: theme.textTheme.titleMedium,
                        semanticsLabel: name,
                      ),
                      ExcludeSemantics(
                        child: Text(
                          note ? l10n.cashCounterNote : l10n.cashCounterCoin,
                          style: theme.textTheme.bodySmall,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(width: Insets.sm),
              Flexible(
                child: Text(
                  widget.subtotalText,
                  textAlign: TextAlign.end,
                  style: theme.textTheme.titleMedium,
                  semanticsLabel:
                      '${l10n.cashCounterSubtotal} ${widget.subtotalText}',
                ),
              ),
            ],
          ),
          const SizedBox(height: Insets.xs),
          Row(
            mainAxisAlignment: MainAxisAlignment.end,
            children: <Widget>[
              IconButton.outlined(
                tooltip: l10n.cashCounterLess(name),
                constraints: const BoxConstraints(minWidth: 56, minHeight: 56),
                onPressed: quantity <= 0 ? null : () => _step(-1),
                icon: const Icon(Icons.remove),
              ),
              const SizedBox(width: Insets.sm),
              SizedBox(
                width: 112,
                // The field's accessible name says what to type; the row
                // above already shows the denomination.
                child: MergeSemantics(
                  child: Stack(
                    children: <Widget>[
                      Semantics(
                        label: l10n.cashCounterQuantity(name),
                        child: const SizedBox.shrink(),
                      ),
                      TextField(
                        controller: _field,
                        keyboardType: TextInputType.number,
                        textAlign: TextAlign.center,
                        style: theme.textTheme.titleLarge,
                        inputFormatters: <TextInputFormatter>[
                          FilteringTextInputFormatter.digitsOnly,
                          LengthLimitingTextInputFormatter(7),
                        ],
                        decoration: const InputDecoration(
                          isDense: true,
                          contentPadding: EdgeInsets.symmetric(
                            horizontal: Insets.xs,
                            vertical: Insets.md,
                          ),
                          border: OutlineInputBorder(),
                        ),
                        onTap: () => _field.selection = TextSelection(
                          baseOffset: 0,
                          extentOffset: _field.text.length,
                        ),
                        onChanged: (String text) =>
                            widget.onChanged(CashCount.parseQuantity(text)),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(width: Insets.sm),
              IconButton.filledTonal(
                tooltip: l10n.cashCounterMore(name),
                constraints: const BoxConstraints(minWidth: 56, minHeight: 56),
                onPressed: quantity >= CashCount.maxQuantity
                    ? null
                    : () => _step(1),
                icon: const Icon(Icons.add),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _AddDenomination extends ConsumerStatefulWidget {
  const _AddDenomination({
    required this.currency,
    required this.exponent,
    required this.existing,
    required this.onAdd,
  });

  final String currency;
  final int exponent;
  final List<Denomination> existing;
  final ValueChanged<Denomination> onAdd;

  @override
  ConsumerState<_AddDenomination> createState() => _AddDenominationState();
}

class _AddDenominationState extends ConsumerState<_AddDenomination> {
  final TextEditingController _value = TextEditingController();
  DenominationKind _kind = DenominationKind.note;
  String? _error;
  bool _added = false;

  @override
  void dispose() {
    _value.dispose();
    super.dispose();
  }

  void _submit() {
    final AppLocalizations l10n = context.l10n;
    final AmountParseResult parsed = AmountInput.parseForLocale(
      _value.text,
      exponent: widget.exponent,
      locale: numberLocaleOf(context, ref),
    );
    final String? value = parsed.value;
    String? error;
    if (value == null) {
      error = parsed.error == AmountInputError.tooPrecise
          ? (widget.exponent == 0
                ? l10n.amountNoDecimals
                : l10n.amountTooPrecise(widget.exponent))
          : l10n.cashCounterAddInvalid;
    } else if (widget.existing.contains(Denomination(_kind, value))) {
      error = l10n.cashCounterAddDuplicate;
    }
    if (error != null || value == null) {
      setState(() {
        _error = error;
        _added = false;
      });
      return;
    }
    HapticFeedback.selectionClick();
    _value.clear();
    setState(() {
      _error = null;
      _added = true;
    });
    widget.onAdd(Denomination(_kind, value));
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Semantics(
              header: true,
              child: Text(
                l10n.cashCounterAddValue,
                style: Theme.of(context).textTheme.titleSmall,
              ),
            ),
            const SizedBox(height: Insets.sm),
            Semantics(
              label: l10n.cashCounterAddKind,
              container: true,
              child: SegmentedButton<DenominationKind>(
                segments: <ButtonSegment<DenominationKind>>[
                  ButtonSegment<DenominationKind>(
                    value: DenominationKind.note,
                    label: Text(l10n.cashCounterNote),
                  ),
                  ButtonSegment<DenominationKind>(
                    value: DenominationKind.coin,
                    label: Text(l10n.cashCounterCoin),
                  ),
                ],
                selected: <DenominationKind>{_kind},
                onSelectionChanged: (Set<DenominationKind> s) =>
                    setState(() => _kind = s.first),
              ),
            ),
            const SizedBox(height: Insets.sm),
            TextField(
              controller: _value,
              keyboardType: TextInputType.numberWithOptions(
                decimal: widget.exponent > 0,
              ),
              inputFormatters: <TextInputFormatter>[AmountInput.formatter()],
              textInputAction: TextInputAction.done,
              onSubmitted: (_) => _submit(),
              decoration: InputDecoration(
                labelText: l10n.cashCounterAddValue,
                suffixText: widget.currency,
                errorText: _error,
              ),
            ),
            const SizedBox(height: Insets.sm),
            Align(
              alignment: AlignmentDirectional.centerEnd,
              child: OutlinedButton.icon(
                style: OutlinedButton.styleFrom(
                  minimumSize: const Size(48, 48),
                ),
                onPressed: _submit,
                icon: const Icon(Icons.add),
                label: Text(l10n.cashCounterAdd),
              ),
            ),
            if (_added)
              Semantics(
                liveRegion: true,
                child: Text(
                  l10n.cashCounterAdded,
                  style: Theme.of(context).textTheme.bodySmall,
                ),
              ),
          ],
        ),
      ),
    );
  }
}

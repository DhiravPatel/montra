import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/cash_count.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/denomination_counter.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/features/accounts/presentation/account_picker.dart';
import 'package:montra_mobile/features/gift_register/application/gift_register_providers.dart';
import 'package:montra_mobile/features/gift_register/domain/gift_display.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_sheet.dart';
import 'package:montra_mobile/features/gift_register/presentation/gift_widgets.dart';

/// Finish envelope counting: enter the cash actually counted (typed, or
/// with the denomination counter) and see any difference ("Entries ₹1,24,503
/// · Counted ₹1,24,003 · ₹500 difference"), with the entries listed so they
/// can be checked; then, optionally, deposit it as income (category "Gifts
/// received") into one account or split across accounts. A recount sends
/// the saved count's version: when someone else counted meanwhile, the
/// latest count is read again and the user is told.
class GiftEnvelopeFinishScreen extends ConsumerStatefulWidget {
  /// Creates the screen for event [eventId].
  const GiftEnvelopeFinishScreen({required this.eventId, super.key});

  /// Our event.
  final String eventId;

  @override
  ConsumerState<GiftEnvelopeFinishScreen> createState() =>
      _GiftEnvelopeFinishScreenState();
}

class _Split {
  _Split(String amount) : amount = TextEditingController(text: amount);

  AccountDto? account;
  final TextEditingController amount;
}

class _GiftEnvelopeFinishScreenState
    extends ConsumerState<GiftEnvelopeFinishScreen> {
  String? _currency;
  bool _useCounter = false;
  final TextEditingController _counted = TextEditingController();
  final Map<String, int> _quantities = <String, int>{};
  final List<_Split> _splits = <_Split>[];
  late String _countKey = ref.read(giftActionsProvider).newKey();
  late final String _depositKey = ref.read(giftActionsProvider).newKey();
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _counted.dispose();
    for (final _Split s in _splits) {
      s.amount.dispose();
    }
    super.dispose();
  }

  List<Denomination> _denominations(CashDenominationSetDto set) =>
      CashCount.sorted(<Denomination>[
        for (final CashDenominationDto d in set.denominations)
          if (!d.hidden)
            Denomination(
              d.kind.json == 'coin'
                  ? DenominationKind.coin
                  : DenominationKind.note,
              d.value.amount,
            ),
      ], set.exponent);

  /// Saves the count of [currency]; [savedVersion] is the version of the
  /// count already saved for it (null for the first count).
  Future<void> _saveCount(
    String currency,
    CashDenominationSetDto? set,
    int? savedVersion,
  ) async {
    final AppLocalizations l10n = context.l10n;
    GiftCountInput input;
    if (_useCounter && set != null) {
      input = GiftCountInput(
        currency: currency,
        version: savedVersion,
        lines: <GiftCountLineInput>[
          for (final Denomination d in _denominations(set))
            if ((_quantities[d.key] ?? 0) > 0)
              GiftCountLineInput(
                kind: GiftCountLineInputKind.fromJson(d.kind.wire),
                value: d.value,
                quantity: _quantities[d.key]!,
              ),
        ],
      );
    } else {
      final String? counted = readAmount(
        context,
        ref,
        _counted.text,
        currency: currency,
        allowZero: true,
      ).value;
      if (counted == null) {
        setState(() => _error = l10n.amountInvalid);
        return;
      }
      input = GiftCountInput(
        currency: currency,
        counted: counted,
        version: savedVersion,
      );
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final GiftEnvelopeSession s = await ref
          .read(giftActionsProvider)
          .count(widget.eventId, input, _countKey);
      if (!mounted) {
        return;
      }
      final GiftEnvelopeCount? c = s.counts
          .where((GiftEnvelopeCount x) => x.currency == currency)
          .firstOrNull;
      setState(() {
        _busy = false;
        _countKey = ref.read(giftActionsProvider).newKey();
        for (final _Split x in _splits) {
          x.amount.dispose();
        }
        _splits
          ..clear()
          ..add(_Split(c?.counted.amount ?? ''));
      });
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      if (giftStale(error)) {
        // Counted again elsewhere (the co-editor, say): read the latest
        // count; saving again sends its version (a new request).
        ref.invalidate(giftEnvelopeSessionProvider(widget.eventId));
        setState(() {
          _busy = false;
          _countKey = ref.read(giftActionsProvider).newKey();
          _error = l10n.giftCountChanged;
        });
        return;
      }
      setState(() {
        _busy = false;
        _error = giftError(l10n, error);
      });
    }
  }

  Future<void> _deposit(String currency) async {
    final AppLocalizations l10n = context.l10n;
    final List<GiftDepositSplitInput> splits = <GiftDepositSplitInput>[];
    for (final _Split s in _splits) {
      final String? amount = readAmount(
        context,
        ref,
        s.amount.text,
        currency: currency,
      ).value;
      if (s.account == null || amount == null) {
        setState(() => _error = l10n.giftDepositIncomplete);
        return;
      }
      splits.add(
        GiftDepositSplitInput(accountId: s.account!.id, amount: amount),
      );
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref
          .read(giftActionsProvider)
          .deposit(
            widget.eventId,
            GiftDepositInput(currency: currency, splits: splits),
            _depositKey,
          );
      if (mounted) {
        setState(() => _busy = false);
        showSnack(context, l10n.giftDeposited);
      }
    } on Object catch (error) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = giftError(l10n, error);
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<GiftEnvelopeSession> session = ref.watch(
      giftEnvelopeSessionProvider(widget.eventId),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.giftFinishTitle)),
      body: GiftValueView<GiftEnvelopeSession>(
        value: session,
        onRetry: () =>
            ref.invalidate(giftEnvelopeSessionProvider(widget.eventId)),
        data: (GiftEnvelopeSession s) => _body(context, s),
      ),
    );
  }

  Widget _body(BuildContext context, GiftEnvelopeSession s) {
    final AppLocalizations l10n = context.l10n;
    final String locale = giftLocale(context);
    final ThemeData theme = Theme.of(context);
    final List<String> currencies = <String>{
      for (final GiftEnvelopeTotals t in s.totals) t.currency,
      for (final GiftEnvelopeCount c in s.counts) c.currency,
      ref.watch(giftSettingsProvider).value?.defaultCurrency ?? 'INR',
    }.toList();
    final String currency = _currency ?? currencies.first;
    final GiftEnvelopeTotals? totals = s.totals
        .where((GiftEnvelopeTotals t) => t.currency == currency)
        .firstOrNull;
    final GiftEnvelopeCount? count = s.counts
        .where((GiftEnvelopeCount c) => c.currency == currency)
        .firstOrNull;
    final AsyncValue<CashDenominationSetDto> set = ref.watch(
      giftDenominationsProvider(currency),
    );
    final int exponent =
        set.value?.exponent ??
        CashCount.exponentOfAmount(totals?.cash.amount ?? '0.00');
    final BigInt entries = totals == null
        ? BigInt.zero
        : CashCount.toMinor(totals.cash.amount, exponent);
    BigInt? counted;
    if (_useCounter && set.hasValue) {
      counted = CashCount.total(<CounterLine>[
        for (final Denomination d in _denominations(set.requireValue))
          CounterLine(d, _quantities[d.key] ?? 0),
      ], exponent);
    } else {
      final String? typed = readAmount(
        context,
        ref,
        _counted.text,
        currency: currency,
        allowZero: true,
      ).value;
      counted = typed == null ? null : CashCount.toMinor(typed, exponent);
    }
    String money(BigInt minor) =>
        formatMoneyText(countedMoney(minor, exponent, currency), locale);
    return ListView(
      padding: const EdgeInsets.all(Insets.md),
      children: <Widget>[
        if (currencies.length > 1)
          DropdownButtonFormField<String>(
            initialValue: currency,
            decoration: InputDecoration(labelText: l10n.giftCurrency),
            items: <DropdownMenuItem<String>>[
              for (final String c in currencies)
                DropdownMenuItem<String>(value: c, child: Text(c)),
            ],
            onChanged: (String? c) => setState(() {
              _currency = c;
              _quantities.clear();
              _counted.clear();
            }),
          ),
        SectionCard(
          children: <Widget>[
            DetailRow(
              label: l10n.giftEntriesCash,
              value: l10n.giftEntriesCashValue(
                money(entries),
                totals?.cashCount ?? 0,
              ),
            ),
            if (totals != null && totals.itemCount > 0)
              DetailRow(
                label: l10n.giftEntriesItems,
                value: l10n.giftItemsEstimated(
                  formatMoneyText(totals.itemsEstimated, locale),
                ),
              ),
          ],
        ),
        const SizedBox(height: Insets.md),
        if (count != null && count.deposited)
          Text(l10n.giftAlreadyDeposited)
        else ...<Widget>[
          SegmentedButton<bool>(
            segments: <ButtonSegment<bool>>[
              ButtonSegment<bool>(
                value: false,
                label: Text(l10n.giftTypeTotal),
              ),
              ButtonSegment<bool>(
                value: true,
                label: Text(l10n.giftUseCounter),
              ),
            ],
            selected: <bool>{_useCounter},
            onSelectionChanged: (Set<bool> v) =>
                setState(() => _useCounter = v.first),
          ),
          const SizedBox(height: Insets.md),
          if (!_useCounter)
            AmountField(
              controller: _counted,
              label: l10n.giftCountedTotal,
              currency: currency,
              allowZero: true,
              onChanged: (_) => setState(() {}),
            )
          else if (set.hasValue)
            DenominationCounter(
              label: l10n.giftCounterLabel,
              currency: currency,
              exponent: set.requireValue.exponent,
              denominations: _denominations(set.requireValue),
              quantities: _quantities,
              onQuantityChange: (Denomination d, int q) =>
                  setState(() => _quantities[d.key] = q),
            )
          else if (set.hasError && !set.isLoading)
            Text(giftError(l10n, set.error!))
          else
            const Center(child: CircularProgressIndicator()),
          const SizedBox(height: Insets.md),
          if (counted != null)
            Semantics(
              liveRegion: true,
              child: Text(
                l10n.giftDifferenceLine(
                  money(entries),
                  money(counted),
                  money(counted - entries),
                ),
                style: theme.textTheme.titleMedium,
              ),
            ),
          const SizedBox(height: Insets.sm),
          if (count != null)
            Padding(
              padding: const EdgeInsets.only(bottom: Insets.sm),
              child: Text(
                l10n.giftRecountHelp,
                style: theme.textTheme.bodySmall,
              ),
            ),
          FilledButton(
            onPressed: _busy
                ? null
                : () => _saveCount(currency, set.value, count?.version),
            child: Text(l10n.giftSaveCount),
          ),
        ],
        if (count != null) ...<Widget>[
          const SizedBox(height: Insets.md),
          SectionCard(
            title: l10n.giftSavedCount,
            children: <Widget>[
              DetailRow(
                label: l10n.giftEntriesCash,
                value: formatMoneyText(count.entries, locale),
              ),
              DetailRow(
                label: l10n.giftCountedTotal,
                value: formatMoneyText(count.counted, locale),
              ),
              DetailRow(
                label: l10n.giftDifference,
                value: count.status.json == 'matched'
                    ? l10n.giftMatched
                    : formatMoneyText(count.difference, locale),
              ),
              DetailRow(
                label: l10n.giftCountedBy,
                value: giftAddedByText(l10n, count.countedBy),
              ),
            ],
          ),
          if (!count.deposited) ...<Widget>[
            const SizedBox(height: Insets.md),
            Semantics(
              header: true,
              child: Text(
                l10n.giftDepositTitle,
                style: theme.textTheme.titleMedium,
              ),
            ),
            Text(l10n.giftDepositIntro, style: theme.textTheme.bodySmall),
            if (_splits.isEmpty)
              TextButton(
                onPressed: () =>
                    setState(() => _splits.add(_Split(count.counted.amount))),
                child: Text(l10n.giftDepositStart),
              ),
            for (final _Split sp in _splits)
              Padding(
                padding: const EdgeInsets.only(top: Insets.sm),
                child: Row(
                  children: <Widget>[
                    Expanded(
                      child: SelectorField(
                        label: l10n.giftDepositedInto,
                        value: sp.account?.name,
                        icon: Icons.account_balance_wallet_outlined,
                        onTap: () async {
                          final AccountDto? a = await showAccountPicker(
                            context,
                            currency: currency,
                          );
                          if (a != null && mounted) {
                            setState(() => sp.account = a);
                          }
                        },
                      ),
                    ),
                    const SizedBox(width: Insets.sm),
                    SizedBox(
                      width: 140,
                      child: AmountField(
                        controller: sp.amount,
                        label: l10n.giftAmount,
                        currency: currency,
                      ),
                    ),
                  ],
                ),
              ),
            if (_splits.isNotEmpty) ...<Widget>[
              TextButton.icon(
                onPressed: _splits.length >= 10
                    ? null
                    : () => setState(() => _splits.add(_Split(''))),
                icon: const Icon(Icons.call_split),
                label: Text(l10n.giftDepositSplit),
              ),
              FilledButton(
                onPressed: _busy ? null : () => _deposit(currency),
                child: Text(l10n.giftDeposit),
              ),
            ],
          ] else ...<Widget>[
            const SizedBox(height: Insets.sm),
            Text(l10n.giftAlreadyDeposited),
          ],
        ],
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(top: Insets.sm),
            child: Semantics(
              liveRegion: true,
              child: Text(
                _error!,
                style: TextStyle(color: theme.colorScheme.error),
              ),
            ),
          ),
        const SizedBox(height: Insets.md),
        ExpansionTile(
          title: Text(l10n.giftCheckEntries(s.count)),
          children: <Widget>[
            for (final Gift g in s.entries)
              GiftTile(gift: g, onTap: () => showGiftSheet(context, g)),
          ],
        ),
      ],
    );
  }
}

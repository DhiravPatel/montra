import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/cash_count.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/denomination_counter.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/cash_drawer/application/cash_drawer_providers.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/cash_drawer/domain/cash_drawer_display.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/atm_sheet.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/cash_drawer_widgets.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/count_parts.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/envelope_sheets.dart';
import 'package:montra_mobile/features/labels/application/labels_providers.dart';
import 'package:montra_mobile/features/labels/presentation/label_pickers.dart';

/// Count cash: a notes-and-coins counter with a live total, then the
/// result compared with the tracked balance and the resolve flow. One
/// envelope can be counted instead of the whole drawer ([envelopeId]).
class CashCountScreen extends ConsumerWidget {
  /// Creates the screen for the cash account [accountId].
  const CashCountScreen({required this.accountId, this.envelopeId, super.key});

  /// The cash account.
  final String accountId;

  /// The envelope to count (null: the whole drawer).
  final String? envelopeId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CashDrawerDto> drawer = ref.watch(
      cashDrawerProvider(accountId),
    );
    final CashDrawerDto? loaded = drawer.value;
    if (loaded != null) {
      return _CountFlow(drawer: loaded, envelopeId: envelopeId);
    }
    return Scaffold(
      appBar: AppBar(title: Text(l10n.cashDrawerCountCash)),
      body: drawer.hasError && !drawer.isLoading
          ? CashDrawerErrorState(
              error: drawer.error!,
              accountId: accountId,
              onRetry: () => ref.invalidate(cashDrawerProvider(accountId)),
            )
          : LoadingStateView(label: l10n.cashDrawerLoading),
    );
  }
}

class _CountFlow extends ConsumerStatefulWidget {
  const _CountFlow({required this.drawer, required this.envelopeId});

  final CashDrawerDto drawer;
  final String? envelopeId;

  @override
  ConsumerState<_CountFlow> createState() => _CountFlowState();
}

class _CountFlowState extends ConsumerState<_CountFlow> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  final Map<String, int> _quantities = <String, int>{};
  final List<Denomination> _added = <Denomination>[];
  late String? _envelopeId = widget.envelopeId;
  CashCountDto? _count;
  String? _error;
  String? _preferencesError;
  bool _savingPreferences = false;

  /// The set the provider delivered last.
  CashDenominationSetDto? _serverSet;

  /// The answer of the last preference save, until the provider has
  /// reloaded (so a change made meanwhile builds on it).
  CashDenominationSetDto? _savedSet;

  /// Preference saves run one after another, each built from the latest
  /// set when it starts, so quick changes never drop each other.
  Future<void> _saves = Future<void>.value();

  CashDrawerDto get _drawer => widget.drawer;

  List<Denomination> _visible(CashDenominationSetDto set) {
    final List<Denomination> fromServer = <Denomination>[
      for (final CashDenominationDto d in set.denominations)
        if (!d.hidden) Denomination(denominationKindOf(d.kind), d.value.amount),
    ];
    final Set<Denomination> all = <Denomination>{
      for (final CashDenominationDto d in set.denominations)
        Denomination(denominationKindOf(d.kind), d.value.amount),
    };
    return CashCount.sorted(<Denomination>[
      ...fromServer,
      for (final Denomination d in _added)
        if (!all.contains(d)) d,
    ], set.exponent);
  }

  String? _envelopeName(CashEnvelopeBoardDto? board) {
    final String? id = _envelopeId;
    if (id == null || board == null) {
      return null;
    }
    for (final CashEnvelopeDto e in activeEnvelopes(board)) {
      if (e.id == id) {
        return e.name;
      }
    }
    return null;
  }

  Future<void> _pickTarget(CashEnvelopeBoardDto board) async {
    final AppLocalizations l10n = context.l10n;
    const String whole = '';
    final String? chosen = await showOptionSheet<String>(
      context,
      title: l10n.cashDrawerCountWhat,
      selected: _envelopeId ?? whole,
      options: <SheetOption<String>>[
        SheetOption<String>(
          value: whole,
          label: l10n.cashDrawerCountWholeDrawer,
          icon: Icons.payments_outlined,
        ),
        for (final CashEnvelopeDto e in activeEnvelopes(board))
          SheetOption<String>(
            value: e.id,
            label: e.name,
            icon: Icons.mail_outline,
          ),
      ],
    );
    if (chosen != null && mounted) {
      setState(() => _envelopeId = chosen.isEmpty ? null : chosen);
    }
  }

  List<CashDenominationPrefInput> _preferences(
    Iterable<CashDenominationDto> all,
  ) => <CashDenominationPrefInput>[
    for (final CashDenominationDto d in all)
      if (d.custom || d.hidden)
        CashDenominationPrefInput(
          kind: d.kind == CashDenominationDtoKind.coin
              ? CashDenominationPrefInputKind.coin
              : CashDenominationPrefInputKind.note,
          value: d.value.amount,
          hidden: d.hidden,
        ),
  ];

  CashDenominationPrefInputKind _prefKind(DenominationKind kind) =>
      kind == DenominationKind.coin
      ? CashDenominationPrefInputKind.coin
      : CashDenominationPrefInputKind.note;

  /// [prefs] plus every denomination added on this screen that [set] does
  /// not know yet (also one whose earlier save failed).
  List<CashDenominationPrefInput> _withAdded(
    CashDenominationSetDto set,
    List<CashDenominationPrefInput> prefs,
  ) {
    final Set<Denomination> known = <Denomination>{
      for (final CashDenominationDto d in set.denominations)
        Denomination(denominationKindOf(d.kind), d.value.amount),
    };
    return <CashDenominationPrefInput>[
      ...prefs,
      for (final Denomination d in _added)
        if (!known.contains(d))
          CashDenominationPrefInput(kind: _prefKind(d.kind), value: d.value),
    ];
  }

  void _queueSave(
    List<CashDenominationPrefInput> Function(CashDenominationSetDto set)
    build, {
    String? failure,
  }) {
    _saves = _saves.then((_) => _savePreferences(build, failure));
  }

  Future<void> _savePreferences(
    List<CashDenominationPrefInput> Function(CashDenominationSetDto set) build,
    String? failure,
  ) async {
    final CashDenominationSetDto? current = _savedSet ?? _serverSet;
    if (current == null || !mounted) {
      return;
    }
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    setState(() {
      _savingPreferences = true;
      _preferencesError = null;
    });
    try {
      final CashDenominationSetDto saved = await ref
          .read(cashDrawerApiProvider)
          .saveDenominations(
            _drawer.currency,
            CashDenominationsInput(
              denominations: _withAdded(current, build(current)),
            ),
          );
      if (mounted) {
        setState(() => _savedSet = saved);
        ref.invalidate(cashDenominationsProvider(_drawer.currency));
      }
    } on ApiException catch (error) {
      if (mounted) {
        setState(
          () => _preferencesError =
              failure ??
              cashDrawerErrorMessage(
                l10n,
                error,
                locale: locale,
                currency: _drawer.currency,
              ),
        );
      }
    } finally {
      if (mounted) {
        setState(() => _savingPreferences = false);
      }
    }
  }

  void _addDenomination(Denomination d) {
    setState(() => _added.add(d));
    _queueSave(
      (CashDenominationSetDto set) => _preferences(set.denominations),
      failure: context.l10n.cashDrawerCountAddedSaveFailed,
    );
  }

  void _toggleHidden(CashDenominationDto d) {
    final bool hidden = !d.hidden;
    final DenominationKind kind = denominationKindOf(d.kind);
    final String value = d.value.amount;
    _queueSave(
      (CashDenominationSetDto set) => _preferences(<CashDenominationDto>[
        for (final CashDenominationDto x in set.denominations)
          if (denominationKindOf(x.kind) == kind && x.value.amount == value)
            CashDenominationDto(
              custom: x.custom,
              defaultValue: x.defaultValue,
              hidden: hidden,
              kind: x.kind,
              value: x.value,
            )
          else
            x,
      ]),
      failure: context.l10n.cashDrawerCountHiddenSaveFailed,
    );
  }

  Future<void> _done(List<Denomination> visible) async {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final CashCountInput input = CashCountInput(
      envelopeId: _envelopeId,
      lines: <CashCountLineInput>[
        for (final Denomination d in visible)
          if ((_quantities[d.key] ?? 0) > 0)
            CashCountLineInput(
              kind: d.kind == DenominationKind.coin
                  ? CashCountLineInputKind.coin
                  : CashCountLineInputKind.note,
              value: d.value,
              quantity: _quantities[d.key]!,
            ),
      ],
    );
    setState(() => _error = null);
    try {
      final CashCountDto count = await ref
          .read(cashDrawerApiProvider)
          .count(
            _drawer.accountId,
            input,
            key: _submission.keyFor(input.toJson()),
          );
      _submission.reset();
      if (!mounted) {
        return;
      }
      if (count.status == CashCountDtoStatus.matched) {
        unawaited(HapticFeedback.mediumImpact());
      } else {
        unawaited(HapticFeedback.heavyImpact());
      }
      // The account's "last counted" changed: refresh accounts and Home.
      cashDrawerChanged(ref, balances: true);
      setState(() => _count = count);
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
            currency: _drawer.currency,
          ),
        );
      }
    }
  }

  void _toDrawer() {
    if (context.canPop()) {
      context.pop();
    } else {
      context.go(AppRoutes.cashDrawer(_drawer.accountId));
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final CashEnvelopeBoardDto? board = ref
        .watch(cashEnvelopeBoardProvider(_drawer.accountId))
        .value;
    final String? envelopeName = _envelopeName(board);
    final CashCountDto? count = _count;
    if (count != null) {
      return Scaffold(
        appBar: AppBar(
          title: Text(l10n.cashDrawerResultTitle(_drawer.accountName)),
        ),
        body: CountResultView(
          count: count,
          onResolved: (CashCountDto next) => setState(() => _count = next),
          onCountAgain: () => setState(() {
            _count = null;
            _quantities.clear();
          }),
          onToDrawer: _toDrawer,
        ),
      );
    }
    final bool active = _drawer.status == CashDrawerDtoStatus.active;
    final AsyncValue<CashDenominationSetDto> set = ref.watch(
      cashDenominationsProvider(_drawer.currency),
    );
    ref.listen<AsyncValue<CashDenominationSetDto>>(
      cashDenominationsProvider(_drawer.currency),
      (_, AsyncValue<CashDenominationSetDto> next) {
        // The reload after a save has the server's set: use it again.
        if (!next.isLoading && next.hasValue && !_savingPreferences) {
          _savedSet = null;
        }
      },
    );
    _serverSet = set.value;
    final List<CashEnvelopeDto> envelopes = board == null
        ? const <CashEnvelopeDto>[]
        : activeEnvelopes(board);
    return Scaffold(
      appBar: AppBar(
        title: Text(
          envelopeName == null
              ? l10n.cashDrawerCountTitle(_drawer.accountName)
              : l10n.cashDrawerCountTitleEnvelope(envelopeName),
        ),
      ),
      body: ListView(
        padding: const EdgeInsets.all(Insets.md),
        children: <Widget>[
          Text(l10n.cashDrawerCountDescription),
          const SizedBox(height: Insets.md),
          if (!active) ...<Widget>[
            const InactiveDrawerNotice(),
            const SizedBox(height: Insets.md),
          ],
          if (board != null && envelopes.isNotEmpty) ...<Widget>[
            SelectorField(
              label: l10n.cashDrawerCountWhat,
              value: envelopeName ?? l10n.cashDrawerCountWholeDrawer,
              icon: Icons.mail_outline,
              onTap: () => _pickTarget(board),
            ),
            const SizedBox(height: Insets.md),
          ],
          if (set.hasValue)
            ..._counter(
              context,
              _savedSet ?? set.requireValue,
              envelopeName,
              active,
            )
          else if (set.hasError && !set.isLoading)
            NoticeBanner(
              tone: NoticeTone.error,
              title: l10n.cashDrawerCountDenominationsError,
              message: describeSectionError(context, set.error!),
              action: OutlinedButton(
                onPressed: () =>
                    ref.invalidate(cashDenominationsProvider(_drawer.currency)),
                child: Text(l10n.actionRetry),
              ),
            )
          else
            const CompactLoading(),
        ],
      ),
    );
  }

  List<Widget> _counter(
    BuildContext context,
    CashDenominationSetDto set,
    String? envelopeName,
    bool active,
  ) {
    final AppLocalizations l10n = context.l10n;
    final List<Denomination> visible = _visible(set);
    final String? error = _error;
    final String? preferencesError = _preferencesError;
    return <Widget>[
      if (!set.hasDefaults) ...<Widget>[
        NoticeBanner(
          title: l10n.cashDrawerCountNoDefaults(_drawer.currency),
          message: l10n.cashDrawerCountNoDefaultsBody,
        ),
        const SizedBox(height: Insets.md),
      ],
      DenominationCounter(
        label: l10n.cashDrawerCountCounterLabel(
          envelopeName ?? _drawer.accountName,
        ),
        currency: _drawer.currency,
        exponent: set.exponent,
        denominations: visible,
        quantities: _quantities,
        onQuantityChange: (Denomination d, int q) =>
            setState(() => _quantities[d.key] = q),
        onAddDenomination: _addDenomination,
      ),
      if (preferencesError != null) ...<Widget>[
        const SizedBox(height: Insets.sm),
        NoticeBanner(tone: NoticeTone.warning, message: preferencesError),
      ],
      if (set.denominations.isNotEmpty) ...<Widget>[
        const SizedBox(height: Insets.md),
        Card(
          margin: EdgeInsets.zero,
          child: ExpansionTile(
            title: Text(l10n.cashDrawerCountHiddenTitle),
            subtitle: Text(l10n.cashDrawerCountHiddenHelp),
            children: <Widget>[
              for (final CashDenominationDto d in set.denominations)
                CheckboxListTile(
                  value: !d.hidden,
                  onChanged: _savingPreferences
                      ? null
                      : (_) => _toggleHidden(d),
                  title: Text(_denominationName(context, d)),
                ),
            ],
          ),
        ),
      ],
      const SizedBox(height: Insets.md),
      if (error != null) ...<Widget>[
        NoticeBanner(tone: NoticeTone.error, message: error),
        const SizedBox(height: Insets.md),
      ],
      SubmitButton(
        key: const ValueKey<String>('count-done'),
        label: l10n.cashDrawerCountDone,
        icon: Icons.check,
        onPressed: active ? () => _done(visible) : null,
      ),
      const SizedBox(height: Insets.sm),
      OutlinedButton(
        style: OutlinedButton.styleFrom(minimumSize: const Size(48, 52)),
        onPressed: () => setState(_quantities.clear),
        child: Text(l10n.cashDrawerCountClear),
      ),
      const SizedBox(height: Insets.lg),
    ];
  }

  String _denominationName(BuildContext context, CashDenominationDto d) {
    final AppLocalizations l10n = context.l10n;
    final String value = formatMoney(context, ref, d.value);
    final String name = d.kind == CashDenominationDtoKind.coin
        ? l10n.cashCounterCoinName(value)
        : l10n.cashCounterNoteName(value);
    return d.custom ? '$name · ${l10n.cashDrawerCountCustom}' : name;
  }
}

/// A count's result: matched, or less / more cash than tracked with the
/// resolve panel; after resolving, the resolved or "left" state.
class CountResultView extends ConsumerWidget {
  /// Creates the view.
  const CountResultView({
    required this.count,
    required this.onResolved,
    required this.onCountAgain,
    required this.onToDrawer,
    super.key,
  });

  /// The count.
  final CashCountDto count;

  /// Called with the count after resolving.
  final ValueChanged<CashCountDto> onResolved;

  /// Starts a new count.
  final VoidCallback onCountAgain;

  /// Goes back to the drawer.
  final VoidCallback onToDrawer;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final bool less = count.difference.amount.startsWith('-');
    final String magnitude = formatMoney(
      context,
      ref,
      magnitudeOf(count.difference),
    );
    final Widget banner = switch (count.status) {
      CashCountDtoStatus.matched => NoticeBanner(
        tone: NoticeTone.success,
        title: l10n.cashDrawerResultMatchedTitle,
        message: l10n.cashDrawerResultMatchedBody,
      ),
      CashCountDtoStatus.resolved => NoticeBanner(
        tone: NoticeTone.success,
        title: l10n.cashDrawerResultResolvedTitle,
        message: l10n.cashDrawerResultResolvedBody,
      ),
      CashCountDtoStatus.left => NoticeBanner(
        title: l10n.cashDrawerResultLeftTitle,
        message: l10n.cashDrawerResultLeftBody,
      ),
      _ => NoticeBanner(
        tone: NoticeTone.warning,
        title: less
            ? l10n.cashDrawerResultLess(magnitude)
            : l10n.cashDrawerResultMore(magnitude),
        message: less
            ? l10n.cashDrawerResultLessBody
            : l10n.cashDrawerResultMoreBody,
      ),
    };
    final String? envelopeName = count.envelopeName;
    return ListView(
      padding: const EdgeInsets.all(Insets.md),
      children: <Widget>[
        Semantics(liveRegion: true, child: banner),
        const SizedBox(height: Insets.md),
        SectionCard(
          children: <Widget>[
            DetailRow(
              label: l10n.cashDrawerResultCounted,
              semanticsValue: formatMoney(context, ref, count.total),
              child: MoneyText(count.total),
            ),
            DetailRow(
              label: envelopeName == null
                  ? l10n.cashDrawerResultExpected
                  : l10n.cashDrawerResultExpectedEnvelope(envelopeName),
              semanticsValue: formatMoney(context, ref, count.expected),
              child: MoneyText(count.expected),
            ),
            DetailRow(
              label: l10n.cashDrawerResultDifference,
              semanticsValue: formatMoney(context, ref, count.difference),
              child: MoneyText(count.difference),
            ),
          ],
        ),
        const SizedBox(height: Insets.md),
        if (count.status == CashCountDtoStatus.open)
          ResolvePanel(
            key: ValueKey<String>('resolve-${count.id}'),
            count: count,
            onResolved: onResolved,
          )
        else ...<Widget>[
          if (count.transactions.isNotEmpty) ...<Widget>[
            CountTransactionsCard(transactions: count.transactions),
            const SizedBox(height: Insets.md),
          ],
          FilledButton(
            style: FilledButton.styleFrom(minimumSize: const Size(48, 52)),
            onPressed: onToDrawer,
            child: Text(l10n.cashDrawerResultToDrawer),
          ),
          const SizedBox(height: Insets.sm),
          OutlinedButton(
            style: OutlinedButton.styleFrom(minimumSize: const Size(48, 52)),
            onPressed: onCountAgain,
            child: Text(l10n.cashDrawerResultCountAgain),
          ),
        ],
        const SizedBox(height: Insets.lg),
      ],
    );
  }
}

class _Item {
  _Item(this.date);

  final TextEditingController amount = TextEditingController();
  final TextEditingController note = TextEditingController();
  final TextEditingController fee = TextEditingController();
  final UniqueKey key = UniqueKey();
  String? categoryId;
  String? categoryName;
  String date;

  /// A forgotten ATM withdrawal (more cash than tracked only): a transfer
  /// from [bank] into the cash, never income.
  bool atm = false;
  AccountDto? bank;

  void dispose() {
    amount.dispose();
    note.dispose();
    fee.dispose();
  }
}

/// Resolves an open count: quick-add the forgotten expenses (or, with more
/// cash than tracked, income or ATM withdrawals) while the remaining
/// difference updates live, then record the rest as unexplained or leave
/// it.
class ResolvePanel extends ConsumerStatefulWidget {
  /// Creates the panel for an open [count].
  const ResolvePanel({
    required this.count,
    required this.onResolved,
    super.key,
  });

  /// The open count.
  final CashCountDto count;

  /// Called with the resolved (or left) count, and with the fresh count
  /// when it changed elsewhere but is still open (the typed items stay).
  final ValueChanged<CashCountDto> onResolved;

  @override
  ConsumerState<ResolvePanel> createState() => _ResolvePanelState();
}

class _ResolvePanelState extends ConsumerState<ResolvePanel> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  final List<_Item> _items = <_Item>[];
  final Set<UniqueKey> _invalid = <UniqueKey>{};
  final Set<UniqueKey> _invalidFee = <UniqueKey>{};
  final Map<UniqueKey, String> _bankErrors = <UniqueKey, String>{};
  String? _error;
  String? _notice;

  CashCountDto get _count => widget.count;
  bool get _less => _count.difference.amount.startsWith('-');
  int get _exponent => CashCount.exponentOfAmount(_count.total.amount);

  @override
  void dispose() {
    for (final _Item item in _items) {
      item.dispose();
    }
    super.dispose();
  }

  String? _parsed(_Item item) =>
      readCashAmount(context, ref, item.amount.text, _exponent);

  /// Whether [item] is recorded as a forgotten ATM withdrawal.
  bool _isAtm(_Item item) => item.atm && !_less;

  /// The ATM fee of [item]: null when empty, `''` when it cannot be read.
  String? _fee(_Item item) {
    final String text = item.fee.text.trim();
    if (!_isAtm(item) || text.isEmpty) {
      return null;
    }
    return readCashAmount(context, ref, text, _exponent, allowZero: true) ?? '';
  }

  CashForgottenItemInput _input(_Item item) {
    final String note = item.note.text.trim();
    if (_isAtm(item)) {
      return CashForgottenItemInput(
        typeValue: CashForgottenItemInputType.atmWithdrawal,
        amount: _parsed(item)!,
        bankAccountId: item.bank!.id,
        fee: _fee(item),
        note: note.isEmpty ? null : note,
        localDate: item.date,
      );
    }
    return CashForgottenItemInput(
      typeValue: _less
          ? CashForgottenItemInputType.expense
          : CashForgottenItemInputType.income,
      amount: _parsed(item)!,
      categoryId: item.categoryId,
      note: note.isEmpty ? null : note,
      localDate: item.date,
    );
  }

  Future<void> _pickBank(_Item item, List<AccountDto> banks) async {
    final AppLocalizations l10n = context.l10n;
    final String? id = await showOptionSheet<String>(
      context,
      title: l10n.cashDrawerAtmFrom,
      selected: item.bank?.id,
      options: <SheetOption<String>>[
        for (final AccountDto a in banks)
          SheetOption<String>(
            value: a.id,
            label: a.name,
            subtitle: <String>[?a.institutionLabel, a.currency].join(' · '),
            icon: Icons.account_balance_outlined,
          ),
      ],
    );
    if (id != null && mounted) {
      setState(() {
        item.bank = banks.firstWhere((AccountDto a) => a.id == id);
        _bankErrors.remove(item.key);
      });
    }
  }

  BigInt _remaining() => CashCount.remainingDifference(
    counted: CashCount.toMinor(_count.total.amount, _exponent),
    expected: CashCount.toMinor(_count.expected.amount, _exponent),
    items: <ForgottenAmount>[
      for (final _Item item in _items)
        if (_parsed(item) case final String amount)
          ForgottenAmount(amount: amount, income: !_less),
    ],
    exponent: _exponent,
  );

  Future<void> _pickCategory(_Item item) async {
    final Picked<CategoryDto>? picked = await showCategoryPicker(
      context,
      kind: _less ? CategoryKindFilter.spending : CategoryKindFilter.income,
      selectedId: item.categoryId,
    );
    if (picked != null && mounted) {
      setState(() {
        item.categoryId = picked.value?.id;
        item.categoryName = picked.value?.name;
      });
    }
  }

  Future<void> _submit(CashResolveInputRemainder remainder) async {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final Set<UniqueKey> invalid = <UniqueKey>{
      for (final _Item item in _items)
        if (_parsed(item) == null) item.key,
    };
    final Set<UniqueKey> invalidFee = <UniqueKey>{
      for (final _Item item in _items)
        if (_fee(item) == '') item.key,
    };
    final Map<UniqueKey, String> bankErrors = <UniqueKey, String>{
      for (final _Item item in _items)
        if (_isAtm(item) && item.bank == null)
          item.key: l10n.cashDrawerAtmBankRequired,
    };
    setState(() {
      _invalid
        ..clear()
        ..addAll(invalid);
      _invalidFee
        ..clear()
        ..addAll(invalidFee);
      _bankErrors
        ..clear()
        ..addAll(bankErrors);
      _error = null;
      _notice = null;
    });
    if (invalid.isNotEmpty || invalidFee.isNotEmpty || bankErrors.isNotEmpty) {
      return;
    }
    final List<_Item> sentItems = List<_Item>.of(_items);
    final CashResolveInput input = CashResolveInput(
      version: _count.version,
      remainder: remainder,
      items: sentItems.isEmpty
          ? null
          : <CashForgottenItemInput>[
              for (final _Item item in sentItems) _input(item),
            ],
    );
    final CashDrawerApi api = ref.read(cashDrawerApiProvider);
    try {
      final CashCountDto next = await api.resolve(
        _count.id,
        input,
        key: _submission.keyFor(input.toJson()),
      );
      _submission.reset();
      if (!mounted) {
        return;
      }
      unawaited(HapticFeedback.mediumImpact());
      cashDrawerChanged(ref, balances: true);
      showSnack(
        context,
        next.status == CashCountDtoStatus.left
            ? l10n.cashDrawerResultLeftTitle
            : l10n.cashDrawerResultResolvedTitle,
      );
      widget.onResolved(next);
    } on ApiException catch (error) {
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (!mounted) {
        return;
      }
      final Map<int, Detail> banks = resolveBankErrors(error);
      setState(() {
        _error = cashDrawerErrorMessage(
          l10n,
          error,
          locale: locale,
          currency: _count.total.currency,
        );
        for (final MapEntry<int, Detail> e in banks.entries) {
          if (e.key < sentItems.length) {
            _bankErrors[sentItems[e.key].key] = resolveBankErrorText(
              l10n,
              e.value,
            );
          }
        }
      });
      // Resolved elsewhere (or changed): show the count as it is now. When
      // it is still open, continue with its fresh version and keep the
      // typed items.
      if (isStaleCashData(error)) {
        try {
          final CashCountDto fresh = await api.getCount(_count.id);
          if (!mounted) {
            return;
          }
          if (fresh.status == CashCountDtoStatus.open) {
            setState(() {
              _error = null;
              _notice = l10n.cashDrawerResolveReloaded;
            });
          }
          widget.onResolved(fresh);
        } on ApiException {
          // The message above already explains what happened.
        }
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final BigInt remaining = _remaining();
    final String currency = _count.total.currency;
    final Money remainingMoney = countedMoney(remaining, _exponent, currency);
    final String remainingText = formatMoney(context, ref, remainingMoney);
    final String magnitudeText = formatMoney(
      context,
      ref,
      countedMoney(remaining.abs(), _exponent, currency),
    );
    final bool settled = remaining == BigInt.zero;
    final DateTime? countDay = LocalDates.parse(_count.localDate);
    final String? error = _error;
    final String? notice = _notice;
    // Bank accounts are only needed once an item is an ATM withdrawal.
    final AsyncValue<List<AccountDto>>? accounts = _items.any(_isAtm)
        ? ref.watch(usableAccountsProvider)
        : null;
    return SectionCard(
      title: l10n.cashDrawerResolveTitle,
      padding: const EdgeInsets.all(Insets.sm),
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
          child: Text(
            l10n.cashDrawerResolveDescription,
            style: theme.textTheme.bodySmall,
          ),
        ),
        const SizedBox(height: Insets.sm),
        Card(
          color: theme.colorScheme.surfaceContainerHighest,
          child: Semantics(
            liveRegion: true,
            label: l10n.cashDrawerResolveRemainingValue(remainingText),
            child: ExcludeSemantics(
              child: Padding(
                padding: const EdgeInsets.all(Insets.md),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Text(l10n.cashDrawerResolveRemaining),
                    Text(
                      remainingText,
                      key: const ValueKey<String>('resolve-remaining'),
                      style: theme.textTheme.headlineSmall,
                    ),
                    if (settled) Text(l10n.cashDrawerResolveExplained),
                  ],
                ),
              ),
            ),
          ),
        ),
        const SizedBox(height: Insets.sm),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: Insets.sm),
          child: Semantics(
            header: true,
            child: Text(
              _less
                  ? l10n.cashDrawerResolveForgottenExpenses
                  : l10n.cashDrawerResolveForgottenIncome,
              style: theme.textTheme.titleMedium,
            ),
          ),
        ),
        if (_items.isEmpty)
          Padding(
            padding: const EdgeInsets.all(Insets.sm),
            child: Text(
              _less
                  ? l10n.cashDrawerResolveNoExpenses
                  : l10n.cashDrawerResolveNoIncome,
            ),
          ),
        for (int i = 0; i < _items.length; i++)
          _itemCard(context, _items[i], i + 1, countDay, accounts),
        Padding(
          padding: const EdgeInsets.all(Insets.sm),
          child: OutlinedButton.icon(
            style: OutlinedButton.styleFrom(minimumSize: const Size(48, 52)),
            onPressed: () =>
                setState(() => _items.add(_Item(_count.localDate))),
            icon: const Icon(Icons.add),
            label: Text(
              _less
                  ? l10n.cashDrawerResolveAddExpense
                  : l10n.cashDrawerResolveAddIncome,
            ),
          ),
        ),
        if (notice != null)
          Padding(
            padding: const EdgeInsets.all(Insets.sm),
            child: Semantics(
              liveRegion: true,
              child: NoticeBanner(tone: NoticeTone.warning, message: notice),
            ),
          ),
        if (error != null)
          Padding(
            padding: const EdgeInsets.all(Insets.sm),
            child: NoticeBanner(tone: NoticeTone.error, message: error),
          ),
        Padding(
          padding: const EdgeInsets.all(Insets.sm),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              if (settled)
                SubmitButton(
                  label: l10n.cashDrawerResolveSave,
                  onPressed: () => _submit(CashResolveInputRemainder.leave),
                )
              else ...<Widget>[
                SubmitButton(
                  label: l10n.cashDrawerResolveUnexplained(magnitudeText),
                  onPressed: () =>
                      _submit(CashResolveInputRemainder.unexplained),
                ),
                const SizedBox(height: Insets.sm),
                SubmitButton(
                  kind: SubmitButtonKind.outlined,
                  label: l10n.cashDrawerResolveLeave,
                  onPressed: () => _submit(CashResolveInputRemainder.leave),
                ),
              ],
              const SizedBox(height: Insets.sm),
              Text(
                l10n.cashDrawerResolveUnexplainedHelp,
                style: theme.textTheme.bodySmall,
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _itemCard(
    BuildContext context,
    _Item item,
    int n,
    DateTime? day,
    AsyncValue<List<AccountDto>>? accounts,
  ) {
    final AppLocalizations l10n = context.l10n;
    final bool atm = _isAtm(item);
    return Card(
      key: item.key,
      child: Semantics(
        container: true,
        label: l10n.cashDrawerResolveItemLegend(n),
        explicitChildNodes: true,
        child: Padding(
          padding: const EdgeInsets.all(Insets.sm),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              if (!_less) ...<Widget>[
                Text(
                  l10n.cashDrawerResolveItemType,
                  style: Theme.of(context).textTheme.titleSmall,
                ),
                const SizedBox(height: Insets.xs),
                SegmentedButton<bool>(
                  key: ValueKey<String>('item-type-$n'),
                  segments: <ButtonSegment<bool>>[
                    ButtonSegment<bool>(
                      value: false,
                      icon: const Icon(Icons.add_circle_outline),
                      label: Text(l10n.cashDrawerResolveTypeIncome),
                    ),
                    ButtonSegment<bool>(
                      value: true,
                      icon: const Icon(Icons.local_atm_outlined),
                      label: Text(l10n.cashDrawerResolveTypeAtm),
                    ),
                  ],
                  selected: <bool>{item.atm},
                  onSelectionChanged: (Set<bool> v) => setState(() {
                    item.atm = v.first;
                    _bankErrors.remove(item.key);
                    _invalidFee.remove(item.key);
                  }),
                ),
                const SizedBox(height: Insets.sm),
              ],
              if (atm) ...<Widget>[
                Text(
                  l10n.cashDrawerResolveAtmHelp,
                  style: Theme.of(context).textTheme.bodySmall,
                ),
                const SizedBox(height: Insets.sm),
                ..._bankField(context, item, accounts),
                const SizedBox(height: Insets.sm),
              ],
              CashAmountField(
                controller: item.amount,
                label: l10n.cashDrawerResolveAmount,
                currency: _count.total.currency,
                decimals: _exponent > 0,
                errorText: _invalid.contains(item.key)
                    ? l10n.cashDrawerResolveAmountInvalid
                    : null,
                onChanged: (_) => setState(() {}),
              ),
              const SizedBox(height: Insets.sm),
              if (atm)
                CashAmountField(
                  controller: item.fee,
                  label: l10n.cashDrawerAtmFee,
                  helperText: l10n.cashDrawerAtmFeeHelp,
                  currency: _count.total.currency,
                  decimals: _exponent > 0,
                  errorText: _invalidFee.contains(item.key)
                      ? l10n.cashDrawerResolveFeeInvalid
                      : null,
                )
              else
                SelectorField(
                  label: l10n.cashDrawerResolveCategory,
                  value: item.categoryName,
                  placeholder: l10n.cashDrawerResolveNoCategory,
                  icon: Icons.category_outlined,
                  onTap: () => _pickCategory(item),
                ),
              const SizedBox(height: Insets.sm),
              TextField(
                controller: item.note,
                maxLength: 500,
                decoration: InputDecoration(
                  labelText: l10n.cashDrawerResolveNote,
                ),
              ),
              DateSelectorField(
                label: l10n.cashDrawerResolveDate,
                value: item.date,
                lastDate: day,
                onChanged: (String? d) =>
                    setState(() => item.date = d ?? _count.localDate),
              ),
              Align(
                alignment: AlignmentDirectional.centerEnd,
                child: TextButton.icon(
                  style: TextButton.styleFrom(minimumSize: const Size(48, 48)),
                  onPressed: () {
                    setState(() {
                      _items.remove(item);
                      _invalid.remove(item.key);
                      _invalidFee.remove(item.key);
                      _bankErrors.remove(item.key);
                    });
                    // Its fields are still on screen until the next frame.
                    WidgetsBinding.instance.addPostFrameCallback(
                      (_) => item.dispose(),
                    );
                  },
                  icon: const Icon(Icons.delete_outline),
                  label: Text(l10n.cashDrawerResolveRemoveItem(n)),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  List<Widget> _bankField(
    BuildContext context,
    _Item item,
    AsyncValue<List<AccountDto>>? accounts,
  ) {
    final AppLocalizations l10n = context.l10n;
    final List<AccountDto> banks = atmAccountsFor(
      accounts?.value ?? const <AccountDto>[],
      cashAccountId: _count.accountId,
      currency: _count.total.currency,
    );
    return <Widget>[
      if (accounts != null &&
          accounts.hasError &&
          !accounts.isLoading) ...<Widget>[
        NoticeBanner(
          tone: NoticeTone.error,
          message: describeSectionError(context, accounts.error!),
          action: OutlinedButton(
            onPressed: () => ref.invalidate(accountsProvider(false)),
            child: Text(l10n.actionRetry),
          ),
        ),
        const SizedBox(height: Insets.sm),
      ] else if (accounts == null || !accounts.hasValue)
        const CompactLoading()
      else if (banks.isEmpty) ...<Widget>[
        NoticeBanner(message: l10n.cashDrawerAtmNoBanks(_count.total.currency)),
        const SizedBox(height: Insets.sm),
      ],
      SelectorField(
        label: l10n.cashDrawerAtmFrom,
        value: item.bank?.name,
        placeholder: l10n.cashDrawerAtmChooseBank,
        icon: Icons.account_balance_outlined,
        errorText: _bankErrors[item.key],
        enabled: banks.isNotEmpty,
        onTap: banks.isEmpty ? null : () => _pickBank(item, banks),
      ),
    ];
  }
}

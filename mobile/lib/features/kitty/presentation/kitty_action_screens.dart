import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/cash_count.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/denomination_counter.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/accounts/presentation/account_picker.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/cash_drawer/application/cash_drawer_providers.dart';
import 'package:montra_mobile/features/kitty/application/kitty_providers.dart';
import 'package:montra_mobile/features/kitty/data/kitty_api.dart';
import 'package:montra_mobile/features/kitty/domain/kitty_display.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_paths.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_widgets.dart';

/// Loads kitty [kittyId] and builds [builder] with it when [allowed] says
/// the user may do this now; otherwise says why ([denied]).
class _KittyScope extends ConsumerWidget {
  const _KittyScope({
    required this.kittyId,
    required this.title,
    required this.allowed,
    required this.denied,
    required this.builder,
  });

  final String kittyId;
  final String title;
  final bool Function(KittyDetailDto kitty) allowed;
  final String denied;
  final Widget Function(KittyDetailDto kitty) builder;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<KittyDetailDto> kitty = ref.watch(
      kittyDetailProvider(kittyId),
    );
    final KittyDetailDto? k = kitty.value;
    if (k != null) {
      if (!allowed(k)) {
        return Scaffold(
          appBar: AppBar(title: Text(title)),
          body: KittyPermissionDenied(message: denied),
        );
      }
      return builder(k);
    }
    return Scaffold(
      appBar: AppBar(title: Text(title)),
      body: kitty.hasError && !kitty.isLoading
          ? KittyLoadError(
              error: kitty.error!,
              onRetry: () => ref.invalidate(kittyDetailProvider(kittyId)),
            )
          : const LoadingStateView(),
    );
  }
}

void _leave(BuildContext context, String groupId, String kittyId) {
  final GoRouter router = GoRouter.of(context);
  if (router.canPop()) {
    router.pop();
  } else {
    router.go(AppRoutes.groupKitty(groupId, kittyId));
  }
}

/// "I've paid" (a member reports a payment; it counts once the holder
/// confirms it) or, with [record], the holder records a contribution
/// received from a member (confirmed at once). Sent with an
/// `Idempotency-Key`, so a retry never records it twice.
class KittyContributeScreen extends ConsumerWidget {
  /// Creates the screen.
  const KittyContributeScreen({
    required this.groupId,
    required this.kittyId,
    this.record = false,
    super.key,
  });

  /// The group.
  final String groupId;

  /// The kitty.
  final String kittyId;

  /// Whether the holder records money received from a member.
  final bool record;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return _KittyScope(
      kittyId: kittyId,
      title: record ? l10n.ktRecordContribution : l10n.ktIvePaid,
      allowed: (KittyDetailDto k) => record
          ? k.permissions.canRecordForOthers
          : k.permissions.canContribute,
      denied: l10n.ktCannotContribute,
      builder: (KittyDetailDto k) =>
          _ContributeForm(groupId: groupId, kitty: k, record: record),
    );
  }
}

class _ContributeForm extends ConsumerStatefulWidget {
  const _ContributeForm({
    required this.groupId,
    required this.kitty,
    required this.record,
  });

  final String groupId;
  final KittyDetailDto kitty;
  final bool record;

  @override
  ConsumerState<_ContributeForm> createState() => _ContributeFormState();
}

class _ContributeFormState extends ConsumerState<_ContributeForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _original = TextEditingController();
  final TextEditingController _rate = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  String _method = 'cash';
  String? _paidOn;
  bool _foreign = false;
  String? _originalCurrency;
  String? _accountId;
  String? _contributorId;
  ServerFormErrors _errors = ServerFormErrors.none;

  static const Map<String, String> _fields = <String, String>{
    'amount': 'amount',
    'original_amount': 'original',
    'original_currency': 'currency',
    'fx_rate': 'rate',
    'method': 'method',
    'paid_on': 'date',
    'account_id': 'account',
    'contributor_user_id': 'who',
  };

  KittyDetailDto get _k => widget.kitty;
  String get _paidCurrency =>
      _foreign ? (_originalCurrency ?? '') : _k.currency;

  @override
  void dispose() {
    _amount.dispose();
    _original.dispose();
    _rate.dispose();
    super.dispose();
  }

  Future<void> _pickWho() async {
    final AppLocalizations l10n = context.l10n;
    final String? me = ref.read(currentUserIdProvider);
    final String? picked = await showOptionSheet<String>(
      context,
      title: l10n.ktFromWhom,
      selected: _contributorId,
      options: <SheetOption<String>>[
        for (final KittyMemberDto m in _k.members)
          if (m.inKitty && m.person.userId != me)
            SheetOption<String>(
              value: m.person.userId,
              label: kittyPersonName(l10n, m.person),
              icon: Icons.person_outline,
            ),
      ],
    );
    if (picked != null && mounted) {
      setState(() => _contributorId = picked);
    }
  }

  Future<void> _pickCurrency() async {
    final String? code = await showCurrencyPicker(
      context,
      selected: _originalCurrency,
    );
    if (code != null && mounted) {
      setState(() {
        _originalCurrency = code;
        _accountId = null;
      });
    }
  }

  Future<void> _pickAccount() async {
    final AccountDto? picked = await showAccountPicker(
      context,
      selectedId: _accountId,
      currency: _paidCurrency,
      title: context.l10n.ktRecordInAccount,
    );
    if (picked != null && mounted) {
      setState(() => _accountId = picked.id);
    }
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _errors = ServerFormErrors.none);
    final bool valid = _form.currentState?.validate() ?? false;
    final Map<String, String> missing = <String, String>{
      if (widget.record && _contributorId == null) 'who': l10n.ktChooseMember,
      if (_foreign && _originalCurrency == null)
        'currency': l10n.ktChooseCurrency,
    };
    if (missing.isNotEmpty) {
      setState(() => _errors = ServerFormErrors(fields: missing));
    }
    if (!valid || missing.isNotEmpty) {
      return;
    }
    final KittyContributionInput input = KittyContributionInput(
      contributorUserId: widget.record ? _contributorId : null,
      amount: _foreign
          ? null
          : readAmount(context, ref, _amount.text, currency: _k.currency).value,
      originalAmount: _foreign
          ? readAmount(
              context,
              ref,
              _original.text,
              currency: _originalCurrency,
            ).value
          : null,
      originalCurrency: _foreign ? _originalCurrency : null,
      fxRate: _foreign ? _rate.text.trim() : null,
      method: KittyContributionInputMethod.fromJson(_method),
      paidOn: _paidOn,
      accountId: _accountId,
    );
    final KittyApi api = ref.read(kittyApiProvider);
    try {
      await ref
          .read(kittyDetailProvider(_k.id).notifier)
          .apply(
            () => api.contribute(
              _k.id,
              input,
              key: _submission.keyFor(input.toJson()),
            ),
          );
      _submission.reset();
      if (!mounted) {
        return;
      }
      showSnack(
        context,
        widget.record ? l10n.ktRecordedDone : l10n.ktReportedDone,
      );
      _leave(context, widget.groupId, _k.id);
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      setState(() => _errors = kittyFormErrors(l10n, error, fieldMap: _fields));
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String? general = _errors.general;
    final Map<String, AccountDto> accounts = ref.watch(accountIndexProvider);
    final String? who = _contributorId;
    return Scaffold(
      appBar: AppBar(
        title: Text(widget.record ? l10n.ktRecordContribution : l10n.ktIvePaid),
      ),
      body: Form(
        key: _form,
        child: ScrollableContent(
          children: <Widget>[
            if (general != null) ...<Widget>[
              NoticeBanner(
                tone: NoticeTone.error,
                message: general,
                requestId: _errors.requestId,
              ),
              const SizedBox(height: Insets.md),
            ],
            Text(_k.name, style: theme.textTheme.titleMedium),
            if (!widget.record)
              Text(
                l10n.ktPledgeSummary(
                  formatMoney(context, ref, _k.myPledge),
                  formatMoney(context, ref, _k.myConfirmed),
                ),
              ),
            const SizedBox(height: Insets.xs),
            Text(
              widget.record ? l10n.ktRecordHelp : l10n.ktReportHelp,
              style: theme.textTheme.bodySmall,
            ),
            const SizedBox(height: Insets.md),
            if (widget.record) ...<Widget>[
              SelectorField(
                label: l10n.ktFromWhom,
                value: who == null
                    ? null
                    : kittyPersonName(
                        l10n,
                        _k.members
                            .firstWhere(
                              (KittyMemberDto m) => m.person.userId == who,
                            )
                            .person,
                      ),
                icon: Icons.person_outline,
                errorText: _errors['who'],
                onTap: _pickWho,
              ),
              const SizedBox(height: Insets.md),
            ],
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.ktForeignLabel),
              subtitle: Text(l10n.ktForeignHelp(_k.currency)),
              value: _foreign,
              onChanged: (bool v) => setState(() {
                _foreign = v;
                _accountId = null;
              }),
            ),
            if (!_foreign)
              AmountField(
                controller: _amount,
                label: l10n.amountLabel,
                currency: _k.currency,
                errorText: _errors['amount'],
              )
            else ...<Widget>[
              SelectorField(
                label: l10n.ktPaidCurrency,
                value: _originalCurrency,
                icon: Icons.currency_exchange,
                errorText: _errors['currency'],
                onTap: _pickCurrency,
              ),
              const SizedBox(height: Insets.md),
              AmountField(
                controller: _original,
                label: l10n.ktAmountPaid,
                currency: _originalCurrency,
                errorText: _errors['original'],
              ),
              const SizedBox(height: Insets.sm),
              TextFormField(
                controller: _rate,
                keyboardType: const TextInputType.numberWithOptions(
                  decimal: true,
                ),
                decoration: InputDecoration(
                  labelText: l10n.ktRateLabel(
                    _originalCurrency ?? '…',
                    _k.currency,
                  ),
                  helperText: l10n.ktRateHelp,
                  errorText: _errors['rate'],
                ),
                validator: (String? v) =>
                    RegExp(r'^\d+(\.\d+)?$').hasMatch((v ?? '').trim())
                    ? null
                    : l10n.ktRateInvalid,
              ),
            ],
            FormSectionHeader(l10n.ktMethodLabel),
            Wrap(
              spacing: Insets.xs,
              runSpacing: Insets.xs,
              children: <Widget>[
                for (final String m in kittyMethods)
                  ChoiceChip(
                    label: Text(kittyMethodLabel(l10n, m)),
                    selected: _method == m,
                    onSelected: (_) => setState(() => _method = m),
                  ),
              ],
            ),
            Text(l10n.ktMethodHelp, style: theme.textTheme.bodySmall),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.ktPaidOn,
              value: _paidOn,
              emptyLabel: l10n.gxDateToday,
              errorText: _errors['date'],
              clearable: true,
              onChanged: (String? v) => setState(() => _paidOn = v),
            ),
            const SizedBox(height: Insets.md),
            SelectorField(
              label: l10n.optionalLabel(l10n.ktRecordInAccount),
              value: _accountId == null ? null : accounts[_accountId]?.name,
              icon: Icons.account_balance_wallet_outlined,
              helperText: l10n.ktAccountTransferHelp,
              errorText: _errors['account'],
              onTap: _foreign && _originalCurrency == null
                  ? null
                  : _pickAccount,
              onClear: () => setState(() => _accountId = null),
            ),
            const SizedBox(height: Insets.lg),
            SubmitButton(
              label: widget.record ? l10n.ktRecordContribution : l10n.ktReport,
              onPressed: _submit,
            ),
            const SizedBox(height: Insets.sm),
            Text(l10n.ktNeverMovesMoney, style: theme.textTheme.bodySmall),
          ],
        ),
      ),
    );
  }
}

/// The holder counts the kitty's cash by notes and coins (the Cash Drawer
/// counter) or enters the total (money kept in a bank account). A count
/// that differs from cash on hand needs a reason; an unexplained
/// difference is recorded for every member to see.
class KittyCountScreen extends ConsumerWidget {
  /// Creates the screen.
  const KittyCountScreen({
    required this.groupId,
    required this.kittyId,
    super.key,
  });

  /// The group.
  final String groupId;

  /// The kitty.
  final String kittyId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return _KittyScope(
      kittyId: kittyId,
      title: l10n.ktCountCash,
      allowed: (KittyDetailDto k) => k.permissions.canCount,
      denied: l10n.ktCannotCount,
      builder: (KittyDetailDto k) => _CountForm(groupId: groupId, kitty: k),
    );
  }
}

class _CountForm extends ConsumerStatefulWidget {
  const _CountForm({required this.groupId, required this.kitty});

  final String groupId;
  final KittyDetailDto kitty;

  @override
  ConsumerState<_CountForm> createState() => _CountFormState();
}

class _CountFormState extends ConsumerState<_CountForm> {
  final TextEditingController _total = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  final Map<String, int> _quantities = <String, int>{};
  final List<Denomination> _added = <Denomination>[];
  bool _byNotes = true;
  String? _reason;
  late String _treatment = widget.kitty.unexplainedTreatment.json;
  String? _error;

  KittyDetailDto get _k => widget.kitty;

  @override
  void dispose() {
    _total.dispose();
    super.dispose();
  }

  List<Denomination> _visible(CashDenominationSetDto set) {
    final Set<Denomination> all = <Denomination>{
      for (final CashDenominationDto d in set.denominations)
        Denomination(_kindOf(d.kind), d.value.amount),
    };
    return CashCount.sorted(<Denomination>[
      for (final CashDenominationDto d in set.denominations)
        if (!d.hidden) Denomination(_kindOf(d.kind), d.value.amount),
      for (final Denomination d in _added)
        if (!all.contains(d)) d,
    ], set.exponent);
  }

  static DenominationKind _kindOf(CashDenominationDtoKind kind) =>
      kind == CashDenominationDtoKind.coin
      ? DenominationKind.coin
      : DenominationKind.note;

  /// The counted total in minor units, or null when not entered yet.
  BigInt? _countedMinor(CashDenominationSetDto? set, int exponent) {
    if (_byNotes) {
      if (set == null) {
        return null;
      }
      return CashCount.total(<CounterLine>[
        for (final Denomination d in _visible(set))
          CounterLine(d, _quantities[d.key] ?? 0),
      ], exponent);
    }
    final String? v = readAmount(
      context,
      ref,
      _total.text,
      currency: _k.currency,
      allowZero: true,
    ).value;
    return v == null ? null : CashCount.toMinor(v, exponent);
  }

  Future<void> _submit(CashDenominationSetDto? set, BigInt? difference) async {
    final AppLocalizations l10n = context.l10n;
    final int exponent = exponentFor(_k.currency);
    final BigInt? counted = _countedMinor(set, exponent);
    if (counted == null) {
      setState(() => _error = l10n.ktCountMissing);
      return;
    }
    if (difference != null && difference != BigInt.zero && _reason == null) {
      setState(() => _error = l10n.ktErrCountDiffers);
      return;
    }
    setState(() => _error = null);
    final KittyCashCountInput input = KittyCashCountInput(
      lines: _byNotes && set != null
          ? <KittyCountLineInput>[
              for (final Denomination d in _visible(set))
                if ((_quantities[d.key] ?? 0) > 0)
                  KittyCountLineInput(
                    kind: KittyCountLineInputKind.fromJson(d.kind.wire),
                    value: d.value,
                    quantity: _quantities[d.key]!,
                  ),
            ]
          : null,
      counted: _byNotes ? null : CashCount.toDecimal(counted, exponent),
      reason: difference == null || difference == BigInt.zero
          ? null
          : KittyCashCountInputReason.fromJson(_reason!),
      treatment: _reason == 'unexplained'
          ? KittyCashCountInputTreatment.fromJson(_treatment)
          : null,
    );
    final KittyCashCountInput body = _byNotes && (input.lines?.isEmpty ?? true)
        ? KittyCashCountInput(
            counted: '0',
            reason: input.reason,
            treatment: input.treatment,
          )
        : input;
    final KittyApi api = ref.read(kittyApiProvider);
    try {
      await ref
          .read(kittyDetailProvider(_k.id).notifier)
          .apply(
            () => api.countCash(
              _k.id,
              body,
              key: _submission.keyFor(body.toJson()),
            ),
          );
      _submission.reset();
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.ktCountSaved);
      if (_reason == 'missed_expense') {
        // Add the missed expense now, already paid from this kitty.
        unawaited(
          GoRouter.of(context)
              .pushReplacement(KittyPaths.addExpense(widget.groupId, _k.id)),
        );
        return;
      }
      _leave(context, widget.groupId, _k.id);
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      setState(() => _error = kittyError(l10n, error));
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String locale = Localizations.localeOf(context).toString();
    final AsyncValue<CashDenominationSetDto> denominations = ref.watch(
      cashDenominationsProvider(_k.currency),
    );
    final CashDenominationSetDto? set = denominations.value;
    final int exponent = set?.exponent ?? exponentFor(_k.currency);
    final BigInt? counted = _countedMinor(set, exponent);
    final BigInt expected = CashCount.toMinor(_k.cashOnHand.amount, exponent);
    final BigInt? difference = counted == null ? null : counted - expected;
    final String? error = _error;
    String show(BigInt minor) =>
        formatMoneyText(countedMoney(minor, exponent, _k.currency), locale);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.ktCountCash)),
      body: ScrollableContent(
        children: <Widget>[
          if (error != null) ...<Widget>[
            NoticeBanner(tone: NoticeTone.error, message: error),
            const SizedBox(height: Insets.md),
          ],
          Text(_k.name, style: theme.textTheme.titleMedium),
          DetailRow(
            label: l10n.ktExpectedCash,
            semanticsValue: formatMoney(context, ref, _k.cashOnHand),
            child: MoneyText(_k.cashOnHand),
          ),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(l10n.ktCountByNotes),
            subtitle: Text(l10n.ktCountByNotesHelp),
            value: _byNotes,
            onChanged: (bool v) => setState(() => _byNotes = v),
          ),
          if (_byNotes)
            if (set != null)
              DenominationCounter(
                label: l10n.ktCountCounterLabel(_k.name),
                currency: _k.currency,
                exponent: set.exponent,
                denominations: _visible(set),
                quantities: _quantities,
                onQuantityChange: (Denomination d, int q) =>
                    setState(() => _quantities[d.key] = q),
                onAddDenomination: (Denomination d) =>
                    setState(() => _added.add(d)),
              )
            else if (denominations.hasError && !denominations.isLoading)
              Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(kittyError(l10n, denominations.error!)),
                  TextButton.icon(
                    onPressed: () =>
                        ref.invalidate(cashDenominationsProvider(_k.currency)),
                    icon: const Icon(Icons.refresh),
                    label: Text(l10n.actionRetry),
                  ),
                ],
              )
            else
              const Padding(
                padding: EdgeInsets.all(Insets.md),
                child: Center(child: CircularProgressIndicator()),
              )
          else
            AmountField(
              controller: _total,
              label: l10n.ktCountedTotal,
              currency: _k.currency,
              allowZero: true,
              onChanged: (_) => setState(() {}),
            ),
          const SizedBox(height: Insets.md),
          if (difference != null)
            Semantics(
              liveRegion: true,
              child: Text(
                difference == BigInt.zero
                    ? l10n.ktCountMatchesLive
                    : difference > BigInt.zero
                    ? l10n.ktCountOver(show(difference))
                    : l10n.ktCountShort(show(-difference)),
                style: theme.textTheme.titleSmall,
              ),
            ),
          if (difference != null && difference != BigInt.zero) ...<Widget>[
            FormSectionHeader(l10n.ktCountWhy),
            RadioGroup<String>(
              groupValue: _reason,
              onChanged: (String? v) => setState(() => _reason = v),
              child: Column(
                children: <Widget>[
                  RadioListTile<String>(
                    contentPadding: EdgeInsets.zero,
                    value: 'missed_expense',
                    title: Text(l10n.ktCountMissedExpense),
                    subtitle: Text(l10n.ktCountMissedExpenseHelp),
                  ),
                  RadioListTile<String>(
                    contentPadding: EdgeInsets.zero,
                    value: 'missed_contribution',
                    title: Text(l10n.ktCountMissedContribution),
                    subtitle: Text(l10n.ktCountMissedContributionHelp),
                  ),
                  RadioListTile<String>(
                    contentPadding: EdgeInsets.zero,
                    value: 'unexplained',
                    title: Text(l10n.ktCountUnexplained),
                    subtitle: Text(l10n.ktCountUnexplainedHelp),
                  ),
                ],
              ),
            ),
            if (_reason == 'missed_expense') ...<Widget>[
              Align(
                alignment: AlignmentDirectional.centerStart,
                child: OutlinedButton.icon(
                  onPressed: () =>
                      GoRouter.of(context)
                          .push(KittyPaths.addExpense(widget.groupId, _k.id)),
                  icon: const Icon(Icons.receipt_long_outlined),
                  label: Text(l10n.ktAddMissedExpense),
                ),
              ),
              Text(
                l10n.ktAddMissedExpenseHelp,
                style: theme.textTheme.bodySmall,
              ),
            ],
            if (_reason == 'unexplained')
              RadioGroup<String>(
                groupValue: _treatment,
                onChanged: (String? v) =>
                    setState(() => _treatment = v ?? _treatment),
                child: Column(
                  children: <Widget>[
                    RadioListTile<String>(
                      contentPadding: EdgeInsets.zero,
                      value: 'holder_absorbs',
                      title: Text(l10n.ktTreatmentHolder),
                      subtitle: Text(l10n.ktTreatmentHolderHelp),
                    ),
                    RadioListTile<String>(
                      contentPadding: EdgeInsets.zero,
                      value: 'split_equally',
                      title: Text(l10n.ktTreatmentSplit),
                      subtitle: Text(l10n.ktTreatmentSplitHelp),
                    ),
                  ],
                ),
              ),
          ],
          const SizedBox(height: Insets.lg),
          SubmitButton(
            label: l10n.ktSaveCount,
            onPressed: () => _submit(set, difference),
          ),
        ],
      ),
    );
  }
}

/// The holder or an admin asks for a top-up: a total, split by the pledge
/// method or by spend so far, previewed person by person before it is
/// sent (with an `Idempotency-Key`).
class KittyTopUpScreen extends ConsumerWidget {
  /// Creates the screen.
  const KittyTopUpScreen({
    required this.groupId,
    required this.kittyId,
    super.key,
  });

  /// The group.
  final String groupId;

  /// The kitty.
  final String kittyId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    return _KittyScope(
      kittyId: kittyId,
      title: l10n.ktRequestTopUp,
      allowed: (KittyDetailDto k) => k.permissions.canRequestTopUp,
      denied: l10n.ktCannotTopUp,
      builder: (KittyDetailDto k) => _TopUpForm(groupId: groupId, kitty: k),
    );
  }
}

class _TopUpForm extends ConsumerStatefulWidget {
  const _TopUpForm({required this.groupId, required this.kitty});

  final String groupId;
  final KittyDetailDto kitty;

  @override
  ConsumerState<_TopUpForm> createState() => _TopUpFormState();
}

class _TopUpFormState extends ConsumerState<_TopUpForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _amount = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  late String _basis = widget.kitty.topUpBasis.json;
  KittyTopUpPreviewDto? _preview;
  String? _previewFor;
  ServerFormErrors _errors = ServerFormErrors.none;

  KittyDetailDto get _k => widget.kitty;

  @override
  void dispose() {
    _amount.dispose();
    super.dispose();
  }

  KittyTopUpInput? _input() {
    if (!(_form.currentState?.validate() ?? false)) {
      return null;
    }
    final String? amount = readAmount(
      context,
      ref,
      _amount.text,
      currency: _k.currency,
    ).value;
    return amount == null
        ? null
        : KittyTopUpInput(
            amount: amount,
            basis: KittyTopUpInputBasis.fromJson(_basis),
          );
  }

  Future<void> _previewShares() async {
    final AppLocalizations l10n = context.l10n;
    final KittyTopUpInput? input = _input();
    if (input == null) {
      return;
    }
    setState(() => _errors = ServerFormErrors.none);
    try {
      final KittyTopUpPreviewDto p = await ref
          .read(kittyApiProvider)
          .previewTopUp(_k.id, input);
      if (mounted) {
        setState(() {
          _preview = p;
          _previewFor = '${input.amount}|$_basis';
        });
      }
    } on Object catch (error) {
      if (mounted) {
        setState(
          () => _errors = kittyFormErrors(
            l10n,
            error,
            fieldMap: const <String, String>{'amount': 'amount'},
          ),
        );
      }
    }
  }

  Future<void> _send() async {
    final AppLocalizations l10n = context.l10n;
    final KittyTopUpInput? input = _input();
    if (input == null) {
      return;
    }
    final KittyApi api = ref.read(kittyApiProvider);
    try {
      await ref
          .read(kittyDetailProvider(_k.id).notifier)
          .apply(
            () => api.requestTopUp(
              _k.id,
              input,
              key: _submission.keyFor(input.toJson()),
            ),
          );
      _submission.reset();
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.ktTopUpSent);
      _leave(context, widget.groupId, _k.id);
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      setState(
        () => _errors = kittyFormErrors(
          l10n,
          error,
          fieldMap: const <String, String>{'amount': 'amount'},
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final KittyTopUpPreviewDto? preview = _preview;
    final String? amount = _amount.text.trim().isEmpty
        ? null
        : readAmount(context, ref, _amount.text, currency: _k.currency).value;
    final bool previewCurrent =
        preview != null && _previewFor == '$amount|$_basis';
    final String? general = _errors.general;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.ktRequestTopUp)),
      body: Form(
        key: _form,
        child: ScrollableContent(
          children: <Widget>[
            if (general != null) ...<Widget>[
              NoticeBanner(
                tone: NoticeTone.error,
                message: general,
                requestId: _errors.requestId,
              ),
              const SizedBox(height: Insets.md),
            ],
            Text(_k.name, style: theme.textTheme.titleMedium),
            DetailRow(
              label: l10n.ktCashOnHand,
              semanticsValue: formatMoney(context, ref, _k.cashOnHand),
              child: MoneyText(_k.cashOnHand),
            ),
            const SizedBox(height: Insets.sm),
            AmountField(
              controller: _amount,
              label: l10n.ktTopUpTotal,
              currency: _k.currency,
              errorText: _errors['amount'],
              onChanged: (_) => setState(() {}),
            ),
            FormSectionHeader(l10n.ktBasisLabel),
            RadioGroup<String>(
              groupValue: _basis,
              onChanged: (String? v) => setState(() => _basis = v ?? _basis),
              child: Column(
                children: <Widget>[
                  RadioListTile<String>(
                    contentPadding: EdgeInsets.zero,
                    value: 'pledge_method',
                    title: Text(l10n.ktBasisPledge),
                  ),
                  RadioListTile<String>(
                    contentPadding: EdgeInsets.zero,
                    value: 'spend_so_far',
                    title: Text(l10n.ktBasisSpend),
                  ),
                ],
              ),
            ),
            const SizedBox(height: Insets.sm),
            OutlinedButton.icon(
              onPressed: _previewShares,
              icon: const Icon(Icons.preview_outlined),
              label: Text(l10n.ktPreviewShares),
            ),
            if (preview != null && previewCurrent) ...<Widget>[
              const SizedBox(height: Insets.md),
              SectionCard(
                title: l10n.ktEachShare,
                children: <Widget>[
                  for (final KittyTopUpShare s in preview.shares)
                    DetailRow(
                      label: kittyPersonName(l10n, s.person),
                      semanticsValue: formatMoney(context, ref, s.amount),
                      child: MoneyText(s.amount),
                    ),
                  Padding(
                    padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                    child: Text(
                      l10n.ktPreviewRule,
                      style: theme.textTheme.bodySmall,
                    ),
                  ),
                ],
              ),
            ],
            const SizedBox(height: Insets.lg),
            SubmitButton(
              label: l10n.ktSendTopUp,
              onPressed: previewCurrent ? _send : null,
            ),
            if (!previewCurrent)
              Padding(
                padding: const EdgeInsets.only(top: Insets.xs),
                child: Text(
                  l10n.ktPreviewFirst,
                  style: theme.textTheme.bodySmall,
                ),
              ),
          ],
        ),
      ),
    );
  }
}

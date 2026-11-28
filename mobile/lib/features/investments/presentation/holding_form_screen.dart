import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/investments/application/investments_providers.dart';
import 'package:montra_mobile/features/investments/data/investments_api.dart';
import 'package:montra_mobile/features/investments/domain/investments_display.dart';
import 'package:montra_mobile/features/investments/presentation/investments_widgets.dart';

/// Add a holding (WAVE3 §3.2): a label only (account or folio numbers are
/// refused with `masked_only` under the field; at most the last 4
/// characters are kept), an optional linked asset account, deposit terms
/// with a maturity preview "as per these terms" (or the bank's figure), or
/// an opening amount, units, a maturity date and a SIP; a PPF/EPF estimate
/// rate.
class HoldingFormScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const HoldingFormScreen({super.key});

  @override
  ConsumerState<HoldingFormScreen> createState() => _HoldingFormScreenState();
}

class _HoldingFormScreenState extends ConsumerState<HoldingFormScreen> {
  final IdempotentSubmission _submission = IdempotentSubmission();
  final TextEditingController _label = TextEditingController();
  final TextEditingController _institution = TextEditingController();
  final TextEditingController _ref = TextEditingController();
  final TextEditingController _currency = TextEditingController();
  final TextEditingController _started = TextEditingController(
    text: LocalDates.format(DateTime.now()),
  );
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _rate = TextEditingController();
  final TextEditingController _months = TextEditingController(text: '12');
  final TextEditingController _days = TextEditingController(text: '0');
  final TextEditingController _bank = TextEditingController();
  final TextEditingController _maturity = TextEditingController();
  final TextEditingController _opening = TextEditingController();
  final TextEditingController _openingUnits = TextEditingController();
  final TextEditingController _sip = TextEditingController();
  final TextEditingController _sipDay = TextEditingController();
  final TextEditingController _projRate = TextEditingController();
  final TextEditingController _projContrib = TextEditingController();
  final TextEditingController _notes = TextEditingController();
  String _type = 'fd';
  String _goldForm = 'physical';
  String _compounding = 'quarterly';
  String _accountId = '';
  bool _counted = false;
  InvestmentMaturity? _preview;
  String? _error;
  Map<String, String> _fieldErrors = const <String, String>{};
  bool _busy = false;

  bool get _deposit => isDepositType(_type);
  bool get _fd => _type == 'fd';

  @override
  void initState() {
    super.initState();
    final AuthState auth = ref.read(authControllerProvider);
    _currency.text = auth is SignedIn ? auth.user.baseCurrency : 'INR';
  }

  @override
  void dispose() {
    for (final TextEditingController c in <TextEditingController>[
      _label,
      _institution,
      _ref,
      _currency,
      _started,
      _amount,
      _rate,
      _months,
      _days,
      _bank,
      _maturity,
      _opening,
      _openingUnits,
      _sip,
      _sipDay,
      _projRate,
      _projContrib,
      _notes,
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  static String? _opt(TextEditingController c) {
    final String v = c.text.trim();
    return v.isEmpty ? null : v;
  }

  Future<void> _calculate() async {
    final AppLocalizations l10n = context.l10n;
    try {
      final InvestmentCalcResult r = await ref
          .read(investmentsApiProvider)
          .calculate(
            InvestmentCalcInput(
              amount: _amount.text.trim(),
              currency: _currency.text.trim().toUpperCase(),
              holdingType: InvestmentCalcInputHoldingType.fromJson(_type),
              ratePercent: _rate.text.trim(),
              startedOn: _started.text.trim(),
              tenureMonths: int.tryParse(_months.text.trim()) ?? 0,
              tenureDays: _fd ? int.tryParse(_days.text.trim()) ?? 0 : null,
              compounding: _fd
                  ? InvestmentCalcInputCompounding.fromJson(_compounding)
                  : null,
            ),
          );
      setState(() {
        _preview = r.maturity;
        _error = null;
      });
    } on Object catch (error) {
      setState(() {
        _preview = null;
        _error = investmentsErrorText(l10n, error);
        _fieldErrors = investmentsFieldErrors(l10n, error);
      });
    }
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    if (_label.text.trim().isEmpty) {
      setState(() {
        _error = l10n.invLabelRequired;
        _fieldErrors = <String, String>{'label': l10n.invLabelRequired};
      });
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
      _fieldErrors = const <String, String>{};
    });
    final String started = _started.text.trim();
    final bool projectable = isProjectableType(_type);
    final HoldingInput input = HoldingInput(
      holdingType: HoldingInputHoldingType.fromJson(_type),
      label: _label.text.trim(),
      currency: _currency.text.trim().toUpperCase(),
      startedOn: started,
      goldForm: _type == 'gold'
          ? HoldingInputGoldForm.fromJson(_goldForm)
          : null,
      institutionLabel: _opt(_institution),
      refLast4: _opt(_ref),
      linkedAccountId: _accountId.isEmpty ? null : _accountId,
      countedInAccount: _accountId.isEmpty ? null : _counted,
      notes: _opt(_notes),
      amount: _deposit ? _amount.text.trim() : null,
      ratePercent: _deposit ? _rate.text.trim() : null,
      tenureMonths: _deposit ? int.tryParse(_months.text.trim()) : null,
      tenureDays: _fd ? int.tryParse(_days.text.trim()) : null,
      compounding: _fd ? HoldingInputCompounding.fromJson(_compounding) : null,
      bankMaturity: _deposit ? _opt(_bank) : null,
      maturityDate: _deposit ? null : _opt(_maturity),
      openingAmount: _deposit ? null : _opt(_opening),
      openingUnits: _deposit ? null : _opt(_openingUnits),
      sip: !_deposit && _sip.text.trim().isNotEmpty
          ? HoldingSipInput(
              amount: _sip.text.trim(),
              day:
                  int.tryParse(_sipDay.text.trim()) ??
                  (DateTime.tryParse(started)?.day ?? 1).clamp(1, 28),
              start: started,
            )
          : null,
      projectionRatePercent: projectable ? _opt(_projRate) : null,
      projectionContribution: projectable && _opt(_projRate) != null
          ? _opt(_projContrib)
          : null,
    );
    try {
      final HoldingDetailDto d = await ref
          .read(investmentsApiProvider)
          .create(input, key: _submission.keyFor(input.toJson()));
      _submission.reset();
      ref.read(investmentsRevisionProvider.notifier).bump();
      if (mounted) {
        context.pushReplacement(AppRoutes.holding(d.holding.id));
      }
    } on Object catch (error) {
      setState(() {
        _error = investmentsErrorText(l10n, error);
        _fieldErrors = investmentsFieldErrors(l10n, error);
      });
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  /// The currency from the supported list (as on the web); a new one
  /// unlinks an account in the old currency.
  Future<void> _pickCurrency() async {
    final String current = _currency.text.trim().toUpperCase();
    final String? code = await showCurrencyPicker(context, selected: current);
    if (code != null && code != current && mounted) {
      setState(() {
        _currency.text = code;
        _accountId = '';
        _counted = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String currency = _currency.text.trim().toUpperCase();
    final List<AccountDto> accounts = <AccountDto>[
      for (final AccountDto a
          in ref.watch(accountsProvider(false)).value ?? const <AccountDto>[])
        if (a.owned &&
            !a.isLiability &&
            a.status != AccountDtoStatus.closed &&
            a.currency == currency)
          a,
    ];
    TextField field(
      TextEditingController c,
      String label,
      String key, {
      bool number = false,
      String? help,
    }) => TextField(
      controller: c,
      keyboardType: number
          ? const TextInputType.numberWithOptions(decimal: true)
          : null,
      decoration: InputDecoration(
        labelText: label,
        helperText: help,
        helperMaxLines: 3,
        errorText: _fieldErrors[key],
        errorMaxLines: 3,
      ),
    );
    return Scaffold(
      appBar: AppBar(title: Text(l10n.invNewTitle)),
      body: ScrollableContent(
        children: <Widget>[
          if (_error != null)
            Semantics(
              liveRegion: true,
              child: Text(
                _error!,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            ),
          DropdownButtonFormField<String>(
            initialValue: _type,
            decoration: InputDecoration(labelText: l10n.invType),
            items: <DropdownMenuItem<String>>[
              for (final String t in holdingTypes)
                DropdownMenuItem<String>(
                  value: t,
                  child: Text(holdingTypeLabel(l10n, t)),
                ),
            ],
            onChanged: (String? t) => setState(() {
              _type = t ?? _type;
              _preview = null;
            }),
          ),
          if (_type == 'gold')
            DropdownButtonFormField<String>(
              initialValue: _goldForm,
              decoration: InputDecoration(labelText: l10n.invGoldForm),
              items: <DropdownMenuItem<String>>[
                for (final String g in <String>['physical', 'digital', 'sgb'])
                  DropdownMenuItem<String>(
                    value: g,
                    child: Text(goldFormLabel(l10n, g)),
                  ),
              ],
              onChanged: (String? g) =>
                  setState(() => _goldForm = g ?? _goldForm),
            ),
          field(_label, l10n.invLabel, 'label', help: l10n.invLabelHelp),
          field(_institution, l10n.invInstitution, 'institution_label'),
          field(_ref, l10n.invRef, 'ref_last4', help: l10n.invRefHelp),
          SelectorField(
            key: const Key('holding.currency'),
            label: l10n.invCurrency,
            value: currency,
            icon: Icons.currency_exchange,
            errorText: _fieldErrors['currency'],
            onTap: _pickCurrency,
          ),
          field(_started, l10n.invStartedOn, 'started_on'),
          DropdownButtonFormField<String>(
            key: ValueKey<String>('account-$currency'),
            initialValue: _accountId,
            isExpanded: true,
            decoration: InputDecoration(
              labelText: l10n.invLinkedAccount,
              helperText: l10n.invAccountHelp,
              helperMaxLines: 2,
              errorText: _fieldErrors['linked_account_id'],
            ),
            items: <DropdownMenuItem<String>>[
              DropdownMenuItem<String>(
                value: '',
                child: Text(l10n.invAccountNone),
              ),
              for (final AccountDto a in accounts)
                DropdownMenuItem<String>(value: a.id, child: Text(a.name)),
            ],
            onChanged: (String? id) => setState(() {
              _accountId = id ?? '';
              if (_accountId.isEmpty) {
                _counted = false;
              }
            }),
          ),
          if (_accountId.isNotEmpty)
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.invCountedSwitch),
              subtitle: Text(l10n.invCountedHelp),
              value: _counted,
              onChanged: (bool on) => setState(() => _counted = on),
            ),
          if (_deposit) ...<Widget>[
            field(
              _amount,
              _fd ? l10n.invPrincipal : l10n.invInstallment,
              'amount',
              number: true,
            ),
            field(_rate, l10n.invRatePercent, 'rate_percent', number: true),
            if (_fd)
              DropdownButtonFormField<String>(
                initialValue: _compounding,
                decoration: InputDecoration(labelText: l10n.invCompounding),
                items: <DropdownMenuItem<String>>[
                  for (final String c in compoundings)
                    DropdownMenuItem<String>(
                      value: c,
                      child: Text(compoundingLabel(l10n, c)),
                    ),
                ],
                onChanged: (String? c) =>
                    setState(() => _compounding = c ?? _compounding),
              ),
            field(_months, l10n.invMonths, 'tenure_months', number: true),
            if (_fd)
              field(_days, l10n.invTenureDays, 'tenure_days', number: true),
            field(
              _bank,
              l10n.invBankMaturity,
              'bank_maturity',
              number: true,
              help: l10n.invBankMaturityHelp,
            ),
            const SizedBox(height: Insets.sm),
            OutlinedButton(
              onPressed: _calculate,
              child: Text(l10n.invPreviewMaturity),
            ),
            if (_preview != null) MaturityView(maturity: _preview!),
          ] else ...<Widget>[
            field(_opening, l10n.invOpening, 'opening_amount', number: true),
            field(
              _openingUnits,
              l10n.invOpeningUnits,
              'opening_units',
              number: true,
            ),
            field(_maturity, l10n.invMaturityDate, 'maturity_date'),
            field(
              _sip,
              l10n.invSipAmount,
              'sip',
              number: true,
              help: l10n.invSipHelp,
            ),
            field(_sipDay, l10n.invSipDay, 'sip', number: true),
          ],
          if (isProjectableType(_type)) ...<Widget>[
            field(
              _projRate,
              l10n.invProjectionRate,
              'projection_rate_percent',
              number: true,
              help: l10n.invProjectionRateHelp,
            ),
            field(
              _projContrib,
              l10n.invProjectionContrib,
              'projection_contribution',
              number: true,
            ),
          ],
          field(_notes, l10n.invNotes, 'notes'),
          const SizedBox(height: Insets.md),
          FilledButton(
            onPressed: _busy ? null : _save,
            child: Text(l10n.invAdd),
          ),
        ],
      ),
    );
  }
}

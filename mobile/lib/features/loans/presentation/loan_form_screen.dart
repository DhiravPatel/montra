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
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/auth/auth_state.dart';
import 'package:montra_mobile/core/finance/number_locale.dart';
import 'package:montra_mobile/core/formatting/amount_input.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/loans/application/loans_providers.dart';
import 'package:montra_mobile/features/loans/data/loans_api.dart';
import 'package:montra_mobile/features/loans/domain/loan_types.dart';
import 'package:montra_mobile/features/loans/domain/loans_codes.dart';
import 'package:montra_mobile/features/loans/domain/loans_display.dart';
import 'package:montra_mobile/features/loans/presentation/liability_account_picker.dart';
import 'package:montra_mobile/features/loans/presentation/loan_preview_view.dart';
import 'package:montra_mobile/features/loans/presentation/loans_widgets.dart';

/// Adds a loan (with an `Idempotency-Key`, so a retry never adds it twice)
/// or changes the terms of [loanId] (every term with the loaded `version`;
/// a change made elsewhere reloads the form and says so).
///
/// The schedule preview follows the form as the person types (debounced):
/// EMI, total interest, end date and every row, before anything is saved.
/// The loan sits on a liability account (or a new one) and never changes
/// its balance.
class LoanFormScreen extends ConsumerWidget {
  /// Creates the form.
  const LoanFormScreen({this.loanId, super.key});

  /// Loan to edit, or null to add one.
  final String? loanId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final String? id = loanId;
    if (id == null) {
      return const LoanForm();
    }
    final AppLocalizations l10n = context.l10n;
    return ref
        .watch(loanProvider(id))
        .when(
          skipLoadingOnReload: true,
          data: (LoanDetail loan) => switch (loan.state) {
            LoanDetailState.archived => Scaffold(
              appBar: AppBar(title: Text(l10n.loansEditTitle)),
              body: MessageStateView(
                icon: Icons.archive_outlined,
                title: l10n.loansEditArchivedTitle,
                body: l10n.loansErrArchived,
              ),
            ),
            // A closed loan keeps its terms (the server answers loan_closed).
            LoanDetailState.closed => Scaffold(
              appBar: AppBar(title: Text(l10n.loansEditTitle)),
              body: MessageStateView(
                icon: Icons.lock_outline,
                title: l10n.loansClosedTitle,
                body: l10n.loansErrClosed,
              ),
            ),
            _ => LoanForm(original: loan),
          },
          loading: () => Scaffold(
            appBar: AppBar(title: Text(l10n.loansEditTitle)),
            body: const LoadingStateView(),
          ),
          error: (Object error, StackTrace _) => Scaffold(
            appBar: AppBar(title: Text(l10n.loansEditTitle)),
            body: isLoanNotFound(error)
                ? const LoanNotFoundView()
                : ErrorStateView(
                    error: error,
                    onRetry: () => ref.invalidate(loanProvider(id)),
                  ),
          ),
        );
  }
}

enum _TermBy { tenure, emi }

/// The loan form (exposed for tests).
class LoanForm extends ConsumerStatefulWidget {
  /// Creates the form; [original] is the loan being edited.
  const LoanForm({this.original, this.debounce, super.key});

  /// The loan being edited.
  final LoanDetail? original;

  /// How long typing pauses before the preview is read (tests shorten it).
  final Duration? debounce;

  @override
  ConsumerState<LoanForm> createState() => _LoanFormState();
}

class _LoanFormState extends ConsumerState<LoanForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _label = TextEditingController();
  final TextEditingController _ref = TextEditingController();
  final TextEditingController _principal = TextEditingController();
  final TextEditingController _rate = TextEditingController();
  final TextEditingController _emiDay = TextEditingController();
  final TextEditingController _tenure = TextEditingController();
  final TextEditingController _emi = TextEditingController();
  final TextEditingController _fee = TextEditingController();
  final TextEditingController _gst = TextEditingController();
  final TextEditingController _paidThrough = TextEditingController();
  final TextEditingController _notes = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();

  String _type = loanTypes.first;
  String? _accountId;
  String? _accountName;
  String? _currency;
  String? _startOn;
  String? _firstDueOn;
  _TermBy _termBy = _TermBy.tenure;
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _conflictReloaded = false;

  Timer? _debounce;
  int _previewSeq = 0;
  bool _previewLoading = false;
  LoanPreview? _preview;
  Object? _previewError;

  static const Map<String, String> _fields = <String, String>{
    'lender_label': 'label',
    'lender_ref': 'ref',
    'loan_type': 'type',
    'account_id': 'account',
    'currency': 'account',
    'principal': 'principal',
    'annual_rate': 'rate',
    'start_on': 'start',
    'emi_day': 'emiDay',
    'first_due_on': 'firstDue',
    'tenure_months': 'tenure',
    'emi': 'emi',
    'processing_fee': 'fee',
    'gst': 'gst',
    'paid_through': 'paidThrough',
    'notes': 'notes',
  };

  bool get _editing => widget.original != null;

  @override
  void initState() {
    super.initState();
    final LoanDetail? original = widget.original;
    if (original != null) {
      _load(original);
      _schedulePreview();
      return;
    }
    final AuthState auth = ref.read(authControllerProvider);
    _currency = auth is SignedIn ? auth.user.baseCurrency : null;
  }

  @override
  void didUpdateWidget(covariant LoanForm oldWidget) {
    super.didUpdateWidget(oldWidget);
    final LoanDetail? next = widget.original;
    if (next != null && next.version != oldWidget.original?.version) {
      // A newer version arrived (after a conflict): show what is stored now.
      _load(next);
      _schedulePreview();
    }
  }

  void _load(LoanDetail x) {
    final LoanTerms t = x.terms;
    _type = x.loanType.json;
    _label.text = x.lenderLabel;
    _ref.text = x.lenderRef ?? '';
    _accountId = x.accountId;
    _accountName = x.accountName;
    _currency = x.currency;
    _principal.text = t.principal.amount;
    _rate.text = t.annualRate;
    _startOn = t.startOn;
    _emiDay.text = '${t.emiDay}';
    _firstDueOn = t.firstDueOn;
    final Money? emi = t.emiEntered;
    if (emi != null) {
      _termBy = _TermBy.emi;
      _emi.text = emi.amount;
    } else {
      _termBy = _TermBy.tenure;
      _tenure.text = '${t.tenureMonths}';
    }
    _fee.text = t.processingFee?.amount ?? '';
    _gst.text = t.gst?.amount ?? '';
    _paidThrough.text = t.paidThrough == 0 ? '' : '${t.paidThrough}';
    _notes.text = t.notes ?? '';
  }

  @override
  void dispose() {
    _debounce?.cancel();
    for (final TextEditingController c in <TextEditingController>[
      _label,
      _ref,
      _principal,
      _rate,
      _emiDay,
      _tenure,
      _emi,
      _fee,
      _gst,
      _paidThrough,
      _notes,
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  String? _trimmed(TextEditingController c) {
    final String v = c.text.trim();
    return v.isEmpty ? null : v;
  }

  /// [c] as an exact amount in the loan's currency, or null when empty or
  /// not an amount (no error shown: the validators do that).
  String? _amount(TextEditingController c, {bool allowZero = false}) {
    if (c.text.trim().isEmpty) {
      return null;
    }
    return AmountInput.parseForLocale(
      c.text,
      exponent: exponentFor(_currency),
      locale: numberLocaleOf(context, ref),
      allowZero: allowZero,
    ).value;
  }

  int? _int(TextEditingController c) => int.tryParse(c.text.trim());

  /// The terms as typed, or null while a required one is missing or
  /// invalid. [forPreview] fills the lender label when it is still empty
  /// (the preview needs one; it is never saved).
  LoanInput? _input({bool forPreview = false}) {
    final String? principal = _amount(_principal);
    final String? rate = readRate(_rate.text);
    final int? day = _int(_emiDay);
    final String? start = _startOn;
    final int? tenure = _termBy == _TermBy.tenure ? _int(_tenure) : null;
    final String? emi = _termBy == _TermBy.emi ? _amount(_emi) : null;
    final String label = _label.text.trim();
    if (principal == null ||
        rate == null ||
        day == null ||
        day < 1 ||
        day > 31 ||
        start == null ||
        (tenure == null && emi == null) ||
        (tenure != null && (tenure < 1 || tenure > 600)) ||
        (!forPreview && label.isEmpty)) {
      return null;
    }
    final String? ref = _trimmed(_ref);
    return LoanInput(
      loanType: LoanInputLoanType.fromJson(_type),
      lenderLabel: label.isEmpty ? loanTypeLabel(context.l10n, _type) : label,
      lenderRef: ref,
      accountId: _accountId,
      currency: _accountId == null ? _currency : null,
      principal: principal,
      annualRate: rate,
      startOn: start,
      emiDay: day,
      firstDueOn: _firstDueOn,
      tenureMonths: tenure,
      emi: emi,
      processingFee: _amount(_fee, allowZero: true),
      gst: _type == 'no_cost_emi' ? _amount(_gst, allowZero: true) : null,
      paidThrough: _int(_paidThrough),
      notes: _trimmed(_notes),
    );
  }

  void _changed([Object? _]) {
    setState(() {});
    _schedulePreview();
  }

  void _schedulePreview() {
    _debounce?.cancel();
    _debounce = Timer(
      widget.debounce ?? const Duration(milliseconds: 500),
      _runPreview,
    );
  }

  Future<void> _runPreview() async {
    if (!mounted) {
      return;
    }
    final LoanInput? input = _input(forPreview: true);
    final int seq = ++_previewSeq;
    if (input == null || (input.accountId == null && input.currency == null)) {
      setState(() {
        _preview = null;
        _previewError = null;
        _previewLoading = false;
      });
      return;
    }
    setState(() => _previewLoading = true);
    final LoansApi api = ref.read(loansApiProvider);
    try {
      final LoanPreview preview = await api.preview(input);
      if (mounted && seq == _previewSeq) {
        setState(() {
          _preview = preview;
          _previewError = null;
          _previewLoading = false;
        });
      }
    } on Object catch (error) {
      if (mounted && seq == _previewSeq) {
        setState(() {
          _previewError = error;
          _previewLoading = false;
        });
      }
    }
  }

  Future<void> _pickAccount() async {
    final AccountDto? account = await showLiabilityAccountPicker(
      context,
      selectedId: _accountId,
      currency: _editing ? _currency : null,
    );
    if (account != null && mounted) {
      setState(() {
        _accountId = account.id;
        _accountName = account.name;
        _currency = account.currency;
      });
      _schedulePreview();
    }
  }

  Future<void> _createAccount() async {
    final AccountDto? account = await showCreateLoanAccountSheet(
      context,
      name: _trimmed(_label),
      currency: _currency,
    );
    if (account != null && mounted) {
      setState(() {
        _accountId = account.id;
        _accountName = account.name;
        _currency = account.currency;
      });
      _schedulePreview();
    }
  }

  Future<void> _pickCurrency() async {
    final String? code = await showCurrencyPicker(context, selected: _currency);
    if (code != null && mounted) {
      setState(() => _currency = code);
      _schedulePreview();
    }
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _errors = ServerFormErrors.none;
      _conflictReloaded = false;
    });
    final bool valid = _form.currentState?.validate() ?? false;
    final Map<String, String> missing = <String, String>{
      if (_accountId == null) 'account': l10n.loansAccountRequired,
      if (_startOn == null) 'start': l10n.validationRequired,
    };
    if (missing.isNotEmpty) {
      setState(() => _errors = ServerFormErrors(fields: missing));
    }
    if (!valid || missing.isNotEmpty) {
      return;
    }
    final LoanInput? input = _input();
    if (input == null) {
      return;
    }
    final LoanDetail? original = widget.original;
    final LoansRevision revision = ref.read(loansRevisionProvider.notifier);
    try {
      final LoanDetail saved;
      if (original == null) {
        saved = await ref
            .read(loansApiProvider)
            .create(input, key: _submission.keyFor(input.toJson()));
        _submission.reset();
        revision.bump();
      } else {
        saved = await ref
            .read(loanProvider(original.id).notifier)
            .saveTerms(
              (int version) => LoanUpdate(
                version: version,
                loanType: LoanUpdateLoanType.fromJson(input.loanType.json),
                lenderLabel: input.lenderLabel,
                lenderRef: input.lenderRef,
                accountId: input.accountId,
                principal: input.principal,
                annualRate: input.annualRate,
                startOn: input.startOn,
                emiDay: input.emiDay,
                firstDueOn: input.firstDueOn,
                tenureMonths: input.tenureMonths,
                emi: input.emi,
                processingFee: input.processingFee,
                gst: input.gst,
                paidThrough: input.paidThrough ?? 0,
                notes: input.notes,
              ),
            );
      }
      if (!mounted) {
        return;
      }
      showSnack(
        context,
        original == null ? l10n.loansCreated : l10n.loansSaved,
      );
      if (original == null) {
        context.pushReplacement(AppRoutes.loan(saved.id));
      } else {
        leaveTo(context, AppRoutes.loan(original.id));
      }
    } on Object catch (error) {
      if (!mounted) {
        return;
      }
      if (isVersionConflict(error) && original != null) {
        await ref.read(loanProvider(original.id).notifier).reload();
        if (mounted) {
          setState(() => _conflictReloaded = true);
        }
        return;
      }
      if (error is ApiException &&
          error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      setState(() => _errors = loansFormErrors(l10n, error, fieldMap: _fields));
    }
  }

  String? _validateRate(String? v) {
    final AppLocalizations l10n = context.l10n;
    if ((v ?? '').trim().isEmpty) {
      return l10n.validationRequired;
    }
    return readRate(v!) == null ? l10n.loansRateInvalid : null;
  }

  String? _validateDay(String? v) {
    final int? d = int.tryParse((v ?? '').trim());
    return d == null || d < 1 || d > 31
        ? context.l10n.loansEmiDayInvalid
        : null;
  }

  String? _validateTenure(String? v) {
    if (_termBy != _TermBy.tenure) {
      return null;
    }
    final int? n = int.tryParse((v ?? '').trim());
    return n == null || n < 1 || n > 600
        ? context.l10n.loansTenureInvalid
        : null;
  }

  String? _validatePaidThrough(String? v) {
    final String t = (v ?? '').trim();
    if (t.isEmpty) {
      return null;
    }
    final int? n = int.tryParse(t);
    return n == null || n < 0 || n > 600
        ? context.l10n.loansPaidThroughInvalid
        : null;
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String? general = _errors.general;
    final String? accountName = _accountId == null
        ? null
        : (_accountName ?? ref.watch(accountIndexProvider)[_accountId]?.name);
    final LoanPreview? preview = _preview;
    final int pastDue = preview?.pastDue ?? 0;
    final bool showPaidThrough = pastDue > 0 || (_int(_paidThrough) ?? 0) > 0;
    return Scaffold(
      appBar: AppBar(
        title: Text(_editing ? l10n.loansEditTitle : l10n.loansAddTitle),
      ),
      body: Form(
        key: _form,
        child: ScrollableContent(
          children: <Widget>[
            if (_conflictReloaded) ...<Widget>[
              NoticeBanner(
                tone: NoticeTone.warning,
                message: l10n.versionConflictReloaded,
              ),
              const SizedBox(height: Insets.md),
            ],
            if (general != null) ...<Widget>[
              NoticeBanner(
                tone: NoticeTone.error,
                message: general,
                requestId: _errors.requestId,
              ),
              const SizedBox(height: Insets.md),
            ],
            DropdownButtonFormField<String>(
              initialValue: _type,
              isExpanded: true,
              decoration: InputDecoration(
                labelText: l10n.loansTypeLabel,
                errorText: _errors['type'],
              ),
              items: <DropdownMenuItem<String>>[
                for (final (String value, String label) in loanTypeOptions(
                  l10n,
                ))
                  DropdownMenuItem<String>(value: value, child: Text(label)),
              ],
              onChanged: (String? v) {
                if (v != null) {
                  _type = v;
                  _changed();
                }
              },
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _label,
              maxLength: 80,
              textInputAction: TextInputAction.next,
              decoration: InputDecoration(
                labelText: l10n.loansLenderLabel,
                helperText: l10n.loansLenderHelp,
                errorText: _errors['label'],
                counterText: '',
              ),
              validator: (String? v) =>
                  (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _ref,
              maxLength: 4,
              textInputAction: TextInputAction.next,
              autocorrect: false,
              enableSuggestions: false,
              inputFormatters: <TextInputFormatter>[
                FilteringTextInputFormatter.allow(RegExp('[A-Za-z0-9]')),
              ],
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.loansRefLabel),
                helperText: l10n.loansRefHelp,
                helperMaxLines: 3,
                errorText: _errors['ref'],
                counterText: '',
              ),
              validator: (String? v) => isMaskedRef((v ?? '').trim())
                  ? null
                  : l10n.loansErrMaskedOnly,
            ),
            const SizedBox(height: Insets.md),
            SelectorField(
              label: l10n.loansAccountLabel,
              value: accountName,
              placeholder: l10n.loansAccountPlaceholder,
              icon: Icons.account_balance_outlined,
              helperText: l10n.loansAccountHelp,
              errorText: _errors['account'],
              onTap: _pickAccount,
            ),
            if (!_editing)
              Align(
                alignment: AlignmentDirectional.centerStart,
                child: TextButton.icon(
                  onPressed: _createAccount,
                  icon: const Icon(Icons.add),
                  label: Text(l10n.loansCreateAccount),
                ),
              ),
            if (_accountId == null && !_editing) ...<Widget>[
              const SizedBox(height: Insets.sm),
              SelectorField(
                label: l10n.loansPreviewCurrencyLabel,
                value: _currency,
                icon: Icons.currency_exchange,
                helperText: l10n.loansPreviewCurrencyHelp,
                onTap: _pickCurrency,
              ),
            ],
            const SizedBox(height: Insets.md),
            AmountField(
              controller: _principal,
              label: _type == 'no_cost_emi'
                  ? l10n.loansPriceLabel
                  : l10n.loansPrincipalLabel,
              currency: _currency,
              errorText: _errors['principal'],
              onChanged: _changed,
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _rate,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
              ),
              decoration: InputDecoration(
                labelText: l10n.loansRateLabel,
                helperText: l10n.loansRateHelp,
                suffixText: '%',
                errorText: _errors['rate'],
              ),
              validator: _validateRate,
              onChanged: _changed,
            ),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.loansStartLabel,
              value: _startOn,
              emptyLabel: l10n.selectorNotChosen,
              helperText: l10n.loansStartHelp,
              errorText: _errors['start'],
              firstDate: DateTime(1980),
              lastDate: DateTime(DateTime.now().year + 2),
              onChanged: (String? d) {
                _startOn = d;
                _changed();
              },
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _emiDay,
              keyboardType: TextInputType.number,
              inputFormatters: <TextInputFormatter>[
                FilteringTextInputFormatter.digitsOnly,
              ],
              decoration: InputDecoration(
                labelText: l10n.loansEmiDayLabel,
                helperText: l10n.loansEmiDayHelp,
                helperMaxLines: 3,
                errorText: _errors['emiDay'],
              ),
              validator: _validateDay,
              onChanged: _changed,
            ),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.optionalLabel(l10n.loansFirstDueLabel),
              value: _firstDueOn,
              emptyLabel: l10n.loansFirstDueDefault,
              clearable: true,
              errorText: _errors['firstDue'],
              firstDate: DateTime(1980),
              lastDate: DateTime(DateTime.now().year + 3),
              onChanged: (String? d) {
                _firstDueOn = d;
                _changed();
              },
            ),
            const SizedBox(height: Insets.md),
            Text(l10n.loansTermByLabel, style: theme.textTheme.labelLarge),
            const SizedBox(height: Insets.xs),
            SegmentedButton<_TermBy>(
              segments: <ButtonSegment<_TermBy>>[
                ButtonSegment<_TermBy>(
                  value: _TermBy.tenure,
                  label: Text(l10n.loansTermByTenure),
                ),
                ButtonSegment<_TermBy>(
                  value: _TermBy.emi,
                  label: Text(l10n.loansTermByEmi),
                ),
              ],
              selected: <_TermBy>{_termBy},
              onSelectionChanged: (Set<_TermBy> s) {
                _termBy = s.first;
                _changed();
              },
            ),
            const SizedBox(height: Insets.md),
            if (_termBy == _TermBy.tenure)
              TextFormField(
                controller: _tenure,
                keyboardType: TextInputType.number,
                inputFormatters: <TextInputFormatter>[
                  FilteringTextInputFormatter.digitsOnly,
                ],
                decoration: InputDecoration(
                  labelText: l10n.loansTenureFieldLabel,
                  helperText: l10n.loansTenureHelp,
                  errorText: _errors['tenure'],
                ),
                validator: _validateTenure,
                onChanged: _changed,
              )
            else
              AmountField(
                controller: _emi,
                label: l10n.loansEmiFieldLabel,
                helperText: l10n.loansEmiFieldHelp,
                currency: _currency,
                errorText: _errors['emi'],
                onChanged: _changed,
              ),
            const SizedBox(height: Insets.md),
            AmountField(
              controller: _fee,
              label: l10n.optionalLabel(l10n.loansFeeLabel),
              helperText: l10n.loansFeeHelp,
              currency: _currency,
              isRequired: false,
              allowZero: true,
              errorText: _errors['fee'],
              onChanged: _changed,
            ),
            if (_type == 'no_cost_emi') ...<Widget>[
              const SizedBox(height: Insets.md),
              AmountField(
                controller: _gst,
                label: l10n.optionalLabel(l10n.loansGstLabel),
                helperText: l10n.loansGstHelp,
                currency: _currency,
                isRequired: false,
                allowZero: true,
                errorText: _errors['gst'],
                onChanged: _changed,
              ),
            ],
            if (showPaidThrough) ...<Widget>[
              const SizedBox(height: Insets.md),
              TextFormField(
                controller: _paidThrough,
                keyboardType: TextInputType.number,
                inputFormatters: <TextInputFormatter>[
                  FilteringTextInputFormatter.digitsOnly,
                ],
                decoration: InputDecoration(
                  labelText: l10n.loansPaidThroughLabel,
                  helperText: pastDue > 0
                      ? l10n.loansPaidThroughHelp(pastDue)
                      : l10n.loansPaidThroughHelpPlain,
                  helperMaxLines: 4,
                  errorText: _errors['paidThrough'],
                ),
                validator: _validatePaidThrough,
                onChanged: _changed,
              ),
              if (pastDue > 0 && _int(_paidThrough) != pastDue)
                Align(
                  alignment: AlignmentDirectional.centerStart,
                  child: TextButton(
                    onPressed: () {
                      _paidThrough.text = '$pastDue';
                      _changed();
                    },
                    child: Text(l10n.loansPaidThroughAll(pastDue)),
                  ),
                ),
            ],
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _notes,
              minLines: 1,
              maxLines: 4,
              maxLength: 1000,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.loansNotesLabel),
                helperText: l10n.loansNotesHelp,
                helperMaxLines: 3,
                errorText: _errors['notes'],
                counterText: '',
              ),
            ),
            const SizedBox(height: Insets.lg),
            _PreviewSection(
              preview: preview,
              loading: _previewLoading,
              error: _previewError,
              editing: _editing,
              onRetry: _runPreview,
            ),
            const SizedBox(height: Insets.md),
            Text(
              l10n.loansNeverChangesBalance,
              style: theme.textTheme.bodySmall,
            ),
            const SizedBox(height: Insets.lg),
            SubmitButton(
              label: _editing ? l10n.actionSave : l10n.loansSave,
              onPressed: _submit,
            ),
            const SizedBox(height: Insets.lg),
          ],
        ),
      ),
    );
  }
}

class _PreviewSection extends StatelessWidget {
  const _PreviewSection({
    required this.preview,
    required this.loading,
    required this.error,
    required this.editing,
    required this.onRetry,
  });

  final LoanPreview? preview;
  final bool loading;
  final Object? error;
  final bool editing;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final LoanPreview? p = preview;
    final Object? e = error;
    return Card(
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: Insets.sm),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: <Widget>[
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: Insets.md),
              child: Semantics(
                header: true,
                child: Text(
                  l10n.loansPreviewTitle,
                  style: theme.textTheme.titleMedium,
                ),
              ),
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(
                Insets.md,
                Insets.xs,
                Insets.md,
                Insets.sm,
              ),
              child: Text(
                editing ? l10n.loansPreviewEditNote : l10n.loansPreviewNote,
                style: theme.textTheme.bodySmall,
              ),
            ),
            if (loading)
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Semantics(
                  label: l10n.loansPreviewLoading,
                  child: const LinearProgressIndicator(),
                ),
              ),
            if (e != null && !loading)
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: NoticeBanner(
                  tone: NoticeTone.error,
                  message: loansError(l10n, e),
                  action: TextButton(
                    onPressed: onRetry,
                    child: Text(l10n.actionRetry),
                  ),
                ),
              )
            else if (p == null && !loading)
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: Insets.md),
                child: Text(l10n.loansPreviewEmpty),
              ),
            if (p != null && e == null) LoanPreviewView(preview: p),
          ],
        ),
      ),
    );
  }
}

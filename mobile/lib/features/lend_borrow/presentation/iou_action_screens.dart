import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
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
import 'package:montra_mobile/features/lend_borrow/application/lend_borrow_providers.dart';
import 'package:montra_mobile/features/lend_borrow/data/lend_borrow_api.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_display.dart';

/// Loads IOU [iouId] and builds [form] for it, with loading, error and
/// not-allowed states.
class _IouLoader extends ConsumerWidget {
  const _IouLoader({
    required this.iouId,
    required this.title,
    required this.allowed,
    required this.form,
  });

  final String iouId;
  final String title;
  final bool Function(IouDetailDto iou) allowed;
  final Widget Function(IouDetailDto iou) form;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<IouDetailDto> iou = ref.watch(iouDetailProvider(iouId));
    final IouDetailDto? x = iou.value;
    if (x != null) {
      if (!allowed(x)) {
        return Scaffold(
          appBar: AppBar(title: Text(title)),
          body: MessageStateView(
            icon: Icons.lock_outline,
            title: l10n.lbActionNotAllowedTitle,
            body: l10n.lbActionNotAllowedBody,
          ),
        );
      }
      return form(x);
    }
    return Scaffold(
      appBar: AppBar(title: Text(title)),
      body: iou.hasError && !iou.isLoading
          ? ErrorStateView(
              error: iou.error!,
              onRetry: () => ref.invalidate(iouDetailProvider(iouId)),
            )
          : const LoadingStateView(),
    );
  }
}

/// What remains on [iou], above a form.
class _RemainingBanner extends StatelessWidget {
  const _RemainingBanner({required this.iou});

  final IouDetailDto iou;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(Insets.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(
              '${roleLabel(l10n, lender: iou.myRole == IouDetailDtoMyRole.lender)}'
              ' · ${personName(l10n, iou.person)}',
            ),
            MoneyText(
              iou.remaining,
              label: l10n.lbRemaining,
              style: Theme.of(context).textTheme.titleLarge,
            ),
          ],
        ),
      ),
    );
  }
}

/// Records a repayment (with an `Idempotency-Key`). When the borrower
/// records it, it waits for the lender's confirmation; the lender's own
/// record counts at once. Paid in another currency, the amount actually
/// paid is kept and the rate between the two is shown. An optional
/// account records it as a lending transfer (never income or spending).
class RepaymentFormScreen extends StatelessWidget {
  /// Creates the form for IOU [iouId].
  const RepaymentFormScreen({required this.iouId, super.key});

  /// The IOU.
  final String iouId;

  @override
  Widget build(BuildContext context) => _IouLoader(
    iouId: iouId,
    title: context.l10n.lbRecordRepayment,
    allowed: (IouDetailDto x) => x.actions.recordRepayment,
    form: (IouDetailDto x) => _RepaymentForm(iou: x),
  );
}

class _RepaymentForm extends ConsumerStatefulWidget {
  const _RepaymentForm({required this.iou});

  final IouDetailDto iou;

  @override
  ConsumerState<_RepaymentForm> createState() => _RepaymentFormState();
}

class _RepaymentFormState extends ConsumerState<_RepaymentForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _original = TextEditingController();
  final TextEditingController _method = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  String? _paidOn;
  bool _otherCurrency = false;
  String? _originalCurrency;
  String? _accountId;
  ServerFormErrors _errors = ServerFormErrors.none;

  static const Map<String, String> _fields = <String, String>{
    'amount': 'amount',
    'paid_on': 'paidOn',
    'method_label': 'method',
    'original_amount': 'original',
    'original_currency': 'originalCurrency',
    'account_id': 'account',
  };

  @override
  void dispose() {
    _amount.dispose();
    _original.dispose();
    _method.dispose();
    super.dispose();
  }

  Future<void> _pickCurrency() async {
    final String? code = await showCurrencyPicker(
      context,
      selected: _originalCurrency,
    );
    if (code != null && mounted) {
      setState(() => _originalCurrency = code);
    }
  }

  Future<void> _pickAccount() async {
    final AccountDto? account = await showAccountPicker(
      context,
      selectedId: _accountId,
      currency: widget.iou.currency,
    );
    if (account != null && mounted) {
      setState(() => _accountId = account.id);
    }
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _errors = ServerFormErrors.none);
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final IouDetailDto x = widget.iou;
    final String? amount = readAmount(
      context,
      ref,
      _amount.text,
      currency: x.currency,
    ).value;
    if (amount == null) {
      return;
    }
    String? original;
    String? originalCurrency;
    if (_otherCurrency) {
      originalCurrency = _originalCurrency;
      if (originalCurrency == null) {
        setState(
          () => _errors = ServerFormErrors(
            fields: <String, String>{
              'originalCurrency': l10n.validationCurrencyRequired,
            },
          ),
        );
        return;
      }
      original = readAmount(
        context,
        ref,
        _original.text,
        currency: originalCurrency,
      ).value;
      if (original == null) {
        return;
      }
    }
    final String method = _method.text.trim();
    final IouRepaymentInput input = IouRepaymentInput(
      amount: amount,
      paidOn: _paidOn,
      methodLabel: method.isEmpty ? null : method,
      originalAmount: original,
      originalCurrency: originalCurrency,
      accountId: _accountId,
    );
    final LendBorrowApi api = ref.read(lendBorrowApiProvider);
    try {
      await ref
          .read(iouDetailProvider(x.id).notifier)
          .apply(
            () => api.recordRepayment(
              x.id,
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
        x.myRole == IouDetailDtoMyRole.lender
            ? l10n.lbRepaymentRecordedDone
            : l10n.lbRepaymentReportedDone,
      );
      context.pop();
    } on ApiException catch (error) {
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (mounted) {
        setState(
          () => _errors = lendBorrowFormErrors(l10n, error, fieldMap: _fields),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final IouDetailDto x = widget.iou;
    final bool lender = x.myRole == IouDetailDtoMyRole.lender;
    final String? general = _errors.general;
    final String? accountId = _accountId;
    final String? accountName = accountId == null
        ? null
        : ref.watch(accountIndexProvider)[accountId]?.name;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.lbRecordRepayment)),
      body: Form(
        key: _form,
        child: ScrollableContent(
          children: <Widget>[
            _RemainingBanner(iou: x),
            const SizedBox(height: Insets.md),
            Text(lender ? l10n.lbRepayHelpLender : l10n.lbRepayHelpBorrower),
            const SizedBox(height: Insets.md),
            if (general != null) ...<Widget>[
              NoticeBanner(
                tone: NoticeTone.error,
                message: general,
                requestId: _errors.requestId,
              ),
              const SizedBox(height: Insets.md),
            ],
            AmountField(
              controller: _amount,
              label: l10n.lbRepayAmountLabel(x.currency),
              currency: x.currency,
              helperText: l10n.lbRepayAmountHelp,
              errorText: _errors['amount'],
            ),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.lbPaidOnLabel,
              value: _paidOn,
              emptyLabel: l10n.dateToday,
              errorText: _errors['paidOn'],
              onChanged: (String? d) => setState(() => _paidOn = d),
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _method,
              maxLength: 60,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.lbMethodLabel),
                helperText: l10n.lbMethodHelp,
                errorText: _errors['method'],
                counterText: '',
              ),
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.lbOtherCurrencyLabel),
              subtitle: Text(l10n.lbOtherCurrencyHelp),
              value: _otherCurrency,
              onChanged: (bool v) => setState(() => _otherCurrency = v),
            ),
            if (_otherCurrency) ...<Widget>[
              SelectorField(
                label: l10n.lbOriginalCurrencyLabel,
                value: _originalCurrency,
                icon: Icons.currency_exchange,
                errorText: _errors['originalCurrency'],
                onTap: _pickCurrency,
              ),
              const SizedBox(height: Insets.md),
              AmountField(
                controller: _original,
                label: l10n.lbOriginalAmountLabel,
                currency: _originalCurrency,
                errorText: _errors['original'],
              ),
              const SizedBox(height: Insets.md),
            ],
            SelectorField(
              label: l10n.optionalLabel(l10n.lbAccountLabel),
              value: accountName,
              placeholder: l10n.lbAccountNone,
              icon: Icons.account_balance_wallet_outlined,
              helperText: lender
                  ? l10n.lbRepayAccountHelpLender
                  : l10n.lbRepayAccountHelpBorrower,
              errorText: _errors['account'],
              onTap: _pickAccount,
              onClear: accountId == null
                  ? null
                  : () => setState(() => _accountId = null),
            ),
            const SizedBox(height: Insets.md),
            Text(
              l10n.lbInterestFirst,
              style: Theme.of(context).textTheme.bodySmall,
            ),
            const SizedBox(height: Insets.lg),
            SubmitButton(label: l10n.lbRecordRepayment, onPressed: _submit),
          ],
        ),
      ),
    );
  }
}

/// Proposes a change to a shared IOU (or, while it waits for the user's
/// confirmation, suggests one): the amount, promise date, interest and
/// shared terms change only when the other person accepts. Only what
/// changed is sent, with the IOU's `version`.
class ProposalFormScreen extends StatelessWidget {
  /// Creates the form for IOU [iouId].
  const ProposalFormScreen({required this.iouId, super.key});

  /// The IOU.
  final String iouId;

  @override
  Widget build(BuildContext context) => _IouLoader(
    iouId: iouId,
    title: context.l10n.lbProposeChange,
    allowed: (IouDetailDto x) => x.actions.proposeChange,
    form: (IouDetailDto x) => _ProposalForm(iou: x),
  );
}

class _ProposalForm extends ConsumerStatefulWidget {
  const _ProposalForm({required this.iou});

  final IouDetailDto iou;

  @override
  ConsumerState<_ProposalForm> createState() => _ProposalFormState();
}

class _ProposalFormState extends ConsumerState<_ProposalForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final TextEditingController _amount = TextEditingController(
    text: widget.iou.principal.amount,
  );
  late final TextEditingController _rate = TextEditingController(
    text: widget.iou.interestRateBp == null
        ? ''
        : ratePercent(widget.iou.interestRateBp!),
  );
  late final TextEditingController _terms = TextEditingController(
    text: widget.iou.sharedTerms ?? '',
  );
  final TextEditingController _message = TextEditingController();
  late String? _promiseDate = widget.iou.promiseDate;
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _stale = false;

  static const Map<String, String> _fields = <String, String>{
    'amount': 'amount',
    'promise_date': 'promiseDate',
    'interest_rate_bp': 'rate',
    'shared_terms': 'terms',
    'message': 'message',
  };

  @override
  void dispose() {
    _amount.dispose();
    _rate.dispose();
    _terms.dispose();
    _message.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _errors = ServerFormErrors.none;
      _stale = false;
    });
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final IouDetailDto x = widget.iou;
    final String? amount = readAmount(
      context,
      ref,
      _amount.text,
      currency: x.currency,
    ).value;
    if (amount == null) {
      return;
    }
    final String rateText = _rate.text.trim();
    final int? rate = rateText.isEmpty ? null : percentToBp(rateText);
    final String terms = _terms.text.trim();
    final bool amountChanged = amount != x.principal.amount;
    final bool promiseCleared = _promiseDate == null && x.promiseDate != null;
    final bool promiseChanged =
        _promiseDate != null && _promiseDate != x.promiseDate;
    final bool interestCleared = rate == null && x.interestRateBp != null;
    final bool rateChanged = rate != null && rate != x.interestRateBp;
    final bool termsChanged = terms != (x.sharedTerms ?? '');
    if (!(amountChanged ||
        promiseCleared ||
        promiseChanged ||
        interestCleared ||
        rateChanged ||
        termsChanged)) {
      showSnack(context, l10n.lbNothingChanged);
      return;
    }
    final String message = _message.text.trim();
    final IouProposalInput input = IouProposalInput(
      version: x.version,
      amount: amountChanged ? amount : null,
      promiseDate: promiseChanged ? _promiseDate : null,
      clearPromiseDate: promiseCleared ? true : null,
      interestRateBp: rateChanged ? rate : null,
      clearInterest: interestCleared ? true : null,
      sharedTerms: termsChanged ? terms : null,
      message: message.isEmpty ? null : message,
    );
    final LendBorrowApi api = ref.read(lendBorrowApiProvider);
    try {
      await ref
          .read(iouDetailProvider(x.id).notifier)
          .apply(() => api.propose(x.id, input));
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.lbProposalSentDone);
      context.pop();
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref.invalidate(iouDetailProvider(x.id));
        setState(() => _stale = true);
        return;
      }
      setState(
        () => _errors = lendBorrowFormErrors(l10n, error, fieldMap: _fields),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final IouDetailDto x = widget.iou;
    final bool suggest = x.actions.confirm;
    final String? general = _errors.general;
    return Scaffold(
      appBar: AppBar(
        title: Text(suggest ? l10n.lbSuggestChange : l10n.lbProposeChange),
      ),
      body: Form(
        key: _form,
        child: ScrollableContent(
          children: <Widget>[
            Text(l10n.lbProposeHelp(personName(l10n, x.person))),
            const SizedBox(height: Insets.md),
            if (_stale) ...<Widget>[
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
            AmountField(
              controller: _amount,
              label: l10n.lbPrincipalLabel,
              currency: x.currency,
              errorText: _errors['amount'],
            ),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.optionalLabel(l10n.lbPromiseDateLabel),
              value: _promiseDate,
              emptyLabel: l10n.notSetLabel,
              clearable: true,
              errorText: _errors['promiseDate'],
              lastDate: DateTime(DateTime.now().year + 10),
              onChanged: (String? d) => setState(() => _promiseDate = d),
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _rate,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
              ),
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.lbRateLabel),
                helperText: l10n.lbRateHelp,
                helperMaxLines: 4,
                suffixText: '%',
                errorText: _errors['rate'],
              ),
              validator: (String? v) {
                final String t = (v ?? '').trim();
                if (t.isEmpty) {
                  return null;
                }
                final int? bp = percentToBp(t);
                return bp == null || bp <= 0 || bp > 10000
                    ? l10n.lbRateInvalid
                    : null;
              },
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _terms,
              minLines: 1,
              maxLines: 4,
              maxLength: 500,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.lbSharedTermsLabel),
                helperText: l10n.lbSharedTermsHelp,
                errorText: _errors['terms'],
                counterText: '',
              ),
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _message,
              minLines: 1,
              maxLines: 4,
              maxLength: 500,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.lbProposalMessageLabel),
                helperText: l10n.lbProposalMessageHelp,
                errorText: _errors['message'],
                counterText: '',
              ),
            ),
            const SizedBox(height: Insets.lg),
            SubmitButton(
              label: suggest ? l10n.lbSuggestChange : l10n.lbProposeChange,
              onPressed: _submit,
            ),
          ],
        ),
      ),
    );
  }
}

/// The lender forgives everything that remains, or a part of it. The
/// forgiven part is recorded as a gift given and shown in the history; the
/// borrower is told the loan was updated.
class ForgiveScreen extends StatelessWidget {
  /// Creates the screen for IOU [iouId].
  const ForgiveScreen({required this.iouId, super.key});

  /// The IOU.
  final String iouId;

  @override
  Widget build(BuildContext context) => _IouLoader(
    iouId: iouId,
    title: context.l10n.lbForgive,
    allowed: (IouDetailDto x) => x.actions.forgive,
    form: (IouDetailDto x) => _ForgiveForm(iou: x),
  );
}

class _ForgiveForm extends ConsumerStatefulWidget {
  const _ForgiveForm({required this.iou});

  final IouDetailDto iou;

  @override
  ConsumerState<_ForgiveForm> createState() => _ForgiveFormState();
}

class _ForgiveFormState extends ConsumerState<_ForgiveForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _amount = TextEditingController();
  bool _whole = true;
  bool _recordAsGift = true;
  ServerFormErrors _errors = ServerFormErrors.none;

  @override
  void dispose() {
    _amount.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _errors = ServerFormErrors.none);
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final IouDetailDto x = widget.iou;
    String? amount;
    if (!_whole) {
      amount = readAmount(
        context,
        ref,
        _amount.text,
        currency: x.currency,
      ).value;
      if (amount == null) {
        return;
      }
    }
    final String shown = amount == null
        ? formatMoney(context, ref, x.remaining)
        : formatMoney(
            context,
            ref,
            Money(amount: amount, amountMinor: 0, currency: x.currency),
          );
    final bool ok = await showConfirmDialog(
      context,
      title: l10n.lbForgiveConfirmTitle,
      body: l10n.lbForgiveConfirmBody(shown, personName(l10n, x.person)),
      confirmLabel: l10n.lbForgive,
    );
    if (!ok || !mounted) {
      return;
    }
    try {
      await ref
          .read(iouDetailProvider(x.id).notifier)
          .forgive(amount: amount, recordAsGift: _recordAsGift);
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.lbForgivenDone);
      context.pop();
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict) {
        ref.invalidate(iouDetailProvider(x.id));
      }
      setState(
        () => _errors = lendBorrowFormErrors(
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
    final IouDetailDto x = widget.iou;
    final String? general = _errors.general;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.lbForgive)),
      body: Form(
        key: _form,
        child: ScrollableContent(
          children: <Widget>[
            _RemainingBanner(iou: x),
            const SizedBox(height: Insets.md),
            Text(l10n.lbForgiveHelp),
            const SizedBox(height: Insets.md),
            if (general != null) ...<Widget>[
              NoticeBanner(
                tone: NoticeTone.error,
                message: general,
                requestId: _errors.requestId,
              ),
              const SizedBox(height: Insets.md),
            ],
            RadioGroup<bool>(
              groupValue: _whole,
              onChanged: (bool? v) => setState(() => _whole = v ?? true),
              child: Column(
                children: <Widget>[
                  RadioListTile<bool>(
                    contentPadding: EdgeInsets.zero,
                    value: true,
                    title: Text(l10n.lbForgiveAll),
                  ),
                  RadioListTile<bool>(
                    contentPadding: EdgeInsets.zero,
                    value: false,
                    title: Text(l10n.lbForgivePart),
                  ),
                ],
              ),
            ),
            if (!_whole) ...<Widget>[
              const SizedBox(height: Insets.sm),
              AmountField(
                controller: _amount,
                label: l10n.lbForgiveAmountLabel,
                currency: x.currency,
                errorText: _errors['amount'],
              ),
            ],
            const SizedBox(height: Insets.sm),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l10n.lbForgiveRecordGift),
              subtitle: Text(l10n.lbForgiveRecordGiftHelp),
              value: _recordAsGift,
              onChanged: (bool v) => setState(() => _recordAsGift = v),
            ),
            const SizedBox(height: Insets.lg),
            SubmitButton(label: l10n.lbForgive, onPressed: _submit),
          ],
        ),
      ),
    );
  }
}

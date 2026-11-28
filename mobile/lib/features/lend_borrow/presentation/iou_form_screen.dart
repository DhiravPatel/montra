import 'package:flutter/material.dart';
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
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/accounts/presentation/account_picker.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';
import 'package:montra_mobile/features/lend_borrow/application/lend_borrow_providers.dart';
import 'package:montra_mobile/features/lend_borrow/data/lend_borrow_api.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_display.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/lend_borrow_widgets.dart';
import 'package:montra_mobile/features/people/application/people_providers.dart';
import 'package:montra_mobile/features/people/presentation/people_pickers.dart';

/// Records money lent or borrowed (with an `Idempotency-Key`, so a retry
/// never records it twice), or edits one when [iouId] is given (a private
/// record, or a shared one before it is confirmed; only what changed is
/// sent, with the loaded `version`, and a concurrent change reloads the
/// form).
///
/// With a friend on Montra the record is shared and waits for their
/// confirmation (or stays a draft); with a typed name, or "keep private",
/// only the user sees it. An optional account records a lending transfer:
/// the balance changes, but it is never income or spending.
class IouFormScreen extends ConsumerWidget {
  /// Creates the form.
  const IouFormScreen({
    this.iouId,
    this.direction,
    this.userId,
    this.name,
    super.key,
  });

  /// IOU to edit, or null to record one.
  final String? iouId;

  /// `lent` or `borrowed` (create only).
  final String? direction;

  /// A friend to fill in (create only).
  final String? userId;

  /// A typed name to fill in (create only).
  final String? name;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final String? id = iouId;
    if (id == null) {
      return _IouForm(direction: direction, userId: userId, name: name);
    }
    final AppLocalizations l10n = context.l10n;
    return ref
        .watch(iouDetailProvider(id))
        .when(
          skipLoadingOnReload: true,
          data: (IouDetailDto iou) => iou.actions.edit
              ? _IouForm(original: iou)
              : Scaffold(
                  appBar: AppBar(title: Text(l10n.lbEditTitle)),
                  body: MessageStateView(
                    icon: Icons.lock_outline,
                    title: l10n.lbEditNotAllowedTitle,
                    body: l10n.lbEditNotAllowedBody,
                  ),
                ),
          loading: () => Scaffold(
            appBar: AppBar(title: Text(l10n.lbEditTitle)),
            body: const LoadingStateView(),
          ),
          error: (Object error, StackTrace _) => Scaffold(
            appBar: AppBar(title: Text(l10n.lbEditTitle)),
            body: ErrorStateView(
              error: error,
              onRetry: () => ref.invalidate(iouDetailProvider(id)),
            ),
          ),
        );
  }
}

class _IouForm extends ConsumerStatefulWidget {
  const _IouForm({this.original, this.direction, this.userId, this.name});

  final IouDetailDto? original;
  final String? direction;
  final String? userId;
  final String? name;

  @override
  ConsumerState<_IouForm> createState() => _IouFormState();
}

class _IouFormState extends ConsumerState<_IouForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _name = TextEditingController();
  final TextEditingController _rate = TextEditingController();
  final TextEditingController _terms = TextEditingController();
  final TextEditingController _note = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();

  bool _lent = true;
  bool _friend = true;
  PersonChoice? _person;
  bool _keepPrivate = false;
  bool _sendNow = true;
  String? _currency;
  String? _givenOn;
  String? _promiseDate;
  String? _accountId;
  ServerFormErrors _errors = ServerFormErrors.none;
  bool _conflictReloaded = false;

  static const Map<String, String> _fields = <String, String>{
    'amount': 'amount',
    'currency': 'currency',
    'counterpart_user_id': 'person',
    'counterpart_name': 'name',
    'given_on': 'givenOn',
    'promise_date': 'promiseDate',
    'interest_rate_bp': 'rate',
    'shared_terms': 'terms',
    'note': 'note',
    'account_id': 'account',
  };

  bool get _editing => widget.original != null;

  bool get _shared => _editing
      ? widget.original!.visibility == IouDetailDtoVisibility.shared
      : _friend && !_keepPrivate;

  @override
  void initState() {
    super.initState();
    final IouDetailDto? original = widget.original;
    if (original != null) {
      _load(original);
      return;
    }
    _lent = widget.direction != 'borrowed';
    final AuthState auth = ref.read(authControllerProvider);
    _currency = auth is SignedIn ? auth.user.baseCurrency : null;
    final String? typed = widget.name;
    if (typed != null && typed.isNotEmpty) {
      _friend = false;
      _name.text = typed;
    }
    final String? userId = widget.userId;
    if (userId != null && userId.isNotEmpty) {
      _friend = true;
      _person = PersonChoice(userId: userId, displayName: '');
    }
  }

  @override
  void didUpdateWidget(covariant _IouForm oldWidget) {
    super.didUpdateWidget(oldWidget);
    final IouDetailDto? next = widget.original;
    if (next != null && next.version != oldWidget.original?.version) {
      // A newer version arrived (after a conflict): show what is stored now.
      _load(next);
    }
  }

  void _load(IouDetailDto x) {
    _lent = x.myRole == IouDetailDtoMyRole.lender;
    _friend = x.person.onMontra;
    _name.text = x.person.onMontra ? '' : (x.person.name ?? '');
    _currency = x.currency;
    _amount.text = x.principal.amount;
    _givenOn = x.givenOn;
    _promiseDate = x.promiseDate;
    final int? bp = x.interestRateBp;
    _rate.text = bp == null ? '' : ratePercent(bp);
    _terms.text = x.sharedTerms ?? '';
  }

  @override
  void dispose() {
    _amount.dispose();
    _name.dispose();
    _rate.dispose();
    _terms.dispose();
    _note.dispose();
    super.dispose();
  }

  String? _trimmed(TextEditingController c) {
    final String v = c.text.trim();
    return v.isEmpty ? null : v;
  }

  Future<void> _pickPerson() async {
    final PersonChoice? picked = await showPersonPicker(context);
    if (picked != null && mounted) {
      setState(() => _person = picked);
    }
  }

  Future<void> _pickCurrency() async {
    final String? code = await showCurrencyPicker(context, selected: _currency);
    if (code != null && mounted) {
      setState(() => _currency = code);
    }
  }

  Future<void> _pickAccount() async {
    final AccountDto? account = await showAccountPicker(
      context,
      selectedId: _accountId,
      currency: _currency,
    );
    if (account != null && mounted) {
      setState(() => _accountId = account.id);
    }
  }

  String? _validateRate(String? v) {
    final String text = (v ?? '').trim();
    if (text.isEmpty) {
      return null;
    }
    final int? bp = percentToBp(text);
    return bp == null || bp <= 0 || bp > 10000
        ? context.l10n.lbRateInvalid
        : null;
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() {
      _errors = ServerFormErrors.none;
      _conflictReloaded = false;
    });
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final String? currency = _currency;
    final PersonChoice? person = _person;
    final Map<String, String> missing = <String, String>{
      if (currency == null) 'currency': l10n.validationCurrencyRequired,
      if (!_editing && _friend && person == null)
        'person': l10n.lbPersonRequired,
    };
    if (missing.isNotEmpty) {
      setState(() => _errors = ServerFormErrors(fields: missing));
      return;
    }
    final String? amount = readAmount(
      context,
      ref,
      _amount.text,
      currency: currency,
    ).value;
    if (amount == null) {
      return;
    }
    final int? rate = _rate.text.trim().isEmpty
        ? null
        : percentToBp(_rate.text);
    final IouDetailDto? original = widget.original;
    final LendBorrowApi api = ref.read(lendBorrowApiProvider);
    final LendBorrowRevision revision = ref.read(
      lendBorrowRevisionProvider.notifier,
    );
    final FinanceRevision finance = ref.read(financeRevisionProvider.notifier);
    try {
      final IouDetailDto saved;
      if (original == null) {
        final IouInput input = IouInput(
          direction: _lent
              ? IouInputDirection.lent
              : IouInputDirection.borrowed,
          counterpartUserId: _friend ? person!.userId : null,
          counterpartName: _friend ? null : _name.text.trim(),
          keepPrivate: _friend && _keepPrivate ? true : null,
          send: _friend && !_keepPrivate && !_sendNow ? false : null,
          amount: amount,
          currency: currency!,
          givenOn: _givenOn,
          promiseDate: _promiseDate,
          interestRateBp: rate,
          sharedTerms: _shared ? _trimmed(_terms) : null,
          note: _trimmed(_note),
          accountId: _accountId,
        );
        saved = await api.createIou(
          input,
          key: _submission.keyFor(input.toJson()),
        );
      } else {
        final IouPatch? patch = _patchOf(original, amount, rate);
        if (patch == null) {
          showSnack(context, l10n.lbNothingChanged);
          context.pop();
          return;
        }
        saved = await api.updateIou(original.id, patch);
      }
      _submission.reset();
      revision.bump();
      finance.bump();
      if (!mounted) {
        return;
      }
      showSnack(context, original == null ? l10n.lbIouCreated : l10n.lbSaved);
      if (original == null) {
        context.pushReplacement(AppRoutes.lendBorrowIou(saved.id));
      } else {
        context.pop();
      }
    } on ApiException catch (error) {
      if (!mounted) {
        return;
      }
      if (error.code == ErrorObjectCode.versionConflict && original != null) {
        ref.invalidate(iouDetailProvider(original.id));
        setState(() => _conflictReloaded = true);
        return;
      }
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      setState(
        () => _errors = lendBorrowFormErrors(l10n, error, fieldMap: _fields),
      );
    }
  }

  /// Only the fields that changed, or null when nothing did.
  IouPatch? _patchOf(IouDetailDto o, String amount, int? rate) {
    final bool amountChanged = amount != o.principal.amount;
    final bool givenChanged = _givenOn != null && _givenOn != o.givenOn;
    final bool promiseCleared = _promiseDate == null && o.promiseDate != null;
    final bool promiseChanged =
        _promiseDate != null && _promiseDate != o.promiseDate;
    final bool interestCleared = rate == null && o.interestRateBp != null;
    final bool rateChanged = rate != null && rate != o.interestRateBp;
    final String terms = _terms.text.trim();
    final bool termsChanged = _shared && terms != (o.sharedTerms ?? '');
    final String typed = _name.text.trim();
    final bool nameChanged =
        !o.person.onMontra && typed.isNotEmpty && typed != o.person.name;
    if (!(amountChanged ||
        givenChanged ||
        promiseCleared ||
        promiseChanged ||
        interestCleared ||
        rateChanged ||
        termsChanged ||
        nameChanged)) {
      return null;
    }
    return IouPatch(
      version: o.version,
      amount: amountChanged ? amount : null,
      givenOn: givenChanged ? _givenOn : null,
      promiseDate: promiseChanged ? _promiseDate : null,
      clearPromiseDate: promiseCleared ? true : null,
      interestRateBp: rateChanged ? rate : null,
      clearInterest: interestCleared ? true : null,
      sharedTerms: termsChanged ? terms : null,
      counterpartName: nameChanged ? typed : null,
    );
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final String? general = _errors.general;
    final String? accountId = _accountId;
    final String? accountName = accountId == null
        ? null
        : ref.watch(accountIndexProvider)[accountId]?.name;
    final PersonChoice? person = _person;
    String? personLabel;
    if (person != null) {
      personLabel = person.displayName;
      if (personLabel.isEmpty) {
        final List<PublicProfile> friends =
            ref.watch(friendsProvider).value ?? const <PublicProfile>[];
        personLabel = friends
            .where((PublicProfile p) => p.userId == person.userId)
            .map((PublicProfile p) => p.displayName)
            .firstOrNull;
      }
    }
    final IouDetailDto? original = widget.original;
    return Scaffold(
      appBar: AppBar(
        title: Text(
          _editing
              ? l10n.lbEditTitle
              : _lent
              ? l10n.lbNewLentMoney
              : l10n.lbNewBorrowedMoney,
        ),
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
            if (!_editing) ...<Widget>[
              TwoWayChoice(
                label: l10n.lbDirectionLabel,
                first: l10n.lbDirectionLent,
                second: l10n.lbDirectionBorrowed,
                firstSelected: _lent,
                onChanged: (bool v) => setState(() => _lent = v),
              ),
              const SizedBox(height: Insets.md),
              TwoWayChoice(
                label: l10n.lbWhoLabel,
                first: l10n.lbWhoFriend,
                second: l10n.lbWhoSomeoneElse,
                firstSelected: _friend,
                onChanged: (bool v) => setState(() => _friend = v),
              ),
              const SizedBox(height: Insets.md),
            ] else
              Padding(
                padding: const EdgeInsets.only(bottom: Insets.md),
                child: Text(
                  '${roleLabel(l10n, lender: _lent)} · '
                  '${personName(l10n, original!.person)}',
                  style: theme.textTheme.titleMedium,
                ),
              ),
            if (_friend && !_editing) ...<Widget>[
              SelectorField(
                label: l10n.lbFriendLabel,
                value: personLabel,
                placeholder: l10n.lbFriendPlaceholder,
                icon: Icons.person_outline,
                errorText: _errors['person'],
                onTap: _pickPerson,
              ),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(l10n.lbKeepPrivateLabel),
                subtitle: Text(l10n.lbKeepPrivateHelp),
                value: _keepPrivate,
                onChanged: (bool v) => setState(() => _keepPrivate = v),
              ),
              if (!_keepPrivate)
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(l10n.lbSendNowLabel),
                  subtitle: Text(
                    _sendNow ? l10n.lbSendNowHelp : l10n.lbDraftHelp,
                  ),
                  value: _sendNow,
                  onChanged: (bool v) => setState(() => _sendNow = v),
                ),
            ] else if (!_friend) ...<Widget>[
              TextFormField(
                controller: _name,
                maxLength: 80,
                textInputAction: TextInputAction.next,
                decoration: InputDecoration(
                  labelText: l10n.lbNameLabel,
                  helperText: l10n.lbNameHelp,
                  errorText: _errors['name'],
                  counterText: '',
                ),
                validator: (String? v) =>
                    (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
              ),
            ],
            const SizedBox(height: Insets.md),
            SelectorField(
              label: l10n.currencyFieldLabel,
              value: _currency,
              icon: Icons.currency_exchange,
              helperText: _editing ? l10n.lbCurrencyFixed : null,
              errorText: _errors['currency'],
              enabled: !_editing,
              onTap: _editing ? null : _pickCurrency,
            ),
            const SizedBox(height: Insets.md),
            AmountField(
              controller: _amount,
              label: l10n.amountLabel,
              currency: _currency,
              errorText: _errors['amount'],
            ),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.lbGivenOnLabel,
              value: _givenOn,
              emptyLabel: l10n.dateToday,
              errorText: _errors['givenOn'],
              onChanged: (String? d) => setState(() => _givenOn = d),
            ),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.optionalLabel(l10n.lbPromiseDateLabel),
              value: _promiseDate,
              emptyLabel: l10n.notSetLabel,
              clearable: true,
              helperText: l10n.lbPromiseDateHelp,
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
              validator: _validateRate,
            ),
            if (_shared) ...<Widget>[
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
            ],
            if (!_editing) ...<Widget>[
              const SizedBox(height: Insets.md),
              TextFormField(
                controller: _note,
                minLines: 1,
                maxLines: 4,
                maxLength: 1000,
                decoration: InputDecoration(
                  labelText: l10n.optionalLabel(l10n.lbPrivateNoteLabel),
                  helperText: l10n.lbPrivateNoteHelp,
                  errorText: _errors['note'],
                  counterText: '',
                ),
              ),
              const SizedBox(height: Insets.md),
              SelectorField(
                label: l10n.optionalLabel(l10n.lbAccountLabel),
                value: accountName,
                placeholder: l10n.lbAccountNone,
                icon: Icons.account_balance_wallet_outlined,
                helperText: _lent
                    ? l10n.lbAccountHelpLent
                    : l10n.lbAccountHelpBorrowed,
                errorText: _errors['account'],
                onTap: _pickAccount,
                onClear: accountId == null
                    ? null
                    : () => setState(() => _accountId = null),
              ),
            ],
            const SizedBox(height: Insets.md),
            const _NeverMovesMoney(),
            const SizedBox(height: Insets.lg),
            SubmitButton(
              label: _editing ? l10n.actionSave : l10n.lbSaveRecord,
              onPressed: _submit,
            ),
          ],
        ),
      ),
    );
  }
}

class _NeverMovesMoney extends StatelessWidget {
  const _NeverMovesMoney();

  @override
  Widget build(BuildContext context) => Text(
    context.l10n.lbNeverMovesMoney,
    style: Theme.of(context).textTheme.bodySmall,
  );
}

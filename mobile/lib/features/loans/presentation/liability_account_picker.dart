import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/selection_sheet.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/accounts/data/accounts_api.dart';
import 'package:montra_mobile/features/accounts/domain/account_types.dart';
import 'package:montra_mobile/features/auth/presentation/currency_picker.dart';

/// Picks one of the person's liability accounts (a loan or a credit card):
/// a loan belongs to one, and takes its currency. [currency] limits the
/// choice (editing a loan keeps its currency). Returns null when
/// dismissed.
Future<AccountDto?> showLiabilityAccountPicker(
  BuildContext context, {
  String? selectedId,
  String? currency,
}) async {
  final AppLocalizations l10n = context.l10n;
  final Picked<AccountDto>? picked =
      await showSingleSelection<AccountDto, AccountDto>(
        context,
        title: l10n.loansAccountPickerTitle,
        source: usableAccountsProvider,
        onRetry: (WidgetRef ref) => ref.invalidate(accountsProvider(false)),
        items: (BuildContext context, List<AccountDto> data) =>
            <SelectionItem<AccountDto>>[
              for (final AccountDto a in data)
                if (a.isLiability &&
                    (currency == null || a.currency == currency))
                  SelectionItem<AccountDto>(
                    id: a.id,
                    value: a,
                    label: a.name,
                    subtitle: <String>[
                      accountTypeLabel(
                        context.l10n,
                        AccountInputAccountType.fromJson(a.accountType.json),
                      ),
                      a.currency,
                      ?a.institutionLabel,
                    ].join(' · '),
                    leading: Icon(
                      accountTypeIcon(
                        AccountInputAccountType.fromJson(a.accountType.json),
                      ),
                    ),
                    searchText: '${a.institutionLabel ?? ''} ${a.currency}',
                  ),
            ],
        selectedId: selectedId,
        emptyText: l10n.loansAccountPickerEmpty,
      );
  return picked?.value;
}

/// Creates a loan account for a new loan with the existing accounts API
/// (`POST /accounts`, type `loan`): what is owed now is its opening
/// balance, negative because money is owed. Returns the new account, or
/// null when dismissed.
Future<AccountDto?> showCreateLoanAccountSheet(
  BuildContext context, {
  String? name,
  String? currency,
}) => showModalBottomSheet<AccountDto>(
  context: context,
  isScrollControlled: true,
  useSafeArea: true,
  showDragHandle: true,
  builder: (BuildContext context) => Padding(
    padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
    child: _CreateLoanAccount(name: name, currency: currency),
  ),
);

class _CreateLoanAccount extends ConsumerStatefulWidget {
  const _CreateLoanAccount({this.name, this.currency});

  final String? name;
  final String? currency;

  @override
  ConsumerState<_CreateLoanAccount> createState() => _CreateLoanAccountState();
}

class _CreateLoanAccountState extends ConsumerState<_CreateLoanAccount> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final TextEditingController _name = TextEditingController(
    text: widget.name ?? '',
  );
  final TextEditingController _owed = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  late String? _currency = widget.currency;
  ServerFormErrors _errors = ServerFormErrors.none;

  static const Map<String, String> _fields = <String, String>{
    'name': 'name',
    'currency': 'currency',
    'opening_balance': 'owed',
  };

  @override
  void dispose() {
    _name.dispose();
    _owed.dispose();
    super.dispose();
  }

  Future<void> _pickCurrency() async {
    final String? code = await showCurrencyPicker(context, selected: _currency);
    if (code != null && mounted) {
      setState(() => _currency = code);
    }
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _errors = ServerFormErrors.none);
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    final String? currency = _currency;
    if (currency == null) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{'currency': l10n.validationCurrencyRequired},
        ),
      );
      return;
    }
    final String? owed = readAmount(
      context,
      ref,
      _owed.text,
      currency: currency,
      allowZero: true,
    ).value;
    if (owed == null) {
      return;
    }
    // A liability's balance is negative while money is owed.
    final bool zero = owed.replaceAll(RegExp('[0.]'), '').isEmpty;
    final AccountInput input = AccountInput(
      accountType: AccountInputAccountType.loan,
      name: _name.text.trim(),
      currency: currency,
      openingBalance: zero ? owed : '-$owed',
    );
    final FinanceRevision finance = ref.read(financeRevisionProvider.notifier);
    try {
      final AccountDto created = await ref
          .read(accountsApiProvider)
          .create(input, key: _submission.keyFor(input.toJson()));
      _submission.reset();
      finance.bump();
      if (mounted) {
        Navigator.of(context).pop(created);
      }
    } on ApiException catch (error) {
      if (error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (mounted) {
        setState(
          () => _errors = ServerFormErrors.from(l10n, error, fieldMap: _fields),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final String? general = _errors.general;
    return Form(
      key: _form,
      child: ListView(
        shrinkWrap: true,
        padding: const EdgeInsets.all(Insets.md),
        children: <Widget>[
          Text(
            l10n.loansCreateAccountTitle,
            style: Theme.of(context).textTheme.titleLarge,
          ),
          const SizedBox(height: Insets.sm),
          Text(l10n.loansCreateAccountBody),
          const SizedBox(height: Insets.md),
          if (general != null) ...<Widget>[
            NoticeBanner(
              tone: NoticeTone.error,
              message: general,
              requestId: _errors.requestId,
            ),
            const SizedBox(height: Insets.md),
          ],
          TextFormField(
            controller: _name,
            maxLength: 80,
            decoration: InputDecoration(
              labelText: l10n.loansCreateAccountName,
              errorText: _errors['name'],
              counterText: '',
            ),
            validator: (String? v) =>
                (v ?? '').trim().isEmpty ? l10n.validationRequired : null,
          ),
          const SizedBox(height: Insets.md),
          SelectorField(
            label: l10n.currencyFieldLabel,
            value: _currency,
            icon: Icons.currency_exchange,
            errorText: _errors['currency'],
            onTap: _pickCurrency,
          ),
          const SizedBox(height: Insets.md),
          AmountField(
            controller: _owed,
            label: l10n.loansCreateAccountOwed,
            helperText: l10n.loansCreateAccountOwedHelp,
            currency: _currency,
            allowZero: true,
            errorText: _errors['owed'],
          ),
          const SizedBox(height: Insets.lg),
          SubmitButton(label: l10n.loansCreateAccountSave, onPressed: _submit),
        ],
      ),
    );
  }
}

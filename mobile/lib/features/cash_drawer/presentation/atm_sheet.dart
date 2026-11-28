import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/cash_count.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/cash_drawer/application/cash_drawer_providers.dart';
import 'package:montra_mobile/features/cash_drawer/data/cash_drawer_api.dart';
import 'package:montra_mobile/features/cash_drawer/domain/cash_drawer_display.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/cash_drawer_widgets.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/envelope_sheets.dart';

/// Which shortcut the sheet records.
enum AtmMode {
  /// Cash taken out of a bank account at an ATM.
  withdraw,

  /// Cash paid into a bank account.
  deposit,
}

/// Opens the ATM withdrawal or cash deposit sheet of [drawer]. After a
/// withdrawal into a drawer with envelopes, offers to fill them with the
/// new cash.
Future<void> showAtmSheet(
  BuildContext context, {
  required CashDrawerDto drawer,
  required AtmMode mode,
}) async {
  final bool? withdrawn = await showCashSheet<bool>(
    context,
    builder: (_) => AtmSheet(drawer: drawer, mode: mode),
  );
  if (withdrawn != true || !context.mounted || drawer.envelopes.isEmpty) {
    return;
  }
  final AppLocalizations l10n = context.l10n;
  final ProviderContainer container = ProviderScope.containerOf(
    context,
    listen: false,
  );
  ScaffoldMessenger.maybeOf(context)
    ?..hideCurrentSnackBar()
    ..showSnackBar(
      SnackBar(
        duration: const Duration(seconds: 10),
        content: Text(l10n.cashDrawerAtmFillPrompt),
        action: SnackBarAction(
          label: l10n.cashDrawerEnvelopesFill,
          onPressed: () => _openFill(context, container, drawer),
        ),
      ),
    );
}

/// Opens "Fill envelopes" with the board as it is after the withdrawal.
Future<void> _openFill(
  BuildContext context,
  ProviderContainer container,
  CashDrawerDto drawer,
) async {
  try {
    final CashEnvelopeBoardDto board = await container
        .read(cashDrawerApiProvider)
        .board(drawer.accountId);
    if (context.mounted) {
      await showSplitSheet(context, board: board);
    }
  } on ApiException catch (error) {
    if (context.mounted) {
      showSnack(
        context,
        cashDrawerErrorMessage(
          context.l10n,
          error,
          locale: Localizations.localeOf(context).toString(),
          currency: drawer.currency,
        ),
      );
    }
  }
}

/// The bank accounts that can send cash to (or take it from) [drawer]:
/// the user's other active, non-cash accounts in the same currency.
List<AccountDto> atmAccounts(List<AccountDto> accounts, CashDrawerDto drawer) =>
    atmAccountsFor(
      accounts,
      cashAccountId: drawer.accountId,
      currency: drawer.currency,
    );

/// The bank accounts that can send cash to (or take it from) the cash
/// account [cashAccountId] in [currency] (also for a forgotten ATM
/// withdrawal at a count).
List<AccountDto> atmAccountsFor(
  List<AccountDto> accounts, {
  required String cashAccountId,
  required String currency,
}) => <AccountDto>[
  for (final AccountDto a in accounts)
    if (a.owned &&
        a.status == AccountDtoStatus.active &&
        a.accountType != AccountDtoAccountType.cash &&
        a.id != cashAccountId &&
        a.currency == currency)
      a,
];

/// ATM and deposit shortcuts: a transfer between a bank account and this
/// cash. Neither is spending; only the optional ATM fee is.
class AtmSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const AtmSheet({required this.drawer, required this.mode, super.key});

  /// The cash drawer.
  final CashDrawerDto drawer;

  /// Withdrawal or deposit.
  final AtmMode mode;

  @override
  ConsumerState<AtmSheet> createState() => _AtmSheetState();
}

class _AtmSheetState extends ConsumerState<AtmSheet> {
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _fee = TextEditingController();
  final TextEditingController _note = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  AccountDto? _bank;
  String _date = LocalDates.format(LocalDates.today());
  String? _bankError;
  String? _amountError;
  String? _feeError;
  String? _error;

  bool get _withdraw => widget.mode == AtmMode.withdraw;

  @override
  void dispose() {
    _amount.dispose();
    _fee.dispose();
    _note.dispose();
    super.dispose();
  }

  Future<void> _pickBank(List<AccountDto> banks) async {
    final AppLocalizations l10n = context.l10n;
    final String? id = await showOptionSheet<String>(
      context,
      title: _withdraw ? l10n.cashDrawerAtmFrom : l10n.cashDrawerAtmTo,
      selected: _bank?.id,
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
        _bank = banks.firstWhere((AccountDto a) => a.id == id);
        _bankError = null;
      });
    }
  }

  Future<void> _save() async {
    final AppLocalizations l10n = context.l10n;
    final String locale = Localizations.localeOf(context).toString();
    final int exponent = CashCount.exponentOfAmount(
      widget.drawer.balance.amount,
    );
    final String? amount = readCashAmount(context, ref, _amount.text, exponent);
    String? fee;
    bool feeInvalid = false;
    if (_withdraw && _fee.text.trim().isNotEmpty) {
      fee = readCashAmount(context, ref, _fee.text, exponent, allowZero: true);
      feeInvalid = fee == null;
    }
    setState(() {
      _bankError = _bank == null ? l10n.cashDrawerAtmBankRequired : null;
      _amountError = amount == null ? l10n.cashDrawerAtmAmountInvalid : null;
      _feeError = feeInvalid ? l10n.cashDrawerAtmAmountInvalid : null;
      _error = null;
    });
    final AccountDto? bank = _bank;
    if (bank == null || amount == null || feeInvalid) {
      return;
    }
    final String note = _note.text.trim();
    final CashDrawerApi api = ref.read(cashDrawerApiProvider);
    try {
      if (_withdraw) {
        final CashWithdrawalInput input = CashWithdrawalInput(
          bankAccountId: bank.id,
          amount: amount,
          fee: fee,
          localDate: _date,
          note: note.isEmpty ? null : note,
        );
        await api.withdraw(
          widget.drawer.accountId,
          input,
          key: _submission.keyFor(input.toJson()),
        );
      } else {
        final CashDepositInput input = CashDepositInput(
          bankAccountId: bank.id,
          amount: amount,
          localDate: _date,
          note: note.isEmpty ? null : note,
        );
        await api.deposit(
          widget.drawer.accountId,
          input,
          key: _submission.keyFor(input.toJson()),
        );
      }
      _submission.reset();
      if (!mounted) {
        return;
      }
      cashDrawerChanged(ref, balances: true);
      showSnack(
        context,
        _withdraw ? l10n.cashDrawerAtmWithdrawn : l10n.cashDrawerAtmDeposited,
      );
      Navigator.of(context).pop(_withdraw);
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
            currency: widget.drawer.currency,
          ),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<List<AccountDto>> accounts = ref.watch(
      usableAccountsProvider,
    );
    final List<AccountDto> banks = atmAccounts(
      accounts.value ?? const <AccountDto>[],
      widget.drawer,
    );
    return SheetForm(
      title: _withdraw
          ? l10n.cashDrawerAtmWithdrawTitle
          : l10n.cashDrawerAtmDepositTitle,
      description: _withdraw
          ? l10n.cashDrawerAtmWithdrawBody
          : l10n.cashDrawerAtmDepositBody,
      error: _error,
      children: <Widget>[
        if (accounts.hasError && !accounts.isLoading) ...<Widget>[
          NoticeBanner(
            tone: NoticeTone.error,
            message: describeError(l10n, accounts.error!),
            action: OutlinedButton(
              onPressed: () => ref.invalidate(accountsProvider(false)),
              child: Text(l10n.actionRetry),
            ),
          ),
          const SizedBox(height: Insets.md),
        ] else if (!accounts.hasValue)
          const CompactLoading()
        else if (banks.isEmpty) ...<Widget>[
          NoticeBanner(
            message: l10n.cashDrawerAtmNoBanks(widget.drawer.currency),
          ),
          const SizedBox(height: Insets.md),
        ],
        SelectorField(
          label: _withdraw ? l10n.cashDrawerAtmFrom : l10n.cashDrawerAtmTo,
          value: _bank?.name,
          placeholder: l10n.cashDrawerAtmChooseBank,
          icon: Icons.account_balance_outlined,
          errorText: _bankError,
          enabled: banks.isNotEmpty,
          onTap: banks.isEmpty ? null : () => _pickBank(banks),
        ),
        const SizedBox(height: Insets.md),
        CashAmountField(
          controller: _amount,
          label: l10n.cashDrawerAtmAmount,
          currency: widget.drawer.currency,
          errorText: _amountError,
        ),
        if (_withdraw) ...<Widget>[
          const SizedBox(height: Insets.md),
          CashAmountField(
            controller: _fee,
            label: l10n.cashDrawerAtmFee,
            helperText: l10n.cashDrawerAtmFeeHelp,
            currency: widget.drawer.currency,
            errorText: _feeError,
          ),
        ],
        const SizedBox(height: Insets.md),
        DateSelectorField(
          label: l10n.cashDrawerAtmDate,
          value: _date,
          lastDate: DateTime.now(),
          onChanged: (String? d) => setState(
            () => _date = d ?? LocalDates.format(LocalDates.today()),
          ),
        ),
        const SizedBox(height: Insets.md),
        TextField(
          controller: _note,
          maxLength: 500,
          decoration: InputDecoration(labelText: l10n.cashDrawerAtmNote),
        ),
        const SizedBox(height: Insets.sm),
        SubmitButton(
          label: _withdraw
              ? l10n.cashDrawerAtmSaveWithdraw
              : l10n.cashDrawerAtmSaveDeposit,
          onPressed: _save,
        ),
      ],
    );
  }
}

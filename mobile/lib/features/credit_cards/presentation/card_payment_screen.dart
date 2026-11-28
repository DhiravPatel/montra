import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/accounts/presentation/account_picker.dart';
import 'package:montra_mobile/features/credit_cards/application/credit_cards_providers.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_codes.dart';
import 'package:montra_mobile/features/credit_cards/presentation/cards_widgets.dart';
import 'package:montra_mobile/features/transactions/data/transactions_api.dart';

/// Records a card payment you made: a transfer from one of your accounts
/// to the card, with the existing transfer (Montra never moves money).
/// The cycle's status is computed from the payments.
class CardPaymentScreen extends ConsumerWidget {
  /// Creates the screen.
  const CardPaymentScreen({required this.cardId, super.key});

  /// The card.
  final String cardId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CardDetail> card = ref.watch(cardProvider(cardId));
    return Scaffold(
      appBar: AppBar(title: Text(l10n.cardsRecordPayment)),
      body: CardAsyncView<CardDetail>(
        value: card,
        onRetry: () => ref.invalidate(cardProvider(cardId)),
        onBack: () => context.go(AppRoutes.creditCards),
        data: (CardDetail d) => CardPaymentForm(card: d),
      ),
    );
  }
}

/// The payment form of [CardPaymentScreen].
class CardPaymentForm extends ConsumerStatefulWidget {
  /// Creates the form.
  const CardPaymentForm({required this.card, super.key});

  /// The card paid.
  final CardDetail card;

  @override
  ConsumerState<CardPaymentForm> createState() => _CardPaymentFormState();
}

class _CardPaymentFormState extends ConsumerState<CardPaymentForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _amount = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  String? _fromId;
  String? _date;
  ServerFormErrors _errors = ServerFormErrors.none;

  static const Map<String, String> _fields = <String, String>{
    'from_account_id': 'from',
    'amount': 'amount',
    'local_date': 'date',
  };

  @override
  void initState() {
    super.initState();
    final Money? remaining = widget.card.lastStatement?.remaining;
    if (remaining != null && remaining.amountMinor > 0) {
      _amount.text = remaining.amount;
    }
  }

  @override
  void dispose() {
    _amount.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    final FinanceRevision finance = ref.read(financeRevisionProvider.notifier);
    final CardsRevision cards = ref.read(cardsRevisionProvider.notifier);
    setState(() => _errors = ServerFormErrors.none);
    final bool valid = _form.currentState?.validate() ?? false;
    final String? from = _fromId;
    if (from == null) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{'from': l10n.validationAccountRequired},
        ),
      );
    }
    if (!valid || from == null) {
      return;
    }
    final CardDetail card = widget.card;
    final TransferInput input = TransferInput(
      fromAccountId: from,
      toAccountId: card.id,
      amount:
          readAmount(
            context,
            ref,
            _amount.text,
            currency: card.currency,
          ).value ??
          _amount.text.trim(),
      localDate: _date,
      description: l10n.cardsPaymentDescription,
    );
    try {
      await ref
          .read(transactionsApiProvider)
          .transfer(input, key: _submission.keyFor(input.toJson()));
      _submission.reset();
      finance.bump();
      cards.bump();
      if (mounted) {
        showSnack(context, l10n.cardsPaymentRecorded);
        leaveCardScreen(context, AppRoutes.creditCard(card.id));
      }
    } on Object catch (error) {
      if (error is ApiException &&
          error.code == ErrorObjectCode.idempotencyConflict) {
        _submission.reset();
      }
      if (mounted) {
        setState(
          () => _errors = cardsFormErrors(l10n, error, fieldMap: _fields),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final CardDetail card = widget.card;
    final Map<String, AccountDto> accounts = ref.watch(accountIndexProvider);
    final AccountDto? from = _fromId == null ? null : accounts[_fromId];
    final CardStatementView? last = card.lastStatement;
    final Money? remaining = last?.remaining;
    final Money? minimum = last?.minimumDue;
    final String? general = _errors.general;
    return Form(
      key: _form,
      child: ScrollableContent(
        children: <Widget>[
          Text(l10n.cardsPaymentIntro),
          const SizedBox(height: Insets.md),
          if (general != null) ...<Widget>[
            NoticeBanner(
              tone: NoticeTone.error,
              message: general,
              requestId: _errors.requestId,
            ),
            const SizedBox(height: Insets.md),
          ],
          SelectorField(
            label: l10n.cardsPaymentFrom,
            icon: Icons.account_balance_outlined,
            value: from == null ? null : '${from.name} · ${from.currency}',
            placeholder: l10n.accountFieldPlaceholder,
            errorText: _errors['from'],
            onTap: () async {
              final AccountDto? a = await showAccountPicker(
                context,
                selectedId: _fromId,
                exclude: <String>{card.id},
                currency: card.currency,
                title: l10n.cardsPaymentFrom,
              );
              if (a != null && mounted) {
                setState(() => _fromId = a.id);
              }
            },
          ),
          const SizedBox(height: Insets.md),
          AmountField(
            controller: _amount,
            label: l10n.cardsPaymentAmount,
            currency: card.currency,
            errorText: _errors['amount'],
          ),
          if (last != null && last.recorded) ...<Widget>[
            const SizedBox(height: Insets.sm),
            Wrap(
              spacing: Insets.sm,
              runSpacing: Insets.xs,
              children: <Widget>[
                if (remaining != null && remaining.amountMinor > 0)
                  ActionChip(
                    label: Text(
                      l10n.cardsPayRemaining(
                        formatMoney(context, ref, remaining),
                      ),
                    ),
                    onPressed: () =>
                        setState(() => _amount.text = remaining.amount),
                  ),
                if (minimum != null && minimum.amountMinor > 0)
                  ActionChip(
                    label: Text(
                      l10n.cardsPayMinimum(formatMoney(context, ref, minimum)),
                    ),
                    onPressed: () =>
                        setState(() => _amount.text = minimum.amount),
                  ),
              ],
            ),
          ],
          const SizedBox(height: Insets.md),
          DateSelectorField(
            label: l10n.dateLabel,
            value: _date,
            emptyLabel: l10n.dateToday,
            errorText: _errors['date'],
            onChanged: (String? d) => setState(() => _date = d),
          ),
          const SizedBox(height: Insets.lg),
          SubmitButton(label: l10n.cardsRecordPayment, onPressed: _submit),
          const SizedBox(height: Insets.lg),
        ],
      ),
    );
  }
}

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
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/layout.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/state_views.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/credit_cards/application/credit_cards_providers.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_codes.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_display.dart';
import 'package:montra_mobile/features/credit_cards/presentation/cards_widgets.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_filter.dart';
import 'package:montra_mobile/features/transactions/presentation/transaction_picker.dart';

/// Picks a posted expense on card [cardId] (a fee to tag, a purchase to
/// turn into an EMI). Returns null when dismissed.
Future<TransactionDto?> _pickCardSpend(
  BuildContext context,
  String cardId, {
  required String title,
}) => showTransactionPicker(
  context,
  filter: TransactionFilter(
    accountIds: <String>{cardId},
    types: const <String>{'expense'},
  ),
  title: title,
);

/// How a picked transaction reads in a form.
String _txnLabel(BuildContext context, TransactionDto t) {
  final String locale = Localizations.localeOf(context).toString();
  return <String>[
    t.merchant?.name ?? t.description ?? '',
    LocalDates.display(t.localDate, locale: locale),
  ].where((String s) => s.isNotEmpty).join(' · ');
}

/// Records a fee on the card: tags a charge already on it (finance
/// charges, a late fee, GST, an annual fee or another fee), or records a
/// new fee as an expense on the card. Fees are shown per cycle.
class CardFeeScreen extends ConsumerWidget {
  /// Creates the screen.
  const CardFeeScreen({required this.cardId, super.key});

  /// The card.
  final String cardId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CardDetail> card = ref.watch(cardProvider(cardId));
    return Scaffold(
      appBar: AppBar(title: Text(l10n.cardsAddFee)),
      body: CardAsyncView<CardDetail>(
        value: card,
        onRetry: () => ref.invalidate(cardProvider(cardId)),
        onBack: () => context.go(AppRoutes.creditCards),
        data: (CardDetail d) => CardFeeForm(card: d),
      ),
    );
  }
}

/// The fee form of [CardFeeScreen].
class CardFeeForm extends ConsumerStatefulWidget {
  /// Creates the form.
  const CardFeeForm({required this.card, super.key});

  /// The card.
  final CardDetail card;

  @override
  ConsumerState<CardFeeForm> createState() => _CardFeeFormState();
}

class _CardFeeFormState extends ConsumerState<CardFeeForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _description = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  bool _existing = true;
  String _kind = cardFeeKinds.first;
  TransactionDto? _txn;
  String? _date;
  ServerFormErrors _errors = ServerFormErrors.none;

  static const Map<String, String> _fields = <String, String>{
    'kind': 'kind',
    'transaction_id': 'txn',
    'amount': 'amount',
    'local_date': 'date',
    'description': 'description',
  };

  @override
  void dispose() {
    _amount.dispose();
    _description.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _errors = ServerFormErrors.none);
    final bool valid = _form.currentState?.validate() ?? false;
    if (_existing && _txn == null) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{'txn': l10n.cardsPickCharge},
        ),
      );
      return;
    }
    if (!valid) {
      return;
    }
    final CardDetail card = widget.card;
    final String description = _description.text.trim();
    final CardFeeInput input = _existing
        ? CardFeeInput(
            kind: CardFeeInputKind.fromJson(_kind),
            transactionId: _txn!.id,
          )
        : CardFeeInput(
            kind: CardFeeInputKind.fromJson(_kind),
            amount:
                readAmount(
                  context,
                  ref,
                  _amount.text,
                  currency: card.currency,
                ).value ??
                _amount.text.trim(),
            localDate: _date,
            description: description.isEmpty ? null : description,
          );
    try {
      await ref
          .read(cardProvider(card.id).notifier)
          .recordFee(input, key: _submission.keyFor(input.toJson()));
      _submission.reset();
      if (mounted) {
        showSnack(context, l10n.cardsFeeRecorded);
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
    final String? general = _errors.general;
    final TransactionDto? txn = _txn;
    return Form(
      key: _form,
      child: ScrollableContent(
        children: <Widget>[
          Text(l10n.cardsFeeIntro),
          const SizedBox(height: Insets.md),
          if (general != null) ...<Widget>[
            NoticeBanner(
              tone: NoticeTone.error,
              message: general,
              requestId: _errors.requestId,
            ),
            const SizedBox(height: Insets.md),
          ],
          DropdownButtonFormField<String>(
            initialValue: _kind,
            isExpanded: true,
            decoration: InputDecoration(
              labelText: l10n.cardsFeeKind,
              errorText: _errors['kind'],
            ),
            items: <DropdownMenuItem<String>>[
              for (final String k in cardFeeKinds)
                DropdownMenuItem<String>(
                  value: k,
                  child: Text(cardFeeKindLabel(l10n, k)),
                ),
            ],
            onChanged: (String? k) =>
                setState(() => _kind = k ?? cardFeeKinds.first),
          ),
          const SizedBox(height: Insets.md),
          RadioGroup<bool>(
            groupValue: _existing,
            onChanged: (bool? v) => setState(() => _existing = v ?? true),
            child: Column(
              children: <Widget>[
                RadioListTile<bool>(
                  contentPadding: EdgeInsets.zero,
                  value: true,
                  title: Text(l10n.cardsFeeExisting),
                ),
                RadioListTile<bool>(
                  contentPadding: EdgeInsets.zero,
                  value: false,
                  title: Text(l10n.cardsFeeNew),
                ),
              ],
            ),
          ),
          const SizedBox(height: Insets.sm),
          if (_existing)
            SelectorField(
              label: l10n.cardsFeeCharge,
              icon: Icons.receipt_long_outlined,
              value: txn == null ? null : _txnLabel(context, txn),
              placeholder: l10n.cardsPickCharge,
              errorText: _errors['txn'],
              onTap: () async {
                final TransactionDto? t = await _pickCardSpend(
                  context,
                  card.id,
                  title: l10n.cardsFeeCharge,
                );
                if (t != null && mounted) {
                  setState(() => _txn = t);
                }
              },
            )
          else ...<Widget>[
            AmountField(
              controller: _amount,
              label: l10n.cardsFeeAmount,
              currency: card.currency,
              errorText: _errors['amount'],
            ),
            const SizedBox(height: Insets.md),
            DateSelectorField(
              label: l10n.dateLabel,
              value: _date,
              emptyLabel: l10n.dateToday,
              errorText: _errors['date'],
              onChanged: (String? d) => setState(() => _date = d),
            ),
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _description,
              maxLength: 200,
              decoration: InputDecoration(
                labelText: l10n.optionalLabel(l10n.descriptionLabel),
                errorText: _errors['description'],
                counterText: '',
              ),
            ),
          ],
          if (txn != null && _existing) ...<Widget>[
            const SizedBox(height: Insets.sm),
            MoneyText(txn.amount),
          ],
          const SizedBox(height: Insets.lg),
          SubmitButton(label: l10n.cardsAddFee, onPressed: _submit),
          const SizedBox(height: Insets.lg),
        ],
      ),
    );
  }
}

/// Turns a purchase on the card into a card EMI: creates exactly one loan
/// in Loans & EMI Planner, linked to the purchase. No balance changes.
/// Only offered when card EMIs are available on this server.
class CardEmiScreen extends ConsumerWidget {
  /// Creates the screen.
  const CardEmiScreen({required this.cardId, super.key});

  /// The card.
  final String cardId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CardDetail> card = ref.watch(cardProvider(cardId));
    return Scaffold(
      appBar: AppBar(title: Text(l10n.cardsEmiAction)),
      body: CardAsyncView<CardDetail>(
        value: card,
        onRetry: () => ref.invalidate(cardProvider(cardId)),
        onBack: () => context.go(AppRoutes.creditCards),
        data: (CardDetail d) => d.emiAvailable
            ? CardEmiForm(card: d)
            : MessageStateView(
                icon: Icons.block,
                title: l10n.cardsEmiUnavailableTitle,
                body: l10n.cardsEmiUnavailableBody,
                action: OutlinedButton(
                  onPressed: () => context.go(AppRoutes.creditCard(cardId)),
                  child: Text(l10n.cardsOpenCard),
                ),
              ),
      ),
    );
  }
}

/// The EMI form of [CardEmiScreen].
class CardEmiForm extends ConsumerStatefulWidget {
  /// Creates the form.
  const CardEmiForm({required this.card, super.key});

  /// The card.
  final CardDetail card;

  @override
  ConsumerState<CardEmiForm> createState() => _CardEmiFormState();
}

class _CardEmiFormState extends ConsumerState<CardEmiForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _tenure = TextEditingController();
  final TextEditingController _rate = TextEditingController();
  final TextEditingController _fee = TextEditingController();
  final TextEditingController _gst = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  CardEmiInputKind _kind = CardEmiInputKind.noCost;
  TransactionDto? _txn;

  /// The first EMI date (`YYYY-MM-DD`); null leaves it to the server.
  String? _firstDue;
  ServerFormErrors _errors = ServerFormErrors.none;

  static const Map<String, String> _fields = <String, String>{
    'transaction_id': 'txn',
    'kind': 'kind',
    'tenure_months': 'tenure',
    'annual_rate': 'rate',
    'processing_fee': 'fee',
    'gst': 'gst',
    'first_due_on': 'firstDue',
  };

  @override
  void dispose() {
    _tenure.dispose();
    _rate.dispose();
    _fee.dispose();
    _gst.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _errors = ServerFormErrors.none);
    final bool valid = _form.currentState?.validate() ?? false;
    final TransactionDto? txn = _txn;
    if (txn == null) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{'txn': l10n.cardsPickPurchase},
        ),
      );
      return;
    }
    final String? firstDue = _firstDue;
    if (firstDue != null && !isCardEmiFirstDueValid(txn.localDate, firstDue)) {
      setState(
        () => _errors = ServerFormErrors(
          fields: <String, String>{'firstDue': l10n.cardsEmiFirstDueInvalid},
        ),
      );
      return;
    }
    if (!valid) {
      return;
    }
    final CardDetail card = widget.card;
    String? amountOf(TextEditingController t) => t.text.trim().isEmpty
        ? null
        : readAmount(
                context,
                ref,
                t.text,
                currency: card.currency,
                allowZero: true,
              ).value ??
              t.text.trim();
    final bool noCost = _kind == CardEmiInputKind.noCost;
    final CardEmiInput input = CardEmiInput(
      transactionId: txn.id,
      kind: _kind,
      tenureMonths: int.parse(_tenure.text.trim()),
      annualRate: noCost ? null : _rate.text.trim(),
      processingFee: amountOf(_fee),
      gst: noCost ? amountOf(_gst) : null,
      firstDueOn: firstDue,
    );
    try {
      await ref
          .read(cardProvider(card.id).notifier)
          .createEmi(input, key: _submission.keyFor(input.toJson()));
      _submission.reset();
      if (mounted) {
        showSnack(context, l10n.cardsEmiCreated);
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
    final String? general = _errors.general;
    final TransactionDto? txn = _txn;
    final bool noCost = _kind == CardEmiInputKind.noCost;
    final int maxTenure = cardEmiMaxTenure(_kind);
    final DateTime? purchase = LocalDates.parse(txn?.localDate);
    final DateTime? lastFirstDue = txn == null
        ? null
        : cardEmiLastFirstDue(txn.localDate);
    return Form(
      key: _form,
      child: ScrollableContent(
        children: <Widget>[
          Text(l10n.cardsEmiIntro),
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
            label: l10n.cardsEmiPurchase,
            icon: Icons.shopping_bag_outlined,
            value: txn == null ? null : _txnLabel(context, txn),
            placeholder: l10n.cardsPickPurchase,
            errorText: _errors['txn'],
            onTap: () async {
              final TransactionDto? t = await _pickCardSpend(
                context,
                card.id,
                title: l10n.cardsEmiPurchase,
              );
              if (t != null && mounted) {
                // A new purchase: its own cycle's due date (or the
                // server's default).
                setState(() {
                  _txn = t;
                  _firstDue = cardEmiDefaultFirstDue(card, t.localDate);
                });
              }
            },
          ),
          if (txn != null) ...<Widget>[
            const SizedBox(height: Insets.sm),
            MoneyText(txn.amount),
          ],
          const SizedBox(height: Insets.md),
          DateSelectorField(
            label: l10n.cardsEmiFirstDue,
            value: _firstDue,
            emptyLabel: l10n.cardsEmiFirstDueDefault,
            helperText: l10n.cardsEmiFirstDueHelp,
            errorText: _errors['firstDue'],
            enabled: txn != null,
            clearable: true,
            firstDate: purchase == null
                ? null
                : DateTime(purchase.year, purchase.month, purchase.day + 1),
            lastDate: lastFirstDue == null
                ? null
                : DateTime(
                    lastFirstDue.year,
                    lastFirstDue.month,
                    lastFirstDue.day,
                  ),
            onChanged: (String? d) => setState(() => _firstDue = d),
          ),
          const SizedBox(height: Insets.md),
          RadioGroup<CardEmiInputKind>(
            groupValue: _kind,
            onChanged: (CardEmiInputKind? k) =>
                setState(() => _kind = k ?? CardEmiInputKind.noCost),
            child: Column(
              children: <Widget>[
                RadioListTile<CardEmiInputKind>(
                  contentPadding: EdgeInsets.zero,
                  value: CardEmiInputKind.noCost,
                  title: Text(l10n.cardsEmiNoCost),
                  subtitle: Text(l10n.cardsEmiNoCostHelp),
                ),
                RadioListTile<CardEmiInputKind>(
                  contentPadding: EdgeInsets.zero,
                  value: CardEmiInputKind.standard,
                  title: Text(l10n.cardsEmiStandard),
                ),
              ],
            ),
          ),
          if (_errors['kind'] != null)
            Text(
              _errors['kind']!,
              style: TextStyle(color: Theme.of(context).colorScheme.error),
            ),
          const SizedBox(height: Insets.md),
          TextFormField(
            controller: _tenure,
            keyboardType: TextInputType.number,
            inputFormatters: <TextInputFormatter>[
              FilteringTextInputFormatter.digitsOnly,
              LengthLimitingTextInputFormatter(3),
            ],
            decoration: InputDecoration(
              labelText: l10n.cardsEmiTenure,
              errorText: _errors['tenure'],
            ),
            validator: (String? v) {
              final int? n = int.tryParse((v ?? '').trim());
              return n == null || n < 1 || n > maxTenure
                  ? l10n.cardsEmiTenureInvalid(maxTenure)
                  : null;
            },
          ),
          if (!noCost) ...<Widget>[
            const SizedBox(height: Insets.md),
            TextFormField(
              controller: _rate,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
              ),
              decoration: InputDecoration(
                labelText: l10n.cardsEmiRate,
                suffixText: '%',
                errorText: _errors['rate'],
              ),
              validator: (String? v) =>
                  isPercentText((v ?? '').trim(), decimals: 4)
                  ? null
                  : l10n.cardsPercentInvalid,
            ),
          ],
          const SizedBox(height: Insets.md),
          AmountField(
            controller: _fee,
            label: l10n.optionalLabel(l10n.cardsEmiProcessingFee),
            currency: card.currency,
            isRequired: false,
            allowZero: true,
            errorText: _errors['fee'],
          ),
          if (noCost) ...<Widget>[
            const SizedBox(height: Insets.md),
            AmountField(
              controller: _gst,
              label: l10n.optionalLabel(l10n.cardsEmiGst),
              helperText: l10n.cardsEmiGstHelp,
              currency: card.currency,
              isRequired: false,
              allowZero: true,
              errorText: _errors['gst'],
            ),
          ],
          const SizedBox(height: Insets.lg),
          SubmitButton(label: l10n.cardsEmiCreate, onPressed: _submit),
          const SizedBox(height: Insets.lg),
        ],
      ),
    );
  }
}

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/credit_cards/application/credit_cards_providers.dart';
import 'package:montra_mobile/features/credit_cards/data/credit_cards_api.dart';
import 'package:montra_mobile/features/credit_cards/domain/credit_cards_codes.dart';
import 'package:montra_mobile/features/credit_cards/presentation/card_fields.dart';

/// Starts managing credit-card [account] here: its statement day and due
/// day (required when the account has none), and optionally its credit
/// limit and last 4 digits (saved on the account). Opens the new card.
Future<void> showManageCardSheet(
  BuildContext context, {
  required CardAccountOption account,
}) async {
  final String? id = await showModalBottomSheet<String>(
    context: context,
    useSafeArea: true,
    showDragHandle: true,
    isScrollControlled: true,
    builder: (BuildContext context) => ManageCardForm(account: account),
  );
  if (id != null && context.mounted) {
    await context.push(AppRoutes.creditCard(id));
  }
}

/// The form of [showManageCardSheet]; pops with the card's ID when saved.
class ManageCardForm extends ConsumerStatefulWidget {
  /// Creates the form.
  const ManageCardForm({required this.account, super.key});

  /// The account to manage.
  final CardAccountOption account;

  @override
  ConsumerState<ManageCardForm> createState() => _ManageCardFormState();
}

class _ManageCardFormState extends ConsumerState<ManageCardForm> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _limit = TextEditingController();
  final TextEditingController _last4 = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  late int? _statementDay = widget.account.statementDay;
  late int? _dueDay = widget.account.paymentDueDay;
  ServerFormErrors _errors = ServerFormErrors.none;

  static const Map<String, String> _fields = <String, String>{
    'statement_day': 'statement',
    'payment_due_day': 'due',
    'credit_limit': 'limit',
    'last4': 'last4',
  };

  @override
  void initState() {
    super.initState();
    _last4.text = widget.account.last4 ?? '';
  }

  @override
  void dispose() {
    _limit.dispose();
    _last4.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _errors = ServerFormErrors.none);
    final Map<String, String> missing = <String, String>{
      if (_statementDay == null) 'statement': l10n.validationRequired,
      if (_dueDay == null) 'due': l10n.validationRequired,
    };
    final bool valid = _form.currentState?.validate() ?? false;
    if (missing.isNotEmpty) {
      setState(() => _errors = ServerFormErrors(fields: missing));
    }
    if (!valid || missing.isNotEmpty) {
      return;
    }
    final CardAccountOption a = widget.account;
    final String limit = _limit.text.trim();
    final String last4 = _last4.text.trim();
    final CardManageInput input = CardManageInput(
      accountId: a.id,
      statementDay: _statementDay == a.statementDay ? null : _statementDay,
      paymentDueDay: _dueDay == a.paymentDueDay ? null : _dueDay,
      creditLimit: limit.isEmpty
          ? null
          : readAmount(context, ref, limit, currency: a.currency).value ??
                limit,
      last4: last4.isEmpty || last4 == a.last4 ? null : last4,
    );
    final CardsRevision revision = ref.read(cardsRevisionProvider.notifier);
    try {
      final CardDetail card = await ref
          .read(creditCardsApiProvider)
          .manage(input, key: _submission.keyFor(input.toJson()));
      _submission.reset();
      revision.bump();
      if (mounted) {
        showSnack(context, l10n.cardsManaged);
        Navigator.of(context).pop(card.id);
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
    final CardAccountOption a = widget.account;
    final String? general = _errors.general;
    return Padding(
      padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(Insets.md),
        child: Form(
          key: _form,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Text(
                l10n.cardsManageNamed(a.name),
                style: Theme.of(context).textTheme.titleLarge,
              ),
              const SizedBox(height: Insets.sm),
              Text(l10n.cardsManageBody),
              const SizedBox(height: Insets.md),
              if (general != null) ...<Widget>[
                NoticeBanner(
                  tone: NoticeTone.error,
                  message: general,
                  requestId: _errors.requestId,
                ),
                const SizedBox(height: Insets.md),
              ],
              DayOfMonthField(
                label: l10n.cardsStatementDay,
                helper: l10n.cardsStatementDayHelp,
                value: _statementDay,
                errorText: _errors['statement'],
                onChanged: (int? d) => setState(() => _statementDay = d),
              ),
              const SizedBox(height: Insets.md),
              DayOfMonthField(
                label: l10n.cardsDueDay,
                helper: l10n.cardsDueDayHelp,
                value: _dueDay,
                errorText: _errors['due'],
                onChanged: (int? d) => setState(() => _dueDay = d),
              ),
              const SizedBox(height: Insets.md),
              AmountField(
                controller: _limit,
                label: l10n.optionalLabel(l10n.cardsLimitLabel),
                currency: a.currency,
                isRequired: false,
                errorText: _errors['limit'],
              ),
              const SizedBox(height: Insets.md),
              Last4Field(controller: _last4, errorText: _errors['last4']),
              const SizedBox(height: Insets.lg),
              SubmitButton(label: l10n.cardsManageAction, onPressed: _submit),
            ],
          ),
        ),
      ),
    );
  }
}

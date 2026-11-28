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
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/lend_borrow/application/lend_borrow_providers.dart';
import 'package:montra_mobile/features/lend_borrow/data/lend_borrow_api.dart';
import 'package:montra_mobile/features/lend_borrow/domain/lend_borrow_display.dart';
import 'package:montra_mobile/features/people/application/people_providers.dart';

/// "Move to Lend & Borrow" for the balance between the user and another
/// member of a group (with an `Idempotency-Key`). The other person
/// accepts; then a matching group settlement marked "Moved to Lend &
/// Borrow" is recorded and a shared IOU opens for the same amount, so
/// either can leave the group while the debt stays on record.
class MoveGroupBalanceScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const MoveGroupBalanceScreen({
    required this.groupId,
    required this.otherUserId,
    this.amount,
    this.currency,
    super.key,
  });

  /// The group.
  final String groupId;

  /// The member the user owes, or who owes the user.
  final String otherUserId;

  /// The suggested amount (the group's suggestion between the two).
  final String? amount;

  /// The group's currency for [amount].
  final String? currency;

  @override
  ConsumerState<MoveGroupBalanceScreen> createState() =>
      _MoveGroupBalanceScreenState();
}

class _MoveGroupBalanceScreenState
    extends ConsumerState<MoveGroupBalanceScreen> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  late final TextEditingController _amount = TextEditingController(
    text: widget.amount ?? '',
  );
  final TextEditingController _note = TextEditingController();
  final IdempotentSubmission _submission = IdempotentSubmission();
  String? _promiseDate;
  ServerFormErrors _errors = ServerFormErrors.none;

  static const Map<String, String> _fields = <String, String>{
    'amount': 'amount',
    'promise_date': 'promiseDate',
    'note': 'note',
  };

  @override
  void dispose() {
    _amount.dispose();
    _note.dispose();
    super.dispose();
  }

  Future<void> _submit(String? currency) async {
    final AppLocalizations l10n = context.l10n;
    setState(() => _errors = ServerFormErrors.none);
    if (!(_form.currentState?.validate() ?? false)) {
      return;
    }
    String? amount;
    if (_amount.text.trim().isNotEmpty) {
      amount = readAmount(context, ref, _amount.text, currency: currency).value;
      if (amount == null) {
        return;
      }
    }
    final String note = _note.text.trim();
    final LendBorrowGroupConversionInput input = LendBorrowGroupConversionInput(
      groupId: widget.groupId,
      otherUserId: widget.otherUserId,
      amount: amount,
      promiseDate: _promiseDate,
      note: note.isEmpty ? null : note,
    );
    final LendBorrowApi api = ref.read(lendBorrowApiProvider);
    final LendBorrowRevision revision = ref.read(
      lendBorrowRevisionProvider.notifier,
    );
    final FinanceRevision finance = ref.read(financeRevisionProvider.notifier);
    try {
      final IouDetailDto iou = await api.moveGroupBalance(
        input,
        key: _submission.keyFor(input.toJson()),
      );
      _submission.reset();
      revision.bump();
      finance.bump();
      if (!mounted) {
        return;
      }
      showSnack(context, l10n.lbMoveSentDone);
      context.pushReplacement(AppRoutes.lendBorrowIou(iou.id));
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
    final GroupDetail? group = ref
        .watch(groupDetailProvider(widget.groupId))
        .value;
    final String? otherName = group?.members
        .where((GroupMemberDto m) => m.userId == widget.otherUserId)
        .map((GroupMemberDto m) => m.displayName)
        .firstOrNull;
    final String? currency = widget.currency ?? group?.baseCurrency;
    final String? general = _errors.general;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.lbMoveTitle)),
      body: Form(
        key: _form,
        child: ScrollableContent(
          children: <Widget>[
            if (group != null)
              Text(
                l10n.lbMoveWith(otherName ?? l10n.lbMember, group.name),
                style: Theme.of(context).textTheme.titleMedium,
              ),
            const SizedBox(height: Insets.sm),
            Text(l10n.lbMoveHelp),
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
              label: l10n.optionalLabel(l10n.amountLabel),
              currency: currency,
              isRequired: false,
              helperText: l10n.lbMoveAmountHelp,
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
            Text(
              l10n.lbNeverMovesMoney,
              style: Theme.of(context).textTheme.bodySmall,
            ),
            const SizedBox(height: Insets.lg),
            SubmitButton(
              label: l10n.lbMoveSubmit,
              onPressed: () => _submit(currency),
            ),
          ],
        ),
      ),
    );
  }
}

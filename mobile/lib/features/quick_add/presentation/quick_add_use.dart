import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/widgets/amount_field.dart';
import 'package:montra_mobile/core/widgets/dialogs.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/quick_add/application/quick_add_providers.dart';
import 'package:montra_mobile/features/quick_add/data/quick_add_api.dart';
import 'package:montra_mobile/features/quick_add/domain/quick_add_display.dart';

/// What a Quick Add sheet asks the caller to do next.
enum QuickAddSheetChoice {
  /// Open the template's edit screen.
  editTemplate,

  /// Open the full form with the template's valid parts.
  fullForm,
}

/// Opens the add-transaction (or transfer) form filled with the valid
/// parts of [template]. Nothing is saved until the person presses Save.
void openQuickAddFullForm(BuildContext context, QuickAddTemplate template) {
  if (template.typeValue == QuickAddTemplateType.transfer) {
    unawaited(
      context.push(
        AppRoutes.newTransfer,
        extra: quickAddTransferPrefill(template),
      ),
    );
    return;
  }
  unawaited(
    context.push(
      AppRoutes.newTransactionOf(
        template.typeValue == QuickAddTemplateType.income
            ? 'income'
            : 'expense',
      ),
      extra: quickAddTransactionPrefill(template),
    ),
  );
}

/// Records [template]'s transaction dated today with one `Idempotency-Key`
/// per tap intent ([QuickAddTapKeys]): a retry after a lost connection
/// sends the same key, so the server answers the first result instead of
/// recording twice. Finance data is read again after a success.
Future<QuickAddUseResult> sendQuickAddUse(
  WidgetRef ref,
  QuickAddTemplate template, {
  String? amount,
  String? toAmount,
}) async {
  final QuickAddTapKeys keys = ref.read(quickAddTapKeysProvider);
  final QuickAddApi api = ref.read(quickAddApiProvider);
  final FinanceRevision finance = ref.read(financeRevisionProvider.notifier);
  final QuickAddUseInput input = QuickAddUseInput(
    amount: amount,
    toAmount: toAmount,
  );
  try {
    final QuickAddUseResult result = await api.use(
      template.id,
      input,
      key: keys.keyFor(template.id, input.toJson()),
    );
    keys.done(template.id);
    finance.bump();
    return result;
  } on Object catch (error) {
    if (!quickAddRetryable(error)) {
      keys.done(template.id);
    }
    rethrow;
  }
}

/// The confirmation of a use: what was added, a way to edit it, and Undo
/// (the existing void) for a few seconds.
void showQuickAddUsed(
  BuildContext context,
  WidgetRef ref,
  QuickAddTemplate template,
  QuickAddUseResult result,
) {
  final ScaffoldMessengerState? messenger = ScaffoldMessenger.maybeOf(context);
  if (messenger == null) {
    return;
  }
  final AppLocalizations l10n = context.l10n;
  final GoRouter router = GoRouter.of(context);
  final QuickAddApi api = ref.read(quickAddApiProvider);
  final FinanceRevision finance = ref.read(financeRevisionProvider.notifier);
  final ThemeData theme = Theme.of(context);
  final TransferDto? transfer = result.transfer;
  final TransactionDto? transaction = result.transaction;
  final Money? money = transfer?.fromAmount ?? transaction?.amount;
  final String amount = money == null ? '' : formatMoney(context, ref, money);
  final String message = <String>[
    l10n.qaddUsed(amount, template.name),
    if (result.possibleDuplicates.isNotEmpty) l10n.qaddUsedDuplicate,
  ].join(' ');
  final String? target = transfer != null
      ? AppRoutes.transferDetail(transfer.id)
      : (transaction == null
            ? null
            : AppRoutes.editTransaction(transaction.id));
  messenger
    ..hideCurrentSnackBar()
    ..showSnackBar(
      SnackBar(
        key: const Key('quickAdd.used'),
        duration: const Duration(seconds: 8),
        persist: false,
        content: Row(
          children: <Widget>[
            Expanded(child: Text(message)),
            if (target != null)
              TextButton(
                key: const Key('quickAdd.used.edit'),
                style: TextButton.styleFrom(
                  foregroundColor:
                      theme.snackBarTheme.actionTextColor ??
                      theme.colorScheme.inversePrimary,
                ),
                onPressed: () {
                  messenger.hideCurrentSnackBar();
                  unawaited(router.push(target));
                },
                child: Text(transfer != null ? l10n.qaddView : l10n.actionEdit),
              ),
          ],
        ),
        action: SnackBarAction(
          label: l10n.qaddUndo,
          onPressed: () async {
            String done;
            try {
              await api.undo(result);
              finance.bump();
              done = l10n.qaddUndone;
            } on Object catch (error) {
              done = quickAddErrorText(l10n, error);
            }
            messenger
              ..hideCurrentSnackBar()
              ..showSnackBar(SnackBar(content: Text(done)));
          },
        ),
      ),
    );
}

/// Uses [template] the way its state asks for:
///
/// * ready with everything it needs: recorded at once (one tap);
/// * needs an amount (or the amount received of a cross-currency
///   transfer): a small sheet asks only for that;
/// * needs fixing: a sheet says what is wrong and offers the edit screen
///   or the full form with the valid parts.
///
/// [onUsed] runs after a transaction was recorded.
Future<void> startQuickAdd(
  BuildContext context,
  WidgetRef ref,
  QuickAddTemplate template, {
  VoidCallback? onUsed,
}) async {
  final AppLocalizations l10n = context.l10n;
  final QuickAddRevision revision = ref.read(quickAddRevisionProvider.notifier);
  if (template.state != QuickAddTemplateState.ready) {
    final QuickAddSheetChoice? choice =
        await showModalBottomSheet<QuickAddSheetChoice>(
          context: context,
          isScrollControlled: true,
          useSafeArea: true,
          showDragHandle: true,
          builder: (BuildContext context) =>
              QuickAddNeedsFixingSheet(template: template),
        );
    if (choice == null || !context.mounted) {
      return;
    }
    if (choice == QuickAddSheetChoice.editTemplate) {
      unawaited(context.push(AppRoutes.quickAddEdit(template.id)));
    } else {
      openQuickAddFullForm(context, template);
    }
    return;
  }
  QuickAddUseResult? result;
  if (template.oneTap) {
    try {
      result = await sendQuickAddUse(ref, template);
    } on Object catch (error) {
      // The template may have changed since the row was read (an account
      // archived on another device): read it again and say why.
      revision.bump();
      if (context.mounted) {
        showSnack(context, quickAddErrorText(l10n, error));
      }
      return;
    }
  } else {
    final Object? out = await showModalBottomSheet<Object>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (BuildContext context) =>
          QuickAddAmountSheet(template: template),
    );
    if (!context.mounted) {
      return;
    }
    if (out == QuickAddSheetChoice.fullForm) {
      openQuickAddFullForm(context, template);
      return;
    }
    if (out is QuickAddUseResult) {
      result = out;
    }
  }
  if (result != null && context.mounted) {
    showQuickAddUsed(context, ref, template, result);
    onUsed?.call();
  }
}

/// One line saying where a template's money goes: the account, or both
/// accounts of a transfer.
String quickAddAccountsLine(QuickAddTemplate t) => t.toAccount == null
    ? t.account.name
    : '${t.account.name} → ${t.toAccount!.name}';

/// Asks only for what [template] needs at use time: the amount, and for a
/// transfer between accounts in different currencies the amount received.
/// Pops with the [QuickAddUseResult], or [QuickAddSheetChoice.fullForm].
class QuickAddAmountSheet extends ConsumerStatefulWidget {
  /// Creates the sheet.
  const QuickAddAmountSheet({required this.template, super.key});

  /// The template being used.
  final QuickAddTemplate template;

  @override
  ConsumerState<QuickAddAmountSheet> createState() =>
      _QuickAddAmountSheetState();
}

class _QuickAddAmountSheetState extends ConsumerState<QuickAddAmountSheet> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _toAmount = TextEditingController();
  bool _busy = false;
  String? _error;
  Map<String, String> _fieldErrors = const <String, String>{};

  @override
  void dispose() {
    _amount.dispose();
    _toAmount.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final QuickAddTemplate t = widget.template;
    final AppLocalizations l10n = context.l10n;
    final QuickAddRevision revision = ref.read(
      quickAddRevisionProvider.notifier,
    );
    if (_busy || !(_form.currentState?.validate() ?? false)) {
      return;
    }
    final String? amount = quickAddNeedsAmount(t)
        ? readAmount(context, ref, _amount.text, currency: t.currency).value
        : null;
    final String? toAmount = quickAddNeedsToAmount(t)
        ? readAmount(
            context,
            ref,
            _toAmount.text,
            currency: t.toAccount?.currency,
          ).value
        : null;
    setState(() {
      _busy = true;
      _error = null;
      _fieldErrors = const <String, String>{};
    });
    try {
      final QuickAddUseResult result = await sendQuickAddUse(
        ref,
        t,
        amount: amount,
        toAmount: toAmount,
      );
      if (mounted) {
        Navigator.of(context).pop(result);
      }
    } on Object catch (error) {
      revision.bump();
      if (mounted) {
        setState(() {
          _fieldErrors = quickAddFieldErrors(l10n, error);
          _error = _fieldErrors.isEmpty ? quickAddErrorText(l10n, error) : null;
        });
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    final QuickAddTemplate t = widget.template;
    final bool needsAmount = quickAddNeedsAmount(t);
    final bool needsToAmount = quickAddNeedsToAmount(t);
    final Money? fixed = t.amount;
    return Padding(
      padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.md),
        child: Form(
          key: _form,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: <Widget>[
              Semantics(
                header: true,
                child: Text(t.name, style: theme.textTheme.titleLarge),
              ),
              const SizedBox(height: Insets.xs),
              Text(
                '${quickAddTypeLabel(l10n, t.typeValue)} · '
                '${quickAddAccountsLine(t)}',
                style: theme.textTheme.bodyMedium,
              ),
              if (!needsAmount && fixed != null) ...<Widget>[
                const SizedBox(height: Insets.xs),
                Text(l10n.qaddAmountSent(formatMoney(context, ref, fixed))),
              ],
              const SizedBox(height: Insets.md),
              if (_error != null) ...<Widget>[
                Semantics(
                  liveRegion: true,
                  child: Text(
                    _error!,
                    style: TextStyle(color: theme.colorScheme.error),
                  ),
                ),
                const SizedBox(height: Insets.sm),
              ],
              if (needsAmount) ...<Widget>[
                AmountField(
                  key: const Key('quickAdd.amount'),
                  controller: _amount,
                  label: needsToAmount
                      ? l10n.transferAmountLabel
                      : l10n.amountLabel,
                  currency: t.currency,
                  autofocus: true,
                  errorText: _fieldErrors['amount'],
                  textInputAction: needsToAmount
                      ? TextInputAction.next
                      : TextInputAction.done,
                ),
                const SizedBox(height: Insets.md),
              ],
              if (needsToAmount) ...<Widget>[
                AmountField(
                  key: const Key('quickAdd.toAmount'),
                  controller: _toAmount,
                  label: l10n.qaddAmountReceived,
                  currency: t.toAccount?.currency,
                  autofocus: !needsAmount,
                  errorText: _fieldErrors['to_amount'],
                  helperText: l10n.qaddAmountReceivedHelp,
                  textInputAction: TextInputAction.done,
                ),
                const SizedBox(height: Insets.md),
              ],
              SubmitButton(
                key: const Key('quickAdd.amount.submit'),
                label: l10n.qaddAddNow,
                busy: _busy,
                onPressed: _submit,
              ),
              const SizedBox(height: Insets.sm),
              TextButton(
                onPressed: _busy
                    ? null
                    : () =>
                          Navigator.of(context)
                              .pop(QuickAddSheetChoice.fullForm),
                child: Text(l10n.qaddOpenFullForm),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Says why [template] cannot be used and offers the two ways forward:
/// edit the template, or open the full form with its valid parts. Pops
/// with the [QuickAddSheetChoice].
class QuickAddNeedsFixingSheet extends StatelessWidget {
  /// Creates the sheet.
  const QuickAddNeedsFixingSheet({required this.template, super.key});

  /// The template that needs fixing.
  final QuickAddTemplate template;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(Insets.md, 0, Insets.md, Insets.md),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Semantics(
            header: true,
            child: Text(template.name, style: theme.textTheme.titleLarge),
          ),
          const SizedBox(height: Insets.sm),
          Align(
            alignment: AlignmentDirectional.centerStart,
            child: StatusLabel(
              text: l10n.qaddNeedsFixing,
              tone: StatusTone.caution,
            ),
          ),
          const SizedBox(height: Insets.sm),
          Text(l10n.qaddNeedsFixingBody),
          const SizedBox(height: Insets.sm),
          QuickAddProblemList(problems: template.problems),
          const SizedBox(height: Insets.md),
          FilledButton(
            key: const Key('quickAdd.fix.edit'),
            onPressed: () =>
                Navigator.of(context).pop(QuickAddSheetChoice.editTemplate),
            child: Text(l10n.qaddEditTemplate),
          ),
          const SizedBox(height: Insets.sm),
          OutlinedButton(
            key: const Key('quickAdd.fix.fullForm'),
            onPressed: () =>
                Navigator.of(context).pop(QuickAddSheetChoice.fullForm),
            child: Text(l10n.qaddOpenFullForm),
          ),
        ],
      ),
    );
  }
}

/// The references of a template that can no longer be used, one per line,
/// each with an icon and words.
class QuickAddProblemList extends StatelessWidget {
  /// Creates the list.
  const QuickAddProblemList({required this.problems, super.key});

  /// The problems.
  final List<QuickAddProblem> problems;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = context.l10n;
    final ThemeData theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        for (final QuickAddProblem p in problems)
          Padding(
            padding: const EdgeInsets.only(bottom: Insets.xs),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                ExcludeSemantics(
                  child: Icon(
                    Icons.error_outline,
                    size: 18,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(width: Insets.sm),
                Expanded(
                  child: Text(
                    quickAddProblemText(l10n, p),
                    style: theme.textTheme.bodyMedium,
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

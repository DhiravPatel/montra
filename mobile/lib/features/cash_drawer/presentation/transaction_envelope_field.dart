import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/core/widgets/detail_rows.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/core/widgets/submit_button.dart';
import 'package:montra_mobile/features/cash_drawer/application/cash_drawer_providers.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/cash_drawer_widgets.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/envelope_sheets.dart';

export 'package:montra_mobile/features/cash_drawer/domain/cash_drawer_display.dart'
    show negativeWarning;
export 'package:montra_mobile/features/cash_drawer/presentation/envelope_sheets.dart'
    show NegativeEnvelopeChoice, coverChoiceOf, defaultCoverId;

// The envelope of a new cash expense in the transaction form: which
// envelope of the cash account pays (the category's envelope, else
// Unassigned, until the person picks one) and the below-zero warning.

/// Whether a new expense on [account] is paid from one of its envelopes:
/// an active cash account the user owns.
bool isCashExpenseAccount(AccountDto? account) =>
    account != null &&
    account.owned &&
    account.status == AccountDtoStatus.active &&
    account.accountType == AccountDtoAccountType.cash;

/// The board of cash account [accountId] when it has loaded.
CashEnvelopeBoardDto? loadedEnvelopeBoard(WidgetRef ref, String accountId) =>
    ref.read(cashEnvelopeBoardProvider(accountId)).value;

/// The active envelope of [board] linked to [categoryId], if any.
String? linkedEnvelopeId(CashEnvelopeBoardDto board, String? categoryId) {
  if (categoryId == null) {
    return null;
  }
  for (final CashEnvelopeDto e in activeEnvelopes(board)) {
    if (e.categoryId == categoryId) {
      return e.id;
    }
  }
  return null;
}

/// The envelope that pays (null: Unassigned): [envelopeId] once [picked],
/// else the category's envelope.
String? effectiveEnvelopeId(
  CashEnvelopeBoardDto board, {
  required String? categoryId,
  required bool picked,
  required String? envelopeId,
}) => picked ? envelopeId : linkedEnvelopeId(board, categoryId);

/// What a new expense on cash account [accountId] sends as `cash_envelope`:
/// the envelope explicitly (or Unassigned) when the board has loaded with
/// active envelopes, with [choice] after the below-zero warning. Null (the
/// server's default) when the board has no envelopes or did not load and
/// nothing was chosen.
TransactionCashEnvelopeInput? transactionCashEnvelope(
  WidgetRef ref, {
  required String accountId,
  required String? categoryId,
  required bool picked,
  required String? envelopeId,
  NegativeEnvelopeChoice? choice,
}) {
  final CashEnvelopeBoardDto? board = loadedEnvelopeBoard(ref, accountId);
  final bool hasEnvelopes = board != null && activeEnvelopes(board).isNotEmpty;
  if (!hasEnvelopes && choice == null) {
    return null;
  }
  final String? id = hasEnvelopes
      ? effectiveEnvelopeId(
          board,
          categoryId: categoryId,
          picked: picked,
          envelopeId: envelopeId,
        )
      : null;
  return TransactionCashEnvelopeInput(
    envelope: !hasEnvelopes
        ? const CashEnvelopeChoice(mode: CashEnvelopeChoiceMode.defaultValue)
        : id == null
        ? const CashEnvelopeChoice(mode: CashEnvelopeChoiceMode.unassigned)
        : CashEnvelopeChoice(
            mode: CashEnvelopeChoiceMode.envelope,
            envelopeId: id,
          ),
    cover: choice?.cover,
    allowNegative: (choice?.allowNegative ?? false) ? true : null,
  );
}

/// "Saved. Groceries now holds ₹40.00." for a create that paid from an
/// envelope, else null.
String? cashEnvelopeSavedMessage(
  BuildContext context,
  WidgetRef ref,
  CreateResult result,
) {
  final TransactionCashEnvelopeDto? paid = result.cashEnvelope;
  if (paid == null) {
    return null;
  }
  final AppLocalizations l10n = context.l10n;
  return l10n.cashDrawerExpenseSaved(
    paid.envelopeName ?? l10n.cashDrawerEnvelopesUnassigned,
    formatMoney(context, ref, paid.envelopeBalance),
  );
}

/// The "Envelope" field of a new cash expense: Unassigned and the active
/// envelopes with what each holds. Nothing when the account has no active
/// envelopes; a visible notice when they cannot be loaded (the server then
/// uses the category's envelope, else Unassigned).
class TransactionEnvelopeField extends ConsumerWidget {
  /// Creates the field for cash account [accountId].
  const TransactionEnvelopeField({
    required this.accountId,
    required this.categoryId,
    required this.picked,
    required this.envelopeId,
    required this.onPicked,
    this.errorText,
    super.key,
  });

  /// The cash account.
  final String accountId;

  /// The expense's category (its envelope is the default).
  final String? categoryId;

  /// Whether the person picked an envelope (else it follows the category).
  final bool picked;

  /// The picked envelope (null: Unassigned).
  final String? envelopeId;

  /// Called with the picked envelope (null: Unassigned).
  final ValueChanged<String?> onPicked;

  /// A server error about the envelope.
  final String? errorText;

  Future<void> _pick(
    BuildContext context,
    WidgetRef ref,
    CashEnvelopeBoardDto board,
    String? selected,
  ) async {
    final AppLocalizations l10n = context.l10n;
    const String unassigned = '';
    final String? chosen = await showOptionSheet<String>(
      context,
      title: l10n.cashDrawerEnvelopeLabel,
      selected: selected ?? unassigned,
      options: <SheetOption<String>>[
        SheetOption<String>(
          value: unassigned,
          label: l10n.cashDrawerEnvelopesUnassigned,
          subtitle: l10n.cashDrawerEnvelopeHolds(
            formatMoney(context, ref, board.unassigned),
          ),
          icon: Icons.inbox_outlined,
        ),
        for (final CashEnvelopeDto e in activeEnvelopes(board))
          SheetOption<String>(
            value: e.id,
            label: e.name,
            subtitle: l10n.cashDrawerEnvelopeHolds(
              formatMoney(context, ref, e.balance),
            ),
            icon: Icons.mail_outline,
          ),
      ],
    );
    if (chosen != null) {
      onPicked(chosen.isEmpty ? null : chosen);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final AsyncValue<CashEnvelopeBoardDto> value = ref.watch(
      cashEnvelopeBoardProvider(accountId),
    );
    final CashEnvelopeBoardDto? board = value.value;
    if (board == null) {
      if (value.hasError && !value.isLoading) {
        return Padding(
          padding: const EdgeInsets.only(bottom: Insets.md),
          child: NoticeBanner(
            tone: NoticeTone.warning,
            title: l10n.cashDrawerTxEnvelopeError,
            message: l10n.cashDrawerTxEnvelopeErrorBody,
            action: OutlinedButton(
              onPressed: () =>
                  ref.invalidate(cashEnvelopeBoardProvider(accountId)),
              child: Text(l10n.actionRetry),
            ),
          ),
        );
      }
      return Padding(
        padding: const EdgeInsets.only(bottom: Insets.md),
        child: CompactLoading(label: l10n.cashDrawerTxEnvelopeLoading),
      );
    }
    if (activeEnvelopes(board).isEmpty) {
      return const SizedBox.shrink();
    }
    final String? selected = effectiveEnvelopeId(
      board,
      categoryId: categoryId,
      picked: picked,
      envelopeId: envelopeId,
    );
    return Padding(
      padding: const EdgeInsets.only(bottom: Insets.md),
      child: SelectorField(
        key: const ValueKey<String>('transaction-envelope'),
        label: l10n.cashDrawerEnvelopeLabel,
        value: envelopeNameOf(l10n, board, selected),
        helperText: l10n.cashDrawerTxEnvelopeHelp,
        errorText: errorText,
        icon: Icons.mail_outline,
        onTap: () => _pick(context, ref, board, selected),
      ),
    );
  }
}

/// The below-zero warning of a new cash expense, in place of the Save
/// button: take the rest from another envelope (or Unassigned), or let the
/// envelope go below zero.
class TransactionEnvelopeWarning extends ConsumerWidget {
  /// Creates the warning.
  const TransactionEnvelopeWarning({
    required this.accountId,
    required this.currency,
    required this.categoryId,
    required this.picked,
    required this.envelopeId,
    required this.warning,
    required this.coverId,
    required this.onCoverChanged,
    required this.onSend,
    super.key,
  });

  /// The cash account.
  final String accountId;

  /// The account's currency (for the amounts of the warning).
  final String currency;

  /// The expense's category.
  final String? categoryId;

  /// Whether the person picked an envelope.
  final bool picked;

  /// The picked envelope.
  final String? envelopeId;

  /// What the envelope holds and what is missing.
  final ({String available, String shortfall}) warning;

  /// The envelope to take the rest from (null: Unassigned).
  final String? coverId;

  /// Picks another envelope to take the rest from.
  final ValueChanged<String?> onCoverChanged;

  /// Sends the expense again with the person's choice.
  final Future<void> Function(NegativeEnvelopeChoice choice) onSend;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AppLocalizations l10n = context.l10n;
    final CashEnvelopeBoardDto? board = ref
        .watch(cashEnvelopeBoardProvider(accountId))
        .value;
    if (board == null) {
      // Without the envelopes there is nothing to take the rest from.
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: <Widget>[
          Semantics(
            liveRegion: true,
            child: NoticeBanner(
              tone: NoticeTone.warning,
              title: l10n.cashDrawerExpenseWarningTitle,
              message: l10n.cashDrawerExpenseWarningBody(
                formatMoney(context, ref, _money(warning.available)),
                formatMoney(context, ref, _money(warning.shortfall)),
              ),
            ),
          ),
          const SizedBox(height: Insets.md),
          SubmitButton(
            kind: SubmitButtonKind.outlined,
            label: l10n.cashDrawerExpenseAllowNegative,
            onPressed: () => onSend((cover: null, allowNegative: true)),
          ),
        ],
      );
    }
    return NegativeEnvelopePanel(
      board: board,
      paidFrom: effectiveEnvelopeId(
        board,
        categoryId: categoryId,
        picked: picked,
        envelopeId: envelopeId,
      ),
      warning: warning,
      title: l10n.cashDrawerExpenseWarningTitle,
      coverId: coverId,
      onCoverChanged: onCoverChanged,
      onCover: () =>
          onSend((cover: coverChoiceOf(coverId), allowNegative: false)),
      onAllowNegative: () => onSend((cover: null, allowNegative: true)),
    );
  }

  /// [amount] in the currency of the account (formatting only).
  Money _money(String amount) =>
      Money(amount: amount, amountMinor: 0, currency: currency);
}

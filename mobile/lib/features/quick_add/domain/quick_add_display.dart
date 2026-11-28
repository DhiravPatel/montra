import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/quick_add/domain/quick_add_codes.dart';
import 'package:montra_mobile/features/transactions/domain/transaction_prefill.dart';

/// Longest template name the API keeps.
const int quickAddNameMax = 40;

/// The list sorts of `GET /quick-add/templates`, in menu order.
const List<String> quickAddSorts = <String>[
  'pinned',
  'most_used',
  'recent',
  'name',
];

/// A sort's name.
String quickAddSortLabel(AppLocalizations l10n, String sort) => switch (sort) {
  'most_used' => l10n.qaddSortMostUsed,
  'recent' => l10n.qaddSortRecent,
  'name' => l10n.qaddSortName,
  _ => l10n.qaddSortPinned,
};

/// A template type's name.
String quickAddTypeLabel(AppLocalizations l10n, QuickAddTemplateType type) =>
    switch (type) {
      QuickAddTemplateType.expense => l10n.txTypeExpense,
      QuickAddTemplateType.income => l10n.txTypeIncome,
      QuickAddTemplateType.transfer => l10n.txTypeTransfer,
      QuickAddTemplateType.unrecognized => l10n.qaddTypeOther,
    };

/// A template type's icon (the same as the type switch of the form).
IconData quickAddTypeIcon(QuickAddTemplateType type) => switch (type) {
  QuickAddTemplateType.expense => Icons.remove_circle_outline,
  QuickAddTemplateType.income => Icons.add_circle_outline,
  QuickAddTemplateType.transfer => Icons.swap_horiz,
  QuickAddTemplateType.unrecognized => Icons.bolt_outlined,
};

/// Why one reference of a template can no longer be used.
String quickAddProblemText(AppLocalizations l10n, QuickAddProblem problem) =>
    switch (problem.code) {
      QuickAddProblemCode.accountInactive =>
        problem.field == QuickAddProblemField.toAccount
            ? l10n.qaddProblemToAccountInactive
            : l10n.qaddProblemAccountInactive,
      QuickAddProblemCode.currencyChanged => l10n.qaddProblemCurrencyChanged,
      QuickAddProblemCode.categoryUnavailable =>
        l10n.qaddProblemCategoryUnavailable,
      QuickAddProblemCode.categoryMismatch => l10n.qaddProblemCategoryMismatch,
      QuickAddProblemCode.merchantUnavailable =>
        l10n.qaddProblemMerchantUnavailable,
      QuickAddProblemCode.paymentMethodUnavailable =>
        l10n.qaddProblemPaymentMethodUnavailable,
      QuickAddProblemCode.tagUnavailable => l10n.qaddProblemTagUnavailable,
      QuickAddProblemCode.unrecognized => l10n.qaddProblemOther,
    };

/// Whether [template] has a problem with [field].
bool quickAddHasProblem(
  QuickAddTemplate template,
  QuickAddProblemField field,
) => template.problems.any((QuickAddProblem p) => p.field == field);

/// Whether a use must ask for the amount sent.
bool quickAddNeedsAmount(QuickAddTemplate template) =>
    template.needsInput.contains(QuickAddTemplateNeedsInputItem.amount);

/// Whether a use must ask for the amount received (a transfer between
/// accounts in different currencies).
bool quickAddNeedsToAmount(QuickAddTemplate template) =>
    template.needsInput.contains(QuickAddTemplateNeedsInputItem.toAmount);

/// Whether [t] can be saved as a template: one of the person's own
/// expenses, incomes or transfer sides.
bool canSaveAsTemplate(TransactionDto t) =>
    t.owned &&
    (t.typeValue == TransactionDtoType.expense ||
        t.typeValue == TransactionDtoType.income ||
        (t.typeValue == TransactionDtoType.transfer && t.transferId != null));

/// [name] cut to the longest template name, on a character boundary.
String quickAddClipName(String name) {
  final String trimmed = name.trim().replaceAll(RegExp(r'\s+'), ' ');
  final Characters chars = trimmed.characters;
  return chars.length <= quickAddNameMax
      ? trimmed
      : chars.take(quickAddNameMax).toString().trimRight();
}

/// The valid parts of an expense or income template as a new transaction's
/// starting values: the account unless it is archived or closed, the amount
/// unless the account's currency changed, and the category, merchant,
/// payment method and tags the API still lists (it leaves out the ones
/// that can no longer be used).
TransactionPrefill quickAddTransactionPrefill(QuickAddTemplate t) {
  final bool accountGone = t.problems.any(
    (QuickAddProblem p) =>
        p.field == QuickAddProblemField.account &&
        p.code == QuickAddProblemCode.accountInactive,
  );
  final bool currencyChanged = t.problems.any(
    (QuickAddProblem p) => p.code == QuickAddProblemCode.currencyChanged,
  );
  return TransactionPrefill(
    accountId: accountGone ? null : t.account.id,
    amount: currencyChanged ? null : t.amount?.amount,
    category: t.category,
    merchant: t.merchant,
    paymentMethodId: t.paymentMethod?.id,
    tags: t.tags,
    description: t.description,
    notes: t.notes,
  );
}

/// The valid parts of a transfer template as a new transfer's starting
/// values.
TransferPrefill quickAddTransferPrefill(QuickAddTemplate t) {
  final bool fromGone = t.problems.any(
    (QuickAddProblem p) =>
        p.field == QuickAddProblemField.account &&
        p.code == QuickAddProblemCode.accountInactive,
  );
  final bool toGone = quickAddHasProblem(t, QuickAddProblemField.toAccount);
  final bool currencyChanged = t.problems.any(
    (QuickAddProblem p) => p.code == QuickAddProblemCode.currencyChanged,
  );
  return TransferPrefill(
    fromAccountId: fromGone ? null : t.account.id,
    toAccountId: toGone ? null : t.toAccount?.id,
    amount: currencyChanged ? null : t.amount?.amount,
    description: t.description,
    notes: t.notes,
  );
}

/// Field problems of a failed write by body member (`name`, `account_id`,
/// `amount`, …), in the user's language.
Map<String, String> quickAddFieldErrors(AppLocalizations l10n, Object error) {
  final Map<String, String> out = <String, String>{};
  if (error is! ApiException) {
    return out;
  }
  for (final Detail d in error.details) {
    final String? field = ApiException.bodyFieldOf(d.field);
    if (field != null && !out.containsKey(field)) {
      out[field] = quickAddScreenDetail(l10n, d) ?? detailMessage(l10n, d);
    }
  }
  return out;
}

/// An error on a Quick Add screen in the user's language: Quick Add's own
/// wording for its codes, else the shared text. A stale version says it
/// changed elsewhere (the screens reload); a template that is gone or not
/// the person's says so.
String quickAddErrorText(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    if (error.code == ErrorObjectCode.versionConflict) {
      return l10n.qaddErrChangedElsewhere;
    }
    if (error.code == ErrorObjectCode.notFound) {
      return l10n.qaddErrNotFound;
    }
    for (final Detail d in error.details) {
      final String? text = quickAddScreenDetail(l10n, d);
      if (text != null) {
        return text;
      }
    }
  }
  return describeError(l10n, error);
}

/// Whether a failed use may be retried with the same `Idempotency-Key`:
/// the device could not tell whether the server recorded it.
bool quickAddRetryable(Object error) =>
    error is ApiException &&
    (error.kind == ApiErrorKind.network ||
        error.kind == ApiErrorKind.timeout ||
        error.code == ErrorObjectCode.idempotencyInProgress);

import 'package:flutter/foundation.dart';
import 'package:montra_mobile/core/api/generated/models.dart';

/// Starting values for a new expense or income, passed as the route's
/// `extra` (Quick Add's "Open in the full form"). Only the parts given are
/// applied; everything else starts as on an empty form. Nothing is saved
/// until the person presses Save.
@immutable
class TransactionPrefill {
  /// Creates the prefill.
  const TransactionPrefill({
    this.accountId,
    this.amount,
    this.category,
    this.merchant,
    this.merchantName,
    this.paymentMethodId,
    this.tags = const <TagRef>[],
    this.description,
    this.notes,
  });

  /// One of the person's active accounts.
  final String? accountId;

  /// A plain decimal in the account's currency.
  final String? amount;

  /// An active category that fits the type.
  final CategoryRef? category;

  /// An existing merchant.
  final MerchantRef? merchant;

  /// A merchant by name when no existing one is given (a shopping list's
  /// store): matched to the person's merchants or created when saved.
  final String? merchantName;

  /// An active payment method.
  final String? paymentMethodId;

  /// Existing tags.
  final List<TagRef> tags;

  /// Description.
  final String? description;

  /// Notes.
  final String? notes;
}

/// Starting values for a new transfer, passed as the route's `extra`.
@immutable
class TransferPrefill {
  /// Creates the prefill.
  const TransferPrefill({
    this.fromAccountId,
    this.toAccountId,
    this.amount,
    this.description,
    this.notes,
  });

  /// The source account.
  final String? fromAccountId;

  /// The destination account.
  final String? toAccountId;

  /// The amount sent, a plain decimal in the source account's currency.
  final String? amount;

  /// Description.
  final String? description;

  /// Notes.
  final String? notes;
}

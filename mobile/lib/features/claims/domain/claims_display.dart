import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/features/claims/domain/claims_codes.dart';

export 'package:montra_mobile/features/claims/domain/claims_codes.dart'
    show claimDetailMessage;

/// The list views of `GET /claims` and their labels.
enum ClaimsView {
  /// Drafts.
  open('open'),

  /// Submitted and approved (waiting for money).
  submitted('submitted'),

  /// Paid and closed.
  paid('paid'),

  /// Cancelled.
  cancelled('cancelled');

  const ClaimsView(this.json);

  /// Wire value.
  final String json;

  /// Localized tab label.
  String label(AppLocalizations l10n) => switch (this) {
    ClaimsView.open => l10n.claimsTabOpen,
    ClaimsView.submitted => l10n.claimsTabSubmitted,
    ClaimsView.paid => l10n.claimsTabPaid,
    ClaimsView.cancelled => l10n.claimsTabCancelled,
  };
}

/// A claim status label from its wire value.
String claimStatusLabel(AppLocalizations l10n, String status) =>
    switch (status) {
      'draft' => l10n.claimsStatusDraft,
      'submitted' => l10n.claimsStatusSubmitted,
      'approved' => l10n.claimsStatusApproved,
      'paid' => l10n.claimsStatusPaid,
      'closed' => l10n.claimsStatusClosed,
      'cancelled' => l10n.claimsStatusCancelled,
      _ => status,
    };

/// A timeline step label (every kind has its own words).
String claimEventLabel(AppLocalizations l10n, ClaimEventDtoKind kind) =>
    switch (kind) {
      ClaimEventDtoKind.created => l10n.claimsEventCreated,
      ClaimEventDtoKind.edited => l10n.claimsEventEdited,
      ClaimEventDtoKind.itemAdded => l10n.claimsEventItemAdded,
      ClaimEventDtoKind.itemRemoved => l10n.claimsEventItemRemoved,
      ClaimEventDtoKind.submitted => l10n.claimsEventSubmitted,
      ClaimEventDtoKind.approved => l10n.claimsEventApproved,
      ClaimEventDtoKind.paymentRecorded => l10n.claimsEventPaymentRecorded,
      ClaimEventDtoKind.paymentRemoved => l10n.claimsEventPaymentRemoved,
      ClaimEventDtoKind.paid => l10n.claimsEventPaid,
      ClaimEventDtoKind.closed => l10n.claimsEventClosed,
      ClaimEventDtoKind.cancelled => l10n.claimsEventCancelled,
      ClaimEventDtoKind.packCreated => l10n.claimsEventPackCreated,
      ClaimEventDtoKind.reminderSent => l10n.claimsEventReminderSent,
      ClaimEventDtoKind.unrecognized => l10n.claimsEventOther,
    };

/// A claim pack part's label (the parts the person ticked).
String claimPackPartLabel(AppLocalizations l10n, String part) => switch (part) {
  'receipts' => l10n.claimsPartReceipts,
  'categories' => l10n.claimsPartCategories,
  'descriptions' => l10n.claimsPartDescriptions,
  'notes' => l10n.claimsPartNotes,
  'csv' => l10n.claimsPartCsv,
  _ => part,
};

/// The detail codes of Reimbursement Claims with their own wording.
const List<String> claimDetailCodes = <String>[
  ...claimGlobalDetailCodes,
  ...claimSharedDetailCodes,
];

/// One message for a failed claims action.
String claimsError(AppLocalizations l10n, Object error) {
  if (error is ApiException && !error.isThrottled) {
    if (error.code == ErrorObjectCode.versionConflict) {
      return l10n.versionConflictReloaded;
    }
    for (final Detail d in error.details) {
      final String? m = claimDetailMessage(l10n, d);
      if (m != null) {
        return m;
      }
    }
  }
  return describeError(l10n, error);
}

final RegExp _rate = RegExp(r'^(\d{1,15})(?:\.(\d{1,12}))?$');

/// Whether [text] is an exchange rate the server accepts: a positive
/// decimal (up to 15 digits and 12 decimals), for example `83.25`.
bool isValidClaimRate(String text) {
  final Match? m = _rate.firstMatch(text.trim());
  if (m == null) {
    return false;
  }
  return '${m.group(1)}${m.group(2) ?? ''}'.replaceAll('0', '').isNotEmpty;
}

(BigInt, int)? _decimal(String text) {
  final Match? m = RegExp(r'^(-?)(\d+)(?:\.(\d+))?$').firstMatch(text.trim());
  if (m == null) {
    return null;
  }
  final String fraction = m.group(3) ?? '';
  final BigInt value = BigInt.parse('${m.group(2)}$fraction');
  return (m.group(1) == '-' ? -value : value, fraction.length);
}

/// [amount] (an exact decimal string) × [rate] in the claim currency with
/// [exponent] decimals, rounded half away from zero like the server
/// (claimcalc); null when either is not a decimal. A preview only: the
/// server decides.
String? previewClaimAmount(String amount, String rate, int exponent) {
  final (BigInt, int)? a = _decimal(amount);
  final (BigInt, int)? r = _decimal(rate);
  if (a == null || r == null || !isValidClaimRate(rate)) {
    return null;
  }
  final BigInt product = a.$1 * r.$1;
  final int scale = a.$2 + r.$2;
  BigInt scaled;
  if (scale <= exponent) {
    scaled = product * BigInt.from(10).pow(exponent - scale);
  } else {
    final BigInt divisor = BigInt.from(10).pow(scale - exponent);
    final BigInt abs = product.abs();
    BigInt q = abs ~/ divisor;
    if ((abs % divisor) * BigInt.two >= divisor) {
      q += BigInt.one;
    }
    scaled = product.isNegative ? -q : q;
  }
  final bool negative = scaled.isNegative;
  final String digits = scaled.abs().toString().padLeft(exponent + 1, '0');
  final String body = exponent == 0
      ? digits
      : '${digits.substring(0, digits.length - exponent)}.'
            '${digits.substring(digits.length - exponent)}';
  return negative ? '-$body' : body;
}

/// The currencies other than [claimCurrency] among [expenses], sorted:
/// each needs one exchange rate.
List<String> foreignCurrencies(
  Iterable<ReimbursableExpenseDto> expenses,
  String claimCurrency,
) => <String>{
  for (final ReimbursableExpenseDto e in expenses)
    if (e.amount.currency != claimCurrency) e.amount.currency,
}.toList()..sort();

/// The claim the builder sends. By hand, [chosen] are the ticked
/// expenses; with a [range] the server adds every unclaimed expense of the
/// payer dated in it (and [chosen] are the previewed ones, for their
/// currencies). One rate per foreign currency goes in `fx_rates` (claim
/// currency per one unit of that currency); only rates of currencies in
/// use are sent.
ClaimInput buildClaimInput({
  required String title,
  required String currency,
  required String? payerId,
  required String? payerName,
  required List<ReimbursableExpenseDto> chosen,
  required Map<String, String> rates,
  ClaimRangeInput? range,
  String? periodFrom,
  String? periodTo,
  String? reference,
  String? notes,
}) {
  String? blank(String? s) => s == null || s.trim().isEmpty ? null : s.trim();
  final List<ClaimFXRateInput> fx = <ClaimFXRateInput>[
    for (final String c in foreignCurrencies(chosen, currency))
      if (blank(rates[c]) case final String rate)
        ClaimFXRateInput(currency: c, rate: rate),
  ];
  return ClaimInput(
    title: title.trim(),
    currency: currency,
    payerId: payerId,
    payerName: blank(payerName),
    periodFrom: blank(periodFrom),
    periodTo: blank(periodTo),
    referenceLabel: blank(reference),
    notes: blank(notes),
    range: range,
    items: range != null || chosen.isEmpty
        ? null
        : <ClaimItemInput>[
            for (final ReimbursableExpenseDto e in chosen)
              ClaimItemInput(transactionId: e.transactionId),
          ],
    fxRates: fx.isEmpty ? null : fx,
  );
}

/// The expenses [buildClaimItemsInput] sends to a draft: by hand, [chosen]
/// are the ticked expenses; with a [range] the server adds every unclaimed
/// expense of the payer dated in it ([chosen] are the previewed ones, for
/// their currencies). One rate per foreign currency, as in the builder.
ClaimItemsInput buildClaimItemsInput({
  required int version,
  required String currency,
  required List<ReimbursableExpenseDto> chosen,
  required Map<String, String> rates,
  ClaimRangeInput? range,
}) {
  final List<ClaimFXRateInput> fx = <ClaimFXRateInput>[
    for (final String c in foreignCurrencies(chosen, currency))
      if (rates[c]?.trim() case final String rate when rate.isNotEmpty)
        ClaimFXRateInput(currency: c, rate: rate),
  ];
  return ClaimItemsInput(
    version: version,
    range: range,
    items: range != null || chosen.isEmpty
        ? null
        : <ClaimItemInput>[
            for (final ReimbursableExpenseDto e in chosen)
              ClaimItemInput(transactionId: e.transactionId),
          ],
    fxRates: fx.isEmpty ? null : fx,
  );
}

/// Whether [claim]'s payer and currency can still change: a draft without
/// expenses (else the server answers `claim_has_items`).
bool claimPayerEditable(ClaimDto claim) =>
    claim.status == ClaimDtoStatus.draft && claim.items.isEmpty;

/// The edit of [claim] to send: only what changed, with the version shown.
/// Text is trimmed (an emptied note or reference clears it); clearing both
/// period dates sends `clear_period`, an emptied single date `""`. The
/// payer ([payerId], or a new [payerName]) and [currency] are sent only
/// when [claimPayerEditable]. Null when nothing changed.
ClaimPatch? buildClaimPatch(
  ClaimDto claim, {
  required String title,
  required String notes,
  required String reference,
  required String? periodFrom,
  required String? periodTo,
  String? payerId,
  String? payerName,
  String? currency,
}) {
  String? changed(String value, String? was) {
    final String v = value.trim();
    return v == (was ?? '') ? null : v;
  }

  final bool periodChanged =
      periodFrom != claim.periodFrom || periodTo != claim.periodTo;
  final bool clearPeriod =
      periodChanged && periodFrom == null && periodTo == null;
  final bool payerOpen = claimPayerEditable(claim);
  final String? newName = payerName?.trim();
  final String? newPayerId =
      payerOpen && (newName == null || newName.isEmpty) && payerId != null
      ? (payerId == claim.payerId ? null : payerId)
      : null;
  final String? newPayerName =
      payerOpen && newName != null && newName.isNotEmpty ? newName : null;
  final String? newCurrency = payerOpen && currency != null
      ? changed(currency.toUpperCase(), claim.currency)
      : null;
  final ClaimPatch patch = ClaimPatch(
    version: claim.version,
    title: changed(title, claim.title),
    notes: changed(notes, claim.notes),
    referenceLabel: changed(reference, claim.referenceLabel),
    clearPeriod: clearPeriod ? true : null,
    periodFrom: periodChanged && !clearPeriod && periodFrom != claim.periodFrom
        ? periodFrom ?? ''
        : null,
    periodTo: periodChanged && !clearPeriod && periodTo != claim.periodTo
        ? periodTo ?? ''
        : null,
    payerId: newPayerId,
    payerName: newPayerName,
    currency: newCurrency,
  );
  return patch.toJson().length == 1 ? null : patch;
}

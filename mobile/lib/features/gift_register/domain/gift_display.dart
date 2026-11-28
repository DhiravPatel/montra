import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';

/// Event types in the order the app offers them (wire values).
const List<String> giftEventTypes = <String>[
  'wedding',
  'engagement',
  'housewarming',
  'birthday',
  'festival',
  'naming_ceremony',
  'condolence',
  'other',
];

/// Relations a family card can have (wire values).
const List<String> giftRelations = <String>[
  'close_family',
  'relative',
  'friend',
  'colleague',
  'neighbour',
  'other',
];

/// Suggestion rules (wire values).
const List<String> giftRuleKinds = <String>[
  'match_last',
  'last_plus_percent',
  'relation_table',
  'average',
];

/// Name of an event type.
String giftEventTypeLabel(AppLocalizations l10n, String type) => switch (type) {
  'wedding' => l10n.giftTypeWedding,
  'engagement' => l10n.giftTypeEngagement,
  'housewarming' => l10n.giftTypeHousewarming,
  'birthday' => l10n.giftTypeBirthday,
  'festival' => l10n.giftTypeFestival,
  'naming_ceremony' => l10n.giftTypeNamingCeremony,
  'condolence' => l10n.giftTypeCondolence,
  _ => l10n.giftTypeOther,
};

/// Decorative icon of an event type. Condolence events keep a quiet style:
/// never a celebratory icon.
IconData giftEventTypeIcon(String type) => switch (type) {
  'wedding' => Icons.favorite_outline,
  'engagement' => Icons.diamond_outlined,
  'housewarming' => Icons.home_outlined,
  'birthday' => Icons.cake_outlined,
  'festival' => Icons.celebration_outlined,
  'naming_ceremony' => Icons.child_care_outlined,
  'condolence' => Icons.event_note_outlined,
  _ => Icons.event_outlined,
};

/// Whether [type] uses the quiet style (condolence).
bool giftQuiet(String type) => type == 'condolence';

/// Name of a relation.
String giftRelationLabel(AppLocalizations l10n, String relation) =>
    switch (relation) {
      'close_family' => l10n.giftRelationCloseFamily,
      'relative' => l10n.giftRelationRelative,
      'friend' => l10n.giftRelationFriend,
      'colleague' => l10n.giftRelationColleague,
      'neighbour' => l10n.giftRelationNeighbour,
      _ => l10n.giftRelationOther,
    };

/// Name of a suggestion rule.
String giftRuleLabel(AppLocalizations l10n, String kind, {int percent = 0}) =>
    switch (kind) {
      'match_last' => l10n.giftRuleMatchLast,
      'last_plus_percent' => l10n.giftRuleLastPlusPercent(percent),
      'relation_table' => l10n.giftRuleRelationTable,
      'average' => l10n.giftRuleAverage,
      _ => kind.replaceAll('_', ' '),
    };

/// A rule in words, with shagun rounding when it is on ("What they last
/// gave + 10 %, shagun rounding").
String giftRuleText(AppLocalizations l10n, GiftRule rule) {
  final String label = giftRuleLabel(
    l10n,
    rule.kind.json,
    percent: rule.percent,
  );
  return rule.shagunRounding ? l10n.giftRuleWithRounding(label) : label;
}

/// "Ours" or "theirs" in words.
String giftSideLabel(AppLocalizations l10n, String side) =>
    side == 'ours' ? l10n.giftSideOurs : l10n.giftSideTheirs;

/// Given or received in words.
String giftDirectionLabel(AppLocalizations l10n, String direction) =>
    direction == 'given' ? l10n.giftDirectionGiven : l10n.giftDirectionReceived;

/// Who added an entry: "Added by you", "Added by Asha" or "Added by a
/// former editor".
String giftAddedByText(AppLocalizations l10n, GiftAddedBy by) =>
    switch (by.kind) {
      GiftAddedByKind.you => l10n.giftAddedByYou,
      GiftAddedByKind.formerEditor ||
      GiftAddedByKind.unrecognized => l10n.giftAddedByFormer,
      GiftAddedByKind.owner || GiftAddedByKind.coEditor => l10n.giftAddedByName(
        by.displayName ?? l10n.giftSomeoneElse,
      ),
    };

/// The "Voided" mark of a gift entered by mistake, with its reason when
/// one was given.
String giftVoidedText(AppLocalizations l10n, Gift gift) {
  final String? reason = gift.voidReason?.trim();
  return reason == null || reason.isEmpty
      ? l10n.giftVoided
      : l10n.giftVoidedReason(reason);
}

/// Whether the Things I Own item this gift records can be opened: the item
/// belongs to whoever added the gift, so only their own entries link to it.
bool giftOwnedItemVisible(Gift gift) =>
    gift.ownedItemId != null && gift.addedBy.kind == GiftAddedByKind.you;

/// A season alert's state in words: active, snoozed until a time, or
/// dismissed.
String giftSeasonAlertStatusText(
  AppLocalizations l10n,
  GiftSeasonAlert alert,
  String locale,
) {
  final DateTime? until = alert.snoozedUntil;
  return switch (alert.status) {
    GiftSeasonAlertStatus.snoozed when until != null =>
      l10n.budgetAlertSnoozedUntil(
        formatDateTime(until.toLocal(), locale: locale),
      ),
    GiftSeasonAlertStatus.snoozed => l10n.budgetAlertStatusSnoozed,
    GiftSeasonAlertStatus.dismissed => l10n.budgetAlertStatusDismissed,
    GiftSeasonAlertStatus.active ||
    GiftSeasonAlertStatus.unrecognized => l10n.budgetAlertStatusActive,
  };
}

/// An amount, marked "estimated" for items.
String giftAmountText(
  AppLocalizations l10n,
  Money amount, {
  required bool estimated,
  required String locale,
}) {
  final String text = formatMoneyText(amount, locale);
  return estimated ? l10n.giftEstimatedAmount(text) : text;
}

/// Why there is no suggestion, in words.
String giftSuggestionReason(AppLocalizations l10n, String? code) =>
    switch (code) {
      'suggestions_off' => l10n.giftSuggestionOff,
      'no_relation' => l10n.giftSuggestionNoRelation,
      'no_relation_amount' => l10n.giftSuggestionNoRelationAmount,
      'no_family' => l10n.giftSuggestionNoFamily,
      _ => l10n.giftSuggestionNoHistory,
    };

/// One step of "Why this number", localized from its code and fields (the
/// server's English text when the code is unknown).
String giftStepText(
  AppLocalizations l10n,
  GiftSuggestionStep step,
  String locale,
) {
  String m(Money? x) => x == null ? '' : formatMoneyText(x, locale);
  return switch (step.code) {
    GiftSuggestionStepCode.lastReceived =>
      step.eventTitle == null
          ? l10n.giftStepLastReceived(m(step.amount), step.date ?? '')
          : l10n.giftStepLastReceivedAt(
              m(step.amount),
              step.eventTitle!,
              step.date ?? '',
            ),
    GiftSuggestionStepCode.percentAdded => l10n.giftStepPercent(
      step.percent ?? 0,
      m(step.amount),
    ),
    GiftSuggestionStepCode.average => l10n.giftStepAverage(
      step.count ?? 0,
      m(step.sum),
      m(step.amount),
    ),
    GiftSuggestionStepCode.relationAmount => l10n.giftStepRelation(
      giftRelationLabel(l10n, step.relation?.json ?? ''),
      m(step.amount),
    ),
    GiftSuggestionStepCode.noHistory => l10n.giftStepNoHistory,
    GiftSuggestionStepCode.shagunRounding => l10n.giftStepRounding(
      m(step.from),
      m(step.roundedTo),
      m(step.amount),
    ),
    GiftSuggestionStepCode.result => l10n.giftStepResult(m(step.amount)),
    GiftSuggestionStepCode.unrecognized => step.text,
  };
}

/// A Gift Register failure in words: coded rules first, then the generic
/// description.
String giftError(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    for (final Detail d in error.details) {
      final String? text = switch (d.code) {
        'co_editor_must_be_friend' => l10n.giftErrCoEditorFriend,
        'co_editor_exists' => l10n.giftErrCoEditorExists,
        'co_editor_invitation_pending' => l10n.giftErrInvitationPending,
        'invitation_not_pending' => l10n.giftErrInvitationAnswered,
        'gift_voided' => l10n.giftErrGiftVoided,
        'gift_not_voided' => l10n.giftErrGiftNotVoided,
        'family_has_gifts' => l10n.giftErrFamilyHasGifts,
        'event_has_gifts' => l10n.giftErrEventHasGifts,
        'envelope_number_taken' => switch (d.params?['envelope_number']) {
          final String n when n.isNotEmpty => l10n.giftErrEnvelopeTaken(n),
          _ => l10n.giftErrEnvelopeNumberTaken,
        },
        'count_deposited' => l10n.giftErrDeposited,
        'count_first' => l10n.giftErrCountFirst,
        'deposit_total_mismatch' => l10n.giftErrDepositMismatch(
          d.params?['counted'] ?? '',
          d.params?['splits'] ?? '',
        ),
        'nothing_to_deposit' => l10n.giftErrNothingToDeposit,
        'event_not_ours' => l10n.giftErrNotOurs,
        'event_is_ours' => l10n.giftErrIsOurs,
        'owner_cannot_leave' => l10n.giftErrOwnerLeave,
        'gift_transaction_type' => l10n.giftErrTransactionType,
        'gift_currency_mismatch' => l10n.giftErrCurrencyMismatch,
        'transaction_already_linked' => l10n.giftErrTransactionLinked,
        'record_limit_reached' => l10n.giftErrLimit(d.params?['limit'] ?? ''),
        'pdf_too_large' => l10n.giftErrPdfTooLarge,
        _ => null,
      };
      if (text != null) {
        return text;
      }
    }
    if (error.code == ErrorObjectCode.notFound) {
      return l10n.giftNotFoundBody;
    }
  }
  return describeError(l10n, error);
}

/// Whether [error] is the "not found" answer for anything outside the
/// user's registers.
bool giftNotFound(Object? error) =>
    error is ApiException && error.code == ErrorObjectCode.notFound;

/// Whether [error] is a stale edit: the record changed elsewhere (by the
/// co-editor, say) since it was shown, so it is read again.
bool giftStale(Object? error) =>
    error is ApiException && error.code == ErrorObjectCode.versionConflict;

/// Whether [error] carries the coded rule [code] (`details[].code`).
bool giftHasCode(Object? error, String code) =>
    error is ApiException && error.details.any((Detail d) => d.code == code);

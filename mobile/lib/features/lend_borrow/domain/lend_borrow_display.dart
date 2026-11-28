import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';

/// The tabs of the Lend & Borrow home screen.
enum LendBorrowTab {
  /// Open money records (drafts, waiting and open), `tab=money`.
  money('money'),

  /// Things lent or borrowed that are still out.
  things('things'),

  /// Settled, forgiven and declined money records and closed item loans.
  settled('settled');

  const LendBorrowTab(this.wire);

  /// The `tab` query value of the home route.
  final String wire;

  /// The tab for [wire], or [money].
  static LendBorrowTab of(String? wire) {
    for (final LendBorrowTab t in values) {
      if (t.wire == wire) {
        return t;
      }
    }
    return money;
  }
}

/// The other person's name as the user sees it. The server sends no
/// display text of its own: `party_kind` says what to show ("Deleted
/// member" once their account is gone, "Montra member" when their name is
/// hidden), and the name comes only when it is `named`.
String personName(AppLocalizations l10n, LendBorrowPersonRef person) =>
    partyName(l10n, person.partyKind.json, person.name);

/// Who did a timeline entry, as with [personName].
String timelineActorName(
  AppLocalizations l10n,
  LendBorrowTimelineEntryDto entry,
) => entry.actorIsMe
    ? l10n.lbYou
    : partyName(l10n, entry.actorKind.json, entry.actorName);

/// The display text for a party kind (`named`, `deleted`, `montra_user`)
/// and the name sent with it.
String partyName(AppLocalizations l10n, String kind, String? name) =>
    switch (kind) {
      'deleted' => l10n.lbDeletedMember,
      'named' when name != null && name.isNotEmpty => name,
      _ => l10n.lbMontraMember,
    };

/// Text, tone and icon of an IOU status (wire value).
(String, StatusTone, IconData) iouStatusLabel(
  AppLocalizations l10n,
  String status,
) => switch (status) {
  'draft' => (l10n.lbStatusDraft, StatusTone.neutral, Icons.edit_note),
  'pending_confirmation' => (
    l10n.lbStatusPending,
    StatusTone.caution,
    Icons.hourglass_top,
  ),
  'open' => (l10n.lbStatusOpen, StatusTone.neutral, Icons.radio_button_checked),
  'settled' => (l10n.lbStatusSettled, StatusTone.positive, Icons.check_circle),
  'declined' => (l10n.lbStatusDeclined, StatusTone.neutral, Icons.block),
  'forgiven' => (
    l10n.lbStatusForgiven,
    StatusTone.positive,
    Icons.volunteer_activism_outlined,
  ),
  _ => (l10n.lbStatusUnknown, StatusTone.neutral, Icons.help_outline),
};

/// "Owed to you" for the lender, "You owe" for the borrower.
String roleLabel(AppLocalizations l10n, {required bool lender}) =>
    lender ? l10n.lbRoleLender : l10n.lbRoleBorrower;

/// "Private record" or "Shared with them".
String visibilityLabel(AppLocalizations l10n, {required bool shared}) =>
    shared ? l10n.lbVisibilityShared : l10n.lbVisibilityPrivate;

/// What waits for the user's answer on an IOU (`waiting_for_me` values).
String waitingLabel(AppLocalizations l10n, String what) => switch (what) {
  'confirm' => l10n.lbWaitingConfirm,
  'review_change' => l10n.lbWaitingReviewChange,
  'confirm_repayment' => l10n.lbWaitingConfirmRepayment,
  'resolve_transfer' => l10n.lbWaitingResolveTransfer,
  _ => l10n.lbWaitingOther,
};

/// Where an IOU came from, when not entered by hand.
String? originLabel(AppLocalizations l10n, String origin) => switch (origin) {
  'group_conversion' => l10n.lbOriginGroup,
  'item_compensation' => l10n.lbOriginItem,
  _ => null,
};

/// Text, tone and icon of an item loan's status.
(String, StatusTone, IconData) itemStatusLabel(
  AppLocalizations l10n,
  ItemLoanDto item,
) => switch (item.status) {
  ItemLoanDtoStatus.lent =>
    item.myRole == ItemLoanDtoMyRole.lender
        ? (l10n.lbItemStatusLentOut, StatusTone.neutral, Icons.outbox_outlined)
        : (l10n.lbItemStatusWithYou, StatusTone.neutral, Icons.inbox_outlined),
  ItemLoanDtoStatus.returned => (
    l10n.lbItemStatusReturned,
    StatusTone.positive,
    Icons.assignment_return_outlined,
  ),
  ItemLoanDtoStatus.closedWithNote => (
    l10n.lbItemStatusClosed,
    StatusTone.caution,
    Icons.report_outlined,
  ),
  ItemLoanDtoStatus.givenAway => (
    l10n.lbItemStatusGivenAway,
    StatusTone.neutral,
    Icons.redeem_outlined,
  ),
  ItemLoanDtoStatus.unrecognized => (
    l10n.lbStatusUnknown,
    StatusTone.neutral,
    Icons.help_outline,
  ),
};

/// Whether the other person confirmed a shared item loan, from the user's
/// side; null when no confirmation is needed (a private record). The
/// person who did not record it confirms: the borrower that they have it,
/// or, when the borrower recorded it, the lender that they lent it.
String? acknowledgementLabel(AppLocalizations l10n, ItemLoanDto item) {
  final bool lender = item.myRole == ItemLoanDtoMyRole.lender;
  final bool mine = item.owned;
  return switch (item.acknowledgement) {
    ItemLoanDtoAcknowledgement.pending => switch ((mine, lender)) {
      (true, true) => l10n.lbAckPendingLender,
      (true, false) => l10n.lbAckPendingOwnerBorrower,
      (false, false) => l10n.lbAckPendingBorrower,
      (false, true) => l10n.lbAckPendingConfirmLent,
    },
    ItemLoanDtoAcknowledgement.confirmed => switch ((mine, lender)) {
      (true, true) => l10n.lbAckConfirmed,
      (true, false) => l10n.lbAckConfirmedByLender,
      (false, _) => l10n.lbAckConfirmedByYou,
    },
    ItemLoanDtoAcknowledgement.declined => switch ((mine, lender)) {
      (true, true) => l10n.lbAckDeclinedLender,
      (true, false) => l10n.lbAckDeclinedOwnerBorrower,
      (false, false) => l10n.lbAckDeclinedBorrower,
      (false, true) => l10n.lbAckDeclinedNotLent,
    },
    _ => null,
  };
}

/// The words of the confirm and "it is wrong" buttons, the decline dialog
/// and the results, for the person who answers a shared item loan: the
/// borrower ("I have it") or, for a record the borrower made, the lender
/// ("I lent it").
({
  String confirm,
  String decline,
  String declineTitle,
  String declineBody,
  String confirmedDone,
  String declinedDone,
})
acknowledgeWords(AppLocalizations l10n, ItemLoanDto item) =>
    item.myRole == ItemLoanDtoMyRole.lender
    ? (
        confirm: l10n.lbAckConfirmLent,
        decline: l10n.lbAckDeclineLent,
        declineTitle: l10n.lbAckDeclineLentTitle,
        declineBody: l10n.lbAckDeclineLentBody,
        confirmedDone: l10n.lbAckConfirmedDone,
        declinedDone: l10n.lbAckDeclinedLentDone,
      )
    : (
        confirm: l10n.lbAckConfirm,
        decline: l10n.lbAckDecline,
        declineTitle: l10n.lbAckDeclineTitle,
        declineBody: l10n.lbAckDeclineBody,
        confirmedDone: l10n.lbAckConfirmedDone,
        declinedDone: l10n.lbAckDeclinedDone,
      );

/// An item loan proposal's status in words.
String itemProposalStatusLabel(
  AppLocalizations l10n,
  ItemLoanProposalDtoStatus status,
) => switch (status) {
  ItemLoanProposalDtoStatus.pending => l10n.lbProposalPending,
  ItemLoanProposalDtoStatus.accepted => l10n.lbProposalAccepted,
  ItemLoanProposalDtoStatus.rejected => l10n.lbProposalRejected,
  ItemLoanProposalDtoStatus.withdrawn => l10n.lbProposalWithdrawn,
  ItemLoanProposalDtoStatus.unrecognized => l10n.lbStatusUnknown,
};

/// What an item loan proposal changes, one line each.
List<String> itemChangeLines(
  AppLocalizations l10n,
  ItemLoanProposalChanges c,
  String locale,
) => <String>[
  if (c.itemName case final String n) l10n.lbChangeItemName(n),
  if (c.photoFileId != null) l10n.lbChangeNewPhoto,
  if (c.removePhoto) l10n.lbChangeNoPhoto,
  if (c.conditionNote case final String n) l10n.lbChangeConditionNote(n),
  if (c.clearConditionNote) l10n.lbChangeNoConditionNote,
  if (c.dueBackOn case final String d)
    l10n.lbChangeDueBack(LocalDates.display(d, locale: locale)),
  if (c.clearDueBackOn) l10n.lbChangeNoDueBack,
];

/// The condition words (`good`, `fair`, `worn`).
String conditionLabel(AppLocalizations l10n, String condition) =>
    switch (condition) {
      'good' => l10n.lbConditionGood,
      'fair' => l10n.lbConditionFair,
      'worn' => l10n.lbConditionWorn,
      _ => condition.replaceAll('_', ' '),
    };

/// `lost` or `damaged`.
String closeOutcomeLabel(AppLocalizations l10n, String outcome) =>
    switch (outcome) {
      'lost' => l10n.lbOutcomeLost,
      'damaged' => l10n.lbOutcomeDamaged,
      _ => outcome.replaceAll('_', ' '),
    };

/// A timeline entry's kind in words.
String timelineLabel(AppLocalizations l10n, String kind) => switch (kind) {
  'created' => l10n.lbEvCreated,
  'sent' => l10n.lbEvSent,
  'confirmed' => l10n.lbEvConfirmed,
  'declined' => l10n.lbEvDeclined,
  'made_private' => l10n.lbEvMadePrivate,
  'terms_edited' => l10n.lbEvTermsEdited,
  'details_edited' => l10n.lbEvDetailsEdited,
  'account_linked' => l10n.lbEvAccountLinked,
  'change_proposed' => l10n.lbEvChangeProposed,
  'change_accepted' => l10n.lbEvChangeAccepted,
  'change_rejected' => l10n.lbEvChangeRejected,
  'change_withdrawn' => l10n.lbEvChangeWithdrawn,
  'repayment_reported' => l10n.lbEvRepaymentReported,
  'repayment_confirmed' => l10n.lbEvRepaymentConfirmed,
  'repayment_rejected' => l10n.lbEvRepaymentRejected,
  'settled' => l10n.lbEvSettled,
  'forgiven' => l10n.lbEvForgiven,
  'reminder_sent' => l10n.lbEvReminderSent,
  'reminders_muted' => l10n.lbEvRemindersMuted,
  'reminders_unmuted' => l10n.lbEvRemindersUnmuted,
  'converted_from_group' => l10n.lbEvConvertedFromGroup,
  'acknowledged' => l10n.lbEvAcknowledged,
  'acknowledgement_declined' => l10n.lbEvAcknowledgementDeclined,
  'returned' => l10n.lbEvReturned,
  'closed_with_note' => l10n.lbEvClosedWithNote,
  'compensation_requested' => l10n.lbEvCompensationRequested,
  'given_away' => l10n.lbEvGivenAway,
  'conversion_cancelled' => l10n.lbEvConversionCancelled,
  'declined_transfer_voided' => l10n.lbEvDeclinedTransferVoided,
  'declined_transfer_kept' => l10n.lbEvDeclinedTransferKept,
  _ => l10n.lbEvUpdated,
};

/// Decorative icon of a timeline entry.
IconData timelineIcon(String kind) => switch (kind) {
  'created' => Icons.add_circle_outline,
  'sent' => Icons.send_outlined,
  'confirmed' || 'acknowledged' => Icons.verified_outlined,
  'declined' || 'acknowledgement_declined' => Icons.block,
  'made_private' => Icons.lock_outline,
  'terms_edited' || 'details_edited' => Icons.edit_outlined,
  'account_linked' => Icons.account_balance_wallet_outlined,
  'change_proposed' ||
  'change_accepted' ||
  'change_rejected' ||
  'change_withdrawn' => Icons.compare_arrows,
  'repayment_reported' ||
  'repayment_confirmed' ||
  'repayment_rejected' => Icons.payments_outlined,
  'settled' => Icons.check_circle_outline,
  'forgiven' => Icons.volunteer_activism_outlined,
  'reminder_sent' => Icons.notifications_outlined,
  'reminders_muted' => Icons.notifications_off_outlined,
  'reminders_unmuted' => Icons.notifications_active_outlined,
  'converted_from_group' => Icons.groups_outlined,
  'returned' => Icons.assignment_return_outlined,
  'closed_with_note' || 'compensation_requested' => Icons.report_outlined,
  'given_away' => Icons.redeem_outlined,
  'conversion_cancelled' => Icons.groups_outlined,
  'declined_transfer_voided' ||
  'declined_transfer_kept' => Icons.account_balance_wallet_outlined,
  _ => Icons.history,
};

/// A detail warning (`warnings[]`) in words.
String warningLabel(AppLocalizations l10n, String warning) => switch (warning) {
  'linked_transaction_voided' => l10n.lbWarnLinkedVoided,
  'read_only' => l10n.lbWarnReadOnly,
  'counterpart_deleted' => l10n.lbWarnCounterpartDeleted,
  'declined_transfer_open' => l10n.lbWarnDeclinedTransferOpen,
  _ => warning.replaceAll('_', ' '),
};

/// A yearly rate in basis points as a percent number (1200 → "12",
/// 1250 → "12.5", 5 → "0.05"); exact, never rounded.
String ratePercent(int bp) {
  final bool negative = bp < 0;
  final int v = bp.abs();
  final int whole = v ~/ 100;
  final int frac = v % 100;
  String text = '$whole';
  if (frac != 0) {
    text += '.${frac.toString().padLeft(2, '0')}';
    text = text.replaceFirst(RegExp(r'0+$'), '');
  }
  return negative ? '-$text' : text;
}

/// A typed percent (`12`, `12.5`, `0.05`) as basis points, or null when it
/// is not a number with at most two decimals. Accepts `,` as the decimal
/// separator.
int? percentToBp(String text) {
  final String t = text.trim().replaceAll(',', '.').replaceAll('%', '').trim();
  final RegExpMatch? m = RegExp(r'^(\d{1,4})(?:\.(\d{1,2}))?$').firstMatch(t);
  if (m == null) {
    return null;
  }
  final int whole = int.parse(m.group(1)!);
  final String frac = (m.group(2) ?? '').padRight(2, '0');
  return whole * 100 + int.parse(frac);
}

/// [value] (a decimal string, possibly signed) divided by 10^[places],
/// exactly, as a decimal string with at least [minDecimals] decimals and
/// no trailing zeros beyond them. Used to show exact interest, kept by the
/// server to 6 decimals of a minor unit, in the currency's own units.
String shiftDecimal(String value, int places, {int minDecimals = 0}) {
  String v = value.trim();
  bool negative = false;
  if (v.startsWith('-')) {
    negative = true;
    v = v.substring(1);
  } else if (v.startsWith('+')) {
    v = v.substring(1);
  }
  final List<String> parts = v.split('.');
  final String intPart = parts.first.isEmpty ? '0' : parts.first;
  final String fracPart = parts.length > 1 ? parts[1] : '';
  final String digits = intPart.padLeft(places + 1, '0') + fracPart;
  final int point = intPart.padLeft(places + 1, '0').length - places;
  String whole = digits.substring(0, point).replaceFirst(RegExp('^0+'), '');
  if (whole.isEmpty) {
    whole = '0';
  }
  String frac = digits.substring(point).replaceFirst(RegExp(r'0+$'), '');
  if (frac.length < minDecimals) {
    frac = frac.padRight(minDecimals, '0');
  }
  final bool zero = whole == '0' && frac.replaceAll('0', '').isEmpty;
  final String text = frac.isEmpty ? whole : '$whole.$frac';
  return negative && !zero ? '-$text' : text;
}

/// The user-facing message for a failed Lend & Borrow request: the fair
/// use limit says which records it counts; everything else as elsewhere.
String lendBorrowError(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    for (final Detail d in error.details) {
      if (d.code == 'record_limit_reached') {
        final String limit = d.params?['limit'] ?? '';
        switch (d.params?['resource']) {
          case 'ious':
            return l10n.lbErrLimitIous(limit);
          case 'item_loans':
            return l10n.lbErrLimitItems(limit);
        }
      }
    }
  }
  return describeError(l10n, error);
}

/// [error] mapped onto a form with [fieldMap]; the fair-use limit is told
/// in Lend & Borrow's own words.
ServerFormErrors lendBorrowFormErrors(
  AppLocalizations l10n,
  Object error, {
  required Map<String, String> fieldMap,
}) {
  final ServerFormErrors mapped = ServerFormErrors.from(
    l10n,
    error,
    fieldMap: fieldMap,
  );
  final bool limit =
      error is ApiException &&
      error.details.any((Detail d) => d.code == 'record_limit_reached');
  return limit
      ? ServerFormErrors(
          general: lendBorrowError(l10n, error),
          requestId: mapped.requestId,
        )
      : mapped;
}

import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';

// Think Twice (docs/PENDING_FEATURE.md §4): words, tones and rules the
// screens share. Every figure comes from the server; nothing here adds
// amounts or converts currencies.

/// A tab of the Think Twice list (also its `tab` query value).
enum ThinkTwiceTab {
  /// The wait is still running (soonest end first).
  waiting('waiting'),

  /// The wait has ended: ready to decide.
  decide('decide'),

  /// Bought (and reviewed).
  bought('bought'),

  /// Skipped (counted as Kept).
  skipped('skipped');

  const ThinkTwiceTab(this.wire);

  /// The `tab` query value.
  final String wire;

  /// The tab for [wire], or null.
  static ThinkTwiceTab? of(String? wire) {
    for (final ThinkTwiceTab tab in values) {
      if (tab.wire == wire) {
        return tab;
      }
    }
    return null;
  }
}

/// Name of a list tab.
String thinkTwiceTabLabel(AppLocalizations l10n, ThinkTwiceTab tab) =>
    switch (tab) {
      ThinkTwiceTab.waiting => l10n.ttTabWaiting,
      ThinkTwiceTab.decide => l10n.ttTabDecide,
      ThinkTwiceTab.bought => l10n.ttTabBought,
      ThinkTwiceTab.skipped => l10n.ttTabSkipped,
    };

/// An item's status (`WishlistItem.status` and `WishlistItemDetail.status`
/// carry the same values in two generated enums).
enum ThinkTwiceStatus {
  /// The wait is running.
  waiting('waiting'),

  /// The wait has ended.
  readyToDecide('ready_to_decide'),

  /// Bought; the regret check is pending.
  bought('bought'),

  /// Skipped: counted as Kept.
  skipped('skipped'),

  /// Bought and the regret check answered.
  reviewed('reviewed'),

  /// Removed: counts nowhere.
  removed('removed'),

  /// A status this app version does not know.
  unknown('');

  const ThinkTwiceStatus(this.wire);

  /// The wire value.
  final String wire;

  /// The status for [wire] ([unknown] when not known).
  static ThinkTwiceStatus of(String wire) {
    for (final ThinkTwiceStatus s in values) {
      if (s != unknown && s.wire == wire) {
        return s;
      }
    }
    return unknown;
  }

  /// Whether the item is still open (waiting or ready to decide): it can
  /// be edited, removed, re-timed and shown to a buddy.
  bool get isOpen => this == waiting || this == readyToDecide;

  /// Whether the item was bought (reviewed included).
  bool get isBought => this == bought || this == reviewed;
}

/// Name of a status.
String thinkTwiceStatusLabel(AppLocalizations l10n, ThinkTwiceStatus s) =>
    switch (s) {
      ThinkTwiceStatus.waiting => l10n.ttStatusWaiting,
      ThinkTwiceStatus.readyToDecide => l10n.ttStatusReady,
      ThinkTwiceStatus.bought => l10n.ttStatusBought,
      ThinkTwiceStatus.skipped => l10n.ttStatusSkipped,
      ThinkTwiceStatus.reviewed => l10n.ttStatusReviewed,
      ThinkTwiceStatus.removed => l10n.ttStatusRemoved,
      ThinkTwiceStatus.unknown => l10n.ttStatusUnknown,
    };

/// Tone of a status label (always shown with its words and an icon).
StatusTone thinkTwiceStatusTone(ThinkTwiceStatus s) => switch (s) {
  ThinkTwiceStatus.readyToDecide => StatusTone.caution,
  ThinkTwiceStatus.skipped => StatusTone.positive,
  _ => StatusTone.neutral,
};

/// Icon of a status.
IconData thinkTwiceStatusIcon(ThinkTwiceStatus s) => switch (s) {
  ThinkTwiceStatus.waiting => Icons.hourglass_top_outlined,
  ThinkTwiceStatus.readyToDecide => Icons.how_to_vote_outlined,
  ThinkTwiceStatus.bought => Icons.shopping_bag_outlined,
  ThinkTwiceStatus.skipped => Icons.savings_outlined,
  ThinkTwiceStatus.reviewed => Icons.rate_review_outlined,
  ThinkTwiceStatus.removed => Icons.delete_outline,
  ThinkTwiceStatus.unknown => Icons.help_outline,
};

/// Longest wait the server accepts (one year), in hours.
const int maxWaitHours = 8760;

/// Quick choices for a wait, in hours: 1, 3, 7, 14, 30 and 90 days.
const List<int> waitPresetHours = <int>[24, 72, 168, 336, 720, 2160];

/// Regret-check delays the server accepts, in days.
const List<int> regretCheckDayChoices = <int>[7, 30, 90];

/// A wait in words: whole days as days ("7 days"), otherwise hours.
String waitText(AppLocalizations l10n, int hours) =>
    hours >= 24 && hours % 24 == 0
    ? l10n.ttWaitDays(hours ~/ 24)
    : l10n.ttWaitHours(hours);

/// A wait as an adjective ("7-day", "30-hour"), for "You set a 7-day
/// wait".
String waitAdjectiveText(AppLocalizations l10n, int hours) =>
    hours >= 24 && hours % 24 == 0
    ? l10n.ttWaitDaysAdj(hours ~/ 24)
    : l10n.ttWaitHoursAdj(hours);

/// Time left until [end] in words ("2 d 5 h", "3 h 10 min", "12 min"), or
/// null once it has passed.
String? timeLeftText(AppLocalizations l10n, DateTime end, DateTime now) {
  final Duration left = end.difference(now);
  if (left <= Duration.zero) {
    return null;
  }
  final int minutes = (left.inSeconds / 60).ceil();
  final int days = minutes ~/ (24 * 60);
  final int hours = (minutes % (24 * 60)) ~/ 60;
  final int mins = minutes % 60;
  if (days > 0) {
    return l10n.ttDurationDaysHours(days, hours);
  }
  if (hours > 0) {
    return l10n.ttDurationHoursMinutes(hours, mins);
  }
  return l10n.ttDurationMinutes(mins);
}

/// [money] without its sign (a price change is shown with an arrow).
Money absoluteMoney(Money money) => Money(
  amount: money.amount.startsWith('-')
      ? money.amount.substring(1)
      : money.amount,
  amountMinor: money.amountMinor.abs(),
  currency: money.currency,
);

/// A basis-points share as a whole percentage ("25 %" style digits only;
/// the words around it are localized).
String percentOfBp(int bp) {
  final int whole = (bp / 100).round();
  return '$whole%';
}

/// Localized text for a Think Twice coded error detail, or null when the
/// code is not one of this feature's.
String? thinkTwiceDetailMessage(AppLocalizations l10n, Detail detail) {
  final Map<String, String> p = detail.params ?? const <String, String>{};
  return switch (detail.code) {
    'wait_required_no_rate' => l10n.ttErrNoRate,
    'shorter_wait_needs_confirmation' => l10n.ttErrShorterWait,
    'record_limit_reached' when p['limit'] != null => l10n.ttErrLimit(
      p['limit']!,
    ),
    'impulse_needs_confirmation' => l10n.ttErrImpulse,
    'goal_currency_mismatch' when p['currency'] != null =>
      l10n.ttErrGoalCurrency(p['currency']!),
    'already_planned' => l10n.ttErrAlreadyPlanned,
    'buddy_must_be_friend' => l10n.ttErrBuddyFriend,
    'buddy_account_deleted' => l10n.ttErrBuddyDeleted,
    'buddy_already_asked' => l10n.ttErrBuddyAsked,
    'transaction_already_linked' => l10n.ttErrTxLinked,
    'not_linked' => l10n.ttErrNotLinked,
    'already_linked' => l10n.ttErrAlreadyLinked,
    'invalid_status_transition' => l10n.ttErrStatus(
      thinkTwiceStatusLabel(l10n, ThinkTwiceStatus.of(p['from'] ?? '')),
    ),
    _ => null,
  };
}

/// [describeError] with the Think Twice codes localized.
String thinkTwiceError(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    for (final Detail d in error.details) {
      if (thinkTwiceDetailMessage(l10n, d) case final String text) {
        return text;
      }
    }
  }
  return describeError(l10n, error);
}

/// The first coded detail of [error] with [code], or null.
Detail? errorDetail(Object error, String code) {
  if (error is! ApiException) {
    return null;
  }
  for (final Detail d in error.details) {
    if (d.code == code) {
      return d;
    }
  }
  return null;
}

/// Name of a regret-check answer.
String reviewAnswerLabel(AppLocalizations l10n, String answer) =>
    switch (answer) {
      'worth_it' => l10n.ttReviewWorthIt,
      'meh' => l10n.ttReviewMeh,
      'regret' => l10n.ttReviewRegret,
      _ => answer.replaceAll('_', ' '),
    };

/// A buddy's answer in words (with its thumb).
String buddyAnswerLabel(AppLocalizations l10n, String answer) =>
    switch (answer) {
      'yes' => l10n.ttBuddyYesLabel,
      'no' => l10n.ttBuddyNoLabel,
      _ => answer,
    };

/// What to call the buddy (the owner's view): their name only when the
/// server sends one (`named`), "Deleted member" once their account is gone,
/// otherwise "Montra member".
String buddyPartyName(
  AppLocalizations l10n,
  WishlistBuddyPartyKind kind,
  String? name,
) => switch (kind) {
  WishlistBuddyPartyKind.named when name != null && name.isNotEmpty => name,
  WishlistBuddyPartyKind.deleted => l10n.ttPartyDeleted,
  WishlistBuddyPartyKind.named ||
  WishlistBuddyPartyKind.montraUser ||
  WishlistBuddyPartyKind.unrecognized => l10n.ttPartyMontraMember,
};

/// What to call the person who asked (the buddy's view), as
/// [buddyPartyName].
String ownerPartyName(
  AppLocalizations l10n,
  WishlistBuddyRequestOwnerPartyKind kind,
  String? name,
) => switch (kind) {
  WishlistBuddyRequestOwnerPartyKind.named
      when name != null && name.isNotEmpty =>
    name,
  WishlistBuddyRequestOwnerPartyKind.deleted => l10n.ttPartyDeleted,
  WishlistBuddyRequestOwnerPartyKind.named ||
  WishlistBuddyRequestOwnerPartyKind.montraUser ||
  WishlistBuddyRequestOwnerPartyKind.unrecognized => l10n.ttPartyMontraMember,
};

/// The decision the buddy sees while it is shared (the owner's view), or
/// null for a value newer than this client (never shown raw).
String? sharedDecisionLabel(
  AppLocalizations l10n,
  WishlistBuddySharedDecision? decision,
) => switch (decision) {
  WishlistBuddySharedDecision.waiting => l10n.ttSharedDecisionWaiting,
  WishlistBuddySharedDecision.bought => l10n.ttSharedDecisionBought,
  WishlistBuddySharedDecision.skipped => l10n.ttSharedDecisionSkipped,
  WishlistBuddySharedDecision.unrecognized || null => null,
};

/// The owner's shared decision (the buddy's view), or null when it is not
/// shared (or newer than this client).
String? buddyRequestDecisionLabel(
  AppLocalizations l10n,
  WishlistBuddyRequestDecision? decision,
) => switch (decision) {
  WishlistBuddyRequestDecision.waiting => l10n.ttSharedDecisionWaiting,
  WishlistBuddyRequestDecision.bought => l10n.ttSharedDecisionBought,
  WishlistBuddyRequestDecision.skipped => l10n.ttSharedDecisionSkipped,
  WishlistBuddyRequestDecision.unrecognized || null => null,
};

/// Why an expense looks like the purchase.
String matchReasonLabel(
  AppLocalizations l10n,
  WishlistPurchaseMatchReasonCodesItem code,
) => switch (code) {
  WishlistPurchaseMatchReasonCodesItem.amountWithin10Percent =>
    l10n.ttMatchAmount,
  WishlistPurchaseMatchReasonCodesItem.sameCategory => l10n.ttMatchCategory,
  WishlistPurchaseMatchReasonCodesItem.merchantMatches => l10n.ttMatchMerchant,
  WishlistPurchaseMatchReasonCodesItem.within14Days => l10n.ttMatchWithin14,
  WishlistPurchaseMatchReasonCodesItem.unrecognized => l10n.ttMatchOther,
};

/// A budget pace in words (the Budgets screen's wording).
String budgetPaceText(AppLocalizations l10n, String pace) => switch (pace) {
  'under_pace' => l10n.budgetPaceUnder,
  'on_track' => l10n.budgetPaceOnTrack,
  'ahead_of_pace' => l10n.budgetPaceAhead,
  'over_budget' => l10n.budgetPaceOver,
  _ => l10n.budgetPaceUnknown,
};

/// Tone of a budget pace.
StatusTone budgetPaceToneOf(String pace) => switch (pace) {
  'under_pace' || 'on_track' => StatusTone.positive,
  'ahead_of_pace' || 'over_budget' => StatusTone.caution,
  _ => StatusTone.neutral,
};

/// The kind of a bill or payment due before the next income.
String upcomingKindLabel(AppLocalizations l10n, WishlistUpcomingItemKind k) =>
    switch (k) {
      WishlistUpcomingItemKind.recurring => l10n.calendarKindRecurring,
      WishlistUpcomingItemKind.bill => l10n.calendarKindBill,
      WishlistUpcomingItemKind.subscriptionRenewal => l10n.calendarKindRenewal,
      WishlistUpcomingItemKind.trialEnd => l10n.calendarKindTrialEnd,
      WishlistUpcomingItemKind.unrecognized => l10n.calendarKindOther,
    };

/// Where an exchange rate came from, in words.
String rateSourceLabel(AppLocalizations l10n, RateSource source) =>
    switch (source) {
      RateSource.manual => l10n.ttRateSourceManual,
      RateSource.ecb => l10n.ttRateSourceEcb,
      RateSource.provider => l10n.ttRateSourceProvider,
      RateSource.unrecognized => l10n.ttRateSourceOther,
    };

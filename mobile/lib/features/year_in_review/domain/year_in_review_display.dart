import 'package:intl/intl.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';

/// Whether [key] is a period key the API accepts: `2025` (calendar year),
/// `FY2025` (April 2025 to March 2026) or `2025-10` (a month).
bool isYearReviewPeriodKey(String key) =>
    RegExp(r'^(\d{4}|FY\d{4}|\d{4}-(0[1-9]|1[0-2]))$').hasMatch(key);

/// A period's name in the app language, from its kind, year and month
/// (the server's English `label` only for a kind this app does not know).
String yearReviewPeriodLabel(
  AppLocalizations l10n,
  YearReviewPeriod period,
  String locale,
) => switch (period.kind) {
  YearReviewPeriodKind.calendarYear => '${period.year}',
  YearReviewPeriodKind.financialYear => l10n.yirFy(
    '${period.year}-${((period.year + 1) % 100).toString().padLeft(2, '0')}',
  ),
  YearReviewPeriodKind.month when period.month != null => _monthName(
    period.year,
    period.month!,
    locale,
  ),
  _ => period.label,
};

/// [yearReviewPeriodLabel], with "(so far)" while the period is running.
String yearReviewPeriodTitle(
  AppLocalizations l10n,
  YearReviewPeriod period,
  String locale,
) {
  final String label = yearReviewPeriodLabel(l10n, period, locale);
  return period.complete ? label : l10n.yirSoFar(label);
}

/// A `YYYY-MM` month as `October 2025` in the app language; the value
/// unchanged when it is not a month.
String yearReviewMonthLabel(String value, String locale) {
  final Match? m = RegExp(r'^(\d{4})-(\d{2})$').firstMatch(value);
  final int? month = m == null ? null : int.tryParse(m.group(2)!);
  if (m == null || month == null || month < 1 || month > 12) {
    return value;
  }
  return _monthName(int.parse(m.group(1)!), month, locale);
}

String _monthName(int year, int month, String locale) {
  try {
    return DateFormat.yMMMM(locale).format(DateTime(year, month));
  } on Object {
    return '$year-${month.toString().padLeft(2, '0')}';
  }
}

/// A percentage from basis points (`2300` → `23%`, `2345` → `23.45%`).
String yearReviewPercent(int bp, String locale) {
  final int digits = bp % 100 == 0 ? 0 : (bp % 10 == 0 ? 1 : 2);
  try {
    return NumberFormat.decimalPercentPattern(
      locale: locale.replaceAll('-', '_'),
      decimalDigits: digits,
    ).format(bp / 10000);
  } on Object {
    return '${(bp / 100).toStringAsFixed(digits)}%';
  }
}

/// A section's heading.
String yearReviewSectionTitle(
  AppLocalizations l10n,
  YearReviewRecapSectionsItem section,
) => switch (section) {
  YearReviewRecapSectionsItem.money => l10n.yirSecMoney,
  YearReviewRecapSectionsItem.topCategories => l10n.yirSecTopCategories,
  YearReviewRecapSectionsItem.topMerchants => l10n.yirSecTopMerchants,
  YearReviewRecapSectionsItem.months => l10n.yirSecMonths,
  YearReviewRecapSectionsItem.noSpend => l10n.yirSecNoSpend,
  YearReviewRecapSectionsItem.subscriptions => l10n.yirSecSubscriptions,
  YearReviewRecapSectionsItem.goals => l10n.yirSecGoals,
  YearReviewRecapSectionsItem.thinkTwice => l10n.yirSecThinkTwice,
  YearReviewRecapSectionsItem.groups => l10n.yirSecGroups,
  YearReviewRecapSectionsItem.cashDrawer => l10n.yirSecCashDrawer,
  YearReviewRecapSectionsItem.loanInterest => l10n.yirSecLoanInterest,
  YearReviewRecapSectionsItem.cardInterest => l10n.yirSecCardInterest,
  YearReviewRecapSectionsItem.netWorth => l10n.yirSecNetWorth,
  YearReviewRecapSectionsItem.reimbursements => l10n.yirSecReimbursements,
  YearReviewRecapSectionsItem.unrecognized => section.json,
};

/// The visible sections this app can draw, in the server's story order.
/// A section not listed by the server is hidden (never drawn as zero);
/// one from a newer server, or listed without anything to show, is
/// skipped.
List<YearReviewRecapSectionsItem> yearReviewVisibleSections(
  YearReviewRecap recap,
) => <YearReviewRecapSectionsItem>[
  for (final YearReviewRecapSectionsItem s in recap.sections)
    if (_hasData(recap, s)) s,
];

bool _hasData(YearReviewRecap r, YearReviewRecapSectionsItem section) =>
    switch (section) {
      YearReviewRecapSectionsItem.money => r.money.isNotEmpty,
      YearReviewRecapSectionsItem.topCategories => r.topCategories.isNotEmpty,
      YearReviewRecapSectionsItem.topMerchants => r.topMerchants.isNotEmpty,
      YearReviewRecapSectionsItem.months => r.months.isNotEmpty,
      YearReviewRecapSectionsItem.noSpend => (r.noSpend?.days ?? 0) > 0,
      YearReviewRecapSectionsItem.subscriptions =>
        (r.subscriptions?.cost.isNotEmpty ?? false) ||
            (r.subscriptions?.cancelled ?? 0) > 0,
      YearReviewRecapSectionsItem.goals => (r.goals?.count ?? 0) > 0,
      YearReviewRecapSectionsItem.thinkTwice => r.thinkTwice != null,
      YearReviewRecapSectionsItem.groups =>
        (r.groups?.expensesSplit ?? 0) > 0 || (r.groups?.settleUps ?? 0) > 0,
      YearReviewRecapSectionsItem.cashDrawer =>
        r.cashDrawer?.unexplained.isNotEmpty ?? false,
      YearReviewRecapSectionsItem.loanInterest =>
        r.loanInterest?.paid.isNotEmpty ?? false,
      YearReviewRecapSectionsItem.cardInterest =>
        r.cardInterest?.paid.isNotEmpty ?? false,
      YearReviewRecapSectionsItem.netWorth =>
        r.netWorth?.currencies.isNotEmpty ?? false,
      YearReviewRecapSectionsItem.reimbursements => r.reimbursements != null,
      YearReviewRecapSectionsItem.unrecognized => false,
    };

/// A figure's name (the "How we counted" button's label names it).
String yearReviewFigureName(
  AppLocalizations l10n,
  YearReviewExplanationFigure figure,
) => switch (figure) {
  YearReviewExplanationFigure.moneyIn => l10n.yirFigMoneyIn,
  YearReviewExplanationFigure.moneyOut => l10n.yirFigMoneyOut,
  YearReviewExplanationFigure.savingsRate => l10n.yirFigSavingsRate,
  YearReviewExplanationFigure.topCategories => l10n.yirFigTopCategories,
  YearReviewExplanationFigure.topMerchants => l10n.yirFigTopMerchants,
  YearReviewExplanationFigure.biggestMonth => l10n.yirFigBiggestMonth,
  YearReviewExplanationFigure.quietestMonth => l10n.yirFigQuietestMonth,
  YearReviewExplanationFigure.noSpendDays => l10n.yirFigNoSpendDays,
  YearReviewExplanationFigure.longestStreak => l10n.yirFigLongestStreak,
  YearReviewExplanationFigure.subscriptionCost => l10n.yirFigSubscriptionCost,
  YearReviewExplanationFigure.subscriptionsCancelled =>
    l10n.yirFigSubscriptionsCancelled,
  YearReviewExplanationFigure.goalsReached => l10n.yirFigGoalsReached,
  YearReviewExplanationFigure.kept => l10n.yirFigKept,
  YearReviewExplanationFigure.groupExpenses => l10n.yirFigGroupExpenses,
  YearReviewExplanationFigure.settleUps => l10n.yirFigSettleUps,
  YearReviewExplanationFigure.unexplainedCash => l10n.yirFigUnexplainedCash,
  YearReviewExplanationFigure.loanInterest => l10n.yirFigLoanInterest,
  YearReviewExplanationFigure.cardInterest => l10n.yirFigCardInterest,
  YearReviewExplanationFigure.netWorthChange => l10n.yirFigNetWorthChange,
  YearReviewExplanationFigure.reimbursementsRecovered =>
    l10n.yirFigReimbursementsRecovered,
  YearReviewExplanationFigure.unrecognized => l10n.yirHowWeCounted,
};

/// How a figure is counted, in the app language; [fallback] (the
/// server's English rule) for a figure this app does not know.
String yearReviewFigureRule(
  AppLocalizations l10n,
  YearReviewExplanationFigure figure,
  String fallback,
) => switch (figure) {
  YearReviewExplanationFigure.moneyIn => l10n.yirRuleMoneyIn,
  YearReviewExplanationFigure.moneyOut => l10n.yirRuleMoneyOut,
  YearReviewExplanationFigure.savingsRate => l10n.yirRuleSavingsRate,
  YearReviewExplanationFigure.topCategories => l10n.yirRuleTopCategories,
  YearReviewExplanationFigure.topMerchants => l10n.yirRuleTopMerchants,
  YearReviewExplanationFigure.biggestMonth => l10n.yirRuleBiggestMonth,
  YearReviewExplanationFigure.quietestMonth => l10n.yirRuleQuietestMonth,
  YearReviewExplanationFigure.noSpendDays => l10n.yirRuleNoSpendDays,
  YearReviewExplanationFigure.longestStreak => l10n.yirRuleLongestStreak,
  YearReviewExplanationFigure.subscriptionCost => l10n.yirRuleSubscriptionCost,
  YearReviewExplanationFigure.subscriptionsCancelled =>
    l10n.yirRuleSubscriptionsCancelled,
  YearReviewExplanationFigure.goalsReached => l10n.yirRuleGoalsReached,
  YearReviewExplanationFigure.kept => l10n.yirRuleKept,
  YearReviewExplanationFigure.groupExpenses => l10n.yirRuleGroupExpenses,
  YearReviewExplanationFigure.settleUps => l10n.yirRuleSettleUps,
  YearReviewExplanationFigure.unexplainedCash => l10n.yirRuleUnexplainedCash,
  YearReviewExplanationFigure.loanInterest => l10n.yirRuleLoanInterest,
  YearReviewExplanationFigure.cardInterest => l10n.yirRuleCardInterest,
  YearReviewExplanationFigure.netWorthChange => l10n.yirRuleNetWorthChange,
  YearReviewExplanationFigure.reimbursementsRecovered =>
    l10n.yirRuleReimbursementsRecovered,
  YearReviewExplanationFigure.unrecognized => fallback,
};

/// The server's explanation of [figure] in [recap], or null when the
/// recap does not show that figure.
YearReviewExplanation? yearReviewExplanation(
  YearReviewRecap recap,
  YearReviewExplanationFigure figure,
) => recap.howWeCounted
    .where((YearReviewExplanation e) => e.figure == figure)
    .firstOrNull;

/// The lines of the share card. By default only counts and percentages:
/// no amounts, merchant, category or person names. With [showAmounts]
/// (the person turned it on for this card) money in and out are added,
/// one line per currency (never added together).
List<String> yearReviewShareLines(
  AppLocalizations l10n,
  YearReviewRecap recap, {
  required String locale,
  required bool showAmounts,
  required String Function(Money money) formatMoney,
}) {
  final Set<YearReviewRecapSectionsItem> shown = yearReviewVisibleSections(
    recap,
  ).toSet();
  final List<String> lines = <String>[];
  if (shown.contains(YearReviewRecapSectionsItem.money)) {
    for (final YearReviewMoney m in recap.money) {
      final int? bp = m.savingsRateBp;
      if (bp != null && bp > 0) {
        final String saved = l10n.yirSavingsRate(yearReviewPercent(bp, locale));
        lines.add(recap.money.length > 1 ? '$saved (${m.currency})' : saved);
      }
    }
  }
  final YearReviewNoSpend? noSpend = recap.noSpend;
  if (noSpend != null && shown.contains(YearReviewRecapSectionsItem.noSpend)) {
    if (noSpend.days > 0) {
      lines.add(l10n.yirNoSpendDays(noSpend.days));
    }
    if (noSpend.longestStreak > 0) {
      lines.add(l10n.yirLongestStreak(noSpend.longestStreak));
    }
  }
  final YearReviewCount? goals = recap.goals;
  if (goals != null &&
      goals.count > 0 &&
      shown.contains(YearReviewRecapSectionsItem.goals)) {
    lines.add(l10n.yirGoalsReached(goals.count));
  }
  final YearReviewSubscriptions? subs = recap.subscriptions;
  if (subs != null &&
      subs.cancelled > 0 &&
      shown.contains(YearReviewRecapSectionsItem.subscriptions)) {
    lines.add(l10n.yirSubscriptionsCancelled(subs.cancelled));
  }
  final YearReviewKept? kept = recap.thinkTwice;
  if (kept != null &&
      kept.items > 0 &&
      shown.contains(YearReviewRecapSectionsItem.thinkTwice)) {
    lines.add(l10n.yirItemsSkipped(kept.items));
  }
  final YearReviewGroups? groups = recap.groups;
  if (groups != null && shown.contains(YearReviewRecapSectionsItem.groups)) {
    if (groups.expensesSplit > 0) {
      lines.add(l10n.yirGroupExpenses(groups.expensesSplit));
    }
    if (groups.settleUps > 0) {
      lines.add(l10n.yirSettleUps(groups.settleUps));
    }
  }
  if (showAmounts && shown.contains(YearReviewRecapSectionsItem.money)) {
    for (final YearReviewMoney m in recap.money) {
      lines.add(
        l10n.yirShareMoneyLine(
          m.currency,
          formatMoney(m.moneyIn),
          formatMoney(m.moneyOut),
        ),
      );
    }
  }
  return lines;
}

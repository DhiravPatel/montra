import 'package:intl/intl.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/features/insights/domain/insight_messages.dart';

// Words for the parts of an insight that explain it: the savings estimate
// (`savings`: projection, calculation inputs and steps, assumptions and
// trade-offs), the time-of-year check (`seasonality`) and the records it
// cites (`evidence_refs`). Everything comes from fixed rules on the server;
// the app only puts the server's codes and exact amounts into words. Codes
// this app does not know read as the code itself with spaces, never an
// error.

/// [code] as words (`some_new_code` → `Some new code`), for codes this app
/// does not know yet.
String humanizeInsightCode(String code) {
  final String spaced = code.replaceAll('_', ' ').trim();
  if (spaced.isEmpty) {
    return spaced;
  }
  return spaced[0].toUpperCase() + spaced.substring(1);
}

/// A `YYYY-MM` month as words (`October 2026`) in [locale]; the value
/// itself when it is not a month.
String insightMonthText(String value, String locale) {
  final DateTime? d = LocalDates.parse('$value-01');
  return d == null ? value : DateFormat.yMMMM(locale).format(d);
}

/// What the savings figure claims (`savings.projection`).
String savingsProjectionLabel(AppLocalizations l10n, SavingsDtoProjection p) =>
    switch (p) {
      SavingsDtoProjection.saving => l10n.insightProjectionSaving,
      SavingsDtoProjection.savingUpTo => l10n.insightProjectionSavingUpTo,
      SavingsDtoProjection.cost => l10n.insightProjectionCost,
      SavingsDtoProjection.unrecognized => l10n.insightProjectionOther,
    };

/// How often a recurring payment repeats (`frequency`, with
/// `interval_count` and `interval_unit` for `custom`), or a subscription
/// bills (`billing_frequency`), or a budget period (`budget_period`).
String insightFrequencyText(
  AppLocalizations l10n,
  String frequency, {
  int? intervalCount,
  String? intervalUnit,
}) => switch (frequency) {
  'daily' => l10n.insightFreqDaily,
  'weekly' => l10n.insightFreqWeekly,
  'biweekly' => l10n.insightFreqBiweekly,
  'monthly' => l10n.insightFreqMonthly,
  'bimonthly' => l10n.insightFreqBimonthly,
  'quarterly' => l10n.insightFreqQuarterly,
  'semiannual' => l10n.insightFreqSemiannual,
  'yearly' || 'annual' => l10n.insightFreqYearly,
  'custom' => switch ((intervalUnit, intervalCount)) {
    ('day', final int n) => l10n.insightEveryDays(n),
    ('week', final int n) => l10n.insightEveryWeeks(n),
    ('month', final int n) => l10n.insightEveryMonths(n),
    ('year', final int n) => l10n.insightEveryYears(n),
    _ => l10n.insightFreqCustom,
  },
  _ => humanizeInsightCode(frequency).toLowerCase(),
};

/// The name of a calculation input (`savings.calculation.inputs[].code`).
String savingsInputLabel(AppLocalizations l10n, String code) => switch (code) {
  'subscription_price' => l10n.insightInputSubscriptionPrice,
  'period_overspend' => l10n.insightInputPeriodOverspend,
  'month_total' => l10n.insightInputMonthTotal,
  'usual_month_total' => l10n.insightInputUsualMonthTotal,
  'payment' => l10n.insightInputPayment,
  'previous_payment' => l10n.insightInputPreviousPayment,
  _ => humanizeInsightCode(code),
};

/// What an input is about, from its `params` (name, how often it bills,
/// the period or month, what was spent against the limit); null when it
/// has nothing to add. Amounts are formatted in [numberLocale], dates and
/// months in [locale].
String? savingsInputDetail(
  AppLocalizations l10n,
  SavingsInputDto input, {
  required String locale,
  required String numberLocale,
}) {
  final InsightParams p = InsightParams(input.params);
  final List<String> parts = <String>[
    ?p.text('name'),
    ?p.text('category_name'),
    if (p.text('billing_frequency') case final String f)
      insightFrequencyText(l10n, f),
    if (p.text('month') case final String m) insightMonthText(m, locale),
    if (p.text('period_start') case final String from)
      LocalDates.displayRange(
        from,
        p.text('period_end') ?? from,
        locale: locale,
      )
    else if (p.text('local_date') case final String on)
      LocalDates.display(on, locale: locale),
    if ((p.money('spent'), p.money('limit')) case (
      final Money spent,
      final Money limit,
    ))
      l10n.insightInputSpentOfLimit(
        formatMoneyText(spent, numberLocale),
        formatMoneyText(limit, numberLocale),
      ),
  ];
  return parts.isEmpty ? null : parts.join(' · ');
}

/// The name of a calculation step (`savings.calculation.steps[].code`).
String savingsStepLabel(AppLocalizations l10n, String code) => switch (code) {
  'monthly_equivalent' => l10n.insightStepMonthlyEquivalent,
  'total' => l10n.insightStepTotal,
  'monthly_total' => l10n.insightStepMonthlyTotal,
  'saving' => l10n.insightStepSaving,
  'total_overspend' => l10n.insightStepTotalOverspend,
  'per_period_average' => l10n.insightStepPerPeriodAverage,
  'usual_month' => l10n.insightStepUsualMonth,
  'increase' => l10n.insightStepIncrease,
  'monthly_average' => l10n.insightStepMonthlyAverage,
  _ => humanizeInsightCode(code),
};

/// The name of a step's operation (`op`).
String savingsOpLabel(AppLocalizations l10n, SavingsStepDtoOp op) =>
    switch (op) {
      SavingsStepDtoOp.sum => l10n.insightOpSum,
      SavingsStepDtoOp.subtract => l10n.insightOpSubtract,
      SavingsStepDtoOp.multiplyRatio => l10n.insightOpMultiplyRatio,
      SavingsStepDtoOp.median => l10n.insightOpMedian,
      SavingsStepDtoOp.minimum => l10n.insightOpMinimum,
      SavingsStepDtoOp.unrecognized => l10n.insightOpOther,
    };

/// A step's working without its result (`649.00 + 124.92`,
/// `1,499.00 × 1 ÷ 12`, `median of …`), with the server's operands
/// formatted exactly in [numberLocale]. The result is shown next to it.
String savingsStepExpression(
  AppLocalizations l10n,
  SavingsStepDto step,
  String numberLocale,
) {
  final List<String> values = <String>[
    for (final Money m in step.operands) formatMoneyText(m, numberLocale),
  ];
  final NumberFormat whole = NumberFormat.decimalPattern(numberLocale);
  switch (step.op) {
    case SavingsStepDtoOp.sum:
      return values.join(' + ');
    case SavingsStepDtoOp.subtract:
      return values.join(' − ');
    case SavingsStepDtoOp.multiplyRatio:
      final String base = values.join(' + ');
      final int? n = step.numerator;
      final int? d = step.denominator;
      if (n == null || d == null) {
        return base;
      }
      return '$base × ${whole.format(n)} ÷ ${whole.format(d)}';
    case SavingsStepDtoOp.median:
      return l10n.insightOpMedianOf(values.join(', '));
    case SavingsStepDtoOp.minimum:
      return l10n.insightOpMinimumOf(values.join(', '));
    case SavingsStepDtoOp.unrecognized:
      return values.join(', ');
  }
}

/// One ratio the calculation uses (`base × numerator ÷ denominator`).
String savingsRateExpression(SavingsRateDto rate, String numberLocale) {
  final NumberFormat whole = NumberFormat.decimalPattern(numberLocale);
  return '${formatMoneyText(rate.baseValue, numberLocale)} × '
      '${whole.format(rate.numerator)} ÷ ${whole.format(rate.denominator)}';
}

/// An assumption behind the estimate (`savings.assumptions[]`).
String savingsAssumptionText(AppLocalizations l10n, CodedNoteDto note) {
  final InsightParams p = InsightParams(note.params);
  return switch (note.code) {
        'past_records_only' => l10n.insightAssumePastRecordsOnly,
        'not_guaranteed' => l10n.insightAssumeNotGuaranteed,
        'same_currency_only' => switch (p.text('currency')) {
          final String c => l10n.insightAssumeSameCurrencyOnly(c),
          null => null,
        },
        'monthly_equivalent_from_billing_frequency' =>
          l10n.insightAssumeMonthlyFromBilling,
        'prices_as_recorded' => l10n.insightAssumePricesAsRecorded,
        'no_price_changes' => l10n.insightAssumeNoPriceChanges,
        'trial_counted_at_post_trial_price' =>
          l10n.insightAssumeTrialAtPostTrialPrice,
        'future_periods_like_average' => switch (p.integer('periods')) {
          final int n => l10n.insightAssumeFuturePeriodsLikeAverage(n),
          null => null,
        },
        'monthly_equivalent_from_budget_period' => switch (p.text(
          'budget_period',
        )) {
          final String period => l10n.insightAssumeMonthlyFromBudgetPeriod(
            insightFrequencyText(l10n, period),
          ),
          null => null,
        },
        'spending_kept_within_limit' =>
          l10n.insightAssumeSpendingKeptWithinLimit,
        'overlap_by_category_only' => switch (p.text('category_name')) {
          final String c => l10n.insightAssumeOverlapByCategoryOnly(c),
          null => null,
        },
        'cancel_cheapest_only' => switch (p.text('name')) {
          final String n => l10n.insightAssumeCancelCheapestOnly(n),
          null => null,
        },
        'usual_is_median_of_months' => switch (p.integer('months')) {
          final int n => l10n.insightAssumeUsualIsMedian(n),
          null => null,
        },
        'spending_returns_to_usual' => l10n.insightAssumeSpendingReturnsToUsual,
        'earlier_amount_obtainable' =>
          l10n.insightAssumeEarlierAmountObtainable,
        'increase_continues' => l10n.insightAssumeIncreaseContinues,
        'monthly_equivalent_from_frequency' => switch (p.text('frequency')) {
          final String f => l10n.insightAssumeMonthlyFromFrequency(
            insightFrequencyText(
              l10n,
              f,
              intervalCount: p.integer('interval_count'),
              intervalUnit: p.text('interval_unit'),
            ),
          ),
          null => null,
        },
        'fees_continue_at_average' => switch (p.integer('months')) {
          final int n => l10n.insightAssumeFeesContinueAtAverage(n),
          null => null,
        },
        'fees_avoidable_unknown' => l10n.insightAssumeFeesAvoidableUnknown,
        _ => null,
      } ??
      humanizeInsightCode(note.code);
}

/// A trade-off of acting on the estimate (`savings.trade_offs[]`).
String savingsTradeOffText(
  AppLocalizations l10n,
  CodedNoteDto note, {
  required String locale,
}) {
  final InsightParams p = InsightParams(note.params);
  return switch (note.code) {
    'stops_future_renewals_only' => l10n.insightTradeOffStopsFutureRenewalsOnly,
    'lose_access_to_service' => switch (p.text('name')) {
      final String n => l10n.insightTradeOffLoseAccessNamed(n),
      null => l10n.insightTradeOffLoseAccess,
    },
    'cancellation_fees_unknown' => l10n.insightTradeOffCancellationFeesUnknown,
    'spending_less_means_doing_without' =>
      l10n.insightTradeOffSpendingLessDoingWithout,
    'raising_limit_instead_removes_prompt' =>
      l10n.insightTradeOffRaisingLimitRemovesPrompt,
    'services_may_differ' => l10n.insightTradeOffServicesMayDiffer,
    'shared_plan_unknown' => l10n.insightTradeOffSharedPlanUnknown,
    'one_off_costs_may_explain' => switch (p.text('month')) {
      final String m => l10n.insightTradeOffOneOffCostsMonth(
        insightMonthText(m, locale),
      ),
      null => l10n.insightTradeOffOneOffCosts,
    },
    'switching_provider_effort' => l10n.insightTradeOffSwitchingProviderEffort,
    'lower_plan_fewer_features' => l10n.insightTradeOffLowerPlanFewerFeatures,
    'some_fees_unavoidable' => l10n.insightTradeOffSomeFeesUnavoidable,
    'may_need_balance_or_plan_change' =>
      l10n.insightTradeOffMayNeedBalanceOrPlanChange,
    _ => humanizeInsightCode(note.code),
  };
}

/// The time-of-year check (`seasonality`) as a sentence, with amounts
/// formatted in [numberLocale]. A note missing a value it needs reads as
/// a general "a time-of-year check was made".
String seasonalityText(
  AppLocalizations l10n,
  SeasonalityDto note, {
  required String numberLocale,
}) {
  final InsightParams p = InsightParams(note.params);
  final String? reference = p.money('reference') == null
      ? null
      : formatMoneyText(p.money('reference')!, numberLocale);
  String? tolerance() {
    final String? v = p.text('tolerance_percent');
    final num? n = v == null ? null : num.tryParse(v);
    return n == null ? v : NumberFormat.decimalPattern(numberLocale).format(n);
  }

  return switch (note.code) {
        SeasonalityDtoCode.seasonalPattern when reference != null =>
          l10n.insightSeasonPattern(reference),
        SeasonalityDtoCode.aboveSeasonalPattern
            when reference != null && tolerance() != null =>
          l10n.insightSeasonAbove(reference, tolerance()!),
        SeasonalityDtoCode.noSeasonalPattern => switch (p.integer(
          'years_compared',
        )) {
          final int years => l10n.insightSeasonNone(years),
          null => null,
        },
        SeasonalityDtoCode.seasonalHistoryInsufficient => switch ((
          p.integer('required_months'),
          p.integer('history_months'),
        )) {
          (final int required, final int history) =>
            l10n.insightSeasonInsufficient(required, history),
          _ => null,
        },
        _ => null,
      } ??
      l10n.insightSeasonUnknown;
}

/// The months an earlier time-of-year comparison looked at
/// (`reference_months`, or `reference_month`), as words; null when none.
String? seasonalityReferenceMonths(SeasonalityDto note, String locale) {
  final Object? raw = note.params['reference_months'];
  final List<String> months = <String>[
    if (raw is List<Object?>)
      for (final Object? m in raw)
        if (m is String && m.isNotEmpty) insightMonthText(m, locale),
  ];
  if (months.isEmpty) {
    if (InsightParams(note.params).text('reference_month')
        case final String m) {
      months.add(insightMonthText(m, locale));
    }
  }
  return months.isEmpty ? null : months.join(', ');
}

/// The kind of record an insight cites (`evidence_refs[].type`).
String evidenceRefTypeLabel(AppLocalizations l10n, EvidenceRefDtoType type) =>
    switch (type) {
      EvidenceRefDtoType.transaction => l10n.insightRefTransaction,
      EvidenceRefDtoType.subscription => l10n.insightRefSubscription,
      EvidenceRefDtoType.subscriptionEvent => l10n.insightRefSubscriptionEvent,
      EvidenceRefDtoType.recurringRule => l10n.insightRefRecurringRule,
      EvidenceRefDtoType.recurringOccurrence =>
        l10n.insightRefRecurringOccurrence,
      EvidenceRefDtoType.budget => l10n.insightRefBudget,
      EvidenceRefDtoType.category => l10n.insightRefCategory,
      EvidenceRefDtoType.merchant => l10n.insightRefMerchant,
      EvidenceRefDtoType.account => l10n.insightRefAccount,
      EvidenceRefDtoType.trackedProduct => l10n.insightRefTrackedProduct,
      EvidenceRefDtoType.pricePoint => l10n.insightRefPricePoint,
      EvidenceRefDtoType.unrecognized => l10n.insightRefOther,
    };

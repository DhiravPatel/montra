import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/money_formatter.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/loans/domain/loan_types.dart';

/// The list filters of the Loans screen (the `status` query values).
enum LoansFilter {
  /// Active and paused loans (the default).
  active('active'),

  /// Repaid or foreclosed loans.
  closed('closed'),

  /// Archived loans (kept as records).
  archived('archived'),

  /// Every loan.
  all('all');

  const LoansFilter(this.wire);

  /// The `status` value.
  final String wire;

  /// The filter for [wire], or null.
  static LoansFilter? of(String? wire) {
    for (final LoansFilter f in values) {
      if (f.wire == wire) {
        return f;
      }
    }
    return null;
  }
}

/// Name of a list filter.
String loansFilterLabel(AppLocalizations l10n, LoansFilter f) => switch (f) {
  LoansFilter.active => l10n.loansFilterActive,
  LoansFilter.closed => l10n.loansFilterClosed,
  LoansFilter.archived => l10n.loansFilterArchived,
  LoansFilter.all => l10n.loansFilterAll,
};

/// A loan type (the contract's `loan_type` wire value) in words.
String loanTypeLabel(AppLocalizations l10n, String? type) => switch (type) {
  'home' => l10n.loansTypeHome,
  'car' => l10n.loansTypeCar,
  'two_wheeler' => l10n.loansTypeTwoWheeler,
  'education' => l10n.loansTypeEducation,
  'personal' => l10n.loansTypePersonal,
  'gold' => l10n.loansTypeGold,
  'consumer_durable' => l10n.loansTypeConsumerDurable,
  'no_cost_emi' => l10n.loansTypeNoCostEmi,
  'loan_against_property' => l10n.loansTypeLoanAgainstProperty,
  _ => l10n.loansTypeOther,
};

/// Every loan type with its label, in the form's order.
List<(String, String)> loanTypeOptions(AppLocalizations l10n) =>
    <(String, String)>[
      for (final String t in loanTypes) (t, loanTypeLabel(l10n, t)),
    ];

/// Decorative icon of a loan type (the label carries the meaning).
IconData loanTypeIcon(String? type) => switch (type) {
  'home' || 'loan_against_property' => Icons.house_outlined,
  'car' => Icons.directions_car_outlined,
  'two_wheeler' => Icons.two_wheeler_outlined,
  'education' => Icons.school_outlined,
  'gold' => Icons.diamond_outlined,
  'consumer_durable' || 'no_cost_emi' => Icons.devices_other_outlined,
  _ => Icons.account_balance_outlined,
};

/// A loan state (`active`, `paused`, `closed`, `archived`) in words, with
/// its tone.
(String, StatusTone) loanStateLabel(AppLocalizations l10n, String? state) =>
    switch (state) {
      'active' => (l10n.loansStateActive, StatusTone.neutral),
      'paused' => (l10n.loansStatePaused, StatusTone.caution),
      'closed' => (l10n.loansStateClosed, StatusTone.positive),
      'archived' => (l10n.loansStateArchived, StatusTone.neutral),
      _ => (l10n.loansStateUnknown, StatusTone.neutral),
    };

/// Why a loan closed.
String loanClosedReasonLabel(AppLocalizations l10n, String? reason) =>
    switch (reason) {
      'foreclosed' => l10n.loansClosedForeclosed,
      'repaid' => l10n.loansClosedRepaid,
      _ => l10n.loansStateClosed,
    };

/// An installment status (`upcoming`, `due`, `paid`, `partially_paid`,
/// `overdue`, `skipped`) in words, with its tone and icon (never color
/// alone).
(String, StatusTone, IconData) installmentStatusLabel(
  AppLocalizations l10n,
  String? status,
) => switch (status) {
  'upcoming' => (
    l10n.loansStatusUpcoming,
    StatusTone.neutral,
    Icons.schedule_outlined,
  ),
  'due' => (l10n.loansStatusDue, StatusTone.caution, Icons.event_outlined),
  'paid' => (
    l10n.loansStatusPaid,
    StatusTone.positive,
    Icons.check_circle_outline,
  ),
  'partially_paid' => (
    l10n.loansStatusPartiallyPaid,
    StatusTone.caution,
    Icons.timelapse_outlined,
  ),
  'overdue' => (
    l10n.loansStatusOverdue,
    StatusTone.caution,
    Icons.warning_amber_outlined,
  ),
  'skipped' => (
    l10n.loansStatusSkipped,
    StatusTone.neutral,
    Icons.pause_circle_outline,
  ),
  _ => (l10n.loansStateUnknown, StatusTone.neutral, Icons.help_outline),
};

/// The kind of a schedule row, or null for an ordinary installment.
String? rowKindLabel(AppLocalizations l10n, String? kind) => switch (kind) {
  'final' => l10n.loansRowFinal,
  'moratorium_capitalized' => l10n.loansRowMoratoriumCapitalized,
  'moratorium_interest_paid' => l10n.loansRowMoratoriumInterestPaid,
  'foreclosure' => l10n.loansRowForeclosure,
  _ => null,
};

/// An event kind in words.
String eventKindLabel(AppLocalizations l10n, String? kind) => switch (kind) {
  'prepayment' => l10n.loansEventPrepayment,
  'rate_change' => l10n.loansEventRateChange,
  'moratorium' => l10n.loansEventMoratorium,
  'foreclosure' => l10n.loansEventForeclosure,
  _ => l10n.loansEventOther,
};

/// Decorative icon of an event kind.
IconData eventKindIcon(String? kind) => switch (kind) {
  'prepayment' => Icons.payments_outlined,
  'rate_change' => Icons.percent,
  'moratorium' => Icons.pause_circle_outline,
  'foreclosure' => Icons.lock_outline,
  _ => Icons.event_note_outlined,
};

/// An event mode in words.
String eventModeLabel(AppLocalizations l10n, String? mode) => switch (mode) {
  'reduce_tenure' => l10n.loansModeReduceTenure,
  'reduce_emi' => l10n.loansModeReduceEmi,
  'keep_emi' => l10n.loansModeKeepEmi,
  'change_emi' => l10n.loansModeChangeEmi,
  'extend_tenure' => l10n.loansModeExtendTenure,
  'keep_end_date' => l10n.loansModeKeepEndDate,
  _ => '',
};

/// An event status (`planned`, `recorded`, `voided`) with its tone.
(String, StatusTone) eventStatusLabel(AppLocalizations l10n, String? status) =>
    switch (status) {
      'planned' => (l10n.loansEventStatusPlanned, StatusTone.neutral),
      'recorded' => (l10n.loansEventStatusRecorded, StatusTone.positive),
      'voided' => (l10n.loansEventStatusVoided, StatusTone.neutral),
      _ => (l10n.loansStateUnknown, StatusTone.neutral),
    };

/// A warning of a loan's detail in words.
String loanWarningText(
  AppLocalizations l10n,
  LoanDetailWarningsItem w,
) => switch (w) {
  LoanDetailWarningsItem.unlinkedPastInstallments => l10n.loansWarnUnlinkedPast,
  LoanDetailWarningsItem.accountDiffers => l10n.loansWarnAccountDiffers,
  LoanDetailWarningsItem.lenderFormulaDiffers =>
    l10n.loansWarnLenderFormulaDiffers,
  LoanDetailWarningsItem.lenderPrincipalDiffers =>
    l10n.loansWarnLenderPrincipalDiffers,
  LoanDetailWarningsItem.plannedPrepaymentPassed => l10n.loansWarnPlannedPassed,
  LoanDetailWarningsItem.linkedTransactionVoided => l10n.loansWarnLinkedVoided,
  LoanDetailWarningsItem.unrecognized => l10n.loansWarnOther,
};

/// A timeline entry in words (its params carry numbers and kinds only).
String timelineText(AppLocalizations l10n, LoanTimelineEntry e) {
  final Map<String, Object?> p = e.params;
  String kindOf() => eventKindLabel(l10n, p['kind']?.toString());
  return switch (e.kind) {
    LoanTimelineEntryKind.created => l10n.loansTimelineCreated,
    LoanTimelineEntryKind.termsUpdated =>
      p['schedule_changed'] == true
          ? l10n.loansTimelineTermsUpdatedSchedule
          : l10n.loansTimelineTermsUpdated,
    LoanTimelineEntryKind.eventRecorded => l10n.loansTimelineEventRecorded(
      kindOf(),
    ),
    LoanTimelineEntryKind.eventPlanned => l10n.loansTimelineEventPlanned(
      kindOf(),
    ),
    LoanTimelineEntryKind.eventConfirmed => l10n.loansTimelineEventConfirmed(
      kindOf(),
    ),
    LoanTimelineEntryKind.eventVoided => l10n.loansTimelineEventVoided(
      kindOf(),
    ),
    LoanTimelineEntryKind.linksAdded => switch (p['installments']) {
      final List<Object?> n when n.isNotEmpty => l10n.loansTimelineLinksAdded(
        n.map((Object? x) => '#$x').join(', '),
      ),
      _ => l10n.loansTimelineLinksAddedPlain,
    },
    LoanTimelineEntryKind.linkRemoved => switch (p['installment']) {
      final Object n => l10n.loansTimelineLinkRemoved('$n'),
      null => l10n.loansTimelineLinkRemovedPlain,
    },
    LoanTimelineEntryKind.paidThroughSet => l10n.loansTimelinePaidThrough(
      '${p['to'] ?? 0}',
    ),
    LoanTimelineEntryKind.lenderScheduleReplaced =>
      l10n.loansTimelineLenderReplaced,
    LoanTimelineEntryKind.methodChanged =>
      p['method'] == 'lender_schedule'
          ? l10n.loansTimelineMethodLender
          : l10n.loansTimelineMethodFormula,
    LoanTimelineEntryKind.archived => l10n.loansTimelineArchived,
    LoanTimelineEntryKind.unarchived => l10n.loansTimelineUnarchived,
    LoanTimelineEntryKind.closed =>
      p['reason'] == 'foreclosed'
          ? l10n.loansTimelineClosedForeclosed
          : l10n.loansTimelineClosedRepaid,
    LoanTimelineEntryKind.reopened => l10n.loansTimelineReopened,
    LoanTimelineEntryKind.unrecognized => l10n.loansTimelineOther,
  };
}

/// What a calculated figure is called.
String figureLabel(AppLocalizations l10n, LoanExplanationFigure f) =>
    switch (f) {
      LoanExplanationFigure.emi => l10n.loansFigEmi,
      LoanExplanationFigure.tenureFromEmi => l10n.loansFigTenureFromEmi,
      LoanExplanationFigure.totalInterest => l10n.loansFigTotalInterest,
      LoanExplanationFigure.totalPaid => l10n.loansFigTotalPaid,
      LoanExplanationFigure.outstanding => l10n.loansFigOutstanding,
      LoanExplanationFigure.endDate => l10n.loansFigEndDate,
      LoanExplanationFigure.roundingDifference => l10n.loansFigRounding,
      LoanExplanationFigure.financedAmount => l10n.loansFigFinanced,
      LoanExplanationFigure.noCostDiscount => l10n.loansFigNoCostDiscount,
      LoanExplanationFigure.realCost => l10n.loansFigRealCost,
      LoanExplanationFigure.accountDifference => l10n.loansFigAccountDifference,
      LoanExplanationFigure.lenderDifference => l10n.loansFigLenderDifference,
      LoanExplanationFigure.rowInterest => l10n.loansFigRowInterest,
      LoanExplanationFigure.interestSaved => l10n.loansFigInterestSaved,
      LoanExplanationFigure.monthsSaved => l10n.loansFigMonthsSaved,
      LoanExplanationFigure.emiChange => l10n.loansFigEmiChange,
      LoanExplanationFigure.plannerBudget => l10n.loansFigPlannerBudget,
      LoanExplanationFigure.plannerTotalInterest =>
        l10n.loansFigPlannerTotalInterest,
      LoanExplanationFigure.debtFreeDate => l10n.loansFigDebtFreeDate,
      LoanExplanationFigure.fyInterest => l10n.loansFigFyInterest,
      LoanExplanationFigure.fyPrincipal => l10n.loansFigFyPrincipal,
      LoanExplanationFigure.unrecognized => l10n.loansFigOther,
    };

/// What an input of a formula is.
String explainInputLabel(
  AppLocalizations l10n,
  LoanExplainInputKey k,
) => switch (k) {
  LoanExplainInputKey.principal => l10n.loansInPrincipal,
  LoanExplainInputKey.annualRate => l10n.loansInAnnualRate,
  LoanExplainInputKey.monthlyRate => l10n.loansInMonthlyRate,
  LoanExplainInputKey.tenure => l10n.loansInTenure,
  LoanExplainInputKey.emi => l10n.loansInEmi,
  LoanExplainInputKey.price => l10n.loansInPrice,
  LoanExplainInputKey.financed => l10n.loansInFinanced,
  LoanExplainInputKey.processingFee => l10n.loansInProcessingFee,
  LoanExplainInputKey.gst => l10n.loansInGst,
  LoanExplainInputKey.installments => l10n.loansInInstallments,
  LoanExplainInputKey.interestRows => l10n.loansInInterestRows,
  LoanExplainInputKey.installmentsSum => l10n.loansInInstallmentsSum,
  LoanExplainInputKey.prepaidSum => l10n.loansInPrepaidSum,
  LoanExplainInputKey.lastInstallment => l10n.loansInLastInstallment,
  LoanExplainInputKey.emiInEffect => l10n.loansInEmiInEffect,
  LoanExplainInputKey.lastDue => l10n.loansInLastDue,
  LoanExplainInputKey.today => l10n.loansInToday,
  LoanExplainInputKey.scheduleOutstanding => l10n.loansInScheduleOutstanding,
  LoanExplainInputKey.accountOwed => l10n.loansInAccountOwed,
  LoanExplainInputKey.lenderInterest => l10n.loansInLenderInterest,
  LoanExplainInputKey.formulaInterest => l10n.loansInFormulaInterest,
  LoanExplainInputKey.beforeInterest => l10n.loansInBeforeInterest,
  LoanExplainInputKey.afterInterest => l10n.loansInAfterInterest,
  LoanExplainInputKey.beforeInstallments => l10n.loansInBeforeInstallments,
  LoanExplainInputKey.afterInstallments => l10n.loansInAfterInstallments,
  LoanExplainInputKey.beforeEmi => l10n.loansInBeforeEmi,
  LoanExplainInputKey.afterEmi => l10n.loansInAfterEmi,
  LoanExplainInputKey.minimums => l10n.loansInMinimums,
  LoanExplainInputKey.extra => l10n.loansInExtra,
  LoanExplainInputKey.months => l10n.loansInMonths,
  LoanExplainInputKey.monthlyInterestRows => l10n.loansInMonthlyInterestRows,
  LoanExplainInputKey.from => l10n.loansInFrom,
  LoanExplainInputKey.to => l10n.loansInTo,
  LoanExplainInputKey.unrecognized => l10n.loansInOther,
};

/// How a figure is rounded.
String roundingLabel(AppLocalizations l10n, LoanExplanationRounding r) =>
    switch (r) {
      LoanExplanationRounding.up => l10n.loansRoundUp,
      LoanExplanationRounding.halfAwayFromZero => l10n.loansRoundHalfAway,
      LoanExplanationRounding.downRemainderLast =>
        l10n.loansRoundDownRemainderLast,
      LoanExplanationRounding.none => l10n.loansRoundNone,
      LoanExplanationRounding.unrecognized => l10n.loansRoundOther,
    };

/// The assumption an estimate rests on.
String estimateLabel(AppLocalizations l10n, String? estimate) =>
    switch (estimate) {
      'formula_from_lender_balance' => l10n.loansEstimateLenderBalance,
      'planner_assumptions' => l10n.loansEstimatePlanner,
      _ => l10n.loansEstimateOther,
    };

/// A planner strategy in words.
String strategyLabel(AppLocalizations l10n, String? strategy) =>
    switch (strategy) {
      'avalanche' => l10n.loansStrategyAvalanche,
      'snowball' => l10n.loansStrategySnowball,
      'custom' => l10n.loansStrategyCustom,
      'minimum' => l10n.loansStrategyMinimum,
      _ => l10n.loansStateUnknown,
    };

/// What a planner strategy does.
String strategyHelp(AppLocalizations l10n, String? strategy) =>
    switch (strategy) {
      'avalanche' => l10n.loansStrategyAvalancheHelp,
      'snowball' => l10n.loansStrategySnowballHelp,
      'custom' => l10n.loansStrategyCustomHelp,
      'minimum' => l10n.loansStrategyMinimumHelp,
      _ => '',
    };

/// A planner assumption in words.
String assumptionLabel(
  AppLocalizations l10n,
  LoanPlannerResultAssumptionsItem a,
) => switch (a) {
  LoanPlannerResultAssumptionsItem.ratesFixed => l10n.loansAssumeRatesFixed,
  LoanPlannerResultAssumptionsItem.loanMinimumIsCurrentEmi =>
    l10n.loansAssumeLoanMinimum,
  LoanPlannerResultAssumptionsItem.cardMinimumRuleAsEntered =>
    l10n.loansAssumeCardMinimum,
  LoanPlannerResultAssumptionsItem.moratoriumsIgnored =>
    l10n.loansAssumeMoratoriums,
  LoanPlannerResultAssumptionsItem.interestMonthlyOnOpeningBalance =>
    l10n.loansAssumeMonthlyInterest,
  LoanPlannerResultAssumptionsItem.unrecognized => l10n.loansAssumeOther,
};

/// Why a debt is left out of the plan.
String excludedReasonLabel(
  AppLocalizations l10n,
  LoanPlannerExcludedReason r,
) => switch (r) {
  LoanPlannerExcludedReason.otherCurrency => l10n.loansExcludedOtherCurrency,
  LoanPlannerExcludedReason.cardTermsMissing => l10n.loansExcludedCardTerms,
  LoanPlannerExcludedReason.excluded => l10n.loansExcludedByYou,
  LoanPlannerExcludedReason.nothingOwed => l10n.loansExcludedNothingOwed,
  LoanPlannerExcludedReason.unrecognized => l10n.loansExcludedOther,
};

/// What is wrong with a line of a pasted lender table.
String csvProblemLabel(AppLocalizations l10n, LoanLenderCsvProblemProblem p) =>
    switch (p) {
      LoanLenderCsvProblemProblem.columns => l10n.loansCsvColumns,
      LoanLenderCsvProblemProblem.number => l10n.loansCsvNumber,
      LoanLenderCsvProblemProblem.date => l10n.loansCsvDate,
      LoanLenderCsvProblemProblem.amount => l10n.loansCsvAmount,
      LoanLenderCsvProblemProblem.sum => l10n.loansCsvSum,
      LoanLenderCsvProblemProblem.unrecognized => l10n.loansCsvOther,
    };

/// Why a payment is suggested for an EMI.
String candidateReasonLabel(
  AppLocalizations l10n,
  LoanCandidateReasonsItem r,
) => switch (r) {
  LoanCandidateReasonsItem.sameAccount => l10n.loansReasonSameAccount,
  LoanCandidateReasonsItem.samePayee => l10n.loansReasonSamePayee,
  LoanCandidateReasonsItem.unrecognized => l10n.loansReasonOther,
};

/// An annual rate (percent string from the API, e.g. `8.5`) for display.
String ratePercentText(String rate) => '$rate %';

/// Exact [minor] units of [currency] as money (planner series are integer
/// minor units; no floating point is involved).
Money minorMoney(int minor, String currency) => Money(
  amount: MoneyFormatter.decimalFromMinorUnits(minor, currency),
  amountMinor: minor,
  currency: currency,
);

/// The explanation of [figure] in [explanations], or null.
LoanExplanation? explanationOf(
  List<LoanExplanation> explanations,
  LoanExplanationFigure figure,
) {
  for (final LoanExplanation e in explanations) {
    if (e.figure == figure) {
      return e;
    }
  }
  return null;
}

/// Reads a percent typed by the person (`8.5`, `8,5`, up to 4 decimals)
/// into the API's string, or null when it is not a rate between 0 and 100.
/// String checks only: the server computes with exact decimals.
String? readRate(String raw, {bool allowZero = true}) {
  final String t = raw.trim().replaceAll(',', '.').replaceAll('%', '').trim();
  final RegExpMatch? m = RegExp(r'^(\d{1,3})(?:\.(\d{1,4}))?$').firstMatch(t);
  if (m == null) {
    return null;
  }
  final int whole = int.parse(m.group(1)!);
  final String frac = m.group(2) ?? '';
  final bool zero = whole == 0 && frac.replaceAll('0', '').isEmpty;
  if (whole > 100 || (whole == 100 && frac.replaceAll('0', '').isNotEmpty)) {
    return null;
  }
  if (zero && !allowZero) {
    return null;
  }
  return frac.isEmpty ? '$whole' : '$whole.$frac';
}

/// Whether [raw] is a lender reference Montra may keep: empty, or at most
/// the last 4 letters or digits (the server answers `masked_only` too).
bool isMaskedRef(String raw) =>
    raw.isEmpty || RegExp(r'^[A-Za-z0-9]{1,4}$').hasMatch(raw);

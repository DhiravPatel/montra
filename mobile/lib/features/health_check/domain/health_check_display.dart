import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';

/// Display order of the measures (the server's).
const List<String> healthMeasureKeys = <String>[
  'cushion',
  'savings_rate',
  'debt_load',
  'card_utilization',
  'budgets_kept',
  'bills_on_time',
  'cover_on_record',
  'records_up_to_date',
];

/// A measure's name by its wire key.
String healthMeasureName(AppLocalizations l10n, String key) => switch (key) {
  'cushion' => l10n.hcMeasureCushion,
  'savings_rate' => l10n.hcMeasureSavingsRate,
  'debt_load' => l10n.hcMeasureDebtLoad,
  'card_utilization' => l10n.hcMeasureCardUtilization,
  'budgets_kept' => l10n.hcMeasureBudgetsKept,
  'bills_on_time' => l10n.hcMeasureBillsOnTime,
  'cover_on_record' => l10n.hcMeasureCoverOnRecord,
  'records_up_to_date' => l10n.hcMeasureRecordsUpToDate,
  _ => l10n.hcMeasureUnknown,
};

/// A band in words (never colour alone).
String healthBandLabel(AppLocalizations l10n, String band) => switch (band) {
  'good' => l10n.hcBandGood,
  'watch' => l10n.hcBandWatch,
  'attention' => l10n.hcBandAttention,
  'hidden' => l10n.hcBandHidden,
  _ => l10n.hcBandNotEnoughData,
};

/// A band's tone and icon.
(StatusTone, IconData) healthBandStyle(String band) => switch (band) {
  'good' => (StatusTone.positive, Icons.check_circle),
  'watch' => (StatusTone.caution, Icons.visibility_outlined),
  'attention' => (StatusTone.caution, Icons.warning_amber_rounded),
  'hidden' => (StatusTone.neutral, Icons.visibility_off_outlined),
  _ => (StatusTone.neutral, Icons.info_outline),
};

/// A band as a status chip.
StatusLabel healthBandChip(AppLocalizations l10n, String band) {
  final (StatusTone tone, IconData icon) = healthBandStyle(band);
  return StatusLabel(text: healthBandLabel(l10n, band), tone: tone, icon: icon);
}

/// Basis points as a percentage with exactly two places (the server's
/// rounding; no arithmetic beyond placing the decimal point).
String healthPercent(int bp) {
  final String sign = bp < 0 ? '-' : '';
  final int abs = bp.abs();
  return '$sign${abs ~/ 100}.${(abs % 100).toString().padLeft(2, '0')} %';
}

/// The figure of a measure or a history point in words, or null when it
/// has none (not enough data, hidden).
String? healthFigure(
  AppLocalizations l10n, {
  int? valueBp,
  String? valueMonths,
  int? valueDays,
  int? uncategorizedBp,
  int? valueCount,
  int? valueOf,
}) {
  if (valueBp != null) {
    return healthPercent(valueBp);
  }
  if (valueMonths != null) {
    return l10n.hcFigureMonths(valueMonths);
  }
  if (valueDays != null) {
    return l10n.hcFigureRecords(valueDays, healthPercent(uncategorizedBp ?? 0));
  }
  if (valueCount != null && valueOf != null) {
    return l10n.hcFigureCover(valueCount, valueOf);
  }
  return null;
}

/// A measure's figure in words.
String? healthMeasureFigure(AppLocalizations l10n, HealthMeasure m) =>
    healthFigure(
      l10n,
      valueBp: m.valueBp,
      valueMonths: m.valueMonths,
      valueDays: m.valueDays,
      uncategorizedBp: m.uncategorizedBp,
      valueCount: m.valueCount,
      valueOf: m.valueOf,
    );

/// The thresholds in use, in words.
String healthThresholdsText(AppLocalizations l10n, HealthThresholdSet th) {
  switch (th.unit) {
    case HealthThresholdSetUnit.months:
      return l10n.hcThresholdsMonths(
        th.goodMonths ?? '0.00',
        th.attentionMonths ?? '0.00',
      );
    case HealthThresholdSetUnit.coverKinds:
      final String kinds =
          (th.requiredValue ?? <HealthThresholdSetRequiredItem>[])
              .map(
                (HealthThresholdSetRequiredItem k) =>
                    k == HealthThresholdSetRequiredItem.life
                    ? l10n.hcCoverLife
                    : l10n.hcCoverHealth,
              )
              .join(', ');
      return l10n.hcThresholdsCover(kinds);
    case HealthThresholdSetUnit.daysAndShare:
      return l10n.hcThresholdsRecords(
        th.goodDays ?? 0,
        healthPercent(th.goodUncategorizedBp ?? 0),
        th.attentionDays ?? 0,
      );
    case HealthThresholdSetUnit.percentBp:
    case HealthThresholdSetUnit.unrecognized:
      final String good = healthPercent(th.goodBp ?? 0);
      final String attention = healthPercent(th.attentionBp ?? 0);
      return th.direction == HealthThresholdSetDirection.lowerIsBetter
          ? l10n.hcThresholdsLower(good, attention)
          : l10n.hcThresholdsHigher(good, attention);
  }
}

/// The formula in words, by its code.
String healthFormula(
  AppLocalizations l10n,
  HealthMeasureFormulaCode code,
) => switch (code) {
  HealthMeasureFormulaCode.cushionV1 => l10n.hcFormulaCushion,
  HealthMeasureFormulaCode.savingsRateV1 => l10n.hcFormulaSavingsRate,
  HealthMeasureFormulaCode.debtLoadV1 => l10n.hcFormulaDebtLoad,
  HealthMeasureFormulaCode.cardUtilizationV1 => l10n.hcFormulaCardUtilization,
  HealthMeasureFormulaCode.budgetsKeptV1 => l10n.hcFormulaBudgetsKept,
  HealthMeasureFormulaCode.billsOnTimeV1 => l10n.hcFormulaBillsOnTime,
  HealthMeasureFormulaCode.coverOnRecordV1 => l10n.hcFormulaCoverOnRecord,
  HealthMeasureFormulaCode.recordsUpToDateV1 => l10n.hcFormulaRecordsUpToDate,
  HealthMeasureFormulaCode.unrecognized => '',
};

/// Why a measure has not enough data, naming the missing input.
String healthReason(
  AppLocalizations l10n,
  HealthMeasureReason reason,
) => switch (reason) {
  HealthMeasureReason.essentialCategoriesNotChosen =>
    l10n.hcReasonEssentialNotChosen,
  HealthMeasureReason.noLiquidAccounts => l10n.hcReasonNoLiquidAccounts,
  HealthMeasureReason.noEssentialSpending => l10n.hcReasonNoEssentialSpending,
  HealthMeasureReason.monthsNotRecorded => l10n.hcReasonMonthsNotRecorded,
  HealthMeasureReason.noIncome => l10n.hcReasonNoIncome,
  HealthMeasureReason.cardStatementMissing => l10n.hcReasonCardStatementMissing,
  HealthMeasureReason.noCards => l10n.hcReasonNoCards,
  HealthMeasureReason.noCardLimits => l10n.hcReasonNoCardLimits,
  HealthMeasureReason.noClosedBudgetPeriods =>
    l10n.hcReasonNoClosedBudgetPeriods,
  HealthMeasureReason.noBillsDue => l10n.hcReasonNoBillsDue,
  HealthMeasureReason.noTransactions => l10n.hcReasonNoTransactions,
  HealthMeasureReason.sourceUnavailable ||
  HealthMeasureReason.unrecognized => l10n.hcReasonSourceUnavailable,
};

/// An input's label, by its code.
String healthInputLabel(AppLocalizations l10n, HealthInputLabelCode code) =>
    switch (code) {
      HealthInputLabelCode.liquidBalance => l10n.hcInputLiquidBalance,
      HealthInputLabelCode.essentialSpending => l10n.hcInputEssentialSpending,
      HealthInputLabelCode.income => l10n.hcInputIncome,
      HealthInputLabelCode.spending => l10n.hcInputSpending,
      HealthInputLabelCode.monthsRecorded => l10n.hcInputMonthsRecorded,
      HealthInputLabelCode.monthsCounted => l10n.hcInputMonthsCounted,
      HealthInputLabelCode.monthlyEmis => l10n.hcInputMonthlyEmis,
      HealthInputLabelCode.cardMinimumDues => l10n.hcInputCardMinimumDues,
      HealthInputLabelCode.cardsOutstanding => l10n.hcInputCardsOutstanding,
      HealthInputLabelCode.cardsLimits => l10n.hcInputCardsLimits,
      HealthInputLabelCode.cardsWithoutLimit => l10n.hcInputCardsWithoutLimit,
      HealthInputLabelCode.budgetPeriodsKept => l10n.hcInputBudgetPeriodsKept,
      HealthInputLabelCode.budgetPeriods => l10n.hcInputBudgetPeriods,
      HealthInputLabelCode.billsPaidOnTime => l10n.hcInputBillsPaidOnTime,
      HealthInputLabelCode.billsDue => l10n.hcInputBillsDue,
      HealthInputLabelCode.billsPaymentDateUnknown =>
        l10n.hcInputBillsPaymentDateUnknown,
      HealthInputLabelCode.healthCoverRecorded => l10n.hcInputHealthCover,
      HealthInputLabelCode.lifeCoverRecorded => l10n.hcInputLifeCover,
      HealthInputLabelCode.daysSinceLastTransaction =>
        l10n.hcInputDaysSinceLast,
      HealthInputLabelCode.lastTransactionOn => l10n.hcInputLastTransaction,
      HealthInputLabelCode.transactions30Days => l10n.hcInputTransactions30,
      HealthInputLabelCode.uncategorized30Days => l10n.hcInputUncategorized30,
      HealthInputLabelCode.unrecognized => l10n.hcMeasureUnknown,
    };

/// Why a part is shown but not counted (or counted with a caveat).
String healthPartNote(AppLocalizations l10n, HealthPartNoteCode note) =>
    switch (note) {
      HealthPartNoteCode.noLimitRecorded => l10n.hcPartNoLimit,
      HealthPartNoteCode.statementNotRecorded => l10n.hcPartNoStatement,
      HealthPartNoteCode.billedToCard => l10n.hcPartBilledToCard,
      HealthPartNoteCode.moratorium => l10n.hcPartMoratorium,
      HealthPartNoteCode.unrecognized => '',
    };

/// The period a measure covers, in words.
String healthPeriod(AppLocalizations l10n, HealthPeriod p, String locale) {
  final String from = LocalDates.display(p.from, locale: locale);
  final String to = LocalDates.display(p.to, locale: locale);
  return switch (p.code) {
    HealthPeriodCode.last3FullMonths => l10n.hcPeriodMonths(from, to),
    HealthPeriodCode.last3ClosedPeriods => l10n.hcPeriodBudgets(from, to),
    HealthPeriodCode.last30Days => l10n.hcPeriod30Days(from, to),
    HealthPeriodCode.today ||
    HealthPeriodCode.unrecognized => l10n.hcPeriodToday(from),
  };
}

/// A failed health check request in the interface language.
String healthErrorText(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    if (error.code == ErrorObjectCode.versionConflict) {
      return l10n.hcErrorChangedElsewhere;
    }
    for (final Detail d in error.details) {
      final String? text = switch (d.code) {
        'health_snapshot_saved_today' => l10n.hcErrorSavedToday,
        'threshold_order' => l10n.hcErrorThresholdOrder,
        'threshold_out_of_range' => l10n.hcErrorThresholdRange,
        'cover_required_invalid' => l10n.hcErrorCoverRequired,
        'liability_not_liquid' => l10n.hcErrorLiabilityNotLiquid,
        _ => null,
      };
      if (text != null) {
        return text;
      }
    }
  }
  return describeError(l10n, error);
}

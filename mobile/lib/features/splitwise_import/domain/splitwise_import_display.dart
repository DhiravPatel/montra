import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';

/// Whether the user administers [group] (owner or admin): only they may
/// import, confirm, discard or undo.
bool isSplitwiseAdmin(GroupDetail group) =>
    group.myRole == GroupDetailMyRole.owner ||
    group.myRole == GroupDetailMyRole.admin;

/// Whether the user may start a Splitwise import into [group] now (an
/// admin of an active group).
bool canImportSplitwise(GroupDetail group) =>
    group.status == GroupDetailStatus.active && isSplitwiseAdmin(group);

/// The steps of a draft's wizard: matching names, rates (only when the
/// file has rows in currencies other than the group's) and the preview.
enum SplitwiseWizardStep {
  /// Each Splitwise name → a current member.
  mapping,

  /// One rate per other currency.
  rates,

  /// Counts, balance checks, skipped rows and blockers.
  preview,
}

/// The wizard steps for [batch], in order.
List<SplitwiseWizardStep> splitwiseSteps(SplitwiseBatchDto batch) =>
    <SplitwiseWizardStep>[
      SplitwiseWizardStep.mapping,
      if (batch.rates.isNotEmpty) SplitwiseWizardStep.rates,
      SplitwiseWizardStep.preview,
    ];

/// The name of wizard [step].
String splitwiseStepName(AppLocalizations l10n, SplitwiseWizardStep step) =>
    switch (step) {
      SplitwiseWizardStep.mapping => l10n.swiStepMap,
      SplitwiseWizardStep.rates => l10n.swiStepRates,
      SplitwiseWizardStep.preview => l10n.swiStepPreview,
    };

/// Whether every Splitwise name of [batch] is mapped to a member.
bool splitwiseAllMapped(SplitwiseBatchDto batch) =>
    batch.members.every((SplitwiseMemberMapDto m) => m.userId != null);

/// Whether every other currency of [batch] has a rate.
bool splitwiseAllRates(SplitwiseBatchDto batch) =>
    batch.rates.every((SplitwiseRateDto r) => (r.rate ?? '').isNotEmpty);

/// The label, tone and icon of an import status (wire value, so both the
/// history and the detail use it).
(String, StatusTone, IconData) splitwiseStatusLabel(
  AppLocalizations l10n,
  String status,
) => switch (status) {
  'draft' => (l10n.swiStatusDraft, StatusTone.caution, Icons.edit_note),
  'imported' => (
    l10n.swiStatusImported,
    StatusTone.positive,
    Icons.check_circle,
  ),
  'undone' => (l10n.swiStatusUndone, StatusTone.neutral, Icons.undo),
  'discarded' => (
    l10n.swiStatusDiscarded,
    StatusTone.neutral,
    Icons.delete_outline,
  ),
  _ => (l10n.swiStatusUnknown, StatusTone.neutral, Icons.help_outline),
};

/// Why a row of the file will not be imported.
String splitwiseSkipReason(
  AppLocalizations l10n,
  SplitwiseSkippedRowDtoReason reason,
) => switch (reason) {
  SplitwiseSkippedRowDtoReason.zeroRow => l10n.swiSkipZeroRow,
  SplitwiseSkippedRowDtoReason.unknownCurrency => l10n.swiSkipUnknownCurrency,
  SplitwiseSkippedRowDtoReason.invalidDate => l10n.swiSkipInvalidDate,
  SplitwiseSkippedRowDtoReason.invalidAmount => l10n.swiSkipInvalidAmount,
  SplitwiseSkippedRowDtoReason.unbalanced => l10n.swiSkipUnbalanced,
  SplitwiseSkippedRowDtoReason.paymentShape => l10n.swiSkipPaymentShape,
  SplitwiseSkippedRowDtoReason.malformedRow => l10n.swiSkipMalformed,
  SplitwiseSkippedRowDtoReason.convertedTooSmall =>
    l10n.swiSkipConvertedTooSmall,
  SplitwiseSkippedRowDtoReason.unrecognized => l10n.swiSkipOther,
};

/// What keeps a draft from being confirmed now.
String splitwiseBlocker(
  AppLocalizations l10n,
  SplitwiseBatchDtoBlockersItem blocker,
) => switch (blocker) {
  SplitwiseBatchDtoBlockersItem.notAdmin => l10n.swiBlockNotAdmin,
  SplitwiseBatchDtoBlockersItem.groupArchived => l10n.swiBlockArchived,
  SplitwiseBatchDtoBlockersItem.alreadyImported => l10n.swiBlockAlreadyImported,
  SplitwiseBatchDtoBlockersItem.membersUnmapped => l10n.swiBlockMembersUnmapped,
  SplitwiseBatchDtoBlockersItem.rateRequired => l10n.swiBlockRateRequired,
  SplitwiseBatchDtoBlockersItem.totalsMismatch => l10n.swiBlockTotalsMismatch,
  SplitwiseBatchDtoBlockersItem.nothingToImport => l10n.swiBlockNothing,
  SplitwiseBatchDtoBlockersItem.unrecognized => l10n.swiBlockOther,
};

/// Whether [text] is an exact positive rate (up to 12 decimal places), as
/// the contract accepts it.
bool isValidSplitwiseRate(String text) {
  final String value = text.trim();
  if (!RegExp(r'^\d{1,12}(\.\d{1,12})?$').hasMatch(value)) {
    return false;
  }
  return RegExp('[1-9]').hasMatch(value);
}

/// [money] without its sign (the words around it say the direction).
Money unsignedMoney(Money money) => money.amount.startsWith('-')
    ? Money(
        amount: money.amount.substring(1),
        amountMinor: -money.amountMinor,
        currency: money.currency,
      )
    : money;

import 'package:flutter/material.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/form_errors.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/things_i_own/domain/things_i_own_codes.dart';

/// The list filters of `GET /owned-items` (`filter`).
enum OwnedFilter {
  /// Owned, lent or in repair.
  active('active'),

  /// Within the return window today.
  returnable('returnable'),

  /// A warranty or cover ending in the next 60 days.
  warrantyEnding('warranty_ending'),

  /// A service due now or soon.
  serviceDue('service_due'),

  /// Sold, given away, discarded, lost or stolen.
  ended('ended'),

  /// Everything.
  all('all');

  const OwnedFilter(this.wire);

  /// The `filter` value.
  final String wire;

  /// The filter for [wire], or null.
  static OwnedFilter? of(String? wire) {
    for (final OwnedFilter f in values) {
      if (f.wire == wire) {
        return f;
      }
    }
    return null;
  }
}

/// Name of a list filter.
String ownedFilterLabel(AppLocalizations l10n, OwnedFilter f) => switch (f) {
  OwnedFilter.active => l10n.tioFilterActive,
  OwnedFilter.returnable => l10n.tioFilterReturnable,
  OwnedFilter.warrantyEnding => l10n.tioFilterWarrantyEnding,
  OwnedFilter.serviceDue => l10n.tioFilterServiceDue,
  OwnedFilter.ended => l10n.tioFilterEnded,
  OwnedFilter.all => l10n.tioFilterAll,
};

/// The statuses an item's life ends in (terminal; history is kept).
const Set<String> endedStatuses = <String>{
  'sold',
  'given_away',
  'discarded',
  'lost',
  'stolen',
};

/// Whether [status] ends the item's life.
bool isEndedStatus(String status) => endedStatuses.contains(status);

/// Tone of an item status.
StatusTone ownedStatusTone(String status) => switch (status) {
  'owned' => StatusTone.positive,
  'lent' || 'in_repair' => StatusTone.caution,
  _ => StatusTone.neutral,
};

/// Icon of an item status (the label carries the meaning).
IconData ownedStatusIcon(String status) => switch (status) {
  'owned' => Icons.check_circle_outline,
  'lent' => Icons.handshake_outlined,
  'in_repair' => Icons.build_outlined,
  'sold' => Icons.sell_outlined,
  'given_away' => Icons.redeem_outlined,
  'discarded' => Icons.delete_outline,
  'lost' => Icons.help_outline,
  'stolen' => Icons.report_outlined,
  _ => Icons.inventory_2_outlined,
};

/// Name of a coverage badge.
String badgeLabel(AppLocalizations l10n, String badge) => switch (badge) {
  'returnable' => l10n.tioBadgeReturnable,
  'in_warranty' => l10n.tioBadgeInWarranty,
  'extended_warranty' => l10n.tioBadgeExtendedWarranty,
  'insured' => l10n.tioBadgeInsured,
  'out_of_warranty' => l10n.tioBadgeOutOfWarranty,
  _ => badge.replaceAll('_', ' '),
};

/// Tone of a coverage badge.
StatusTone badgeTone(String badge) => switch (badge) {
  'out_of_warranty' => StatusTone.neutral,
  'returnable' => StatusTone.caution,
  _ => StatusTone.positive,
};

/// Icon of a coverage badge.
IconData badgeIcon(String badge) => switch (badge) {
  'returnable' => Icons.assignment_return_outlined,
  'in_warranty' => Icons.verified_outlined,
  'extended_warranty' => Icons.verified_user_outlined,
  'insured' => Icons.shield_outlined,
  _ => Icons.gpp_maybe_outlined,
};

/// The badges of an item as status chips.
List<Widget> badgeChips(AppLocalizations l10n, Iterable<String> badges) =>
    <Widget>[
      for (final String b in badges)
        if (b.isNotEmpty)
          StatusLabel(
            text: badgeLabel(l10n, b),
            tone: badgeTone(b),
            icon: badgeIcon(b),
          ),
    ];

/// Name of a coverage kind.
String coverageKindLabel(AppLocalizations l10n, String kind) => switch (kind) {
  'extended_warranty' => l10n.tioCoverageExtended,
  'insurance' => l10n.tioCoverageInsurance,
  _ => kind.replaceAll('_', ' '),
};

/// Name of a service kind.
String serviceKindLabel(AppLocalizations l10n, String? kind) => switch (kind) {
  'scheduled_service' => l10n.tioServiceScheduled,
  'repair' => l10n.tioServiceRepair,
  'part_replacement' => l10n.tioServicePart,
  'cleaning' => l10n.tioServiceCleaning,
  null => l10n.tioServiceScheduled,
  final String other => other.replaceAll('_', ' '),
};

/// Name of a claim status.
String claimStatusLabel(AppLocalizations l10n, String? status) =>
    switch (status) {
      'open' => l10n.tioClaimOpen,
      'approved' => l10n.tioClaimApproved,
      'rejected' => l10n.tioClaimRejected,
      'repaired' => l10n.tioClaimRepaired,
      'replaced' => l10n.tioClaimReplaced,
      null => l10n.tioClaimOpen,
      final String other => other.replaceAll('_', ' '),
    };

/// Name of a claim kind.
String claimKindLabel(AppLocalizations l10n, String kind) => switch (kind) {
  'insurance' => l10n.tioClaimKindInsurance,
  _ => l10n.tioClaimKindWarranty,
};

/// Name of a cost-of-ownership part.
String costPartLabel(AppLocalizations l10n, String kind) => switch (kind) {
  'purchase' => l10n.tioCostPurchase,
  'extended_warranty' => l10n.tioCostExtendedWarranty,
  'insurance' => l10n.tioCostInsurance,
  'service' => l10n.tioCostService,
  'accessory' => l10n.tioCostAccessory,
  'sale' => l10n.tioCostSale,
  _ => kind.replaceAll('_', ' '),
};

/// Name of an end-of-life kind.
String disposalKindLabel(AppLocalizations l10n, String kind) => switch (kind) {
  'sold' => l10n.tioEndSold,
  'given_away' => l10n.tioEndGivenAway,
  'discarded' => l10n.tioEndDiscarded,
  'lost' => l10n.tioEndLost,
  'stolen' => l10n.tioEndStolen,
  _ => kind.replaceAll('_', ' '),
};

/// Name of a document kind.
String documentKindLabel(AppLocalizations l10n, String kind) => switch (kind) {
  'invoice' => l10n.tioDocInvoice,
  'warranty_card' => l10n.tioDocWarrantyCard,
  'photo' => l10n.tioDocPhoto,
  'job_card' => l10n.tioDocJobCard,
  _ => l10n.tioDocOther,
};

/// Icon of a document kind.
IconData documentKindIcon(String kind) => switch (kind) {
  'photo' => Icons.photo_outlined,
  'invoice' => Icons.receipt_long_outlined,
  'warranty_card' => Icons.verified_outlined,
  'job_card' => Icons.build_outlined,
  _ => Icons.description_outlined,
};

/// The unit of usage readings.
String usageUnitLabel(AppLocalizations l10n, String? unit) => switch (unit) {
  'hours' => l10n.tioUnitHours,
  _ => l10n.tioUnitKm,
};

/// How a cost-per-use unit reads after an amount ("per use", "per km").
String perUnitLabel(AppLocalizations l10n, String unit) => switch (unit) {
  'km' => l10n.tioPerKm,
  'hours' => l10n.tioPerHour,
  _ => l10n.tioPerUse,
};

/// How a value was worked out.
String valueBasisLabel(AppLocalizations l10n, OwnedValue v) =>
    switch (v.basis.json) {
      'current' => l10n.tioValueCurrent,
      'depreciated' => l10n.tioValueDepreciated,
      _ => l10n.tioValuePurchase,
    };

/// Name of a "coming up" kind on the dashboard widget and the calendar.
String soonKindLabel(AppLocalizations l10n, String kind) => switch (kind) {
  'return_window_end' => l10n.tioSoonReturnWindow,
  'warranty_end' => l10n.tioSoonWarranty,
  'extended_warranty_end' => l10n.tioSoonExtendedWarranty,
  'insurance_end' => l10n.tioSoonInsurance,
  'service_due' => l10n.tioSoonService,
  _ => kind.replaceAll('_', ' '),
};

/// A "Check it now" checklist line.
String checkItNowLabel(AppLocalizations l10n, String item) => switch (item) {
  'any_issues' => l10n.tioCheckAnyIssues,
  'book_checkup' => l10n.tioCheckBookCheckup,
  'gather_documents' => l10n.tioCheckGatherDocuments,
  _ => item.replaceAll('_', ' '),
};

/// One timeline entry in words.
String timelineText(AppLocalizations l10n, OwnedTimelineEntry e) {
  switch (e.kind.json) {
    case 'purchased':
      return l10n.tioTimelinePurchased;
    case 'service':
      return l10n.tioTimelineService(serviceKindLabel(l10n, e.serviceKind));
    case 'claim':
      return l10n.tioTimelineClaim(claimStatusLabel(l10n, e.claimStatus));
    case 'reading':
      return l10n.tioTimelineReading('${e.reading ?? ''}');
    case 'check_in':
      return l10n.tioTimelineCheckIn;
    case 'coverage':
      return l10n.tioTimelineCoverage;
    case 'status':
      return switch (e.event) {
        'lent' => l10n.tioEventLent,
        'returned' => l10n.tioEventReturned,
        'in_repair' => l10n.tioEventInRepair,
        'back' => l10n.tioEventBack,
        'claim_opened' => l10n.tioEventClaimOpened,
        'claim_updated' => l10n.tioEventClaimUpdated,
        'replaced' => l10n.tioEventReplaced,
        'replacement_created' => l10n.tioEventReplacementCreated,
        final String? other when other != null && isEndedStatus(other) =>
          l10n.tioEventEnded(ownedStatusWord(l10n, other)),
        _ => l10n.tioEventStatus(ownedStatusWord(l10n, e.statusTo)),
      };
  }
  return e.kind.json.replaceAll('_', ' ');
}

/// Why the "Track warranty?" prompt shows (or not), in words.
String trackPromptReasonText(
  AppLocalizations l10n,
  TrackPrompt p,
  String threshold,
) => switch (p.reason.json) {
  'eligible' when p.categoryName != null => l10n.tioPromptWhyCategory(
    p.categoryName!,
    threshold,
  ),
  'eligible' => l10n.tioPromptWhy(threshold),
  'disabled' => l10n.tioPromptReasonDisabled,
  'below_threshold' => l10n.tioPromptReasonBelow(threshold),
  'other_currency' => l10n.tioPromptReasonCurrency,
  'category_not_included' => l10n.tioPromptReasonCategory,
  'dismissed' => l10n.tioPromptReasonDismissed,
  'already_tracked' => l10n.tioPromptReasonTracked,
  _ => l10n.tioPromptReasonNotExpense,
};

/// Text for any failure in Things I Own: the fair-use cap in its own
/// words, everything else as [describeError].
String thingsIOwnError(AppLocalizations l10n, Object error) {
  if (error is ApiException) {
    for (final Detail d in error.details) {
      // Recording a given-away item in the Gift Register (record_gift).
      final String? gift = switch (d.field) {
        'body.record_gift.family_id' ||
        'body.record_gift.family_name' => l10n.tioErrGiftFamily,
        'body.record_gift.estimated_value' ||
        'body.record_gift.amount' => l10n.tioErrGiftValue,
        'body.record_gift' => l10n.tioErrGiftUnavailable,
        _ => null,
      };
      if (gift != null) {
        return gift;
      }
      if (d.code == 'record_limit_reached' &&
          d.params?['resource'] == 'owned_items') {
        return l10n.tioErrLimitItems(d.params?['limit'] ?? '1000');
      }
    }
  }
  return describeError(l10n, error);
}

/// [error] mapped onto a form with [fieldMap].
ServerFormErrors thingsIOwnFormErrors(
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
          general: thingsIOwnError(l10n, error),
          requestId: mapped.requestId,
        )
      : mapped;
}

/// The owned item a coded `already_tracked` answer points at, if any.
String? alreadyTrackedItemId(Object error) {
  if (error is! ApiException) {
    return null;
  }
  for (final Detail d in error.details) {
    if (d.code == 'already_tracked') {
      return d.params?['owned_item_id'];
    }
  }
  return null;
}

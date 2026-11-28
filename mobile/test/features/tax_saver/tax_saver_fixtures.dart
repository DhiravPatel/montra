import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/tax_saver/data/tax_saver_api.dart';

import '../../helpers/finance_fakes.dart';

/// Tax Saver API mock.
class MockTaxSaverApi extends Mock implements TaxSaverApi {}

/// Registers fallback values for the Tax Saver inputs.
void registerTaxSaverFallbacks() {
  registerFallbackValue(
    const TaxEntryInput(category: TaxEntryInputCategory.donations),
  );
  registerFallbackValue(
    const TaxEntryUpdate(
      version: 1,
      category: TaxEntryUpdateCategory.donations,
      description: 'x',
      amount: '1.00',
    ),
  );
  registerFallbackValue(
    const TaxSourceDecision(
      version: 0,
      decision: TaxSourceDecisionDecision.confirm,
    ),
  );
  registerFallbackValue(
    const TaxYearInput(version: 0, selfSenior: false, parentsSenior: false),
  );
  registerFallbackValue(
    const TaxRentReceiptsInput(
      tenantName: 'x',
      landlordName: 'x',
      propertyLabel: 'x',
      monthlyRent: '1.00',
      fromMonth: '2026-04',
      toMonth: '2026-04',
      frequency: TaxRentReceiptsInputFrequency.monthly,
    ),
  );
  registerFallbackValue(
    const TaxSaverSettingsInput(
      version: 0,
      remindersEnabled: true,
      widgetPinned: false,
    ),
  );
  registerFallbackValue(TaxDocumentAccessInputFile.pdf);
}

/// A `TaxLimitsInfo` JSON object, shaped like the API's (FY 2026-27 by
/// default: the Income-tax Act, 2025 table, pending review).
Map<String, Object?> limitsJson({
  int startYear = 2026,
  bool pendingReview = true,
}) {
  final String fy = '$startYear-${(startYear + 1) % 100}';
  final bool act2025 = startYear >= 2026;
  return <String, Object?>{
    'fy': fy,
    'start_year': startYear,
    'from': '1 April $startYear',
    'to': '31 March ${startYear + 1}',
    'act': act2025 ? 'income_tax_act_2025' : 'income_tax_act_1961',
    'act_label': act2025 ? 'Income-tax Act, 2025' : 'Income-tax Act, 1961',
    'table_status': pendingReview ? 'pending_review' : 'reviewed',
    'pending_review': pendingReview,
    if (pendingReview) 'review_note': 'verify before release',
    'source': 'Carried over from FY 2025-26',
    'disclaimer':
        'Limits for FY $fy as recorded by Montra. These deductions apply '
        'only under the old tax regime. Check with a tax professional.',
    'disclaimer_code': 'limits_as_recorded_old_regime_check_professional',
  };
}

/// A `TaxCategoryRow` JSON object.
Map<String, Object?> categoryJson({
  String category = 'investments_and_insurance',
  String sectionLabel =
      'Income-tax Act, 2025 — section reference pending '
      'review',
  String? formerSection = '80C',
  String? limit = '150000.00',
  String entered = '60000.00',
  String pulled = '20000.00',
  String included = '0.00',
  String total = '80000.00',
  String counted = '80000.00',
  String excess = '0.00',
  String? remaining = '70000.00',
  String? within,
  int entryCount = 2,
  Map<String, Object?> extra = const <String, Object?>{},
}) => <String, Object?>{
  'category': category,
  'section_label': sectionLabel,
  'former_section': ?formerSection,
  'note': 'PPF, ELSS, life insurance premiums and similar, together.',
  'limit': ?(limit == null ? null : moneyJson(limit)),
  'senior_variant': false,
  'within': ?within,
  'entered': moneyJson(entered),
  'pulled': moneyJson(pulled),
  'included': moneyJson(included),
  'total': moneyJson(total),
  'counted': moneyJson(counted),
  'excess': moneyJson(excess),
  'remaining': ?(remaining == null ? null : moneyJson(remaining)),
  'entry_count': entryCount,
  'explanation': <String, Object?>{
    'formula':
        'total = entered + pulled + included; counted = min(total, limit)',
    'inputs': <Object?>[
      <String, Object?>{'name': 'entered', 'value': entered},
      <String, Object?>{'name': 'pulled', 'value': pulled},
      if (limit != null) <String, Object?>{'name': 'limit', 'value': limit},
    ],
    'result': counted,
    'rounding': 'none (exact paise)',
  },
  ...extra,
};

/// A pulled `TaxSource` JSON object (a home loan by default).
Map<String, Object?> sourceJson({
  String status = 'pending',
  int version = 0,
  String currency = 'INR',
}) => <String, Object?>{
  'kind': 'loan',
  'id': 'loan-1',
  'label': 'HDFC home loan',
  'detail': 'home',
  'currency': currency,
  'status': status,
  'counted': status == 'confirmed' && currency == 'INR',
  if (currency != 'INR') 'reason': 'currency_not_inr',
  'lines': <Object?>[
    <String, Object?>{
      'category': 'home_loan_interest_self_occupied',
      'part': 'interest_paid',
      'amount': moneyJson('180000.00', currency: currency),
    },
  ],
  'version': version,
};

/// A pulled mutual fund offered as a possible ELSS (`hint`).
Map<String, Object?> elssSourceJson() => <String, Object?>{
  'kind': 'investment',
  'id': 'holding-1',
  'label': 'Axis Bluechip Fund',
  'detail': 'elss',
  'hint': 'confirm_only_if_elss',
  'currency': 'INR',
  'status': 'pending',
  'counted': false,
  'lines': <Object?>[
    <String, Object?>{
      'category': 'investments_and_insurance',
      'part': 'contribution',
      'amount': moneyJson('36000.00'),
    },
  ],
  'version': 0,
};

/// A `TaxYearOverview` JSON object.
Map<String, Object?> overviewJson({
  int startYear = 2026,
  bool locked = false,
  bool pendingReview = true,
  bool investmentsConnected = false,
  List<Map<String, Object?>>? categories,
  List<Map<String, Object?>>? sources,
}) {
  final List<Map<String, Object?>> srcs =
      sources ?? <Map<String, Object?>>[sourceJson()];
  return <String, Object?>{
    'limits': limitsJson(startYear: startYear, pendingReview: pendingReview),
    'current': true,
    'self_senior': false,
    'parents_senior': false,
    'locked': locked,
    if (locked) 'locked_at': '2027-03-30T10:00:00Z',
    'pulled_from': locked ? 'snapshot' : 'live',
    'version': 3,
    'categories':
        categories ??
        <Map<String, Object?>>[
          categoryJson(),
          categoryJson(
            category: 'nps_additional',
            formerSection: '80CCD(1B)',
            limit: '50000.00',
            entered: '65000.00',
            pulled: '0.00',
            total: '65000.00',
            counted: '50000.00',
            excess: '15000.00',
            remaining: '0.00',
            entryCount: 1,
          ),
          categoryJson(
            category: 'rent_paid',
            formerSection: null,
            limit: null,
            remaining: null,
            entered: '240000.00',
            pulled: '0.00',
            total: '240000.00',
            counted: '240000.00',
            entryCount: 12,
          ),
        ],
    'sources': srcs,
    'pending_sources': srcs
        .where((Map<String, Object?> s) => s['status'] == 'pending')
        .length,
    'loans_connected': true,
    'investments_connected': investmentsConnected,
    'entry_count': 15,
    'max_entries': 2000,
    'warnings': <Object?>[
      if (pendingReview) 'table_pending_review',
      if (!investmentsConnected) 'investments_not_connected',
    ],
  };
}

/// A `TaxYearOverview`.
TaxYearOverview overview({
  int startYear = 2026,
  bool locked = false,
  bool pendingReview = true,
  bool investmentsConnected = false,
  List<Map<String, Object?>>? categories,
  List<Map<String, Object?>>? sources,
}) => TaxYearOverview.fromJson(
  overviewJson(
    startYear: startYear,
    locked: locked,
    pendingReview: pendingReview,
    investmentsConnected: investmentsConnected,
    categories: categories,
    sources: sources,
  ),
);

/// `TaxYears` with FY 2025-26 and FY 2026-27 (current).
TaxYears years() => TaxYears.fromJson(<String, Object?>{
  'current_start_year': 2026,
  'years': <Object?>[
    <String, Object?>{
      'limits': limitsJson(startYear: 2025),
      'current': false,
      'locked': false,
      'entry_count': 0,
    },
    <String, Object?>{
      'limits': limitsJson(),
      'current': true,
      'locked': false,
      'entry_count': 15,
    },
  ],
});

/// A `TaxEntry` JSON object.
Map<String, Object?> entryJson({
  String id = 'entry-1',
  String category = 'investments_and_insurance',
  String description = 'LIC premium',
  String amount = '25000.00',
  bool removed = false,
  int version = 2,
  List<Map<String, Object?>> proofs = const <Map<String, Object?>>[],
}) => <String, Object?>{
  'id': id,
  'start_year': 2026,
  'fy': '2026-27',
  'category': category,
  'description': description,
  'amount': moneyJson(amount),
  'date': '2026-06-15',
  'source': 'manual',
  'reference_last4': '4321',
  'proofs': proofs,
  'removed': removed,
  'version': version,
  'created_at': '2026-06-15T10:00:00Z',
  'updated_at': '2026-06-15T10:00:00Z',
};

/// A `TaxProof` JSON object.
Map<String, Object?> proofJson({String fileId = 'file-1'}) => <String, Object?>{
  'file_id': fileId,
  'status': 'ready',
  'name': 'lic-receipt.pdf',
  'content_type': 'application/pdf',
  'size_bytes': 120000,
  'attached_at': '2026-06-15T10:00:00Z',
};

/// A `TaxEntryDetail`.
TaxEntryDetail entryDetail({
  bool yearLocked = false,
  bool removed = false,
  bool pendingReview = true,
  List<Map<String, Object?>> proofs = const <Map<String, Object?>>[],
}) => TaxEntryDetail.fromJson(<String, Object?>{
  ...entryJson(removed: removed, proofs: proofs),
  'limits': limitsJson(pendingReview: pendingReview),
  'year_locked': yearLocked,
});

/// A `TaxEntryList` of one category.
TaxEntryList entryList({
  List<Map<String, Object?>>? entries,
  bool locked = false,
}) => TaxEntryList.fromJson(<String, Object?>{
  'entries': entries ?? <Object?>[entryJson()],
  'limits': limitsJson(),
  'locked': locked,
});

/// A `TaxDocument` JSON object.
Map<String, Object?> documentJson({
  String id = 'doc-1',
  String kind = 'proof_pack',
  bool expired = false,
}) => <String, Object?>{
  'id': id,
  'start_year': 2026,
  'fy': '2026-27',
  'kind': kind,
  'receipt_count': kind == 'rent_receipts' ? 12 : 0,
  'has_csv': kind == 'proof_pack',
  'pdf_size_bytes': 240000,
  'expires_at': '2026-12-19T10:00:00Z',
  'expired': expired,
  'created_at': '2026-11-19T10:00:00Z',
};

/// A `TaxDocument`.
TaxDocument document({String kind = 'proof_pack'}) =>
    TaxDocument.fromJson(documentJson(kind: kind));

/// A `TaxDocumentList`.
TaxDocumentList documents({List<Map<String, Object?>>? list}) =>
    TaxDocumentList.fromJson(<String, Object?>{
      'documents': list ?? <Object?>[documentJson()],
      'limits': limitsJson(),
    });

/// The `tax_saver` dashboard widget's answer.
TaxSaverSummary taxSummary({bool show = true, bool supported = true}) =>
    TaxSaverSummary.fromJson(<String, Object?>{
      'supported': supported,
      'in_season': show,
      'pinned': false,
      'show': show,
      'locked': false,
      if (supported) 'limits': limitsJson(),
      'categories': <Object?>[categoryJson()],
      'pending_sources': 1,
      'entry_count': 2,
    });

/// Tax Saver settings.
TaxSaverSettings settings({bool reminders = true, bool pinned = false}) =>
    TaxSaverSettings.fromJson(<String, Object?>{
      'version': 1,
      'reminders_enabled': reminders,
      'widget_pinned': pinned,
    });

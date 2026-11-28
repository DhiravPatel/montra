import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/frequency.dart';
import 'package:montra_mobile/core/formatting/money_formatter.dart';
import 'package:montra_mobile/core/formatting/relative_time.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/money_map/domain/money_map_codes.dart';

/// Section keys in display order (the contract's wire values).
const List<String> moneyMapSections = <String>[
  'accounts',
  'insurance',
  'investments',
  'liabilities',
  'owed_to_me',
  'recurring',
  'valuables',
  'people',
  'letter',
];

/// Sections that hold entries (every section but the letter).
const List<String> moneyMapEntrySections = <String>[
  'accounts',
  'insurance',
  'investments',
  'liabilities',
  'owed_to_me',
  'recurring',
  'valuables',
  'people',
];

/// Kinds a typed entry of a section can be (mirrors the server's rules).
const Map<String, List<String>> moneyMapSectionTypes = <String, List<String>>{
  'accounts': <String>[
    'savings',
    'current',
    'salary',
    'nri',
    'post_office',
    'wallet',
    'other',
  ],
  'insurance': <String>['life', 'health', 'vehicle', 'home', 'other'],
  'investments': <String>[
    'fd',
    'ppf',
    'epf',
    'mutual_funds',
    'stocks',
    'gold',
    'real_estate',
    'nps',
    'bonds',
    'other',
  ],
  'liabilities': <String>[
    'home_loan',
    'car_loan',
    'personal_loan',
    'education_loan',
    'gold_loan',
    'credit_card',
    'informal',
    'other',
  ],
  'owed_to_me': <String>['informal', 'deposit', 'other'],
  'recurring': <String>[
    'bill',
    'subscription',
    'premium',
    'rent',
    'sip',
    'other',
  ],
  'valuables': <String>[
    'locker',
    'property_papers',
    'jewellery',
    'vehicle_papers',
    'documents',
    'other',
  ],
};

/// Roles of people to contact.
const List<String> moneyMapRoles = <String>[
  'ca',
  'insurance_agent',
  'lawyer',
  'employer_hr',
  'financial_advisor',
  'family',
  'other',
];

/// Fields of a typed entry, per section, in form order.
const Map<String, List<String>> moneyMapManualFields = <String, List<String>>{
  'accounts': <String>[
    'type',
    'label',
    'institution',
    'branch',
    'last4',
    'nominee',
    'note',
  ],
  'insurance': <String>[
    'type',
    'label',
    'institution',
    'last4',
    'sum_assured',
    'nominee',
    'renewal_on',
    'location',
    'note',
  ],
  'investments': <String>[
    'type',
    'label',
    'institution',
    'last4',
    'nominee',
    'location',
    'note',
  ],
  'liabilities': <String>['type', 'label', 'institution', 'last4', 'note'],
  'owed_to_me': <String>['type', 'label', 'note'],
  'recurring': <String>['type', 'label', 'frequency', 'decision', 'note'],
  'valuables': <String>[
    'type',
    'label',
    'institution',
    'branch',
    'location',
    'note',
  ],
  'people': <String>['role', 'label', 'phone', 'email', 'note'],
};

/// Fields a pulled entry adds to its live record, per source type.
const Map<String, List<String>> moneyMapPulledFields = <String, List<String>>{
  'account': <String>['nominee', 'note'],
  'bill': <String>['decision', 'note'],
  'subscription': <String>['decision', 'note'],
  'recurring_rule': <String>['decision', 'note'],
  'owned_item': <String>['location', 'note'],
};

/// Sections that can pull records from Montra.
const Set<String> moneyMapPullSections = <String>{
  'accounts',
  'liabilities',
  'recurring',
  'valuables',
};

/// Whether a typed entry of [section] needs a kind.
bool moneyMapNeedsType(String section) => const <String>{
  'insurance',
  'investments',
  'valuables',
  'liabilities',
}.contains(section);

/// What the last-4 field keeps of [text]: at most 4 characters, and a
/// longer value (a pasted full number such as "1234 5678 9012 3456") keeps
/// its last 4 letters or digits ("3456"), never the first 4.
String moneyMapLast4Of(String text) {
  if (text.length <= 4) {
    return text;
  }
  final String alnum = text.replaceAll(RegExp('[^A-Za-z0-9]'), '');
  return alnum.length <= 4 ? alnum : alnum.substring(alnum.length - 4);
}

/// Whether removing [contact] turns "two contacts must both ask" into "any
/// one contact can ask": the rule needs two contacts who can still ask
/// (invited or accepted), and the server switches it (and tells the owner)
/// when fewer remain.
bool moneyMapRemoveSwitchesMode(MoneyMapHome home, MoneyMapContact contact) =>
    home.rules.requestMode == MoneyMapRulesRequestMode.twoRequired &&
    home.contacts
            .where(
              (MoneyMapContact c) =>
                  c.id != contact.id &&
                  (c.status == MoneyMapContactStatus.invited ||
                      c.status == MoneyMapContactStatus.accepted),
            )
            .length <
        2;

/// A section's name.
String moneyMapSectionTitle(AppLocalizations l10n, String key) => switch (key) {
  'accounts' => l10n.mmSecAccounts,
  'insurance' => l10n.mmSecInsurance,
  'investments' => l10n.mmSecInvestments,
  'liabilities' => l10n.mmSecLiabilities,
  'owed_to_me' => l10n.mmSecOwedToMe,
  'recurring' => l10n.mmSecRecurring,
  'valuables' => l10n.mmSecValuables,
  'people' => l10n.mmSecPeople,
  'letter' => l10n.mmSecLetter,
  _ => key.replaceAll('_', ' '),
};

/// What a section holds, one line.
String moneyMapSectionHint(AppLocalizations l10n, String key) => switch (key) {
  'accounts' => l10n.mmSecAccountsHint,
  'insurance' => l10n.mmSecInsuranceHint,
  'investments' => l10n.mmSecInvestmentsHint,
  'liabilities' => l10n.mmSecLiabilitiesHint,
  'owed_to_me' => l10n.mmSecOwedToMeHint,
  'recurring' => l10n.mmSecRecurringHint,
  'valuables' => l10n.mmSecValuablesHint,
  'people' => l10n.mmSecPeopleHint,
  'letter' => l10n.mmSecLetterHint,
  _ => '',
};

/// A kind (or a role) in words.
String moneyMapTypeLabel(AppLocalizations l10n, String type) => switch (type) {
  'savings' => l10n.mmTypeSavings,
  'current' => l10n.mmTypeCurrent,
  'salary' => l10n.mmTypeSalary,
  'nri' => l10n.mmTypeNri,
  'post_office' => l10n.mmTypePostOffice,
  'wallet' => l10n.mmTypeWallet,
  'life' => l10n.mmTypeLife,
  'health' => l10n.mmTypeHealth,
  'vehicle' => l10n.mmTypeVehicle,
  'home' => l10n.mmTypeHome,
  'fd' => l10n.mmTypeFd,
  'ppf' => l10n.mmTypePpf,
  'epf' => l10n.mmTypeEpf,
  'mutual_funds' => l10n.mmTypeMutualFunds,
  'stocks' => l10n.mmTypeStocks,
  'gold' => l10n.mmTypeGold,
  'real_estate' => l10n.mmTypeRealEstate,
  'nps' => l10n.mmTypeNps,
  'bonds' => l10n.mmTypeBonds,
  'home_loan' => l10n.mmTypeHomeLoan,
  'car_loan' => l10n.mmTypeCarLoan,
  'personal_loan' => l10n.mmTypePersonalLoan,
  'education_loan' => l10n.mmTypeEducationLoan,
  'gold_loan' => l10n.mmTypeGoldLoan,
  'credit_card' => l10n.mmTypeCreditCard,
  'informal' => l10n.mmTypeInformal,
  'deposit' => l10n.mmTypeDeposit,
  'bill' => l10n.mmTypeBill,
  'subscription' => l10n.mmTypeSubscription,
  'premium' => l10n.mmTypePremium,
  'rent' => l10n.mmTypeRent,
  'sip' => l10n.mmTypeSip,
  'locker' => l10n.mmTypeLocker,
  'property_papers' => l10n.mmTypePropertyPapers,
  'jewellery' => l10n.mmTypeJewellery,
  'vehicle_papers' => l10n.mmTypeVehiclePapers,
  'documents' => l10n.mmTypeDocuments,
  'ca' => l10n.mmRoleCa,
  'insurance_agent' => l10n.mmRoleInsuranceAgent,
  'lawyer' => l10n.mmRoleLawyer,
  'employer_hr' => l10n.mmRoleEmployerHr,
  'financial_advisor' => l10n.mmRoleFinancialAdvisor,
  'family' => l10n.mmRoleFamily,
  'other' => l10n.mmTypeOther,
  _ => type.replaceAll('_', ' '),
};

/// A field's label in the entry form and the copies.
String moneyMapFieldLabel(AppLocalizations l10n, String field) =>
    switch (field) {
      'type' => l10n.mmFieldType,
      'label' => l10n.mmFieldLabel,
      'institution' => l10n.mmFieldInstitution,
      'branch' => l10n.mmFieldBranch,
      'last4' => l10n.mmFieldLast4,
      'nominee' => l10n.mmFieldNominee,
      'sum_assured' => l10n.mmFieldSumAssured,
      'renewal_on' => l10n.mmFieldRenewalOn,
      'location' => l10n.mmFieldLocation,
      'role' => l10n.mmFieldRole,
      'phone' => l10n.mmFieldPhone,
      'email' => l10n.mmFieldEmail,
      'frequency' => l10n.mmFieldFrequency,
      'decision' => l10n.mmFieldDecision,
      'note' => l10n.mmFieldNote,
      _ => field,
    };

/// The label field of the people section is the person's name.
String moneyMapLabelFor(AppLocalizations l10n, String section) =>
    section == 'people' ? l10n.mmFieldName : l10n.mmFieldLabel;

/// A recurring commitment's decision in words.
String moneyMapDecisionLabel(
  AppLocalizations l10n,
  MoneyMapFieldsDecision? d,
) => switch (d) {
  MoneyMapFieldsDecision.continueValue => l10n.mmDecisionContinue,
  MoneyMapFieldsDecision.cancel => l10n.mmDecisionCancel,
  MoneyMapFieldsDecision.decideLater ||
  MoneyMapFieldsDecision.unrecognized ||
  null => l10n.mmDecisionLater,
};

/// The owner's release state, in words, with a tone.
(String, StatusTone) moneyMapStateLabel(
  AppLocalizations l10n,
  MoneyMapReleaseState s,
) => switch (s) {
  MoneyMapReleaseState.activeOwner => (l10n.mmStateActive, StatusTone.positive),
  MoneyMapReleaseState.checkInPending => (
    l10n.mmStateCheckIn,
    StatusTone.caution,
  ),
  MoneyMapReleaseState.contactMayRequest => (
    l10n.mmStateMayRequest,
    StatusTone.caution,
  ),
  MoneyMapReleaseState.waitingPeriod => (
    l10n.mmStateWaiting,
    StatusTone.caution,
  ),
  MoneyMapReleaseState.released => (l10n.mmStateReleased, StatusTone.caution),
  MoneyMapReleaseState.unrecognized => (l10n.mmStateOther, StatusTone.neutral),
};

/// A trusted contact's state on the contact side.
(String, StatusTone) moneyMapTrustedStateLabel(
  AppLocalizations l10n,
  MoneyMapTrustedPersonState s,
) => switch (s) {
  MoneyMapTrustedPersonState.nothingVisible => (
    l10n.mmTrustedNothing,
    StatusTone.neutral,
  ),
  MoneyMapTrustedPersonState.canRequest => (
    l10n.mmTrustedCanRequest,
    StatusTone.caution,
  ),
  MoneyMapTrustedPersonState.waiting => (
    l10n.mmTrustedWaiting,
    StatusTone.caution,
  ),
  MoneyMapTrustedPersonState.released => (
    l10n.mmTrustedReleased,
    StatusTone.positive,
  ),
  MoneyMapTrustedPersonState.unrecognized => (
    l10n.mmTrustedNothing,
    StatusTone.neutral,
  ),
};

/// A contact's status on the owner side.
String moneyMapContactStatusLabel(
  AppLocalizations l10n,
  MoneyMapContactStatus s,
) => switch (s) {
  MoneyMapContactStatus.invited => l10n.mmContactInvited,
  MoneyMapContactStatus.accepted => l10n.mmContactAccepted,
  MoneyMapContactStatus.declined => l10n.mmContactDeclined,
  MoneyMapContactStatus.removed => l10n.mmContactRemoved,
  MoneyMapContactStatus.unrecognized => l10n.mmStateOther,
};

/// One access log row in words ([who] is the actor's name or "you").
String moneyMapAccessText(AppLocalizations l10n, MoneyMapAccessEntry e) {
  final String who = e.actorIsMe
      ? l10n.mmLogYou
      : (e.actorName ?? l10n.mmLogMontra);
  return switch (e.action) {
    MoneyMapAccessEntryAction.nominated => l10n.mmLogNominated(who),
    MoneyMapAccessEntryAction.accepted => l10n.mmLogAccepted(who),
    MoneyMapAccessEntryAction.declined => l10n.mmLogDeclined(who),
    MoneyMapAccessEntryAction.removed => l10n.mmLogRemoved(who),
    MoneyMapAccessEntryAction.sectionsChanged => l10n.mmLogSections(who),
    MoneyMapAccessEntryAction.requested => l10n.mmLogRequested(who),
    MoneyMapAccessEntryAction.denied => l10n.mmLogDenied(who),
    MoneyMapAccessEntryAction.requestCancelled => l10n.mmLogCancelled,
    MoneyMapAccessEntryAction.released => l10n.mmLogReleased,
    MoneyMapAccessEntryAction.viewed => l10n.mmLogViewed(who),
    MoneyMapAccessEntryAction.downloaded => l10n.mmLogDownloaded(who),
    MoneyMapAccessEntryAction.shared => l10n.mmLogShared(who),
    MoneyMapAccessEntryAction.shareRevoked => l10n.mmLogShareRevoked(who),
    MoneyMapAccessEntryAction.revoked => l10n.mmLogRevoked(who),
    MoneyMapAccessEntryAction.checkInSent => l10n.mmLogCheckInSent(
      '${e.attempt ?? 1}',
    ),
    MoneyMapAccessEntryAction.checkedIn => l10n.mmLogCheckedIn(who),
    MoneyMapAccessEntryAction.rulesSaved => l10n.mmLogRulesSaved(who),
    MoneyMapAccessEntryAction.unrecognized => l10n.mmStateOther,
  };
}

/// A live record's kind in words.
String moneyMapLiveKindLabel(AppLocalizations l10n, MoneyMapLiveKind k) =>
    switch (k) {
      MoneyMapLiveKind.account => l10n.mmLiveAccount,
      MoneyMapLiveKind.bill => l10n.mmLiveBill,
      MoneyMapLiveKind.subscription => l10n.mmLiveSubscription,
      MoneyMapLiveKind.recurringRule => l10n.mmLiveRecurring,
      MoneyMapLiveKind.ownedItem => l10n.mmLiveOwnedItem,
      MoneyMapLiveKind.iou => l10n.mmLiveIou,
      MoneyMapLiveKind.loan => l10n.mmLiveLoan,
      MoneyMapLiveKind.holding => l10n.mmLiveHolding,
      MoneyMapLiveKind.policy => l10n.mmLivePolicy,
      MoneyMapLiveKind.unrecognized => l10n.mmStateOther,
    };

/// A policy's kind (Insurance Tracker) in words (the Insurance screen's
/// words).
String moneyMapPolicyKindLabel(
  AppLocalizations l10n,
  MoneyMapLivePolicyKind k,
) => switch (k) {
  MoneyMapLivePolicyKind.termLife => l10n.insKindTermLife,
  MoneyMapLivePolicyKind.savingsLife => l10n.insKindSavingsLife,
  MoneyMapLivePolicyKind.health => l10n.insKindHealth,
  MoneyMapLivePolicyKind.personalAccident => l10n.insKindAccident,
  MoneyMapLivePolicyKind.criticalIllness => l10n.insKindCritical,
  MoneyMapLivePolicyKind.motor => l10n.insKindMotor,
  MoneyMapLivePolicyKind.home => l10n.insKindHome,
  MoneyMapLivePolicyKind.travel => l10n.insKindTravel,
  MoneyMapLivePolicyKind.other ||
  MoneyMapLivePolicyKind.unrecognized => l10n.insKindOther,
};

/// A policy's details on one line: its kind, the policy kind, the insurer
/// label and whether it is in grace or lapsed (as recorded). Labels only:
/// never a policy number or its last characters.
String moneyMapPolicyLine(AppLocalizations l10n, MoneyMapLive r) {
  final List<String> parts = <String>[
    moneyMapLiveKindLabel(l10n, r.kind),
    if (r.policyKind != null) moneyMapPolicyKindLabel(l10n, r.policyKind!),
    if ((r.detail ?? '').isNotEmpty) r.detail!,
    if (r.status == 'in_grace') l10n.insStatusInGrace,
    if (r.status == 'lapsed') l10n.insStatusLapsed,
    if (!r.available) l10n.mmNotAvailable,
  ];
  return parts.join(' · ');
}

/// A holding's type (Investments & Net Worth) in words (the Investments
/// screen's words).
String moneyMapHoldingTypeLabel(
  AppLocalizations l10n,
  MoneyMapLiveHoldingType t,
) => switch (t) {
  MoneyMapLiveHoldingType.fd => l10n.invTypeFd,
  MoneyMapLiveHoldingType.rd => l10n.invTypeRd,
  MoneyMapLiveHoldingType.ppf => l10n.invTypePpf,
  MoneyMapLiveHoldingType.epf => l10n.invTypeEpf,
  MoneyMapLiveHoldingType.nps => l10n.invTypeNps,
  MoneyMapLiveHoldingType.mutualFund => l10n.invTypeMutualFund,
  MoneyMapLiveHoldingType.stock => l10n.invTypeStock,
  MoneyMapLiveHoldingType.gold => l10n.invTypeGold,
  MoneyMapLiveHoldingType.realEstate => l10n.invTypeRealEstate,
  MoneyMapLiveHoldingType.other ||
  MoneyMapLiveHoldingType.unrecognized => l10n.invTypeOther,
};

/// A holding's value with its basis: "₹12,500 as of 1 Jul 2026", or "…
/// at cost" when no value is entered yet (the net invested amount).
String moneyMapHoldingValue(
  AppLocalizations l10n,
  MoneyMapLive r, {
  String? locale,
}) {
  final Money? amount = r.amount;
  if (amount == null) {
    return '';
  }
  final String text = moneyMapMoneyText(amount, locale);
  final String? asOf = r.valueAsOf;
  return switch (r.valueBasis) {
    MoneyMapLiveValueBasis.cost => l10n.mmHoldingAtCost(text),
    MoneyMapLiveValueBasis.recorded ||
    MoneyMapLiveValueBasis.unrecognized ||
    null =>
      asOf == null || asOf.isEmpty
          ? text
          : l10n.mmHoldingValueAsOf(text, moneyMapDayText(asOf, locale)),
  };
}

/// A holding's details on one line: its kind, type, institution label,
/// value (with its date, or at cost), the stale mark and a deposit's
/// maturity. Never a reference number.
String moneyMapHoldingLine(
  AppLocalizations l10n,
  MoneyMapLive r, {
  String? locale,
}) {
  final String value = moneyMapHoldingValue(l10n, r, locale: locale);
  final String? matures = r.maturesOn;
  final List<String> parts = <String>[
    moneyMapLiveKindLabel(l10n, r.kind),
    if (r.holdingType != null) moneyMapHoldingTypeLabel(l10n, r.holdingType!),
    if ((r.detail ?? '').isNotEmpty) r.detail!,
    if (value.isNotEmpty) value,
    if (r.valueStale ?? false) l10n.mmHoldingStale,
    if (matures != null && matures.isNotEmpty)
      l10n.mmHoldingMatures(moneyMapDayText(matures, locale)),
    if (!r.available) l10n.mmNotAvailable,
  ];
  return parts.join(' · ');
}

/// An open loan's type (Loans & EMI Planner) in words.
String moneyMapLoanTypeLabel(AppLocalizations l10n, MoneyMapLiveLoanType t) =>
    switch (t) {
      MoneyMapLiveLoanType.home => l10n.loansTypeHome,
      MoneyMapLiveLoanType.car => l10n.loansTypeCar,
      MoneyMapLiveLoanType.twoWheeler => l10n.loansTypeTwoWheeler,
      MoneyMapLiveLoanType.education => l10n.loansTypeEducation,
      MoneyMapLiveLoanType.personal => l10n.loansTypePersonal,
      MoneyMapLiveLoanType.gold => l10n.loansTypeGold,
      MoneyMapLiveLoanType.consumerDurable => l10n.loansTypeConsumerDurable,
      MoneyMapLiveLoanType.noCostEmi => l10n.loansTypeNoCostEmi,
      MoneyMapLiveLoanType.loanAgainstProperty =>
        l10n.loansTypeLoanAgainstProperty,
      MoneyMapLiveLoanType.other ||
      MoneyMapLiveLoanType.unrecognized => l10n.loansTypeOther,
    };

/// A `YYYY-MM-DD` date as a short date in [locale] (as given without a
/// locale, or when it cannot be read).
String moneyMapDayText(String day, String? locale) {
  final DateTime? d = DateTime.tryParse(day);
  return d == null || locale == null ? day : formatShortDate(d, locale: locale);
}

/// An amount in [locale] (the exact decimal and its currency code without
/// a locale, or when it cannot be formatted).
String moneyMapMoneyText(Money m, String? locale) {
  if (locale != null) {
    try {
      return MoneyFormatter.format(m, locale: locale);
    } on FormatException {
      // Falls through to the plain amount.
    }
  }
  return '${m.amount} ${m.currency}';
}

/// A pulled account's type in the interface language (the Accounts
/// screen's words); a type this app does not know reads as its words.
String moneyMapLiveAccountType(AppLocalizations l10n, String type) =>
    switch (type) {
      'cash' => l10n.accountTypeCash,
      'bank' => l10n.accountTypeBank,
      'savings' => l10n.accountTypeSavings,
      'credit_card' => l10n.accountTypeCreditCard,
      'debit_card' => l10n.accountTypeDebitCard,
      'prepaid_card' => l10n.accountTypePrepaidCard,
      'digital_wallet' => l10n.accountTypeDigitalWallet,
      'upi' => l10n.accountTypeUpi,
      'loan' => l10n.accountTypeLoan,
      'investment' => l10n.accountTypeInvestment,
      'household_ledger' => l10n.accountTypeHouseholdLedger,
      'custom' => l10n.accountTypeCustom,
      _ => type.replaceAll('_', ' '),
    };

/// How often a pulled bill, subscription or recurring rule repeats (the
/// schedule's words); a frequency this app does not know reads as its
/// words.
String moneyMapLiveFrequency(AppLocalizations l10n, String frequency) =>
    scheduleFrequencies.contains(frequency)
    ? frequencyLabel(l10n, frequency)
    : frequency.replaceAll('_', ' ');

/// A live record's details on one line (institution, type, last digits,
/// amount, frequency, next date or an IOU's promised date, direction).
/// With [locale], amounts and dates are formatted for it.
String moneyMapLiveLine(
  AppLocalizations l10n,
  MoneyMapLive r, {
  String? locale,
}) {
  if (r.kind == MoneyMapLiveKind.holding) {
    return moneyMapHoldingLine(l10n, r, locale: locale);
  }
  if (r.kind == MoneyMapLiveKind.policy) {
    return moneyMapPolicyLine(l10n, r);
  }
  final String? next = r.nextDate;
  final List<String> parts = <String>[
    moneyMapLiveKindLabel(l10n, r.kind),
    if ((r.detail ?? '').isNotEmpty) r.detail!,
    if (r.loanType != null) moneyMapLoanTypeLabel(l10n, r.loanType!),
    if ((r.accountType ?? '').isNotEmpty)
      moneyMapLiveAccountType(l10n, r.accountType!),
    if ((r.lastDigits ?? '').isNotEmpty) l10n.mmEnding(r.lastDigits!),
    if (r.amount != null) moneyMapMoneyText(r.amount!, locale),
    if ((r.frequency ?? '').isNotEmpty)
      moneyMapLiveFrequency(l10n, r.frequency!),
    if (next != null && next.isNotEmpty)
      switch (r.kind) {
        MoneyMapLiveKind.iou => l10n.mmLivePromised(
          moneyMapDayText(next, locale),
        ),
        MoneyMapLiveKind.loan => l10n.mmNextEmi(moneyMapDayText(next, locale)),
        _ => l10n.mmNextDate(moneyMapDayText(next, locale)),
      },
    if (r.direction == MoneyMapLiveDirection.owedToMe) l10n.mmOwedToYou,
    if (r.direction == MoneyMapLiveDirection.iOwe) l10n.mmYouOwe,
    if (!r.available) l10n.mmNotAvailable,
  ];
  return parts.join(' · ');
}

/// A typed entry's title: its label, else its kind or role.
String moneyMapEntryTitle(AppLocalizations l10n, MoneyMapFields f) {
  final String? label = f.label;
  if (label != null && label.isNotEmpty) {
    return label;
  }
  final String? t = f.typeValue ?? f.role;
  return t == null ? l10n.mmUntitled : moneyMapTypeLabel(l10n, t);
}

/// A typed entry's details on one line (with [locale], dates are formatted
/// for it).
String moneyMapFieldsLine(
  AppLocalizations l10n,
  MoneyMapFields f, {
  String? locale,
}) {
  final List<String> parts = <String>[
    if (f.typeValue != null && (f.label ?? '').isNotEmpty)
      moneyMapTypeLabel(l10n, f.typeValue!),
    if (f.role != null && (f.label ?? '').isNotEmpty)
      moneyMapTypeLabel(l10n, f.role!),
    if ((f.institution ?? '').isNotEmpty) f.institution!,
    if ((f.branch ?? '').isNotEmpty) f.branch!,
    if ((f.last4 ?? '').isNotEmpty) l10n.mmEnding(f.last4!),
    if ((f.nominee ?? '').isNotEmpty) l10n.mmNomineeIs(f.nominee!),
    if ((f.sumAssured ?? '').isNotEmpty) l10n.mmSumAssuredIs(f.sumAssured!),
    if ((f.renewalOn ?? '').isNotEmpty)
      l10n.mmRenewsOn(moneyMapDayText(f.renewalOn!, locale)),
    if ((f.location ?? '').isNotEmpty) l10n.mmKeptAt(f.location!),
    if ((f.phone ?? '').isNotEmpty) f.phone!,
    if ((f.email ?? '').isNotEmpty) f.email!,
    if ((f.frequency ?? '').isNotEmpty) f.frequency!,
    if (f.decision != null) moneyMapDecisionLabel(l10n, f.decision),
  ];
  return parts.join(' · ');
}

/// Field-level message for a Money Map form: secrets and masked
/// references get the Money Map wording, everything else the shared text.
String moneyMapFieldMessage(AppLocalizations l10n, Detail detail) =>
    switch (detail.code) {
      'contains_secret' => l10n.mmErrContainsSecret,
      'masked_only' => l10n.mmErrMaskedOnly,
      // Money Map's own codes first: another area may share a code name.
      _ => moneyMapDetailMessage(l10n, detail) ?? detailMessage(l10n, detail),
    };

/// Whether [error] is the server's `VERSION_CONFLICT`: the record changed
/// somewhere else after it was shown, so the change was not saved.
bool isMoneyMapVersionConflict(Object error) =>
    error is ApiException && error.code == ErrorObjectCode.versionConflict;

/// Whether [error] is the server's `NOT_FOUND`: the record was removed, or
/// it is not the user's (anything a person may not see answers not found).
bool isMoneyMapNotFound(Object? error) =>
    error is ApiException && error.code == ErrorObjectCode.notFound;

/// Whether [error] is `422 money_map_not_started`: the owner has not
/// started a map yet, so the screen shows the start explainer.
bool isMoneyMapNotStarted(Object? error) =>
    error is ApiException &&
    error.details.any((Detail d) => d.code == 'money_map_not_started');

/// What a failed Money Map change says: a stale edit says the record was
/// reloaded (the screens re-read it), refused fields say why in the user's
/// language (secrets, last 4 only, phone and email), anything else the
/// shared text.
String moneyMapErrorText(AppLocalizations l10n, Object error) {
  if (isMoneyMapVersionConflict(error)) {
    return l10n.mmVersionConflict;
  }
  if (error is ApiException &&
      error.code == ErrorObjectCode.validationError &&
      error.details.isNotEmpty) {
    return <String>{
      for (final Detail d in error.details) moneyMapFieldMessage(l10n, d),
    }.join('\n');
  }
  return describeError(l10n, error);
}

/// Whether [text] is a valid last-4 reference: 1 to 4 letters or digits
/// (anything else answers `masked_only`).
bool moneyMapLast4Valid(String text) =>
    RegExp(r'^[A-Za-z0-9]{1,4}$').hasMatch(text);

/// Per-field messages for a failed entry save, keyed by field name
/// (`body.fields.last4` -> `last4`), plus a general message. A stale edit
/// (`VERSION_CONFLICT`) is a general message saying it was reloaded.
(Map<String, String>, String?) moneyMapFormErrors(
  AppLocalizations l10n,
  Object error,
) {
  if (error is! ApiException) {
    return (const <String, String>{}, describeError(l10n, error));
  }
  if (isMoneyMapVersionConflict(error)) {
    return (const <String, String>{}, l10n.mmVersionConflict);
  }
  final Map<String, String> fields = <String, String>{};
  final List<String> other = <String>[];
  for (final Detail d in error.details) {
    final String? f = d.field;
    final String message = moneyMapFieldMessage(l10n, d);
    if (f != null && f.startsWith('body.fields.')) {
      fields.putIfAbsent(f.substring('body.fields.'.length), () => message);
    } else if (f != null && f.startsWith('body.')) {
      fields.putIfAbsent(f.substring('body.'.length), () => message);
    } else {
      other.add(message);
    }
  }
  if (fields.isEmpty && other.isEmpty) {
    return (fields, describeError(l10n, error));
  }
  return (fields, other.isEmpty ? null : other.join('\n'));
}

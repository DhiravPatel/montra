import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/insurance/data/insurance_api.dart';

/// Test data and a recording fake of [InsuranceApi] for the Insurance
/// Tracker tests.

const String policyId = '11111111-1111-4111-8111-111111111111';
const String claimId = '33333333-3333-4333-8333-333333333333';
const String paymentId = '44444444-4444-4444-8444-444444444444';
const String txId = '55555555-5555-4555-8555-555555555555';

Map<String, Object?> m(String amount, [String currency = 'INR']) =>
    <String, Object?>{
      'amount': amount,
      'amount_minor': (double.parse(amount) * 100).round(),
      'currency': currency,
    };

Map<String, Object?> termJson({
  int termNo = 1,
  String? premium = '12000.00',
  String? frequency = 'yearly',
  String? endOn = '2027-03-31',
  bool current = true,
}) => <String, Object?>{
  'term_no': termNo,
  'start_on': '2026-04-01',
  'end_on': ?endOn,
  'cover': m('500000.00'),
  'premium': premium == null ? null : m(premium),
  'frequency': premium == null ? null : frequency,
  'first_due_on': premium == null ? null : '2026-04-01',
  'grace_days': 30,
  'current': current,
};

Map<String, Object?> policyJson({
  String status = 'active',
  String kind = 'health',
  String label = 'Family floater',
  String? nextDueOn = '2026-12-01',
  bool termEnded = false,
  String? premium = '12000.00',
  int version = 3,
}) => <String, Object?>{
  'id': policyId,
  'kind': kind,
  'label': label,
  'insurer_label': 'Acme Health',
  'ref_last4': 'A1b2',
  'currency': 'INR',
  'covered_people': <Object?>['Asha', 'Ravi'],
  'nominees': <Object?>['Meera'],
  'status': status,
  'term_ended': termEnded,
  'term': termJson(premium: premium),
  'next_due_on': ?nextDueOn,
  'days_to_next_due': nextDueOn == null ? null : 10,
  'grace_ends_on': status == 'in_grace' ? '2026-12-31' : null,
  'lapsed_on': status == 'lapsed' ? '2027-01-01' : null,
  'days_to_end': 130,
  'premium_per_year': premium == null ? null : m(premium),
  'version': version,
  'created_at': '2026-04-01T00:00:00Z',
};

Map<String, Object?> paymentJson({bool taxHint = true}) => <String, Object?>{
  'id': paymentId,
  'term_no': 1,
  'due_on': '2026-04-01',
  'amount': m('12000.00'),
  'paid_on': '2026-04-02',
  'source': 'linked',
  'counts': true,
  'removed': false,
  'transaction': <String, Object?>{
    'id': txId,
    'local_date': '2026-04-02',
    'amount': m('12000.00'),
    'account_id': 'acc-1',
    'status': 'posted',
    'deleted': false,
  },
  'tax_saver': taxHint
      ? <String, Object?>{
          'year': 2026,
          'category': 'health_insurance_self_family',
        }
      : null,
  'created_at': '2026-04-02T00:00:00Z',
};

Map<String, Object?> claimJson({String status = 'filed'}) => <String, Object?>{
  'id': claimId,
  'policy_id': policyId,
  'claim_date': '2026-10-01',
  'what_for': 'Knee surgery',
  'claimed': m('80000.00'),
  'status': status,
  'documents': <Object?>[],
  'version': 1,
  'created_at': '2026-10-01T00:00:00Z',
};

Map<String, Object?> actionsJson({
  bool reinstate = false,
  bool renew = true,
  bool reopen = false,
  bool editTerms = true,
}) => <String, Object?>{
  'edit': true,
  'edit_terms': editTerms,
  'pay_premium': !reopen,
  'reinstate': reinstate,
  'renew': renew,
  'end': !reopen,
  'reopen': reopen,
  'add_claim': true,
  'delete': true,
};

InsurancePolicyDetail policyDetail({
  String status = 'active',
  bool reinstate = false,
  bool reopen = false,
  List<Object?>? claims,
  bool paid = true,
}) => InsurancePolicyDetail.fromJson(<String, Object?>{
  'policy': policyJson(status: status),
  'agent_label': 'Ravi (agent)',
  'agent_phone': '1800 123 4567',
  'notes': 'Card in the blue folder',
  'top_up_note': 'Super top-up of 10 lakh',
  'schedule': <Object?>[
    <String, Object?>{
      'due_on': '2026-04-01',
      'amount': m('12000.00'),
      'state': paid ? 'paid' : 'overdue',
      'grace_ends_on': '2026-05-01',
      'days_left': -230,
      'payment': paid ? paymentJson() : null,
    },
    <String, Object?>{
      'due_on': '2026-12-01',
      'amount': m('12000.00'),
      'state': 'upcoming',
      'grace_ends_on': '2026-12-31',
      'days_left': 10,
    },
  ],
  'payments': paid ? <Object?>[paymentJson()] : <Object?>[],
  'terms': <Object?>[termJson(termNo: 1, current: false), termJson(termNo: 2)],
  'claims': claims ?? <Object?>[claimJson()],
  'documents': <Object?>[],
  'renewal_defaults': <String, Object?>{
    'start_on': '2027-04-01',
    'end_on': '2028-03-31',
  },
  'actions': actionsJson(reinstate: reinstate, reopen: reopen),
  'disclaimer':
      'Montra records what you enter. It never contacts an insurer and never '
      'recommends a product or an amount of cover.',
});

Map<String, Object?> figureJson(String total, {String? target}) {
  final double t = double.parse(total);
  final double? g = target == null ? null : double.parse(target);
  return <String, Object?>{
    'total': m(total),
    'parts': <Object?>[
      <String, Object?>{
        'policy_id': policyId,
        'label': 'Family floater',
        'kind': 'health',
        'status': 'active',
        'cover': m(total),
      },
    ],
    'target': target == null ? null : m(target),
    'target_state': g == null
        ? 'none'
        : t >= g
        ? 'met'
        : 'below',
    'shortfall': g != null && t < g ? m((g - t).toStringAsFixed(2)) : null,
  };
}

InsuranceOverview overviewData({
  bool empty = false,
  String? lifeTarget,
  String? healthTarget,
}) => InsuranceOverview.fromJson(<String, Object?>{
  'today': '2026-11-21',
  'counts': <String, Object?>{
    'active': empty ? 0 : 2,
    'in_grace': empty ? 0 : 1,
    'lapsed': 0,
    'ended': 0,
  },
  'cover': empty
      ? <Object?>[]
      : <Object?>[
          <String, Object?>{
            'currency': 'INR',
            'life': figureJson('10000000.00', target: lifeTarget),
            'health': figureJson('500000.00', target: healthTarget),
            'life_formula': 'Life cover on record = Σ cover of term life …',
            'health_formula': 'Health cover on record = Σ cover of health …',
          },
        ],
  'premiums_per_year': empty
      ? <Object?>[]
      : <Object?>[
          <String, Object?>{
            'currency': 'INR',
            'total': m('18000.00'),
            'parts': <Object?>[
              <String, Object?>{
                'policy_id': policyId,
                'label': 'Floater monthly',
                'kind': 'health',
                'premium': m('1500.00'),
                'frequency': 'monthly',
                'times_per_year': 12,
                'per_year': m('18000.00'),
              },
            ],
            'single_premiums': 1,
            'formula': 'Premiums per year = Σ (premium × premiums per year)',
          },
        ],
  'upcoming': empty
      ? <Object?>[]
      : <Object?>[
          <String, Object?>{
            'policy_id': policyId,
            'label': 'Family floater',
            'insurer_label': 'Acme Health',
            'kind': 'health',
            'due_on': '2026-12-01',
            'amount': m('12000.00'),
            'state': 'upcoming',
            'days_left': 10,
            'grace_ends_on': '2026-12-31',
          },
        ],
  'ending_soon': <Object?>[],
  'disclaimer':
      'Montra records what you enter. It never contacts an insurer and never '
      'recommends a product or an amount of cover.',
});

InsuranceSummary summaryData({bool policies = true, bool upcoming = true}) =>
    InsuranceSummary.fromJson(<String, Object?>{
      'has_policies': policies,
      'counts': <String, Object?>{
        'active': 1,
        'in_grace': 0,
        'lapsed': 0,
        'ended': 0,
      },
      'upcoming': upcoming
          ? overviewData().upcoming
                .map((InsuranceUpcomingPremium u) => u.toJson())
                .toList()
          : <Object?>[],
      'more': 0,
    });

ApiException apiError(
  String code, {
  String? field,
  ErrorObjectCode error = ErrorObjectCode.domainRuleViolation,
}) => ApiException(
  kind: ApiErrorKind.server,
  code: error,
  details: <Detail>[Detail(code: code, message: 'English text', field: field)],
);

const ApiException versionConflict = ApiException(
  kind: ApiErrorKind.server,
  code: ErrorObjectCode.versionConflict,
  message: 'stale',
);

/// A recording [InsuranceApi]: reads answer the fixtures (or throw
/// [readError]); writes are recorded and answer [detail] (or throw
/// [failWith]).
class FakeInsuranceApi implements InsuranceApi {
  FakeInsuranceApi({
    InsuranceOverview? overview,
    InsurancePolicyDetail? detail,
    this.readError,
    this.failWith,
  }) : overviewValue = overview ?? overviewFixture(),
       detail = detail ?? policyDetail();

  static InsuranceOverview overviewFixture() => overviewData();

  InsuranceOverview overviewValue;
  InsurancePolicyDetail detail;
  ApiException? readError;
  ApiException? failWith;
  int gets = 0;
  int overviews = 0;
  final List<Object> writes = <Object>[];
  final List<String> keys = <String>[];
  List<InsurancePremiumCandidate> candidateList = <InsurancePremiumCandidate>[
    InsurancePremiumCandidate.fromJson(<String, Object?>{
      'transaction_id': txId,
      'local_date': '2026-11-30',
      'amount': m('12000.00'),
      'account_id': 'acc-1',
      'account_name': 'HDFC Savings',
      'description': 'Premium',
      'exact_amount': true,
      'days_from_due': -1,
    }),
  ];

  Future<T> _read<T>(T value) async {
    if (readError != null) {
      throw readError!;
    }
    return value;
  }

  Future<InsurancePolicyDetail> _write(Object call, {String? key}) async {
    writes.add(call);
    if (key != null) {
      keys.add(key);
    }
    if (failWith != null) {
      throw failWith!;
    }
    return detail;
  }

  @override
  Future<InsuranceOverview> overview() {
    overviews++;
    return _read(overviewValue);
  }

  @override
  Future<InsuranceSummary> summary() => _read(summaryFixture);

  InsuranceSummary summaryFixture = summaryData();

  @override
  Future<InsuranceOverview> setTarget(InsuranceCoverTargetInput input) async {
    writes.add(input);
    if (failWith != null) {
      throw failWith!;
    }
    return overviewValue;
  }

  @override
  Future<List<InsurancePolicy>> list({String status = 'open'}) =>
      _read(<InsurancePolicy>[detail.policy]);

  @override
  Future<InsurancePolicyDetail> create(
    InsurancePolicyInput input, {
    required String key,
  }) => _write(input, key: key);

  @override
  Future<InsurancePolicyDetail> get(String id) {
    gets++;
    return _read(detail);
  }

  @override
  Future<InsurancePolicyDetail> update(String id, Map<String, Object?> body) =>
      _write(<String, Object?>{'update': body});

  @override
  Future<void> delete(String id, int version) =>
      _write(<Object>['delete', version]);

  @override
  Future<InsurancePolicyDetail> reinstate(String id, int version) =>
      _write(<Object>['reinstate', version]);

  @override
  Future<InsurancePolicyDetail> end(String id, InsurancePolicyEndInput input) =>
      _write(input);

  @override
  Future<InsurancePolicyDetail> reopen(String id, int version) =>
      _write(<Object>['reopen', version]);

  @override
  Future<InsurancePolicyDetail> renew(
    String id,
    InsurancePolicyRenewInput input, {
    required String key,
  }) => _write(input, key: key);

  @override
  Future<InsurancePolicyDetail> pay(
    String id,
    InsurancePremiumPayInput input, {
    required String key,
  }) => _write(input, key: key);

  @override
  Future<InsurancePolicyDetail> removePayment(String id, String paymentId) =>
      _write(<Object>['removePayment', paymentId]);

  @override
  Future<List<InsurancePremiumCandidate>> candidates(
    String id, {
    required String dueOn,
  }) => _read(candidateList);

  @override
  Future<InsurancePolicyDetail> attach(String id, String fileId) =>
      _write(<Object>['attach', fileId]);

  @override
  Future<InsurancePolicyDetail> detach(String id, String fileId) =>
      _write(<Object>['detach', fileId]);

  @override
  Future<InsurancePolicyDetail> addClaim(
    String id,
    InsuranceClaimInput input, {
    required String key,
  }) => _write(input, key: key);

  @override
  Future<InsurancePolicyDetail> updateClaim(
    String claimId,
    Map<String, Object?> body,
  ) => _write(<String, Object?>{'updateClaim': body});

  @override
  Future<InsurancePolicyDetail> deleteClaim(String claimId, int version) =>
      _write(<Object>['deleteClaim', version]);

  @override
  Future<InsurancePolicyDetail> attachClaim(String claimId, String fileId) =>
      _write(<Object>['attachClaim', fileId]);

  @override
  Future<InsurancePolicyDetail> detachClaim(String claimId, String fileId) =>
      _write(<Object>['detachClaim', fileId]);

  InsuranceSettings settingsValue = const InsuranceSettings(
    remindInGrace: true,
    remindPolicyEnds: true,
    remindPremiumDue: true,
    version: 0,
  );

  @override
  Future<InsuranceSettings> settings() => _read(settingsValue);

  @override
  Future<InsuranceSettings> saveSettings(InsuranceSettingsInput input) async {
    writes.add(input);
    settingsValue = InsuranceSettings(
      remindInGrace: input.remindInGrace,
      remindPolicyEnds: input.remindPolicyEnds,
      remindPremiumDue: input.remindPremiumDue,
      version: input.version + 1,
    );
    return settingsValue;
  }
}

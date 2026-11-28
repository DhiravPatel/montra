import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/partial_patch.dart';
import 'package:montra_mobile/features/insurance/data/insurance_api.dart';

import '../../helpers/fakes.dart';
import 'insurance_fixtures.dart';

/// The requests `InsuranceApi` sends, checked on the wire: idempotency
/// keys on creates, the version on deletes, partial patches, and the
/// premium-candidates query.
void main() {
  late FakeHttpAdapter adapter;
  late InsuranceApi api;
  Object? answer;

  setUp(() {
    answer = envelope(policyDetail().toJson());
    adapter = FakeHttpAdapter(
      (RequestOptions o) async => jsonResponse(200, answer),
    );
    api = InsuranceApi(
      ApiClient(
        createApiDio(testConfig, adapter: adapter, enableLogging: false),
      ),
    );
  });

  RequestOptions sent() => adapter.requests.single;
  Map<String, Object?> body() => sent().data is String
      ? jsonDecode(sent().data as String) as Map<String, Object?>
      : sent().data as Map<String, Object?>;

  test('create sends the Idempotency-Key and the policy', () async {
    final InsurancePolicyDetail d = await api.create(
      const InsurancePolicyInput(
        kind: InsurancePolicyInputKind.health,
        label: 'Family floater',
        currency: 'INR',
        startOn: '2026-04-01',
        refLast4: 'A1b2',
        premium: '12000',
        frequency: InsurancePolicyInputFrequency.yearly,
        graceDays: 30,
      ),
      key: 'key-12345678',
    );
    expect(sent().method, 'POST');
    expect(sent().uri.path, '/api/v1/insurance/policies');
    expect(sent().headers['Idempotency-Key'], 'key-12345678');
    expect(body()['ref_last4'], 'A1b2');
    expect(body()['frequency'], 'yearly');
    expect(body().containsKey('end_on'), isFalse);
    expect(d.policy.label, 'Family floater');
  });

  test('a partial patch sends only what changed with the version', () async {
    final Map<String, Object?> patch = partialPatch(
      before: <String, Object?>{
        'label': 'Old',
        'nominees': <String>['A'],
      },
      after: <String, Object?>{
        'label': 'New',
        'nominees': <String>[],
        'version': 3,
      },
      textFields: const <String>{'label'},
    );
    await api.update(policyId, patch);
    expect(sent().method, 'PATCH');
    expect(sent().uri.path, '/api/v1/insurance/policies/$policyId');
    expect(body(), <String, Object?>{
      'label': 'New',
      'nominees': <Object?>[],
      'version': 3,
    });
  });

  test('delete sends the version as a query', () async {
    answer = envelope(<String, Object?>{'ok': true});
    await api.delete(policyId, 3);
    expect(sent().method, 'DELETE');
    expect(sent().uri.queryParameters, <String, String>{'version': '3'});
  });

  test(
    'paying with a recorded expense sends the account and the key',
    () async {
      await api.pay(
        policyId,
        const InsurancePremiumPayInput(
          dueOn: '2026-12-01',
          expense: InsurancePremiumExpenseInput(
            accountId: 'acc-1',
            paidOn: '2026-11-21',
          ),
        ),
        key: 'pay-key-1234',
      );
      expect(sent().uri.path, '/api/v1/insurance/policies/$policyId/premiums');
      expect(sent().headers['Idempotency-Key'], 'pay-key-1234');
      expect(body()['due_on'], '2026-12-01');
      expect(body()['expense'], <String, Object?>{
        'account_id': 'acc-1',
        'paid_on': '2026-11-21',
      });
      expect(body().containsKey('transaction_id'), isFalse);
    },
  );

  test('candidates ask for one due date', () async {
    answer = envelope(<Object?>[
      <String, Object?>{
        'transaction_id': txId,
        'local_date': '2026-11-30',
        'amount': m('12000.00'),
        'account_id': 'acc-1',
        'account_name': 'HDFC Savings',
        'exact_amount': true,
        'days_from_due': -1,
      },
    ]);
    final List<InsurancePremiumCandidate> l = await api.candidates(
      policyId,
      dueOn: '2026-12-01',
    );
    expect(
      sent().uri.path,
      '/api/v1/insurance/policies/$policyId/premium-candidates',
    );
    expect(sent().uri.queryParameters, <String, String>{
      'due_on': '2026-12-01',
    });
    expect(l.single.exactAmount, isTrue);
  });

  test('removing a payment and deleting a claim use their paths', () async {
    await api.removePayment(policyId, paymentId);
    expect(sent().method, 'DELETE');
    expect(
      sent().uri.path,
      '/api/v1/insurance/policies/$policyId/premiums/$paymentId',
    );
    adapter.requests.clear();
    await api.deleteClaim(claimId, 2);
    expect(sent().uri.path, '/api/v1/insurance/claims/$claimId');
    expect(sent().uri.queryParameters, <String, String>{'version': '2'});
  });

  test('renew and claims carry an Idempotency-Key', () async {
    await api.renew(
      policyId,
      const InsurancePolicyRenewInput(
        version: 3,
        startOn: '2027-04-01',
        endOn: '2028-03-31',
      ),
      key: 'renew-key-12',
    );
    expect(sent().headers['Idempotency-Key'], 'renew-key-12');
    adapter.requests.clear();
    await api.addClaim(
      policyId,
      const InsuranceClaimInput(
        claimDate: '2026-10-01',
        whatFor: 'Surgery',
        claimed: '80000',
      ),
      key: 'claim-key-12',
    );
    expect(sent().uri.path, '/api/v1/insurance/policies/$policyId/claims');
    expect(sent().headers['Idempotency-Key'], 'claim-key-12');
  });

  test('cover targets and settings', () async {
    answer = envelope(overviewData().toJson());
    await api.setTarget(
      const InsuranceCoverTargetInput(
        coverKind: InsuranceCoverTargetInputCoverKind.life,
        currency: 'INR',
        target: '',
      ),
    );
    expect(sent().method, 'PUT');
    expect(body(), <String, Object?>{
      'cover_kind': 'life',
      'currency': 'INR',
      'target': '',
    });
  });
}

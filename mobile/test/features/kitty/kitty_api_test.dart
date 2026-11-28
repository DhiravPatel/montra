import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/kitty/data/kitty_api.dart';

import '../../helpers/fakes.dart';
import '../../helpers/kitty_fakes.dart';

/// The requests `KittyApi` sends, checked on the wire.
void main() {
  late FakeHttpAdapter adapter;
  late KittyApi api;
  Object? answer;
  int status = 200;

  setUp(() {
    answer = envelope(kittyDetailJson());
    status = 200;
    adapter = FakeHttpAdapter(
      (RequestOptions o) async => jsonResponse(status, answer),
    );
    api = KittyApi(
      ApiClient(
        createApiDio(testConfig, adapter: adapter, enableLogging: false),
      ),
    );
  });

  RequestOptions sent() => adapter.requests.single;
  Map<String, Object?> body() => sent().data is String
      ? jsonDecode(sent().data as String) as Map<String, Object?>
      : sent().data as Map<String, Object?>;

  test('lists a group\'s kitties for a state', () async {
    answer = envelope(<Object?>[kittyJson()]);
    final List<KittyDto> list = await api.forGroup(kGroup, state: 'all');
    expect(sent().method, 'GET');
    expect(sent().uri.path, '/api/v1/groups/$kGroup/kitties');
    expect(sent().uri.queryParameters, <String, String>{'state': 'all'});
    expect(list.single.paidCount, 2);
  });

  test('creating a kitty sends the Idempotency-Key and the pledges', () async {
    await api.create(
      kGroup,
      const KittyInput(
        name: 'Goa food',
        pledgeMethod: KittyInputPledgeMethod.equal,
        pledgePerPerson: '5000.00',
        members: <KittyMemberInput>[KittyMemberInput(userId: kRavi)],
        start: true,
      ),
      key: 'kitty-key-123',
    );
    expect(sent().method, 'POST');
    expect(sent().headers['Idempotency-Key'], 'kitty-key-123');
    expect(body()['pledge_per_person'], '5000.00');
    expect(body()['start'], isTrue);
    expect((body()['members']! as List<Object?>).single, <String, Object?>{
      'user_id': kRavi,
    });
  });

  test('versioned steps post the version to their own path', () async {
    await api.step(kKitty, KittyStep.acceptHolding, version: 4);
    expect(sent().uri.path, '/api/v1/kitties/$kKitty/accept-holding');
    expect(body(), <String, Object?>{'version': 4});
  });

  test('a contribution answer carries the contribution version', () async {
    await api.answerContribution(
      kKitty,
      'con-1',
      KittyContributionAnswer.voidIt,
      const KittyContributionAction(version: 2, reason: 'Counted twice'),
    );
    expect(sent().uri.path, '/api/v1/kitties/$kKitty/contributions/con-1/void');
    expect(body(), <String, Object?>{'version': 2, 'reason': 'Counted twice'});
  });

  test('a cash count by notes is idempotent', () async {
    await api.countCash(
      kKitty,
      const KittyCashCountInput(
        lines: <KittyCountLineInput>[
          KittyCountLineInput(
            kind: KittyCountLineInputKind.note,
            value: '500.00',
            quantity: 12,
          ),
        ],
      ),
      key: 'count-key-123',
    );
    expect(sent().uri.path, '/api/v1/kitties/$kKitty/cash-counts');
    expect(sent().headers['Idempotency-Key'], 'count-key-123');
    expect((body()['lines']! as List<Object?>).single, <String, Object?>{
      'kind': 'note',
      'value': '500.00',
      'quantity': 12,
    });
  });

  test('the close plan can be previewed for another rule', () async {
    answer = envelope(closePlanJson(rule: 'return_equally'));
    final KittyClosePlanDto p = await api.closePlan(
      kKitty,
      rule: 'return_equally',
    );
    expect(sent().uri.path, '/api/v1/kitties/$kKitty/close-plan');
    expect(sent().uri.queryParameters, <String, String>{
      'rule': 'return_equally',
    });
    expect(p.sum.amountMinor, 0);
    expect(p.lines, hasLength(3));
  });

  test('a settlement answer and the holder account', () async {
    await api.answerSettlement(
      kKitty,
      'set-1',
      KittySettlementAnswer.report,
      const KittySettlementAction(
        version: 1,
        method: KittySettlementActionMethod.upi,
      ),
    );
    expect(sent().uri.path, '/api/v1/kitties/$kKitty/settlements/set-1/report');
    expect(body(), <String, Object?>{'version': 1, 'method': 'upi'});
    adapter.requests.clear();
    await api.setHolderAccount(kKitty);
    expect(sent().method, 'PUT');
    expect(body(), <String, Object?>{});
  });

  test('a kitty the user may not see answers not found', () async {
    status = 404;
    answer = errorBody(ErrorObjectCode.notFound);
    await expectLater(
      api.get(kKitty),
      throwsA(
        isA<ApiException>().having(
          (ApiException e) => e.code,
          'code',
          ErrorObjectCode.notFound,
        ),
      ),
    );
  });
}

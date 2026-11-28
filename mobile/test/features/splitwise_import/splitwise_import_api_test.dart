import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/splitwise_import/data/splitwise_import_api.dart';

import '../../helpers/fakes.dart';
import '../../helpers/group_money_fakes.dart';
import 'splitwise_fakes.dart';

/// The requests `SplitwiseImportApi` sends, checked on the wire.
void main() {
  late FakeHttpAdapter adapter;
  late SplitwiseImportApi api;
  Object? answer;
  int status = 200;

  setUp(() {
    answer = envelope(batchJson());
    status = 200;
    adapter = FakeHttpAdapter(
      (RequestOptions o) async => jsonResponse(status, answer),
    );
    api = SplitwiseImportApi(
      ApiClient(
        createApiDio(testConfig, adapter: adapter, enableLogging: false),
      ),
    );
  });

  RequestOptions sent() => adapter.requests.single;
  Map<String, Object?> body() => sent().data is String
      ? jsonDecode(sent().data as String) as Map<String, Object?>
      : sent().data as Map<String, Object?>;

  test('lists the group\'s imports', () async {
    answer = envelope(<Object?>[summary().toJson()]);
    final List<SplitwiseBatchSummaryDto> list = await api.list(gid);
    expect(sent().method, 'GET');
    expect(sent().uri.path, '/api/v1/groups/$gid/splitwise-imports');
    expect(list.single.canUndo, isTrue);
  });

  test('reading a file sends the upload and an Idempotency-Key', () async {
    status = 201;
    final SplitwiseBatchDto b = await api.create(
      gid,
      'file-1',
      key: 'swi-key-12345',
    );
    expect(sent().method, 'POST');
    expect(sent().uri.path, '/api/v1/groups/$gid/splitwise-imports');
    expect(sent().headers['Idempotency-Key'], 'swi-key-12345');
    expect(body(), <String, Object?>{'file_id': 'file-1'});
    expect(b.members, hasLength(3));
    expect(b.members.first.suggested, isTrue);
  });

  test('mapping a name and entering a rate patch with the version', () async {
    await api.update(
      gid,
      kBatch,
      const SplitwiseUpdateInput(
        members: <String, String>{'Ravi K': ravi},
        rates: <String, String>{'USD': '83.5'},
        version: 3,
      ),
    );
    expect(sent().method, 'PATCH');
    expect(sent().uri.path, '/api/v1/groups/$gid/splitwise-imports/$kBatch');
    expect(body(), <String, Object?>{
      'members': <String, Object?>{'Ravi K': ravi},
      'rates': <String, Object?>{'USD': '83.5'},
      'version': 3,
    });
  });

  for (final (SplitwiseImportStep step, String path)
      in <(SplitwiseImportStep, String)>[
        (SplitwiseImportStep.confirm, 'confirm'),
        (SplitwiseImportStep.undo, 'undo'),
        (SplitwiseImportStep.discard, 'discard'),
      ]) {
    test('$path posts the version to its own path', () async {
      await api.step(gid, kBatch, step, version: 7);
      expect(sent().method, 'POST');
      expect(
        sent().uri.path,
        '/api/v1/groups/$gid/splitwise-imports/$kBatch/$path',
      );
      expect(body(), <String, Object?>{'version': 7});
    });
  }

  test('a refused confirm surfaces its coded detail', () async {
    status = 422;
    answer = errorBody(
      ErrorObjectCode.domainRuleViolation,
      details: <Map<String, Object?>>[
        <String, Object?>{
          'code': 'splitwise_members_unmapped',
          'message': 'x',
          'params': <String, Object?>{'names': 'Kabir', 'count': '1'},
        },
      ],
    );
    await expectLater(
      api.step(gid, kBatch, SplitwiseImportStep.confirm, version: 3),
      throwsA(
        isA<ApiException>().having(
          (ApiException e) => e.details.single.code,
          'code',
          'splitwise_members_unmapped',
        ),
      ),
    );
  });
}

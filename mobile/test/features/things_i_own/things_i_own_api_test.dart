import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';

import '../../helpers/fakes.dart';
import '../../helpers/things_i_own_fakes.dart';

/// The requests `ThingsIOwnApi` sends, checked on the wire.
void main() {
  late FakeHttpAdapter adapter;
  late ThingsIOwnApi api;
  Object? answer;

  setUp(() {
    answer = envelope(ownedDetailJson());
    adapter = FakeHttpAdapter(
      (RequestOptions o) async => jsonResponse(200, answer),
    );
    api = ThingsIOwnApi(
      ApiClient(
        createApiDio(testConfig, adapter: adapter, enableLogging: false),
      ),
    );
  });

  RequestOptions sent() => adapter.requests.single;
  Map<String, Object?> body() => sent().data is String
      ? jsonDecode(sent().data as String) as Map<String, Object?>
      : sent().data as Map<String, Object?>;

  test('the list sends the filter, room, search and cursor', () async {
    answer = <String, Object?>{
      'data': <Object?>[ownedItemJson()],
      'meta': <String, Object?>{
        'request_id': 'r',
        'timestamp': '2026-11-17T10:00:00Z',
        'next_cursor': 'c2',
      },
    };
    final CursorPage<OwnedItem> page = await api.list(
      filter: 'warranty_ending',
      room: 'Bedroom',
      q: 'pixel',
    );
    expect(sent().uri.path, '/api/v1/owned-items');
    expect(sent().uri.queryParameters, <String, String>{
      'filter': 'warranty_ending',
      'room': 'Bedroom',
      'q': 'pixel',
      'limit': '50',
    });
    expect(page.items.single.name, 'Pixel phone');
    expect(page.nextCursor, 'c2');
  });

  test('creating sends the Idempotency-Key and the source', () async {
    await api.create(
      const OwnedItemInput(transactionId: 'tx-1', returnWindowDays: 10),
      key: 'key-own-12345678',
    );
    expect(sent().method, 'POST');
    expect(sent().uri.path, '/api/v1/owned-items');
    expect(sent().headers['Idempotency-Key'], 'key-own-12345678');
    expect(body(), <String, Object?>{
      'transaction_id': 'tx-1',
      'return_window_days': 10,
    });
  });

  test('prefill asks for exactly the given source', () async {
    answer = envelope(<String, Object?>{
      'existing_items': <Object?>[],
      'invoice_file_ids': <String>[],
      'wishlist_item_id': 'w-1',
    });
    await api.prefill(wishlistItemId: 'w-1');
    expect(sent().uri.path, '/api/v1/owned-items/prefill');
    expect(sent().uri.queryParameters, <String, String>{
      'wishlist_item_id': 'w-1',
    });
  });

  test('removing a part sends the item version as a query', () async {
    await api.removeCoverage('own-1', 'cov-1', version: 4);
    expect(sent().method, 'DELETE');
    expect(sent().uri.path, '/api/v1/owned-items/own-1/coverages/cov-1');
    expect(sent().uri.queryParameters, <String, String>{'version': '4'});
  });

  test('"Used it" sends an Idempotency-Key and no version', () async {
    await api.checkIn(
      'own-1',
      const OwnedCheckInInput(recordedOn: '2026-11-17'),
      key: 'key-use-12345678',
    );
    expect(sent().uri.path, '/api/v1/owned-items/own-1/check-ins');
    expect(sent().headers['Idempotency-Key'], 'key-use-12345678');
    expect(body(), <String, Object?>{'recorded_on': '2026-11-17'});
  });

  test('a claim change sends the claim version', () async {
    await api.updateClaim(
      'own-1',
      'claim-1',
      const OwnedClaimPatch(version: 2, status: OwnedClaimPatchStatus.repaired),
    );
    expect(sent().method, 'PATCH');
    expect(sent().uri.path, '/api/v1/owned-items/own-1/claims/claim-1');
    expect(body(), <String, Object?>{'version': 2, 'status': 'repaired'});
  });

  test('a claim pack is created without a link; access is separate', () async {
    answer = envelope(claimPackJson());
    final OwnedClaimPack pack = await api.createClaimPack(
      'own-1',
      const OwnedClaimPackInput(
        parts: <OwnedClaimPackInputPartsItem>[
          OwnedClaimPackInputPartsItem.invoice,
        ],
      ),
      key: 'key-pack-12345678',
    );
    expect(sent().uri.path, '/api/v1/owned-items/own-1/claim-packs');
    expect(sent().headers['Idempotency-Key'], 'key-pack-12345678');
    expect(body(), <String, Object?>{
      'parts': <Object?>['invoice'],
    });
    expect(jsonEncode(pack.toJson()), isNot(contains('http')));
    adapter.requests.clear();
    answer = envelope(<String, Object?>{
      'url': 'http://localhost:8080/api/v1/files/file-pack/content?sig=s',
      'expires_at': '2026-11-17T10:05:00Z',
      'content_type': 'application/pdf',
      'filename': 'claim-pack.pdf',
      'variant': 'original',
    });
    final Access a = await api.claimPackAccess('own-1', pack.id);
    expect(sent().method, 'POST');
    expect(
      sent().uri.path,
      '/api/v1/owned-items/own-1/claim-packs/pack-1/access',
    );
    expect(a.contentType, 'application/pdf');
  });

  test('the regret check is answered through Think Twice', () async {
    answer = envelope(<String, Object?>{});
    try {
      await api.answerRegretCheck(
        'w-1',
        const WishlistReviewInput(
          version: 6,
          answer: WishlistReviewInputAnswer.worthIt,
        ),
      );
    } on Object {
      // The decoded answer is not under test here.
    }
    expect(sent().uri.path, '/api/v1/think-twice/items/w-1/review');
    expect(body(), <String, Object?>{'version': 6, 'answer': 'worth_it'});
  });

  test('the prompt dismissal names the transaction', () async {
    answer = envelope(<String, Object?>{'ok': true});
    await api.dismissTrackPrompt('tx-1');
    expect(sent().uri.path, '/api/v1/owned-items/track-prompt/dismissals');
    expect(body(), <String, Object?>{'transaction_id': 'tx-1'});
  });

  test('the inventory asks for its grouping and valuation', () async {
    answer = envelope(inventory().toJson());
    final Inventory inv = await api.inventory(
      groupBy: 'category',
      valuation: 'purchase',
    );
    expect(sent().uri.path, '/api/v1/owned-items/inventory');
    expect(sent().uri.queryParameters, <String, String>{
      'group_by': 'category',
      'valuation': 'purchase',
    });
    expect(inv.totals.first.estimated, isTrue);
  });
}

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/interceptors/feature_usage_interceptor.dart';

import '../../helpers/fakes.dart';

void main() {
  late List<AnalyticsEventInputFeature> used;
  late DateTime now;
  late FakeHttpAdapter adapter;
  late ApiClient client;

  setUp(() {
    used = <AnalyticsEventInputFeature>[];
    now = DateTime.utc(2026, 11, 13, 10);
    adapter = FakeHttpAdapter(
      (RequestOptions o) async =>
          jsonResponse(201, envelope(<String, Object?>{})),
    );
    final Dio dio =
        createApiDio(testConfig, adapter: adapter, enableLogging: false)
          ..interceptors.add(
            FeatureUsageInterceptor(onFeatureUsed: used.add, clock: () => now),
          );
    client = ApiClient(dio);
  });

  Future<void> send(
    ApiEndpoint endpoint, {
    Map<String, String> pathParameters = const <String, String>{},
  }) => client.send<Object?>(
    endpoint,
    body: const <String, Object?>{},
    pathParameters: pathParameters,
    decode: (_) => null,
  );

  test('a successful POST /transactions counts transaction_created', () async {
    await send(ApiEndpoints.createTransaction);
    expect(used, <AnalyticsEventInputFeature>[
      AnalyticsEventInputFeature.transactionCreated,
    ]);
  });

  test('the concrete path is never used, only the template', () async {
    await send(
      ApiEndpoints.createGroupExpense,
      pathParameters: <String, String>{'id': 'grp-123'},
    );
    expect(used, <AnalyticsEventInputFeature>[
      AnalyticsEventInputFeature.groupExpenseCreated,
    ]);
  });

  test('a failed request counts nothing', () async {
    adapter.handler = (RequestOptions o) async =>
        jsonResponse(422, errorBody(ErrorObjectCode.validationError));
    await expectLater(
      send(ApiEndpoints.createTransaction),
      throwsA(isA<ApiException>()),
    );
    adapter.handler = (RequestOptions o) async =>
        throw DioException.connectionError(
          requestOptions: o,
          reason: 'offline',
        );
    await expectLater(
      send(ApiEndpoints.createTransaction),
      throwsA(isA<ApiException>()),
    );
    expect(used, isEmpty);
  });

  test('reads and other requests count nothing, nor does the analytics '
      'request itself', () async {
    adapter.handler = (RequestOptions o) async =>
        jsonResponse(200, envelope(<Object?>[]));
    await client.send(ApiEndpoints.listTransactions, decode: (_) => null);
    adapter.handler = (RequestOptions o) async =>
        ResponseBody.fromString('', 204);
    await client.sendNoContent(
      ApiEndpoints.recordAnalyticsEvents,
      body: const <String, Object?>{},
    );
    expect(used, isEmpty);
  });

  test('GET /search counts at most once a minute', () async {
    adapter.handler = (RequestOptions o) async =>
        jsonResponse(200, envelope(<String, Object?>{}));
    Future<void> search() =>
        client.send<Object?>(ApiEndpoints.search, decode: (_) => null);
    await search();
    now = now.add(const Duration(seconds: 30));
    await search();
    now = now.add(const Duration(seconds: 29));
    await search();
    expect(used, <AnalyticsEventInputFeature>[
      AnalyticsEventInputFeature.searchUsed,
    ]);
    now = now.add(const Duration(seconds: 1));
    await search();
    expect(used, hasLength(2));
  });

  test('every feature in the table is an endpoint the app calls', () {
    final Set<String> calls = <String>{
      for (final ApiEndpoint e in ApiEndpoints.all) '${e.method} ${e.path}',
    };
    expect(FeatureUsageInterceptor.features, hasLength(24));
    for (final String key in FeatureUsageInterceptor.features.keys) {
      expect(calls, contains(key));
    }
    expect(
      FeatureUsageInterceptor.features.values.toSet(),
      hasLength(AnalyticsEventInputFeature.values.length - 1),
    );
  });

  test('the app client reports features only when asked to', () async {
    final List<AnalyticsEventInputFeature> seen =
        <AnalyticsEventInputFeature>[];
    final ApiClient withAnalytics = ApiClient(
      createApiDio(
        testConfig,
        adapter: adapter,
        enableLogging: false,
        onFeatureUsed: seen.add,
      ),
    );
    await withAnalytics.send(
      ApiEndpoints.createBudget,
      body: const <String, Object?>{},
      decode: (_) => null,
    );
    expect(seen, <AnalyticsEventInputFeature>[
      AnalyticsEventInputFeature.budgetCreated,
    ]);
  });
}

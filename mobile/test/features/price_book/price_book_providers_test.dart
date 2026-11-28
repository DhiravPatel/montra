import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/price_book/application/price_book_providers.dart';
import 'package:montra_mobile/features/price_book/data/price_book_api.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/price_book_fakes.dart';

/// Price Book providers: changes send the displayed version, writes bump
/// the revision so lists are read again, the answer becomes the state, and
/// a version conflict is left to the screen (which reloads).
void main() {
  late MockPriceBookApi api;
  late ProviderContainer container;

  setUpAll(registerPriceBookFallbacks);

  setUp(() {
    api = MockPriceBookApi();
    container = ProviderContainer(
      retry: (int retryCount, Object error) => null,
      overrides: <Override>[
        priceBookApiProvider.overrideWithValue(api),
        ...signedInOverrides(),
      ],
    );
    addTearDown(container.dispose);
    when(() => api.get('prod-1')).thenAnswer((_) async => detail());
  });

  Future<TrackedProductController> loaded() async {
    final ProviderSubscription<AsyncValue<TrackedProductDetail>> sub = container
        .listen(trackedProductProvider('prod-1'), (_, _) {});
    addTearDown(sub.close);
    await container.read(trackedProductProvider('prod-1').future);
    return container.read(trackedProductProvider('prod-1').notifier);
  }

  test('adding a price keeps the answer and bumps the revision', () async {
    final TrackedProductController c = await loaded();
    final int before = container.read(priceBookRevisionProvider);
    when(() => api.addPoint('prod-1', any(), key: any(named: 'key')))
        .thenAnswer(
          (_) async => PricePointResult.fromJson(<String, Object?>{
            'point': pointJson(usual: usualJson()),
            'product': detailJson(version: 4),
          }),
        );
    final PricePointResult r = await c.addPoint(
      const PricePointInput(paid: '164.00'),
      key: 'key-12345678',
    );
    expect(r.point.usual!.triggered, isTrue);
    expect(container.read(priceBookRevisionProvider), before + 1);
    expect(container.read(trackedProductProvider('prod-1')).value!.version, 4);
  });

  test('archive and point deletes send the displayed versions', () async {
    final TrackedProductController c = await loaded();
    when(() => api.archive('prod-1', version: 3))
        .thenAnswer((_) async => detail(archived: true));
    await c.archive();
    verify(() => api.archive('prod-1', version: 3)).called(1);

    when(() => api.deletePoint('pt-1', version: 1))
        .thenAnswer((_) async => detail(points: <Map<String, Object?>>[]));
    final PricePoint point = PricePoint.fromJson(pointJson());
    await c.deletePoint(point);
    verify(() => api.deletePoint('pt-1', version: 1)).called(1);
    expect(
      container.read(trackedProductProvider('prod-1')).value!.points,
      isEmpty,
    );
  });

  test('a version conflict reaches the caller', () async {
    final TrackedProductController c = await loaded();
    when(() => api.restore('prod-1', version: 3))
        .thenThrow(serverError(ErrorObjectCode.versionConflict, status: 409));
    await expectLater(c.restore(), throwsA(isA<ApiException>()));
  });

  test('settings save with version 0 before the first save', () async {
    when(() => api.settings()).thenAnswer((_) async => priceBookSettings());
    when(() => api.updateSettings(any()))
        .thenAnswer((_) async => priceBookSettings(version: 1, threshold: 20));
    final ProviderSubscription<AsyncValue<PriceBookSettings>> sub = container
        .listen(priceBookSettingsProvider, (_, _) {});
    addTearDown(sub.close);
    await container.read(priceBookSettingsProvider.future);
    await container
        .read(priceBookSettingsProvider.notifier)
        .save(threshold: 20, insights: false);
    final PriceBookSettingsInput sent =
        verify(() => api.updateSettings(captureAny())).captured.single
            as PriceBookSettingsInput;
    expect(sent.version, 0);
    expect(sent.hintThresholdPct, 20);
    expect(sent.hintInsights, isFalse);
    expect(container.read(priceBookSettingsProvider).value!.version, 1);
  });

  test('a saved snapshot reloads My inflation and its history', () async {
    when(() => api.inflation()).thenAnswer((_) async => myInflation());
    when(() => api.snapshots()).thenAnswer((_) async => <InflationSnapshot>[]);
    final ProviderSubscription<AsyncValue<MyInflation>> sub = container.listen(
      myInflationProvider,
      (_, _) {},
    );
    addTearDown(sub.close);
    await container.read(myInflationProvider.future);
    when(() => api.saveSnapshot('INR', key: any(named: 'key'))).thenAnswer(
      (_) async => InflationSnapshot.fromJson(<String, Object?>{
        'id': 's-1',
        'currency': 'INR',
        'as_of': '2026-11-17',
        'rate_basis_points': 600,
        'product_count': 2,
        'created_at': '2026-11-17T10:00:00Z',
        'result': myInflation().currencies.single.toJson(),
      }),
    );
    await container
        .read(priceBookActionsProvider)
        .saveSnapshot('INR', key: 'key-12345678');
    await container.read(myInflationProvider.future);
    verify(() => api.inflation()).called(2);
  });

  test('the list query asks for the status and search', () async {
    when(
      () => api.list(
        q: any(named: 'q'),
        group: any(named: 'group'),
        status: any(named: 'status'),
        fuel: any(named: 'fuel'),
      ),
    ).thenAnswer((_) async => <TrackedProduct>[product()]);
    final ProviderSubscription<AsyncValue<List<TrackedProduct>>> sub = container
        .listen(
          priceListProvider(const PriceListQuery(status: 'all', q: 'milk')),
          (_, _) {},
        );
    addTearDown(sub.close);
    final List<TrackedProduct> list = await container.read(
      priceListProvider(const PriceListQuery(status: 'all', q: 'milk')).future,
    );
    expect(list, hasLength(1));
    verify(() => api.list(q: 'milk', status: 'all')).called(1);
  });
}

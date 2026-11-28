import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart'
    show AsyncNotifierProviderFamily, FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/price_book/data/price_book_api.dart';

/// Bumped after every Price Book write so the list, product pages, My
/// inflation, vehicle fuel and receipt suggestions are read again. Starts
/// over for each signed-in user.
final NotifierProvider<PriceBookRevision, int> priceBookRevisionProvider =
    NotifierProvider<PriceBookRevision, int>(PriceBookRevision.new);

/// See [priceBookRevisionProvider].
class PriceBookRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Price Book data as stale.
  void bump() => state++;
}

/// What the list shows: a status, and optionally search text.
@immutable
class PriceListQuery {
  /// Creates the query.
  const PriceListQuery({this.status = 'active', this.q});

  /// `active`, `archived` or `all`.
  final String status;

  /// Name or group search text.
  final String? q;

  @override
  bool operator ==(Object other) =>
      other is PriceListQuery && other.status == status && other.q == q;

  @override
  int get hashCode => Object.hash(status, q);
}

/// Tracked products for one query (by group, then name; not paged).
final FutureProviderFamily<List<TrackedProduct>, PriceListQuery>
priceListProvider = FutureProvider.autoDispose
    .family<List<TrackedProduct>, PriceListQuery>((
      Ref ref,
      PriceListQuery query,
    ) {
      ref.watch(priceBookRevisionProvider);
      return ref
          .read(priceBookApiProvider)
          .list(q: query.q, status: query.status);
    });

/// Active products, for pickers (receipt lines, "Add to Price Book" and
/// a vehicle's fuel).
final FutureProvider<List<TrackedProduct>> activeProductsProvider =
    FutureProvider.autoDispose<List<TrackedProduct>>((Ref ref) {
      ref.watch(priceBookRevisionProvider);
      return ref.read(priceBookApiProvider).list(status: 'active');
    });

/// One product with its points, chart, changes and pack-size changes.
final AsyncNotifierProviderFamily<
  TrackedProductController,
  TrackedProductDetail,
  String
>
trackedProductProvider = AsyncNotifierProvider.autoDispose
    .family<TrackedProductController, TrackedProductDetail, String>(
      TrackedProductController.new,
    );

/// Loads a product and changes it. Changes send the displayed `version`,
/// so a change made elsewhere answers `VERSION_CONFLICT` instead of being
/// overwritten (the caller reloads). Creates take an idempotency key from
/// the caller.
class TrackedProductController extends AsyncNotifier<TrackedProductDetail> {
  /// Creates the controller for [productId].
  TrackedProductController(this.productId);

  /// The product.
  final String productId;

  PriceBookApi get _api => ref.read(priceBookApiProvider);

  int get _version => state.requireValue.version;

  @override
  Future<TrackedProductDetail> build() {
    ref.watch(priceBookRevisionProvider);
    return _api.get(productId);
  }

  /// Replaces the fields and capture rules ([input] gets the version).
  Future<TrackedProductDetail> save(
    TrackedProductUpdate Function(int version) input,
  ) => _apply(() => _api.update(productId, input(_version)));

  /// Archives the product (points are kept).
  Future<TrackedProductDetail> archive() =>
      _apply(() => _api.archive(productId, version: _version));

  /// Restores an archived product.
  Future<TrackedProductDetail> restore() =>
      _apply(() => _api.restore(productId, version: _version));

  /// Adds a price (bought or a price check); the answer carries the
  /// usual-price hint of the new point.
  Future<PricePointResult> addPoint(
    PricePointInput input, {
    required String key,
  }) async {
    final PricePointResult result = await _api.addPoint(
      productId,
      input,
      key: key,
    );
    _settle(result.product);
    return result;
  }

  /// Adds a fuel fill-up.
  Future<FuelFillResult> addFill(
    FuelFillInput input, {
    required String key,
  }) async {
    final FuelFillResult result = await _api.addFill(
      productId,
      input,
      key: key,
    );
    _settle(result.product);
    return result;
  }

  /// Changes a point ([input] carries the point's own version).
  Future<PricePointResult> updatePoint(
    String pointId,
    PricePointUpdate input,
  ) async {
    final PricePointResult result = await _api.updatePoint(pointId, input);
    _settle(result.product);
    return result;
  }

  /// Deletes a point entered by mistake.
  Future<TrackedProductDetail> deletePoint(PricePoint point) =>
      _apply(() => _api.deletePoint(point.id, version: point.version));

  /// Reads the product again (after a version conflict).
  Future<void> reload() async {
    ref.invalidateSelf();
    try {
      await future;
    } on Object {
      // Shown by the screen state.
    }
  }

  void _settle(TrackedProductDetail product) {
    final PriceBookRevision revision = ref.read(
      priceBookRevisionProvider.notifier,
    );
    if (ref.mounted) {
      state = AsyncData<TrackedProductDetail>(product);
    }
    revision.bump();
  }

  Future<TrackedProductDetail> _apply(
    Future<TrackedProductDetail> Function() request,
  ) async {
    final PriceBookRevision revision = ref.read(
      priceBookRevisionProvider.notifier,
    );
    final TrackedProductDetail updated = await request();
    if (ref.mounted) {
      state = AsyncData<TrackedProductDetail>(updated);
    }
    revision.bump();
    return updated;
  }
}

/// My inflation per currency, with the table it comes from.
final FutureProvider<MyInflation> myInflationProvider =
    FutureProvider.autoDispose<MyInflation>((Ref ref) {
      ref
        ..watch(priceBookRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(priceBookApiProvider).inflation();
    });

/// Saved My inflation snapshots (newest first), all currencies.
final FutureProvider<List<InflationSnapshot>> inflationSnapshotsProvider =
    FutureProvider.autoDispose<List<InflationSnapshot>>((Ref ref) {
      ref.watch(priceBookRevisionProvider);
      return ref.read(priceBookApiProvider).snapshots();
    });

/// Things I Own items that can carry fuel.
final FutureProvider<List<FuelVehicle>> fuelVehiclesProvider =
    FutureProvider.autoDispose<List<FuelVehicle>>((Ref ref) {
      ref.watch(priceBookRevisionProvider);
      return ref.read(priceBookApiProvider).vehicles();
    });

/// One vehicle's mileage, cost per km, monthly spend and fills.
final FutureProviderFamily<VehicleFuel, String> vehicleFuelProvider =
    FutureProvider.autoDispose.family<VehicleFuel, String>((
      Ref ref,
      String vehicleItemId,
    ) {
      ref.watch(priceBookRevisionProvider);
      return ref.read(priceBookApiProvider).vehicleFuel(vehicleItemId);
    });

/// Tracked products found on a receipt. A receipt that was reviewed again
/// (a finance write) or prices added re-read it.
final FutureProviderFamily<PriceReceiptSuggestions, String>
receiptPriceSuggestionsProvider = FutureProvider.autoDispose
    .family<PriceReceiptSuggestions, String>((Ref ref, String receiptId) {
      ref
        ..watch(priceBookRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(priceBookApiProvider).receiptSuggestions(receiptId);
    });

/// The usual-price hint settings, and their changes.
final AsyncNotifierProvider<PriceBookSettingsController, PriceBookSettings>
priceBookSettingsProvider =
    AsyncNotifierProvider.autoDispose<
      PriceBookSettingsController,
      PriceBookSettings
    >(PriceBookSettingsController.new);

/// See [priceBookSettingsProvider].
class PriceBookSettingsController extends AsyncNotifier<PriceBookSettings> {
  @override
  Future<PriceBookSettings> build() {
    ref.watch(currentUserIdProvider);
    return ref.read(priceBookApiProvider).settings();
  }

  /// Saves [threshold] and [insights] with the displayed version (0 before
  /// the first save).
  Future<PriceBookSettings> save({
    required int threshold,
    required bool insights,
  }) async {
    final PriceBookRevision revision = ref.read(
      priceBookRevisionProvider.notifier,
    );
    final PriceBookSettings updated = await ref
        .read(priceBookApiProvider)
        .updateSettings(
          PriceBookSettingsInput(
            version: state.requireValue.version,
            hintThresholdPct: threshold,
            hintInsights: insights,
          ),
        );
    if (ref.mounted) {
      state = AsyncData<PriceBookSettings>(updated);
    }
    revision.bump();
    return updated;
  }

  /// Reads the settings again (after a version conflict).
  Future<void> reload() async {
    ref.invalidateSelf();
    try {
      await future;
    } on Object {
      // Shown by the screen state.
    }
  }
}

/// Writes outside a single product: receipt prices, snapshots and
/// official figures. Each bumps [priceBookRevisionProvider].
final Provider<PriceBookActions> priceBookActionsProvider =
    Provider<PriceBookActions>(PriceBookActions.new);

/// See [priceBookActionsProvider].
class PriceBookActions {
  /// Creates the actions.
  PriceBookActions(this._ref);

  final Ref _ref;

  PriceBookApi get _api => _ref.read(priceBookApiProvider);

  Future<T> _bumping<T>(Future<T> Function() request) async {
    final PriceBookRevision revision = _ref.read(
      priceBookRevisionProvider.notifier,
    );
    final T result = await request();
    revision.bump();
    return result;
  }

  /// Creates a product.
  Future<TrackedProductDetail> createProduct(
    TrackedProductInput input, {
    required String key,
  }) => _bumping(() => _api.create(input, key: key));

  /// Adds a price from one of the user's expenses.
  Future<PricePointResult> addFromTransaction(
    String productId,
    PricePointInput input, {
    required String key,
  }) => _bumping(() => _api.addPoint(productId, input, key: key));

  /// Records a fuel fill-up from one of the user's expenses.
  Future<FuelFillResult> addFillFromTransaction(
    String productId,
    FuelFillInput input, {
    required String key,
  }) => _bumping(() => _api.addFill(productId, input, key: key));

  /// Adds the confirmed receipt lines.
  Future<ReceiptPricePointsResult> addReceiptPoints(
    String receiptId,
    List<ReceiptPricePointInput> items, {
    required String key,
  }) => _bumping(
    () => _api.addReceiptPoints(
      receiptId,
      ReceiptPricePointsInput(items: items),
      key: key,
    ),
  );

  /// Saves My inflation in [currency] as shown today.
  Future<InflationSnapshot> saveSnapshot(
    String currency, {
    required String key,
  }) => _bumping(() => _api.saveSnapshot(currency, key: key));

  /// Sets the official figure typed in for [currency].
  Future<InflationBenchmark> setBenchmark(
    String currency,
    InflationBenchmarkInput input,
  ) => _bumping(() => _api.setBenchmark(currency, input));

  /// Removes the official figure of [currency].
  Future<void> deleteBenchmark(String currency, {required int version}) =>
      _bumping(() => _api.deleteBenchmark(currency, version: version));
}

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/forecast/data/forecast_api.dart';

/// Bumped after every Forecast write (planned items, settings) so the
/// forecast, the planned list, the settings and the Home card are read
/// again. Starts over for each user.
final NotifierProvider<ForecastRevision, int> forecastRevisionProvider =
    NotifierProvider<ForecastRevision, int>(ForecastRevision.new);

/// See [forecastRevisionProvider].
class ForecastRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Forecast data as stale.
  void bump() => state++;
}

/// What the Forecast screen asks for: the horizon and pending choice (null:
/// the saved settings) and the what-if, which lives only here, in memory,
/// and is gone when the screen closes. Nothing of it is ever saved.
@immutable
class ForecastView {
  /// Creates the view.
  const ForecastView({
    this.horizonDays,
    this.includePending,
    this.off = const <String>{},
    this.add = const <CashForecastWhatIfItem>[],
  });

  /// 30, 60 or 90; null uses the saved horizon.
  final int? horizonDays;

  /// Null uses the saved choice.
  final bool? includePending;

  /// Keys of counted items switched off in the what-if.
  final Set<String> off;

  /// Hypothetical items of the what-if.
  final List<CashForecastWhatIfItem> add;

  /// Whether anything is switched off or added.
  bool get isWhatIf => off.isNotEmpty || add.isNotEmpty;

  /// A copy with the given changes.
  ForecastView copyWith({
    int? horizonDays,
    bool? includePending,
    Set<String>? off,
    List<CashForecastWhatIfItem>? add,
  }) => ForecastView(
    horizonDays: horizonDays ?? this.horizonDays,
    includePending: includePending ?? this.includePending,
    off: off ?? this.off,
    add: add ?? this.add,
  );
}

/// The Forecast screen's choices and its in-memory what-if.
final NotifierProvider<ForecastViewController, ForecastView>
forecastViewProvider =
    NotifierProvider.autoDispose<ForecastViewController, ForecastView>(
      ForecastViewController.new,
    );

/// See [forecastViewProvider].
class ForecastViewController extends Notifier<ForecastView> {
  @override
  ForecastView build() {
    ref.watch(currentUserIdProvider);
    return const ForecastView();
  }

  /// Shows [days] (30, 60 or 90).
  void setHorizon(int days) => state = state.copyWith(horizonDays: days);

  /// Includes or leaves out pending transactions.
  void setIncludePending(bool value) =>
      state = state.copyWith(includePending: value);

  /// Switches the counted item [key] off, or back on.
  void toggle(String key) {
    final Set<String> off = <String>{...state.off};
    if (!off.remove(key)) {
      off.add(key);
    }
    state = state.copyWith(off: off);
  }

  /// Adds a hypothetical item.
  void addItem(CashForecastWhatIfItem item) =>
      state = state.copyWith(add: <CashForecastWhatIfItem>[...state.add, item]);

  /// Removes the hypothetical item at [index].
  void removeItem(int index) => state = state.copyWith(
    add: <CashForecastWhatIfItem>[
      for (int i = 0; i < state.add.length; i++)
        if (i != index) state.add[i],
    ],
  );

  /// Ends the what-if (keeps the horizon and pending choice).
  void reset() => state = ForecastView(
    horizonDays: state.horizonDays,
    includePending: state.includePending,
  );
}

/// The forecast for [forecastViewProvider]: `GET /forecast`, or a what-if
/// (`POST /forecast/what-if`, nothing saved) while anything is switched off
/// or added.
final FutureProvider<CashForecast> forecastProvider =
    FutureProvider.autoDispose<CashForecast>((Ref ref) {
      final ForecastView v = ref.watch(forecastViewProvider);
      ref.watch(forecastRevisionProvider);
      ref.watch(financeRevisionProvider);
      final ForecastApi api = ref.read(forecastApiProvider);
      if (!v.isWhatIf) {
        return api.forecast(
          horizonDays: v.horizonDays,
          includePending: v.includePending,
        );
      }
      final List<String> off = v.off.toList()..sort();
      return api.whatIf(
        CashForecastWhatIfInput(
          horizonDays: v.horizonDays,
          includePending: v.includePending,
          off: off.isEmpty ? null : off,
          add: v.add.isEmpty ? null : v.add,
        ),
      );
    });

/// The Home card's figure (`GET /forecast/safe-to-spend`).
final FutureProvider<SafeToSpendSummary> safeToSpendProvider =
    FutureProvider.autoDispose<SafeToSpendSummary>((Ref ref) {
      ref.watch(forecastRevisionProvider);
      ref.watch(financeRevisionProvider);
      return ref.read(forecastApiProvider).safeToSpend();
    });

/// Every planned item (open and done; the screen splits them).
final FutureProvider<List<PlannedItem>> plannedItemsProvider =
    FutureProvider.autoDispose<List<PlannedItem>>((Ref ref) {
      ref.watch(forecastRevisionProvider);
      return ref.read(forecastApiProvider).planned();
    });

/// One planned item (the edit form).
final FutureProviderFamily<PlannedItem, String> plannedItemProvider =
    FutureProvider.autoDispose.family<PlannedItem, String>((
      Ref ref,
      String id,
    ) {
      ref.watch(forecastRevisionProvider);
      return ref.read(forecastApiProvider).get(id);
    });

/// Transactions that could be the one a planned item became.
final FutureProviderFamily<List<PlannedItemLinkCandidate>, String>
plannedLinkCandidatesProvider = FutureProvider.autoDispose
    .family<List<PlannedItemLinkCandidate>, String>((Ref ref, String id) {
      ref.watch(forecastRevisionProvider);
      ref.watch(financeRevisionProvider);
      return ref.read(forecastApiProvider).linkCandidates(id);
    });

/// The forecast settings with every active account.
final FutureProvider<CashForecastSettings> forecastSettingsProvider =
    FutureProvider.autoDispose<CashForecastSettings>((Ref ref) {
      ref.watch(forecastRevisionProvider);
      ref.watch(financeRevisionProvider);
      return ref.read(forecastApiProvider).settings();
    });

/// Open items first, those asking "Did this happen?" (past due) at the top,
/// then by date; done items last, most recently planned first.
({List<PlannedItem> open, List<PlannedItem> done}) splitPlanned(
  List<PlannedItem> items,
) {
  int rank(PlannedItem p) => switch (p.state) {
    PlannedItemState.pastDue => 0,
    PlannedItemState.dueToday => 1,
    _ => 2,
  };
  final List<PlannedItem> open =
      <PlannedItem>[
        for (final PlannedItem p in items)
          if (p.status != PlannedItemStatus.done) p,
      ]..sort((PlannedItem a, PlannedItem b) {
        final int r = rank(a).compareTo(rank(b));
        return r != 0 ? r : a.plannedOn.compareTo(b.plannedOn);
      });
  final List<PlannedItem> done = <PlannedItem>[
    for (final PlannedItem p in items)
      if (p.status == PlannedItemStatus.done) p,
  ]..sort((PlannedItem a, PlannedItem b) => b.plannedOn.compareTo(a.plannedOn));
  return (open: open, done: done);
}

/// Counted items grouped by `week_of`, in date order.
List<({String weekOf, List<CashForecastItem> items})> itemsByWeek(
  List<CashForecastItem> items,
) {
  final Map<String, List<CashForecastItem>> by =
      <String, List<CashForecastItem>>{};
  for (final CashForecastItem i in items) {
    (by[i.weekOf] ??= <CashForecastItem>[]).add(i);
  }
  final List<String> weeks = by.keys.toList()..sort();
  return <({String weekOf, List<CashForecastItem> items})>[
    for (final String w in weeks) (weekOf: w, items: by[w]!),
  ];
}

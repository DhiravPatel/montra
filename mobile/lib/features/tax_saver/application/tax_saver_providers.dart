import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart'
    show AsyncNotifierProviderFamily, FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/tax_saver/data/tax_saver_api.dart';

/// Bumped after every Tax Saver write so years, entries, documents and the
/// dashboard widget are read again. Starts over for each signed-in user.
final NotifierProvider<TaxSaverRevision, int> taxSaverRevisionProvider =
    NotifierProvider<TaxSaverRevision, int>(TaxSaverRevision.new);

/// See [taxSaverRevisionProvider].
class TaxSaverRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Tax Saver data as stale.
  void bump() => state++;
}

/// The years Montra has a limits table for, and the current one.
final FutureProvider<TaxYears> taxYearsProvider =
    FutureProvider.autoDispose<TaxYears>((Ref ref) {
      ref.watch(taxSaverRevisionProvider);
      return ref.read(taxSaverApiProvider).years();
    });

/// One financial year's overview (by its start year). Pulled amounts
/// follow Loans and Investments while the year is live, so finance writes
/// re-read it too.
final AsyncNotifierProviderFamily<TaxYearController, TaxYearOverview, int>
taxYearProvider = AsyncNotifierProvider.autoDispose
    .family<TaxYearController, TaxYearOverview, int>(TaxYearController.new);

/// Loads a year and changes it. Changes send the displayed `version`, so a
/// change made elsewhere answers `VERSION_CONFLICT` instead of being
/// overwritten (the caller reloads with [reload] and tells the person).
class TaxYearController extends AsyncNotifier<TaxYearOverview> {
  /// Creates the controller for [year] (its start year).
  TaxYearController(this.year);

  /// The financial year's start year.
  final int year;

  TaxSaverApi get _api => ref.read(taxSaverApiProvider);

  int get _version => state.requireValue.version;

  @override
  Future<TaxYearOverview> build() {
    ref
      ..watch(taxSaverRevisionProvider)
      ..watch(financeRevisionProvider);
    return _api.year(year);
  }

  /// Saves the senior-citizen choices.
  Future<TaxYearOverview> setSeniors({
    required bool self,
    required bool parents,
  }) => _apply(
    () => _api.updateYear(
      year,
      TaxYearInput(version: _version, selfSenior: self, parentsSenior: parents),
    ),
  );

  /// Locks the year (a snapshot of the pulled amounts).
  Future<TaxYearOverview> lock() =>
      _apply(() => _api.lock(year, version: _version));

  /// Unlocks the year (the caller confirmed first).
  Future<TaxYearOverview> unlock() =>
      _apply(() => _api.unlock(year, version: _version));

  /// Confirms or ignores a pulled source; [category] is the NPS choice.
  Future<TaxYearOverview> decide(
    TaxSource source, {
    required bool confirm,
    TaxSourceDecisionCategory? category,
  }) => _apply(
    () => _api.decideSource(
      year,
      source.kind.json,
      source.id,
      TaxSourceDecision(
        version: source.version,
        decision: confirm
            ? TaxSourceDecisionDecision.confirm
            : TaxSourceDecisionDecision.ignore,
        category: category,
      ),
    ),
  );

  /// Reads the year again (after a version conflict).
  Future<void> reload() async {
    ref.invalidateSelf();
    try {
      await future;
    } on Object {
      // Shown by the screen state.
    }
  }

  Future<TaxYearOverview> _apply(
    Future<TaxYearOverview> Function() request,
  ) async {
    final TaxSaverRevision revision = ref.read(
      taxSaverRevisionProvider.notifier,
    );
    final TaxYearOverview updated = await request();
    if (ref.mounted) {
      state = AsyncData<TaxYearOverview>(updated);
    }
    revision.bump();
    return updated;
  }
}

/// The entries of one category of a year (live ones only).
typedef TaxEntriesQuery = ({int year, String category});

/// A category's entries, newest first, with the year's limits.
final FutureProviderFamily<TaxEntryList, TaxEntriesQuery> taxEntriesProvider =
    FutureProvider.autoDispose.family<TaxEntryList, TaxEntriesQuery>((
      Ref ref,
      TaxEntriesQuery q,
    ) {
      ref.watch(taxSaverRevisionProvider);
      return ref
          .read(taxSaverApiProvider)
          .entries(q.year, category: q.category);
    });

/// One entry with its proofs and the year's limits.
final AsyncNotifierProviderFamily<TaxEntryController, TaxEntryDetail, String>
taxEntryProvider = AsyncNotifierProvider.autoDispose
    .family<TaxEntryController, TaxEntryDetail, String>(TaxEntryController.new);

/// Loads an entry and changes it, sending the displayed `version`.
class TaxEntryController extends AsyncNotifier<TaxEntryDetail> {
  /// Creates the controller for [entryId].
  TaxEntryController(this.entryId);

  /// The entry.
  final String entryId;

  TaxSaverApi get _api => ref.read(taxSaverApiProvider);

  int get _version => state.requireValue.version;

  @override
  Future<TaxEntryDetail> build() {
    ref.watch(taxSaverRevisionProvider);
    return _api.entry(entryId);
  }

  /// Saves every field ([input] gets the displayed version).
  Future<TaxEntryDetail> save(TaxEntryUpdate Function(int version) input) =>
      _apply(() => _api.updateEntry(entryId, input(_version)));

  /// Removes the entry from the totals (kept as history).
  Future<TaxEntryDetail> remove() =>
      _apply(() => _api.removeEntry(entryId, version: _version));

  /// Attaches a ready `tax_proof` file.
  Future<TaxEntryDetail> attach(String fileId) =>
      _apply(() => _api.attachProof(entryId, fileId, version: _version));

  /// Detaches a proof (the file stays in your files).
  Future<TaxEntryDetail> detach(String fileId) =>
      _apply(() => _api.detachProof(entryId, fileId, version: _version));

  /// Reads the entry again (after a version conflict).
  Future<void> reload() async {
    ref.invalidateSelf();
    try {
      await future;
    } on Object {
      // Shown by the screen state.
    }
  }

  Future<TaxEntryDetail> _apply(
    Future<TaxEntryDetail> Function() request,
  ) async {
    final TaxSaverRevision revision = ref.read(
      taxSaverRevisionProvider.notifier,
    );
    final TaxEntryDetail updated = await request();
    if (ref.mounted) {
      state = AsyncData<TaxEntryDetail>(updated);
    }
    revision.bump();
    return updated;
  }
}

/// A year's rent receipts and proof packs.
final FutureProviderFamily<TaxDocumentList, int> taxDocumentsProvider =
    FutureProvider.autoDispose.family<TaxDocumentList, int>((
      Ref ref,
      int year,
    ) {
      ref.watch(taxSaverRevisionProvider);
      return ref.read(taxSaverApiProvider).documents(year);
    });

/// The `tax_saver` dashboard widget.
final FutureProvider<TaxSaverSummary> taxSaverSummaryProvider =
    FutureProvider.autoDispose<TaxSaverSummary>((Ref ref) {
      ref
        ..watch(taxSaverRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(taxSaverApiProvider).summary();
    });

/// Reminders and "keep on the dashboard all year".
final FutureProvider<TaxSaverSettings> taxSaverSettingsProvider =
    FutureProvider.autoDispose<TaxSaverSettings>((Ref ref) {
      ref.watch(taxSaverRevisionProvider);
      return ref.read(taxSaverApiProvider).settings();
    });

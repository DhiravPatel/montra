import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart'
    show AsyncNotifierProviderFamily, FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/groups/application/groups_providers.dart';
import 'package:montra_mobile/features/people/application/people_providers.dart';
import 'package:montra_mobile/features/splitwise_import/data/splitwise_import_api.dart';

/// Bumped after every import write (a new draft, a mapping, a rate, a
/// confirm, an undo or a discard) so the history is read again. Starts over
/// for each signed-in user.
final NotifierProvider<SplitwiseImportRevision, int>
splitwiseImportRevisionProvider =
    NotifierProvider<SplitwiseImportRevision, int>(SplitwiseImportRevision.new);

/// See [splitwiseImportRevisionProvider].
class SplitwiseImportRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks import data as stale.
  void bump() => state++;
}

/// A group's Splitwise imports, newest first (the import history).
final FutureProviderFamily<List<SplitwiseBatchSummaryDto>, String>
splitwiseImportsProvider = FutureProvider.autoDispose
    .family<List<SplitwiseBatchSummaryDto>, String>((Ref ref, String groupId) {
      ref
        ..watch(currentUserIdProvider)
        ..watch(financeRevisionProvider)
        ..watch(splitwiseImportRevisionProvider);
      return ref.read(splitwiseImportApiProvider).list(groupId);
    });

/// One import of one group.
typedef SplitwiseBatchKey = ({String groupId, String batchId});

/// One import with every change its screen makes.
final AsyncNotifierProviderFamily<
  SplitwiseBatchController,
  SplitwiseBatchDto,
  SplitwiseBatchKey
>
splitwiseBatchProvider = AsyncNotifierProvider.autoDispose
    .family<SplitwiseBatchController, SplitwiseBatchDto, SplitwiseBatchKey>(
      SplitwiseBatchController.new,
    );

/// Loads an import and applies the admin's changes to it. Changes send the
/// displayed `version`, so one made elsewhere answers `VERSION_CONFLICT`
/// (the screen then reloads). Every successful change replaces the state
/// with the server's answer; confirming and undoing also mark group money
/// (balances, expenses, payments, activity) as stale.
class SplitwiseBatchController extends AsyncNotifier<SplitwiseBatchDto> {
  /// Creates the controller for [key].
  SplitwiseBatchController(this.key);

  /// The group and the import.
  final SplitwiseBatchKey key;

  SplitwiseImportApi get _api => ref.read(splitwiseImportApiProvider);

  int get _version => state.requireValue.version;

  @override
  Future<SplitwiseBatchDto> build() {
    ref.watch(currentUserIdProvider);
    return _api.get(key.groupId, key.batchId);
  }

  /// Maps Splitwise [name] to group member [userId] (null clears it).
  Future<void> mapMember(String name, String? userId) => _apply(
    () => _api.update(
      key.groupId,
      key.batchId,
      SplitwiseUpdateInput(
        members: <String, String>{name: userId ?? ''},
        version: _version,
      ),
    ),
  );

  /// Saves [rates] (currency → group-currency units per unit; an empty
  /// string clears one).
  Future<void> setRates(Map<String, String> rates) => _apply(
    () => _api.update(
      key.groupId,
      key.batchId,
      SplitwiseUpdateInput(rates: rates, version: _version),
    ),
  );

  /// Imports the draft (all or nothing).
  Future<void> confirm() =>
      _apply(() => _step(SplitwiseImportStep.confirm), moneyChanged: true);

  /// Removes every record the import added.
  Future<void> undo() =>
      _apply(() => _step(SplitwiseImportStep.undo), moneyChanged: true);

  /// Drops the draft.
  Future<void> discard() => _apply(() => _step(SplitwiseImportStep.discard));

  Future<SplitwiseBatchDto> _step(SplitwiseImportStep step) =>
      _api.step(key.groupId, key.batchId, step, version: _version);

  Future<void> _apply(
    Future<SplitwiseBatchDto> Function() request, {
    bool moneyChanged = false,
  }) async {
    final SplitwiseImportRevision revision = ref.read(
      splitwiseImportRevisionProvider.notifier,
    );
    final FinanceRevision finance = ref.read(financeRevisionProvider.notifier);
    final SplitwiseBatchDto updated = await request();
    if (ref.mounted) {
      state = AsyncData<SplitwiseBatchDto>(updated);
    }
    revision.bump();
    if (moneyChanged) {
      finance.bump();
      if (ref.mounted) {
        ref
          ..invalidate(groupActivityProvider(key.groupId))
          ..invalidate(groupDetailProvider(key.groupId));
      }
    }
  }
}

/// Undoes import [batch] of group [groupId] from the history (its own
/// version), then marks the history and group money as stale.
Future<SplitwiseBatchDto> undoSplitwiseImport(
  WidgetRef ref,
  String groupId,
  SplitwiseBatchSummaryDto batch,
) async {
  final SplitwiseBatchDto undone = await ref
      .read(splitwiseImportApiProvider)
      .step(
        groupId,
        batch.id,
        SplitwiseImportStep.undo,
        version: batch.version,
      );
  ref.read(splitwiseImportRevisionProvider.notifier).bump();
  ref.read(financeRevisionProvider.notifier).bump();
  ref
    ..invalidate(groupActivityProvider(groupId))
    ..invalidate(groupDetailProvider(groupId));
  return undone;
}

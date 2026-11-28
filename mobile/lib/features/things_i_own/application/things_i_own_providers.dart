import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart'
    show AsyncNotifierProviderFamily, FutureProviderFamily;
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/labels/application/paged_list.dart';
import 'package:montra_mobile/features/things_i_own/data/things_i_own_api.dart';

/// Bumped after every Things I Own write so lists, details, the inventory,
/// the dashboard widget and the "Track warranty?" prompt are read again.
/// Starts over for each signed-in user.
final NotifierProvider<ThingsIOwnRevision, int> thingsIOwnRevisionProvider =
    NotifierProvider<ThingsIOwnRevision, int>(ThingsIOwnRevision.new);

/// See [thingsIOwnRevisionProvider].
class ThingsIOwnRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Things I Own data as stale.
  void bump() => state++;
}

/// What the list shows: a filter, and optionally a room and search text.
@immutable
class OwnedListQuery {
  /// Creates the query.
  const OwnedListQuery({this.filter = 'active', this.room, this.q});

  /// `active`, `returnable`, `warranty_ending`, `service_due`, `ended` or
  /// `all`.
  final String filter;

  /// Only items in this room.
  final String? room;

  /// Name, model or serial search text.
  final String? q;

  @override
  bool operator ==(Object other) =>
      other is OwnedListQuery &&
      other.filter == filter &&
      other.room == room &&
      other.q == q;

  @override
  int get hashCode => Object.hash(filter, room, q);
}

/// The list for one query, page by page ("Load more").
final AsyncNotifierProviderFamily<
  OwnedListController,
  PagedList<OwnedItem>,
  OwnedListQuery
>
ownedListProvider = AsyncNotifierProvider.autoDispose
    .family<OwnedListController, PagedList<OwnedItem>, OwnedListQuery>(
      OwnedListController.new,
    );

/// See [ownedListProvider].
class OwnedListController extends PagedListController<OwnedItem> {
  /// Creates the controller for [query].
  OwnedListController(this.query);

  /// The query.
  final OwnedListQuery query;

  @override
  Future<PagedList<OwnedItem>> build() {
    ref.watch(thingsIOwnRevisionProvider);
    return firstPage();
  }

  @override
  Future<CursorPage<OwnedItem>> fetchPage(String? cursor) => ref
      .read(thingsIOwnApiProvider)
      .list(filter: query.filter, room: query.room, q: query.q, cursor: cursor);

  @override
  String keyOf(OwnedItem item) => item.id;
}

/// Items that can be lent now (`status=owned`), for the Lend & Borrow
/// picker.
final FutureProvider<List<OwnedItem>> lendableOwnedItemsProvider =
    FutureProvider.autoDispose<List<OwnedItem>>((Ref ref) async {
      ref.watch(thingsIOwnRevisionProvider);
      final CursorPage<OwnedItem> page = await ref
          .read(thingsIOwnApiProvider)
          .list(filter: 'all', status: 'owned', limit: 100);
      return page.items;
    });

/// The user's active items (owned, lent or in repair), for the accessory
/// pickers: up to five pages of 200.
final FutureProvider<List<OwnedItem>> accessoryChoicesProvider =
    FutureProvider.autoDispose<List<OwnedItem>>((Ref ref) async {
      ref.watch(thingsIOwnRevisionProvider);
      final ThingsIOwnApi api = ref.read(thingsIOwnApiProvider);
      final List<OwnedItem> items = <OwnedItem>[];
      String? cursor;
      for (int page = 0; page < 5; page++) {
        final CursorPage<OwnedItem> p = await api.list(
          filter: 'active',
          cursor: cursor,
          limit: 200,
        );
        items.addAll(p.items);
        cursor = p.nextCursor;
        if (cursor == null || cursor.isEmpty) {
          break;
        }
      }
      return items;
    });

/// Items that can become [item]'s accessory: not [item] itself, not its
/// parent, not an accessory already and without accessories of their own
/// (one level only).
List<OwnedItem> accessoryLinkCandidates(
  OwnedItemDetail item,
  List<OwnedItem> choices,
) => <OwnedItem>[
  for (final OwnedItem c in choices)
    if (c.id != item.id &&
        c.id != item.parentItemId &&
        c.parentItemId == null &&
        c.accessoryCount == 0)
      c,
];

/// The model and room of [item] for a picker row ("GX7 · Bedroom"), or
/// null when it has neither.
String? ownedChoiceSubtitle(OwnedItem item) {
  final String text = <String>[?item.model, ?item.room].join(' · ');
  return text.isEmpty ? null : text;
}

/// Items [item] can become an accessory of: the user's other items that
/// are not accessories themselves.
List<OwnedItem> accessoryParentCandidates(
  OwnedItemDetail item,
  List<OwnedItem> choices,
) => <OwnedItem>[
  for (final OwnedItem c in choices)
    if (c.id != item.id && c.parentItemId == null) c,
];

/// The rooms the user has used (for the room filter and the form).
final FutureProvider<List<String>> ownedRoomsProvider =
    FutureProvider.autoDispose<List<String>>((Ref ref) {
      ref.watch(thingsIOwnRevisionProvider);
      return ref.read(thingsIOwnApiProvider).rooms();
    });

/// One item with everything about its life, and every change to it.
final AsyncNotifierProviderFamily<OwnedItemController, OwnedItemDetail, String>
ownedItemProvider = AsyncNotifierProvider.autoDispose
    .family<OwnedItemController, OwnedItemDetail, String>(
      OwnedItemController.new,
    );

/// Loads an item and changes it. Changes send the displayed `version`, so
/// a change made elsewhere answers `VERSION_CONFLICT` instead of being
/// overwritten (the caller reloads). Creates a retry could duplicate take
/// an idempotency key from the caller.
class OwnedItemController extends AsyncNotifier<OwnedItemDetail> {
  /// Creates the controller for [itemId].
  OwnedItemController(this.itemId);

  /// The item.
  final String itemId;

  ThingsIOwnApi get _api => ref.read(thingsIOwnApiProvider);

  int get _version => state.requireValue.version;

  @override
  Future<OwnedItemDetail> build() {
    ref.watch(thingsIOwnRevisionProvider);
    return _api.get(itemId);
  }

  /// Edits the fields in [patch].
  Future<OwnedItemDetail> edit(OwnedItemPatch patch) =>
      _apply(() => _api.update(itemId, patch));

  /// Sends the item for repair.
  Future<OwnedItemDetail> repair() =>
      _apply(() => _api.repair(itemId, version: _version));

  /// Back from repair.
  Future<OwnedItemDetail> back() =>
      _apply(() => _api.back(itemId, version: _version));

  /// Records the end of the item's life ([input] without its version).
  Future<OwnedItemDetail> end(
    OwnedEndInput Function(int version) input, {
    required String key,
    bool finance = false,
  }) => _apply(
    () => _api.end(itemId, input(_version), key: key),
    finance: finance,
  );

  /// Adds (no [coverageId]) or replaces an extended warranty or insurance.
  Future<OwnedItemDetail> saveCoverage(
    OwnedCoverageWrite Function(int version) input, {
    String? coverageId,
  }) => _apply(
    () => coverageId == null
        ? _api.addCoverage(itemId, input(_version))
        : _api.updateCoverage(itemId, coverageId, input(_version)),
  );

  /// Removes a coverage.
  Future<OwnedItemDetail> removeCoverage(String coverageId) =>
      _apply(() => _api.removeCoverage(itemId, coverageId, version: _version));

  /// Links an uploaded file as a document of [kind].
  Future<OwnedItemDetail> addDocument(
    String fileId,
    OwnedDocumentWriteKind kind,
  ) => _apply(
    () => _api.addDocument(
      itemId,
      OwnedDocumentWrite(fileId: fileId, kind: kind, version: _version),
    ),
  );

  /// Removes a document (the file stays until it expires).
  Future<OwnedItemDetail> removeDocument(String fileId) =>
      _apply(() => _api.removeDocument(itemId, fileId, version: _version));

  /// Adds (no [scheduleId]) or replaces a service schedule.
  Future<OwnedItemDetail> saveSchedule(
    OwnedScheduleWrite Function(int version) input, {
    String? scheduleId,
  }) => _apply(
    () => scheduleId == null
        ? _api.addSchedule(itemId, input(_version))
        : _api.updateSchedule(itemId, scheduleId, input(_version)),
  );

  /// Removes a service schedule.
  Future<OwnedItemDetail> removeSchedule(String scheduleId) =>
      _apply(() => _api.removeSchedule(itemId, scheduleId, version: _version));

  /// Logs a service or repair.
  Future<OwnedItemDetail> addService(
    OwnedServiceInput Function(int version) input, {
    required String key,
    bool finance = false,
  }) => _apply(
    () => _api.addService(itemId, input(_version), key: key),
    finance: finance,
  );

  /// Links [accessoryId] (another of the user's items, at its own
  /// [version]) as an accessory of this item. The change is on the accessory; both
  /// items are read again.
  Future<OwnedItemDetail> linkAccessory(String accessoryId, int version) =>
      _changeOther(
        accessoryId,
        OwnedItemPatch(version: version, parentItemId: itemId),
      );

  /// Unlinks [accessory] from this item (it stays in Things I Own).
  Future<OwnedItemDetail> unlinkAccessory(OwnedItemRef accessory) =>
      _changeOther(
        accessory.id,
        OwnedItemPatch(
          version: accessory.version,
          clear: const <OwnedItemPatchClearItem>[
            OwnedItemPatchClearItem.parentItemId,
          ],
        ),
      );

  Future<OwnedItemDetail> _changeOther(
    String otherId,
    OwnedItemPatch patch,
  ) async {
    final ThingsIOwnRevision revision = ref.read(
      thingsIOwnRevisionProvider.notifier,
    );
    final OwnedItemDetail other = await _api.update(otherId, patch);
    // Both items (and lists) are read again.
    revision.bump();
    return other;
  }

  /// Voids a logged service (history is kept).
  Future<OwnedItemDetail> voidService(String serviceId) =>
      _apply(() => _api.voidService(itemId, serviceId, version: _version));

  /// Logs a usage reading.
  Future<OwnedItemDetail> addReading(
    int reading, {
    String? recordedOn,
    required String key,
  }) => _apply(
    () => _api.addReading(
      itemId,
      OwnedReadingInput(reading: reading, recordedOn: recordedOn),
      key: key,
    ),
  );

  /// "Used it".
  Future<OwnedItemDetail> checkIn({String? recordedOn, required String key}) =>
      _apply(
        () => _api.checkIn(
          itemId,
          OwnedCheckInInput(recordedOn: recordedOn),
          key: key,
        ),
      );

  /// Removes a reading or check-in.
  Future<OwnedItemDetail> removeUsage(String usageId) =>
      _apply(() => _api.removeUsage(itemId, usageId, version: _version));

  /// Logs a claim.
  Future<OwnedItemDetail> openClaim(
    OwnedClaimInput Function(int version) input,
  ) => _apply(() => _api.openClaim(itemId, input(_version)));

  /// Changes a claim ([patch] carries the claim's own version).
  Future<OwnedItemDetail> updateClaim(String claimId, OwnedClaimPatch patch) =>
      _apply(() => _api.updateClaim(itemId, claimId, patch));

  /// Records a replacement for [claimId]: answers the NEW item.
  Future<OwnedItemDetail> replace(
    String claimId,
    OwnedReplacementInput input, {
    required String key,
  }) async {
    final ThingsIOwnRevision revision = ref.read(
      thingsIOwnRevisionProvider.notifier,
    );
    final OwnedItemDetail created = await _api.replace(
      itemId,
      claimId,
      input,
      key: key,
    );
    revision.bump();
    return created;
  }

  /// Answers the Think Twice regret check of the purchase this item came
  /// from (with the wishlist item's version).
  Future<void> answerRegretCheck(
    WishlistReviewInputAnswer answer, {
    String? note,
  }) async {
    final OwnedWishlistLink link = state.requireValue.wishlist!;
    final ThingsIOwnRevision revision = ref.read(
      thingsIOwnRevisionProvider.notifier,
    );
    await _api.answerRegretCheck(
      link.wishlistItemId,
      WishlistReviewInput(
        version: link.wishlistVersion,
        answer: answer,
        note: note,
      ),
    );
    revision.bump();
  }

  /// Reads the item again (after a version conflict).
  Future<void> reload() async {
    ref.invalidateSelf();
    try {
      await future;
    } on Object {
      // Shown by the screen state.
    }
  }

  Future<OwnedItemDetail> _apply(
    Future<OwnedItemDetail> Function() request, {
    bool finance = false,
  }) async {
    final ThingsIOwnRevision revision = ref.read(
      thingsIOwnRevisionProvider.notifier,
    );
    final FinanceRevision financeRevision = ref.read(
      financeRevisionProvider.notifier,
    );
    final OwnedItemDetail updated = await request();
    if (ref.mounted) {
      state = AsyncData<OwnedItemDetail>(updated);
    }
    revision.bump();
    if (finance) {
      financeRevision.bump();
    }
    return updated;
  }
}

/// The prefill question: one source of a new item.
typedef PrefillQuery = ({
  String? transactionId,
  String? receiptId,
  String? wishlistItemId,
});

/// What a transaction, receipt or bought wishlist item fills in.
final FutureProviderFamily<OwnedItemPrefill, PrefillQuery>
ownedPrefillProvider = FutureProvider.autoDispose
    .family<OwnedItemPrefill, PrefillQuery>((Ref ref, PrefillQuery q) {
      ref.watch(thingsIOwnRevisionProvider);
      return ref
          .read(thingsIOwnApiProvider)
          .prefill(
            transactionId: q.transactionId,
            receiptId: q.receiptId,
            wishlistItemId: q.wishlistItemId,
          );
    });

/// The inventory question: grouping and valuation.
typedef InventoryQuery = ({String groupBy, String valuation});

/// The home inventory.
final FutureProviderFamily<Inventory, InventoryQuery> inventoryProvider =
    FutureProvider.autoDispose.family<Inventory, InventoryQuery>((
      Ref ref,
      InventoryQuery q,
    ) {
      ref.watch(thingsIOwnRevisionProvider);
      return ref
          .read(thingsIOwnApiProvider)
          .inventory(groupBy: q.groupBy, valuation: q.valuation);
    });

/// The `ownership` dashboard widget.
final FutureProvider<OwnershipSummary> ownershipSummaryProvider =
    FutureProvider.autoDispose<OwnershipSummary>((Ref ref) {
      ref.watch(thingsIOwnRevisionProvider);
      return ref.read(thingsIOwnApiProvider).summary();
    });

/// Whether a transaction shows "Track warranty?". Finance writes (a new
/// category or amount) and Things I Own writes re-read it.
final FutureProviderFamily<TrackPrompt, String> trackPromptProvider =
    FutureProvider.autoDispose.family<TrackPrompt, String>((
      Ref ref,
      String transactionId,
    ) {
      ref
        ..watch(thingsIOwnRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(thingsIOwnApiProvider).trackPrompt(transactionId);
    });

/// The "Track warranty?" prompt rule, and its changes.
final AsyncNotifierProvider<OwnershipSettingsController, OwnershipSettings>
ownershipSettingsProvider =
    AsyncNotifierProvider.autoDispose<
      OwnershipSettingsController,
      OwnershipSettings
    >(OwnershipSettingsController.new);

/// See [ownershipSettingsProvider].
class OwnershipSettingsController extends AsyncNotifier<OwnershipSettings> {
  @override
  Future<OwnershipSettings> build() {
    ref.watch(currentUserIdProvider);
    return ref.read(thingsIOwnApiProvider).settings();
  }

  /// Replaces the rule ([input] carries the displayed version).
  Future<OwnershipSettings> save(OwnershipSettingsInput input) async {
    final ThingsIOwnRevision revision = ref.read(
      thingsIOwnRevisionProvider.notifier,
    );
    final OwnershipSettings updated = await ref
        .read(thingsIOwnApiProvider)
        .updateSettings(input);
    if (ref.mounted) {
      state = AsyncData<OwnershipSettings>(updated);
    }
    revision.bump();
    return updated;
  }

  /// Reads the rule again (after a version conflict).
  Future<void> reload() async {
    ref.invalidateSelf();
    try {
      await future;
    } on Object {
      // Shown by the screen state.
    }
  }
}

/// An item's photo (the 256 px thumb), fetched through a short-lived signed
/// link that is never stored. Invalidating it asks for a new link.
final FutureProviderFamily<Uint8List, String> ownedPhotoProvider =
    FutureProvider.autoDispose.family<Uint8List, String>((
      Ref ref,
      String fileId,
    ) async {
      final FileDownloader downloader = ref.read(fileDownloaderProvider);
      final DownloadedFile file = await downloader.fetch(
        await downloader.access(fileId, variant: FileVariant.thumb),
      );
      if (!file.isImage || file.bytes.isEmpty) {
        throw const FormatException('not an image');
      }
      return file.bytes;
    });

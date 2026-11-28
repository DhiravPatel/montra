import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/money_map/data/money_map_api.dart';
import 'package:montra_mobile/features/money_map/domain/money_map_display.dart';

/// Bumped after every Money Map write so the home, sections, the access
/// log and the contact side are read again. Starts over for each
/// signed-in user.
final NotifierProvider<MoneyMapRevision, int> moneyMapRevisionProvider =
    NotifierProvider<MoneyMapRevision, int>(MoneyMapRevision.new);

/// See [moneyMapRevisionProvider].
class MoneyMapRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Money Map data as stale.
  void bump() => state++;

  /// Runs [write]. When the server answers `VERSION_CONFLICT` (the record
  /// changed somewhere else since it was shown) or `NOT_FOUND` (it was
  /// removed, or is no longer the user's to see), marks Money Map data
  /// stale so the home, sections, entries, the letter and the trusted list
  /// re-read what is stored now, then rethrows for the screen to say so.
  Future<T> reloadOnConflict<T>(Future<T> Function() write) async {
    try {
      return await write();
    } on Object catch (error) {
      if (isMoneyMapVersionConflict(error) || isMoneyMapNotFound(error)) {
        bump();
      }
      rethrow;
    }
  }
}

/// The owner's home screen, and every change made from it. Changes send
/// the displayed `version` (a stale one answers `VERSION_CONFLICT`, which
/// reloads the map); sensitive ones answer `REAUTH_REQUIRED` until the
/// user re-authenticates (the screens retry them through `runWithReauth`).
final AsyncNotifierProvider<MoneyMapHomeController, MoneyMapHome>
moneyMapHomeProvider =
    AsyncNotifierProvider.autoDispose<MoneyMapHomeController, MoneyMapHome>(
      MoneyMapHomeController.new,
    );

/// See [moneyMapHomeProvider].
class MoneyMapHomeController extends AsyncNotifier<MoneyMapHome> {
  MoneyMapApi get _api => ref.read(moneyMapApiProvider);

  MoneyMapRevision get _revision => ref.read(moneyMapRevisionProvider.notifier);

  /// The map's version, once a reload (after a write or a stale edit) is
  /// done: a screen that does not show the home, such as a section, leaves
  /// it paused until it is read here.
  Future<int> get _version async => (await future).version;

  @override
  Future<MoneyMapHome> build() {
    ref.watch(moneyMapRevisionProvider);
    return _api.home();
  }

  Future<MoneyMapHome> _apply(Future<MoneyMapHome> Function() call) async {
    final MoneyMapRevision revision = _revision;
    final MoneyMapHome home = await revision.reloadOnConflict(call);
    state = AsyncData<MoneyMapHome>(home);
    revision.bump();
    return home;
  }

  Future<void> _run(Future<Object?> Function() call) async {
    final MoneyMapRevision revision = _revision;
    await revision.reloadOnConflict(call);
    revision.bump();
  }

  /// Starts the map.
  Future<MoneyMapHome> start() => _apply(_api.start);

  /// Marks [section] relevant or not.
  Future<MoneyMapHome> setRelevant(String section, {required bool relevant}) =>
      _apply(
        () async => _api.setRelevant(
          section,
          relevant: relevant,
          version: await _version,
        ),
      );

  /// Records a review.
  Future<MoneyMapHome> review() =>
      _apply(() async => _api.review(version: await _version));

  /// "I'm here".
  Future<MoneyMapHome> checkIn() => _apply(_api.checkIn);

  /// Saves the release rules ([input] without its version).
  Future<MoneyMapHome> saveRules(MoneyMapRulesInput Function(int v) input) =>
      _apply(() async => _api.saveRules(input(await _version)));

  /// Denies a request.
  Future<MoneyMapHome> deny(String requestId) =>
      _apply(() => _api.deny(requestId));

  /// Revokes a release.
  Future<MoneyMapHome> revoke() =>
      _apply(() async => _api.revoke(version: await _version));

  /// Names a trusted contact.
  Future<void> addContact(MoneyMapContactInput input, {required String key}) =>
      _run(() => _api.addContact(input, key: key));

  /// Changes a contact's sections.
  Future<void> updateContact(MoneyMapContact c, List<String> sections) => _run(
    () => _api.updateContact(
      c.id,
      MoneyMapContactPatch(
        sections: sections
            .map(MoneyMapContactPatchSectionsItem.fromJson)
            .toList(),
        version: c.version,
      ),
    ),
  );

  /// Removes a contact.
  Future<void> removeContact(MoneyMapContact c) =>
      _run(() => _api.removeContact(c.id, version: c.version));

  /// Shares now with a contact.
  Future<void> share(MoneyMapContact c) => _run(() => _api.share(c.id));

  /// Stops sharing with a contact.
  Future<void> unshare(MoneyMapContact c) => _run(() => _api.unshare(c.id));
}

/// One section with its entries and automatic records.
final FutureProviderFamily<MoneyMapSection, String> moneyMapSectionProvider =
    FutureProvider.autoDispose.family<MoneyMapSection, String>((
      Ref ref,
      String section,
    ) {
      ref.watch(moneyMapRevisionProvider);
      return ref.read(moneyMapApiProvider).section(section);
    });

/// What a section can pull from Montra.
final FutureProviderFamily<List<MoneyMapSourceOption>, String>
moneyMapSourcesProvider = FutureProvider.autoDispose
    .family<List<MoneyMapSourceOption>, String>((Ref ref, String section) {
      ref.watch(moneyMapRevisionProvider);
      return ref.read(moneyMapApiProvider).sources(section);
    });

/// The letter (owner only).
final FutureProvider<MoneyMapLetter> moneyMapLetterProvider =
    FutureProvider.autoDispose<MoneyMapLetter>((Ref ref) {
      ref.watch(moneyMapRevisionProvider);
      return ref.read(moneyMapApiProvider).letter();
    });

/// The access log, newest first.
final FutureProvider<List<MoneyMapAccessEntry>> moneyMapAccessLogProvider =
    FutureProvider.autoDispose<List<MoneyMapAccessEntry>>((Ref ref) {
      ref.watch(moneyMapRevisionProvider);
      return ref.read(moneyMapApiProvider).accessLog();
    });

/// Exactly what a contact would see now.
final FutureProviderFamily<MoneyMapDocument, String> moneyMapPreviewProvider =
    FutureProvider.autoDispose.family<MoneyMapDocument, String>((
      Ref ref,
      String contactId,
    ) {
      ref.watch(moneyMapRevisionProvider);
      return ref.read(moneyMapApiProvider).preview(contactId);
    });

/// A copy shared with the user (every read is logged as a view).
final FutureProviderFamily<MoneyMapDocument, String> moneyMapSnapshotProvider =
    FutureProvider.autoDispose.family<MoneyMapDocument, String>((
      Ref ref,
      String id,
    ) {
      ref.watch(moneyMapRevisionProvider);
      return ref.read(moneyMapApiProvider).snapshot(id);
    });

/// "People who trust you", and the contact's answers and requests (an
/// answer to a stale invitation answers `VERSION_CONFLICT`, which reloads
/// the list).
final AsyncNotifierProvider<
  MoneyMapTrustedController,
  List<MoneyMapTrustedPerson>
>
moneyMapTrustedProvider =
    AsyncNotifierProvider.autoDispose<
      MoneyMapTrustedController,
      List<MoneyMapTrustedPerson>
    >(MoneyMapTrustedController.new);

/// See [moneyMapTrustedProvider].
class MoneyMapTrustedController
    extends AsyncNotifier<List<MoneyMapTrustedPerson>> {
  MoneyMapApi get _api => ref.read(moneyMapApiProvider);

  @override
  Future<List<MoneyMapTrustedPerson>> build() {
    ref.watch(moneyMapRevisionProvider);
    return _api.trusted();
  }

  /// Reads the list again (after an answer that changes what it shows,
  /// such as `already_requested` or `request_blocked`).
  void reload() => ref.invalidateSelf();

  /// Accepts or declines [p]'s invitation.
  Future<void> respond(MoneyMapTrustedPerson p, {required bool accept}) async {
    final String? id = p.contactId;
    if (id == null) {
      return;
    }
    final MoneyMapRevision revision = ref.read(
      moneyMapRevisionProvider.notifier,
    );
    try {
      await _api.respond(id, accept: accept, version: p.version);
    } finally {
      // Answered, or refused (a stale invitation, already answered,
      // removed): the list shows what is stored now either way.
      revision.bump();
    }
  }

  /// Requests access to [p]'s map.
  Future<void> request(
    MoneyMapTrustedPerson p, {
    String? note,
    required String key,
  }) async {
    final String? id = p.contactId;
    if (id == null) {
      return;
    }
    final MoneyMapRevision revision = ref.read(
      moneyMapRevisionProvider.notifier,
    );
    await revision.reloadOnConflict(
      () => _api.request(id, note: note, key: key),
    );
    revision.bump();
  }
}

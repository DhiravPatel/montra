import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart'
    show AsyncNotifierProviderFamily, FutureProviderFamily;
import 'package:montra_mobile/core/api/cursor_page.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/gift_register/data/gift_register_api.dart';
import 'package:montra_mobile/features/labels/application/paged_list.dart';

/// Bumped after every Gift Register write so lists, pages, seasons and the
/// Home widget are read again. Starts over for each signed-in user.
final NotifierProvider<GiftRevision, int> giftRevisionProvider =
    NotifierProvider<GiftRevision, int>(GiftRevision.new);

/// See [giftRevisionProvider].
class GiftRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Gift Register data as stale.
  void bump() => state++;

  /// [bump], unless the provider is already gone (a screen closed while
  /// the app was shutting down).
  void bumpIfAlive() {
    if (ref.mounted) {
      state++;
    }
  }
}

/// The register the Gifts screens show: null for the user's own, or the ID
/// of the register they co-edit (`/gifts?register=`).
final NotifierProvider<GiftRegisterSelection, String?>
giftRegisterSelectionProvider =
    NotifierProvider<GiftRegisterSelection, String?>(GiftRegisterSelection.new);

/// See [giftRegisterSelectionProvider].
class GiftRegisterSelection extends Notifier<String?> {
  @override
  String? build() {
    ref.watch(currentUserIdProvider);
    return null;
  }

  /// Shows register [id] (null: the user's own).
  void select(String? id) => state = id;
}

void _watch(Ref ref) {
  ref
    ..watch(currentUserIdProvider)
    ..watch(giftRevisionProvider);
}

/// The registers the user can open (their own first).
final FutureProvider<List<GiftRegisterSummary>> giftRegistersProvider =
    FutureProvider.autoDispose<List<GiftRegisterSummary>>((Ref ref) {
      _watch(ref);
      return ref.read(giftRegisterApiProvider).registers();
    });

/// Settings of the selected register.
final FutureProvider<GiftRegister> giftSettingsProvider =
    FutureProvider.autoDispose<GiftRegister>((Ref ref) {
      _watch(ref);
      final String? id = ref.watch(giftRegisterSelectionProvider);
      return ref.read(giftRegisterApiProvider).settings(registerId: id);
    });

/// Pending invitations to co-edit someone's register, addressed to the
/// user (the inbox at `/gifts/invitations`).
final FutureProvider<List<GiftInvitation>> giftInvitationsProvider =
    FutureProvider.autoDispose<List<GiftInvitation>>((Ref ref) {
      _watch(ref);
      return ref.read(giftRegisterApiProvider).invitations();
    });

/// Upcoming events in every register the user can open (the `gift_events`
/// Home widget).
final FutureProvider<GiftUpcoming> giftUpcomingProvider =
    FutureProvider.autoDispose<GiftUpcoming>((Ref ref) {
      _watch(ref);
      return ref.read(giftRegisterApiProvider).upcoming();
    });

/// The selected register's next events (Gifts home).
final FutureProvider<CursorPage<GiftEvent>> giftHomeEventsProvider =
    FutureProvider.autoDispose<CursorPage<GiftEvent>>((Ref ref) {
      _watch(ref);
      final String? id = ref.watch(giftRegisterSelectionProvider);
      return ref
          .read(giftRegisterApiProvider)
          .events(registerId: id, limit: 10);
    });

/// The selected register's latest entries (Gifts home).
final FutureProvider<CursorPage<Gift>> giftRecentProvider =
    FutureProvider.autoDispose<CursorPage<Gift>>((Ref ref) {
      _watch(ref);
      final String? id = ref.watch(giftRegisterSelectionProvider);
      return ref.read(giftRegisterApiProvider).gifts(registerId: id, limit: 8);
    });

/// The selected register's seasons.
final FutureProvider<List<GiftSeason>> giftSeasonsProvider =
    FutureProvider.autoDispose<List<GiftSeason>>((Ref ref) {
      _watch(ref);
      final String? id = ref.watch(giftRegisterSelectionProvider);
      return ref.read(giftRegisterApiProvider).seasons(registerId: id);
    });

/// A family list query.
@immutable
class GiftFamilyQuery {
  /// Creates the query.
  const GiftFamilyQuery({this.text = '', this.archived = false});

  /// Name, city or member text.
  final String text;

  /// Archived cards instead of active ones.
  final bool archived;

  @override
  bool operator ==(Object other) =>
      other is GiftFamilyQuery &&
      other.text == text &&
      other.archived == archived;

  @override
  int get hashCode => Object.hash(text, archived);
}

/// Family cards of the selected register, page by page.
final AsyncNotifierProviderFamily<
  GiftFamiliesController,
  PagedList<GiftFamily>,
  GiftFamilyQuery
>
giftFamiliesProvider = AsyncNotifierProvider.autoDispose
    .family<GiftFamiliesController, PagedList<GiftFamily>, GiftFamilyQuery>(
      GiftFamiliesController.new,
    );

/// See [giftFamiliesProvider].
class GiftFamiliesController extends PagedListController<GiftFamily> {
  /// Creates the controller for [query].
  GiftFamiliesController(this.query);

  /// The query.
  final GiftFamilyQuery query;

  @override
  Future<PagedList<GiftFamily>> build() {
    ref.watch(giftRevisionProvider);
    ref.watch(giftRegisterSelectionProvider);
    return firstPage();
  }

  @override
  Future<CursorPage<GiftFamily>> fetchPage(String? cursor) => ref
      .read(giftRegisterApiProvider)
      .families(
        registerId: ref.read(giftRegisterSelectionProvider),
        query: query.text,
        status: query.archived ? 'archived' : 'active',
        cursor: cursor,
      );

  @override
  String keyOf(GiftFamily item) => item.id;
}

/// Active family cards of the user's own register whose name, city or
/// member matches the text (the first page): the picker other features use
/// (Things I Own records a given-away item on the user's own register,
/// whichever register the Gifts screens show).
final FutureProviderFamily<CursorPage<GiftFamily>, String>
giftOwnFamiliesProvider = FutureProvider.autoDispose
    .family<CursorPage<GiftFamily>, String>((Ref ref, String text) {
      _watch(ref);
      return ref
          .read(giftRegisterApiProvider)
          .families(query: text, status: 'active');
    });

/// Events of the selected register on one tab (`upcoming`, `past`), page
/// by page.
final AsyncNotifierProviderFamily<
  GiftEventsController,
  PagedList<GiftEvent>,
  String
>
giftEventsProvider = AsyncNotifierProvider.autoDispose
    .family<GiftEventsController, PagedList<GiftEvent>, String>(
      GiftEventsController.new,
    );

/// See [giftEventsProvider].
class GiftEventsController extends PagedListController<GiftEvent> {
  /// Creates the controller for [tab].
  GiftEventsController(this.tab);

  /// The tab.
  final String tab;

  @override
  Future<PagedList<GiftEvent>> build() {
    ref.watch(giftRevisionProvider);
    ref.watch(giftRegisterSelectionProvider);
    return firstPage();
  }

  @override
  Future<CursorPage<GiftEvent>> fetchPage(String? cursor) => ref
      .read(giftRegisterApiProvider)
      .events(
        registerId: ref.read(giftRegisterSelectionProvider),
        tab: tab,
        cursor: cursor,
      );

  @override
  String keyOf(GiftEvent item) => item.id;
}

/// One family card with its history both ways.
final FutureProviderFamily<GiftFamilyDetail, String> giftFamilyProvider =
    FutureProvider.autoDispose.family<GiftFamilyDetail, String>((
      Ref ref,
      String id,
    ) {
      _watch(ref);
      return ref.read(giftRegisterApiProvider).family(id);
    });

/// One event page.
final FutureProviderFamily<GiftEventDetail, String> giftEventProvider =
    FutureProvider.autoDispose.family<GiftEventDetail, String>((
      Ref ref,
      String id,
    ) {
      _watch(ref);
      return ref.read(giftRegisterApiProvider).event(id);
    });

/// Envelope counting mode of one of our events.
final FutureProviderFamily<GiftEnvelopeSession, String>
giftEnvelopeSessionProvider = FutureProvider.autoDispose
    .family<GiftEnvelopeSession, String>((Ref ref, String id) {
      _watch(ref);
      return ref.read(giftRegisterApiProvider).envelopes(id);
    });

/// The notes and coins of a currency, for the denomination counter.
final FutureProviderFamily<CashDenominationSetDto, String>
giftDenominationsProvider = FutureProvider.autoDispose
    .family<CashDenominationSetDto, String>((Ref ref, String currency) {
      ref.watch(currentUserIdProvider);
      return ref.read(giftRegisterApiProvider).denominations(currency);
    });

/// Active family cards of the selected register for envelope autocomplete
/// (the first 200, by name; new cards are added as they are created).
final FutureProvider<List<GiftFamily>> giftAutocompleteFamiliesProvider =
    FutureProvider.autoDispose<List<GiftFamily>>((Ref ref) async {
      ref.watch(currentUserIdProvider);
      final CursorPage<GiftFamily> page = await ref
          .read(giftRegisterApiProvider)
          .families(
            registerId: ref.watch(giftRegisterSelectionProvider),
            limit: 200,
          );
      return page.items;
    });

/// One gift (the edit form).
final FutureProviderFamily<Gift, String> giftProvider = FutureProvider
    .autoDispose
    .family<Gift, String>((Ref ref, String id) {
      _watch(ref);
      return ref.read(giftRegisterApiProvider).gift(id);
    });

/// Pages read at most per register when collecting linked transactions
/// (200 gifts a page: the fair-use cap of 5,000 gifts).
const int _linkedPagesMax = 25;

/// IDs of the user's transactions linked to a gift that counts
/// (`GET /gift-register/gifts?status=active` in every register the user
/// can open), so the transaction picker leaves them out.
final FutureProvider<Set<String>> giftLinkedTransactionIdsProvider =
    FutureProvider.autoDispose<Set<String>>((Ref ref) async {
      _watch(ref);
      final GiftRegisterApi api = ref.read(giftRegisterApiProvider);
      final List<GiftRegisterSummary> registers = await api.registers();
      final Set<String> ids = <String>{};
      for (final GiftRegisterSummary r in registers) {
        String? cursor;
        int pages = 0;
        do {
          final CursorPage<Gift> page = await api.gifts(
            registerId: r.id,
            status: 'active',
            cursor: cursor,
            limit: 200,
          );
          for (final Gift g in page.items) {
            final String? linked = g.linkedTransactionId;
            if (linked != null) {
              ids.add(linked);
            }
          }
          cursor = page.hasMore ? page.nextCursor : null;
          pages++;
        } while (cursor != null && pages < _linkedPagesMax);
      }
      return ids;
    });

/// What the transaction picker lists: transactions of [type] (`expense`
/// for a gift given, `income` for a gift received) in [currency], matching
/// [text].
@immutable
class GiftLinkQuery {
  /// Creates the query.
  const GiftLinkQuery({
    required this.type,
    required this.currency,
    this.text = '',
  });

  /// `expense` or `income`.
  final String type;

  /// The gift's currency.
  final String currency;

  /// Search text (description, notes, merchant).
  final String text;

  @override
  bool operator ==(Object other) =>
      other is GiftLinkQuery &&
      other.type == type &&
      other.currency == currency &&
      other.text == text;

  @override
  int get hashCode => Object.hash(type, currency, text);
}

/// The user's own transactions a gift can link (the first page of
/// matches): [GiftLinkQuery.type] and currency, not deleted and not
/// already linked to a gift that counts.
final FutureProviderFamily<List<TransactionDto>, GiftLinkQuery>
giftLinkableTransactionsProvider = FutureProvider.autoDispose
    .family<List<TransactionDto>, GiftLinkQuery>((
      Ref ref,
      GiftLinkQuery q,
    ) async {
      ref
        ..watch(currentUserIdProvider)
        ..watch(financeRevisionProvider);
      final Set<String> linked = await ref.watch(
        giftLinkedTransactionIdsProvider.future,
      );
      final CursorPage<TransactionDto> page = await ref
          .read(giftRegisterApiProvider)
          .linkableTransactions(
            type: q.type,
            currency: q.currency,
            query: q.text.isEmpty ? null : q.text,
          );
      return <TransactionDto>[
        for (final TransactionDto t in page.items)
          if (giftCanLink(t, type: q.type, currency: q.currency) &&
              !linked.contains(t.id))
            t,
      ];
    });

/// Whether a gift of [type] (`expense` or `income`) in [currency] can link
/// [t]: one of the user's own, of that type and currency, not deleted.
bool giftCanLink(
  TransactionDto t, {
  required String type,
  required String currency,
}) =>
    t.owned &&
    t.typeValue.json == type &&
    t.amount.currency == currency &&
    t.status != TransactionDtoStatus.voided &&
    t.deletedAt == null;

/// One season.
final FutureProviderFamily<GiftSeason, String> giftSeasonProvider =
    FutureProvider.autoDispose.family<GiftSeason, String>((Ref ref, String id) {
      _watch(ref);
      return ref.read(giftRegisterApiProvider).season(id);
    });

/// Every Gift Register change, each followed by a refresh of what shows it.
/// Creates take an idempotency key from the caller (kept across retries of
/// the same submission).
final Provider<GiftActions> giftActionsProvider = Provider<GiftActions>(
  GiftActions.new,
);

/// See [giftActionsProvider].
class GiftActions {
  /// Creates the actions.
  GiftActions(this._ref);

  final Ref _ref;

  GiftRegisterApi get _api => _ref.read(giftRegisterApiProvider);

  T _done<T>(T value, {bool finance = false}) {
    _ref.read(giftRevisionProvider.notifier).bump();
    if (finance) {
      _ref.financeChanged();
    }
    return value;
  }

  /// A new idempotency key.
  String newKey() => Idempotency.generateKey();

  /// Adds a family card.
  Future<GiftFamilyDetail> createFamily(GiftFamilyInput input, String key) =>
      _api.createFamily(input, key: key).then(_done);

  /// Edits a family card.
  Future<GiftFamilyDetail> updateFamily(String id, GiftFamilyPatch patch) =>
      _api.updateFamily(id, patch).then(_done);

  /// Archives or restores a family card.
  Future<GiftFamilyDetail> setArchived(
    String id, {
    required bool archived,
    required int version,
  }) => _api.setArchived(id, archived: archived, version: version).then(_done);

  /// Deletes a family card without gifts.
  Future<void> deleteFamily(String id, int version) =>
      _api.deleteFamily(id, version: version).then(_done);

  /// Adds an event.
  Future<GiftEventDetail> createEvent(GiftEventInput input, String key) =>
      _api.createEvent(input, key: key).then(_done);

  /// Edits an event.
  Future<GiftEventDetail> updateEvent(String id, GiftEventPatch patch) =>
      _api.updateEvent(id, patch).then(_done);

  /// Deletes an event without gifts.
  Future<void> deleteEvent(String id, int version) =>
      _api.deleteEvent(id, version: version).then(_done);

  /// Records the gift given at one of their events (a new payment, if any,
  /// shows in the user's money).
  Future<GiftEventDetail> markGiven(
    String id,
    GiftMarkGivenInput input,
    String key,
  ) => _api
      .markGiven(id, input, key: key)
      .then((GiftEventDetail d) => _done(d, finance: input.payment != null));

  /// Records a gift.
  Future<Gift> createGift(GiftInput input, String key) => _api
      .createGift(input, key: key)
      .then((Gift g) => _done(g, finance: input.payment != null));

  /// Edits a gift.
  Future<Gift> updateGift(String id, GiftPatch patch) =>
      _api.updateGift(id, patch).then(_done);

  /// Voids a gift entered by mistake: it stays in the history, marked
  /// voided with the optional [reason], and counts nowhere.
  Future<Gift> voidGift(String id, int version, {String? reason}) => _api
      .voidGift(id, GiftVoidInput(version: version, reason: reason))
      .then(_done);

  /// Restores a voided gift: it counts again.
  Future<Gift> restoreGift(String id, int version) =>
      _api.restoreGift(id, version: version).then(_done);

  /// Enters one envelope at our event.
  Future<GiftEnvelopeEntryResult> addEnvelope(
    String eventId,
    GiftEnvelopeInput input,
    String key,
  ) => _api.addEnvelope(eventId, input, key: key).then(_done);

  /// Saves the cash counted.
  Future<GiftEnvelopeSession> count(
    String eventId,
    GiftCountInput input,
    String key,
  ) => _api.count(eventId, input, key: key).then(_done);

  /// Deposits the counted cash into the user's accounts.
  Future<GiftEnvelopeSession> deposit(
    String eventId,
    GiftDepositInput input,
    String key,
  ) => _api
      .deposit(eventId, input, key: key)
      .then((GiftEnvelopeSession s) => _done(s, finance: true));

  /// Adds a season.
  Future<GiftSeason> createSeason(GiftSeasonInput input, String key) =>
      _api.createSeason(input, key: key).then(_done);

  /// Edits a season.
  Future<GiftSeason> updateSeason(String id, GiftSeasonPatch patch) =>
      _api.updateSeason(id, patch).then(_done);

  /// Deletes a season.
  Future<void> deleteSeason(String id, int version) =>
      _api.deleteSeason(id, version: version).then(_done);

  /// Changes the register's settings.
  Future<GiftRegister> updateSettings(GiftRegisterPatch patch) =>
      _api.updateSettings(patch).then(_done);

  /// Invites one friend to co-edit the user's own register (they get
  /// access once they accept).
  Future<GiftRegister> setCoEditor(String userId, int version) => _api
      .setCoEditor(GiftCoEditorInput(userId: userId, version: version))
      .then(_done);

  /// Withdraws the pending co-editor invitation.
  Future<GiftRegister> cancelInvitation(int version) =>
      _api.cancelInvitation(version: version).then(_done);

  /// Accepts an invitation: the user co-edits that register, which the
  /// Gifts screens then show.
  Future<GiftRegister> acceptInvitation(String id) async {
    final GiftRegister r = await _api.acceptInvitation(id);
    _ref.read(giftRegisterSelectionProvider.notifier).select(r.id);
    return _done(r);
  }

  /// Declines an invitation (nothing of the register was shared).
  Future<void> declineInvitation(String id) =>
      _api.declineInvitation(id).then(_done);

  /// Removes the co-editor (their access ends at once).
  Future<GiftRegister> removeCoEditor(int version) =>
      _api.removeCoEditor(version: version).then(_done);

  /// Stops co-editing someone's register.
  Future<void> leave(String registerId) async {
    await _api.leave(registerId);
    _ref.read(giftRegisterSelectionProvider.notifier).select(null);
    _done<void>(null);
  }
}

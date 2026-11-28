import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart'
    show AsyncNotifierProviderFamily, FutureProviderFamily;
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/idempotency.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/fx/data/fx_api.dart';
import 'package:montra_mobile/features/kitty/data/kitty_api.dart';

/// Bumped after every kitty write so cards, details, the dashboard widget
/// and "Held for others" are read again. Starts over for each signed-in
/// user.
final NotifierProvider<KittyRevision, int> kittyRevisionProvider =
    NotifierProvider<KittyRevision, int>(KittyRevision.new);

/// See [kittyRevisionProvider].
class KittyRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks kitty data as stale.
  void bump() => state++;
}

void _watchData(Ref ref) {
  // A kitty-paid group expense (and a linked kitty transfer) is a finance
  // write: cash on hand and positions change with it.
  ref
    ..watch(financeRevisionProvider)
    ..watch(kittyRevisionProvider);
}

/// Marks kitty and finance data as stale after a write made elsewhere (the
/// group expense form after a kitty-paid expense).
void kittyChanged(WidgetRef ref) {
  ref.read(kittyRevisionProvider.notifier).bump();
  ref.read(financeRevisionProvider.notifier).bump();
}

/// The user's open kitties across groups (the dashboard widget).
final FutureProvider<List<KittyDto>> myKittiesProvider =
    FutureProvider.autoDispose<List<KittyDto>>((Ref ref) {
      _watchData(ref);
      return ref.read(kittyApiProvider).mine();
    });

/// Money the user holds for others, per account ("Held for others").
final FutureProvider<List<KittyHeldDto>> kittiesHeldProvider =
    FutureProvider.autoDispose<List<KittyHeldDto>>((Ref ref) {
      _watchData(ref);
      return ref.read(kittyApiProvider).held();
    });

/// Which kitties of a group: `open` (draft to closing), `closed` (closed
/// and cancelled) or `all`.
typedef GroupKittiesKey = ({String groupId, String state});

/// A group's kitty cards.
final FutureProviderFamily<List<KittyDto>, GroupKittiesKey>
groupKittiesProvider = FutureProvider.autoDispose
    .family<List<KittyDto>, GroupKittiesKey>((Ref ref, GroupKittiesKey key) {
      _watchData(ref);
      return ref.read(kittyApiProvider).forGroup(key.groupId, state: key.state);
    });

/// The close plan of a kitty for a rule (null: the kitty's own rule).
typedef ClosePlanKey = ({String kittyId, String? rule});

/// What closing would give now (or the frozen plan once closing started).
final FutureProviderFamily<KittyClosePlanDto, ClosePlanKey> closePlanProvider =
    FutureProvider.autoDispose.family<KittyClosePlanDto, ClosePlanKey>((
      Ref ref,
      ClosePlanKey key,
    ) {
      _watchData(ref);
      return ref.read(kittyApiProvider).closePlan(key.kittyId, rule: key.rule);
    });

/// One kitty with every answer its screens give.
final AsyncNotifierProviderFamily<KittyDetailController, KittyDetailDto, String>
kittyDetailProvider = AsyncNotifierProvider.autoDispose
    .family<KittyDetailController, KittyDetailDto, String>(
      KittyDetailController.new,
    );

/// Loads a kitty and applies the user's answers to it. Changes send the
/// displayed `version` (the kitty's, or the record's own), so one made
/// elsewhere answers `VERSION_CONFLICT` (the screen then reloads). Every
/// successful change replaces the state with the server's answer and marks
/// kitty and finance data as stale.
class KittyDetailController extends AsyncNotifier<KittyDetailDto> {
  /// Creates the controller for [kittyId].
  KittyDetailController(this.kittyId);

  /// The kitty.
  final String kittyId;

  final IdempotentSubmission _handover = IdempotentSubmission();

  KittyApi get _api => ref.read(kittyApiProvider);

  int get _version => state.requireValue.version;

  @override
  Future<KittyDetailDto> build() {
    _watchData(ref);
    return _api.get(kittyId);
  }

  /// A versioned [step] (start, accept or decline holding, start spending,
  /// cancel, approve the treat, move my position).
  Future<void> step(KittyStep step, {String? fxRate}) =>
      apply(() => _api.step(kittyId, step, version: _version, fxRate: fxRate));

  /// Answers [contribution] (its own version).
  Future<void> answerContribution(
    KittyContributionDto contribution,
    KittyContributionAnswer answer, {
    String? note,
    String? reason,
    String? accountId,
  }) => apply(
    () => _api.answerContribution(
      kittyId,
      contribution.id,
      answer,
      KittyContributionAction(
        version: contribution.version,
        note: note,
        reason: reason,
        accountId: accountId,
      ),
    ),
  );

  /// Asks [toUserId] to take the kitty over (they must accept).
  Future<void> handOver(String toUserId) async {
    final Map<String, Object?> body = <String, Object?>{'to': toUserId};
    await apply(
      () => _api.handOver(kittyId, toUserId, key: _handover.keyFor(body)),
    );
    _handover.reset();
  }

  /// Answers [handover] (its own version); [received] is the amount the
  /// new holder actually received (accept only).
  Future<void> answerHandover(
    KittyHandoverDto handover,
    KittyHandoverAnswer answer, {
    String? received,
  }) => apply(
    () => _api.answerHandover(
      kittyId,
      handover.id,
      answer,
      KittyHandoverAction(version: handover.version, received: received),
    ),
  );

  /// Answers [settlement] (its own version).
  Future<void> answerSettlement(
    KittySettlementDto settlement,
    KittySettlementAnswer answer, {
    String? method,
    String? reason,
    String? accountId,
    String? fxRate,
  }) => apply(
    () => _api.answerSettlement(
      kittyId,
      settlement.id,
      answer,
      KittySettlementAction(
        version: settlement.version,
        method: method == null
            ? null
            : KittySettlementActionMethod.fromJson(method),
        reason: reason,
        accountId: accountId,
        fxRate: fxRate,
      ),
    ),
  );

  /// The holder chooses where they keep the money (null clears it).
  Future<void> setHolderAccount(String? accountId) =>
      apply(() => _api.setHolderAccount(kittyId, accountId: accountId));

  /// Adds a group member to the kitty with an initial [pledge].
  Future<void> addMember(String userId, {String? pledge}) => apply(
    () => _api.addMember(
      kittyId,
      KittyAddMemberInput(version: _version, userId: userId, pledge: pledge),
    ),
  );

  /// Starts closing by [rule] (the kitty's rule when null).
  Future<void> close({
    String? rule,
    String? rolloverTargetKittyId,
    String? treatDescription,
    String? fxRate,
  }) => apply(
    () => _api.close(
      kittyId,
      KittyCloseInput(
        version: _version,
        rule: rule == null ? null : KittyCloseInputRule.fromJson(rule),
        rolloverTargetKittyId: rolloverTargetKittyId,
        treatDescription: treatDescription,
        fxRate: fxRate,
      ),
    ),
  );

  /// Runs [request] and shows its answer.
  Future<void> apply(Future<KittyDetailDto> Function() request) async {
    final KittyRevision revision = ref.read(kittyRevisionProvider.notifier);
    final FinanceRevision finance = ref.read(financeRevisionProvider.notifier);
    final KittyDetailDto updated = await request();
    if (ref.mounted) {
      state = AsyncData<KittyDetailDto>(updated);
    }
    revision.bump();
    finance.bump();
  }
}

/// Montra's current rate for 1 unit of the pair's first currency in its
/// second (prefills a rate the person confirms); null when Montra has none.
final FutureProviderFamily<Rate?, (String, String)> kittyMontraRateProvider =
    FutureProvider.autoDispose.family<Rate?, (String, String)>((
      Ref ref,
      (String, String) pair,
    ) async {
      try {
        final ConversionDto c = await ref
            .watch(fxApiProvider)
            .convert(amount: '1', from: pair.$1, to: pair.$2);
        return c.rate;
      } on ApiException catch (error) {
        if (error.code == ErrorObjectCode.notFound) {
          return null;
        }
        rethrow;
      }
    });

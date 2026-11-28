import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart'
    show AsyncNotifierProviderFamily, FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/credit_cards/data/credit_cards_api.dart';

/// Bumped after every Credit Card Manager write so the overview, details,
/// cycle comparisons and the dashboard widget are read again. Starts over
/// for each signed-in user.
final NotifierProvider<CardsRevision, int> cardsRevisionProvider =
    NotifierProvider<CardsRevision, int>(CardsRevision.new);

/// See [cardsRevisionProvider].
class CardsRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks card data as stale.
  void bump() => state++;
}

/// The cards overview. Cycles, utilization and statuses depend on card
/// transactions, so finance writes re-read it too.
final FutureProvider<CardsOverview> cardsOverviewProvider =
    FutureProvider.autoDispose<CardsOverview>((Ref ref) {
      ref
        ..watch(cardsRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(creditCardsApiProvider).overview();
    });

/// The `cards` dashboard widget.
final FutureProvider<CardsSummary> cardsSummaryProvider =
    FutureProvider.autoDispose<CardsSummary>((Ref ref) {
      ref
        ..watch(cardsRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(creditCardsApiProvider).summary();
    });

/// One card with its current cycle, statements, fees and EMIs.
final AsyncNotifierProviderFamily<CardController, CardDetail, String>
cardProvider = AsyncNotifierProvider.autoDispose
    .family<CardController, CardDetail, String>(CardController.new);

/// Loads a card and changes it. Card changes send the displayed card
/// `version`, statement changes the statement's own `version`, so a change
/// made elsewhere answers `VERSION_CONFLICT` instead of being overwritten
/// (the caller reloads with [reload] and tells the person). Creates a retry
/// could duplicate take an idempotency key from the caller.
class CardController extends AsyncNotifier<CardDetail> {
  /// Creates the controller for [cardId].
  CardController(this.cardId);

  /// The card (its account ID).
  final String cardId;

  CreditCardsApi get _api => ref.read(creditCardsApiProvider);

  int get _version => state.requireValue.version;

  @override
  Future<CardDetail> build() {
    ref
      ..watch(cardsRevisionProvider)
      ..watch(financeRevisionProvider);
    return _api.get(cardId);
  }

  /// Saves settings ([input] gets the displayed version).
  Future<CardDetail> saveSettings(
    CardSettingsInput Function(int version) input,
  ) => _apply(() => _api.update(cardId, input(_version)));

  /// Stops managing the card (history kept).
  Future<CardDetail> archive() =>
      _apply(() => _api.archive(cardId, version: _version));

  /// Manages an archived card again.
  Future<CardDetail> unarchive() =>
      _apply(() => _api.unarchive(cardId, version: _version));

  /// Records a statement.
  Future<CardDetail> recordStatement(
    CardStatementInput input, {
    required String key,
  }) => _apply(() => _api.recordStatement(cardId, input, key: key));

  /// Edits a recorded statement ([input] carries the statement's version).
  Future<CardDetail> editStatement(
    String statementId,
    CardStatementEdit input,
  ) => _apply(() => _api.editStatement(cardId, statementId, input));

  /// Voids a recorded statement at its [version] (kept as history).
  Future<CardDetail> voidStatement(
    String statementId, {
    required int version,
  }) => _apply(() => _api.voidStatement(cardId, statementId, version: version));

  /// Tags a spend as a fee, or records a new fee.
  Future<CardDetail> recordFee(CardFeeInput input, {required String key}) =>
      _apply(() => _api.recordFee(cardId, input, key: key));

  /// Removes a fee tag (the transaction stays).
  Future<CardDetail> removeFee(String feeId) =>
      _apply(() => _api.removeFee(cardId, feeId, version: _version));

  /// Turns a purchase into a card EMI.
  Future<CardDetail> createEmi(CardEmiInput input, {required String key}) =>
      _apply(() => _api.createEmi(cardId, input, key: key));

  /// Reads the card again (after a version conflict).
  Future<void> reload() async {
    ref.invalidateSelf();
    try {
      await future;
    } on Object {
      // Shown by the screen state.
    }
  }

  Future<CardDetail> _apply(Future<CardDetail> Function() request) async {
    final CardsRevision revision = ref.read(cardsRevisionProvider.notifier);
    final CardDetail updated = await request();
    if (ref.mounted) {
      state = AsyncData<CardDetail>(updated);
    }
    revision.bump();
    return updated;
  }
}

/// A cycle comparison, keyed by `(card ID, statement date)`.
final FutureProviderFamily<CardCycleComparison, (String, String)>
cardCycleProvider = FutureProvider.autoDispose
    .family<CardCycleComparison, (String, String)>((
      Ref ref,
      (String, String) key,
    ) {
      ref
        ..watch(cardsRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(creditCardsApiProvider).cycle(key.$1, key.$2);
    });

/// A statement's revisions, keyed by `(card ID, statement ID)`.
final FutureProviderFamily<CardStatementHistory, (String, String)>
cardStatementHistoryProvider = FutureProvider.autoDispose
    .family<CardStatementHistory, (String, String)>((
      Ref ref,
      (String, String) key,
    ) {
      ref.watch(cardsRevisionProvider);
      return ref.read(creditCardsApiProvider).statementHistory(key.$1, key.$2);
    });

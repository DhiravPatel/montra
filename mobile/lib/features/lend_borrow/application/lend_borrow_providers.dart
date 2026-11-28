import 'dart:typed_data';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart'
    show AsyncNotifierProviderFamily, FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/lend_borrow/data/lend_borrow_api.dart';

/// Bumped after every Lend & Borrow write so the summary, lists, person
/// views and details are read again. Starts over for each signed-in user.
final NotifierProvider<LendBorrowRevision, int> lendBorrowRevisionProvider =
    NotifierProvider<LendBorrowRevision, int>(LendBorrowRevision.new);

/// See [lendBorrowRevisionProvider].
class LendBorrowRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Lend & Borrow data as stale.
  void bump() => state++;
}

void _watchData(Ref ref) {
  // A lending transfer is a finance write too (and a voided one shows a
  // warning on the IOU).
  ref
    ..watch(financeRevisionProvider)
    ..watch(lendBorrowRevisionProvider);
}

/// Totals per currency, the next promise date and what waits for the user
/// (Lend & Borrow home and the dashboard widget).
final FutureProvider<LendBorrowSummaryDto> lendBorrowSummaryProvider =
    FutureProvider.autoDispose<LendBorrowSummaryDto>((Ref ref) {
      _watchData(ref);
      return ref.read(lendBorrowApiProvider).summary();
    });

/// Money IOUs for a tab: `money` (drafts, waiting and open) or `settled`
/// (settled, forgiven and declined).
final FutureProviderFamily<List<Ioudto>, String> iousProvider = FutureProvider
    .autoDispose
    .family<List<Ioudto>, String>((Ref ref, String tab) {
      _watchData(ref);
      return ref.read(lendBorrowApiProvider).ious(tab: tab);
    });

/// Item loans for a tab: `open`, `closed` or `all`.
final FutureProviderFamily<List<ItemLoanDto>, String> itemLoansProvider =
    FutureProvider.autoDispose.family<List<ItemLoanDto>, String>((
      Ref ref,
      String tab,
    ) {
      _watchData(ref);
      return ref.read(lendBorrowApiProvider).items(tab: tab);
    });

/// Who a person view is about: a Montra user, or a typed name (private
/// records only).
typedef LendBorrowPersonKey = ({String? userId, String? name});

/// Everything with one person, with net per currency.
final FutureProviderFamily<LendBorrowPersonDto, LendBorrowPersonKey>
lendBorrowPersonProvider = FutureProvider.autoDispose
    .family<LendBorrowPersonDto, LendBorrowPersonKey>((
      Ref ref,
      LendBorrowPersonKey key,
    ) {
      _watchData(ref);
      return ref
          .read(lendBorrowApiProvider)
          .person(userId: key.userId, name: key.name);
    });

/// One IOU, with every answer the detail screen gives.
final AsyncNotifierProviderFamily<IouDetailController, IouDetailDto, String>
iouDetailProvider = AsyncNotifierProvider.autoDispose
    .family<IouDetailController, IouDetailDto, String>(IouDetailController.new);

/// Loads an IOU and applies the user's answers to it. Changes send the
/// displayed `version`, so one made elsewhere answers `VERSION_CONFLICT`
/// (the screen then reloads). Every successful change replaces the state
/// with the server's answer and marks Lend & Borrow data as stale.
class IouDetailController extends AsyncNotifier<IouDetailDto> {
  /// Creates the controller for [iouId].
  IouDetailController(this.iouId);

  /// The IOU.
  final String iouId;

  LendBorrowApi get _api => ref.read(lendBorrowApiProvider);

  int get _version => state.requireValue.version;

  @override
  Future<IouDetailDto> build() {
    _watchData(ref);
    return _api.iou(iouId);
  }

  /// Sends a draft to the friend for confirmation.
  Future<void> send() => apply(() => _api.send(iouId, version: _version));

  /// Keeps a draft private.
  Future<void> keepPrivate() =>
      apply(() => _api.keepPrivate(iouId, version: _version));

  /// Confirms a loan recorded with the user, optionally recording the
  /// money in [accountId] or linking existing transaction [transactionId].
  Future<void> confirm({String? accountId, String? transactionId}) => apply(
    () => _api.confirm(
      iouId,
      IouConfirmInput(
        version: _version,
        accountId: accountId,
        transactionId: transactionId,
      ),
    ),
  );

  /// Declines a loan recorded with the user.
  Future<void> decline({String? reason}) => apply(
    () =>
        _api.decline(iouId, IouDeclineInput(version: _version, reason: reason)),
  );

  /// Answers a proposal (`accept`, `reject` or `withdraw`).
  Future<void> answerProposal(String proposalId, String action) => apply(
    () => _api.answerProposal(iouId, proposalId, action, version: _version),
  );

  /// Confirms or rejects a reported repayment (its own `version`).
  Future<void> answerRepayment(
    IouRepaymentDto repayment, {
    required bool confirm,
    String? reason,
    String? accountId,
    String? transactionId,
  }) => apply(
    () => _api.answerRepayment(
      iouId,
      repayment.id,
      IouRepaymentActionInput(
        version: repayment.version,
        reason: reason,
        accountId: accountId,
        transactionId: transactionId,
      ),
      confirm: confirm,
    ),
  );

  /// Records repayment [repaymentId] in [accountId] (a new lending
  /// transfer) or links existing transaction [transactionId].
  Future<void> linkRepaymentAccount(
    String repaymentId, {
    String? accountId,
    String? transactionId,
  }) => apply(
    () => _api.linkRepaymentAccount(
      iouId,
      repaymentId,
      accountId: accountId,
      transactionId: transactionId,
    ),
  );

  /// Records the money given in [accountId] (a new lending transfer) or
  /// links existing transaction [transactionId].
  Future<void> linkAccount({String? accountId, String? transactionId}) => apply(
    () => _api.linkAccount(
      iouId,
      accountId: accountId,
      transactionId: transactionId,
    ),
  );

  /// Forgives [amount] (exact decimal), or everything that remains. With
  /// [recordAsGift] (the default) it is also added to the user's Gift
  /// Register as a gift given.
  Future<void> forgive({String? amount, bool recordAsGift = true}) => apply(
    () => _api.forgive(
      iouId,
      IouForgiveInput(
        version: _version,
        amount: amount,
        recordAsGift: recordAsGift,
      ),
    ),
  );

  /// The creator of a declined loan voids or keeps the lending transfer
  /// they recorded while it waited.
  Future<void> resolveDeclinedTransfer(IouDeclinedTransferInputAction action) =>
      apply(
        () => _api.resolveDeclinedTransfer(
          iouId,
          IouDeclinedTransferInput(version: _version, action: action),
        ),
      );

  /// Sends one polite reminder to the other person.
  Future<void> remind() => apply(() => _api.remind(iouId));

  /// Mutes or unmutes reminders for this loan.
  Future<void> setMuted(bool muted) =>
      apply(() => _api.muteReminders(iouId, muted: muted));

  /// Saves the private note ("" removes it).
  Future<void> saveNote(String body) => apply(() => _api.iouNote(iouId, body));

  /// Runs [request] and shows its answer.
  Future<void> apply(Future<IouDetailDto> Function() request) async {
    final LendBorrowRevision revision = ref.read(
      lendBorrowRevisionProvider.notifier,
    );
    final FinanceRevision finance = ref.read(financeRevisionProvider.notifier);
    final IouDetailDto updated = await request();
    if (ref.mounted) {
      state = AsyncData<IouDetailDto>(updated);
    }
    revision.bump();
    finance.bump();
  }
}

/// Which transactions to suggest: for the money given ([repaymentId] null)
/// or for one repayment.
typedef LinkCandidatesKey = ({String iouId, String? repaymentId});

/// The user's own transactions that could be linked instead of recording a
/// new lending transfer.
final FutureProviderFamily<List<LendingCandidate>, LinkCandidatesKey>
linkCandidatesProvider = FutureProvider.autoDispose
    .family<List<LendingCandidate>, LinkCandidatesKey>((
      Ref ref,
      LinkCandidatesKey key,
    ) {
      _watchData(ref);
      return ref
          .read(lendBorrowApiProvider)
          .linkCandidates(key.iouId, repaymentId: key.repaymentId);
    });

/// One item loan, with every answer the detail screen gives.
final AsyncNotifierProviderFamily<ItemLoanController, ItemLoanDto, String>
itemLoanDetailProvider = AsyncNotifierProvider.autoDispose
    .family<ItemLoanController, ItemLoanDto, String>(ItemLoanController.new);

/// Loads an item loan and applies the user's answers (with its `version`).
class ItemLoanController extends AsyncNotifier<ItemLoanDto> {
  /// Creates the controller for [itemId].
  ItemLoanController(this.itemId);

  /// The item loan.
  final String itemId;

  LendBorrowApi get _api => ref.read(lendBorrowApiProvider);

  int get _version => state.requireValue.version;

  @override
  Future<ItemLoanDto> build() {
    _watchData(ref);
    return _api.item(itemId);
  }

  /// The person who did not record it confirms ([accept]) or says it is
  /// wrong (the borrower that they have it, the lender that they lent it).
  Future<void> acknowledge({required bool accept}) =>
      apply(() => _api.acknowledge(itemId, accept: accept, version: _version));

  /// The lender marks it returned in [condition].
  Future<void> markReturned(
    ItemLoanReturnInputCondition condition, {
    String? note,
    String? returnedOn,
  }) => apply(
    () => _api.markReturned(
      itemId,
      ItemLoanReturnInput(
        version: _version,
        condition: condition,
        conditionNote: note,
        returnedOn: returnedOn,
      ),
    ),
  );

  /// The lender records it lost or damaged, optionally asking for
  /// [compensationAmount] in [compensationCurrency] (a money IOU the
  /// borrower confirms).
  Future<void> close(
    ItemLoanCloseInputOutcome outcome, {
    String? note,
    String? compensationAmount,
    String? compensationCurrency,
  }) => apply(
    () => _api.close(
      itemId,
      ItemLoanCloseInput(
        version: _version,
        outcome: outcome,
        note: note,
        compensationAmount: compensationAmount,
        compensationCurrency: compensationCurrency,
      ),
    ),
  );

  /// The lender gives it away.
  Future<void> giveAway({String? note}) => apply(
    () => _api.giveAway(
      itemId,
      ItemLoanGiveAwayInput(version: _version, note: note),
    ),
  );

  /// Saves the private note ("" removes it).
  Future<void> saveNote(String body) =>
      apply(() => _api.itemNote(itemId, body));

  /// Answers a proposal (`accept`, `reject` or `withdraw`).
  Future<void> answerProposal(String proposalId, String action) => apply(
    () =>
        _api.answerItemProposal(itemId, proposalId, action, version: _version),
  );

  /// Runs [request] and shows its answer.
  Future<void> apply(Future<ItemLoanDto> Function() request) async {
    final LendBorrowRevision revision = ref.read(
      lendBorrowRevisionProvider.notifier,
    );
    final ItemLoanDto updated = await request();
    if (ref.mounted) {
      state = AsyncData<ItemLoanDto>(updated);
    }
    revision.bump();
  }
}

/// An item loan's photo (the preview), fetched through a short-lived
/// signed link that is never stored. Invalidating it asks for a new link.
final FutureProviderFamily<Uint8List, String> itemLoanPhotoProvider =
    FutureProvider.autoDispose.family<Uint8List, String>((
      Ref ref,
      String fileId,
    ) async {
      final FileDownloader downloader = ref.read(fileDownloaderProvider);
      final DownloadedFile file = await downloader.fetch(
        await downloader.access(fileId, variant: FileVariant.preview),
      );
      if (!file.isImage || file.bytes.isEmpty) {
        throw const FormatException('not an image');
      }
      return file.bytes;
    });

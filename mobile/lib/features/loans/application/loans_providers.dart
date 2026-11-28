import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart'
    show AsyncNotifierProviderFamily, FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/loans/data/loans_api.dart';

/// Bumped after every Loans write so lists, details, schedules, the
/// planner, the calendar and the dashboard widget are read again. Starts
/// over for each signed-in user.
final NotifierProvider<LoansRevision, int> loansRevisionProvider =
    NotifierProvider<LoansRevision, int>(LoansRevision.new);

/// See [loansRevisionProvider].
class LoansRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Loans data as stale.
  void bump() => state++;
}

/// The loans for one `status` filter (`active`, `closed`, `archived`,
/// `all`). The account check depends on balances, so finance writes
/// re-read it too.
final FutureProviderFamily<List<Loan>, String> loansListProvider =
    FutureProvider.autoDispose.family<List<Loan>, String>((
      Ref ref,
      String status,
    ) {
      ref
        ..watch(loansRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(loansApiProvider).list(status: status);
    });

/// The `loans` dashboard widget (and the list's header).
final FutureProvider<LoansSummary> loansSummaryProvider =
    FutureProvider.autoDispose<LoansSummary>((Ref ref) {
      ref
        ..watch(loansRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(loansApiProvider).summary();
    });

/// One loan with its terms, totals, events, account check and
/// explanations.
final AsyncNotifierProviderFamily<LoanController, LoanDetail, String>
loanProvider = AsyncNotifierProvider.autoDispose
    .family<LoanController, LoanDetail, String>(LoanController.new);

/// Loads a loan and changes it. Changes send the displayed `version`, so a
/// change made elsewhere answers `VERSION_CONFLICT` instead of being
/// overwritten (the caller reloads with [reload] and tells the person).
/// Creates a retry could duplicate take an idempotency key from the
/// caller. Nothing here changes an account balance.
class LoanController extends AsyncNotifier<LoanDetail> {
  /// Creates the controller for [loanId].
  LoanController(this.loanId);

  /// The loan.
  final String loanId;

  LoansApi get _api => ref.read(loansApiProvider);

  int get _version => state.requireValue.version;

  @override
  Future<LoanDetail> build() {
    ref
      ..watch(loansRevisionProvider)
      ..watch(financeRevisionProvider);
    return _api.get(loanId);
  }

  /// Replaces every term ([input] gets the displayed version).
  Future<LoanDetail> saveTerms(LoanUpdate Function(int version) input) =>
      _apply(() => _api.update(loanId, input(_version)));

  /// Archives the loan (kept as a record).
  Future<LoanDetail> archive() =>
      _apply(() => _api.archive(loanId, version: _version));

  /// Restores an archived loan.
  Future<LoanDetail> unarchive() =>
      _apply(() => _api.unarchive(loanId, version: _version));

  /// Records an event ([input] gets the displayed version).
  Future<LoanDetail> recordEvent(
    LoanEventCreate Function(int version) input, {
    required String key,
  }) => _apply(() => _api.createEvent(loanId, input(_version), key: key));

  /// Confirms a planned prepayment was made.
  Future<LoanDetail> confirmEvent(String eventId) =>
      _apply(() => _api.confirmEvent(loanId, eventId, version: _version));

  /// Voids an event (it stays as history).
  Future<LoanDetail> voidEvent(String eventId, {String? reason}) => _apply(
    () => _api.voidEvent(loanId, eventId, version: _version, reason: reason),
  );

  /// Links payments to installments ([links] get the displayed version).
  Future<LoanDetail> link(List<LoanLinkInput> links, {required String key}) =>
      _apply(
        () => _api.link(
          loanId,
          LoanLinksCreate(version: _version, links: links),
          key: key,
        ),
      );

  /// Unlinks a payment (kept as history).
  Future<LoanDetail> unlink(String linkId) =>
      _apply(() => _api.unlink(loanId, linkId, version: _version));

  /// Uses the lender's [rows] as the schedule.
  Future<LoanDetail> useLenderSchedule(List<LoanLenderRowInput> rows) => _apply(
    () => _api.replaceLenderSchedule(
      loanId,
      LoanLenderSchedule(version: _version, rows: rows),
    ),
  );

  /// Goes back to Montra's formula.
  Future<LoanDetail> useFormula() =>
      _apply(() => _api.useFormula(loanId, version: _version));

  /// Reads the loan again (after a version conflict).
  Future<void> reload() async {
    ref.invalidateSelf();
    try {
      await future;
    } on Object {
      // Shown by the screen state.
    }
  }

  Future<LoanDetail> _apply(Future<LoanDetail> Function() request) async {
    final LoansRevision revision = ref.read(loansRevisionProvider.notifier);
    final LoanDetail updated = await request();
    if (ref.mounted) {
      state = AsyncData<LoanDetail>(updated);
    }
    revision.bump();
    return updated;
  }
}

/// A loan's schedule with every row's status and linked payments.
final FutureProviderFamily<LoanSchedule, String> loanScheduleProvider =
    FutureProvider.autoDispose.family<LoanSchedule, String>((
      Ref ref,
      String id,
    ) {
      ref
        ..watch(loansRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(loansApiProvider).schedule(id);
    });

/// A loan's timeline, newest first.
final FutureProviderFamily<List<LoanTimelineEntry>, String>
loanTimelineProvider = FutureProvider.autoDispose
    .family<List<LoanTimelineEntry>, String>((Ref ref, String id) {
      ref.watch(loansRevisionProvider);
      return ref.read(loansApiProvider).timeline(id);
    });

/// Interest and principal per financial year.
final FutureProviderFamily<LoanFinancialYears, String>
loanFinancialYearsProvider = FutureProvider.autoDispose
    .family<LoanFinancialYears, String>((Ref ref, String id) {
      ref
        ..watch(loansRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(loansApiProvider).financialYears(id);
    });

/// Payments that look like EMIs of a loan (new transactions re-read it).
final FutureProviderFamily<LoanSuggestions, String> loanSuggestionsProvider =
    FutureProvider.autoDispose.family<LoanSuggestions, String>((
      Ref ref,
      String id,
    ) {
      ref
        ..watch(loansRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(loansApiProvider).suggestions(id);
    });

/// The debt-free planner's saved settings and debts.
final FutureProvider<LoanPlannerSetup> loanPlannerSetupProvider =
    FutureProvider.autoDispose<LoanPlannerSetup>((Ref ref) {
      ref
        ..watch(loansRevisionProvider)
        ..watch(financeRevisionProvider);
      return ref.read(loansApiProvider).planner();
    });

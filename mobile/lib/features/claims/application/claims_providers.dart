import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/claims/data/claims_api.dart';

/// Claims change transactions and analytics, so every claims read follows
/// the finance revision (claims writes call `financeChanged()`).
final FutureProvider<ClaimsSummaryDto> claimsSummaryProvider =
    FutureProvider.autoDispose<ClaimsSummaryDto>((Ref ref) {
      ref.watch(financeRevisionProvider);
      return ref.read(claimsApiProvider).summary();
    });

/// Claims for one list view (`open`, `submitted`, `paid`, `cancelled`).
final FutureProviderFamily<List<ClaimSummaryDto>, String> claimsListProvider =
    FutureProvider.autoDispose.family<List<ClaimSummaryDto>, String>((
      Ref ref,
      String view,
    ) {
      ref.watch(financeRevisionProvider);
      return ref.read(claimsApiProvider).list(view);
    });

/// One claim.
final FutureProviderFamily<ClaimDto, String> claimProvider = FutureProvider
    .autoDispose
    .family<ClaimDto, String>((Ref ref, String id) {
      ref.watch(financeRevisionProvider);
      return ref.read(claimsApiProvider).get(id);
    });

/// The person's payer labels.
final FutureProvider<List<ClaimPayerDto>> claimPayersProvider =
    FutureProvider.autoDispose<List<ClaimPayerDto>>((Ref ref) {
      ref.watch(financeRevisionProvider);
      return ref.read(claimsApiProvider).payers();
    });

/// Which unclaimed expenses the builder lists: one payer's, optionally
/// dated [from]–[to] (`YYYY-MM-DD`, the "by date range" preview).
typedef UnclaimedQuery = ({String payerId, String? from, String? to});

/// Unclaimed reimbursable expenses of one payer (the builder's choice).
final FutureProviderFamily<List<ReimbursableExpenseDto>, UnclaimedQuery>
unclaimedExpensesProvider = FutureProvider.autoDispose
    .family<List<ReimbursableExpenseDto>, UnclaimedQuery>((
      Ref ref,
      UnclaimedQuery q,
    ) {
      ref.watch(financeRevisionProvider);
      return ref
          .read(claimsApiProvider)
          .reimbursables(payerId: q.payerId, from: q.from, to: q.to);
    });

/// Settings: the net-of-reimbursements view and the waiting reminder.
final FutureProvider<ClaimSettingsDto> claimSettingsProvider =
    FutureProvider.autoDispose<ClaimSettingsDto>((Ref ref) {
      ref.watch(financeRevisionProvider);
      return ref.read(claimsApiProvider).settings();
    });

/// Incoming transactions that could pay a claim.
final FutureProviderFamily<List<ClaimPaymentCandidate>, String>
claimPaymentCandidatesProvider = FutureProvider.autoDispose
    .family<List<ClaimPaymentCandidate>, String>((Ref ref, String id) {
      ref.watch(financeRevisionProvider);
      return ref.read(claimsApiProvider).candidates(id);
    });

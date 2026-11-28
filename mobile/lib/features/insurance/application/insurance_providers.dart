import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/insurance/data/insurance_api.dart';
import 'package:montra_mobile/features/insurance/domain/insurance_display.dart';

/// Bumped after every Insurance write so the home, the lists, the policy
/// and the Home card are read again. Starts over for each user.
final NotifierProvider<InsuranceRevision, int> insuranceRevisionProvider =
    NotifierProvider<InsuranceRevision, int>(InsuranceRevision.new);

/// See [insuranceRevisionProvider].
class InsuranceRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks Insurance data as stale.
  void bump() => state++;
}

/// The Insurance home: cover on record, premiums per year, premiums coming
/// up and policies ending soon.
final FutureProvider<InsuranceOverview> insuranceOverviewProvider =
    FutureProvider.autoDispose<InsuranceOverview>((Ref ref) {
      ref.watch(insuranceRevisionProvider);
      // A voided or restored transaction can pay or un-pay a premium.
      ref.watch(financeRevisionProvider);
      return ref.read(insuranceApiProvider).overview();
    });

/// The Home card: premiums coming up.
final FutureProvider<InsuranceSummary> insuranceSummaryProvider =
    FutureProvider.autoDispose<InsuranceSummary>((Ref ref) {
      ref.watch(insuranceRevisionProvider);
      ref.watch(financeRevisionProvider);
      return ref.read(insuranceApiProvider).summary();
    });

/// Policies by status filter (open, ended or all).
final FutureProviderFamily<List<InsurancePolicy>, String>
insurancePoliciesProvider = FutureProvider.autoDispose
    .family<List<InsurancePolicy>, String>((Ref ref, String status) {
      ref.watch(insuranceRevisionProvider);
      ref.watch(financeRevisionProvider);
      return ref.read(insuranceApiProvider).list(status: status);
    });

/// One policy's detail.
final FutureProviderFamily<InsurancePolicyDetail, String>
insurancePolicyProvider = FutureProvider.autoDispose
    .family<InsurancePolicyDetail, String>((Ref ref, String id) {
      ref.watch(insuranceRevisionProvider);
      ref.watch(financeRevisionProvider);
      return ref.read(insuranceApiProvider).get(id);
    });

/// Which transactions could pay one premium.
typedef PremiumCandidatesQuery = ({String policyId, String dueOn});

/// Your posted expenses near a due date that pay no premium yet.
final FutureProviderFamily<
  List<InsurancePremiumCandidate>,
  PremiumCandidatesQuery
>
insuranceCandidatesProvider = FutureProvider.autoDispose
    .family<List<InsurancePremiumCandidate>, PremiumCandidatesQuery>((
      Ref ref,
      PremiumCandidatesQuery q,
    ) {
      ref.watch(insuranceRevisionProvider);
      ref.watch(financeRevisionProvider);
      return ref
          .read(insuranceApiProvider)
          .candidates(q.policyId, dueOn: q.dueOn);
    });

/// The reminder settings.
final FutureProvider<InsuranceSettings> insuranceSettingsProvider =
    FutureProvider.autoDispose<InsuranceSettings>((Ref ref) {
      ref.watch(insuranceRevisionProvider);
      return ref.read(insuranceApiProvider).settings();
    });

/// Runs Insurance writes and keeps every screen in step: after a success
/// the Insurance data is read again (and the finance data too when a write
/// recorded an expense); after a stale version or a state changed
/// elsewhere the data is read again as well, and the error is rethrown so
/// the screen can say the latest version was loaded.
final Provider<InsuranceController> insuranceControllerProvider =
    Provider<InsuranceController>(InsuranceController.new);

/// See [insuranceControllerProvider].
class InsuranceController {
  /// Creates the controller over [ref].
  InsuranceController(this._ref);

  final Ref _ref;

  InsuranceApi get _api => _ref.read(insuranceApiProvider);

  /// Runs [call]; [financeChanged] also refreshes accounts and
  /// transactions (a recorded expense).
  Future<T> run<T>(
    Future<T> Function(InsuranceApi api) call, {
    bool financeChanged = false,
  }) async {
    try {
      final T out = await call(_api);
      _ref.read(insuranceRevisionProvider.notifier).bump();
      if (financeChanged) {
        _ref.financeChanged();
      }
      return out;
    } on Object catch (error) {
      if (isStaleInsuranceError(error)) {
        _ref.read(insuranceRevisionProvider.notifier).bump();
      }
      rethrow;
    }
  }
}

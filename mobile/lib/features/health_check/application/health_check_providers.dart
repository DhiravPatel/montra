import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show FutureProviderFamily;
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/features/health_check/data/health_check_api.dart';

/// Bumped after every health check write (a snapshot, saved settings) so
/// the screen, the history and the Home card are read again. Starts over
/// for each user.
final NotifierProvider<HealthCheckRevision, int> healthCheckRevisionProvider =
    NotifierProvider<HealthCheckRevision, int>(HealthCheckRevision.new);

/// See [healthCheckRevisionProvider].
class HealthCheckRevision extends Notifier<int> {
  @override
  int build() {
    ref.watch(currentUserIdProvider);
    return 0;
  }

  /// Marks health check data as stale.
  void bump() => state++;
}

/// The health check: every measure. Any finance write changes the inputs.
final FutureProvider<HealthCheck> healthCheckProvider =
    FutureProvider.autoDispose<HealthCheck>((Ref ref) {
      ref.watch(healthCheckRevisionProvider);
      ref.watch(financeRevisionProvider);
      return ref.read(healthCheckApiProvider).get();
    });

/// The Home card: x of y in the good band.
final FutureProvider<HealthCheckSummary> healthSummaryProvider =
    FutureProvider.autoDispose<HealthCheckSummary>((Ref ref) {
      ref.watch(healthCheckRevisionProvider);
      ref.watch(financeRevisionProvider);
      return ref.read(healthCheckApiProvider).summary();
    });

/// One measure today and in every snapshot, by measure key.
final FutureProviderFamily<HealthMeasureHistory, String> healthHistoryProvider =
    FutureProvider.autoDispose.family<HealthMeasureHistory, String>((
      Ref ref,
      String key,
    ) {
      ref.watch(healthCheckRevisionProvider);
      ref.watch(financeRevisionProvider);
      return ref.read(healthCheckApiProvider).history(key);
    });

/// The settings with the active accounts and spending categories.
final FutureProvider<HealthCheckSettings> healthSettingsProvider =
    FutureProvider.autoDispose<HealthCheckSettings>((Ref ref) {
      ref.watch(healthCheckRevisionProvider);
      return ref.read(healthCheckApiProvider).settings();
    });

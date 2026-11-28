import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/analytics/product_analytics.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';
import 'package:montra_mobile/features/onboarding/application/onboarding_controller.dart';
import 'package:montra_mobile/features/settings/data/preferences_api.dart';

import '../../helpers/fakes.dart';
import '../../helpers/finance_fakes.dart';

void main() {
  late ProductAnalytics analytics;
  late MockPreferencesApi api;

  setUp(() {
    analytics = ProductAnalytics(
      send: (AnalyticsBatchInput b) async {},
      clientVersion: '1.0.0+1',
    )..setEnabled(true);
    api = MockPreferencesApi();
    when(
      () => api.recordOnboarding(
        completed: any(named: 'completed'),
        skipped: any(named: 'skipped'),
        complete: any(named: 'complete'),
      ),
    ).thenAnswer(
      (Invocation i) async => OnboardingDto(
        completedSteps: i.namedArguments[#completed] as List<String>,
        skippedSteps: i.namedArguments[#skipped] as List<String>,
      ),
    );
  });

  tearDown(() => analytics.setEnabled(false));

  List<(AnalyticsEventInputStep?, AnalyticsEventInputOutcome?)> events() =>
      <(AnalyticsEventInputStep?, AnalyticsEventInputOutcome?)>[
        for (final AnalyticsEventInput e in analytics.pending)
          (e.step, e.outcome),
      ];

  test('each page is reported once per outcome with the analytics page '
      'ids; resuming reports nothing', () async {
    final ProviderContainer c = ProviderContainer(
      overrides: [
        appConfigProvider.overrideWithValue(testConfig),
        secureStoreProvider.overrideWithValue(MemorySecureStore()),
        preferencesApiProvider.overrideWithValue(api),
        productAnalyticsProvider.overrideWithValue(analytics),
        ...signedInOverrides(onboardingCompleted: false),
      ],
    );
    addTearDown(c.dispose);
    c.listen(onboardingControllerProvider, (_, _) {});
    final OnboardingController controller =
        c.read(onboardingControllerProvider.notifier)..resume(
          const OnboardingDto(
            completedSteps: <String>['welcome'],
            skippedSteps: <String>[],
          ),
        );
    expect(events(), isEmpty);

    controller
      ..complete(<String>[OnboardingSteps.welcome])
      ..complete(<String>[OnboardingSteps.privacy])
      ..complete(OnboardingSteps.region)
      ..skip(<String>[OnboardingSteps.income])
      ..skip(<String>[OnboardingSteps.privacy])
      ..complete(<String>[OnboardingSteps.accounts])
      ..complete(<String>[OnboardingSteps.accounts]);
    await controller.finish(
      remaining: <String>[
        OnboardingSteps.accounts,
        OnboardingSteps.categories,
        OnboardingSteps.notifications,
      ],
    );

    expect(events(), <(AnalyticsEventInputStep?, AnalyticsEventInputOutcome?)>[
      (AnalyticsEventInputStep.privacy, AnalyticsEventInputOutcome.completed),
      (AnalyticsEventInputStep.region, AnalyticsEventInputOutcome.completed),
      (AnalyticsEventInputStep.income, AnalyticsEventInputOutcome.skipped),
      (AnalyticsEventInputStep.accounts, AnalyticsEventInputOutcome.completed),
      (AnalyticsEventInputStep.categories, AnalyticsEventInputOutcome.skipped),
      (
        AnalyticsEventInputStep.notifications,
        AnalyticsEventInputOutcome.skipped,
      ),
    ]);
  });

  test('server step ids map to the onboarding pages', () {
    for (final String id in OnboardingSteps.region) {
      expect(OnboardingSteps.pageOf(id), AnalyticsEventInputStep.region);
    }
    expect(OnboardingSteps.pageOf('goals'), AnalyticsEventInputStep.goals);
    expect(OnboardingSteps.pageOf('somewhere'), isNull);
  });
}

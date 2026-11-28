import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:montra_mobile/core/analytics/product_analytics.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/settings/app_preferences.dart';
import 'package:montra_mobile/features/settings/data/preferences_api.dart';

/// Onboarding step IDs the server accepts (`POST /me/onboarding`).
abstract final class OnboardingSteps {
  static const String welcome = 'welcome';
  static const String privacy = 'privacy';
  static const String country = 'country';
  static const String currency = 'currency';
  static const String timezone = 'timezone';
  static const String income = 'income';
  static const String goals = 'goals';
  static const String accounts = 'accounts';
  static const String categories = 'categories';
  static const String notifications = 'notifications';

  /// The region page covers three server steps (its week and month start
  /// fields are saved as preferences with them).
  static const List<String> region = <String>[country, currency, timezone];

  /// The onboarding page a step ID belongs to, as product analytics names
  /// it (the three region steps are one page); null for unknown IDs.
  static AnalyticsEventInputStep? pageOf(String step) {
    if (region.contains(step)) {
      return AnalyticsEventInputStep.region;
    }
    final AnalyticsEventInputStep page = AnalyticsEventInputStep.fromJson(step);
    return page == AnalyticsEventInputStep.unrecognized ? null : page;
  }
}

/// Steps completed and skipped so far. The server merges what each call
/// sends with what it stored (a completed step wins over a skipped one).
@immutable
class OnboardingProgress {
  /// Creates the progress.
  const OnboardingProgress({
    this.completed = const <String>[],
    this.skipped = const <String>[],
  });

  /// Completed step IDs, in order.
  final List<String> completed;

  /// Skipped step IDs, in order.
  final List<String> skipped;

  /// Marks [steps] completed (a later answer replaces a skip).
  OnboardingProgress complete(Iterable<String> steps) => OnboardingProgress(
    completed: <String>[
      ...completed,
      for (final String s in steps)
        if (!completed.contains(s)) s,
    ],
    skipped: <String>[
      for (final String s in skipped)
        if (!steps.contains(s)) s,
    ],
  );

  /// Marks [steps] skipped unless they were completed.
  OnboardingProgress skip(Iterable<String> steps) => OnboardingProgress(
    completed: completed,
    skipped: <String>[
      ...skipped,
      for (final String s in steps)
        if (!skipped.contains(s) && !completed.contains(s)) s,
    ],
  );
}

/// Drives onboarding: saves preferences as the user answers and records
/// the completed/skipped steps when they finish (or skip the rest).
final NotifierProvider<OnboardingController, OnboardingProgress>
onboardingControllerProvider =
    NotifierProvider.autoDispose<OnboardingController, OnboardingProgress>(
      OnboardingController.new,
    );

/// See [onboardingControllerProvider].
class OnboardingController extends Notifier<OnboardingProgress> {
  PreferencesApi get _api => ref.read(preferencesApiProvider);

  @override
  OnboardingProgress build() => const OnboardingProgress();

  /// Starts from progress saved earlier (`GET /me/onboarding`).
  void resume(OnboardingDto saved) {
    state = const OnboardingProgress()
        .skip(saved.skippedSteps)
        .complete(saved.completedSteps);
  }

  /// Saves progress so setup can resume later. Best effort: finishing sends
  /// everything again, so a failure here is not shown.
  Future<void> saveProgress() async {
    final OnboardingProgress now = state;
    try {
      await _api.recordOnboarding(
        completed: now.completed,
        skipped: now.skipped,
        complete: false,
      );
    } on Object {
      // Kept for the final call.
    }
  }

  /// Records [steps] as completed.
  void complete(Iterable<String> steps) => _move(state.complete(steps));

  /// Records [steps] as skipped.
  void skip(Iterable<String> steps) => _move(state.skip(steps));

  void _move(OnboardingProgress next) {
    final OnboardingProgress before = state;
    state = next;
    _report(before, next);
  }

  /// Reports each page newly completed or skipped to product analytics (a
  /// no-op unless the user opted in). Resuming reports nothing.
  void _report(OnboardingProgress before, OnboardingProgress after) {
    try {
      final ProductAnalytics analytics = ref.read(productAnalyticsProvider);
      void report(
        List<String> now,
        List<String> earlier,
        AnalyticsEventInputOutcome outcome,
      ) {
        final Set<AnalyticsEventInputStep> pages = <AnalyticsEventInputStep>{
          for (final String step in now)
            if (!earlier.contains(step)) ?OnboardingSteps.pageOf(step),
        };
        for (final AnalyticsEventInputStep page in pages) {
          analytics.onboardingStep(page, outcome);
        }
      }

      report(
        after.completed,
        before.completed,
        AnalyticsEventInputOutcome.completed,
      );
      report(after.skipped, before.skipped, AnalyticsEventInputOutcome.skipped);
    } on Object {
      // Analytics never affects onboarding.
    }
  }

  /// Saves preference changes, applies them app wide at once (so a new
  /// first day of the week or date format is used by the next steps) and
  /// mirrors base currency and time zone in the signed-in user's summary.
  /// Throws `ApiException`.
  Future<PreferencesDto> savePreferences(PreferencesPatch patch) async {
    final PreferencesDto saved = await _api.updatePreferences(patch);
    if (!ref.mounted) {
      return saved;
    }
    ref.read(preferencesSnapshotProvider.notifier).update(saved);
    ref
        .read(authControllerProvider.notifier)
        .updateUser(
          (UserDto u) => UserDto.fromJson(<String, Object?>{
            ...u.toJson(),
            'base_currency': saved.baseCurrency,
            'timezone': saved.timezone,
            'locale': saved.locale,
          }),
        );
    return saved;
  }

  /// Finishes onboarding: every step not answered yet counts as skipped.
  /// Throws `ApiException`; on success routing moves to Home.
  Future<void> finish({Iterable<String> remaining = const <String>[]}) async {
    final OnboardingProgress last = state.skip(remaining);
    await _api.recordOnboarding(
      completed: last.completed,
      skipped: last.skipped,
      complete: true,
    );
    if (!ref.mounted) {
      return;
    }
    _move(last);
    ref
        .read(authControllerProvider.notifier)
        .updateUser(
          (UserDto u) => UserDto.fromJson(<String, Object?>{
            ...u.toJson(),
            'onboarding_completed': true,
          }),
        );
  }
}

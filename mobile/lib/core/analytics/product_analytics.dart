import 'dart:async';

import 'package:flutter/widgets.dart' show AppLifecycleState;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:meta/meta.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/endpoints.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/finance/finance_refresh.dart';
import 'package:montra_mobile/core/settings/app_preferences.dart';

/// Sends one batch (`POST /analytics/events`); throws on failure.
typedef AnalyticsSender = Future<void> Function(AnalyticsBatchInput batch);

/// Privacy-minimal, first-party product analytics (PA-001).
///
/// Counts four kinds of events, each carrying one closed value only: the
/// route *template* of a screen (`/budgets/:budgetId`, never an ID), a
/// feature key, an onboarding page outcome and an error code. Nothing else
/// is ever recorded: no amounts, names, IDs, search terms, location or
/// timestamps, and event content is never logged.
///
/// Everything is a no-op unless [setEnabled] turned it on (signed in and
/// `analytics_opt_in` on). Events wait in a bounded in-memory queue and go
/// out in one batch at [flushAt] events, [flushDelay] after the first
/// queued event, or when the app is paused, hidden or closed. Nothing is
/// sent while offline (the queue waits for the connection). A batch is
/// retried at most once after a network failure or a 5xx answer, then
/// dropped; any other refusal drops it. Turning it off drops the queue at
/// once. No call ever throws or blocks the caller.
class ProductAnalytics {
  /// Creates the module. [clientVersion] is the app version as configured
  /// (`1.0.0+1`); see [analyticsAppVersion].
  ProductAnalytics({
    required this._send,
    required String clientVersion,
    this.flushAt = 20,
    this.maxQueued = 50,
    this.flushDelay = const Duration(seconds: 30),
    this.retryDelay = const Duration(seconds: 3),
  }) : appVersion = analyticsAppVersion(clientVersion);

  final AnalyticsSender _send;

  /// The version sent with every batch; null when the app's version has no
  /// MAJOR.MINOR.PATCH form, in which case nothing is ever sent.
  final String? appVersion;

  /// Queue length that sends a batch at once.
  final int flushAt;

  /// Most events kept while waiting (the oldest are dropped first). Also
  /// the contract's batch limit.
  final int maxQueued;

  /// Time after the first queued event before the batch is sent.
  final Duration flushDelay;

  /// Wait before the single retry.
  final Duration retryDelay;

  final List<AnalyticsEventInput> _queue = <AnalyticsEventInput>[];
  Timer? _timer;
  bool _enabled = false;
  bool _online = true;
  bool _sending = false;
  bool _disposed = false;
  String? _lastRoute;

  /// Bumped whenever the module is turned off, so a batch already on its
  /// way is not retried after a withdrawal.
  int _generation = 0;

  /// Whether events are recorded.
  bool get enabled => _enabled && appVersion != null && !_disposed;

  /// Events waiting to be sent (for tests).
  @visibleForTesting
  List<AnalyticsEventInput> get pending =>
      List<AnalyticsEventInput>.unmodifiable(_queue);

  /// Turns the module on or off. Off drops every queued event and cancels
  /// the pending send immediately.
  void setEnabled(bool on) {
    if (_disposed) {
      return;
    }
    if (!on) {
      _generation++;
      _queue.clear();
      _timer?.cancel();
      _timer = null;
      _lastRoute = null;
    }
    _enabled = on;
  }

  /// Records connectivity; going back online sends what waited.
  void setOnline(bool online) {
    final bool wasOffline = !_online;
    _online = online;
    if (online && wasOffline && _queue.isNotEmpty) {
      unawaited(flush());
    }
  }

  /// Sends what is queued when the app leaves the foreground.
  void lifecycleChanged(AppLifecycleState state) {
    if (state == AppLifecycleState.paused ||
        state == AppLifecycleState.hidden ||
        state == AppLifecycleState.detached) {
      unawaited(flush());
    }
  }

  /// A screen was shown. [template] is the route definition's path
  /// (`/budgets/:budgetId`); one that is not a template the server accepts
  /// (see [isRouteTemplate]) is skipped, and the same template twice in a
  /// row counts once.
  void screenView(String template) {
    if (!enabled || !isRouteTemplate(template) || template == _lastRoute) {
      return;
    }
    _lastRoute = template;
    _add(
      AnalyticsEventInput(
        name: AnalyticsEventInputName.screenView,
        route: template,
      ),
    );
  }

  /// A feature was used successfully.
  void featureUsed(AnalyticsEventInputFeature feature) {
    if (!enabled || feature == AnalyticsEventInputFeature.unrecognized) {
      return;
    }
    _add(
      AnalyticsEventInput(
        name: AnalyticsEventInputName.featureUsed,
        feature: feature,
      ),
    );
  }

  /// An onboarding page was completed or skipped.
  void onboardingStep(
    AnalyticsEventInputStep step,
    AnalyticsEventInputOutcome outcome,
  ) {
    if (!enabled ||
        step == AnalyticsEventInputStep.unrecognized ||
        outcome == AnalyticsEventInputOutcome.unrecognized) {
      return;
    }
    _add(
      AnalyticsEventInput(
        name: AnalyticsEventInputName.onboardingStep,
        step: step,
        outcome: outcome,
      ),
    );
  }

  /// A full-page error state was shown with [code] (never its message).
  void errorShown(AnalyticsEventInputCode code) {
    if (!enabled || code == AnalyticsEventInputCode.unrecognized) {
      return;
    }
    _add(
      AnalyticsEventInput(name: AnalyticsEventInputName.errorShown, code: code),
    );
  }

  void _add(AnalyticsEventInput event) {
    _queue.add(event);
    while (_queue.length > maxQueued) {
      _queue.removeAt(0);
    }
    if (_queue.length >= flushAt) {
      unawaited(flush());
    } else {
      _timer ??= Timer(flushDelay, () {
        _timer = null;
        unawaited(flush());
      });
    }
  }

  /// Sends the queued events now (when on, online and nothing is already
  /// being sent). Never throws.
  Future<void> flush() async {
    _timer?.cancel();
    _timer = null;
    final String? version = appVersion;
    if (!enabled || version == null || !_online || _sending) {
      return;
    }
    if (_queue.isEmpty) {
      return;
    }
    final int take = _queue.length < maxQueued ? _queue.length : maxQueued;
    final List<AnalyticsEventInput> events = List<AnalyticsEventInput>.of(
      _queue.take(take),
    );
    _queue.removeRange(0, take);
    final AnalyticsBatchInput batch = AnalyticsBatchInput(
      appVersion: version,
      events: events,
    );
    final int generation = _generation;
    _sending = true;
    try {
      for (int attempt = 0; attempt < 2; attempt++) {
        if (attempt > 0) {
          await Future<void>.delayed(retryDelay);
        }
        if (generation != _generation || !enabled) {
          return;
        }
        try {
          await _send(batch);
          return;
        } on Object catch (error) {
          if (!isRetryable(error)) {
            return;
          }
        }
      }
    } on Object {
      // Never surfaces: analytics must not affect the app.
    } finally {
      _sending = false;
      if (enabled && _queue.isNotEmpty) {
        if (_queue.length >= flushAt) {
          unawaited(flush());
        } else {
          _timer ??= Timer(flushDelay, () {
            _timer = null;
            unawaited(flush());
          });
        }
      }
    }
  }

  /// Stops for good (drops the queue).
  void dispose() {
    setEnabled(false);
    _disposed = true;
  }

  /// Whether a failed send is worth one more try: the device could not
  /// reach the server, or the server failed (5xx). Every 4xx (including 429)
  /// drops the batch.
  static bool isRetryable(Object error) {
    if (error is! ApiException) {
      return false;
    }
    if (error.isConnectivityProblem) {
      return true;
    }
    final int? status = error.statusCode;
    return status != null && status >= 500;
  }
}

/// The server's form of the app version: MAJOR.MINOR.PATCH without the
/// build number (`1.0.0+1` → `1.0.0`); null when it has no such form.
String? analyticsAppVersion(String clientVersion) {
  final String version = clientVersion.split('+').first.trim();
  return RegExp(r'^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,4}$').hasMatch(version)
      ? version
      : null;
}

final RegExp _staticSegment = RegExp(r'^[a-z]+(-[a-z]+)*$');
final RegExp _paramSegment = RegExp(r'^:[a-zA-Z]{1,40}$');

/// Whether [route] is a route template the server accepts: `/`, or up to 8
/// segments that are each lowercase words joined by hyphens (at most 32
/// characters, no digits) or a `:param` placeholder, 120 characters at
/// most, without a trailing slash.
bool isRouteTemplate(String route) {
  if (route == '/') {
    return true;
  }
  if (route.length > AnalyticsEventInput.routeMaxLength ||
      !route.startsWith('/') ||
      route.endsWith('/')) {
    return false;
  }
  final List<String> segments = route.substring(1).split('/');
  if (segments.length > 8) {
    return false;
  }
  return segments.every(
    (String s) =>
        _paramSegment.hasMatch(s) ||
        (s.length <= 32 && _staticSegment.hasMatch(s)),
  );
}

/// The error code for a failure shown on screen: the server's code, or
/// `NETWORK_ERROR` when the device could not reach it, else
/// `UNKNOWN_ERROR`.
AnalyticsEventInputCode analyticsErrorCode(Object error) {
  if (error is ApiException) {
    if (error.isConnectivityProblem) {
      return AnalyticsEventInputCode.networkError;
    }
    final ErrorObjectCode? code = error.code;
    if (code != null) {
      final AnalyticsEventInputCode mapped = AnalyticsEventInputCode.fromJson(
        code.json,
      );
      if (mapped != AnalyticsEventInputCode.unrecognized) {
        return mapped;
      }
    }
  }
  return AnalyticsEventInputCode.unknownError;
}

/// Whether analytics may run, and whether the device is online. Off when
/// signed out or when the account's `analytics_opt_in` is off or unknown;
/// connectivity is only watched while it is on.
final Provider<({bool enabled, bool online})> productAnalyticsGateProvider =
    Provider<({bool enabled, bool online})>((Ref ref) {
      final bool signedIn = ref.watch(currentUserIdProvider) != null;
      final bool optedIn = ref.watch(
        preferencesSnapshotProvider.select(
          (PreferencesDto? p) => p?.analyticsOptIn ?? false,
        ),
      );
      if (!signedIn || !optedIn) {
        return (enabled: false, online: true);
      }
      // Unknown connectivity counts as online; requests then decide.
      final bool online = ref.watch(isOnlineProvider).value ?? true;
      return (enabled: true, online: online);
    });

/// Sends a batch with the app's API client (read when sending, because
/// that client's feature interceptor reports into the module). Overridden
/// in tests.
final Provider<AnalyticsSender> analyticsSenderProvider =
    Provider<AnalyticsSender>(
      (Ref ref) =>
          (AnalyticsBatchInput batch) => ref
              .read(apiClientProvider)
              .sendNoContent(
                ApiEndpoints.recordAnalyticsEvents,
                body: batch.toJson(),
              ),
    );

/// The app's [ProductAnalytics], following [productAnalyticsGateProvider].
final Provider<ProductAnalytics> productAnalyticsProvider =
    Provider<ProductAnalytics>((Ref ref) {
      final ProductAnalytics analytics = ProductAnalytics(
        clientVersion: ref.watch(appConfigProvider).clientVersion,
        send: ref.watch(analyticsSenderProvider),
      );
      ref
        ..onDispose(analytics.dispose)
        ..listen<({bool enabled, bool online})>(productAnalyticsGateProvider, (
          ({bool enabled, bool online})? previous,
          ({bool enabled, bool online}) next,
        ) {
          analytics
            ..setOnline(next.online)
            ..setEnabled(next.enabled);
        }, fireImmediately: true);
      return analytics;
    });

/// Applies a change of the analytics opt-in made on this device at once.
extension ProductAnalyticsOptIn on WidgetRef {
  /// Records that `analytics_opt_in` is now [on]. Turning it off stops the
  /// module immediately (the queue is dropped, nothing more is sent), before
  /// the server confirms; the preferences are re-read afterwards.
  void analyticsOptInChanged(bool on) {
    try {
      if (!on) {
        read(productAnalyticsProvider).setEnabled(false);
      }
      final PreferencesDto? current = read(preferencesSnapshotProvider);
      if (current != null && current.analyticsOptIn != on) {
        read(preferencesSnapshotProvider.notifier).update(
          PreferencesDto.fromJson(<String, Object?>{
            ...current.toJson(),
            'analytics_opt_in': on,
          }),
        );
      }
    } on Object {
      // Analytics never affects the screen that changed the setting.
    }
  }
}

import 'package:dio/dio.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/api/interceptors/auth_interceptor.dart';

/// Reports a `feature_used` analytics event for each successful request
/// that is one of the features in [features] (the one place features are
/// counted; the web client uses the same table).
///
/// Only the method and the endpoint *template* (`AuthExtras.endpoint`, for
/// example `/groups/{id}/expenses`) are read: never the concrete path,
/// query, headers or bodies. Failed requests count nothing, and `GET
/// /search` counts at most once per [searchInterval]. Reporting can never
/// fail a request.
class FeatureUsageInterceptor extends Interceptor {
  /// Creates the interceptor; [onFeatureUsed] receives each feature.
  FeatureUsageInterceptor({
    required this._onFeatureUsed,
    DateTime Function()? clock,
  }) : _clock = clock ?? DateTime.now;

  final void Function(AnalyticsEventInputFeature feature) _onFeatureUsed;
  final DateTime Function() _clock;
  DateTime? _lastSearch;

  /// Shortest time between two `search_used` events.
  static const Duration searchInterval = Duration(seconds: 60);

  /// `METHOD /contract/path/template` → feature key.
  static const Map<String, AnalyticsEventInputFeature>
  features = <String, AnalyticsEventInputFeature>{
    'POST /accounts': AnalyticsEventInputFeature.accountCreated,
    'POST /transactions': AnalyticsEventInputFeature.transactionCreated,
    'POST /transactions/transfers': AnalyticsEventInputFeature.transferCreated,
    'POST /budgets': AnalyticsEventInputFeature.budgetCreated,
    'POST /goals': AnalyticsEventInputFeature.goalCreated,
    'POST /bills': AnalyticsEventInputFeature.billCreated,
    'POST /recurring-rules': AnalyticsEventInputFeature.recurringCreated,
    'POST /subscriptions': AnalyticsEventInputFeature.subscriptionCreated,
    'POST /receipts': AnalyticsEventInputFeature.receiptUploaded,
    'POST /imports': AnalyticsEventInputFeature.importStarted,
    'POST /accounts/{id}/reconciliations':
        AnalyticsEventInputFeature.reconciliationStarted,
    'POST /reports': AnalyticsEventInputFeature.reportRequested,
    'POST /me/export': AnalyticsEventInputFeature.dataExportRequested,
    'GET /search': AnalyticsEventInputFeature.searchUsed,
    'POST /saved-filters': AnalyticsEventInputFeature.savedFilterCreated,
    'PATCH /dashboard/widgets': AnalyticsEventInputFeature.dashboardLayoutSaved,
    'POST /groups': AnalyticsEventInputFeature.groupCreated,
    'POST /groups/{id}/expenses':
        AnalyticsEventInputFeature.groupExpenseCreated,
    'POST /groups/{id}/settlements':
        AnalyticsEventInputFeature.settlementRecorded,
    'POST /friend-requests': AnalyticsEventInputFeature.friendRequestSent,
    'POST /communities/{id}/posts':
        AnalyticsEventInputFeature.communityPostCreated,
    'POST /challenges/{id}/join': AnalyticsEventInputFeature.challengeJoined,
    'POST /support/requests': AnalyticsEventInputFeature.supportRequestSent,
    'POST /insights/{id}/feedback':
        AnalyticsEventInputFeature.insightFeedbackSent,
  };

  /// The feature for a request to [template] with [method]; null for
  /// anything else (including `POST /analytics/events` itself).
  static AnalyticsEventInputFeature? featureFor(
    String method,
    String template,
  ) => features['${method.toUpperCase()} $template'];

  @override
  void onResponse(
    Response<Object?> response,
    ResponseInterceptorHandler handler,
  ) {
    try {
      final int status = response.statusCode ?? 0;
      final RequestOptions options = response.requestOptions;
      final Object? template = options.extra[AuthExtras.endpoint];
      if (status >= 200 && status < 300 && template is String) {
        final AnalyticsEventInputFeature? feature = featureFor(
          options.method,
          template,
        );
        if (feature != null && _due(feature)) {
          _onFeatureUsed(feature);
        }
      }
    } on Object {
      // Analytics never affects a request.
    }
    handler.next(response);
  }

  bool _due(AnalyticsEventInputFeature feature) {
    if (feature != AnalyticsEventInputFeature.searchUsed) {
      return true;
    }
    final DateTime now = _clock();
    final DateTime? last = _lastSearch;
    if (last != null && now.difference(last) < searchInterval) {
      return false;
    }
    _lastSearch = now;
    return true;
  }
}

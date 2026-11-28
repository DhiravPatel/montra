import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/subscriptions/presentation/subscription_detail_screen.dart';
import 'package:montra_mobile/features/subscriptions/presentation/subscription_detections_screen.dart';
import 'package:montra_mobile/features/subscriptions/presentation/subscription_form_screen.dart';
import 'package:montra_mobile/features/subscriptions/presentation/subscriptions_screen.dart';

/// Top-level routes (pushed over the tabs) for: Subscriptions and
/// subscription detections. Fixed paths come before `/subscriptions/:id`.
List<RouteBase> subscriptionRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.subscriptions,
    // `?renews_from=…&renews_to=…`: the Weekly Review's "renewing this
    // week" task.
    pageBuilder: (BuildContext context, GoRouterState state) {
      final RegExp day = RegExp(r'^\d{4}-\d{2}-\d{2}$');
      final String from = state.uri.queryParameters['renews_from'] ?? '';
      final String to = state.uri.queryParameters['renews_to'] ?? '';
      final bool ranged =
          day.hasMatch(from) && day.hasMatch(to) && from.compareTo(to) <= 0;
      return routePage(
        state,
        SubscriptionsScreen(renewing: ranged ? (from: from, to: to) : null),
      );
    },
  ),
  GoRoute(
    path: AppRoutes.newSubscription,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const SubscriptionFormScreen()),
  ),
  GoRoute(
    path: AppRoutes.subscriptionDetections,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const SubscriptionDetectionsScreen()),
  ),
  GoRoute(
    path: '/subscriptions/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      SubscriptionDetailScreen(subscriptionId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/subscriptions/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      SubscriptionFormScreen(subscriptionId: state.pathParameters['id']),
    ),
  ),
];

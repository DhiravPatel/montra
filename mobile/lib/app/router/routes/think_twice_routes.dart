import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/think_twice/presentation/buddy_screens.dart';
import 'package:montra_mobile/features/think_twice/presentation/decision_screen.dart';
import 'package:montra_mobile/features/think_twice/presentation/item_detail_screen.dart';
import 'package:montra_mobile/features/think_twice/presentation/item_form_screen.dart';
import 'package:montra_mobile/features/think_twice/presentation/settings_screen.dart';
import 'package:montra_mobile/features/think_twice/presentation/stats_screen.dart';
import 'package:montra_mobile/features/think_twice/presentation/think_twice_screen.dart';

/// Top-level routes (pushed over the tabs) for: Think Twice.
///
/// Item and buddy paths are the notification deep links
/// (`/think-twice/items/{id}`, `/think-twice/items/{id}/decide`,
/// `/think-twice/buddy/{requestId}`). `/think-twice/new?link=` is where a
/// link shared from another app opens (the link is never fetched).
List<RouteBase> thinkTwiceRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.thinkTwice,
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ThinkTwiceScreen(initialTab: state.uri.queryParameters['tab']),
    ),
  ),
  GoRoute(
    path: AppRoutes.thinkTwiceNew,
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ThinkTwiceItemFormScreen(initialLink: state.uri.queryParameters['link']),
    ),
  ),
  GoRoute(
    path: AppRoutes.thinkTwiceStats,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const ThinkTwiceStatsScreen()),
  ),
  GoRoute(
    path: AppRoutes.thinkTwiceSettings,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const ThinkTwiceSettingsScreen()),
  ),
  GoRoute(
    path: AppRoutes.thinkTwiceBuddyInbox,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const BuddyInboxScreen()),
  ),
  GoRoute(
    path: '/think-twice/buddy/:requestId',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      BuddyRequestScreen(requestId: state.pathParameters['requestId']!),
    ),
  ),
  GoRoute(
    path: '/think-twice/items/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ThinkTwiceItemScreen(itemId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/think-twice/items/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ThinkTwiceItemFormScreen(itemId: state.pathParameters['id']),
    ),
  ),
  GoRoute(
    path: '/think-twice/items/:id/decide',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ThinkTwiceDecisionScreen(itemId: state.pathParameters['id']!),
    ),
  ),
];

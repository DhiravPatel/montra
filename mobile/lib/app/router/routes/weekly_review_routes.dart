import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/weekly_review/presentation/review_history_screen.dart';
import 'package:montra_mobile/features/weekly_review/presentation/review_record_screen.dart';
import 'package:montra_mobile/features/weekly_review/presentation/weekly_review_screen.dart';

/// Top-level routes (pushed over the tabs) for: Weekly Review.
///
/// `/review` is the reminder's deep link, the Home card's target and the
/// "Review your money" shortcut's. The literal `/review/history` comes
/// before `/review/:id`.
List<RouteBase> weeklyReviewRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.weeklyReview,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const WeeklyReviewScreen()),
  ),
  GoRoute(
    path: AppRoutes.weeklyReviewHistory,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const ReviewHistoryScreen()),
  ),
  GoRoute(
    path: '/review/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ReviewRecordScreen(id: state.pathParameters['id'] ?? ''),
    ),
  ),
];

import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/year_in_review/domain/year_in_review_display.dart';
import 'package:montra_mobile/features/year_in_review/presentation/year_in_review_screen.dart';
import 'package:montra_mobile/features/year_in_review/presentation/year_review_recap_screen.dart';

/// Top-level routes (pushed over the tabs) for: Year in Review.
///
/// `/year-in-review/{period}` is the notification deep link (category
/// `year_in_review`: `year_review_ready` and `month_review_ready`). An
/// unreadable period key opens the overview.
List<RouteBase> yearInReviewRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.yearInReview,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const YearInReviewScreen()),
  ),
  GoRoute(
    path: '/year-in-review/:period',
    pageBuilder: (BuildContext context, GoRouterState state) {
      final String period = state.pathParameters['period'] ?? '';
      return routePage(
        state,
        isYearReviewPeriodKey(period)
            ? YearReviewRecapScreen(period: period)
            : const YearInReviewScreen(),
      );
    },
  ),
];

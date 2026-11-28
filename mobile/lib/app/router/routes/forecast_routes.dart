import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/forecast/presentation/forecast_screen.dart';
import 'package:montra_mobile/features/forecast/presentation/forecast_settings_screen.dart';
import 'package:montra_mobile/features/forecast/presentation/planned_item_form_screen.dart';
import 'package:montra_mobile/features/forecast/presentation/planned_items_screen.dart';

/// Top-level routes (pushed over the tabs) for: Cash-flow Forecast & Safe
/// to Spend.
///
/// `/forecast` is the low-balance alert's deep link, the calendar's
/// `low_balance` target and the Home card's; `/forecast/planned` is the
/// planned-item-overdue alert's.
List<RouteBase> forecastRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.forecast,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const ForecastScreen()),
  ),
  GoRoute(
    path: AppRoutes.forecastPlanned,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const PlannedItemsScreen()),
  ),
  GoRoute(
    path: AppRoutes.forecastPlannedNew,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const PlannedItemFormScreen()),
  ),
  GoRoute(
    path: '/forecast/planned/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      PlannedItemFormScreen(id: state.pathParameters['id'] ?? ''),
    ),
  ),
  GoRoute(
    path: AppRoutes.forecastSettings,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const ForecastSettingsScreen()),
  ),
];

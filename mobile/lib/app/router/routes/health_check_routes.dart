import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/health_check/presentation/health_check_screen.dart';
import 'package:montra_mobile/features/health_check/presentation/health_check_settings_screen.dart';
import 'package:montra_mobile/features/health_check/presentation/health_measure_screen.dart';

/// Top-level routes (pushed over the tabs) for: Money Health Check.
///
/// `/health` is the monthly notice's deep link, the Home card's target and
/// the "Review your money" shortcut's.
List<RouteBase> healthCheckRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.healthCheck,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const HealthCheckScreen()),
  ),
  GoRoute(
    path: AppRoutes.healthCheckSettings,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const HealthCheckSettingsScreen()),
  ),
  GoRoute(
    path: '/health/measures/:key',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      HealthMeasureScreen(measureKey: state.pathParameters['key'] ?? ''),
    ),
  ),
];

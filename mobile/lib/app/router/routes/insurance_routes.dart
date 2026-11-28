import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/insurance/presentation/insurance_screen.dart';
import 'package:montra_mobile/features/insurance/presentation/policy_detail_screen.dart';
import 'package:montra_mobile/features/insurance/presentation/policy_form_screen.dart';

/// Top-level routes (pushed over the tabs) for: the Insurance Tracker.
///
/// `/insurance/policies/{id}` is the notification deep link (category
/// `insurance`: premium due, in grace, policy ends) and the calendar's
/// `premium_due` and `policy_ends` target.
List<RouteBase> insuranceRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.insurance,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const InsuranceScreen()),
  ),
  GoRoute(
    path: AppRoutes.insuranceNew,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const PolicyFormScreen()),
  ),
  GoRoute(
    path: '/insurance/policies/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      PolicyDetailScreen(id: state.pathParameters['id'] ?? ''),
    ),
  ),
  GoRoute(
    path: '/insurance/policies/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      PolicyFormScreen(id: state.pathParameters['id'] ?? ''),
    ),
  ),
];

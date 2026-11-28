import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/investments/presentation/holding_detail_screen.dart';
import 'package:montra_mobile/features/investments/presentation/holding_form_screen.dart';
import 'package:montra_mobile/features/investments/presentation/net_worth_screen.dart';
import 'package:montra_mobile/features/investments/presentation/portfolio_screen.dart';

/// Top-level routes (pushed over the tabs) for: Investments & Net Worth.
///
/// `/investments/holdings/{id}` is the notification deep link (category
/// `investments`, maturity reminders) and the calendar's
/// `deposit_maturity` target; `/investments` is the monthly reminder's.
List<RouteBase> investmentsRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.investments,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const PortfolioScreen()),
  ),
  GoRoute(
    path: AppRoutes.investmentsNew,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const HoldingFormScreen()),
  ),
  GoRoute(
    path: '/investments/holdings/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      HoldingDetailScreen(id: state.pathParameters['id'] ?? ''),
    ),
  ),
  GoRoute(
    path: AppRoutes.netWorth,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const NetWorthScreen()),
  ),
];

import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/cash_count_detail_screen.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/cash_count_screen.dart';
import 'package:montra_mobile/features/cash_drawer/presentation/cash_drawer_screen.dart';

String? _nonEmpty(String? value) =>
    value == null || value.trim().isEmpty ? null : value.trim();

/// Top-level routes (pushed over the tabs) for the Cash Drawer of a cash
/// account: the drawer (also the count reminder's deep link), the count
/// screen, optionally for one envelope (`?envelope=`), and one past count.
List<RouteBase> cashDrawerRoutes() => <RouteBase>[
  GoRoute(
    path: '/accounts/:accountId/cash',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      CashDrawerScreen(accountId: state.pathParameters['accountId']!),
    ),
  ),
  GoRoute(
    path: '/accounts/:accountId/cash/count',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      CashCountScreen(
        accountId: state.pathParameters['accountId']!,
        envelopeId: _nonEmpty(state.uri.queryParameters['envelope']),
      ),
    ),
  ),
  GoRoute(
    path: '/accounts/:accountId/cash/counts/:countId',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      CashCountDetailScreen(
        accountId: state.pathParameters['accountId']!,
        countId: state.pathParameters['countId']!,
      ),
    ),
  ),
];

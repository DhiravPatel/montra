import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/claims/presentation/claim_detail_screen.dart';
import 'package:montra_mobile/features/claims/presentation/claim_edit_screens.dart';
import 'package:montra_mobile/features/claims/presentation/claim_form_screen.dart';
import 'package:montra_mobile/features/claims/presentation/claims_screen.dart';

/// Top-level routes for Reimbursement Claims. `/claims/{id}` is the
/// notification deep link (category `claims`). Static paths come first.
List<RouteBase> claimsRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.claims,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const ClaimsScreen()),
  ),
  GoRoute(
    path: AppRoutes.claimsNew,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const ClaimFormScreen()),
  ),
  GoRoute(
    path: '/claims/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ClaimDetailScreen(claimId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/claims/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, ClaimEditScreen(claimId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/claims/:id/add',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ClaimAddItemsScreen(claimId: state.pathParameters['id']!),
    ),
  ),
];

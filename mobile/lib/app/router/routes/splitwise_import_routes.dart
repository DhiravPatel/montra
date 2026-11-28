import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/splitwise_import/presentation/splitwise_import_batch_screen.dart';
import 'package:montra_mobile/features/splitwise_import/presentation/splitwise_import_new_screen.dart';
import 'package:montra_mobile/features/splitwise_import/presentation/splitwise_imports_screen.dart';

/// Top-level routes (pushed over the tabs) for: Import from Splitwise.
///
/// `/groups/{id}/splitwise-import/new` is declared before the `:batchId`
/// route so it is never read as an ID. Notifications about an import link
/// to `/groups/{id}/splitwise-import`.
List<RouteBase> splitwiseImportRoutes() => <RouteBase>[
  GoRoute(
    path: '/groups/:groupId/splitwise-import',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      SplitwiseImportsScreen(groupId: state.pathParameters['groupId']!),
    ),
  ),
  GoRoute(
    path: '/groups/:groupId/splitwise-import/new',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      SplitwiseImportNewScreen(groupId: state.pathParameters['groupId']!),
    ),
  ),
  GoRoute(
    path: '/groups/:groupId/splitwise-import/:batchId',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      SplitwiseImportBatchScreen(
        groupId: state.pathParameters['groupId']!,
        batchId: state.pathParameters['batchId']!,
      ),
    ),
  ),
];

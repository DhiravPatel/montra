import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/shopping/presentation/shopping_finish_screen.dart';
import 'package:montra_mobile/features/shopping/presentation/shopping_list_screen.dart';
import 'package:montra_mobile/features/shopping/presentation/shopping_lists_screen.dart';

/// Top-level routes (pushed over the tabs) for: Shopping Lists.
/// `/shopping/{id}` is also where "A shopping list was shared with you" and
/// "A shared shopping list changed" open (IDs only).
List<RouteBase> shoppingRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.shopping,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const ShoppingListsScreen()),
  ),
  GoRoute(
    path: '/shopping/:listId',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ShoppingListScreen(listId: state.pathParameters['listId']!),
    ),
  ),
  GoRoute(
    path: '/shopping/:listId/finish',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ShoppingFinishScreen(listId: state.pathParameters['listId']!),
    ),
  ),
];

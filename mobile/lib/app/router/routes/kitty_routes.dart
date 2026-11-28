import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/kitty/presentation/group_kitties_section.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_action_screens.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_close_screen.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_detail_screen.dart';
import 'package:montra_mobile/features/kitty/presentation/kitty_form_screen.dart';

/// Top-level routes (pushed over the tabs) for: Kitty — Group Pool.
///
/// `/groups/{id}/kitties/new` is declared before the `:kittyId` routes so
/// it is never read as an ID. Extra paths are built with `KittyPaths`.
List<RouteBase> kittyRoutes() => <RouteBase>[
  GoRoute(
    path: '/groups/:groupId/kitties',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      GroupKittiesScreen(groupId: state.pathParameters['groupId']!),
    ),
  ),
  GoRoute(
    path: '/groups/:groupId/kitties/new',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      KittyFormScreen(groupId: state.pathParameters['groupId']!),
    ),
  ),
  GoRoute(
    path: '/groups/:groupId/kitties/:kittyId',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      KittyDetailScreen(
        groupId: state.pathParameters['groupId']!,
        kittyId: state.pathParameters['kittyId']!,
      ),
    ),
  ),
  GoRoute(
    path: '/groups/:groupId/kitties/:kittyId/settings',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      KittyFormScreen(
        groupId: state.pathParameters['groupId']!,
        kittyId: state.pathParameters['kittyId'],
      ),
    ),
  ),
  GoRoute(
    path: '/groups/:groupId/kitties/:kittyId/contribute',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      KittyContributeScreen(
        groupId: state.pathParameters['groupId']!,
        kittyId: state.pathParameters['kittyId']!,
        record: state.uri.queryParameters['record'] == '1',
      ),
    ),
  ),
  GoRoute(
    path: '/groups/:groupId/kitties/:kittyId/count',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      KittyCountScreen(
        groupId: state.pathParameters['groupId']!,
        kittyId: state.pathParameters['kittyId']!,
      ),
    ),
  ),
  GoRoute(
    path: '/groups/:groupId/kitties/:kittyId/top-up',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      KittyTopUpScreen(
        groupId: state.pathParameters['groupId']!,
        kittyId: state.pathParameters['kittyId']!,
      ),
    ),
  ),
  GoRoute(
    path: '/groups/:groupId/kitties/:kittyId/close',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      KittyCloseScreen(
        groupId: state.pathParameters['groupId']!,
        kittyId: state.pathParameters['kittyId']!,
      ),
    ),
  ),
];

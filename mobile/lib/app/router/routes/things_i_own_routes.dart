import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/things_i_own/presentation/claim_pack_screen.dart';
import 'package:montra_mobile/features/things_i_own/presentation/inventory_screen.dart';
import 'package:montra_mobile/features/things_i_own/presentation/owned_item_detail_screen.dart';
import 'package:montra_mobile/features/things_i_own/presentation/owned_item_form_screen.dart';
import 'package:montra_mobile/features/things_i_own/presentation/ownership_settings_screen.dart';
import 'package:montra_mobile/features/things_i_own/presentation/things_i_own_screen.dart';

/// Top-level routes (pushed over the tabs) for: Things I Own.
///
/// `/things-i-own/items/{id}` is the notification deep link (category
/// `ownership`). `/things-i-own/new` takes `transaction_id`, `receipt_id`
/// or `wishlist_item_id` to pre-fill the item.
List<RouteBase> thingsIOwnRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.thingsIOwn,
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ThingsIOwnScreen(initialFilter: state.uri.queryParameters['filter']),
    ),
  ),
  GoRoute(
    path: AppRoutes.thingsIOwnNew,
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      OwnedItemFormScreen(
        transactionId: state.uri.queryParameters['transaction_id'],
        receiptId: state.uri.queryParameters['receipt_id'],
        wishlistItemId: state.uri.queryParameters['wishlist_item_id'],
      ),
    ),
  ),
  GoRoute(
    path: AppRoutes.thingsIOwnInventory,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const InventoryScreen()),
  ),
  GoRoute(
    path: AppRoutes.thingsIOwnSettings,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const OwnershipSettingsScreen()),
  ),
  GoRoute(
    path: '/things-i-own/items/:id',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, OwnedItemScreen(itemId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/things-i-own/items/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      OwnedItemFormScreen(itemId: state.pathParameters['id']),
    ),
  ),
  GoRoute(
    path: '/things-i-own/items/:id/claim-pack',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ClaimPackScreen(
        itemId: state.pathParameters['id']!,
        claimId: state.uri.queryParameters['claim_id'],
      ),
    ),
  ),
];

import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/iou_action_screens.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/iou_detail_screen.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/iou_form_screen.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/item_action_screens.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/item_detail_screen.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/item_form_screen.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/lend_borrow_screen.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/move_group_balance_screen.dart';
import 'package:montra_mobile/features/lend_borrow/presentation/person_screen.dart';

/// Top-level routes (pushed over the tabs) for: Lend & Borrow.
///
/// `/lend-borrow/ious/new` and `/lend-borrow/items/new` are declared
/// before the `:id` routes so they are never read as IDs. Extra paths are
/// built with `LendBorrowPaths`.
List<RouteBase> lendBorrowRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.lendBorrow,
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      LendBorrowScreen(initialTab: state.uri.queryParameters['tab']),
    ),
  ),
  GoRoute(
    path: AppRoutes.lendBorrowNewMoney,
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      IouFormScreen(
        direction: state.uri.queryParameters['direction'],
        userId: state.uri.queryParameters['user_id'],
        name: state.uri.queryParameters['name'],
      ),
    ),
  ),
  GoRoute(
    path: AppRoutes.lendBorrowNewThing,
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ItemFormScreen(direction: state.uri.queryParameters['direction']),
    ),
  ),
  GoRoute(
    path: '/lend-borrow/person',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      LendBorrowPersonScreen(
        userId: state.uri.queryParameters['user_id'],
        name: state.uri.queryParameters['name'],
      ),
    ),
  ),
  GoRoute(
    path: '/lend-borrow/group-conversions/new',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      MoveGroupBalanceScreen(
        groupId: state.uri.queryParameters['group_id'] ?? '',
        otherUserId: state.uri.queryParameters['other_user_id'] ?? '',
        amount: state.uri.queryParameters['amount'],
        currency: state.uri.queryParameters['currency'],
      ),
    ),
  ),
  GoRoute(
    path: '/lend-borrow/ious/:id',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, IouDetailScreen(iouId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/lend-borrow/ious/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, IouFormScreen(iouId: state.pathParameters['id'])),
  ),
  GoRoute(
    path: '/lend-borrow/ious/:id/repay',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      RepaymentFormScreen(iouId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/lend-borrow/ious/:id/propose',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ProposalFormScreen(iouId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/lend-borrow/ious/:id/forgive',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, ForgiveScreen(iouId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/lend-borrow/items/:id',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, ItemDetailScreen(itemId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/lend-borrow/items/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, ItemFormScreen(itemId: state.pathParameters['id'])),
  ),
  GoRoute(
    path: '/lend-borrow/items/:id/return',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, ReturnItemScreen(itemId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/lend-borrow/items/:id/propose',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ItemProposalFormScreen(itemId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/lend-borrow/items/:id/close',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, CloseItemScreen(itemId: state.pathParameters['id']!)),
  ),
];

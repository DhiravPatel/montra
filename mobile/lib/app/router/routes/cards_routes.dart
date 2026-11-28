import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/credit_cards/presentation/card_cycle_screen.dart';
import 'package:montra_mobile/features/credit_cards/presentation/card_detail_screen.dart';
import 'package:montra_mobile/features/credit_cards/presentation/card_fee_emi_screens.dart';
import 'package:montra_mobile/features/credit_cards/presentation/card_payment_screen.dart';
import 'package:montra_mobile/features/credit_cards/presentation/card_settings_screen.dart';
import 'package:montra_mobile/features/credit_cards/presentation/card_statement_screens.dart';
import 'package:montra_mobile/features/credit_cards/presentation/cards_screen.dart';

/// Top-level routes (pushed over the tabs) for: Credit Card Manager.
///
/// `/cards/{id}` is the notification deep link (category `cards`) and the
/// calendar's `card_due` / `card_statement` target.
List<RouteBase> cardsRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.creditCards,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const CardsScreen()),
  ),
  GoRoute(
    path: '/cards/:id',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, CardDetailScreen(cardId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/cards/:id/settings',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      CardSettingsScreen(cardId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/cards/:id/payment',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      CardPaymentScreen(cardId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/cards/:id/fees/new',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, CardFeeScreen(cardId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/cards/:id/emis/new',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, CardEmiScreen(cardId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/cards/:id/cycles/:date',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      CardCycleScreen(
        cardId: state.pathParameters['id']!,
        statementDate: state.pathParameters['date']!,
      ),
    ),
  ),
  GoRoute(
    path: '/cards/:id/statements/new',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      CardStatementScreen(
        cardId: state.pathParameters['id']!,
        statementDate: _nonEmpty(state.uri.queryParameters['date']),
        statementId: _nonEmpty(state.uri.queryParameters['statement_id']),
      ),
    ),
  ),
  GoRoute(
    path: '/cards/:id/statements/:statementId/history',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      CardStatementHistoryScreen(
        cardId: state.pathParameters['id']!,
        statementId: state.pathParameters['statementId']!,
      ),
    ),
  ),
];

String? _nonEmpty(String? value) =>
    value == null || value.isEmpty ? null : value;

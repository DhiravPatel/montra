import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/loans/presentation/lender_schedule_screen.dart';
import 'package:montra_mobile/features/loans/presentation/loan_detail_screen.dart';
import 'package:montra_mobile/features/loans/presentation/loan_event_screens.dart';
import 'package:montra_mobile/features/loans/presentation/loan_form_screen.dart';
import 'package:montra_mobile/features/loans/presentation/loan_history_screens.dart';
import 'package:montra_mobile/features/loans/presentation/loan_match_screen.dart';
import 'package:montra_mobile/features/loans/presentation/loan_planner_screen.dart';
import 'package:montra_mobile/features/loans/presentation/loan_schedule_screen.dart';
import 'package:montra_mobile/features/loans/presentation/loans_screen.dart';

/// Top-level routes (pushed over the tabs) for: Loans & EMI Planner.
///
/// `/loans/{id}` is the notification deep link (category `loans`) and the
/// calendar's `emi_due` target. Static paths come before `/loans/:id`.
List<RouteBase> loansRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.loans,
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      LoansScreen(initialFilter: state.uri.queryParameters['status']),
    ),
  ),
  GoRoute(
    path: AppRoutes.loansNew,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const LoanFormScreen()),
  ),
  GoRoute(
    path: AppRoutes.loansPlanner,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const LoanPlannerScreen()),
  ),
  GoRoute(
    path: '/loans/:id',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, LoanDetailScreen(loanId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/loans/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, LoanFormScreen(loanId: state.pathParameters['id'])),
  ),
  GoRoute(
    path: '/loans/:id/schedule',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      LoanScheduleScreen(loanId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/loans/:id/what-if',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, LoanWhatIfScreen(loanId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/loans/:id/events/new',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      LoanEventScreen(
        loanId: state.pathParameters['id']!,
        kind: switch (state.uri.queryParameters['kind']) {
          final String k
              when const <String>{
                'prepayment',
                'rate_change',
                'moratorium',
                'foreclosure',
              }.contains(k) =>
            k,
          _ => 'prepayment',
        },
      ),
    ),
  ),
  GoRoute(
    path: '/loans/:id/match',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, LoanMatchScreen(loanId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/loans/:id/timeline',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      LoanTimelineScreen(loanId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/loans/:id/years',
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, LoanYearsScreen(loanId: state.pathParameters['id']!)),
  ),
  GoRoute(
    path: '/loans/:id/lender-schedule',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      LenderScheduleScreen(loanId: state.pathParameters['id']!),
    ),
  ),
];

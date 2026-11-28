import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_entry_screen.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_forms.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_screen.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_section_screen.dart';
import 'package:montra_mobile/features/money_map/presentation/money_map_views.dart';

/// Top-level routes (pushed over the tabs) for: Money Map & Trusted
/// Contact.
///
/// Notification deep links (category `money_map`) are `/money-map` for the
/// owner and `/money-map/trusted` for contacts.
List<RouteBase> moneyMapRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.moneyMap,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const MoneyMapScreen()),
  ),
  GoRoute(
    path: AppRoutes.moneyMapLetter,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const MoneyMapLetterScreen()),
  ),
  GoRoute(
    path: AppRoutes.moneyMapReleaseSettings,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const MoneyMapReleaseSettingsScreen()),
  ),
  GoRoute(
    path: AppRoutes.moneyMapAccessLog,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const MoneyMapAccessLogScreen()),
  ),
  GoRoute(
    path: AppRoutes.moneyMapTrusted,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const MoneyMapTrustedScreen()),
  ),
  GoRoute(
    path: '/money-map/sections/:section',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      MoneyMapSectionScreen(section: state.pathParameters['section']!),
    ),
  ),
  GoRoute(
    path: '/money-map/sections/:section/entries/new',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      MoneyMapEntryScreen(section: state.pathParameters['section']!),
    ),
  ),
  GoRoute(
    path: '/money-map/sections/:section/entries/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      MoneyMapEntryScreen(
        section: state.pathParameters['section']!,
        entryId: state.pathParameters['id'],
      ),
    ),
  ),
  GoRoute(
    path: '/money-map/contacts/:id/preview',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      MoneyMapPreviewScreen(contactId: state.pathParameters['id']!),
    ),
  ),
  GoRoute(
    path: '/money-map/snapshots/:id',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      MoneyMapSnapshotScreen(snapshotId: state.pathParameters['id']!),
    ),
  ),
];

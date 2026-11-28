import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/quick_add/presentation/quick_add_manage_screen.dart';
import 'package:montra_mobile/features/quick_add/presentation/quick_add_template_form_screen.dart';

/// Top-level routes (pushed over the tabs) for: Quick Add (Wave 4 §3).
///
/// `/quick-add` manages the templates (reached from Profile's Organize
/// section and from the favourites row); `/quick-add/new` adds one from
/// scratch; `/quick-add/{id}/edit` edits one (and fixes one that needs
/// fixing).
List<RouteBase> quickAddRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.quickAdd,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const QuickAddManageScreen()),
  ),
  GoRoute(
    path: AppRoutes.quickAddNew,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const QuickAddTemplateFormScreen()),
  ),
  GoRoute(
    path: '/quick-add/:id/edit',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      QuickAddTemplateFormScreen(templateId: state.pathParameters['id']),
    ),
  ),
];

import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/app/router/route_page.dart';
import 'package:montra_mobile/features/automation/presentation/apply_to_past_screen.dart';
import 'package:montra_mobile/features/automation/presentation/automation_rules_screen.dart';
import 'package:montra_mobile/features/automation/presentation/automation_run_screen.dart';
import 'package:montra_mobile/features/automation/presentation/automation_suggestions_screen.dart';
import 'package:montra_mobile/features/automation/presentation/rule_editor_screen.dart';

/// Top-level routes (pushed over the tabs) for Automation Rules: the rules
/// list, the editor, apply-to-past, a run and the proposals inbox.
///
/// `/automation/suggestions` and `/automation/runs/{id}` are notification
/// deep links. Fixed paths come before `/automation/:ruleId`.
List<RouteBase> automationRoutes() => <RouteBase>[
  GoRoute(
    path: AppRoutes.automationRules,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const AutomationRulesScreen()),
  ),
  GoRoute(
    path: AppRoutes.newAutomationRule,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const RuleEditorScreen()),
  ),
  GoRoute(
    path: AppRoutes.automationSuggestions,
    pageBuilder: (BuildContext context, GoRouterState state) =>
        routePage(state, const AutomationSuggestionsScreen()),
  ),
  GoRoute(
    path: '/automation/runs/:runId',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      AutomationRunScreen(runId: state.pathParameters['runId']!),
    ),
  ),
  GoRoute(
    path: '/automation/:ruleId/apply',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      ApplyToPastScreen(ruleId: state.pathParameters['ruleId']!),
    ),
  ),
  GoRoute(
    path: '/automation/:ruleId',
    pageBuilder: (BuildContext context, GoRouterState state) => routePage(
      state,
      RuleEditorScreen(ruleId: state.pathParameters['ruleId']!),
    ),
  ),
];

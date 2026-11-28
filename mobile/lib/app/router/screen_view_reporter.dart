import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/core/analytics/product_analytics.dart';

/// The route definition behind the visible screen: the matched routes'
/// joined paths (`/budgets/:budgetId`), never the location with its IDs.
/// A pushed route counts as the visible one. Null when nothing matched.
String? visibleRouteTemplate(RouteMatchList configuration) {
  if (configuration.isEmpty || configuration.isError) {
    return null;
  }
  final RouteMatch last = configuration.last;
  if (last is ImperativeRouteMatch) {
    return visibleRouteTemplate(last.matches);
  }
  final String template = configuration.fullPath;
  return template.isEmpty ? null : template;
}

/// Wires product analytics into the app: reports a `screen_view` with the
/// route template whenever [router] shows another screen, and sends what
/// is queued when the app is paused, hidden or closed. Both are no-ops
/// unless the user opted in (see `ProductAnalytics`).
class ScreenViewReporter extends ConsumerStatefulWidget {
  /// Reports for [router] around [child].
  const ScreenViewReporter({
    required this.router,
    required this.child,
    super.key,
  });

  /// The app router.
  final GoRouter router;

  /// The app.
  final Widget child;

  @override
  ConsumerState<ScreenViewReporter> createState() => _ScreenViewReporterState();
}

class _ScreenViewReporterState extends ConsumerState<ScreenViewReporter> {
  late final AppLifecycleListener _lifecycle;

  @override
  void initState() {
    super.initState();
    _lifecycle = AppLifecycleListener(onStateChange: _lifecycleChanged);
    widget.router.routerDelegate.addListener(_report);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        _report();
      }
    });
  }

  @override
  void didUpdateWidget(ScreenViewReporter oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.router != widget.router) {
      oldWidget.router.routerDelegate.removeListener(_report);
      widget.router.routerDelegate.addListener(_report);
    }
  }

  @override
  void dispose() {
    widget.router.routerDelegate.removeListener(_report);
    _lifecycle.dispose();
    super.dispose();
  }

  void _lifecycleChanged(AppLifecycleState state) {
    try {
      ref.read(productAnalyticsProvider).lifecycleChanged(state);
    } on Object {
      // Analytics never affects the app.
    }
  }

  void _report() {
    try {
      final String? template = visibleRouteTemplate(
        widget.router.routerDelegate.currentConfiguration,
      );
      if (template != null) {
        ref.read(productAnalyticsProvider).screenView(template);
      }
    } on Object {
      // Analytics never affects navigation.
    }
  }

  @override
  Widget build(BuildContext context) {
    // Keeps the module listened, so it follows the opt-in and connectivity
    // while the app runs (unlistened providers are paused).
    try {
      ref.watch(productAnalyticsProvider);
    } on Object {
      // Analytics never affects the app.
    }
    return widget.child;
  }
}

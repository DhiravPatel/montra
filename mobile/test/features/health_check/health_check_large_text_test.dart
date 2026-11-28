import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/features/health_check/data/health_check_api.dart';
import 'package:montra_mobile/features/health_check/presentation/health_check_dashboard_card.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';
import 'health_check_fixtures.dart';

/// The health check, its settings and a measure's history at 200 % text in
/// English and Hindi on a phone: every screen (with a measure's working
/// open) lays out without overflow or exception; so does the Home card.
void main() {
  Future<void> scrollThrough(WidgetTester tester, String reason) async {
    for (int i = 0; i < 14; i++) {
      await tester.drag(find.byType(Scrollable).first, const Offset(0, -600));
      await tester.pumpAndSettle();
    }
    expect(tester.takeException(), isNull, reason: reason);
  }

  void bigText(WidgetTester tester) {
    tester.view.physicalSize = const Size(1080, 2340);
    tester.view.devicePixelRatio = 3;
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.reset);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
  }

  for (final Locale locale in <Locale>[
    const Locale('en'),
    const Locale('hi'),
  ]) {
    testWidgets('health check screens fit at 200% text ($locale)', (
      WidgetTester tester,
    ) async {
      final AppLocalizations l10n = await AppLocalizations.delegate.load(
        locale,
      );
      bigText(tester);
      final ({Widget app, GoRouter router}) r = routedApp(
        AppRoutes.healthCheck,
        overrides: <Override>[
          healthCheckApiProvider.overrideWithValue(FakeHealthCheckApi()),
        ],
        locale: locale,
      );
      await tester.pumpWidget(r.app);
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull, reason: 'health check');
      await tester.ensureVisible(find.text(l10n.hcHowWorkedOut).first);
      await tester.pumpAndSettle();
      await tester.tap(find.text(l10n.hcHowWorkedOut).first);
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull, reason: 'working open');
      await scrollThrough(tester, 'health check');
      for (final String location in <String>[
        AppRoutes.healthCheckSettings,
        AppRoutes.healthMeasure('cushion'),
      ]) {
        unawaited(r.router.push<Object?>(location));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull, reason: location);
        await scrollThrough(tester, location);
        r.router.pop();
        await tester.pumpAndSettle();
      }
      // Nothing recorded yet: every reason text fits too.
      final ({Widget app, GoRouter router}) empty = routedApp(
        AppRoutes.healthCheck,
        overrides: <Override>[
          healthCheckApiProvider.overrideWithValue(
            FakeHealthCheckApi(value: emptyCheck()),
          ),
        ],
        locale: locale,
      );
      await tester.pumpWidget(empty.app);
      await tester.pumpAndSettle();
      await scrollThrough(tester, 'empty health check');
    });

    testWidgets('the Home card fits at 200% text ($locale)', (
      WidgetTester tester,
    ) async {
      final AppLocalizations l10n = await AppLocalizations.delegate.load(
        locale,
      );
      bigText(tester);
      await tester.pumpWidget(
        testApp(
          Scaffold(
            body: SingleChildScrollView(
              child: HealthCheckDashboardCard(title: l10n.widgetHealthCheck),
            ),
          ),
          locale: locale,
          overrides: <Override>[
            ...signedInOverrides(),
            healthCheckApiProvider.overrideWithValue(FakeHealthCheckApi()),
          ],
        ),
      );
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(find.text(l10n.hcHeadline(3, 8)), findsOneWidget);
    });
  }
}

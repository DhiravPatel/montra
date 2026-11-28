import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/features/insurance/data/insurance_api.dart';
import 'package:montra_mobile/features/insurance/presentation/insurance_dashboard_card.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';
import 'insurance_fixtures.dart';
import 'insurance_harness.dart';

/// The Insurance home, the policy form and a policy at 200 % text in
/// English and Hindi on a phone: every screen (and the pay, renew and
/// claim sheets) lays out without overflow or exception.
void main() {
  Future<void> scrollThrough(WidgetTester tester, String reason) async {
    for (int i = 0; i < 10; i++) {
      await tester.drag(find.byType(Scrollable).first, const Offset(0, -600));
      await tester.pumpAndSettle();
    }
    expect(tester.takeException(), isNull, reason: reason);
  }

  Future<void> openSheet(
    WidgetTester tester,
    Finder button,
    String reason,
  ) async {
    await tester.ensureVisible(button);
    await tester.pumpAndSettle();
    await tester.tap(button);
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull, reason: reason);
    await tester.drag(
      find.descendant(
        of: find.byType(BottomSheet),
        matching: find.byType(SingleChildScrollView),
      ),
      const Offset(0, -800),
    );
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull, reason: '$reason (scrolled)');
    Navigator.of(tester.element(find.byType(BottomSheet))).pop();
    await tester.pumpAndSettle();
  }

  for (final Locale locale in <Locale>[
    const Locale('en'),
    const Locale('hi'),
  ]) {
    testWidgets('insurance screens fit at 200% text ($locale)', (
      WidgetTester tester,
    ) async {
      final AppLocalizations l10n = await AppLocalizations.delegate.load(
        locale,
      );
      tester.view.physicalSize = const Size(1080, 2340);
      tester.view.devicePixelRatio = 3;
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.view.reset);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      final FakeInsuranceApi api = FakeInsuranceApi(
        overview: overviewData(lifeTarget: '20000000.00'),
      );
      final ({Widget app, GoRouter router}) r = routedApp(
        AppRoutes.insurance,
        overrides: insuranceOverrides(api),
        locale: locale,
      );
      await tester.pumpWidget(r.app);
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull, reason: 'home');
      await scrollThrough(tester, 'home');

      for (final String location in <String>[
        AppRoutes.insuranceNew,
        AppRoutes.insurancePolicyEdit(policyId),
        AppRoutes.insurancePolicy(policyId),
      ]) {
        unawaited(r.router.push<Object?>(location));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull, reason: location);
        await scrollThrough(tester, location);
        if (location == AppRoutes.insurancePolicy(policyId)) {
          await openSheet(
            tester,
            find.widgetWithText(FilledButton, l10n.insPay),
            'pay sheet',
          );
          await openSheet(
            tester,
            find.widgetWithText(OutlinedButton, l10n.insRenew),
            'renew sheet',
          );
          await openSheet(
            tester,
            find.widgetWithText(TextButton, l10n.insAddClaim),
            'claim sheet',
          );
        }
        r.router.pop();
        await tester.pumpAndSettle();
      }
    });
  }

  for (final Locale locale in <Locale>[
    const Locale('en'),
    const Locale('hi'),
  ]) {
    testWidgets('the Home card fits at 200% text ($locale)', (
      WidgetTester tester,
    ) async {
      final AppLocalizations l10n = await AppLocalizations.delegate.load(
        locale,
      );
      tester.view.physicalSize = const Size(1080, 2340);
      tester.view.devicePixelRatio = 3;
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.view.reset);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await tester.pumpWidget(
        testApp(
          Scaffold(
            body: SingleChildScrollView(
              child: InsuranceDashboardCard(title: l10n.widgetInsurance),
            ),
          ),
          locale: locale,
          overrides: <Override>[
            ...signedInOverrides(),
            insuranceApiProvider.overrideWithValue(FakeInsuranceApi()),
          ],
        ),
      );
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(find.text(l10n.insOpen), findsOneWidget);
    });
  }
}

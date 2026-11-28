import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/accounts/application/accounts_providers.dart';
import 'package:montra_mobile/features/insurance/data/insurance_api.dart';
import 'package:montra_mobile/features/things_i_own/application/things_i_own_providers.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import 'insurance_fixtures.dart';

/// Shared set-up of the Insurance Tracker widget tests: the real route
/// table with the recording [FakeInsuranceApi], one INR account for the
/// "record the expense" way of paying, and no vehicles in Things I Own.

/// The overrides every Insurance screen needs.
List<Override> insuranceOverrides(FakeInsuranceApi api) => <Override>[
  insuranceApiProvider.overrideWithValue(api),
  accessoryChoicesProvider.overrideWith((Ref ref) async => <OwnedItem>[]),
  accountsProvider.overrideWith(
    (Ref ref, bool includeArchived) async => <AccountDto>[account()],
  ),
];

/// Opens [location] on a tall phone-width view and waits for it to settle
/// (unless [settle] is false: a loading state never settles).
Future<GoRouter> pumpInsurance(
  WidgetTester tester,
  String location,
  FakeInsuranceApi api, {
  Locale locale = const Locale('en'),
  bool settle = true,
}) async {
  tester.view.physicalSize = const Size(1200, 6000);
  tester.view.devicePixelRatio = 1.5;
  addTearDown(tester.view.reset);
  final ({Widget app, GoRouter router}) r = routedApp(
    location,
    overrides: insuranceOverrides(api),
    locale: locale,
  );
  await tester.pumpWidget(r.app);
  if (settle) {
    await tester.pumpAndSettle();
  } else {
    await tester.pump();
  }
  return r.router;
}

/// The text field with the form key `insurance.<member>`.
Finder formField(String member) =>
    find.byKey(ValueKey<String>('insurance.$member'));

/// The error text under the form's text field for [member].
String? fieldError(WidgetTester tester, String member) =>
    tester.widget<TextField>(formField(member)).decoration?.errorText;

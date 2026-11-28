import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/selector_field.dart';
import 'package:montra_mobile/features/insurance/presentation/policy_detail_screen.dart';

import 'insurance_fixtures.dart';
import 'insurance_harness.dart';

/// The error text under the date or picker field labelled [label].
String? selectorError(WidgetTester tester, String label) => tester
    .widget<SelectorField>(
      find.byWidgetPredicate(
        (Widget w) => w is SelectorField && w.label == label,
      ),
    )
    .errorText;

/// Adding and editing a policy (WAVE4 §2): required fields, the last-4
/// reference and why, health- and motor-only fields, server problems under
/// the right field in the user's language, the Idempotency-Key of a create
/// and the partial edit with the version.
void main() {
  late AppLocalizations en;
  late AppLocalizations hi;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
    hi = await AppLocalizations.delegate.load(const Locale('hi'));
  });

  Future<void> fillRequired(WidgetTester tester) async {
    await tester.enterText(formField('label'), 'Term cover');
    await tester.enterText(formField('premium'), '12000');
    await tester.pump();
  }

  Future<void> submit(WidgetTester tester, AppLocalizations l10n) async {
    await tester.tap(find.widgetWithText(FilledButton, l10n.insAddPolicy));
    await tester.pumpAndSettle();
  }

  Future<void> chooseKind(WidgetTester tester, String from, String to) async {
    await tester.tap(find.text(from));
    await tester.pumpAndSettle();
    await tester.tap(find.text(to).last);
    await tester.pumpAndSettle();
  }

  testWidgets('the label and the premium are required before sending', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi();
    await pumpInsurance(tester, AppRoutes.insuranceNew, api);
    expect(find.text(en.insNewTitle), findsOneWidget);
    await submit(tester, en);
    expect(fieldError(tester, 'label'), en.insLabelRequired);
    // The banner and the field both say it.
    expect(find.text(en.insLabelRequired), findsNWidgets(2));

    await tester.enterText(formField('label'), 'Term cover');
    await submit(tester, en);
    expect(fieldError(tester, 'label'), isNull);
    expect(fieldError(tester, 'premium'), en.insPremiumRequired);

    await tester.enterText(formField('premium'), '12000');
    await tester.enterText(formField('grace_days'), '400');
    await submit(tester, en);
    expect(fieldError(tester, 'grace_days'), en.insGraceInvalid);
    expect(api.writes, isEmpty);

    // Without a premium, the premium fields (grace days too) go away and
    // are neither checked nor sent.
    await tester.tap(find.widgetWithText(SwitchListTile, en.insPaysPremium));
    await tester.pumpAndSettle();
    expect(formField('premium'), findsNothing);
    await submit(tester, en);
    final InsurancePolicyInput input =
        api.writes.single as InsurancePolicyInput;
    expect(input.premium, isNull);
    expect(input.frequency, isNull);
    expect(input.graceDays, isNull);
    expect(formField('grace_days'), findsNothing);
  });

  testWidgets('the reference keeps only 4 letters or digits and says why', (
    WidgetTester tester,
  ) async {
    await pumpInsurance(tester, AppRoutes.insuranceNew, FakeInsuranceApi());
    expect(find.text(en.insRefLast4), findsOneWidget);
    expect(find.text(en.insRefLast4Help), findsOneWidget);
    await tester.enterText(formField('ref_last4'), 'AB-12345678');
    await tester.pump();
    final TextField ref = tester.widget<TextField>(formField('ref_last4'));
    expect(ref.maxLength, 4);
    expect(ref.controller!.text, 'AB12');
    expect(find.text('4/4'), findsOneWidget);
  });

  testWidgets('health and motor fields show only for those kinds', (
    WidgetTester tester,
  ) async {
    await pumpInsurance(tester, AppRoutes.insuranceNew, FakeInsuranceApi());
    expect(find.text(en.insTopUpNote), findsNothing);
    expect(find.text(en.insRoomRentNote), findsNothing);
    expect(find.text(en.insVehicle), findsNothing);

    await chooseKind(tester, en.insKindTermLife, en.insKindHealth);
    expect(find.text(en.insTopUpNote), findsOneWidget);
    expect(find.text(en.insRoomRentNote), findsOneWidget);
    expect(find.text(en.insVehicle), findsNothing);

    await chooseKind(tester, en.insKindHealth, en.insKindMotor);
    expect(find.text(en.insTopUpNote), findsNothing);
    expect(find.text(en.insRoomRentNote), findsNothing);
    expect(find.text(en.insVehicle), findsOneWidget);
    expect(find.text(en.insVehicleHelp), findsOneWidget);

    await chooseKind(tester, en.insKindMotor, en.insKindHome);
    expect(find.text(en.insVehicle), findsNothing);
    expect(find.text(en.insTopUpNote), findsNothing);
  });

  testWidgets('a health policy sends its notes; other kinds never do', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi();
    await pumpInsurance(tester, AppRoutes.insuranceNew, api);
    await chooseKind(tester, en.insKindTermLife, en.insKindHealth);
    await fillRequired(tester);
    await tester.enterText(formField('top_up_note'), 'Super top-up');
    await chooseKind(tester, en.insKindHealth, en.insKindTermLife);
    await submit(tester, en);
    final InsurancePolicyInput input =
        api.writes.single as InsurancePolicyInput;
    expect(input.kind, InsurancePolicyInputKind.termLife);
    expect(input.topUpNote, isNull);
  });

  group('server problems show localized under their field', () {
    testWidgets('masked_only under the reference (Hindi)', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi(
        failWith: apiError('masked_only', field: 'body.ref_last4'),
      );
      await pumpInsurance(
        tester,
        AppRoutes.insuranceNew,
        api,
        locale: const Locale('hi'),
      );
      await fillRequired(tester);
      await submit(tester, hi);
      expect(fieldError(tester, 'ref_last4'), hi.insErrMaskedOnly);
      expect(fieldError(tester, 'label'), isNull);
      expect(find.text('English text'), findsNothing);
    });

    testWidgets('masked_only under the label (English)', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi(
        failWith: apiError('masked_only', field: 'body.label'),
      );
      await pumpInsurance(tester, AppRoutes.insuranceNew, api);
      await fillRequired(tester);
      await submit(tester, en);
      expect(fieldError(tester, 'label'), en.insErrMaskedOnly);
      expect(fieldError(tester, 'ref_last4'), isNull);
    });

    testWidgets('invalid_phone under the agent phone', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi(
        failWith: apiError('invalid_phone', field: 'body.agent_phone'),
      );
      await pumpInsurance(tester, AppRoutes.insuranceNew, api);
      await fillRequired(tester);
      await tester.enterText(formField('agent_phone'), '12');
      await submit(tester, en);
      expect(fieldError(tester, 'agent_phone'), en.insErrInvalidPhone);
      expect(find.text(en.insErrInvalidPhone), findsNWidgets(2));
    });

    testWidgets('premium_after_end under the first premium date', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi(
        failWith: apiError('premium_after_end', field: 'body.first_due_on'),
      );
      await pumpInsurance(tester, AppRoutes.insuranceNew, api);
      await fillRequired(tester);
      await submit(tester, en);
      expect(selectorError(tester, en.insFirstDueOn), en.insErrPremiumAfterEnd);
      expect(selectorError(tester, en.insStartOn), isNull);
      expect(find.text(en.insErrPremiumAfterEnd), findsNWidgets(2));
    });

    testWidgets('next_due_required under the next premium date (edit)', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi(
        failWith: apiError('next_due_required', field: 'body.next_due_on'),
      );
      await pumpInsurance(tester, AppRoutes.insurancePolicyEdit(policyId), api);
      await tester.enterText(formField('label'), 'Floater');
      await tester.tap(find.widgetWithText(FilledButton, en.insSave));
      await tester.pumpAndSettle();
      expect(selectorError(tester, en.insNextDueOn), en.insErrNextDueRequired);
      expect(find.text(en.insErrNextDueRequired), findsNWidgets(2));
    });
  });

  testWidgets('a create sends one Idempotency-Key, reused on retry', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi(
      failWith: const ApiException(kind: ApiErrorKind.network),
    );
    final GoRouter router = await pumpInsurance(
      tester,
      AppRoutes.insuranceNew,
      api,
    );
    await fillRequired(tester);
    await tester.enterText(formField('ref_last4'), 'A1b2');
    await submit(tester, en);
    expect(find.text(en.errorOfflineBody), findsOneWidget);
    await submit(tester, en);
    expect(api.keys, hasLength(2));
    expect(api.keys[1], api.keys[0]);

    api.failWith = null;
    await submit(tester, en);
    expect(api.keys, hasLength(3));
    expect(api.keys[2], api.keys[0]);
    final InsurancePolicyInput input = api.writes.last as InsurancePolicyInput;
    expect(input.kind, InsurancePolicyInputKind.termLife);
    expect(input.label, 'Term cover');
    expect(input.currency, 'INR');
    expect(input.refLast4, 'A1b2');
    expect(input.startOn, LocalDates.format(DateTime.now()));
    expect(input.premium, '12000');
    expect(input.frequency, InsurancePolicyInputFrequency.yearly);
    expect(input.graceDays, 30);
    expect(input.endOn, isNull);
    // The new policy opens.
    expect(router.state.uri.path, AppRoutes.insurancePolicy(policyId));
    expect(find.byType(PolicyDetailScreen), findsOneWidget);
  });

  testWidgets('a changed form after a failure gets a new key', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi(
      failWith: const ApiException(kind: ApiErrorKind.network),
    );
    await pumpInsurance(tester, AppRoutes.insuranceNew, api);
    await fillRequired(tester);
    await submit(tester, en);
    await tester.enterText(formField('label'), 'Term cover 2');
    await submit(tester, en);
    expect(api.keys, hasLength(2));
    expect(api.keys[1], isNot(api.keys[0]));
  });

  testWidgets('an edit sends only what changed with the version', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi();
    final GoRouter router = await pumpInsurance(
      tester,
      AppRoutes.insurancePolicy(policyId),
      api,
    );
    unawaited(router.push<Object?>(AppRoutes.insurancePolicyEdit(policyId)));
    await tester.pumpAndSettle();
    expect(find.text(en.insEditTitle), findsOneWidget);
    // An edit keeps the kind and the currency.
    expect(find.text('${en.insKindHealth} · INR'), findsOneWidget);
    expect(
      tester.widget<TextField>(formField('label')).controller!.text,
      'Family floater',
    );
    await tester.enterText(formField('label'), 'Family floater 2026');
    await tester.enterText(formField('insurer_label'), '');
    await tester.tap(find.widgetWithText(FilledButton, en.insSave));
    await tester.pumpAndSettle();
    expect(api.writes.single, <String, Object?>{
      'update': <String, Object?>{
        'label': 'Family floater 2026',
        'insurer_label': '',
        'version': 3,
      },
    });
    // Back on the policy.
    expect(router.state.uri.path, AppRoutes.insurancePolicy(policyId));
  });

  testWidgets('an edit of a stale version reloads and says so', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi(failWith: versionConflict);
    await pumpInsurance(tester, AppRoutes.insurancePolicyEdit(policyId), api);
    final int before = api.gets;
    // Someone changed the policy elsewhere: the server has version 4.
    api.detail = InsurancePolicyDetail.fromJson(<String, Object?>{
      ...policyDetail().toJson(),
      'policy': policyJson(label: 'Family floater (latest)', version: 4),
    });
    await tester.enterText(formField('label'), 'Floater');
    await tester.tap(find.widgetWithText(FilledButton, en.insSave));
    await tester.pumpAndSettle();
    expect(find.text(en.versionConflictReloaded), findsOneWidget);
    expect(api.gets, greaterThan(before));
    // The form shows the latest version (the typed change is not kept).
    expect(
      tester.widget<TextField>(formField('label')).controller!.text,
      'Family floater (latest)',
    );
  });
}

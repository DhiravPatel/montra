import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/error_messages.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_entry_form_screen.dart';

import 'insurance_fixtures.dart';
import 'insurance_harness.dart';

/// One policy (WAVE4 §2): the schedule's state words, paying a premium
/// both ways, removing a payment, "Add to Tax Saver", reinstate, renew,
/// end, reopen, delete, the claims log, a stale version and not found.
void main() {
  late AppLocalizations en;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
  });

  final String detailRoute = AppRoutes.insurancePolicy(policyId);
  final String today = LocalDates.format(DateTime.now());
  String day(String v) => LocalDates.display(v, locale: 'en');

  Future<void> tapAndSettle(WidgetTester tester, Finder finder) async {
    await tester.ensureVisible(finder);
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  Finder dialogButton(String label) => find.descendant(
    of: find.byType(AlertDialog),
    matching: find.widgetWithText(FilledButton, label),
  );

  testWidgets('the schedule shows each due date with its state in words', (
    WidgetTester tester,
  ) async {
    await pumpInsurance(tester, detailRoute, FakeInsuranceApi());
    expect(find.text(en.insScheduleTitle), findsOneWidget);
    expect(find.text(day('2026-04-01')), findsOneWidget);
    expect(find.text(day('2026-12-01')), findsWidgets);
    expect(find.widgetWithText(StatusLabel, en.insDuePaid), findsOneWidget);
    expect(find.widgetWithText(StatusLabel, en.insDueUpcoming), findsOneWidget);
    expect(find.text(en.insPaidOn(day('2026-04-02'))), findsWidgets);
    // The status of the policy itself, in words.
    expect(
      find.widgetWithText(StatusLabel, en.insStatusActive),
      findsOneWidget,
    );
    // Only the unpaid premium can be paid.
    expect(find.widgetWithText(FilledButton, en.insPay), findsOneWidget);
    // The reference is only ever the last 4 characters.
    expect(find.text('•••• A1b2'), findsOneWidget);
    expect(find.text(policyDetail().disclaimer), findsOneWidget);
  });

  testWidgets('an unpaid past premium reads "Overdue (lapsed)"', (
    WidgetTester tester,
  ) async {
    await pumpInsurance(
      tester,
      detailRoute,
      FakeInsuranceApi(detail: policyDetail(paid: false)),
    );
    expect(find.widgetWithText(StatusLabel, en.insDueOverdue), findsOneWidget);
    expect(find.widgetWithText(StatusLabel, en.insDuePaid), findsNothing);
    expect(find.widgetWithText(FilledButton, en.insPay), findsNWidgets(2));
    expect(find.text(en.insPaymentsTitle), findsNothing);
  });

  group('paying a premium', () {
    testWidgets('links one of the candidate transactions', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi();
      await pumpInsurance(tester, detailRoute, api);
      await tapAndSettle(tester, find.widgetWithText(FilledButton, en.insPay));
      expect(find.text(en.insPayTitle(day('2026-12-01'))), findsOneWidget);
      expect(find.text(en.insCandidatesHelp), findsOneWidget);
      // Nothing chosen yet.
      await tapAndSettle(
        tester,
        find.widgetWithText(FilledButton, en.insPay).last,
      );
      expect(find.text(en.insPickTransaction), findsOneWidget);
      expect(api.writes, isEmpty);

      await tapAndSettle(
        tester,
        find.text('${day('2026-11-30')} · HDFC Savings'),
      );
      await tapAndSettle(
        tester,
        find.widgetWithText(FilledButton, en.insPay).last,
      );
      final InsurancePremiumPayInput input =
          api.writes.single as InsurancePremiumPayInput;
      expect(input.dueOn, '2026-12-01');
      expect(input.transactionId, txId);
      expect(input.expense, isNull);
      expect(api.keys, hasLength(1));
      expect(find.text(en.insPayTitle(day('2026-12-01'))), findsNothing);
    });

    testWidgets('records the expense in a chosen account', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi();
      await pumpInsurance(tester, detailRoute, api);
      await tapAndSettle(tester, find.widgetWithText(FilledButton, en.insPay));
      await tapAndSettle(tester, find.text(en.insPayRecord));
      expect(find.text(en.insRecordHelp), findsOneWidget);
      await tapAndSettle(
        tester,
        find.widgetWithText(FilledButton, en.insPay).last,
      );
      expect(find.text(en.insPickAccount), findsWidgets);
      expect(api.writes, isEmpty);

      await tapAndSettle(tester, find.text(en.insPickAccount).last);
      await tapAndSettle(tester, find.text('HDFC Savings').last);
      await tapAndSettle(
        tester,
        find.widgetWithText(FilledButton, en.insPay).last,
      );
      final InsurancePremiumPayInput input =
          api.writes.single as InsurancePremiumPayInput;
      expect(input.dueOn, '2026-12-01');
      expect(input.transactionId, isNull);
      expect(input.expense!.accountId, 'acc-1');
      expect(input.expense!.paidOn, today);
      expect(input.expense!.amount, '12000.00');
      expect(api.keys, hasLength(1));
    });

    testWidgets('a retry after a failure reuses the key', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi(
        failWith: apiError(
          'transaction_already_linked',
          field: 'body.transaction_id',
        ),
      );
      await pumpInsurance(tester, detailRoute, api);
      await tapAndSettle(tester, find.widgetWithText(FilledButton, en.insPay));
      await tapAndSettle(
        tester,
        find.text('${day('2026-11-30')} · HDFC Savings'),
      );
      final Finder pay = find.widgetWithText(FilledButton, en.insPay).last;
      await tapAndSettle(tester, pay);
      expect(find.text(en.insErrTransactionLinked), findsOneWidget);
      await tapAndSettle(tester, pay);
      expect(api.keys, hasLength(2));
      expect(api.keys[1], api.keys[0]);
    });
  });

  testWidgets('removing a payment asks first and keeps the transaction', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi();
    await pumpInsurance(tester, detailRoute, api);
    await tapAndSettle(tester, find.text(en.insRemovePayment));
    expect(find.text(en.insRemovePaymentTitle), findsOneWidget);
    expect(find.text(en.insRemovePaymentBody), findsOneWidget);
    // Cancelling changes nothing.
    await tapAndSettle(tester, find.text(en.actionCancel));
    expect(api.writes, isEmpty);

    await tapAndSettle(tester, find.text(en.insRemovePayment));
    await tapAndSettle(tester, dialogButton(en.insRemovePayment));
    expect(api.writes.single, <Object>['removePayment', paymentId]);
    expect(find.text(en.insPaymentRemoved), findsOneWidget);
  });

  testWidgets('"Add to Tax Saver" opens its add-entry form for the year', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi();
    final GoRouter router = await pumpInsurance(tester, detailRoute, api);
    final String label = en.insAddToTaxSaver(en.taxCatHealthSelfFamily);
    expect(find.text(label), findsOneWidget);
    await tester.ensureVisible(find.text(label));
    await tester.tap(find.text(label));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));
    final Uri uri = router.state.uri;
    expect(uri.path, '/tax-saver/years/2026/entries/new');
    expect(uri.queryParameters['category'], 'health_insurance_self_family');
    expect(uri.queryParameters['transaction_id'], txId);
    expect(
      uri.queryParameters['transaction_label'],
      contains('Family floater'),
    );
    expect(find.byType(TaxEntryFormScreen), findsOneWidget);
    // Nothing is added to Tax Saver from here.
    expect(api.writes, isEmpty);
  });

  testWidgets('a payment without a tax hint offers no Tax Saver button', (
    WidgetTester tester,
  ) async {
    final InsurancePolicyDetail d = policyDetail();
    final Map<String, Object?> json = d.toJson();
    final Map<String, Object?> pay = paymentJson(taxHint: false);
    json['payments'] = <Object?>[pay];
    final List<Object?> schedule = List<Object?>.of(
      json['schedule']! as List<Object?>,
    );
    schedule[0] = <String, Object?>{
      ...(schedule[0]! as Map<String, Object?>),
      'payment': pay,
    };
    json['schedule'] = schedule;
    await pumpInsurance(
      tester,
      detailRoute,
      FakeInsuranceApi(detail: InsurancePolicyDetail.fromJson(json)),
    );
    expect(find.textContaining('Add to Tax Saver'), findsNothing);
    expect(find.text(en.insRemovePayment), findsOneWidget);
  });

  group('reinstate', () {
    testWidgets('is not offered while active', (WidgetTester tester) async {
      await pumpInsurance(tester, detailRoute, FakeInsuranceApi());
      expect(find.text(en.insReinstate), findsNothing);
    });

    testWidgets('is not offered while in grace', (WidgetTester tester) async {
      await pumpInsurance(
        tester,
        detailRoute,
        FakeInsuranceApi(detail: policyDetail(status: 'in_grace')),
      );
      expect(
        find.widgetWithText(StatusLabel, en.insStatusInGrace),
        findsOneWidget,
      );
      expect(find.text(en.insGraceEnds(day('2026-12-31'))), findsOneWidget);
      expect(find.text(en.insReinstate), findsNothing);
    });

    testWidgets('a lapsed policy reinstates with the shown version', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi(
        detail: policyDetail(status: 'lapsed', reinstate: true),
      );
      await pumpInsurance(tester, detailRoute, api);
      expect(
        find.widgetWithText(StatusLabel, en.insStatusLapsed),
        findsOneWidget,
      );
      expect(find.text(en.insLapsedOn(day('2027-01-01'))), findsOneWidget);
      await tapAndSettle(
        tester,
        find.widgetWithText(FilledButton, en.insReinstate),
      );
      expect(find.text(en.insReinstateTitle), findsOneWidget);
      expect(find.text(en.insReinstateBody), findsOneWidget);
      await tapAndSettle(tester, dialogButton(en.insReinstate));
      expect(api.writes.single, <Object>['reinstate', 3]);
      expect(find.text(en.insReinstated), findsOneWidget);
    });
  });

  testWidgets('renew starts from the renewal defaults', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi();
    await pumpInsurance(tester, detailRoute, api);
    await tapAndSettle(
      tester,
      find.widgetWithText(OutlinedButton, en.insRenew),
    );
    expect(find.text(en.insRenewTitle), findsOneWidget);
    expect(find.text(en.insRenewHelp), findsOneWidget);
    expect(find.text(day('2027-04-01')), findsOneWidget);
    expect(find.text(day('2028-03-31')), findsOneWidget);
    expect(
      tester
          .widget<TextField>(
            find.widgetWithText(TextField, en.insPremiumAmount('INR')),
          )
          .controller!
          .text,
      '12000.00',
    );
    await tapAndSettle(tester, find.widgetWithText(FilledButton, en.insRenew));
    final InsurancePolicyRenewInput input =
        api.writes.single as InsurancePolicyRenewInput;
    expect(input.version, 3);
    expect(input.startOn, '2027-04-01');
    expect(input.endOn, '2028-03-31');
    expect(input.premium, '12000.00');
    expect(input.cover, '500000.00');
    expect(input.frequency, InsurancePolicyRenewInputFrequency.yearly);
    expect(input.graceDays, 30);
    expect(api.keys, hasLength(1));
    expect(find.text(en.insRenewTitle), findsNothing);
  });

  testWidgets('end records how and when, with the version', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi();
    await pumpInsurance(tester, detailRoute, api);
    await tapAndSettle(tester, find.widgetWithText(OutlinedButton, en.insEnd));
    expect(find.text(en.insEndTitle), findsOneWidget);
    expect(find.text(en.insEndHelp), findsOneWidget);
    await tapAndSettle(tester, find.text(en.insStatusMatured));
    await tapAndSettle(tester, find.text(en.insStatusSurrendered).last);
    await tapAndSettle(tester, find.widgetWithText(FilledButton, en.insEnd));
    final InsurancePolicyEndInput input =
        api.writes.single as InsurancePolicyEndInput;
    expect(input.status, InsurancePolicyEndInputStatus.surrendered);
    expect(input.date, today);
    expect(input.version, 3);
    expect(find.text(en.insEndTitle), findsNothing);
  });

  testWidgets('an ended policy can be reopened', (WidgetTester tester) async {
    final FakeInsuranceApi api = FakeInsuranceApi(
      detail: policyDetail(reopen: true),
    );
    await pumpInsurance(tester, detailRoute, api);
    expect(find.widgetWithText(OutlinedButton, en.insEnd), findsNothing);
    expect(find.widgetWithText(FilledButton, en.insPay), findsNothing);
    await tapAndSettle(
      tester,
      find.widgetWithText(OutlinedButton, en.insReopen),
    );
    expect(api.writes.single, <Object>['reopen', 3]);
    expect(find.text(en.insReopened), findsOneWidget);
  });

  testWidgets('delete says linked transactions stay untouched', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi(
      detail: policyDetail(claims: <Object?>[]),
    );
    final GoRouter router = await pumpInsurance(tester, detailRoute, api);
    await tapAndSettle(tester, find.text(en.insDelete));
    expect(find.text(en.insDeleteTitle), findsOneWidget);
    expect(find.text(en.insDeleteBody), findsOneWidget);
    expect(en.insDeleteBody, contains('Linked transactions'));
    expect(en.insDeleteBody, contains('stay untouched'));
    await tapAndSettle(tester, find.text(en.actionCancel));
    expect(api.writes, isEmpty);

    await tapAndSettle(tester, find.text(en.insDelete));
    await tapAndSettle(tester, dialogButton(en.insDelete));
    expect(api.writes.single, <Object>['delete', 3]);
    expect(router.state.uri.path, AppRoutes.insurance);
    expect(find.text(en.insDeleted), findsOneWidget);
  });

  group('claims', () {
    testWidgets('a claim is logged with its key', (WidgetTester tester) async {
      final FakeInsuranceApi api = FakeInsuranceApi();
      await pumpInsurance(tester, detailRoute, api);
      expect(find.text('Knee surgery'), findsOneWidget);
      await tapAndSettle(
        tester,
        find.widgetWithText(TextButton, en.insAddClaim),
      );
      await tapAndSettle(tester, find.widgetWithText(FilledButton, en.insSave));
      expect(find.text(en.insClaimRequired), findsOneWidget);
      expect(api.writes, isEmpty);

      await tester.enterText(
        find.widgetWithText(TextField, en.insClaimWhatFor),
        'Physiotherapy',
      );
      await tester.enterText(
        find.widgetWithText(TextField, en.insClaimedAmount('INR')),
        '5000',
      );
      await tapAndSettle(tester, find.widgetWithText(FilledButton, en.insSave));
      final InsuranceClaimInput input =
          api.writes.single as InsuranceClaimInput;
      expect(input.whatFor, 'Physiotherapy');
      expect(input.claimed, '5000');
      expect(input.status, InsuranceClaimInputStatus.filed);
      expect(input.claimDate, today);
      expect(input.settled, isNull);
      expect(api.keys, hasLength(1));
    });

    testWidgets('a settled claim asks for the amount settled', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi();
      await pumpInsurance(tester, detailRoute, api);
      await tapAndSettle(
        tester,
        find.widgetWithText(TextButton, en.insAddClaim),
      );
      expect(find.text(en.insSettledAmount('INR')), findsNothing);
      await tapAndSettle(tester, find.text(en.insClaimFiled).last);
      await tapAndSettle(tester, find.text(en.insClaimSettled).last);
      expect(find.text(en.insSettledAmount('INR')), findsOneWidget);
      expect(find.text(en.insClaimTransaction), findsOneWidget);
    });

    testWidgets('an edit sends only what changed with the version', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi();
      await pumpInsurance(tester, detailRoute, api);
      await tapAndSettle(tester, find.text('Knee surgery'));
      await tapAndSettle(tester, find.widgetWithText(TextButton, en.insEdit));
      expect(find.text(en.insEditClaim), findsOneWidget);
      await tester.enterText(
        find.widgetWithText(TextField, en.insClaimWhatFor),
        'Knee replacement',
      );
      await tapAndSettle(tester, find.widgetWithText(FilledButton, en.insSave));
      expect(api.writes.single, <String, Object?>{
        'updateClaim': <String, Object?>{
          'what_for': 'Knee replacement',
          'version': 1,
        },
      });
      expect(find.text(en.insEditClaim), findsNothing);
    });

    testWidgets('a delete asks first and sends the version', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi();
      await pumpInsurance(tester, detailRoute, api);
      await tapAndSettle(tester, find.text('Knee surgery'));
      await tapAndSettle(
        tester,
        find.descendant(
          of: find.byType(ExpansionTile),
          matching: find.widgetWithText(TextButton, en.insDelete),
        ),
      );
      expect(find.text(en.insClaimDeleteTitle), findsOneWidget);
      expect(find.text(en.insClaimDeleteBody), findsOneWidget);
      await tapAndSettle(tester, dialogButton(en.insDelete));
      expect(api.writes.single, <Object>['deleteClaim', 1]);
      expect(find.text(en.insClaimDeleted), findsOneWidget);
    });
  });

  testWidgets('a stale version (409) reloads the policy and says so', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi(failWith: versionConflict);
    await pumpInsurance(tester, detailRoute, api);
    int before = api.gets;
    await tapAndSettle(tester, find.widgetWithText(OutlinedButton, en.insEnd));
    await tapAndSettle(tester, find.widgetWithText(FilledButton, en.insEnd));
    expect(find.text(en.versionConflictReloaded), findsOneWidget);
    expect(api.gets, greaterThan(before));

    // The same from an action on the page itself (a snack bar).
    await tester.tapAt(const Offset(10, 10));
    await tester.pumpAndSettle();
    before = api.gets;
    await tapAndSettle(tester, find.text(en.insRemovePayment));
    await tapAndSettle(tester, dialogButton(en.insRemovePayment));
    expect(find.text(en.versionConflictReloaded), findsOneWidget);
    expect(api.gets, greaterThan(before));
  });

  testWidgets("someone else's policy (404) shows not found", (
    WidgetTester tester,
  ) async {
    const ApiException notFound = ApiException(
      kind: ApiErrorKind.server,
      code: ErrorObjectCode.notFound,
    );
    await pumpInsurance(
      tester,
      detailRoute,
      FakeInsuranceApi(readError: notFound),
    );
    expect(find.text(describeError(en, notFound)), findsOneWidget);
    expect(find.text(en.insPolicy), findsOneWidget);
    expect(find.text(en.insScheduleTitle), findsNothing);
    expect(find.text(en.actionRetry), findsOneWidget);
  });
}

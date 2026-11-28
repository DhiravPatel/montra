import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/app_routes.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/formatting/dates.dart';
import 'package:montra_mobile/core/widgets/money_text.dart';
import 'package:montra_mobile/core/widgets/status_label.dart';
import 'package:montra_mobile/features/insurance/presentation/insurance_screen.dart';

import 'insurance_fixtures.dart';
import 'insurance_harness.dart';

Money _money(String amount) => Money.fromJson(m(amount));

/// An overview that waits until [gate] completes (the loading state).
class _SlowApi extends FakeInsuranceApi {
  final Completer<InsuranceOverview> gate = Completer<InsuranceOverview>();

  @override
  Future<InsuranceOverview> overview() => gate.future;
}

InsurancePolicy _policy(String status, String label) =>
    InsurancePolicy.fromJson(policyJson(status: status, label: label));

/// Answers each status filter with its own policies and records the
/// filters asked.
class _ListApi extends FakeInsuranceApi {
  final List<String> statuses = <String>[];

  @override
  Future<List<InsurancePolicy>> list({String status = 'open'}) async {
    statuses.add(status);
    final List<InsurancePolicy> open = <InsurancePolicy>[
      _policy('active', 'Term cover'),
      _policy('in_grace', 'Family floater'),
      _policy('lapsed', 'Bike cover'),
    ];
    final List<InsurancePolicy> ended = <InsurancePolicy>[
      _policy('matured', 'Old endowment'),
    ];
    return switch (status) {
      'ended' => ended,
      'all' => <InsurancePolicy>[...open, ...ended],
      _ => open,
    };
  }
}

/// The Insurance home (WAVE4 §2): its states, the headline, cover on
/// record against the person's own target, premiums per year with their
/// formula, the policy list and its status words, targets and reminders.
void main() {
  late AppLocalizations en;

  setUpAll(() async {
    en = await AppLocalizations.delegate.load(const Locale('en'));
  });

  testWidgets('loading shows the spinner with its label, then the data', (
    WidgetTester tester,
  ) async {
    final _SlowApi api = _SlowApi();
    await pumpInsurance(tester, AppRoutes.insurance, api, settle: false);
    expect(find.byType(CircularProgressIndicator), findsOneWidget);
    expect(find.text(en.insLoading), findsOneWidget);
    api.gate.complete(overviewData());
    await tester.pumpAndSettle();
    expect(find.text(en.insLoading), findsNothing);
    expect(find.text(en.insPoliciesTitle), findsOneWidget);
  });

  testWidgets('an error offers a retry that loads again', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi(
      readError: const ApiException(kind: ApiErrorKind.network),
    );
    await pumpInsurance(tester, AppRoutes.insurance, api);
    expect(find.text(en.errorOfflineTitle), findsOneWidget);
    expect(find.text(en.insPoliciesTitle), findsNothing);
    final int before = api.overviews;
    api.readError = null;
    await tester.tap(find.text(en.actionRetry));
    await tester.pumpAndSettle();
    expect(api.overviews, greaterThan(before));
    expect(find.text(en.errorOfflineTitle), findsNothing);
    expect(find.text(en.insPoliciesTitle), findsOneWidget);
  });

  testWidgets('no policies: the empty state offers to add one', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi(
      overview: overviewData(empty: true),
    );
    final GoRouter router = await pumpInsurance(
      tester,
      AppRoutes.insurance,
      api,
    );
    expect(find.text(en.insEmptyTitle), findsOneWidget);
    expect(find.text(en.insEmptyBody), findsOneWidget);
    expect(find.text(en.insPoliciesTitle), findsNothing);
    await tester.tap(find.widgetWithText(FilledButton, en.insAddPolicy));
    await tester.pumpAndSettle();
    expect(router.state.uri.path, AppRoutes.insuranceNew);
  });

  testWidgets('the headline is the next premium coming up', (
    WidgetTester tester,
  ) async {
    await pumpInsurance(tester, AppRoutes.insurance, FakeInsuranceApi());
    // The hero and the list of premiums coming up share the title.
    expect(find.text(en.insUpcomingTitle), findsNWidgets(2));
    expect(find.text(formatMoneyText(_money('12000.00'), 'en')), findsWidgets);
    final String due = LocalDates.display('2026-12-01', locale: 'en');
    expect(
      find.text('Family floater · $due · ${en.insDueInDays(10)}'),
      findsOneWidget,
    );
    expect(find.text(en.insCountsLine(2, 1, 0)), findsOneWidget);
    final Finder tile = find.byType(UpcomingPremiumTile);
    expect(tile, findsOneWidget);
    expect(
      find.descendant(of: tile, matching: find.text(en.insDueUpcoming)),
      findsOneWidget,
    );
    expect(find.text(overviewData().disclaimer), findsOneWidget);
  });

  testWidgets('nothing due soon is said in words', (WidgetTester tester) async {
    final InsuranceOverview o = overviewData();
    final FakeInsuranceApi api = FakeInsuranceApi(
      overview: InsuranceOverview.fromJson(<String, Object?>{
        ...o.toJson(),
        'upcoming': <Object?>[],
      }),
    );
    await pumpInsurance(tester, AppRoutes.insurance, api);
    expect(find.text(en.insNothingDue), findsOneWidget);
    expect(find.byType(UpcomingPremiumTile), findsNothing);
  });

  group('cover on record against your own target', () {
    testWidgets('no target: no judgement, only an offer to set one', (
      WidgetTester tester,
    ) async {
      await pumpInsurance(tester, AppRoutes.insurance, FakeInsuranceApi());
      expect(find.text(en.insCoverTitle('INR')), findsOneWidget);
      expect(find.text(en.insLifeCover), findsOneWidget);
      expect(find.text(en.insHealthCover), findsOneWidget);
      expect(find.text(en.insNoTarget), findsNWidgets(2));
      expect(find.text(en.insTargetMet), findsNothing);
      expect(find.textContaining('Below your target'), findsNothing);
      expect(find.text(en.insSetTarget), findsNWidgets(2));
      expect(
        find.text('Life cover on record = Σ cover of term life …'),
        findsOneWidget,
      );
      expect(
        find.text('Health cover on record = Σ cover of health …'),
        findsOneWidget,
      );
      expect(find.text(en.insCurrenciesSeparate), findsOneWidget);
    });

    testWidgets('met and below (with the amount short) in words', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi(
        overview: overviewData(
          lifeTarget: '15000000.00',
          healthTarget: '300000.00',
        ),
      );
      await pumpInsurance(tester, AppRoutes.insurance, api);
      final String short = formatMoneyText(_money('5000000.00'), 'en');
      expect(find.text(en.insTargetBelow(short)), findsOneWidget);
      expect(
        find.widgetWithText(StatusLabel, en.insTargetBelow(short)),
        findsOneWidget,
      );
      expect(find.widgetWithText(StatusLabel, en.insTargetMet), findsOneWidget);
      expect(
        find.text(
          en.insYourTarget(formatMoneyText(_money('15000000.00'), 'en')),
        ),
        findsOneWidget,
      );
      expect(
        find.text(en.insYourTarget(formatMoneyText(_money('300000.00'), 'en'))),
        findsOneWidget,
      );
      expect(find.text(en.insNoTarget), findsNothing);
      expect(find.text(en.insChangeTarget), findsNWidgets(2));
    });

    testWidgets('setting a target sends your own figure', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi();
      await pumpInsurance(tester, AppRoutes.insurance, api);
      await tester.tap(find.text(en.insSetTarget).first);
      await tester.pumpAndSettle();
      expect(find.text(en.insTargetLifeTitle), findsOneWidget);
      expect(find.text(en.insTargetHelp), findsOneWidget);
      // Nothing to remove yet.
      expect(find.text(en.insRemoveTarget), findsNothing);
      final Finder amount = find.widgetWithText(
        TextField,
        en.insTargetAmount('INR'),
      );
      await tester.enterText(amount, 'lots');
      await tester.tap(find.widgetWithText(FilledButton, en.insSave));
      await tester.pumpAndSettle();
      expect(find.text(en.insAmountInvalid), findsOneWidget);
      expect(api.writes, isEmpty);
      await tester.enterText(amount, '20000000');
      await tester.tap(find.widgetWithText(FilledButton, en.insSave));
      await tester.pumpAndSettle();
      final InsuranceCoverTargetInput input =
          api.writes.single as InsuranceCoverTargetInput;
      expect(input.coverKind, InsuranceCoverTargetInputCoverKind.life);
      expect(input.currency, 'INR');
      expect(input.target, '20000000');
      expect(find.text(en.insTargetLifeTitle), findsNothing);
    });

    testWidgets('removing a target sends an empty target', (
      WidgetTester tester,
    ) async {
      final FakeInsuranceApi api = FakeInsuranceApi(
        overview: overviewData(healthTarget: '300000.00'),
      );
      await pumpInsurance(tester, AppRoutes.insurance, api);
      await tester.tap(find.text(en.insChangeTarget));
      await tester.pumpAndSettle();
      expect(find.text(en.insTargetHealthTitle), findsOneWidget);
      expect(
        tester
            .widget<TextField>(
              find.widgetWithText(TextField, en.insTargetAmount('INR')),
            )
            .controller!
            .text,
        '300000.00',
      );
      await tester.tap(find.text(en.insRemoveTarget));
      await tester.pumpAndSettle();
      final InsuranceCoverTargetInput input =
          api.writes.single as InsuranceCoverTargetInput;
      expect(input.coverKind, InsuranceCoverTargetInputCoverKind.health);
      expect(input.currency, 'INR');
      expect(input.target, '');
    });
  });

  testWidgets('premiums per year show the total, each part and the formula', (
    WidgetTester tester,
  ) async {
    await pumpInsurance(tester, AppRoutes.insurance, FakeInsuranceApi());
    expect(find.text(en.insPremiumsPerYearTitle('INR')), findsOneWidget);
    expect(find.text(en.insPremiumsPerYearTotal), findsOneWidget);
    expect(find.text('Floater monthly'), findsOneWidget);
    expect(
      find.text(
        en.insPremiumTimes(
          formatMoneyText(_money('1500.00'), 'en'),
          formatMoneyText(_money('18000.00'), 'en'),
          12,
        ),
      ),
      findsOneWidget,
    );
    expect(find.text(en.insSinglePremiumsLeftOut(1)), findsOneWidget);
    expect(
      find.text('Premiums per year = Σ (premium × premiums per year)'),
      findsOneWidget,
    );
  });

  testWidgets('the policy list filters open, ended and all', (
    WidgetTester tester,
  ) async {
    final _ListApi api = _ListApi();
    await pumpInsurance(tester, AppRoutes.insurance, api);
    expect(api.statuses.last, 'open');
    expect(find.text('Term cover'), findsOneWidget);
    expect(find.text('Old endowment'), findsNothing);

    await tester.tap(find.text(en.insFilterEnded));
    await tester.pumpAndSettle();
    expect(api.statuses.last, 'ended');
    expect(find.text('Old endowment'), findsOneWidget);
    expect(find.text('Term cover'), findsNothing);

    await tester.tap(find.text(en.insFilterAll));
    await tester.pumpAndSettle();
    expect(api.statuses.last, 'all');
    expect(find.text('Old endowment'), findsOneWidget);
    expect(find.text('Term cover'), findsOneWidget);
    expect(find.byType(PolicyTile), findsNWidgets(4));
  });

  testWidgets('policy statuses are words with an icon, not colour alone', (
    WidgetTester tester,
  ) async {
    final SemanticsHandle semantics = tester.ensureSemantics();
    final _ListApi api = _ListApi();
    await pumpInsurance(tester, AppRoutes.insurance, api);
    await tester.tap(find.text(en.insFilterAll));
    await tester.pumpAndSettle();
    for (final String word in <String>[
      en.insStatusActive,
      en.insStatusInGrace,
      en.insStatusLapsed,
      en.insStatusMatured,
    ]) {
      final Finder label = find.descendant(
        of: find.byType(PolicyTile),
        matching: find.widgetWithText(StatusLabel, word),
      );
      expect(label, findsOneWidget, reason: word);
      expect(
        find.descendant(of: label, matching: find.byType(Icon)),
        findsOneWidget,
        reason: word,
      );
      // The tile reads the status out with the policy (merged).
      expect(
        find.bySemanticsLabel(
          RegExp(RegExp.escape(en.insStatusSemantics(word))),
        ),
        findsOneWidget,
        reason: word,
      );
    }
    semantics.dispose();
  });

  testWidgets('an empty filter says so', (WidgetTester tester) async {
    await pumpInsurance(tester, AppRoutes.insurance, _EmptyListApi());
    expect(find.byType(PolicyTile), findsNothing);
    expect(find.text(en.insNoPolicies), findsOneWidget);
    await tester.tap(find.text(en.insFilterEnded));
    await tester.pumpAndSettle();
    expect(find.text(en.insNoEnded), findsOneWidget);
  });

  testWidgets('a reminder switch saves all three with the shown version', (
    WidgetTester tester,
  ) async {
    final FakeInsuranceApi api = FakeInsuranceApi();
    await pumpInsurance(tester, AppRoutes.insurance, api);
    expect(find.text(en.insRemindersTitle), findsOneWidget);
    await tester.tap(find.widgetWithText(SwitchListTile, en.insRemindDue));
    await tester.pumpAndSettle();
    final InsuranceSettingsInput first =
        api.writes.single as InsuranceSettingsInput;
    expect(first.remindPremiumDue, isFalse);
    expect(first.remindInGrace, isTrue);
    expect(first.remindPolicyEnds, isTrue);
    expect(first.version, 0);
    expect(
      tester
          .widget<SwitchListTile>(
            find.widgetWithText(SwitchListTile, en.insRemindDue),
          )
          .value,
      isFalse,
    );

    await tester.tap(find.widgetWithText(SwitchListTile, en.insRemindEnds));
    await tester.pumpAndSettle();
    final InsuranceSettingsInput second =
        api.writes.last as InsuranceSettingsInput;
    expect(second.remindPremiumDue, isFalse);
    expect(second.remindPolicyEnds, isFalse);
    expect(second.remindInGrace, isTrue);
    // The settings were read again after the first save.
    expect(second.version, 1);
  });
}

class _EmptyListApi extends FakeInsuranceApi {
  @override
  Future<List<InsurancePolicy>> list({String status = 'open'}) async =>
      <InsurancePolicy>[];
}

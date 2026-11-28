import 'package:flutter/material.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/features/tax_saver/data/tax_saver_api.dart';
import 'package:montra_mobile/features/tax_saver/presentation/tax_saver_dashboard_card.dart';

import '../../helpers/finance_fakes.dart';
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';
import 'tax_saver_fixtures.dart';

const String _disclaimer =
    'Limits for FY 2026-27 as recorded by Montra. These deductions apply '
    'only under the old tax regime. Check with a tax professional.';

/// Tax Saver screens: every screen shows the FY, the Act, the disclaimer
/// and the "Pending review" badge; the overview's bars, excess, tracked
/// categories, calculations, sources, lock and unlock (with confirmation);
/// the category list; the entry form and detail; rent receipts (no PAN
/// field); the proof pack; and the dashboard card, in English and Hindi at
/// 200 %.
void main() {
  late MockTaxSaverApi api;

  ApiException rule(String code, {String? field, int status = 422}) =>
      ApiException(
        kind: ApiErrorKind.server,
        code: field == null
            ? ErrorObjectCode.domainRuleViolation
            : ErrorObjectCode.validationError,
        statusCode: status,
        details: <Detail>[
          Detail(code: code, message: 'English text', field: field),
        ],
      );

  setUpAll(() {
    registerFinanceFallbacks();
    registerTaxSaverFallbacks();
  });

  setUp(() {
    api = MockTaxSaverApi();
    when(() => api.years()).thenAnswer((_) async => years());
    when(() => api.year(any())).thenAnswer(
      (Invocation i) async =>
          overview(startYear: i.positionalArguments.first as int),
    );
    when(() => api.settings()).thenAnswer((_) async => settings());
    when(
      () => api.entries(
        any(),
        category: any(named: 'category'),
        includeRemoved: any(named: 'includeRemoved'),
      ),
    ).thenAnswer((_) async => entryList());
    when(() => api.entry(any())).thenAnswer((_) async => entryDetail());
    when(() => api.documents(any())).thenAnswer((_) async => documents());
    when(() => api.summary()).thenAnswer((_) async => taxSummary());
  });

  List<Override> overrides() => <Override>[
    taxSaverApiProvider.overrideWithValue(api),
  ];

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
  }) async {
    tester.view.physicalSize = const Size(1200, 9000);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    final ({Widget app, GoRouter router}) r = routedApp(
      location,
      overrides: overrides(),
      locale: locale,
    );
    await tester.pumpWidget(r.app);
    await tester.pumpAndSettle();
    return r.router;
  }

  Future<void> tapText(WidgetTester tester, String text) async {
    final Finder f = find.text(text).last;
    await tester.ensureVisible(f);
    await tester.pumpAndSettle();
    await tester.tap(f);
    await tester.pumpAndSettle();
  }

  void expectLimitsShown() {
    expect(find.text('FY 2026-27'), findsWidgets);
    expect(find.text('Limits table: Income-tax Act, 2025'), findsWidgets);
    expect(find.text('Pending review'), findsWidgets);
    expect(find.text(_disclaimer), findsWidgets);
  }

  group('overview', () {
    testWidgets('shows FY, Act, badge, disclaimer, bars and the excess', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/tax-saver');
      expectLimitsShown();
      expect(
        find.text(
          'A tracker, not tax advice: Montra does not compute tax or '
          'recommend a regime.',
        ),
        findsOneWidget,
      );
      // Section labels come from data, the former section as a hint.
      expect(find.text('formerly 80C'), findsOneWidget);
      expect(find.text('formerly 80CCD(1B)'), findsOneWidget);
      expect(find.text('₹80,000.00 of ₹1,50,000.00'), findsOneWidget);
      expect(find.text('Room left: ₹70,000.00'), findsOneWidget);
      // Counted is capped at the limit; the excess is shown separately.
      expect(find.text('₹50,000.00 of ₹50,000.00'), findsOneWidget);
      expect(
        find.text('₹15,000.00 above the limit, not counted'),
        findsOneWidget,
      );
      // Rent has no limit: tracked only.
      expect(find.text('₹2,40,000.00 tracked'), findsOneWidget);
      expect(find.text('Tracked, no limit'), findsOneWidget);
      // Investments are not connected yet.
      expect(
        find.text(
          'PPF, ELSS and NPS contributions are not pulled from Investments '
          'yet. Add them by hand as entries.',
        ),
        findsOneWidget,
      );
      expect(find.text('1 source to confirm before it counts'), findsOneWidget);
      // Calculations are shown on expand.
      final Finder show = find.text('Show how it is calculated').first;
      await tester.ensureVisible(show);
      await tester.pumpAndSettle();
      await tester.tap(show);
      await tester.pumpAndSettle();
      expect(
        find.text(
          'total = entered + pulled + included; counted = min(total, limit)',
        ),
        findsOneWidget,
      );
      expect(find.text('Your entries: 60000.00'), findsOneWidget);
      expect(find.text('None: exact to the paisa'), findsOneWidget);
    });

    testWidgets('the year picker opens another year', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/tax-saver');
      expect(find.text('FY 2026-27 (current)'), findsOneWidget);
      await tapText(tester, 'FY 2025-26');
      verify(() => api.year(2025)).called(greaterThanOrEqualTo(1));
      expect(find.text('Limits table: Income-tax Act, 1961'), findsOneWidget);
    });

    testWidgets('a pulled source is confirmed the first time', (
      WidgetTester tester,
    ) async {
      TaxYearOverview confirmed() => overview(
        sources: <Map<String, Object?>>[
          sourceJson(status: 'confirmed', version: 1),
        ],
      );
      when(() => api.decideSource(any(), any(), any(), any()))
          .thenAnswer((_) async {
            // The server answers, and reads back, the confirmed source.
            when(() => api.year(any())).thenAnswer((_) async => confirmed());
            return confirmed();
          });
      await pump(tester, '/tax-saver');
      expect(find.text('HDFC home loan'), findsOneWidget);
      expect(find.text('To confirm'), findsOneWidget);
      await tapText(tester, 'Confirm');
      final TaxSourceDecision sent =
          verify(() => api.decideSource(2026, 'loan', 'loan-1', captureAny()))
                  .captured
                  .single
              as TaxSourceDecision;
      expect(sent.decision, TaxSourceDecisionDecision.confirm);
      expect(sent.version, 0);
      expect(find.text('Confirmed'), findsOneWidget);
      expect(find.text('Source confirmed.'), findsOneWidget);
    });

    testWidgets('a mutual fund is offered as ELSS only with the caveat', (
      WidgetTester tester,
    ) async {
      when(() => api.year(any())).thenAnswer(
        (_) async => overview(
          investmentsConnected: true,
          sources: <Map<String, Object?>>[elssSourceJson()],
        ),
      );
      when(() => api.decideSource(any(), any(), any(), any()))
          .thenAnswer((_) async => overview(investmentsConnected: true));
      await pump(tester, '/tax-saver');
      expect(find.text('Axis Bluechip Fund'), findsOneWidget);
      expect(
        find.text(
          'Mutual fund: confirm only if this is an ELSS (tax-saving) fund; '
          'otherwise ignore it.',
        ),
        findsOneWidget,
      );
      // Never labelled ELSS on its own.
      expect(find.text('ELSS · INR'), findsNothing);
      expect(find.text('Mutual fund · INR'), findsOneWidget);
      // Investments are connected: no "add them by hand" note.
      expect(
        find.textContaining('not pulled from Investments yet'),
        findsNothing,
      );
      await tapText(tester, 'Ignore');
      final TaxSourceDecision sent =
          verify(
                () => api.decideSource(
                  2026,
                  'investment',
                  'holding-1',
                  captureAny(),
                ),
              ).captured.single
              as TaxSourceDecision;
      expect(sent.decision, TaxSourceDecisionDecision.ignore);
    });

    testWidgets('a source in another currency cannot count', (
      WidgetTester tester,
    ) async {
      when(() => api.year(any())).thenAnswer(
        (_) async => overview(
          sources: <Map<String, Object?>>[sourceJson(currency: 'USD')],
        ),
      );
      await pump(tester, '/tax-saver');
      expect(
        find.text(
          'In USD: the Tax Saver counts Indian rupees only, so this is not '
          'counted.',
        ),
        findsOneWidget,
      );
      expect(find.text('Confirm'), findsNothing);
    });

    testWidgets('locking asks first; cancelling sends nothing', (
      WidgetTester tester,
    ) async {
      when(() => api.lock(any(), version: any(named: 'version')))
          .thenAnswer((_) async {
            when(() => api.year(any()))
                .thenAnswer((_) async => overview(locked: true));
            return overview(locked: true);
          });
      await pump(tester, '/tax-saver');
      await tapText(tester, 'Lock year');
      expect(find.text('Lock FY 2026-27?'), findsOneWidget);
      await tapText(tester, 'Cancel');
      verifyNever(() => api.lock(any(), version: any(named: 'version')));
      await tapText(tester, 'Lock year');
      await tapText(tester, 'Lock year');
      verify(() => api.lock(2026, version: 3)).called(1);
      expect(find.text('Locked: snapshot'), findsOneWidget);
      expect(find.text('Unlock year'), findsOneWidget);
    });

    testWidgets('a locked year: snapshot badge, no new entries, unlock asks', (
      WidgetTester tester,
    ) async {
      when(() => api.year(any()))
          .thenAnswer((_) async => overview(locked: true));
      when(() => api.unlock(any(), version: any(named: 'version')))
          .thenAnswer((_) async => overview());
      await pump(tester, '/tax-saver');
      expect(find.text('Locked: snapshot'), findsOneWidget);
      final FilledButton add = tester.widget<FilledButton>(
        find.ancestor(
          of: find.text('Add entry'),
          matching: find.byWidgetPredicate((Widget w) => w is FilledButton),
        ),
      );
      expect(add.onPressed, isNull);
      expect(find.text('Confirm'), findsNothing);
      await tapText(tester, 'Unlock year');
      expect(find.text('Unlock FY 2026-27?'), findsOneWidget);
      await tapText(tester, 'Unlock year');
      verify(() => api.unlock(2026, version: 3)).called(1);
      expect(find.text('Year unlocked.'), findsOneWidget);
    });

    testWidgets('a stale version reloads and says so', (
      WidgetTester tester,
    ) async {
      when(() => api.lock(any(), version: any(named: 'version'))).thenThrow(
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.versionConflict,
          statusCode: 409,
        ),
      );
      await pump(tester, '/tax-saver');
      await tapText(tester, 'Lock year');
      await tapText(tester, 'Lock year');
      expect(
        find.text(
          'This was changed somewhere else, so we loaded the latest version. '
          'Review it and make your change again.',
        ),
        findsOneWidget,
      );
      verify(() => api.year(2026)).called(greaterThanOrEqualTo(2));
    });

    testWidgets('the settings save the reminder opt-out', (
      WidgetTester tester,
    ) async {
      when(() => api.updateSettings(any()))
          .thenAnswer((_) async => settings(reminders: false));
      await pump(tester, '/tax-saver');
      await tapText(tester, 'Remind me to gather proofs');
      final TaxSaverSettingsInput sent =
          verify(() => api.updateSettings(captureAny())).captured.single
              as TaxSaverSettingsInput;
      expect(sent.remindersEnabled, isFalse);
      expect(sent.widgetPinned, isFalse);
      expect(sent.version, 1);
    });

    testWidgets('no years: an empty state', (WidgetTester tester) async {
      when(() => api.years()).thenAnswer(
        (_) async => TaxYears.fromJson(<String, Object?>{
          'current_start_year': 2026,
          'years': <Object?>[],
        }),
      );
      await pump(tester, '/tax-saver');
      expect(find.text('No financial years yet'), findsOneWidget);
    });

    testWidgets('errors: retry, and permission denied', (
      WidgetTester tester,
    ) async {
      when(() => api.year(any())).thenThrow(
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.forbidden,
          statusCode: 403,
        ),
      );
      await pump(tester, '/tax-saver');
      expect(find.text('Try again'), findsWidgets);
      expect(find.text("You don't have access"), findsOneWidget);
      when(() => api.year(any()))
          .thenThrow(rule('tax_year_not_supported', status: 422));
      await tapText(tester, 'Try again');
      // A year without a limits table has its own state (a retry cannot
      // help; the year picker leads to another year).
      expect(find.text('No limits table for this year'), findsOneWidget);
      expect(find.text('Try again'), findsNothing);
    });

    testWidgets('Hindi at 200 % text', (WidgetTester tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await pump(tester, '/tax-saver', locale: const Locale('hi'));
      expect(find.text('वित्त वर्ष 2026-27'), findsWidgets);
      expect(find.text('समीक्षा बाकी'), findsWidgets);
      expect(find.textContaining('पुरानी कर व्यवस्था'), findsWidgets);
      expect(tester.takeException(), isNull);
    });
  });

  group('category', () {
    testWidgets('shows the limits, the bar and the entries', (
      WidgetTester tester,
    ) async {
      final GoRouter router = await pump(
        tester,
        '/tax-saver/years/2026/categories/investments_and_insurance',
      );
      expectLimitsShown();
      expect(find.text('Investments and insurance'), findsWidgets);
      expect(find.text('LIC premium'), findsOneWidget);
      await tapText(tester, 'LIC premium');
      expect(locationOf(router), '/tax-saver/entries/entry-1');
    });

    testWidgets('empty: says how to add one', (WidgetTester tester) async {
      when(
        () => api.entries(
          any(),
          category: any(named: 'category'),
          includeRemoved: any(named: 'includeRemoved'),
        ),
      ).thenAnswer((_) async => entryList(entries: <Map<String, Object?>>[]));
      await pump(tester, '/tax-saver/years/2026/categories/donations');
      expectLimitsShown();
      expect(find.text('No entries in this category'), findsOneWidget);
    });
  });

  group('entry form', () {
    Future<void> fill(WidgetTester tester) async {
      await tester.tap(find.text('Category').last);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Donations').last);
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Description'),
        'Temple trust',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Amount'),
        '5000',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Reference (last 4 only)'),
        '1234',
      );
      final Finder date = find.widgetWithText(InkWell, 'Date').last;
      await tester.ensureVisible(date);
      await tester.pumpAndSettle();
      await tester.tap(date);
      await tester.pumpAndSettle();
      await tester.tap(find.text('15').last);
      await tester.pumpAndSettle();
      await tester.tap(find.text('OK').last);
      await tester.pumpAndSettle();
      await tapText(tester, '100 %');
    }

    testWidgets('shows the limits and creates an entry by hand', (
      WidgetTester tester,
    ) async {
      when(() => api.createEntry(any(), any(), key: any(named: 'key')))
          .thenAnswer((_) async => entryDetail());
      final GoRouter router = await pump(
        tester,
        '/tax-saver/years/2026/entries/new',
      );
      expectLimitsShown();
      // Never a PAN or Aadhaar field.
      expect(find.widgetWithText(TextFormField, 'PAN'), findsNothing);
      await fill(tester);
      await tapText(tester, 'Save entry');
      final TaxEntryInput sent =
          verify(
                () =>
                    api.createEntry(2026, captureAny(), key: any(named: 'key')),
              ).captured.single
              as TaxEntryInput;
      expect(sent.category, TaxEntryInputCategory.donations);
      expect(sent.description, 'Temple trust');
      expect(sent.amount, '5000.00');
      expect(sent.donationEligibility, 100);
      expect(sent.referenceLast4, '1234');
      expect(sent.date, isNotNull);
      expect(sent.transactionId, isNull);
      expect(sent.checkupFor, isNull);
      expect(locationOf(router), '/tax-saver/entries/entry-1');
    });

    testWidgets('a reference longer than 4 is refused before sending', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/tax-saver/years/2026/entries/new');
      await fill(tester);
      // The field keeps 4 characters; a symbol is refused on the device.
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Reference (last 4 only)'),
        '12-4',
      );
      await tapText(tester, 'Save entry');
      expect(
        find.text(
          'Keep only the last 4 letters or digits of the reference, never '
          'the full number.',
        ),
        findsOneWidget,
      );
      verifyNever(() => api.createEntry(any(), any(), key: any(named: 'key')));
    });

    testWidgets('server field errors are friendly: contains_secret', (
      WidgetTester tester,
    ) async {
      when(() => api.createEntry(any(), any(), key: any(named: 'key')))
          .thenThrow(rule('contains_secret', field: 'body.notes'));
      await pump(tester, '/tax-saver/years/2026/entries/new');
      await fill(tester);
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Notes'),
        'PAN ABCDE1234F',
      );
      await tapText(tester, 'Save entry');
      expect(
        find.text(
          'Remove the PAN, Aadhaar, card, account or policy number. Montra '
          'never stores them.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('a locked year shows the limits and no form', (
      WidgetTester tester,
    ) async {
      when(() => api.year(any()))
          .thenAnswer((_) async => overview(locked: true));
      await pump(tester, '/tax-saver/years/2026/entries/new');
      expectLimitsShown();
      expect(find.text('Locked: snapshot'), findsOneWidget);
      expect(find.text('Save entry'), findsNothing);
    });
  });

  group('entry detail', () {
    testWidgets('shows the limits; removing asks first', (
      WidgetTester tester,
    ) async {
      when(() => api.removeEntry(any(), version: any(named: 'version')))
          .thenAnswer((_) async {
            when(() => api.entry(any()))
                .thenAnswer((_) async => entryDetail(removed: true));
            return entryDetail(removed: true);
          });
      await pump(tester, '/tax-saver/entries/entry-1');
      expectLimitsShown();
      expect(find.text('LIC premium'), findsOneWidget);
      expect(find.text('Ending 4321'), findsOneWidget);
      await tapText(tester, 'Remove entry');
      expect(find.text('Remove this entry?'), findsOneWidget);
      await tapText(tester, 'Remove entry');
      verify(() => api.removeEntry('entry-1', version: 2)).called(1);
      expect(find.text('Removed'), findsOneWidget);
    });

    testWidgets('a locked year: no edit or remove, proofs still attach', (
      WidgetTester tester,
    ) async {
      when(() => api.entry(any())).thenAnswer(
        (_) async => entryDetail(
          yearLocked: true,
          proofs: <Map<String, Object?>>[proofJson()],
        ),
      );
      await pump(tester, '/tax-saver/entries/entry-1');
      expectLimitsShown();
      expect(find.text('Locked: snapshot'), findsOneWidget);
      expect(find.text('Edit'), findsNothing);
      expect(find.text('Remove entry'), findsNothing);
      expect(find.text('lic-receipt.pdf'), findsOneWidget);
      expect(find.text('Add proof'), findsOneWidget);
    });
  });

  group('rent receipts', () {
    testWidgets('shows the limits and the blank-PAN note; generates', (
      WidgetTester tester,
    ) async {
      when(() => api.rentReceipts(any(), any(), key: any(named: 'key')))
          .thenAnswer((_) async => document(kind: 'rent_receipts'));
      await pump(tester, '/tax-saver/years/2026/rent-receipts');
      expectLimitsShown();
      expect(
        find.text(
          'Each receipt prints a blank “Landlord PAN” line for you to fill '
          'in by hand. Montra never asks for or stores a PAN.',
        ),
        findsOneWidget,
      );
      expect(find.byType(TextFormField), findsNWidgets(4));
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Tenant name'),
        'Asha',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Landlord name'),
        'Ravi',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Property'),
        'Flat 4, Pune',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Monthly rent'),
        '20000',
      );
      await tapText(tester, 'Quarter');
      await tapText(tester, 'Generate receipts');
      final TaxRentReceiptsInput sent =
          verify(
                () => api.rentReceipts(
                  2026,
                  captureAny(),
                  key: any(named: 'key'),
                ),
              ).captured.single
              as TaxRentReceiptsInput;
      expect(sent.tenantName, 'Asha');
      expect(sent.monthlyRent, '20000.00');
      expect(sent.fromMonth, '2026-04');
      expect(sent.toMonth, '2027-03');
      expect(sent.frequency, TaxRentReceiptsInputFrequency.quarterly);
      expect(find.text('Rent receipts are ready.'), findsWidgets);
      expect(find.text('Share PDF'), findsOneWidget);
    });
  });

  group('documents', () {
    testWidgets('shows the limits, the documents and exports a pack', (
      WidgetTester tester,
    ) async {
      when(
        () => api.proofPack(
          any(),
          includeProofs: any(named: 'includeProofs'),
          key: any(named: 'key'),
        ),
      ).thenThrow(rule('tax_pack_no_proofs'));
      await pump(tester, '/tax-saver/years/2026/documents');
      expectLimitsShown();
      expect(find.text('Proof pack'), findsWidgets);
      expect(find.text('Share CSV'), findsOneWidget);
      await tapText(tester, 'Export proof pack');
      verify(
        () => api.proofPack(2026, includeProofs: true, key: any(named: 'key')),
      ).called(1);
      expect(
        find.text(
          'No entry has a proof yet. Attach proofs, or export without them.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('empty: says what appears here', (WidgetTester tester) async {
      when(() => api.documents(any()))
          .thenAnswer((_) async => documents(list: <Map<String, Object?>>[]));
      await pump(tester, '/tax-saver/years/2026/documents');
      expectLimitsShown();
      expect(find.text('No documents yet'), findsOneWidget);
    });
  });

  group('dashboard card', () {
    Future<void> pumpCard(WidgetTester tester) async {
      tester.view.physicalSize = const Size(1200, 4000);
      tester.view.devicePixelRatio = 1.5;
      addTearDown(tester.view.reset);
      await tester.pumpWidget(
        testApp(
          const Scaffold(
            body: SingleChildScrollView(
              child: TaxSaverDashboardCard(title: 'Tax Saver'),
            ),
          ),
          overrides: <Override>[...signedInOverrides(), ...overrides()],
        ),
      );
      await tester.pumpAndSettle();
    }

    testWidgets('in season: limits, disclaimer and categories', (
      WidgetTester tester,
    ) async {
      await pumpCard(tester);
      expect(find.text('Tax Saver'), findsOneWidget);
      expectLimitsShown();
      expect(find.text('Investments and insurance'), findsOneWidget);
      expect(find.text('₹80,000.00 of ₹1,50,000.00'), findsOneWidget);
      expect(find.text('1 source to confirm before it counts'), findsOneWidget);
    });

    testWidgets('out of season and not pinned: not drawn', (
      WidgetTester tester,
    ) async {
      when(() => api.summary())
          .thenAnswer((_) async => taxSummary(show: false));
      await pumpCard(tester);
      expect(find.text('Tax Saver'), findsNothing);
    });

    testWidgets('an error offers a retry', (WidgetTester tester) async {
      when(() => api.summary())
          .thenThrow(const ApiException(kind: ApiErrorKind.network));
      await pumpCard(tester);
      expect(find.text('Try again'), findsOneWidget);
    });
  });

  group('review: states and parity', () {
    const ApiException conflict = ApiException(
      kind: ApiErrorKind.server,
      code: ErrorObjectCode.versionConflict,
      statusCode: 409,
    );
    const String reloaded =
        'This was changed somewhere else, so we loaded the latest version. '
        'Review it and make your change again.';

    testWidgets('a year without a limits table: its own state, no retry', (
      WidgetTester tester,
    ) async {
      when(
        () => api.entries(
          any(),
          category: any(named: 'category'),
          includeRemoved: any(named: 'includeRemoved'),
        ),
      ).thenThrow(rule('tax_year_not_supported'));
      await pump(tester, '/tax-saver/years/2019/categories/donations');
      expect(find.text('No limits table for this year'), findsOneWidget);
      expect(find.text('Back to Tax Saver'), findsOneWidget);
      expect(find.text('Try again'), findsNothing);
    });

    testWidgets('an entry that is not found (or not yours): not found', (
      WidgetTester tester,
    ) async {
      when(() => api.entry(any())).thenThrow(
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.notFound,
          statusCode: 404,
        ),
      );
      final GoRouter router = await pump(tester, '/tax-saver/entries/nope');
      expect(find.text('Not found'), findsOneWidget);
      await tapText(tester, 'Back to Tax Saver');
      expect(locationOf(router), '/tax-saver');
    });

    testWidgets('an unknown category address: not found, nothing sent', (
      WidgetTester tester,
    ) async {
      await pump(tester, '/tax-saver/years/2026/categories/section_80c');
      expect(find.text('Not found'), findsOneWidget);
      verifyNever(
        () => api.entries(
          any(),
          category: any(named: 'category'),
          includeRemoved: any(named: 'includeRemoved'),
        ),
      );
    });

    testWidgets('editing with a stale version reloads and says so', (
      WidgetTester tester,
    ) async {
      when(() => api.updateEntry(any(), any())).thenAnswer((_) async {
        // Someone else saved version 3 meanwhile.
        when(() => api.entry(any())).thenAnswer(
          (_) async => TaxEntryDetail.fromJson(<String, Object?>{
            ...entryJson(version: 3),
            'limits': limitsJson(),
            'year_locked': false,
          }),
        );
        throw conflict;
      });
      await pump(tester, '/tax-saver/entries/entry-1/edit');
      expectLimitsShown();
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Description'),
        'Changed here',
      );
      await tapText(tester, 'Save entry');
      verify(() => api.updateEntry('entry-1', any())).called(1);
      verify(() => api.entry('entry-1')).called(greaterThanOrEqualTo(2));
      expect(find.text(reloaded), findsOneWidget);
      // The form shows the latest version again.
      expect(find.text('LIC premium'), findsOneWidget);
    });

    testWidgets('a year locked elsewhere: the new-entry form says so', (
      WidgetTester tester,
    ) async {
      when(() => api.createEntry(any(), any(), key: any(named: 'key')))
          .thenAnswer((_) async {
            when(() => api.year(any()))
                .thenAnswer((_) async => overview(locked: true));
            throw rule('tax_year_locked');
          });
      await pump(tester, '/tax-saver/years/2026/entries/new');
      await tester.tap(find.text('Category').last);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Rent paid').last);
      await tester.pumpAndSettle();
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Description'),
        'April rent',
      );
      await tester.enterText(
        find.widgetWithText(TextFormField, 'Amount'),
        '20000',
      );
      final Finder date = find.widgetWithText(InkWell, 'Date').last;
      await tester.ensureVisible(date);
      await tester.pumpAndSettle();
      await tester.tap(date);
      await tester.pumpAndSettle();
      await tester.tap(find.text('15').last);
      await tester.pumpAndSettle();
      await tester.tap(find.text('OK').last);
      await tester.pumpAndSettle();
      await tapText(tester, 'Save entry');
      expect(
        find.text(
          'This financial year is locked. Unlock it to change its entries.',
        ),
        findsOneWidget,
      );
      expect(find.text('Locked: snapshot'), findsOneWidget);
      expect(find.text('Save entry'), findsNothing);
    });

    testWidgets('a removed entry cannot be edited and says why', (
      WidgetTester tester,
    ) async {
      when(() => api.entry(any()))
          .thenAnswer((_) async => entryDetail(removed: true));
      await pump(tester, '/tax-saver/entries/entry-1/edit');
      expectLimitsShown();
      expect(
        find.text(
          'This entry was removed. It is kept as history and cannot change.',
        ),
        findsOneWidget,
      );
      expect(find.text('Save entry'), findsNothing);
    });

    testWidgets('an expired document (410) says to create it again', (
      WidgetTester tester,
    ) async {
      when(() => api.documentAccess(any(), any())).thenThrow(
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.gone,
          statusCode: 410,
          message: 'This document has expired. Generate it again.',
        ),
      );
      await pump(tester, '/tax-saver/years/2026/documents');
      await tapText(tester, 'Share PDF');
      expect(
        find.text('This document has expired. Create it again.'),
        findsOneWidget,
      );
      // The list is read again so it shows as expired.
      verify(() => api.documents(2026)).called(greaterThanOrEqualTo(2));
    });

    testWidgets('bars tell the excess to screen readers, not by color', (
      WidgetTester tester,
    ) async {
      final SemanticsHandle handle = tester.ensureSemantics();
      await pump(tester, '/tax-saver');
      expect(
        find.bySemanticsLabel(
          RegExp(
            r'Additional NPS contribution: ₹50,000.00 counted of a '
            r'₹50,000.00 limit, ₹0.00 room left\. ₹15,000.00 above the '
            r'limit, not counted',
          ),
        ),
        findsOneWidget,
      );
      handle.dispose();
    });

    testWidgets('no sources: says so; Investments connected: no note', (
      WidgetTester tester,
    ) async {
      when(() => api.year(any())).thenAnswer(
        (_) async => overview(
          investmentsConnected: true,
          sources: <Map<String, Object?>>[],
        ),
      );
      await pump(tester, '/tax-saver');
      expect(
        find.text(
          'Nothing to pull from Loans and Investments for this year yet.',
        ),
        findsOneWidget,
      );
      expect(
        find.textContaining('not pulled from Investments yet'),
        findsNothing,
      );
      expect(find.textContaining('to confirm before'), findsNothing);
    });

    testWidgets('a locked year shows its snapshot and asks for nothing', (
      WidgetTester tester,
    ) async {
      when(() => api.year(any()))
          .thenAnswer((_) async => overview(locked: true));
      await pump(tester, '/tax-saver');
      expect(
        find.text(
          'This year is locked: these amounts are the snapshot. Unlock the '
          'year to change decisions.',
        ),
        findsOneWidget,
      );
      expect(find.textContaining('to confirm before'), findsNothing);
      expect(find.text('Confirm'), findsNothing);
      expect(find.text('Ignore'), findsNothing);
    });

    testWidgets('Hindi: the Act and the disclaimer are localized', (
      WidgetTester tester,
    ) async {
      await pump(
        tester,
        '/tax-saver/years/2026/rent-receipts',
        locale: const Locale('hi'),
      );
      expect(find.text('सीमा तालिका: आयकर अधिनियम, 2025'), findsOneWidget);
      expect(
        find.text(
          'वित्त वर्ष 2026-27 की सीमाएँ, जैसी Montra ने दर्ज की हैं। ये '
          'कटौतियाँ केवल पुरानी कर व्यवस्था में लागू होती हैं। किसी कर '
          'विशेषज्ञ से पुष्टि करें।',
        ),
        findsOneWidget,
      );
      expect(find.text('समीक्षा बाकी'), findsOneWidget);
      expect(find.textContaining('PAN'), findsOneWidget);
    });

    for (final String location in <String>[
      '/tax-saver/years/2026/categories/investments_and_insurance',
      '/tax-saver/years/2026/entries/new',
      '/tax-saver/entries/entry-1',
      '/tax-saver/entries/entry-1/edit',
      '/tax-saver/years/2026/rent-receipts',
      '/tax-saver/years/2026/documents',
    ]) {
      testWidgets('Hindi at 200 % text: $location', (
        WidgetTester tester,
      ) async {
        tester.platformDispatcher.textScaleFactorTestValue = 2;
        addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
        await pump(tester, location, locale: const Locale('hi'));
        expect(find.text('वित्त वर्ष 2026-27'), findsWidgets);
        expect(find.text('समीक्षा बाकी'), findsWidgets);
        expect(find.textContaining('पुरानी कर व्यवस्था'), findsWidgets);
        expect(tester.takeException(), isNull);
      });
    }
  });

  group('dashboard card: review', () {
    Future<void> pumpCard(
      WidgetTester tester, {
      Locale locale = const Locale('en'),
    }) async {
      tester.view.physicalSize = const Size(1200, 6000);
      tester.view.devicePixelRatio = 1.5;
      addTearDown(tester.view.reset);
      await tester.pumpWidget(
        testApp(
          const Scaffold(
            body: SingleChildScrollView(
              child: TaxSaverDashboardCard(title: 'Tax Saver'),
            ),
          ),
          locale: locale,
          overrides: <Override>[...signedInOverrides(), ...overrides()],
        ),
      );
      await tester.pumpAndSettle();
    }

    testWidgets('no limits table this year: says so', (
      WidgetTester tester,
    ) async {
      when(() => api.summary())
          .thenAnswer((_) async => taxSummary(supported: false));
      await pumpCard(tester);
      expect(find.text('Tax Saver'), findsOneWidget);
      expect(
        find.text('Montra has no limits table for this financial year yet.'),
        findsOneWidget,
      );
    });

    testWidgets('Hindi at 200 % text: FY, badge and disclaimer', (
      WidgetTester tester,
    ) async {
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await pumpCard(tester, locale: const Locale('hi'));
      expect(find.text('वित्त वर्ष 2026-27'), findsOneWidget);
      expect(find.text('समीक्षा बाकी'), findsOneWidget);
      expect(find.textContaining('पुरानी कर व्यवस्था'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });
}

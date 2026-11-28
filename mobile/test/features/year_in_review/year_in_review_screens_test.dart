import 'package:dio/dio.dart' show RequestOptions;
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/core/api/api_client.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/auth/auth_controller.dart'
    show apiClientProvider;
import 'package:montra_mobile/core/files/file_export.dart';
import 'package:montra_mobile/features/year_in_review/data/year_in_review_api.dart';
import 'package:montra_mobile/features/year_in_review/presentation/year_in_review_screen.dart';
import 'package:montra_mobile/features/year_in_review/presentation/year_review_dashboard_card.dart';
import 'package:montra_mobile/features/year_in_review/presentation/year_review_recap_screen.dart';
import 'package:montra_mobile/features/year_in_review/presentation/year_review_share_card.dart';

import '../../helpers/fakes.dart';
import '../../helpers/files_fakes.dart';
import '../../helpers/finance_fakes.dart' show signedInOverrides;
import '../../helpers/router_app.dart';
import '../../helpers/test_app.dart';
import 'year_in_review_fixtures.dart';

/// Year in Review screens: the story (buttons, arrow keys, headers and the
/// "Screen N of M" live region), the summary (the only view with reduced
/// motion), hidden sections, "How we counted", the share card (no amounts
/// unless turned on for the card, 200 % text), the not-available and error
/// states, the overview with its settings, and the Home card.
void main() {
  late MockYearInReviewApi api;

  setUpAll(registerYearInReviewFallbacks);

  setUp(() {
    api = MockYearInReviewApi();
    when(() => api.overview()).thenAnswer((_) async => overview());
    when(() => api.recap(any())).thenAnswer((_) async => recap());
  });

  List<Override> overrides() => <Override>[
    yearInReviewApiProvider.overrideWithValue(api),
    ...signedInOverrides(),
  ];

  Future<void> pumpRecap(
    WidgetTester tester, {
    bool disableAnimations = false,
    double textScale = 1,
    Locale locale = const Locale('en'),
    List<Override>? withOverrides,
  }) async {
    tester.view.physicalSize = const Size(1200, 2400);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      testApp(
        Builder(
          builder: (BuildContext context) => MediaQuery(
            data: MediaQuery.of(context).copyWith(
              disableAnimations: disableAnimations,
              textScaler: TextScaler.linear(textScale),
            ),
            child: const YearReviewRecapScreen(period: '2025'),
          ),
        ),
        overrides: withOverrides ?? overrides(),
        locale: locale,
      ),
    );
    await tester.pumpAndSettle();
  }

  bool headingFocused(WidgetTester tester, String heading) =>
      Focus.of(tester.element(find.text(heading))).hasPrimaryFocus;

  /// [recap] with [changes] applied to its JSON.
  YearReviewRecap recapWith(Map<String, Object?> changes) =>
      YearReviewRecap.fromJson(<String, Object?>{
        ...recap().toJson(),
        ...changes,
      });

  Finder inCard(Finder matching) =>
      find.descendant(of: find.byType(YearReviewShareCard), matching: matching);

  group('story', () {
    testWidgets('Next, Previous and the arrow keys move between screens', (
      WidgetTester tester,
    ) async {
      final SemanticsHandle semantics = tester.ensureSemantics();
      await pumpRecap(tester);
      // Intro + 14 sections + outro.
      expect(find.text('2025 in review'), findsOneWidget);
      expect(find.text('Screen 1 of 16'), findsOneWidget);
      expect(
        tester.getSemantics(find.text('Screen 1 of 16')),
        isSemantics(isLiveRegion: true),
      );
      expect(
        tester.getSemantics(find.text('2025 in review')),
        isSemantics(isHeader: true),
      );

      await tester.tap(find.text('Next'));
      await tester.pumpAndSettle();
      expect(find.text('Screen 2 of 16'), findsOneWidget);
      expect(find.text('Money in and out'), findsOneWidget);
      // Focus moves to the new screen's heading.
      expect(headingFocused(tester, 'Money in and out'), isTrue);
      expect(
        tester.getSemantics(find.text('Money in and out')),
        isSemantics(isHeader: true),
      );

      await tester.tap(find.text('Previous'));
      await tester.pumpAndSettle();
      expect(find.text('Screen 1 of 16'), findsOneWidget);

      await tester.sendKeyEvent(LogicalKeyboardKey.arrowRight);
      await tester.pumpAndSettle();
      expect(find.text('Screen 2 of 16'), findsOneWidget);
      await tester.sendKeyEvent(LogicalKeyboardKey.arrowRight);
      await tester.pumpAndSettle();
      expect(find.text('Screen 3 of 16'), findsOneWidget);
      expect(find.text('Top categories'), findsOneWidget);
      expect(headingFocused(tester, 'Top categories'), isTrue);
      await tester.sendKeyEvent(LogicalKeyboardKey.arrowLeft);
      await tester.pumpAndSettle();
      expect(find.text('Screen 2 of 16'), findsOneWidget);
      expect(headingFocused(tester, 'Money in and out'), isTrue);

      // Swiping works too.
      await tester.fling(find.byType(PageView), const Offset(-600, 0), 2000);
      await tester.pumpAndSettle();
      expect(find.text('Screen 3 of 16'), findsOneWidget);
      semantics.dispose();
    });

    testWidgets('the summary is reachable from the story', (
      WidgetTester tester,
    ) async {
      await pumpRecap(tester);
      await tester.tap(find.text('Summary'));
      await tester.pumpAndSettle();
      expect(find.byType(PageView), findsNothing);
      expect(find.byType(YearReviewSummary), findsOneWidget);
      expect(find.text('Story'), findsOneWidget);
    });

    testWidgets('a running period says "so far"', (WidgetTester tester) async {
      when(() => api.recap(any()))
          .thenAnswer((_) async => recap(complete: false));
      await pumpRecap(tester);
      expect(find.text('2025 (so far) in review'), findsOneWidget);
      expect(
        find.text(
          'So far: this period has not ended yet, so the figures will '
          'still change.',
        ),
        findsOneWidget,
      );
    });
  });

  testWidgets('reduced motion shows only the summary', (
    WidgetTester tester,
  ) async {
    await pumpRecap(tester, disableAnimations: true);
    expect(find.byType(PageView), findsNothing);
    expect(find.byType(YearReviewStory), findsNothing);
    expect(find.byType(YearReviewSummary), findsOneWidget);
    expect(find.text('Next'), findsNothing);
    expect(find.text('Story'), findsNothing);
    expect(
      find.text('Showing the summary on one page because reduce motion is on.'),
      findsOneWidget,
    );
    expect(find.text('Money in and out'), findsOneWidget);
    expect(find.text('Saved 23% of income'), findsOneWidget);
  });

  testWidgets('sections the server does not list are never drawn', (
    WidgetTester tester,
  ) async {
    when(() => api.recap(any()))
        .thenAnswer((_) async => recap(sections: <String>['money', 'goals']));
    await pumpRecap(tester);
    expect(find.text('Screen 1 of 4'), findsOneWidget);
    await tester.tap(find.text('Summary'));
    await tester.pumpAndSettle();
    expect(find.text('Money in and out'), findsOneWidget);
    expect(find.text('Goals'), findsOneWidget);
    for (final String hidden in <String>[
      'Top categories',
      'Top merchants',
      'Biggest and quietest months',
      'No-spend days',
      'Subscriptions',
      'Think Twice',
      'Groups',
      'Cash Drawer',
      'Loan interest',
      'Card interest',
      'Net worth',
      'Reimbursements',
    ]) {
      expect(find.text(hidden), findsNothing, reason: hidden);
    }
    expect(find.textContaining('no-spend'), findsNothing);
    expect(find.textContaining('Groceries'), findsNothing);
  });

  testWidgets('a recap with no sections says so instead of zeros', (
    WidgetTester tester,
  ) async {
    when(() => api.recap(any()))
        .thenAnswer((_) async => recap(sections: <String>[]));
    await pumpRecap(tester);
    expect(find.text('Nothing to show for this period'), findsOneWidget);
    expect(find.byType(PageView), findsNothing);
  });

  testWidgets('data sent for an unlisted section is never drawn or shared', (
    WidgetTester tester,
  ) async {
    // Every field carries data, but only two sections are listed.
    when(() => api.recap(any())).thenAnswer(
      (_) async => recapWith(<String, Object?>{
        'sections': <String>['money', 'goals'],
      }),
    );
    await pumpRecap(tester, disableAnimations: true);
    expect(find.text('Money in and out'), findsOneWidget);
    expect(find.text('Goals'), findsOneWidget);
    for (final String hidden in <String>[
      'No-spend days',
      'Subscriptions',
      'Groups',
      'Net worth',
    ]) {
      expect(find.text(hidden), findsNothing, reason: hidden);
    }
    await tester.tap(find.byTooltip('Share a card'));
    await tester.pumpAndSettle();
    expect(inCard(find.text('Saved 23% of income')), findsOneWidget);
    expect(inCard(find.text('3 goals reached')), findsOneWidget);
    expect(inCard(find.textContaining('no-spend')), findsNothing);
    expect(inCard(find.textContaining('settle-up')), findsNothing);
    expect(inCard(find.textContaining('cancelled')), findsNothing);
  });

  testWidgets('a listed section without data gets no screen', (
    WidgetTester tester,
  ) async {
    final Map<String, Object?> json = recap().toJson()
      ..remove('net_worth')
      ..remove('reimbursements');
    when(() => api.recap(any())).thenAnswer(
      (_) async => YearReviewRecap.fromJson(<String, Object?>{
        ...json,
        'sections': <String>['money', 'net_worth', 'goals', 'reimbursements'],
      }),
    );
    await pumpRecap(tester);
    // Intro, Money, Goals, outro.
    expect(find.text('Screen 1 of 4'), findsOneWidget);
  });

  testWidgets('a currency without income or spending shows no zero', (
    WidgetTester tester,
  ) async {
    when(() => api.recap(any())).thenAnswer(
      (_) async => recapWith(<String, Object?>{
        'sections': <String>['money'],
        'money': <Object?>[
          <String, Object?>{
            'currency': 'INR',
            'money_in': moneyJson('0.00'),
            'money_out': moneyJson('500.00'),
            'net': moneyJson('-500.00'),
            'transaction_count': 3,
          },
        ],
      }),
    );
    await pumpRecap(tester, disableAnimations: true);
    expect(find.byTooltip('How we counted: Money in'), findsNothing);
    expect(find.textContaining('Money in:'), findsNothing);
    expect(find.byTooltip('How we counted: Money out'), findsOneWidget);
    expect(find.text('3 transactions'), findsOneWidget);
  });

  testWidgets('"How we counted" opens the localized rule of the figure', (
    WidgetTester tester,
  ) async {
    await pumpRecap(tester, disableAnimations: true);
    final Finder button = find.byTooltip('How we counted: Money in');
    expect(button, findsOneWidget);
    expect(find.byTooltip('How we counted: Savings rate'), findsOneWidget);
    expect(find.byTooltip('How we counted: Goals reached'), findsOneWidget);
    await tester.tap(button);
    await tester.pumpAndSettle();
    expect(find.textContaining('Income dated in the period'), findsOneWidget);
    expect(find.text('Same figure as: /analytics/cash-flow'), findsOneWidget);
  });

  group('share card', () {
    testWidgets('shows no amounts until turned on for the card', (
      WidgetTester tester,
    ) async {
      await pumpRecap(tester, disableAnimations: true);
      await tester.tap(find.byTooltip('Share a card'));
      await tester.pumpAndSettle();
      expect(find.byType(YearReviewShareCard), findsOneWidget);
      expect(
        find.ancestor(
          of: find.byType(YearReviewShareCard),
          matching: find.byType(RepaintBoundary),
        ),
        findsWidgets,
      );
      expect(inCard(find.text('Saved 23% of income')), findsOneWidget);
      expect(inCard(find.text('41 no-spend days')), findsOneWidget);
      expect(inCard(find.text('8 settle-ups')), findsOneWidget);
      expect(inCard(find.textContaining('₹')), findsNothing);
      expect(inCard(find.textContaining('INR')), findsNothing);
      expect(inCard(find.textContaining(RegExp(r'\d,\d'))), findsNothing);
      expect(inCard(find.textContaining('Groceries')), findsNothing);
      expect(inCard(find.textContaining('Corner Store')), findsNothing);

      final Finder toggle = find.widgetWithText(
        SwitchListTile,
        'Show amounts on this card',
      );
      expect(tester.widget<SwitchListTile>(toggle).value, isFalse);
      await tester.tap(toggle);
      await tester.pumpAndSettle();
      expect(inCard(find.textContaining('INR: in ')), findsOneWidget);
      expect(inCard(find.textContaining('₹')), findsOneWidget);
      // Names never appear, even with amounts.
      expect(inCard(find.textContaining('Groceries')), findsNothing);
    });

    testWidgets(
      'is drawn on the device and shared as a PNG without any request, '
      'and the amounts switch starts off every time',
      (WidgetTester tester) async {
        final FakeHttpAdapter adapter = FakeHttpAdapter(
          (RequestOptions o) async => o.uri.path.endsWith('/recaps/2025')
              ? jsonResponse(200, envelope(recap().toJson()))
              : jsonResponse(404, <String, Object?>{}),
        );
        final FakeFileExporter exporter = FakeFileExporter();
        await pumpRecap(
          tester,
          disableAnimations: true,
          withOverrides: <Override>[
            apiClientProvider.overrideWithValue(
              ApiClient(
                createApiDio(
                  testConfig,
                  adapter: adapter,
                  enableLogging: false,
                ),
              ),
            ),
            fileExporterProvider.overrideWithValue(exporter),
            ...signedInOverrides(),
          ],
        );
        expect(adapter.requests.map((RequestOptions o) => o.uri.path), <String>[
          '/api/v1/year-in-review/recaps/2025',
        ]);

        await tester.tap(find.byTooltip('Share a card'));
        await tester.pumpAndSettle();
        final Finder toggle = find.widgetWithText(
          SwitchListTile,
          'Show amounts on this card',
        );
        await tester.tap(toggle);
        await tester.pumpAndSettle();
        expect(inCard(find.textContaining('₹')), findsOneWidget);

        await tester.runAsync(() async {
          await tester.tap(find.text('Share image'));
          for (int i = 0; i < 20 && exporter.shared.isEmpty; i++) {
            await Future<void>.delayed(const Duration(milliseconds: 50));
          }
        });
        await tester.pumpAndSettle();
        final DownloadedFile file = exporter.shared.single;
        expect(file.name, 'montra-recap-2025.png');
        expect(file.mimeType, 'image/png');
        // A PNG made from the RepaintBoundary on this device.
        expect(file.bytes.take(4), <int>[0x89, 0x50, 0x4E, 0x47]);
        // Drawing and sharing sent nothing: the one request is the recap.
        expect(adapter.requests, hasLength(1));

        // Closing and reopening the sheet starts without amounts again.
        await tester.tapAt(const Offset(10, 10));
        await tester.pumpAndSettle();
        expect(find.byType(YearReviewShareCard), findsNothing);
        await tester.tap(find.byTooltip('Share a card'));
        await tester.pumpAndSettle();
        expect(tester.widget<SwitchListTile>(toggle).value, isFalse);
        expect(inCard(find.textContaining('₹')), findsNothing);
        expect(adapter.requests, hasLength(1));
      },
    );

    testWidgets('fits at 200 % text in Hindi', (WidgetTester tester) async {
      await pumpRecap(
        tester,
        disableAnimations: true,
        textScale: 2,
        locale: const Locale('hi'),
      );
      await tester.tap(find.byTooltip('कार्ड शेयर करें'));
      await tester.pumpAndSettle();
      expect(find.byType(YearReviewShareCard), findsOneWidget);
      expect(tester.takeException(), isNull);
      await tester.tap(find.text('इस कार्ड पर रक़में दिखाएँ'));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
    });
  });

  group('states', () {
    testWidgets('a period not open yet says when it opens', (
      WidgetTester tester,
    ) async {
      when(() => api.recap(any())).thenThrow(
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.domainRuleViolation,
          statusCode: 422,
          details: <Detail>[
            Detail(
              code: 'recap_not_available',
              message: 'This recap is not available yet.',
              params: <String, String>{'available_from': '2026-12-01'},
            ),
          ],
        ),
      );
      await pumpRecap(tester);
      expect(find.text('Not open yet'), findsOneWidget);
      expect(find.textContaining('This recap opens on '), findsOneWidget);
      expect(find.text('All recaps'), findsOneWidget);
      expect(find.byType(PageView), findsNothing);
    });

    testWidgets('an error offers a retry', (WidgetTester tester) async {
      when(() => api.recap(any())).thenThrow(
        const ApiException(kind: ApiErrorKind.server, statusCode: 500),
      );
      await pumpRecap(tester);
      expect(find.text('Try again'), findsOneWidget);
      when(() => api.recap(any())).thenAnswer((_) async => recap());
      await tester.tap(find.text('Try again'));
      await tester.pumpAndSettle();
      expect(find.text('2025 in review'), findsOneWidget);
    });
  });

  group('overview', () {
    Future<void> pumpOverview(WidgetTester tester) async {
      tester.view.physicalSize = const Size(1200, 6000);
      tester.view.devicePixelRatio = 1.5;
      addTearDown(tester.view.reset);
      final ({Widget app, GoRouter router}) r = routedApp(
        '/year-in-review',
        overrides: <Override>[yearInReviewApiProvider.overrideWithValue(api)],
      );
      await tester.pumpWidget(r.app);
      await tester.pumpAndSettle();
    }

    testWidgets('leads with the featured recap and lists every period', (
      WidgetTester tester,
    ) async {
      await pumpOverview(tester);
      expect(find.text('Ready for you'), findsOneWidget);
      expect(find.text('2025 in review'), findsOneWidget);
      expect(find.text('Calendar years'), findsOneWidget);
      expect(find.text('FY 2025-26 (so far)'), findsOneWidget);
      expect(find.text('October 2026'), findsOneWidget);
      expect(
        find.textContaining("This year's recap opens on "),
        findsOneWidget,
      );
      await tester.tap(find.text('Open recap'));
      await tester.pumpAndSettle();
      verify(() => api.recap('2025')).called(1);
      expect(find.byType(YearReviewRecapScreen), findsOneWidget);
    });

    testWidgets('without records it says so, never sample figures', (
      WidgetTester tester,
    ) async {
      when(() => api.overview())
          .thenAnswer((_) async => overview(hasData: false));
      await pumpOverview(tester);
      expect(find.text('Nothing to recap yet'), findsOneWidget);
      expect(find.text('Calendar years'), findsNothing);
      expect(find.text('Recap settings'), findsOneWidget);
    });

    testWidgets('settings send the displayed version', (
      WidgetTester tester,
    ) async {
      when(() => api.updateSettings(any())).thenAnswer(
        (_) async => const YearReviewSettings(
          yearlyNotification: true,
          monthlyNotification: true,
          dashboardPinned: false,
          version: 4,
        ),
      );
      await pumpOverview(tester);
      await tester.tap(find.text('Tell me when a monthly recap is ready'));
      await tester.pumpAndSettle();
      final YearReviewSettingsInput sent =
          verify(() => api.updateSettings(captureAny())).captured.single
              as YearReviewSettingsInput;
      expect(sent.version, 3);
      expect(sent.monthlyNotification, isTrue);
      expect(sent.yearlyNotification, isTrue);
      expect(sent.dashboardPinned, isFalse);
      expect(find.text('Saved.'), findsOneWidget);
    });

    testWidgets('a stale version reloads and says so', (
      WidgetTester tester,
    ) async {
      when(() => api.updateSettings(any())).thenThrow(
        const ApiException(
          kind: ApiErrorKind.server,
          code: ErrorObjectCode.versionConflict,
          statusCode: 409,
        ),
      );
      await pumpOverview(tester);
      clearInteractions(api);
      await tester.tap(find.text('Keep the recap card on Home all year'));
      await tester.pumpAndSettle();
      verify(() => api.overview()).called(1);
      expect(
        find.textContaining('This was changed somewhere else'),
        findsOneWidget,
      );
    });
  });

  group('deep link', () {
    testWidgets('/year-in-review/<period> opens that period', (
      WidgetTester tester,
    ) async {
      final ({Widget app, GoRouter router}) r = routedApp(
        '/year-in-review/2026-10',
        overrides: <Override>[yearInReviewApiProvider.overrideWithValue(api)],
      );
      await tester.pumpWidget(r.app);
      await tester.pumpAndSettle();
      expect(find.byType(YearReviewRecapScreen), findsOneWidget);
      verify(() => api.recap('2026-10')).called(1);
    });

    testWidgets('an unreadable period opens the overview', (
      WidgetTester tester,
    ) async {
      final ({Widget app, GoRouter router}) r = routedApp(
        '/year-in-review/last-year',
        overrides: <Override>[yearInReviewApiProvider.overrideWithValue(api)],
      );
      await tester.pumpWidget(r.app);
      await tester.pumpAndSettle();
      expect(find.byType(YearInReviewScreen), findsOneWidget);
      expect(find.byType(YearReviewRecapScreen), findsNothing);
      verifyNever(() => api.recap(any()));
    });
  });

  group('Home card', () {
    Future<void> pumpCard(WidgetTester tester) async {
      await tester.pumpWidget(
        testApp(
          const Scaffold(body: YearReviewDashboardCard()),
          overrides: overrides(),
        ),
      );
      await tester.pumpAndSettle();
    }

    testWidgets('shows when the overview says so', (WidgetTester tester) async {
      await pumpCard(tester);
      expect(find.text('Your year in review'), findsOneWidget);
      expect(
        find.text('Your 2025 recap is ready to look back on.'),
        findsOneWidget,
      );
      expect(find.bySemanticsLabel('Open the 2025 recap'), findsOneWidget);
    });

    testWidgets('takes no space otherwise', (WidgetTester tester) async {
      when(() => api.overview())
          .thenAnswer((_) async => overview(dashboardCard: false));
      await pumpCard(tester);
      expect(find.text('Your year in review'), findsNothing);
    });
  });
}

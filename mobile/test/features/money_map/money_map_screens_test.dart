import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:mocktail/mocktail.dart';
import 'package:montra_mobile/app/l10n/l10n.dart';
import 'package:montra_mobile/app/router/routes/money_map_routes.dart';
import 'package:montra_mobile/app/theme/app_theme.dart';
import 'package:montra_mobile/core/api/api_exception.dart';
import 'package:montra_mobile/core/api/connectivity.dart';
import 'package:montra_mobile/core/api/generated/models.dart';
import 'package:montra_mobile/core/config/app_config.dart';
import 'package:montra_mobile/core/storage/secure_store.dart';
import 'package:montra_mobile/core/widgets/banners.dart';
import 'package:montra_mobile/features/money_map/data/money_map_api.dart';

import '../../helpers/fakes.dart';
import '../../helpers/finance_fakes.dart' show serverError, signedInOverrides;
import '../../helpers/money_map_fakes.dart';

/// Money Map screens: the explainer and Start, the home (state banners,
/// completeness, contacts), the entry form's secret errors and the contact
/// side ("People who trust you" and a released copy), with the disclaimer
/// on each, in English and Hindi; stale edits (`VERSION_CONFLICT`) reload
/// what is stored and say so; the letter's relevance; masked text in the
/// preview; removing a contact under "two must ask"; the phone and last-4
/// fields.
void main() {
  late MockMoneyMapApi api;

  setUpAll(registerMoneyMapFallbacks);

  setUp(() {
    api = MockMoneyMapApi();
  });

  List<Override> overrides() => <Override>[
    moneyMapApiProvider.overrideWithValue(api),
  ];

  Future<GoRouter> pump(
    WidgetTester tester,
    String location, {
    Locale locale = const Locale('en'),
    double textScale = 1,
  }) async {
    tester.view.physicalSize = const Size(1200, 6000);
    tester.view.devicePixelRatio = 1.5;
    addTearDown(tester.view.reset);
    // The Money Map route table on its own (with a placeholder home), so
    // these tests do not depend on other features' screens.
    final GoRouter router = GoRouter(
      initialLocation: location,
      routes: <RouteBase>[
        GoRoute(path: '/', builder: (_, _) => const SizedBox()),
        ...moneyMapRoutes(),
      ],
    );
    await tester.pumpWidget(
      ProviderScope(
        retry: (int retryCount, Object error) => null,
        overrides: <Override>[
          appConfigProvider.overrideWithValue(testConfig),
          connectivityMonitorProvider.overrideWithValue(
            FakeConnectivityMonitor(),
          ),
          secureStoreProvider.overrideWithValue(MemorySecureStore()),
          ...signedInOverrides(),
          ...overrides(),
        ],
        child: MaterialApp.router(
          theme: AppTheme.light(),
          locale: locale,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          routerConfig: router,
          builder: (BuildContext context, Widget? child) => MediaQuery(
            data: MediaQuery.of(context)
                .copyWith(textScaler: TextScaler.linear(textScale)),
            child: child!,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    return router;
  }

  const String disclaimer =
      'This is not a will or a legal nomination. Update nominations with '
      'your bank and insurer too.';

  group('home', () {
    testWidgets('not started: explainer, disclaimer and Start', (
      WidgetTester tester,
    ) async {
      bool started = false;
      when(() => api.home())
          .thenAnswer((_) async => moneyMapHome(started: started));
      when(() => api.start()).thenAnswer((_) async {
        started = true;
        return moneyMapHome();
      });
      final SemanticsHandle semantics = tester.ensureSemantics();
      await pump(tester, '/money-map');
      expect(find.text('If something happens to you'), findsOneWidget);
      expect(find.text('What is never stored'), findsOneWidget);
      expect(find.text(disclaimer), findsOneWidget);
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
      await tester.tap(find.byKey(const Key('moneyMap.start')));
      await tester.pumpAndSettle();
      verify(() => api.start()).called(1);
      expect(find.text('Sections'), findsOneWidget);
      expect(find.text('1 of 8 sections filled · 12%'), findsOneWidget);
      semantics.dispose();
    });

    testWidgets('a check-in shows "I\'m here", which cancels', (
      WidgetTester tester,
    ) async {
      when(() => api.home())
          .thenAnswer((_) async => moneyMapHome(state: 'check_in_pending'));
      when(() => api.checkIn()).thenAnswer((_) async => moneyMapHome());
      await pump(tester, '/money-map');
      expect(find.text('Are you okay?'), findsOneWidget);
      await tester.tap(find.byKey(const Key('moneyMap.checkIn')));
      await tester.pumpAndSettle();
      verify(() => api.checkIn()).called(1);
      expect(
        find.text('Thanks. Any pending release was cancelled.'),
        findsOneWidget,
      );
    });

    testWidgets('a check-in also lists an open request with Deny (as web)', (
      WidgetTester tester,
    ) async {
      when(() => api.home()).thenAnswer(
        (_) async => moneyMapHome(
          state: 'check_in_pending',
          contacts: <Map<String, Object?>>[moneyMapContactJson()],
          requests: <Map<String, Object?>>[moneyMapRequestJson()],
        ),
      );
      when(() => api.deny('rq-1')).thenAnswer((_) async => moneyMapHome());
      await pump(tester, '/money-map');
      expect(find.text('Are you okay?'), findsOneWidget);
      expect(find.byKey(const Key('moneyMap.checkIn')), findsOneWidget);
      expect(find.text('Request from Asha'), findsOneWidget);
      await tester.ensureVisible(find.byKey(const Key('moneyMap.deny.rq-1')));
      await tester.tap(find.byKey(const Key('moneyMap.deny.rq-1')));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Deny'));
      await tester.pumpAndSettle();
      verify(() => api.deny('rq-1')).called(1);
    });

    testWidgets('a waiting period lists the request with Deny', (
      WidgetTester tester,
    ) async {
      when(() => api.home()).thenAnswer(
        (_) async => moneyMapHome(
          state: 'waiting_period',
          waitingEndsAt: '2026-11-25T10:00:00Z',
          contacts: <Map<String, Object?>>[moneyMapContactJson()],
          requests: <Map<String, Object?>>[moneyMapRequestJson()],
        ),
      );
      when(() => api.deny('rq-1')).thenAnswer((_) async => moneyMapHome());
      await pump(tester, '/money-map');
      expect(
        find.text('Someone requested access to your Money Map'),
        findsOneWidget,
      );
      expect(find.text('Request from Asha'), findsOneWidget);
      await tester.tap(find.byKey(const Key('moneyMap.deny.rq-1')));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, 'Deny'));
      await tester.pumpAndSettle();
      verify(() => api.deny('rq-1')).called(1);
    });

    testWidgets('a release shows the banner and Revoke with the warning', (
      WidgetTester tester,
    ) async {
      when(() => api.home()).thenAnswer(
        (_) async =>
            moneyMapHome(state: 'released', releasedAt: '2026-11-18T10:00:00Z'),
      );
      when(() => api.revoke(version: any(named: 'version')))
          .thenAnswer((_) async => moneyMapHome());
      await pump(tester, '/money-map');
      expect(
        find.textContaining('Your Money Map was released on'),
        findsOneWidget,
      );
      await tester.tap(find.byKey(const Key('moneyMap.revoke')));
      await tester.pumpAndSettle();
      expect(
        find.textContaining("Copies already downloaded can't be recalled"),
        findsOneWidget,
      );
      await tester.tap(find.widgetWithText(FilledButton, 'Revoke').last);
      await tester.pumpAndSettle();
      verify(() => api.revoke(version: 3)).called(1);
    });

    testWidgets('the home and a copy fit at 200 % text size', (
      WidgetTester tester,
    ) async {
      when(() => api.home()).thenAnswer(
        (_) async => moneyMapHome(
          state: 'waiting_period',
          waitingEndsAt: '2026-11-25T10:00:00Z',
          contacts: <Map<String, Object?>>[moneyMapContactJson()],
          requests: <Map<String, Object?>>[moneyMapRequestJson()],
        ),
      );
      await pump(tester, '/money-map', textScale: 2);
      expect(tester.takeException(), isNull);
      when(() => api.snapshot('snap-1'))
          .thenAnswer((_) async => moneyMapDocument());
      await pump(
        tester,
        '/money-map/snapshots/snap-1',
        locale: const Locale('hi'),
        textScale: 2,
      );
      expect(tester.takeException(), isNull);
      expect(find.textContaining('की स्थिति'), findsOneWidget);
    });

    testWidgets('renders in Hindi', (WidgetTester tester) async {
      when(() => api.home()).thenAnswer((_) async => moneyMapHome());
      await pump(tester, '/money-map', locale: const Locale('hi'));
      expect(find.text('मनी मैप'), findsWidgets);
      expect(find.text('भरोसेमंद संपर्क'), findsOneWidget);
    });

    testWidgets('a load failure shows the error state with retry', (
      WidgetTester tester,
    ) async {
      when(() => api.home())
          .thenThrow(serverError(ErrorObjectCode.internalError, status: 500));
      await pump(tester, '/money-map');
      expect(find.text('Try again'), findsOneWidget);
    });
  });

  group('release rules', () {
    testWidgets('the first save needs the consent and sends its version', (
      WidgetTester tester,
    ) async {
      when(() => api.home()).thenAnswer((_) async => moneyMapHome());
      when(() => api.saveRules(any())).thenAnswer((_) async => moneyMapHome());
      await pump(tester, '/money-map/release-settings');
      expect(find.text(disclaimer), findsOneWidget);
      await tester.ensureVisible(find.byKey(const Key('moneyMap.rules.save')));
      await tester.tap(find.byKey(const Key('moneyMap.rules.save')));
      await tester.pumpAndSettle();
      expect(
        find.text('Agree to how release works to save the rules.'),
        findsOneWidget,
      );
      verifyNever(() => api.saveRules(any()));
      await tester.tap(find.widgetWithText(ChoiceChip, '60 days'));
      await tester.tap(find.byKey(const Key('moneyMap.rules.consent')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('moneyMap.rules.save')));
      await tester.pumpAndSettle();
      final MoneyMapRulesInput sent =
          verify(() => api.saveRules(captureAny())).captured.single
              as MoneyMapRulesInput;
      expect(sent.version, 3);
      expect(sent.inactivityDays, 60);
      expect(sent.consentVersion, '2026-11-18');
      expect(sent.enabled, isTrue);
    });

    testWidgets('REAUTH_REQUIRED asks to confirm the password', (
      WidgetTester tester,
    ) async {
      when(() => api.home())
          .thenAnswer((_) async => moneyMapHome(consentRecorded: true));
      when(() => api.saveRules(any()))
          .thenThrow(serverError(ErrorObjectCode.reauthRequired, status: 401));
      await pump(tester, '/money-map/release-settings');
      await tester.ensureVisible(find.byKey(const Key('moneyMap.rules.save')));
      await tester.tap(find.byKey(const Key('moneyMap.rules.save')));
      // The save button keeps its progress indicator while the sheet is up.
      await tester.pump();
      await tester.pump(const Duration(seconds: 1));
      expect(find.byKey(const Key('reauth.password')), findsOneWidget);
    });
  });

  group('entry form', () {
    testWidgets('a secret in a field is refused under that field', (
      WidgetTester tester,
    ) async {
      when(() => api.createEntry(any(), key: any(named: 'key'))).thenThrow(
        serverError(
          ErrorObjectCode.validationError,
          details: const <Detail>[
            Detail(
              field: 'body.fields.note',
              code: 'contains_secret',
              message: 'x',
            ),
          ],
        ),
      );
      await pump(tester, '/money-map/sections/people/entries/new');
      expect(find.text(disclaimer), findsOneWidget);
      expect(
        find.textContaining('Never enter passwords, PINs, OTPs'),
        findsOneWidget,
      );
      await tester.tap(find.byKey(const Key('moneyMap.field.role')));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Chartered accountant').last);
      await tester.pumpAndSettle();
      await tester.enterText(
        find.byKey(const Key('moneyMap.field.label')),
        'Mehta',
      );
      await tester.enterText(
        find.byKey(const Key('moneyMap.field.phone')),
        '9876543210',
      );
      await tester.enterText(
        find.byKey(const Key('moneyMap.field.note')),
        'password: hunter22',
      );
      await tester.ensureVisible(find.byKey(const Key('moneyMap.entry.save')));
      await tester.tap(find.byKey(const Key('moneyMap.entry.save')));
      await tester.pumpAndSettle();
      final MoneyMapEntryInput sent =
          verify(() => api.createEntry(captureAny(), key: any(named: 'key')))
                  .captured
                  .single
              as MoneyMapEntryInput;
      expect(sent.fields.role, 'ca');
      expect(sent.fields.phone, '9876543210');
      expect(
        find.text(
          'Never enter passwords, PINs, OTPs, CVVs, net-banking IDs, full '
          'account, card or policy numbers, Aadhaar or PAN. Keep the last 4 '
          'characters only.',
        ),
        findsOneWidget,
      );
    });
  });

  group('contact side', () {
    testWidgets('states: invited, can request, released; accept and request', (
      WidgetTester tester,
    ) async {
      when(() => api.trusted()).thenAnswer(
        (_) async => <MoneyMapTrustedPerson>[
          trustedPerson(contactId: 'mc-1', status: 'invited', owner: 'Ravi'),
          trustedPerson(
            contactId: 'mc-2',
            state: 'can_request',
            canRequest: true,
            owner: 'Meera',
          ),
          trustedPerson(
            contactId: 'mc-3',
            state: 'released',
            snapshotId: 'snap-1',
            owner: 'Kiran',
          ),
        ],
      );
      when(
        () => api.respond(
          any(),
          accept: any(named: 'accept'),
          version: any(named: 'version'),
        ),
      ).thenAnswer((_) async => trustedPerson());
      when(
        () => api.request(
          any(),
          note: any(named: 'note'),
          key: any(named: 'key'),
        ),
      ).thenAnswer((_) async => trustedPerson(state: 'waiting'));
      when(() => api.snapshot('snap-1'))
          .thenAnswer((_) async => moneyMapDocument());
      final GoRouter router = await pump(tester, '/money-map/trusted');
      expect(find.text('People who trust you'), findsOneWidget);
      expect(find.text(disclaimer), findsOneWidget);
      expect(find.text('Nothing visible'), findsOneWidget);
      expect(find.text('Can request'), findsOneWidget);
      expect(find.text('Released'), findsOneWidget);
      // Before release the card shows the name and state only.
      expect(find.textContaining('Ravi has named you'), findsOneWidget);

      await tester.tap(find.byKey(const Key('moneyMap.trusted.accept.mc-1')));
      await tester.pumpAndSettle();
      verify(() => api.respond('mc-1', accept: true, version: 1)).called(1);

      await tester.tap(find.byKey(const Key('moneyMap.trusted.request.mc-2')));
      await tester.pumpAndSettle();
      await tester.enterText(
        find.byKey(const Key('moneyMap.request.note')),
        "He's in hospital",
      );
      await tester.tap(find.byKey(const Key('moneyMap.request.send')));
      await tester.pumpAndSettle();
      verify(
        () => api.request(
          'mc-2',
          note: "He's in hospital",
          key: any(named: 'key'),
        ),
      ).called(1);

      await tester.tap(find.byKey(const Key('moneyMap.trusted.open.snap-1')));
      await tester.pumpAndSettle();
      expect(router.state.uri.path, '/money-map/snapshots/snap-1');
      expect(find.textContaining('Snapshot as of'), findsOneWidget);
      expect(find.text(disclaimer), findsOneWidget);
      expect(find.text('HDFC savings'), findsOneWidget);
      expect(find.textContaining('ending 1234'), findsOneWidget);
      expect(find.text('The papers are in the blue file.'), findsOneWidget);
      expect(find.byKey(const Key('moneyMap.snapshot.pdf')), findsOneWidget);
    });

    testWidgets('nobody trusts you yet: empty state', (
      WidgetTester tester,
    ) async {
      when(() => api.trusted())
          .thenAnswer((_) async => <MoneyMapTrustedPerson>[]);
      await pump(tester, '/money-map/trusted');
      expect(find.text('Nobody has named you yet'), findsOneWidget);
      expect(find.text(disclaimer), findsOneWidget);
    });

    testWidgets('nothing visible says nothing about whether they are active', (
      WidgetTester tester,
    ) async {
      when(() => api.trusted())
          .thenAnswer((_) async => <MoneyMapTrustedPerson>[trustedPerson()]);
      await pump(tester, '/money-map/trusted');
      expect(find.text('Nothing visible'), findsOneWidget);
      expect(
        find.text(
          "Nothing is visible. You'll be able to request access only if they "
          'stop answering check-ins.',
        ),
        findsOneWidget,
      );
      expect(
        find.textContaining(RegExp('active', caseSensitive: false)),
        findsNothing,
      );
      await pump(tester, '/money-map/trusted', locale: const Locale('hi'));
      expect(find.text('कुछ नहीं दिखता'), findsOneWidget);
      expect(find.textContaining('सक्रिय'), findsNothing);
      expect(
        find.text(
          'यह वसीयत या कानूनी नामांकन नहीं है। अपने बैंक और बीमा कंपनी के '
          'पास भी नामांकन अपडेट करें।',
        ),
        findsOneWidget,
      );
    });

    testWidgets('a revoked copy answers not found', (
      WidgetTester tester,
    ) async {
      when(() => api.snapshot('gone'))
          .thenThrow(serverError(ErrorObjectCode.notFound, status: 404));
      await pump(tester, '/money-map/snapshots/gone');
      // Not an error to retry: the copy is gone (or was never shared).
      expect(find.text('This copy is not available'), findsOneWidget);
      expect(find.text('Try again'), findsNothing);
      expect(find.byKey(const Key('moneyMap.snapshot.pdf')), findsNothing);
      expect(find.text(disclaimer), findsOneWidget);
    });
  });

  group('stale edits', () {
    const String conflict =
        'This changed somewhere else. We’ve reloaded it: try again.';
    final ApiException stale = serverError(
      ErrorObjectCode.versionConflict,
      status: 409,
    );

    testWidgets('an entry saved from a stale copy is reloaded, then saved', (
      WidgetTester tester,
    ) async {
      // A fake server: a save must send the stored version.
      MoneyMapSection stored = moneyMapSection();
      when(() => api.section('accounts')).thenAnswer((_) async => stored);
      when(() => api.updateEntry(any(), any()))
          .thenAnswer((Invocation i) async {
            final MoneyMapEntryPatch patch =
                i.positionalArguments[1] as MoneyMapEntryPatch;
            final int version = stored.entries.single.version;
            if (patch.version != version) {
              throw stale;
            }
            stored = moneyMapSection(
              label: patch.fields.label!,
              entryVersion: version + 1,
            );
            return stored.entries.single;
          });
      final GoRouter router = await pump(
        tester,
        '/money-map/sections/accounts',
      );
      await tester.tap(find.byKey(const Key('moneyMap.entry.en-1')));
      await tester.pumpAndSettle();
      expect(
        router.state.uri.path,
        '/money-map/sections/accounts/entries/en-1',
      );
      // Renamed on another device meanwhile.
      stored = moneyMapSection(label: 'HDFC Bank', entryVersion: 2);
      final Finder label = find.byKey(const Key('moneyMap.field.label'));
      final Finder save = find.byKey(const Key('moneyMap.entry.save'));
      await tester.enterText(label, 'My HDFC');
      await tester.ensureVisible(save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      // Refused as stale: the form shows what is stored now and says so.
      expect(find.text(conflict), findsOneWidget);
      expect(find.text('HDFC Bank'), findsOneWidget);
      expect(find.text('My HDFC'), findsNothing);
      // Trying again sends the stored version.
      await tester.enterText(label, 'My HDFC');
      await tester.ensureVisible(save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      final List<int> versions = <int>[
        for (final Object? p in verify(
          () => api.updateEntry('en-1', captureAny()),
        ).captured)
          (p! as MoneyMapEntryPatch).version,
      ];
      expect(versions, <int>[1, 2]);
      expect(router.state.uri.path, '/money-map/sections/accounts');
      expect(find.text('My HDFC'), findsOneWidget);
    });

    testWidgets('a stale delete reloads the entry and says so', (
      WidgetTester tester,
    ) async {
      when(() => api.section('accounts'))
          .thenAnswer((_) async => moneyMapSection(entryVersion: 2));
      when(() => api.deleteEntry(any(), version: any(named: 'version')))
          .thenThrow(stale);
      await pump(tester, '/money-map/sections/accounts/entries/en-1');
      final Finder delete = find.byKey(const Key('moneyMap.entry.delete'));
      await tester.ensureVisible(delete);
      await tester.tap(delete);
      // The button keeps its progress indicator while the dialog is up.
      await tester.pump();
      await tester.pump(const Duration(seconds: 1));
      await tester.tap(find.widgetWithText(FilledButton, 'Delete'));
      await tester.pumpAndSettle();
      verify(() => api.deleteEntry('en-1', version: 2)).called(1);
      expect(find.text(conflict), findsOneWidget);
      verify(() => api.section('accounts')).called(2);
    });

    testWidgets('a letter saved from a stale copy is reloaded, then saved', (
      WidgetTester tester,
    ) async {
      MoneyMapLetter stored = const MoneyMapLetter(
        letter: 'Old letter',
        version: 3,
      );
      when(() => api.home())
          .thenAnswer((_) async => moneyMapHome(version: stored.version));
      when(() => api.letter()).thenAnswer((_) async => stored);
      when(() => api.setLetter(any(), version: any(named: 'version')))
          .thenAnswer((Invocation i) async {
            final int version = i.namedArguments[#version]! as int;
            if (version != stored.version) {
              throw stale;
            }
            stored = MoneyMapLetter(
              letter: i.positionalArguments.single as String,
              version: version + 1,
            );
            return moneyMapHome(version: stored.version);
          });
      await pump(tester, '/money-map/letter');
      expect(find.text('Old letter'), findsOneWidget);
      // Written on another device meanwhile.
      stored = const MoneyMapLetter(letter: 'Letter from the web', version: 4);
      final Finder field = find.byKey(const Key('moneyMap.letter'));
      final Finder save = find.byKey(const Key('moneyMap.letter.save'));
      await tester.enterText(field, 'My new letter');
      await tester.ensureVisible(save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      expect(find.text(conflict), findsOneWidget);
      expect(find.text('Letter from the web'), findsOneWidget);
      expect(find.text('My new letter'), findsNothing);
      await tester.enterText(field, 'My new letter');
      await tester.ensureVisible(save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      verify(() => api.setLetter('My new letter', version: 3)).called(1);
      verify(() => api.setLetter('My new letter', version: 4)).called(1);
      expect(stored.letter, 'My new letter');
    });

    testWidgets('rules saved from a stale copy show the stored rules', (
      WidgetTester tester,
    ) async {
      int version = 3;
      int inactivity = 90;
      MoneyMapHome stored() => moneyMapHome(
        consentRecorded: true,
        rulesSaved: true,
        version: version,
        inactivityDays: inactivity,
      );
      when(() => api.home()).thenAnswer((_) async => stored());
      when(() => api.saveRules(any())).thenAnswer((Invocation i) async {
        final MoneyMapRulesInput input =
            i.positionalArguments.single as MoneyMapRulesInput;
        if (input.version != version) {
          throw stale;
        }
        version++;
        inactivity = input.inactivityDays;
        return stored();
      });
      await pump(tester, '/money-map/release-settings');
      // Changed on another device meanwhile.
      version = 4;
      inactivity = 180;
      ChoiceChip chip(String label) =>
          tester.widget<ChoiceChip>(find.widgetWithText(ChoiceChip, label));
      await tester.tap(find.widgetWithText(ChoiceChip, '60 days'));
      await tester.pump();
      expect(chip('60 days').selected, isTrue);
      final Finder save = find.byKey(const Key('moneyMap.rules.save'));
      await tester.ensureVisible(save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      expect(find.text(conflict), findsOneWidget);
      expect(chip('180 days').selected, isTrue);
      expect(chip('60 days').selected, isFalse);
      await tester.ensureVisible(save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      final List<int> versions = <int>[
        for (final Object? x in verify(
          () => api.saveRules(captureAny()),
        ).captured)
          (x! as MoneyMapRulesInput).version,
      ];
      expect(versions, <int>[3, 4]);
      expect(inactivity, 180);
    });

    testWidgets('a stale relevance change reloads the map and says so', (
      WidgetTester tester,
    ) async {
      int version = 3;
      bool relevant = true;
      when(() => api.home())
          .thenAnswer((_) async => moneyMapHome(version: version));
      when(() => api.section('accounts'))
          .thenAnswer((_) async => moneyMapSection(relevant: relevant));
      when(
        () => api.setRelevant(
          any(),
          relevant: any(named: 'relevant'),
          version: any(named: 'version'),
        ),
      ).thenAnswer((Invocation i) async {
        if (i.namedArguments[#version] != version) {
          throw stale;
        }
        version++;
        relevant = i.namedArguments[#relevant]! as bool;
        return moneyMapHome(version: version);
      });
      await pump(tester, '/money-map');
      await tester.tap(find.byKey(const Key('moneyMap.section.accounts')));
      await tester.pumpAndSettle();
      // Changed on another device meanwhile.
      version = 4;
      final Finder toggle = find.byKey(const Key('moneyMap.section.relevant'));
      await tester.tap(toggle);
      await tester.pumpAndSettle();
      expect(find.text(conflict), findsOneWidget);
      verify(() => api.setRelevant('accounts', relevant: false, version: 3))
          .called(1);
      expect(tester.widget<SwitchListTile>(toggle).value, isTrue);
      // The map was read again, so trying again sends the stored version.
      await tester.tap(toggle);
      await tester.pumpAndSettle();
      verify(() => api.setRelevant('accounts', relevant: false, version: 4))
          .called(1);
      expect(tester.widget<SwitchListTile>(toggle).value, isFalse);
    });

    testWidgets('a stale answer to an invitation reloads the list', (
      WidgetTester tester,
    ) async {
      int version = 1;
      String status = 'invited';
      when(() => api.trusted()).thenAnswer(
        (_) async => <MoneyMapTrustedPerson>[
          trustedPerson(status: status, version: version),
        ],
      );
      when(
        () => api.respond(
          any(),
          accept: any(named: 'accept'),
          version: any(named: 'version'),
        ),
      ).thenAnswer((Invocation i) async {
        if (i.namedArguments[#version] != version) {
          throw stale;
        }
        version++;
        status = 'accepted';
        return trustedPerson(status: status, version: version);
      });
      await pump(tester, '/money-map/trusted');
      // The owner changed what they can see meanwhile.
      version = 2;
      final Finder accept = find.byKey(
        const Key('moneyMap.trusted.accept.mc-1'),
      );
      await tester.tap(accept);
      await tester.pumpAndSettle();
      expect(find.text(conflict), findsOneWidget);
      verify(() => api.respond('mc-1', accept: true, version: 1)).called(1);
      await tester.tap(accept);
      await tester.pumpAndSettle();
      verify(() => api.respond('mc-1', accept: true, version: 2)).called(1);
      expect(find.text("You're now a trusted contact."), findsOneWidget);
      expect(accept, findsNothing);
    });

    testWidgets('says so in Hindi', (WidgetTester tester) async {
      when(() => api.trusted()).thenAnswer(
        (_) async => <MoneyMapTrustedPerson>[trustedPerson(status: 'invited')],
      );
      when(
        () => api.respond(
          any(),
          accept: any(named: 'accept'),
          version: any(named: 'version'),
        ),
      ).thenThrow(stale);
      await pump(tester, '/money-map/trusted', locale: const Locale('hi'));
      await tester.tap(find.byKey(const Key('moneyMap.trusted.accept.mc-1')));
      await tester.pumpAndSettle();
      expect(
        find.text(
          'यह कहीं और बदला गया। हमने इसे फिर से लोड किया: दोबारा कोशिश करें।',
        ),
        findsOneWidget,
      );
    });
  });

  group('letter', () {
    testWidgets('can be marked not relevant, and completeness follows', (
      WidgetTester tester,
    ) async {
      List<String> notRelevant = <String>['investments'];
      int version = 3;
      when(() => api.home()).thenAnswer(
        (_) async => moneyMapHome(notRelevant: notRelevant, version: version),
      );
      when(() => api.letter())
          .thenAnswer((_) async => MoneyMapLetter(version: version));
      when(
        () => api.setRelevant(
          any(),
          relevant: any(named: 'relevant'),
          version: any(named: 'version'),
        ),
      ).thenAnswer((Invocation i) async {
        notRelevant = <String>[
          'investments',
          i.positionalArguments.single as String,
        ];
        version++;
        return moneyMapHome(notRelevant: notRelevant, version: version);
      });
      final SemanticsHandle semantics = tester.ensureSemantics();
      final GoRouter router = await pump(tester, '/money-map');
      expect(find.text('1 of 8 sections filled · 12%'), findsOneWidget);
      await tester.tap(find.byKey(const Key('moneyMap.section.letter')));
      await tester.pumpAndSettle();
      expect(router.state.uri.path, '/money-map/letter');
      expect(find.text(disclaimer), findsOneWidget);
      final Finder relevant = find.byKey(
        const Key('moneyMap.section.relevant'),
      );
      expect(tester.widget<SwitchListTile>(relevant).value, isTrue);
      expect(find.text('Relevant to me'), findsOneWidget);
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
      await tester.tap(relevant);
      await tester.pumpAndSettle();
      verify(() => api.setRelevant('letter', relevant: false, version: 3))
          .called(1);
      expect(tester.widget<SwitchListTile>(relevant).value, isFalse);
      router.pop();
      await tester.pumpAndSettle();
      expect(find.text('1 of 7 sections filled · 14%'), findsOneWidget);
      expect(
        find.descendant(
          of: find.byKey(const Key('moneyMap.section.letter')),
          matching: find.text('Not relevant to you'),
        ),
        findsOneWidget,
      );
      semantics.dispose();
    });
  });

  group('preview', () {
    const String maskedNotice =
        'Some text looked like a full account or card number, a password or '
        'an ID, so it is masked (••••) here and in every copy. To change it, '
        'rename the record in Montra or edit the entry.';
    const String sectionMasked = 'Some text in this section is masked.';

    testWidgets("says what was masked; the contact's copy does not", (
      WidgetTester tester,
    ) async {
      when(() => api.preview('mc-1')).thenAnswer(
        (_) async => moneyMapDocument(kind: 'preview', masked: true),
      );
      when(() => api.snapshot('snap-1'))
          .thenAnswer((_) async => moneyMapDocument(masked: true));
      await pump(tester, '/money-map/contacts/mc-1/preview');
      expect(find.textContaining('Preview as of'), findsOneWidget);
      expect(find.text('SBI ••••8901'), findsOneWidget);
      expect(find.text('Some text is masked'), findsOneWidget);
      expect(find.text(maskedNotice), findsOneWidget);
      // Only the section that masks something says so.
      expect(find.text(sectionMasked), findsOneWidget);
      expect(
        find.byKey(const Key('moneyMap.preview.masked.accounts')),
        findsOneWidget,
      );
      expect(
        find.byKey(const Key('moneyMap.preview.masked.letter')),
        findsNothing,
      );
      expect(find.text(disclaimer), findsOneWidget);

      await pump(
        tester,
        '/money-map/contacts/mc-1/preview',
        locale: const Locale('hi'),
        textScale: 2,
      );
      expect(tester.takeException(), isNull);
      expect(find.text('कुछ टेक्स्ट छिपाया गया है'), findsOneWidget);
      expect(
        find.text('इस हिस्से का कुछ टेक्स्ट छिपाया गया है।'),
        findsOneWidget,
      );

      // The contact's copy shows the masked name with no note.
      await pump(tester, '/money-map/snapshots/snap-1');
      expect(find.text('SBI ••••8901'), findsOneWidget);
      expect(find.text(maskedNotice), findsNothing);
      expect(find.text(sectionMasked), findsNothing);
    });

    testWidgets('nothing masked: no notice', (WidgetTester tester) async {
      when(() => api.preview('mc-1'))
          .thenAnswer((_) async => moneyMapDocument(kind: 'preview'));
      await pump(tester, '/money-map/contacts/mc-1/preview');
      expect(find.textContaining('Preview as of'), findsOneWidget);
      expect(find.byKey(const Key('moneyMap.preview.masked')), findsNothing);
      expect(find.text(sectionMasked), findsNothing);
    });
  });

  group('removing a contact', () {
    const String switches =
        '“Two contacts must both ask” is on. With fewer than two contacts '
        'left, any one contact will be able to ask, and we’ll tell you.';

    Future<void> openRemove(
      WidgetTester tester, {
      String id = 'mc-1',
      String label = 'Remove contact',
    }) async {
      await tester.tap(find.byKey(Key('moneyMap.contact.$id')));
      await tester.pumpAndSettle();
      await tester.tap(find.text(label));
      await tester.pumpAndSettle();
    }

    testWidgets('one of the last two who can ask explains the switch', (
      WidgetTester tester,
    ) async {
      when(() => api.home()).thenAnswer(
        (_) async => moneyMapHome(
          requestMode: 'two_required',
          contacts: <Map<String, Object?>>[
            moneyMapContactJson(),
            moneyMapContactJson(id: 'mc-2', status: 'invited', name: 'Kiran'),
          ],
        ),
      );
      when(() => api.removeContact(any(), version: any(named: 'version')))
          .thenAnswer((_) async {});
      await pump(tester, '/money-map');
      await openRemove(tester);
      expect(find.text('Remove Asha?'), findsOneWidget);
      expect(find.textContaining(switches), findsOneWidget);
      await tester.tap(find.widgetWithText(FilledButton, 'Remove contact'));
      await tester.pumpAndSettle();
      verify(() => api.removeContact('mc-1', version: 2)).called(1);

      await pump(tester, '/money-map', locale: const Locale('hi'));
      await openRemove(tester, label: 'संपर्क हटाएँ');
      expect(
        find.textContaining(
          '“दो संपर्कों को माँगना होगा” चालू है। दो से कम संपर्क बचने पर कोई '
          'एक संपर्क माँग सकेगा, और हम आपको बताएँगे।',
        ),
        findsOneWidget,
      );
    });

    testWidgets('with two others who can ask, or any one, nothing more', (
      WidgetTester tester,
    ) async {
      String mode = 'two_required';
      when(() => api.home()).thenAnswer(
        (_) async => moneyMapHome(
          requestMode: mode,
          contacts: <Map<String, Object?>>[
            moneyMapContactJson(),
            moneyMapContactJson(id: 'mc-2', name: 'Kiran'),
            moneyMapContactJson(id: 'mc-3', status: 'invited', name: 'Meera'),
          ],
        ),
      );
      await pump(tester, '/money-map');
      await openRemove(tester);
      expect(find.text('Remove Asha?'), findsOneWidget);
      expect(
        find.text(
          "Any copy they have is revoked at once and they're told they are "
          'no longer your trusted contact.',
        ),
        findsOneWidget,
      );
      expect(find.textContaining('any one contact will be able'), findsNothing);

      mode = 'any_one';
      await pump(tester, '/money-map');
      await openRemove(tester, id: 'mc-2');
      expect(find.text('Remove Kiran?'), findsOneWidget);
      expect(find.textContaining('any one contact will be able'), findsNothing);
    });
  });

  group('entry fields', () {
    const String phoneHelp =
        '10 digits, or + and the country code (e.g. +91 22 2345 6789).';

    testWidgets('the phone field says which numbers work, as does a refusal', (
      WidgetTester tester,
    ) async {
      when(() => api.createEntry(any(), key: any(named: 'key'))).thenThrow(
        serverError(
          ErrorObjectCode.validationError,
          details: const <Detail>[
            Detail(
              field: 'body.fields.phone',
              code: 'invalid_phone',
              message: 'x',
            ),
          ],
        ),
      );
      await pump(tester, '/money-map/sections/people/entries/new');
      expect(find.text(phoneHelp), findsOneWidget);
      expect(
        find.textContaining(
          'Write a phone number in a note with + and the country code',
        ),
        findsOneWidget,
      );
      await tester.tap(find.byKey(const Key('moneyMap.field.role')));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Lawyer').last);
      await tester.pumpAndSettle();
      await tester.enterText(
        find.byKey(const Key('moneyMap.field.label')),
        'Mehta',
      );
      // 11 digits with no + and country code: refused by the server.
      await tester.enterText(
        find.byKey(const Key('moneyMap.field.phone')),
        '022-2345 6789',
      );
      final Finder save = find.byKey(const Key('moneyMap.entry.save'));
      await tester.ensureVisible(save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      expect(
        find.text(
          'Enter 10 digits, or + and the country code (e.g. +91 22 2345 6789).',
        ),
        findsOneWidget,
      );
      final MoneyMapEntryInput sent =
          verify(() => api.createEntry(captureAny(), key: any(named: 'key')))
                  .captured
                  .single
              as MoneyMapEntryInput;
      expect(sent.fields.phone, '022-2345 6789');

      await pump(
        tester,
        '/money-map/sections/people/entries/new',
        locale: const Locale('hi'),
        textScale: 2,
      );
      expect(tester.takeException(), isNull);
      expect(
        find.text('10 अंक, या + और देश का कोड (जैसे +91 22 2345 6789)।'),
        findsOneWidget,
      );
    });

    testWidgets('a pasted full number keeps its last 4 letters or digits', (
      WidgetTester tester,
    ) async {
      when(() => api.createEntry(any(), key: any(named: 'key')))
          .thenAnswer((_) async => moneyMapSection().entries.single);
      await pump(tester, '/money-map/sections/accounts/entries/new');
      final Finder last4 = find.byKey(const Key('moneyMap.field.last4'));
      String shown() => tester.widget<TextFormField>(last4).controller!.text;
      await tester.enterText(last4, '1234 5678 9012 3456');
      expect(shown(), '3456');
      await tester.enterText(last4, 'SB-30012345678901');
      expect(shown(), '8901');
      await tester.enterText(last4, '12');
      expect(shown(), '12');
      await tester.enterText(last4, 'XXXX XXXX XXXX 4321');
      expect(shown(), '4321');
      await tester.enterText(
        find.byKey(const Key('moneyMap.field.label')),
        'HDFC',
      );
      final Finder save = find.byKey(const Key('moneyMap.entry.save'));
      await tester.ensureVisible(save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      final MoneyMapEntryInput sent =
          verify(() => api.createEntry(captureAny(), key: any(named: 'key')))
                  .captured
                  .single
              as MoneyMapEntryInput;
      expect(sent.fields.last4, '4321');
    });
  });

  testWidgets('the letter, its notices and the trusted list fit at 200 %', (
    WidgetTester tester,
  ) async {
    when(() => api.home()).thenAnswer((_) async => moneyMapHome());
    when(() => api.letter()).thenAnswer(
      (_) async => const MoneyMapLetter(letter: 'Old letter', version: 3),
    );
    when(() => api.setLetter(any(), version: any(named: 'version')))
        .thenThrow(serverError(ErrorObjectCode.versionConflict, status: 409));
    await pump(
      tester,
      '/money-map/letter',
      locale: const Locale('hi'),
      textScale: 2,
    );
    expect(tester.takeException(), isNull);
    expect(find.text('मेरे लिए ज़रूरी'), findsOneWidget);
    final Finder save = find.byKey(const Key('moneyMap.letter.save'));
    await tester.ensureVisible(save);
    await tester.tap(save);
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(find.byKey(const Key('moneyMap.conflict')), findsOneWidget);

    when(() => api.trusted()).thenAnswer(
      (_) async => <MoneyMapTrustedPerson>[
        trustedPerson(),
        trustedPerson(contactId: 'mc-2', status: 'invited', owner: 'Meera'),
      ],
    );
    await pump(
      tester,
      '/money-map/trusted',
      locale: const Locale('hi'),
      textScale: 2,
    );
    expect(tester.takeException(), isNull);
    expect(find.byType(NoticeBanner), findsOneWidget);
  });
}
